// Package line decides who may use the one provider connection. It is a state
// machine with a single goroutine that owns every bit of state; callers send it
// work and read published copies. It opens nothing itself: Gate wraps the
// upstream opener so that nothing can be opened without a grant, and nothing
// stays open after one ends. The rules are in docs/LINE.md.
package line

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

const (
	letGo      = 3 * time.Second        // a revoked holder has this long to release
	cutWait    = time.Second            // and closing its connection for it may take this long
	headStart  = 300 * time.Millisecond // our request is out this long before another app is stopped
	lookFor    = 800 * time.Millisecond // a claim waits this long for the engine's view
	lookLimit  = 4 * time.Second        // one question to the engine
	lookAgain  = 300 * time.Millisecond // before it is asked again who is coming on
	stopLimit  = 5 * time.Second        // stopping another app's stream
	freshFor   = 6 * time.Second        // a view this young is good enough to grant on
	staleAfter = 30 * time.Second       // a view this old says nothing
	claimLimit = 8 * time.Second        // a claim passed over again and again is refused after this
	careIdle   = 5 * time.Second        // how often to look while someone cares
	careHeld   = 15 * time.Second       // the same, while we have the line ourselves
	echoFor    = 30 * time.Second       // the engine may list our stream this long after it ended
	emptyFor   = 2 * time.Minute        // and this long with nobody on it, when it waits before it closes a channel
	comingFor  = 3 * time.Second        // a stream with nobody on it for longer is one that somebody left
	tailFor    = 8 * time.Second        // the provider may count a stream this long after we hung up
	tellFor    = time.Second            // to tell the engine that it is over; an opening may be waiting
	refusedFor = 15 * time.Second       // how long a refusal by the provider is remembered
	keepEnds   = 8                      // how many ended grants Status remembers
	mayEvery   = 30 * time.Second       // how often background work is checked against its hours
)

var (
	// ErrClosed is returned once the line has shut down.
	ErrClosed = errors.New("line: closed")
	// ErrSuperseded is returned to a claim that the same screen replaced with a newer one.
	ErrSuperseded = errors.New("line: replaced by a newer request from the same screen")
	// ErrNoGrant is returned by the gate when nobody was allowed to open this source.
	ErrNoGrant = errors.New("line: no grant for this source")
	// ErrRevoked is returned by the gate when the grant has ended.
	ErrRevoked = errors.New("line: the grant has ended")
	// ErrTaken is returned by the gate when another app turned out to have the line. The
	// grant is over.
	ErrTaken = fmt.Errorf("line: another app has it: %w", model.ErrLineBusy)
)

type phase int

const (
	idle    phase = iota // no grant of ours exists
	held                 // one holder
	closing              // the holder was told to stop and has not let go yet
)

// request is a claim that has not been answered.
type request struct {
	claim  model.Claim
	ctx    context.Context
	at     time.Time
	won    bool         // the holder was told to stop for it: it is next, whoever comes now
	asked  bool         // the engine was asked on its behalf
	lookBy time.Time    // decide without the engine's answer from here on
	from   *model.Taken // what a grown-up takes with it from a screen that comes first
	answer chan result
}

type result struct {
	grant *grant
	err   error
}

// cmd is work for the owning goroutine. done is closed once its effect is published.
type cmd struct {
	fn   func()
	done chan struct{}
}

// published is a status and the channel that is closed when the next replaces it.
type published struct {
	status model.LineStatus
	next   chan struct{}
}

var _ model.LineDesk = (*Line)(nil)

// Line implements model.LineDesk.
type Line struct {
	log *slog.Logger

	cmds chan cmd
	quit chan struct{}
	done chan struct{}
	once sync.Once
	ctx  context.Context // engine calls
	stop context.CancelFunc
	wg   sync.WaitGroup

	status  atomic.Pointer[published]
	current atomic.Pointer[grant] // for the gate

	// Everything below belongs to the goroutine in run.
	engine  model.Engine // nil without engine extras
	phase   phase
	holder  *grant
	closeBy time.Time // force the holder out at this moment; zero when that is under way
	wants   []*request
	serial  int
	view    view
	take    *takeover
	ends    []model.LineEnd
	problem string
	refused time.Time                         // when the provider last refused us
	firmBy  time.Time                         // until then nothing is opened in the TV app's name: it was just taken from it
	cut     time.Time                         // when the engine ended a stream of ours, until it is clear for whom
	awaited time.Time                         // until then whoever that was may still come on, and nothing is opened in their name
	may     func(time.Time, model.Claim) bool // whether background work may ask at all; nil means always
	hungUp  atomic.Int64                      // when a stream of ours, or one we had stopped, last ended, in unix nanoseconds
	cares   int
	taken   *model.Taken // from whom the line was taken, while firmBy or a firm holder lasts
	box     ownBox       // where somebody has just gone from another app to ours
	door    doorman
	answers []func() // held back until the status is published
}

