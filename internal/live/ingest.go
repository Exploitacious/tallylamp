package live

import (
	"context"
	"errors"
	"io"
	"slices"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/Exploitacious/tallylamp/internal/media/ts"
	"github.com/Exploitacious/tallylamp/internal/model"
)

const (
	// headStart is how old the first picture of a connection is taken to be. A
	// provider hands over what it had buffered, about 15 s, in the first 4 s, and
	// then sends in real time. Taking the first picture as "now" would put the
	// edge 11 s into the future once that has arrived.
	headStart = 15 * time.Second

	// openWait bounds one attempt to open the source: engines wait for their provider
	// before they answer, and hanging up means starting from nothing. Whoever waits for
	// the picture gives up sooner when there is something else to try (internal/play).
	openWait = 30 * time.Second
	// startWait bounds the whole way to the first segment while nothing comes, and
	// pictureWait while something comes that never becomes a picture.
	startWait   = 30 * time.Second
	pictureWait = 45 * time.Second
	// saysNo is how often in a row a source that has shown nothing yet may refuse or
	// break off before it is believed.
	saysNo = 2
	// silentWait is how long a connection that was playing may send nothing at all
	// before it is opened again, idleWait how long it may send only filler: an engine
	// that is looking for a better source does that, and hanging up would not help it.
	silentWait = 8 * time.Second
	idleWait   = 20 * time.Second
	// lostWait is how long a source that was playing may stay away in all.
	lostWait = 45 * time.Second
	// troubleAfter is when a stream that stopped coming is worth a word.
	troubleAfter = 4 * time.Second
	// goodWhile is how long a connection has to bring media before the next one is
	// opened without a growing pause.
	goodWhile = 5 * time.Second
	maxPause  = 4 * time.Second
)

var errStalled = errors.New("live: the source went quiet")

type state uint8

const (
	claiming state = iota // the line is being asked
	running
	ending // no new readers; the upstream is closed or about to be
	over   // nothing more will be written
)

// path is what happens to a stream between the source and the disk.
type path uint8

const (
	direct path = iota
	bySoftware
	byGPU
)

// ingest brings one source in. It owns the grant and the only upstream
// connection.
type ingest struct {
	r       *Reel
	key     string // the source; for the archive, the shelf
	past    *past  // set when it brings in a stretch from the archive
	src     model.SourceID
	channel string
	sh      *shelf
	cancel  context.CancelCauseFunc
	release func() // gives the line back, once
	since   time.Time

	// Guarded by Reel.mu.
	state   state
	readers int
	idle    *time.Timer
	first   int64 // number of its first segment, -1 before that
	last    int64
	err     error
	quality model.Quality
	path    path

	on     []*Reader                  // everybody who watches it
	needed atomic.Pointer[[2][]voice] // what they need made of Dolby sound, and of MP2

	taps taps

	troubled bool // the screens were told that the picture is gone

	// Used only by whoever adds segments, under shelf.writing.
	gap  bool          // the last segment could not be written
	late time.Duration // how far the edge is behind the clock
}

// detach takes a reader off an ingest. The caller holds mu.
func (r *Reel) detach(in *ingest, rd *Reader) {
	in.readers--
	in.on = slices.DeleteFunc(in.on, func(x *Reader) bool { return x == rd })
	in.gather()
	if in.readers > 0 || in.state != running {
		return
	}
	if in.first < 0 {
		r.halt(in, errIdle) // it never showed anything: nobody comes back to that
		return
	}
	in.idle = time.AfterFunc(r.cfg.Grace, func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if in.readers == 0 && in.state == running {
			r.halt(in, errIdle)
		}
	})
}

// brisk says whether everybody who waits for the first picture can begin with a piece that has no key picture: a TV
// takes it, and a browser does when the picture is made for it.
func (in *ingest) brisk(v ts.VideoInfo) bool {
	in.r.mu.Lock()
	defer in.r.mu.Unlock()
	return len(in.on) > 0 && !slices.ContainsFunc(in.on, func(rd *Reader) bool {
		made := rd.asked && in.r.cfg.FFmpeg != "" && !everybodys(v) && (v.Codec != ts.HEVC || !rd.ask.Caps.HEVC)
		return !rd.ask.Caps.TS && !made
	})
}

// gather collects which voices the readers need, for the taps. The caller holds mu.
func (in *ingest) gather() {
	var need [2][]voice
	for _, rd := range in.on {
		for i := range need {
			for _, v := range rd.voices(i == 1) {
				if !slices.Contains(need[i], v) {
					need[i] = append(need[i], v)
				}
			}
		}
	}
	in.needed.Store(&need)
}

func (in *ingest) voices(codec string) []voice {
	p := in.needed.Load()
	switch {
	case p == nil:
		return nil
	case codec == ts.MP2:
		return p[1]
	}
	return p[0]
}

