package live

import (
	"errors"
	"io"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Exploitacious/tallylamp/internal/media/ts"
)

const (
	// queueLimit is how much input may wait for ffmpeg. Beyond it the machine is
	// too slow for this stream, and pictures are left out up to the next key.
	queueLimit = 32 << 20
	// defaultStuck is how long ffmpeg may take input and give nothing back.
	defaultStuck = 12 * time.Second
	// defaultFinish is how long it may take to finish when the input has ended.
	defaultFinish = 3 * time.Second
)

// converter sends one program through ffmpeg and cuts what comes back.
type converter struct {
	f     *feed
	how   path
	p     *process
	in    chan []byte
	size  atomic.Int64 // bytes in the queue
	skip  bool         // the queue was full; wait for a key picture
	held  []held       // the beginning, until some sound is there
	holds int          // and its size
	on    bool         // the beginning was sent

	picture, sound int64     // times of the last units sent
	again          time.Time // set while the source repeats what was sent, to when that has to end

	mu  sync.Mutex // guards the two below: the reader and tick use them
	out *ts.Demuxer
	cut *cutter

	sentAt, gotAt atomic.Int64
	started       time.Time
	idle          sync.WaitGroup
}

func startConverter(f *feed, n needs, how path) (*converter, error) {
	gpu := ""
	if how == byGPU {
		gpu = f.in.r.cfg.GPU
	}
	p, err := start(f.in.r.cfg.FFmpeg, liveArgs(n, gpu))
	if err != nil {
		return nil, err
	}
	c := &converter{f: f, how: how, p: p, in: make(chan []byte, 8192), started: f.now(), skip: true,
		picture: ts.NoTime, sound: ts.NoTime}
	c.out = ts.NewDemuxer(converted{c})
	c.cut = newCutter(c.out, f.now, f.publish)
	c.cut.tap = &f.in.taps
	c.in <- f.prog.Tables(true, true)
	c.idle.Go(c.writeInput)
	c.idle.Go(c.readOutput)
	return c, nil
}

// converted passes what ffmpeg puts out to the cutter.
type converted struct{ c *converter }

func (h converted) Program(p *ts.Program) { h.c.cut.Program(p) }
func (h converted) Unit(u *ts.Unit)       { h.c.cut.Unit(u) }

// send queues a unit. It never blocks: the upstream connection must keep
// draining whatever ffmpeg does.
func (c *converter) send(u *ts.Unit, starts bool) {
	if u.Kind == ts.Extra || c.repeated(u) {
		return
	}
	if starts || c.f.keyless {
		c.skip = c.size.Load() > queueLimit/2
	}
	if c.skip {
		return
	}
	if u.Kind == ts.Video {
		c.picture = u.DTS
	} else if u.Kind == ts.Audio && u.PTS != ts.NoTime {
		c.sound = u.PTS
	}
	if c.on {
		c.queue(append([]byte(nil), u.Raw...))
		return
	}
	// ffmpeg looks at the first moments to find out what it gets. Sound can be a
	// second late in the stream, so it goes first here.
	c.held = append(c.held, hold(u))
	c.holds += len(u.Raw)
	late := u.Kind == ts.Video && u.DTS != ts.NoTime && u.DTS-c.held[0].dts >= audioWait
	if c.f.prog.Audio != nil && u.Kind != ts.Audio && !late && len(c.held) < 500 && c.holds < queueLimit/2 {
		return
	}
	c.on = true
	for _, sound := range []bool{true, false} {
		for _, h := range c.held {
			if (h.kind == ts.Audio) == sound {
				c.queue(h.raw)
			}
		}
	}
	c.held = nil
}

// repeated leaves out what ffmpeg already got when a source starts over (compare
// cutter). ffmpeg still knows the last pictures, so it can go on right after them
// without waiting for a key picture.
func (c *converter) repeated(u *ts.Unit) bool {
	switch {
	case u.Kind == ts.Audio:
		return c.sound != ts.NoTime && u.PTS != ts.NoTime && u.PTS <= c.sound && c.sound-u.PTS < maxRepeat
	case u.Kind != ts.Video || u.DTS == ts.NoTime || c.picture == ts.NoTime:
		return !c.again.IsZero()
	}
	d := u.DTS - c.picture
	if c.again.IsZero() {
		if d > -maxBack && d <= maxHole {
			return false
		}
		if d > 0 || d < -maxRepeat {
			c.skip, c.sound = true, ts.NoTime // another timeline; start at its first key picture
			return false
		}
		c.again = c.f.now().Add(repeatWait)
	}
	if d <= 0 && d >= -maxRepeat && c.f.now().Before(c.again) {
		return true
	}
	if c.again = (time.Time{}); d <= 0 || d > second/5 {
		c.skip, c.sound = true, ts.NoTime
	}
	return false
}

// queue hands bytes to the goroutine that writes them.
func (c *converter) queue(b []byte) {
	select {
	case c.in <- b:
		c.sentAt.Store(c.f.now().UnixNano())
		if c.size.Add(int64(len(b))) > queueLimit {
			c.skip = true
			c.f.in.r.log.Warn("converting is slower than the stream; leaving pictures out", "source", c.f.in.src)
		}
	default:
		c.skip = true
	}
}

func (c *converter) writeInput() {
	defer c.p.stdin.Close()
	broken := false
	for b := range c.in {
		c.size.Add(-int64(len(b)))
		if broken {
			continue // keep emptying the queue; dead() tells the feed
		}
		if _, err := c.p.stdin.Write(b); err != nil {
			broken = true
		}
	}
}

func (c *converter) readOutput() {
	defer c.p.stdout.Close()
	buf := make([]byte, 128<<10)
	for {
		n, err := c.p.stdout.Read(buf)
		if n > 0 {
			c.gotAt.Store(c.f.now().UnixNano())
			c.mu.Lock()
			c.out.Write(buf[:n])
			c.mu.Unlock()
		}
		if err != nil {
			if !errors.Is(err, io.EOF) && !errors.Is(err, os.ErrClosed) {
				c.f.in.r.log.Warn("reading from ffmpeg failed", "err", err)
				c.p.kill()
			}
			break
		}
	}
	c.mu.Lock()
	c.out.Flush()
	c.cut.flush()
	c.mu.Unlock()
}

// tick kills a converter that takes input and gives nothing back.
func (c *converter) tick() {
	c.mu.Lock()
	if !c.p.ended() {
		c.cut.tick()
	}
	c.mu.Unlock()
	now := c.f.now()
	sent, got := time.Unix(0, c.sentAt.Load()), time.Unix(0, c.gotAt.Load())
	if c.gotAt.Load() == 0 {
		got = c.started
	}
	if now.Sub(got) > c.f.in.r.cfg.stuck && sent.After(got) {
		c.f.in.r.log.Warn("ffmpeg is stuck and gets killed", "source", c.f.in.src)
		c.p.kill()
	}
}

func (c *converter) dead() bool { return c.p.ended() }

// close ends the input, takes the last output and makes sure the process is gone.
func (c *converter) close() {
	died := c.p.ended()
	close(c.in)
	err := c.p.wait(c.f.in.r.cfg.finish)
	c.idle.Wait()
	if died || err != nil {
		c.f.in.r.log.Warn("ffmpeg ended early", "source", c.f.in.src, "gpu", c.how == byGPU, "err", err)
		c.f.in.r.log.Debug("ffmpeg said", "text", c.p.notes.String())
	}
}