// New starts a line. engine may be nil. Close stops it.
func New(engine model.Engine, log *slog.Logger) *Line {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	l := &Line{
		engine: engine,
		log:    log,
		cmds:   make(chan cmd),
		quit:   make(chan struct{}),
		done:   make(chan struct{}),
	}
	l.ctx, l.stop = context.WithCancel(context.Background())
	l.view.ghosts = time.Now().Add(echoFor) // our streams from before a restart
	l.hangUp()
	l.status.Store(&published{next: make(chan struct{})})
	l.publish()
	go l.run()
	return l
}

// SetEngine changes who is asked about other apps, nil for nobody: the household
// connected Tallylamp to another engine, or gave it the key to this one.
func (l *Line) SetEngine(engine model.Engine) {
	l.do(func() {
		l.engine = engine
		waiting := append(l.view.waiting, l.view.telling...)
		l.view = view{ghosts: time.Now().Add(echoFor), waiting: waiting}
		l.problem = ""
		if engine == nil {
			for _, w := range waiting {
				close(w)
			}
			l.view.waiting = nil
			return
		}
		l.lookSoon()
	})
}

// Background sets when background work may have the line at all (docs/LINE.md rule
// 6). It is asked before such work gets it and while it has it. It must not block or
// call the line.
func (l *Line) Background(may func(time.Time, model.Claim) bool) { l.do(func() { l.may = may }) }

// Close ends every grant, closes what is open upstream and returns when the
// line's goroutines are gone.
func (l *Line) Close() {
	l.once.Do(func() { close(l.quit) })
	<-l.done
	l.wg.Wait()
}

// ---- what callers use ----

// Claim asks for the line and waits for an answer: a grant, or *model.Busy. It
// returns within claimLimit, whatever the holder or the engine do.
func (l *Line) Claim(ctx context.Context, c model.Claim) (model.Grant, error) {
	r := &request{claim: c, ctx: ctx, at: time.Now(), answer: make(chan result, 1)}
	if !l.do(func() { l.arrive(r) }) {
		return nil, ErrClosed
	}
	select {
	case a := <-r.answer:
		if a.err != nil {
			return nil, a.err
		}
		return a.grant, nil
	case <-ctx.Done():
	}
	// Withdraw it. The answer may have crossed with the cancellation, and a
	// grant nobody receives would block everyone.
	l.do(func() { l.withdraw(r) })
	select {
	case a := <-r.answer:
		if a.grant != nil {
			a.grant.Release()
		}
	default:
	}
	return nil, ctx.Err()
}

// State describes the holder. Without one it is zero only when the line is known
// to be free; when that cannot be known, Use is UseExternal and nothing else is set.
func (l *Line) State() model.LineUse {
	s := l.Status()
	if s.State == model.LineUnknown && s.Use.Use == "" {
		return model.LineUse{Use: model.UseExternal}
	}
	return s.Use
}

// Free reports whether the line is known to be free. False can mean unknown:
// background work should Claim and take no for an answer, not wait for this.
func (l *Line) Free() bool { return l.Status().State == model.LineFree }

// Status is a copy of everything known.
func (l *Line) Status() model.LineStatus {
	s := l.status.Load().status
	if s.State == model.LineFree && time.Since(s.Checked) > staleAfter {
		s.State = model.LineUnknown
	}
	return s
}

// Changed is closed at the next change of Status.
func (l *Line) Changed() <-chan struct{} { return l.status.Load().next }

// Watching replaces who is watching the holder's stream.
func (l *Line) Watching(src model.SourceID, who []model.Viewer) {
	who = slices.Clone(who)
	l.onHolder(src, func(g *grant) { g.sees(who) })
}

// Recording says a recording runs on the holder's stream; nil ends it.
func (l *Line) Recording(src model.SourceID, r *model.LineRecording) {
	l.onHolder(src, func(g *grant) { g.recording = r })
}