// halt ends an ingest from outside. The caller holds mu.
func (r *Reel) halt(in *ingest, why error) {
	if in.state == running {
		in.state = ending
		r.wake()
	}
	in.cancel(why)
}

func (in *ingest) event(s Stage, err error) {
	in.r.cfg.OnEvent(Event{Source: in.src, Channel: in.channel, Stage: s, After: in.r.cfg.now().Sub(in.since), Err: err})
}

// run is the life of an ingest: pull until something ends it, give the line back
// as soon as the connection is closed, and only then finish the files. The line
// may come back even earlier, when a disk that takes its time holds up pull (see
// connect).
func (in *ingest) run(ctx context.Context, grant model.Grant, again func() (model.Grant, error)) {
	r := in.r
	f := newFeed(in)
	in.release = func() {}
	if grant != nil {
		in.take(grant)
	}
	var err error
	if in.past != nil {
		err = in.pullPast(ctx, f, again)
	} else {
		err = in.pull(ctx, f)
	}
	in.release()

	r.mu.Lock()
	in.state = max(in.state, ending)
	r.wake()
	r.mu.Unlock()
	f.close()
	in.taps.close()
	in.cancel(nil)

	if errors.Is(err, errIdle) || errors.Is(err, context.Canceled) {
		err = nil
	}
	in.sh.writing.Lock()
	in.sh.shut()
	in.sh.writing.Unlock()
	r.mu.Lock()
	in.state, in.err = over, err
	in.sh.writers--
	if r.ingests[in.key] == in {
		delete(r.ingests, in.key)
	}
	if r.onAir == in {
		r.onAir = nil
	}
	r.wake()
	r.mu.Unlock()
	r.log.Info("live ingest ended", "source", in.src, "why", kind(err))
	in.event(Ended, err)
}

// take makes a grant the one this ingest runs on. When it is revoked the ingest ends.
func (in *ingest) take(grant model.Grant) {
	over := make(chan struct{})
	in.release = sync.OnceFunc(func() {
		close(over)
		grant.Release()
	})
	in.r.wg.Go(func() {
		select {
		case <-grant.Revoked():
			in.r.mu.Lock()
			in.r.halt(in, ErrRevoked)
			in.r.mu.Unlock()
		case <-over:
		}
	})
}

// kind names an error for the log without its text, which may hold an address or
// a channel's name.
func kind(err error) string {
	for _, k := range []error{
		model.ErrLineBusy, model.ErrGone, model.ErrDenied, model.ErrUnavailable,
		ErrNoPicture, ErrRevoked, ErrLost, ErrNoConverter, ErrDisk, errStalled, io.EOF, io.ErrUnexpectedEOF,
	} {
		if errors.Is(err, k) {
			var no syscall.Errno
			if errors.As(err, &no) {
				return k.Error() + ": " + no.Error()
			}
			return k.Error()
		}
	}
	var no syscall.Errno
	switch {
	case err == nil:
		return "not needed any more"
	case errors.As(err, &no):
		return no.Error()
	}
	return "another error"
}

// pull keeps the source open until the ingest is ended or the source is given
// up. When it returns, no upstream connection is open.
func (in *ingest) pull(ctx context.Context, f *feed) error {
	r := in.r
	in.event(Opening, nil)
	pause := time.Duration(0)
	no := 0
	for {
		if err := sleep(ctx, pause); err != nil {
			return err
		}
		opened := r.cfg.now()
		err := in.connect(ctx, f, func(ctx context.Context) (io.ReadCloser, error) { return r.cfg.Open.OpenLive(ctx, in.src) })
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		if why := f.failure(); why != nil {
			return why
		}
		r.log.Info("live source interrupted", "source", in.src, "why", kind(err))
		in.trouble(f)
		started := in.started()
		media := f.media()
		if media.Sub(opened) > goodWhile {
			pause = 0 // it was fine for a while; go straight back
		}
		if !started {
			switch {
			case errors.Is(err, model.ErrGone), errors.Is(err, model.ErrDenied),
				errors.Is(err, model.ErrLineBusy): // the gate has waited for our own last stream already
				return err
			}
			if no++; no >= saysNo {
				return nothing(err)
			}
		}
		now := r.cfg.now()
		if started && now.Sub(media) > lostWait {
			return ErrLost
		}
		if !started && now.Sub(in.since) > startWait {
			return nothing(err)
		}
		pause = min(max(2*pause, 250*time.Millisecond), maxPause)
	}
}

// nothing is why a source is given up that never showed a picture.
func nothing(err error) error {
	if errors.Is(err, model.ErrUnavailable) {
		return err
	}
	return ErrNoPicture
}

