package live

import (
	"sync"
	"time"

	"github.com/Exploitacious/tallylamp/internal/media/ff"
	"github.com/Exploitacious/tallylamp/internal/media/mkv"
	"github.com/Exploitacious/tallylamp/internal/media/ts"
)

// A tap makes a voice while the sound comes in, so that nobody who has just changed the channel waits
// for a program to start. It is a shortcut and nothing more: its frames lie on the same grid as those
// that makeVoice would make, and whatever it does not have is made the other way. It runs while some
// screen on the channel needs the voice, and may be given up at any time.
//
// Time alone does not say which sound a frame is: a source that starts over may count from the same
// time again, and so may the channel when somebody comes back to it. So the packets of sound are
// numbered as they come in, a segment knows which are in it, and only frames made of those are its own.

const (
	tapKept = 60 * time.Second // of finished frames
	// tapQueue is how many frames of sound may wait for ffmpeg. More means that it does not keep up,
	// as when an archive comes in much faster than it plays.
	tapQueue = 1024
	// tapSpare is how long a tap runs on when nobody needs it.
	tapSpare = 15 * time.Second
	// tapWait bounds how long a voice waits for a tap that is about to have it.
	tapWait = 1500 * time.Millisecond
)

type tap struct {
	r *Reel
	v voice

	// Used by whoever feeds it.
	run    *tapRun
	last   note
	broke  bool // the timeline did, since the run began
	needed time.Time

	mu   sync.Mutex
	more chan struct{} // closed and replaced when a frame is finished or a run ends
	runs []*tapRun
	over bool
}

// tapRun is one ffmpeg: a stretch of sound without a hole and with the same channels.
type tapRun struct {
	in   chan []byte
	base int64 // the grid frame its first one is

	// Guarded by tap.mu.
	next   int64           // the one that comes out next
	frames map[int64]spoke // by their place on the grid
	fed    []fed           // what went in, from what the next one is made of on
	ended  bool
}

// spoke is a finished frame and the number of the packet that the sound in it came in.
type spoke struct {
	body []byte
	nth  int64
}

type fed struct{ at, nth int64 }

func newTap(r *Reel, v voice) *tap {
	return &tap{r: r, v: v, more: make(chan struct{})}
}

func (t *tap) tell() {
	close(t.more)
	t.more = make(chan struct{})
}

// hear takes the next frame of the sound.
func (t *tap) hear(n note) {
	if t.run != nil {
		hole := n.at - t.last.at - t.last.dur
		switch {
		case hole < -t.last.dur/2 && hole > -maxRepeat && !t.broke:
			return // sent again after an interruption, or something new: the cutter finds out
		case hole < -t.last.dur/2, hole > second/2, !n.sameSound(t.last):
			t.stop()
		}
	}
	t.last = n
	if t.run == nil && !t.begin(n) {
		return
	}
	at := time.Duration(float64(n.at-t.run.base*aacTicks)/second*float64(time.Second)) + time.Second
	t.mu.Lock()
	if t.run.ended { // its ffmpeg is gone, and nothing would ever take away what is noted here
		t.mu.Unlock()
		return
	}
	t.run.fed = append(t.run.fed, fed{n.at, n.nth})
	t.mu.Unlock()
	select {
	case t.run.in <- mkv.SoundPacket(nil, mkv.Packet{At: max(at, 0), Data: n.body()}):
	default:
		t.stop() // makeVoice takes over
	}
}

func (t *tap) begin(n note) bool {
	s, err := n.matroska()
	if err != nil {
		return false
	}
	p, err := start(t.r.cfg.FFmpeg, voiceArgs(t.v, n.Channels, 0, false))
	if err != nil {
		t.r.log.Warn("cannot start ffmpeg for the sound", "err", err) // our own path and an errno
		return false
	}
	base := up(n.at, aacTicks)
	run := &tapRun{in: make(chan []byte, tapQueue), base: base, next: base - 1, frames: map[int64]spoke{}} // the encoder's own frame comes first
	run.in <- mkv.SoundHead(nil, s)
	t.run, t.broke = run, false
	t.mu.Lock()
	t.runs = append(t.runs, run)
	if len(t.runs) > 4 {
		t.runs = t.runs[1:]
	}
	t.mu.Unlock()
	t.r.wg.Go(func() {
		defer p.stdin.Close()
		for {
			select {
			case b, more := <-run.in:
				if !more {
					return
				}
				if _, err := p.stdin.Write(b); err != nil {
					for range run.in { // whoever feeds it closes it
					}
					return
				}
			case <-t.r.ctx.Done():
				return
			}
		}
	})
	t.r.wg.Go(func() {
		t.read(p, run)
		p.stdout.Close()
		p.kill() // it has ended, or says what is no sound
		if err := p.wait(t.r.cfg.finish); err != nil && t.r.ctx.Err() == nil {
			t.r.log.Debug("ffmpeg said", "text", p.notes.String())
		}
	})
	return true
}

