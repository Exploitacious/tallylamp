package panel

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"
)

// errBusy is the panel refusing a connection because the line is in use.
var errBusy = errors.New("every connection is in use")

// Connection kinds.
const (
	KindLive      = "live"
	KindMovie     = "movie"
	KindSeries    = "series"
	KindTimeshift = "timeshift"
)

// Conn is one open media connection.
type Conn struct {
	ID       string    `json:"id"`
	Kind     string    `json:"kind"`
	Source   string    `json:"source"`         // "live:1001", "movie:100001", "episode:30001001"
	File     int       `json:"file,omitempty"` // of a film or an episode: the provider's number of the file that goes out
	Account  string    `json:"account"`
	Client   string    `json:"client,omitempty"` // user agent, or the outside app's name
	Addr     string    `json:"addr,omitempty"`
	External bool      `json:"external,omitempty"` // an outside app held by /_panel/hold
	Shared   bool      `json:"shared,omitempty"`   // reads the same upstream as another, as Dispatcharr does
	Since    time.Time `json:"since"`
	Bytes    int64     `json:"bytes"`
	Moved    time.Time `json:"moved"`           // when the last bytes went out; for a held one, when it was taken
	Over     bool      `json:"over,omitempty"`  // only the stats still list it, as Dispatcharr's do for a film that has ended
	Gone     bool      `json:"gone,omitempty"`  // its client has hung up and this side has not noticed yet (Timing.Release)
	Empty    bool      `json:"empty,omitempty"` // it noticed, and is about to give the connection back

	cancel context.CancelCauseFunc
}

// Event is one line of the panel's log.
type Event struct {
	At      time.Time `json:"at"`
	Event   string    `json:"event"` // open, gone, close, overlap, handover, violation, refused, hold, release, fault
	Kind    string    `json:"kind,omitempty"`
	Source  string    `json:"source,omitempty"`
	File    int       `json:"file,omitempty"`
	Account string    `json:"account,omitempty"`
	Client  string    `json:"client,omitempty"`
	Holder  string    `json:"holder,omitempty"` // source that had the line
	Ms      int64     `json:"ms,omitempty"`
}

// Counters summarize what happened since the last reset.
type Counters struct {
	Opens int `json:"opens"`
	// Overlaps counts requests from the main account that arrived while it
	// still held the line. A clean handover closes first and never overlaps by
	// more than the time it takes to notice the close.
	Overlaps int `json:"overlaps"`
	// Violations counts overlaps still standing after the grace period: a
	// second upstream connection.
	Violations int `json:"violations"`
	// Refusals counts requests turned away because the line stayed busy.
	Refusals int `json:"refusals"`
}

const logSize = 500

// line is the provider's connection limit.
type line struct {
	mu      sync.Mutex
	max     int
	main    string // the account under test; only its overlaps are violations
	limited string // the account whose streams end when it opens another, "" for none
	active  []*Conn
	over    []*Conn // only the stats list them
	queued  []*Conn // outside apps that take the next free connection
	changed chan struct{}
	count   Counters
	log     []Event
}

func newLine(max int, main string) *line {
	return &line{max: max, main: main, changed: make(chan struct{})}
}

func (l *line) note(e Event) {
	e.At = time.Now()
	l.log = append(l.log, e)
	if len(l.log) > logSize {
		l.log = slices.Delete(l.log, 0, len(l.log)-logSize)
	}
}

// hungUp: the client of a connection is gone, and nobody here knows it yet.
func (l *line) hungUp(c *Conn) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if slices.Contains(l.active, c) {
		c.Gone = true
		l.note(Event{Event: "gone", Kind: c.Kind, Source: c.Source, Account: c.Account, Client: c.Client})
		l.wake()
	}
}

// noticed: it is known, and the channel is being shut down with nobody on it.
func (l *line) noticed(c *Conn) {
	l.mu.Lock()
	c.Empty = true
	l.mu.Unlock()
}

// ours: the connection is Tallylamp's, in whichever account's name.
func (l *line) ours(c *Conn) bool {
	return !c.External && (c.Account == l.main || strings.HasPrefix(c.Client, "Tallylamp"))
}

// makeRoom ends the limited account's other streams for a new one of its own, except on
// the same live channel, which counts once. It needs l.mu.
func (l *line) makeRoom(c *Conn) {
	if l.limited == "" || c.Account != l.limited {
		return
	}
	for _, a := range l.active {
		if a.Account == c.Account && !(a.Kind == KindLive && c.Kind == KindLive && a.Source == c.Source) {
			l.note(Event{Event: "evict", Kind: a.Kind, Source: a.Source, Account: a.Account, Client: a.Client, Holder: c.Client})
			if a.cancel != nil {
				a.cancel(errCut)
			}
		}
	}
}

// used counts connections that take a slot.
func (l *line) used() int {
	n := 0
	for _, c := range l.active {
		if !c.Shared {
			n++
		}
	}
	return n
}

func (l *line) wake() {
	close(l.changed)
	l.changed = make(chan struct{})
}

// sharable reports whether a live request can ride an outside app's stream.
// The account under test never shares with itself: it must not open twice.
func (l *line) sharable(c *Conn) bool {
	if c.Kind != KindLive {
		return false
	}
	found := false
	for _, a := range l.active {
		if a.Account == c.Account && !a.External && l.limited != c.Account || l.ours(a) && l.ours(c) {
			return false
		}
		found = found || (a.Kind == KindLive && a.Source == c.Source)
	}
	return found
}

