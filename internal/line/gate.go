package line

import (
	"context"
	"errors"
	"io"
	"net"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

const (
	retryAfter = time.Second // before asking once more when somebody unseen seems to be on the line

	// quietFor is how long a stream that the engine ended stays down before we open
	// it again in the TV app's name. Whoever it was ended for has to get that long to
	// come on, because opening ends what they opened. A TV app that is refused tries
	// again after 1 to 3 s, and the engine holds a request for 3 s. The picture does
	// not stop: a channel has more than that ready, and so has a film.
	quietFor = 6 * time.Second
	// quietAfterEnd is the same after a program from the archive that ended in an
	// orderly way: that is how it ends when it is over, and it may have been cut short.
	quietAfterEnd = 2 * time.Second
	// firmFor is how long after an adult took the line from another app we keep out of
	// its reach: its app goes on trying to come back, and would succeed. Not longer, because
	// for a person in front of the TV it is a TV that does not work.
	firmFor = 2 * time.Minute
)

// tailSteps are the pauses between requests while a stream of ours is on its way out. The
// engine learns that we hung up when it next writes to us, and it turns everybody away
// until then: a moment for a film, a second or so for a request that was given up before the
// provider had answered it, a few seconds for a channel. The last one goes on until tailFor is over.
var tailSteps = []time.Duration{200 * time.Millisecond, 200 * time.Millisecond, 300 * time.Millisecond, 400 * time.Millisecond, 600 * time.Millisecond,
	800 * time.Millisecond, 1200 * time.Millisecond}

// grant is permission to hold one upstream connection, and the hold on whatever
// was opened under it: when the grant ends, the connection does too, whether or
// not its holder behaves.
type grant struct {
	line    *Line
	id      string
	claim   model.Claim
	at      time.Time
	revoked chan struct{}
	release sync.Once
	turn    chan struct{} // held while something is being opened
	firm    bool          // not opened in the TV app's name, unless that was let in since
	taking  bool          // from another app, which has to be stopped first
	swept   bool          // what nobody watches has been looked for once more

	mu     sync.Mutex
	reason string
	dead   bool               // nothing more may be opened
	cancel context.CancelFunc // of the opening under way
	opened *body
	conns  map[*conn]struct{} // every network connection made under it that is still open
	owned  bool               // the opener hands over its connections, so conns is all there is

	// Owned by the line's goroutine.
	viewers   []model.Viewer
	private   bool // whoever was on it last watched privately, which holds when they are gone (beside.go)
	recording *model.LineRecording
	yield     bool
	step      model.LineStep
	asked     time.Time // when the last request went out
	bytes     time.Time // when the first bytes for it came
	trace     trace     // our streams as the engine may list them
	turned    int       // how often this opening was turned away because of the last one's tail
	lost      bool      // another app got the line from the engine
	lingers   bool      // its end could not be seen

	let atomic.Bool // the app that a firm stream was taken from may have the line again
}

// kept: out of the reach of the TV app.
func (g *grant) kept() bool { return g.firm && !g.let.Load() }

func (g *grant) ID() string               { return g.id }
func (g *grant) Revoked() <-chan struct{} { return g.revoked }

// Reason is the sentence for the holder's screen, once Revoked is closed.
func (g *grant) Reason() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.reason
}

// Release gives the line back. It closes anything still open first, so a holder
// that forgets cannot leave a connection behind. Calling it again does nothing.
func (g *grant) Release() {
	g.release.Do(func() {
		g.line.do(func() { g.line.leaving(g) })
		if g.shut(cutWait) {
			g.line.do(func() { g.line.freed(g) })
			return
		}
		g.line.do(func() { g.line.stuck(g) })
	})
}

// end revokes: no new openings, the one under way is cancelled, and what is open
// is left to the holder to finish with.
func (g *grant) end(reason string) {
	g.mu.Lock()
	g.reason, g.dead = reason, true
	if g.cancel != nil {
		g.cancel()
	}
	g.mu.Unlock()
	close(g.revoked)
}