// read sorts what comes out onto the grid.
func (t *tap) read(p *process, run *tapRun) {
	defer func() {
		t.mu.Lock()
		run.ended = true
		t.tell()
		t.mu.Unlock()
	}()
	var b []byte
	buf := make([]byte, 32<<10)
	keep := int64(tapKept.Seconds() * second / aacTicks)
	for {
		n, err := p.stdout.Read(buf)
		b = append(b, buf[:n]...)
		fresh := false
		for len(b) > 0 {
			_, body, rest, more, bad := ff.Next(b)
			if bad != nil {
				return
			}
			if more {
				break
			}
			t.mu.Lock()
			for len(run.fed) > 1 && run.fed[1].at <= run.next*aacTicks {
				run.fed = run.fed[1:]
			}
			if run.next >= run.base {
				run.frames[run.next] = spoke{append([]byte(nil), body...), run.fed[0].nth}
				delete(run.frames, run.next-keep)
			}
			run.next++
			t.mu.Unlock()
			b, fresh = rest, true
		}
		if fresh {
			t.mu.Lock()
			t.tell()
			t.mu.Unlock()
			b = append(b[:0:0], b...)
		}
		if err != nil {
			return
		}
	}
}

// stop ends the run; what it holds still comes out.
func (t *tap) stop() {
	if t.run != nil {
		close(t.run.in)
		t.run = nil
	}
}

func (t *tap) close() {
	t.stop()
	t.mu.Lock()
	t.over = true
	t.tell()
	t.mu.Unlock()
}

// take returns the frames of the grid from one to before another, made of the packets with numbers from
// lo to hi, waiting for the last of them if they are on their way. nil when it does not have them and
// will not.
func (t *tap) take(from, to, lo, hi int64) [][]byte {
	timer := time.NewTimer(tapWait)
	defer timer.Stop()
	for {
		t.mu.Lock()
		out := make([][]byte, 0, to-from)
		coming := !t.over
		for k := from; k < to; k++ {
			f := t.find(k, lo, hi)
			if f == nil {
				coming = coming && t.expects(k)
				break
			}
			out = append(out, f)
		}
		more := t.more
		t.mu.Unlock()
		if int64(len(out)) == to-from {
			return out
		}
		if !coming {
			return nil
		}
		select {
		case <-more:
		case <-timer.C:
			return nil
		case <-t.r.ctx.Done():
			return nil
		}
	}
}

// find is the frame in a place, if it is made of these packets. The caller holds mu.
func (t *tap) find(k, lo, hi int64) []byte {
	for i := len(t.runs) - 1; i >= 0; i-- {
		if f, ok := t.runs[i].frames[k]; ok && f.nth >= lo && f.nth <= hi {
			return f.body
		}
	}
	return nil
}

// expects says whether a frame that is not here can still come. The caller holds mu.
func (t *tap) expects(k int64) bool {
	for _, run := range t.runs {
		if !run.ended && k >= run.base && k >= run.next {
			return true
		}
	}
	return false
}

// taps are those of one ingest.
type taps struct {
	in *ingest

	mu       sync.Mutex
	listener listener
	on       map[voice]*tap
	shut     bool
}

// hear is given every unit of sound as it comes in, in the time of the segments it will end up in, with
// its number.
func (e *taps) hear(u *ts.Unit, nth int64) {
	codec := u.Sound.Codec
	if codec != ts.AC3 && codec != ts.EAC3 && codec != ts.MP2 || e.in.r.cfg.FFmpeg == "" {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.shut {
		return
	}
	now := e.in.r.cfg.now()
	for _, v := range e.in.voices(codec) {
		if e.on == nil {
			e.on = map[voice]*tap{}
		}
		if e.on[v] == nil {
			e.on[v] = newTap(e.in.r, v)
		}
		e.on[v].needed = now
	}
	for v, t := range e.on {
		if now.Sub(t.needed) > tapSpare {
			t.close()
			delete(e.on, v)
		}
	}
	if len(e.on) == 0 {
		e.listener = listener{next: ts.NoTime}
		return
	}
	if e.listener.codec != codec {
		e.listener = listener{codec: codec, next: ts.NoTime}
	}
	e.listener.nth = nth
	e.listener.hear(u, func(n note) {
		for _, t := range e.on {
			t.hear(n)
		}
	})
}

// broke is called when the timeline does: what steps back in time now is something new.
func (e *taps) broke() {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, t := range e.on {
		t.broke = true
	}
}

// of is the tap for a voice, nil when there is none.
func (e *taps) of(v voice) *tap {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.on[v]
}

func (e *taps) close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.shut = true
	for v, t := range e.on {
		t.close()
		delete(e.on, v)
	}
}