// Yield says the holder gives way without a question.
func (l *Line) Yield(src model.SourceID, yes bool) {
	l.onHolder(src, func(g *grant) { g.yield = yes })
}

func (l *Line) onHolder(src model.SourceID, fn func(*grant)) {
	l.do(func() {
		if l.phase == held && l.holder.claim.Source == src {
			fn(l.holder)
		}
	})
}

// Care keeps the view of other apps fresh until the returned func is called.
func (l *Line) Care() func() {
	l.do(func() { l.cares++ })
	var once sync.Once
	return func() { once.Do(func() { l.do(func() { l.cares-- }) }) }
}

// Look asks the engine now and returns once the answer is in, or ctx ends.
func (l *Line) Look(ctx context.Context) {
	answered := make(chan struct{})
	if !l.do(func() {
		if l.engine == nil {
			close(answered)
			return
		}
		l.view.waiting = append(l.view.waiting, answered)
		l.look()
	}) {
		return
	}
	select {
	case <-answered:
	case <-ctx.Done():
	case <-l.quit:
	}
}

// Stop ends whatever has the line. Permission is the caller's to check.
func (l *Line) Stop(ctx context.Context, by model.Viewer, reason string) error {
	var others []model.ExternalUse
	var engine model.Engine
	if !l.do(func() {
		others, engine = l.others(time.Now()), l.engine
		if l.phase == held {
			l.revoke(model.Claim{Who: by, Reason: reason})
		}
	}) {
		return ErrClosed
	}
	var errs []error
	for _, u := range others {
		sctx, cancel := context.WithTimeout(ctx, stopLimit)
		if err := engine.Stop(sctx, u.ID); err != nil {
			errs = append(errs, err)
		}
		cancel()
	}
	if len(others) > 0 {
		l.hangUp()
		l.do(func() { l.lookSoon() })
	}
	return errors.Join(errs...)
}

// do runs fn on the owning goroutine and returns once Status shows its effect.
// False: the line is closed.
func (l *Line) do(fn func()) bool {
	c := cmd{fn, make(chan struct{})}
	select {
	case l.cmds <- c:
		<-c.done
		return true
	case <-l.quit:
		return false
	}
}

// ---- the goroutine that owns the state ----

func (l *Line) run() {
	defer close(l.done)
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	for {
		wait := time.Hour
		if at := l.nextDue(); !at.IsZero() {
			wait = max(0, time.Until(at))
		}
		timer.Reset(wait)
		var c cmd
		select {
		case c = <-l.cmds:
			c.fn()
		case <-timer.C:
		case <-l.quit:
			l.shutdown()
			return
		}
		l.advance(time.Now())
		l.settle()
		l.publish()
		// Answers go out after the status, so nobody acts on one and reads the other old.
		for _, tell := range l.answers {
			tell()
		}
		l.answers = l.answers[:0]
		if c.done != nil {
			close(c.done)
		}
	}
}

// nextDue is the earliest moment something has to happen without being asked.
func (l *Line) nextDue() time.Time {
	var at time.Time
	soonest := func(t time.Time) {
		if !t.IsZero() && (at.IsZero() || t.Before(at)) {
			at = t
		}
	}
	now := time.Now()
	if l.phase == closing {
		soonest(l.closeBy)
	}
	for _, r := range l.wants {
		soonest(r.at.Add(claimLimit))
	}
	if l.phase != closing && len(l.wants) > 0 {
		soonest(l.wants[0].lookBy) // the others wait for the first; see settle
	}
	if l.phase == held && l.may != nil && l.holder.claim.Priority == model.PriFetch {
		soonest(now.Add(mayEvery))
	}
	if l.take != nil {
		soonest(l.take.at)
	}
	if l.box.screen != "" {
		soonest(l.box.until)
	}
	soonest(l.nextLook(now))
	soonest(l.nextKnock())
	for _, t := range []time.Time{l.refused.Add(refusedFor), l.view.ghosts} {
		if t.After(now) {
			soonest(t)
		}
	}
	return at
}