// open takes a connection, waiting up to wait for one to free. An overlap by
// the main account that outlasts grace is recorded as a violation. One whose client has
// hung up overlaps with nobody: it is only in the way, and a request that does not
// wait is refused at once.
func (l *line) open(ctx context.Context, c *Conn, grace, wait time.Duration, share bool) error {
	start := time.Now()
	wait = max(wait, grace)
	overlapped, violated := false, false
	l.mu.Lock()
	l.makeRoom(c)
	l.mu.Unlock()
	for {
		l.mu.Lock()
		event := Event{Kind: c.Kind, Source: c.Source, File: c.File, Account: c.Account, Client: c.Client}
		shared := share && l.sharable(c)
		if shared || l.used() < l.max {
			c.Shared = shared
			c.Since = time.Now()
			l.active = append(l.active, c)
			l.count.Opens++
			event.Event = "open"
			if overlapped {
				event.Event, event.Ms = "handover", time.Since(start).Milliseconds()
			}
			l.note(event)
			l.mu.Unlock()
			return nil
		}
		same := l.ours(c) && slices.ContainsFunc(l.active, func(a *Conn) bool { return !a.Gone && l.ours(a) })
		event.Holder = l.active[0].Source
		if same && !overlapped {
			overlapped = true
			l.count.Overlaps++
			event.Event = "overlap"
			l.note(event)
		}
		if same && !violated && time.Since(start) >= grace {
			violated = true
			l.count.Violations++
			event.Event = "violation"
			l.note(event)
		}
		if time.Since(start) >= wait || c.Kind != KindLive && !slices.ContainsFunc(l.active, func(a *Conn) bool { return !a.Gone }) {
			l.count.Refusals++
			event.Event, event.Ms = "refused", time.Since(start).Milliseconds()
			l.note(event)
			l.mu.Unlock()
			return errBusy
		}
		changed := l.changed
		l.mu.Unlock()

		next := start.Add(wait)
		if same && !violated && start.Add(grace).Before(next) {
			next = start.Add(grace)
		}
		timer := time.NewTimer(time.Until(next))
		select {
		case <-changed:
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		}
		timer.Stop()
	}
}

// close releases a connection. It is safe to call twice.
func (l *line) close(c *Conn) {
	l.mu.Lock()
	defer l.mu.Unlock()
	i := slices.Index(l.active, c)
	if i < 0 {
		return
	}
	l.active = slices.Delete(l.active, i, i+1)
	l.note(Event{Event: "close", Kind: c.Kind, Source: c.Source, Account: c.Account, Client: c.Client, Ms: time.Since(c.Since).Milliseconds()})
	for len(l.queued) > 0 && l.used() < l.max {
		next := l.queued[0]
		l.queued = l.queued[1:]
		next.Since = time.Now()
		l.active = append(l.active, next)
		l.note(Event{Event: "hold", Kind: next.Kind, Source: next.Source, Account: next.Account, Client: next.Client})
	}
	l.wake()
}

// hold gives an outside app a connection. With queue set, a busy line makes it
// the next holder; otherwise it is refused.
func (l *line) hold(c *Conn, share, queue bool) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	c.External = true
	if c.Moved.IsZero() {
		c.Moved = time.Now()
	}
	if c.Over {
		l.over = append(l.over, c)
		return nil
	}
	switch {
	case share && l.sharable(c):
		c.Shared = true
	case l.used() >= l.max && queue:
		l.queued = append(l.queued, c)
		return nil
	case l.used() >= l.max:
		return errBusy
	}
	c.Since = time.Now()
	if c.Moved.Before(c.Since) {
		c.Since = c.Moved
	}
	l.active = append(l.active, c)
	l.note(Event{Event: "hold", Kind: c.Kind, Source: c.Source, Account: c.Account, Client: c.Client})
	l.wake()
	return nil
}

// cut ends connections that match, as a provider or an admin would: outside
// holds and what nobody reads any more are dropped at once, streams are cancelled and
// close themselves.
func (l *line) cut(match func(*Conn) bool, cause error) int {
	l.mu.Lock()
	l.queued = slices.DeleteFunc(l.queued, match)
	l.over = slices.DeleteFunc(l.over, match)
	var hit []*Conn
	for _, c := range l.active {
		if match(c) {
			hit = append(hit, c)
		}
	}
	for _, c := range hit {
		l.note(Event{Event: "release", Kind: c.Kind, Source: c.Source, Account: c.Account, Client: c.Client})
	}
	l.mu.Unlock()
	for _, c := range hit {
		if c.cancel != nil {
			c.cancel(cause)
		}
		if c.External || c.Gone {
			l.close(c)
		}
	}
	return len(hit)
}

// add counts bytes sent on a connection.
func (l *line) add(c *Conn, n int) {
	l.mu.Lock()
	c.Bytes += int64(n)
	c.Moved = time.Now()
	l.mu.Unlock()
}

// snapshot copies the state for reading.
func (l *line) snapshot() (active []Conn, count Counters, log []Event) {
	l.mu.Lock()
	defer l.mu.Unlock()
	active = make([]Conn, 0, len(l.active))
	for _, c := range l.active {
		cp := *c
		cp.cancel = nil
		active = append(active, cp)
	}
	// Never nil: the state is read as JSON arrays.
	return active, l.count, append([]Event{}, l.log...)
}

// ended are the streams only the stats still list.
func (l *line) ended() []Conn {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]Conn, 0, len(l.over))
	for _, c := range l.over {
		out = append(out, *c)
	}
	return out
}

// reset clears counters and the log and drops outside holds.
func (l *line) reset() {
	l.cut(func(c *Conn) bool { return c.External }, errors.New("panel reset"))
	l.mu.Lock()
	defer l.mu.Unlock()
	l.count, l.log, l.queued = Counters{}, nil, nil
}