// shut closes what is open and returns once it is known to be gone. When the
// opener hands over its connections that takes no time and nobody's word for it:
// they are closed here, and one that is made later is closed before it is used.
// Otherwise the only proof is that Close and the opening under way have returned.
// It gives up at the limit and says so; whoever asked must not take the line for free then.
func (g *grant) shut(limit time.Duration) (gone bool) {
	g.mu.Lock()
	g.dead = true
	if g.cancel != nil {
		g.cancel()
	}
	b, owned := g.opened, g.owned
	conns := make([]*conn, 0, len(g.conns))
	for c := range g.conns {
		conns = append(conns, c)
	}
	g.mu.Unlock()
	for _, c := range conns {
		_ = c.Close() // the connection is given up either way; only that it is closed counts
	}
	settled := make(chan struct{})
	go func() {
		defer close(settled)
		if b != nil {
			b.Close()
		}
		// An opening under way ends with its context. Until it has, the provider may
		// still be about to answer it.
		g.turn <- struct{}{}
		<-g.turn
	}()
	t := time.NewTimer(limit)
	defer t.Stop()
	select {
	case <-settled:
		return true
	case <-t.C:
		return owned
	}
}

// gone waits for what shut could not see the end of.
func (g *grant) gone() {
	g.mu.Lock()
	b := g.opened
	g.mu.Unlock()
	if b != nil {
		b.Close()
	}
	g.turn <- struct{}{}
	<-g.turn
}

// conn is a network connection that belongs to a grant.
type conn struct {
	net.Conn
	grant *grant
	once  sync.Once
	err   error
}

func (c *conn) Close() error {
	c.once.Do(func() {
		c.err = c.Conn.Close()
		c.grant.mu.Lock()
		delete(c.grant.conns, c)
		c.grant.mu.Unlock()
	})
	return c.err
}

// hold is model.Hold: a connection made for an opening under this grant.
func (g *grant) hold(c net.Conn) (net.Conn, error) {
	h := &conn{Conn: c, grant: g}
	g.mu.Lock()
	dead := g.dead
	if g.owned = true; !dead {
		g.conns[h] = struct{}{}
	}
	g.mu.Unlock()
	if dead {
		_ = c.Close() // nothing was sent on it
		return nil, ErrRevoked
	}
	return h, nil
}

// ---- who gives way to whom ----

// givesWay is docs/LINE.md rules 1, 3, 7 and 13. A recording that takes is a must-have
// one: it needs no grown-up to stop people here, and never stops anything else.
func (g *grant) givesWay(c model.Claim) bool {
	if c.Priority == model.PriFetch {
		return false
	}
	if g.recording != nil {
		return c.Take && c.Who.Adult || g.yieldsToFirst(c)
	}
	if g.claim.Priority == model.PriFetch || g.yield || len(g.othersThan(c.Who)) == 0 {
		return true
	}
	return c.Take && (c.Priority == model.PriRecording || g.canBeTakenBy(c.Who)) || g.yieldsToFirst(c)
}

// canBeTakenBy: an adult may, after confirming, and anyone may stop themselves on
// another screen. One that comes first stands in the middle of the house, whoever's profile is on it,
// so only a grown-up ends that.
func (g *grant) canBeTakenBy(who model.Viewer) bool {
	if who.Adult {
		return true
	}
	if g.recording != nil || who.Profile == "" || g.first(who) != nil {
		return false
	}
	return !slices.ContainsFunc(g.othersThan(who), func(v model.Viewer) bool { return v.Profile != who.Profile })
}

func (g *grant) othersThan(who model.Viewer) []model.Viewer {
	return slices.DeleteFunc(slices.Clone(g.viewers), func(v model.Viewer) bool {
		return who.Screen != "" && v.Screen == who.Screen
	})
}

func (g *grant) until() time.Time {
	if g.recording != nil {
		return g.recording.Until
	}
	return time.Time{}
}

// ---- the gate ----

// Gate wraps the only thing that can open provider media. Everything it opens is
// tied to the current grant for that source, one connection at a time.
func (l *Line) Gate(o model.Opener) model.Opener {
	if h, ok := o.(model.HouseOpener); ok {
		l.do(func() { l.door.opener = h })
	}
	return gate{l, o}
}