// advance does everything whose time has come.
func (l *Line) advance(now time.Time) {
	if l.phase == closing && !l.closeBy.IsZero() && !now.Before(l.closeBy) {
		l.force()
	}
	if l.phase == held && l.may != nil && l.holder.claim.Priority == model.PriFetch && !l.may(now, l.holder.claim) {
		l.revoke(model.Claim{}) // its hours are over
	}
	if l.take != nil && !l.take.at.IsZero() && !now.Before(l.take.at) {
		l.stopOthers()
	}
	if at := l.nextLook(now); !at.IsZero() && !now.Before(at) {
		l.look()
	}
	if at := l.nextKnock(); !at.IsZero() && !now.Before(at) {
		l.knock()
	}
	l.unbox(now)
}

func (l *Line) arrive(r *request) {
	if r.claim.Beside {
		r.claim.Take, r.claim.First = false, false // whatever it says: a second picture takes nothing from anybody
	}
	if r.claim.Priority == model.PriPerson && r.claim.Who.Screen != "" && !r.claim.Beside {
		l.wants = slices.DeleteFunc(l.wants, func(w *request) bool {
			same := w.claim.Priority == model.PriPerson && w.claim.Who.Screen == r.claim.Who.Screen && !w.claim.Beside
			if same {
				l.reply(w, result{err: ErrSuperseded})
			}
			return same
		})
	}
	l.wants = append(l.wants, r)
	slices.SortStableFunc(l.wants, sooner)
}

func (l *Line) withdraw(r *request) {
	l.wants = slices.DeleteFunc(l.wants, func(w *request) bool { return w == r })
}

// settle answers every request that can be answered now, best first. It stops at
// the first that has to wait, so nobody slips in front of a better claim.
func (l *Line) settle() {
	now := time.Now()
	l.wants = slices.DeleteFunc(l.wants, func(r *request) bool {
		late := !now.Before(r.at.Add(claimLimit))
		if late {
			b := &model.Busy{Unknown: true}
			if l.holder != nil {
				b = l.busyWithUs(r.claim.Who, now)
			}
			l.reply(r, result{err: b})
		}
		return late
	})
	for len(l.wants) > 0 {
		r := l.wants[0]
		if r.ctx.Err() == nil {
			g, err, wait := l.decide(r)
			if wait {
				return
			}
			l.reply(r, result{g, err})
		}
		l.wants = slices.DeleteFunc(l.wants, func(w *request) bool { return w == r })
	}
}

func (l *Line) reply(r *request, a result) {
	l.answers = append(l.answers, func() { r.answer <- a })
}

// decide is the rule book. wait means the answer depends on something under way.
func (l *Line) decide(r *request) (g *grant, err error, wait bool) {
	c, now := r.claim, time.Now()
	if c.Priority == model.PriFetch && l.may != nil && !l.may(now, c) {
		return nil, &model.Busy{Unknown: true}, false
	}
	switch l.phase {
	case closing:
		return nil, nil, true
	case held:
		h, s := l.holder, elsewhere(c, l.sharers(l.holder, now))
		if c.Beside && !h.standsAside(c) {
			return nil, l.busyWithUs(c.Who, now), false
		}
		if !h.givesWay(c) {
			if c.First && h.keptFrom(c.Who) {
				wants := c.Source
				if c.Who.Private {
					wants = "" // that it asks is told, and not for what
				}
				l.asks(wants, !c.Pressed.IsZero(), now)
			}
			return nil, l.busyWithUs(c.Who, now), false
		}
		// Letting go would leave the line with the app that shares our channel, so
		// find that out before costing this person what they are watching.
		if len(s) > 0 && !sameStream(c, s[0]) && !(c.Take && c.Who.Adult) {
			if c.First && len(h.othersThan(c.Who)) > 0 {
				return nil, l.busyWithUs(c.Who, now), false // the sentence has to name everybody it stops
			}
			return nil, busyWith(s[0], c.Who), false
		}
		r.from = h.tookFrom(c)
		l.revoke(c)
		r.won = true
		return nil, nil, true
	}

	others := l.blocking(c, now)
	if l.engine != nil && l.shouldLook(r, len(others) > 0, now) {
		return nil, nil, true
	}
	switch {
	case len(others) > 0:
		theirs := elsewhere(c, others)
		if len(theirs) > 0 && (!c.Take || !c.Who.Adult || c.Priority == model.PriFetch) {
			return nil, busyWith(theirs[0], c.Who), false
		}
	case c.Priority == model.PriFetch && (l.doubtful(now) || len(l.left(now)) > 0 || l.empty(now)):
		// A person may try and find out. Background work does not get to guess, and it
		// can wait for as long as somebody left a film paused.
		return nil, &model.Busy{Unknown: true}, false
	}
	return l.grant(r, others, now), nil, false
}