func (in *ingest) started() bool {
	in.r.mu.Lock()
	defer in.r.mu.Unlock()
	return in.first >= 0
}

func sleep(ctx context.Context, d time.Duration) error {
	if d > 0 {
		t := time.NewTimer(d)
		defer t.Stop()
		select {
		case <-t.C:
		case <-ctx.Done():
		}
	}
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	return nil
}

// connect opens the source once and feeds what it sends until it ends, goes quiet
// or ctx is done. The connection is closed when it returns.
func (in *ingest) connect(life context.Context, f *feed, open func(context.Context) (io.ReadCloser, error)) error {
	ctx, cancel := context.WithCancelCause(life)
	defer cancel(nil)
	tooSlow := time.AfterFunc(openWait, func() { cancel(model.ErrUnavailable) })
	body, err := open(ctx)
	tooSlow.Stop()
	if err != nil {
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		return err
	}
	defer body.Close()
	// Closing the body is what gets a blocked Read to return. If the ingest is over
	// there will be no other connection, so the line is free from here on, even if
	// the last bytes are still on their way to the disk.
	stop := context.AfterFunc(ctx, func() {
		body.Close()
		if life.Err() != nil {
			in.release()
		}
	})
	defer stop()

	f.connected()
	done, gone := make(chan struct{}), make(chan struct{})
	defer func() { close(done); <-gone }()
	go func() { defer close(gone); in.guard(f, cancel, done) }()

	buf := make([]byte, 128<<10)
	for {
		n, err := body.Read(buf)
		if n > 0 {
			f.write(buf[:n])
		}
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		if err != nil {
			return err
		}
	}
}

// guard watches a connection that Read is blocked on.
func (in *ingest) guard(f *feed, cancel context.CancelCauseFunc, done <-chan struct{}) {
	t := time.NewTicker(200 * time.Millisecond)
	defer t.Stop()
	opened := in.r.cfg.now()
	asked := in.since
	if in.past != nil {
		asked = opened // it may have waited for the line, with something to watch in the meantime
	}
	for {
		select {
		case <-done:
			return
		case <-t.C:
		}
		f.tick()
		now := in.r.cfg.now()
		quiet := now.Sub(later(f.heard(), opened))
		idle := now.Sub(later(f.media(), opened))
		silent := silentWait
		if !in.started() {
			silent = startWait
		}
		in.trouble(f)
		switch {
		case f.failure() != nil:
			cancel(f.failure())
		case !in.started() && now.Sub(asked) > pictureWait:
			cancel(ErrNoPicture)
		case in.past != nil && in.whole():
			cancel(errWhole)
		case quiet > silent || idle > max(idleWait, silent):
			cancel(errStalled)
		}
	}
}

// trouble tells the screens when a picture that was there stopped coming, and
// when it is back. It is called by one goroutine at a time.
func (in *ingest) trouble(f *feed) {
	if !in.started() || in.past != nil { // the archive is ahead of whoever watches it
		return
	}
	gone := in.r.cfg.now().Sub(f.media()) > troubleAfter
	if gone == in.troubled {
		return
	}
	if in.troubled = gone; gone {
		in.event(Reconnecting, nil)
	} else {
		in.event(Picture, nil)
	}
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// publish is where every finished segment goes, direct or converted.
func (in *ingest) publish(k *cut, q *model.Quality) error {
	r := in.r
	first := !in.started()
	if in.past != nil && !in.place(k) {
		return nil // it is here already
	}
	if err := r.add(in, k, q); err != nil {
		r.log.Error("a live segment was lost", "source", in.src, "why", kind(err))
		return err
	}
	if first {
		r.log.Info("live picture", "source", in.src, "after", r.cfg.now().Sub(in.since).Round(time.Millisecond))
		in.event(Picture, nil)
	}
	return nil
}

// stamp decides when a segment was on air. Within a stretch that is media time
// alone, so a picture has one moment for good, whatever the network does. The
// clock on the wall has a say in two places only: at a break, and when the edge
// would otherwise be in the future; then the next segments start a little early,
// by a twentieth of their length, until it is not.
//
// The caller holds mu and shelf.writing.
func (in *ingest) stamp(k *cut, end time.Time, breaks bool) time.Time {
	if in.past != nil {
		if breaks && in.past.at.After(end) {
			return in.past.at
		}
		return end
	}
	now := in.r.cfg.now()
	at := end
	if breaks {
		if at = k.arrived.Add(-max(headStart, in.late)); at.Before(end) {
			at = end // time never runs backwards on a channel
		}
	} else if ahead := at.Add(ticks(k.dur)).Sub(now); ahead > 0 {
		at = at.Add(-min(ahead, ticks(k.dur)/20))
	}
	in.late = max(0, now.Sub(at.Add(ticks(k.dur))))
	return at
}