type gate struct {
	line *Line
	to   model.Opener
}

// opening is one way of opening something, at whichever door.
type opening func(context.Context, model.Opener) (io.ReadCloser, error)

// ending says what it means when a stream ends without our doing, after n bytes: how
// long to leave the line to whoever it may have been ended for.
type ending func(n int64, err error) time.Duration

// A channel does not end by itself.
func channelEnded(int64, error) time.Duration { return quietFor }

func programEnded(_ int64, err error) time.Duration {
	if errors.Is(err, io.EOF) {
		return quietAfterEnd
	}
	return quietFor
}

func (t gate) OpenLive(ctx context.Context, id model.SourceID) (io.ReadCloser, error) {
	return t.open(ctx, id, channelEnded, func(ctx context.Context, o model.Opener) (io.ReadCloser, error) { return o.OpenLive(ctx, id) })
}

func (t gate) OpenCatchup(ctx context.Context, id model.SourceID, start time.Time, dur time.Duration) (io.ReadCloser, error) {
	return t.open(ctx, id, programEnded, func(ctx context.Context, o model.Opener) (io.ReadCloser, error) {
		return o.OpenCatchup(ctx, id, start, dur)
	})
}

func (t gate) OpenFilm(ctx context.Context, id model.SourceID, ext string, from int64) (*model.Range, error) {
	var got model.Range
	fileEnded := func(n int64, _ error) time.Duration {
		if got.Total >= 0 && n >= got.Total-got.Start {
			return 0 // that was all of it
		}
		return quietFor
	}
	b, err := t.open(ctx, id, fileEnded, func(ctx context.Context, o model.Opener) (io.ReadCloser, error) {
		r, err := o.OpenFilm(ctx, id, ext, from)
		if err != nil {
			return nil, err
		}
		got = *r
		return r.Body, nil
	})
	if err != nil {
		return nil, err
	}
	got.Body = b
	return &got, nil
}

func (t gate) open(ctx context.Context, id model.SourceID, end ending, do opening) (io.ReadCloser, error) {
	g := t.line.current.Load()
	if g == nil || g.claim.Source != id {
		return nil, ErrNoGrant
	}
	return g.open(ctx, t.to, end, do)
}

// open runs one opening under the grant. A second one (a seek) ends the one
// before it and waits for it to be gone.
func (g *grant) open(ctx context.Context, to model.Opener, end ending, do opening) (io.ReadCloser, error) {
	g.mu.Lock()
	if g.cancel != nil {
		g.cancel()
	}
	g.mu.Unlock()
	select {
	case g.turn <- struct{}{}:
	case <-g.revoked:
		return nil, ErrRevoked
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-g.turn }()

	octx, cancel := context.WithCancel(model.WithHold(ctx, g.hold))
	g.mu.Lock()
	if g.dead {
		g.mu.Unlock()
		cancel()
		return nil, ErrRevoked
	}
	last := g.opened
	g.cancel = cancel
	g.mu.Unlock()
	if last != nil {
		last.Close()
	}

	rc, asTV, err := g.attempt(octx, to, do)

	g.mu.Lock()
	g.cancel = nil
	if err == nil && !g.dead {
		b := &body{ReadCloser: rc, grant: g, ctx: octx, cancel: cancel, asTV: asTV, end: end}
		g.opened = b
		g.mu.Unlock()
		return b, nil
	}
	dead := g.dead
	g.mu.Unlock()
	g.line.do(func() { g.line.gaveUp(g) })
	if rc != nil {
		rc.Close()
	}
	cancel()
	if !errors.Is(err, model.ErrLineBusy) {
		g.line.hangUp() // the request was out, and the provider may still be about to answer it
	}
	if dead && !errors.Is(err, ErrTaken) {
		return nil, ErrRevoked
	}
	return nil, err
}