func (l *Line) busyWithUs(who model.Viewer, now time.Time) *model.Busy {
	h := l.holder
	b := &model.Busy{Holder: l.useOf(h, now), CanTake: h.canBeTakenBy(who), Kept: h.keptFrom(who), NextFree: h.until()}
	wish := model.Claim{First: who.First, Priority: model.PriPerson, Who: who, Pressed: now}
	shared := len(elsewhere(wish, l.sharers(h, now))) > 0
	if shared && !who.Adult {
		b.CanTake = false // another app would lose it too
	}
	b.Gives = !shared && h.yieldsToFirst(wish)
	b.CanTake = b.CanTake || b.Gives
	return b
}

func busyWith(u model.ExternalUse, who model.Viewer) *model.Busy {
	return &model.Busy{Holder: useOfOther(u), CanTake: who.Adult || who.SameBox(u), Gives: who.SameBox(u)}
}

// grant hands the line over. take lists the other apps' streams to stop once our
// own request is out; what nobody watches any more is stopped with them.
func (l *Line) grant(r *request, take []model.ExternalUse, now time.Time) *grant {
	c := r.claim
	l.serial++
	g := &grant{
		line:    l,
		id:      strconv.Itoa(l.serial) + "-" + strconv.FormatInt(now.UnixNano(), 36),
		claim:   c,
		at:      now,
		revoked: make(chan struct{}),
		turn:    make(chan struct{}, 1),
		step:    model.StepGranted,
		trace:   trace{source: c.Source},
		conns:   map[*conn]struct{}{},
	}
	switch c.Priority {
	case model.PriRecording:
		if g.recording = c.Recording; g.recording == nil {
			g.recording = &model.LineRecording{Title: c.Title}
		}
	default:
		if c.Who.Name != "" || c.Who.Screen != "" {
			g.sees([]model.Viewer{c.Who})
		}
	}
	if c.Who.First { // whatever was kept from the TV, it has the line
		if l.taken != nil && l.taken.Screen == "" && c.Who.SameBox(l.taken.From) {
			l.box = ownBox{c.Who.Screen, now.Add(firmFor)} // its app was turned away until now and may go on trying
		}
		l.taken, l.firmBy = nil, time.Time{}
	}
	switch theirs := elsewhere(c, take); {
	case r.from != nil: // before an app that shared its channel: this is who can ask for it
		l.took(*r.from, now)
	case len(theirs) > 0:
		l.took(model.Taken{From: theirs[0], By: c.Who}, now)
	case len(take) > 0:
		l.box = ownBox{c.Who.Screen, now.Add(firmFor)}
	}
	take = slices.Concat(take, l.left(now))
	l.phase, l.holder = held, g
	l.take = nil
	l.takeOver(g, take)
	g.firm = now.Before(l.firmBy) || l.box.holds(c.Who, now)
	l.keptBy(g)
	l.current.Store(g)
	return g
}

// takeOver has these streams of other apps stopped as soon as g's own request is out.
func (l *Line) takeOver(g *grant, from []model.ExternalUse) {
	if len(from) == 0 {
		return
	}
	l.take, g.taking = &takeover{grant: g, targets: from}, true
	l.hangUp() // from here on the provider is on its way from them to us
}

// revoke tells the holder to stop. by is the claim, or the person, it stops for.
func (l *Line) revoke(by model.Claim) {
	g := l.holder
	l.phase, l.closeBy = closing, time.Now().Add(letGo)
	l.take = nil
	l.ends = append(l.ends, model.LineEnd{
		Grant: g.id, Source: g.claim.Source, Reason: by.Reason, By: by.Who, At: time.Now(), For: by,
	})
	if len(l.ends) > keepEnds {
		l.ends = slices.Clone(l.ends[len(l.ends)-keepEnds:])
	}
	// After the status is out: whoever hears of it reads there who it was for.
	l.answers = append(l.answers, func() { g.end(by.Reason) })
}

// leaving: the holder is closing up by itself. A claim that arrives now waits for
// that instead of being refused by someone who is already on the way out.
func (l *Line) leaving(g *grant) {
	if l.phase == held && l.holder == g {
		l.phase, l.closeBy = closing, time.Now().Add(letGo)
		l.take = nil
	}
}