// attempt retries only the one refusal worth retrying: the provider says it is
// in use although nobody here is using it. That is how the tail of our own last stream
// looks, and it is waited for without a word; see Line.turnedAway.
func (g *grant) attempt(ctx context.Context, to model.Opener, do opening) (rc io.ReadCloser, asTV bool, err error) {
	for try := 1; ; try++ {
		door, asTV, err := g.door(ctx, to)
		if err != nil {
			return nil, false, err
		}
		g.stepped(model.StepOpening)
		rc, err := do(ctx, door)
		if err == nil || !errors.Is(err, model.ErrLineBusy) {
			return rc, asTV, err
		}
		pause := time.Duration(0)
		g.line.do(func() { pause = g.line.turnedAway(g) })
		if pause <= 0 {
			return nil, false, err
		}
		t := time.NewTimer(pause)
		select {
		case <-t.C:
		case <-ctx.Done():
			t.Stop()
			return nil, false, err
		}
	}
}

// door decides in whose name to open. In the TV app's, the engine ends our stream
// when that app wants something, which is what docs/LINE.md rule 5 asks for. But the
// engine would just as well end the app's stream for ours, so nothing is opened there
// before the engine said that nobody else is on; after it ended a stream of ours,
// not before whoever that was for had time to appear. When the engine does not
// answer, our own name is the one that cannot hurt anybody.
func (g *grant) door(ctx context.Context, to model.Opener) (door model.Opener, asTV bool, err error) {
	var tv model.Opener
	if h, ok := to.(model.HouseOpener); ok && !g.kept() {
		tv = h.AsTV()
	}
	if tv == nil {
		g.line.tidy(ctx, true)
		return to, false, nil
	}
	for {
		known, wait, err := g.line.clearFor(ctx, g)
		switch {
		case err != nil:
			return nil, false, err
		case wait <= 0 && known:
			g.line.tidy(ctx, false) // clearFor has just looked
			return tv, true, nil
		case wait <= 0:
			return to, false, nil
		}
		t := time.NewTimer(min(wait, time.Second))
		select {
		case <-t.C:
		case <-g.revoked:
			t.Stop()
			return nil, false, ErrRevoked
		case <-ctx.Done():
			t.Stop()
			return nil, false, ctx.Err()
		}
	}
}

func (g *grant) stepped(s model.LineStep) {
	g.line.do(func() {
		if g.line.holder != g {
			return
		}
		if g.step != model.StepBytes {
			g.step = s
		}
		if s == model.StepOpening {
			g.trace.opening(time.Now())
			if g.bytes.IsZero() {
				g.asked = time.Now()
			}
		} else {
			g.trace.opened(time.Now())
			if g.bytes.IsZero() {
				g.bytes = time.Now()
			}
		}
		if t := g.line.take; t != nil && t.grant == g && t.at.IsZero() {
			t.at = time.Now().Add(headStart)
		}
		if s == model.StepBytes {
			g.line.refused, g.line.cut, g.turned = time.Time{}, time.Time{}, 0
		}
	})
}

// body is an open upstream connection that knows its grant.
type body struct {
	io.ReadCloser
	grant  *grant
	ctx    context.Context
	cancel context.CancelFunc
	asTV   bool // the engine may end it for another app
	end    ending
	n      int64
	first  sync.Once
	ended  sync.Once
	closed sync.Once
	err    error
}

func (b *body) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if n > 0 {
		b.first.Do(func() {
			b.grant.stepped(model.StepBytes)
			if b.asTV { // in our own name it says nothing about an app that is only just coming on
				b.grant.line.do(func() { b.grant.line.awaited = time.Time{} })
			}
		})
	}
	b.n += int64(n)
	if err != nil && b.asTV && b.ctx.Err() == nil { // not our doing: Close and a changed mind end ctx first
		b.ended.Do(func() {
			if quiet := b.end(b.n, err); quiet > 0 {
				b.grant.line.do(func() { b.grant.line.wasCut(b.grant, quiet) })
			}
		})
	}
	return n, err
}

func (b *body) Close() error {
	b.closed.Do(func() {
		b.cancel()
		b.err = b.ReadCloser.Close()
		b.grant.line.hangUp()
		b.grant.mu.Lock()
		if b.grant.opened == b {
			b.grant.opened = nil
		}
		b.grant.mu.Unlock()
	})
	return b.err
}