// force cuts off a holder that did not let go, and reports it.
func (l *Line) force() {
	g := l.holder
	l.closeBy = time.Time{}
	l.problem = "a stream did not stop in time and was cut off"
	l.log.Warn("line: holder did not let go in time, cutting it off", "use", g.claim.Use, "grant", g.id, "after", letGo)
	for i := range l.ends {
		if l.ends[i].Grant == g.id {
			l.ends[i].Forced = true
		}
	}
	l.wg.Go(func() {
		if g.shut(cutWait) {
			l.do(func() { l.freed(g) })
		} else {
			l.do(func() { l.stuck(g) })
		}
	})
}

// stuck: nobody could see a connection end, so it may still be there and the line is
// not free. It stays taken until the end is seen, however long that takes; claims
// are refused in the meantime. It cannot happen with an opener that hands over its
// connections.
func (l *Line) stuck(g *grant) {
	if l.holder != g || g.lingers {
		return
	}
	g.lingers, l.closeBy = true, time.Time{}
	l.problem = "a connection would not close"
	l.log.Error("line: a connection would not close; nothing is opened until it has", "use", g.claim.Use, "grant", g.id)
	go func() { // not waited for at the end: it may never come
		g.gone()
		l.do(func() { l.freed(g) })
	}()
}

// freed is the end of a grant, however it came. A second one is ignored.
func (l *Line) freed(g *grant) {
	if l.holder != g {
		return
	}
	l.phase, l.holder, l.take = idle, nil, nil
	l.current.Store(nil)
	l.view.ended(g, time.Now())
	l.lookSoon()
}

func (l *Line) shutdown() {
	l.stop()
	for _, r := range l.wants {
		r.answer <- result{err: ErrClosed}
	}
	l.wants = nil
	if g := l.holder; g != nil {
		if l.phase == held {
			l.revoke(model.Claim{})
		}
		for _, tell := range l.answers {
			tell()
		}
		l.answers = nil
		g.shut(cutWait)
		l.current.Store(nil)
	}
}

// ---- publishing ----

func (l *Line) useOf(g *grant, now time.Time) model.LineUse {
	u := model.LineUse{
		Use: g.claim.Use, Source: g.claim.Source, Channel: g.claim.Channel, Key: g.claim.Key, Title: g.claim.Title,
		Viewers: slices.Clone(g.viewers), Since: g.at, Glance: g.claim.Glance,
	}
	u.Private = private(g)
	for _, s := range l.sharers(g, now) {
		u.Private = false // another app shows it to whoever is there
		u.Viewers = append(u.Viewers, viewerOf(s))
		if u.External == nil {
			u.External = &s
		}
	}
	switch {
	case g.recording != nil:
		u.Use, u.Title, u.Until = model.UseRecording, g.recording.Title, g.recording.Until
	case u.Use == model.UseRecording:
		u.Use = model.UseLive // the recording is over, but somebody still watches the channel
	}
	return u
}

func (l *Line) publish() {
	now := time.Now()
	s := model.LineStatus{
		State:   model.LineBusy,
		Sees:    l.engine != nil,
		Checked: l.view.at,
		Back:    l.view.back,
		Problem: l.problem,
		Ended:   slices.Clone(l.ends),
		Others:  l.others(now),
		Taken:   l.keeping(),
	}
	switch {
	case l.holder != nil:
		s.Use, s.Grant, s.Step = l.useOf(l.holder, now), l.holder.id, l.holder.step
		s.Asked, s.Bytes = l.holder.asked, l.holder.bytes
	case len(s.Others) > 0:
		s.Use = useOfOther(s.Others[0])
	case l.doubtful(now) || l.engine == nil:
		s.State = model.LineUnknown
	default:
		s.State = model.LineFree
	}
	if l.phase == closing && len(l.wants) > 0 {
		c := l.wants[0].claim
		s.Next = &c
	}
	old := l.status.Load()
	same := old.status
	same.Checked = s.Checked
	if reflect.DeepEqual(same, s) {
		// Nothing to tell anyone, but a reader may judge the age of the view.
		l.status.Store(&published{status: s, next: old.next})
		return
	}
	l.status.Store(&published{status: s, next: make(chan struct{})})
	close(old.next)
}
