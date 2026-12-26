package line

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// view is what the engine last said about other apps, and how far to believe it.
type view struct {
	uses    []model.ExternalUse
	at      time.Time // the last good answer
	badAt   time.Time // the last failed one
	bad     bool      // the latest answer was a failure
	fails   int
	back    time.Time // when it answered again after it had not
	looking bool
	began   time.Time            // the look under way
	asOf    time.Time            // when the look that was answered last began
	soon    []time.Time          // extra looks around a change
	clear   time.Time            // our own stream ran until this moment, so nobody else's did
	flags   bool                 // the engine flags our streams itself, so there is no need to guess
	ghosts  time.Time            // until here, a flagged stream without a grant is one that just ended
	echoes  []trace              // our recent grants, for engines that do not flag
	vacant  map[string]time.Time // the streams with nobody on them, and since when
	waiting []chan struct{}      // callers of Look, for the next one to begin
	telling []chan struct{}      // for the one under way
}

// trace is what our own streams under one grant look like from the engine's
// side: the same source, begun when we opened something.
type trace struct {
	source model.SourceID
	opens  []span
	ids    []string
	ended  time.Time
}

type span struct{ from, to time.Time } // to is zero while the opening is under way

func (t *trace) opening(now time.Time) {
	t.opens = append(t.opens, span{from: now})
	if len(t.opens) > 16 {
		t.opens = slices.Clone(t.opens[1:])
	}
}

func (t *trace) opened(now time.Time) {
	if n := len(t.opens); n > 0 && t.opens[n-1].to.IsZero() {
		t.opens[n-1].to = now
	}
}

func (t *trace) is(u model.ExternalUse) bool {
	if slices.Contains(t.ids, u.ID) {
		return true
	}
	if u.Source != "" && u.Source != t.source {
		return false
	}
	return slices.ContainsFunc(t.opens, func(s span) bool {
		return !u.Started.Before(s.from.Add(-time.Second)) && (s.to.IsZero() || !u.Started.After(s.to.Add(time.Second)))
	})
}

// takeover is another app's stream that has to stop, once our request is out.
type takeover struct {
	grant   *grant
	targets []model.ExternalUse
	at      time.Time // zero until our own opening has begun
}

// nextLook is when to ask the engine again, zero for not at all: around changes,
// and regularly only while someone cares.
func (l *Line) nextLook(now time.Time) time.Time {
	v := &l.view
	if l.engine == nil || v.looking {
		return time.Time{}
	}
	var at time.Time
	if len(v.soon) > 0 {
		at = v.soon[0]
	}
	if l.cares > 0 {
		every := careIdle
		if l.phase == held {
			every = careHeld
		}
		if v.fails > 1 {
			every = min(30*time.Second, every*time.Duration(v.fails))
		}
		last := v.at
		if v.badAt.After(last) {
			last = v.badAt
		}
		regular := now
		if !last.IsZero() {
			regular = last.Add(every)
		}
		if at.IsZero() || regular.Before(at) {
			at = regular
		}
	}
	return at
}

func (l *Line) lookSoon() {
	now := time.Now()
	l.view.soon = []time.Time{now, now.Add(2 * time.Second), now.Add(6 * time.Second)}
}

func (l *Line) look() {
	now := time.Now()
	l.view.soon = slices.DeleteFunc(l.view.soon, func(t time.Time) bool { return !t.After(now) })
	if l.engine == nil || l.view.looking {
		return
	}
	l.view.looking, l.view.began = true, now
	l.view.telling, l.view.waiting = l.view.waiting, nil
	engine := l.engine
	l.wg.Go(func() {
		ctx, cancel := context.WithTimeout(l.ctx, lookLimit)
		defer cancel()
		uses, err := engine.InUse(ctx)
		l.do(func() {
			if l.engine == engine { // else the answer is about somebody else's house
				l.saw(uses, err)
			}
		})
	})
}

func (l *Line) saw(uses []model.ExternalUse, err error) {
	v, now := &l.view, time.Now()
	v.looking, v.asOf = false, v.began
	for _, w := range v.telling {
		l.answers = append(l.answers, func() { close(w) })
	}
	v.telling = nil
	if len(v.waiting) > 0 {
		defer l.look() // they asked after this one began, so its answer may be older than their question
	}
	if err != nil {
		v.bad, v.badAt, v.fails = true, now, v.fails+1
		l.problem = "the engine could not say who is on the line"
		if v.fails == 1 {
			l.log.Warn("line: the engine could not say who is on the line")
		}
		l.log.Debug("line: looking failed", "error", err) // may name an address
		return
	}
	if v.bad {
		v.back = now
	}
	v.uses, v.at, v.bad, v.fails = slices.Clone(uses), now, false, 0
	vacant := map[string]time.Time{}
	for _, u := range uses {
		if since, ok := v.vacant[u.ID]; ok && u.Empty {
			vacant[u.ID] = since
		} else if u.Empty {
			vacant[u.ID] = now
		}
	}
	v.vacant = vacant
	l.problem = ""
	v.flags = v.flags || slices.ContainsFunc(uses, func(u model.ExternalUse) bool { return u.Ours })
	if g := l.holder; g != nil && !v.flags && len(uses) == 1 && g.step == model.StepBytes &&
		!uses[0].Started.Before(g.at.Add(-time.Second)) && !g.trace.is(uses[0]) {
		// There is one connection and we are receiving bytes, so the only stream the
		// engine lists is ours, whatever it calls it.
		g.trace.ids = append(g.trace.ids, uses[0].ID)
	}
	if len(l.others(now)) > 0 {
		l.refused = time.Time{} // the refusal is explained
	}
	if to, stale := l.stale(now); l.holder == nil && len(stale) > 0 {
		l.wg.Go(func() { l.tell(l.ctx, to, stale) })
	}
	if g := l.holder; l.phase == held && !l.cut.IsZero() && !v.asOf.Before(l.cut) {
		if u := l.rival(g, now); u != nil && !u.Empty { // until it says who, there is time (quietFor)
			l.lose(*u) // that is who the engine ended our stream for
		}
	}
}

// ---- giving way to the TV ----

// rival is another app on the line that is not just sharing g's channel, or somebody who is
// coming on.
func (l *Line) rival(g *grant, now time.Time) *model.ExternalUse {
	for _, u := range l.view.uses {
		if !u.Idle && !l.vacated(u, now) && !l.ours(u, now) && !sameStream(g.claim, u) {
			return &u
		}
	}
	return nil
}

// vacated: nobody is on a stream, and it is not that somebody is only just coming on.
func (l *Line) vacated(u model.ExternalUse, now time.Time) bool {
	return u.Empty && now.Sub(l.view.vacant[u.ID]) >= comingFor
}

// lose ends the holder's grant because another app has the line already.
func (l *Line) lose(u model.ExternalUse) {
	l.holder.lost, l.cut, l.awaited = true, time.Time{}, time.Time{}
	l.revoke(model.Claim{Who: viewerOf(u)})
	l.ends[len(l.ends)-1].To = &u
}

// wasCut: the engine ended a stream of g that it may end for the TV app. Look who
// it was for, a few times, because an app takes a moment to come on.
func (l *Line) wasCut(g *grant, quiet time.Duration) {
	if l.holder != g || g.kept() {
		return
	}
	now := time.Now()
	l.cut, l.awaited = now, now.Add(quiet)
	l.view.soon = nil
	for _, d := range []time.Duration{0, 300 * time.Millisecond, time.Second, 2 * time.Second, 3500 * time.Millisecond, 5 * time.Second} {
		l.view.soon = append(l.view.soon, now.Add(d))
	}
}

// clearFor looks at the line right before g opens something in the TV app's name.
// known is false when the engine did not answer; wait means to come back then. With
// an error g may not open: another app is on, and it is g that has lost the line.
func (l *Line) clearFor(ctx context.Context, g *grant) (known bool, wait time.Duration, err error) {
	since := time.Now() // a look that began before this proves nothing: the TV can come on at any moment
	look, cancel := context.WithTimeout(ctx, lookFor)
	l.Look(look)
	answered := look.Err() == nil
	cancel()
	err = ErrClosed
	l.do(func() {
		now := time.Now()
		if err = nil; l.holder != g || l.phase != held {
			err = ErrRevoked
			return
		}
		wait = l.awaited.Sub(now)
		if l.engine == nil || !answered || l.view.bad || l.view.asOf.Before(since) {
			return
		}
		known, l.view.flags = true, true // there is a second door only where the engine knows our streams
		switch u := l.rival(g, now); {
		case u != nil && u.Empty:
			wait = max(wait, lookAgain) // who it is will show, or that it is nobody
		case u != nil:
			l.lose(*u)
			err = ErrTaken
		case l.take == nil && !g.swept:
			g.swept = true
			l.takeOver(g, l.left(now)) // a channel that turned out to have nobody on it
		}
	})
	return known, wait, err
}

// ---- telling the engine ----

// stale are streams of ours the engine still lists, when it can be told that they are over.
// That they are is for the caller to know: nothing of ours is open, and nothing was since
// the engine was asked.
func (l *Line) stale(now time.Time) (to model.Noticer, ids []string) {
	to, ok := l.engine.(model.Noticer)
	if !ok || !l.tail(now) {
		return nil, nil
	}
	was := l.view.echoes
	if l.holder != nil {
		was = append(was[:len(was):len(was)], l.holder.trace)
	}
	for _, u := range l.view.uses {
		// Another Tallylamp on the same engine looks like us, but it is not on what we had on.
		if u.Ours && !u.Empty && slices.ContainsFunc(was, func(t trace) bool { return len(t.opens) > 0 && t.source == u.Source }) {
			ids = append(ids, u.ID)
		}
	}
	return to, ids
}

func (l *Line) tell(ctx context.Context, to model.Noticer, ids []string) {
	ctx, cancel := context.WithTimeout(ctx, tellFor)
	defer cancel()
	for _, id := range ids {
		if err := to.Gone(ctx, id); err != nil {
			l.log.Debug("line: the engine was not told that our stream is over", "error", err) // it finds out by itself
		}
	}
}

// tidy is for whoever is about to open something and has nothing open: it tells the engine
// that our last stream is over, rather than be turned away until it has noticed. With look
// it asks first what the engine lists, which takes a moment: only after a channel, because
// what is a file the engine writes to us without a pause, and it finds out by itself.
func (l *Line) tidy(ctx context.Context, look bool) {
	if look {
		worth := false
		l.do(func() {
			_, ok := l.engine.(model.Noticer)
			worth = ok && l.tail(time.Now()) && l.lastWasLive()
		})
		if !worth {
			return
		}
		asked, cancel := context.WithTimeout(ctx, lookFor)
		l.Look(asked)
		answered := asked.Err() == nil
		cancel()
		if !answered {
			return
		}
	}
	var to model.Noticer
	var ids []string
	l.do(func() { to, ids = l.stale(time.Now()) })
	if len(ids) > 0 {
		l.tell(ctx, to, ids)
	}
}

// tail: the provider may still count a stream that we have ended.
func (l *Line) tail(now time.Time) bool { return now.Sub(time.Unix(0, l.hungUp.Load())) <= tailFor }

// lastWasLive: the last thing we had open was a channel, or its archive.
func (l *Line) lastWasLive() bool {
	last := ""
	if h := l.holder; h != nil && len(h.trace.opens) > 0 {
		last = string(h.trace.source)
	} else if n := len(l.view.echoes); n > 0 {
		last = string(l.view.echoes[n-1].source)
	}
	return strings.HasPrefix(last, "live:")
}

// ended keeps what the end of our own stream teaches about the line.
func (v *view) ended(g *grant, now time.Time) {
	v.ghosts = now.Add(echoFor)
	g.trace.opened(now)
	g.trace.ended = now
	v.echoes = append(slices.DeleteFunc(v.echoes, func(t trace) bool { return now.Sub(t.ended) >= emptyFor }), g.trace)
	if g.step == model.StepBytes && !g.lost {
		v.clear = now
	}
}

// ours recognises our own streams, running or just ended, among those the engine
// lists. The adapter normally flags them; when it does not, they are the ones
// that began when we opened something. A stream with nobody on it carries no flag: it is
// ours when it is what we had on last.
func (l *Line) ours(u model.ExternalUse, now time.Time) bool {
	switch {
	case u.Empty:
		return u.Source != "" && (l.holder != nil && l.holder.trace.source == u.Source ||
			slices.ContainsFunc(l.view.echoes, func(t trace) bool { return t.source == u.Source && now.Sub(t.ended) < emptyFor }))
	case u.Ours:
		return l.holder != nil || now.Before(l.view.ghosts)
	case l.view.flags:
		return false
	case l.holder != nil && l.holder.trace.is(u):
		return true
	}
	return slices.ContainsFunc(l.view.echoes, func(t trace) bool { return now.Sub(t.ended) < echoFor && t.is(u) })
}

// empty: the engine has a stream open that nobody watches, and will close it by itself.
func (l *Line) empty(now time.Time) bool {
	return l.holder == nil && slices.ContainsFunc(l.view.uses, func(u model.ExternalUse) bool { return u.Empty })
}

// others are the streams of other apps that count. While we have the one
// connection, only an app sharing our channel can really be on it; anything else
// the engine lists is on its way out. A stream with nobody on it is not another app.
func (l *Line) others(now time.Time) []model.ExternalUse {
	if l.holder != nil {
		return l.sharers(l.holder, now)
	}
	var out []model.ExternalUse
	for _, u := range l.view.uses {
		if !u.Idle && !u.Empty && !l.ours(u, now) {
			out = append(out, u)
		}
	}
	return out
}

// left are streams of other apps that nobody watches any more (docs/LINE.md rule 12), and
// channels an engine keeps for a while after everybody has gone. They are in nobody's way,
// but the engine has the connection open for them until something else needs it.
func (l *Line) left(now time.Time) []model.ExternalUse {
	var out []model.ExternalUse
	for _, u := range l.view.uses {
		if (u.Idle || l.vacated(u, now)) && !l.ours(u, now) {
			out = append(out, u)
		}
	}
	return out
}

func (l *Line) sharers(g *grant, now time.Time) []model.ExternalUse {
	var out []model.ExternalUse
	for _, u := range l.view.uses {
		if !u.Empty && sameStream(g.claim, u) && !l.ours(u, now) {
			out = append(out, u)
		}
	}
	return out
}

// blocking is others without the ones this claim would simply share with.
func (l *Line) blocking(c model.Claim, now time.Time) []model.ExternalUse {
	return slices.DeleteFunc(l.others(now), func(u model.ExternalUse) bool { return sameStream(c, u) })
}

func sameStream(c model.Claim, u model.ExternalUse) bool {
	return u.Sharable && u.Source != "" && u.Source == c.Source &&
		(c.Use == model.UseLive || c.Use == model.UseRecording)
}

// doubtful: nobody visible, but no reason to say the line is free either.
func (l *Line) doubtful(now time.Time) bool {
	if now.Before(l.refused.Add(refusedFor)) {
		return true
	}
	return l.engine != nil && (l.view.bad || now.Sub(l.view.at) > staleAfter)
}

// shouldLook reports whether a claim has to wait for a fresh answer from the
// engine: always before it is refused, and before it is granted unless we know
// well enough. It never waits longer than lookFor.
func (l *Line) shouldLook(r *request, blocked bool, now time.Time) bool {
	v := &l.view
	if r.asked {
		if !v.asOf.Before(r.lookBy.Add(-lookFor)) || !now.Before(r.lookBy) {
			return false
		}
		l.look() // unless one is under way: that one began before the question
		return true
	}
	if !blocked {
		known := !v.bad && now.Sub(v.at) <= freshFor
		justOurs := now.Sub(v.clear) <= 2*time.Second
		justFailed := v.bad && now.Sub(v.badAt) <= 2*time.Second
		if known || justOurs || justFailed {
			return false
		}
	}
	r.asked, r.lookBy = true, now.Add(lookFor)
	l.look()
	return true
}

// hangUp notes that a stream has just ended by our doing.
func (l *Line) hangUp() { l.hungUp.Store(time.Now().UnixNano()) }

// turnedAway: the provider says that it is in use. It says how long to wait before asking
// again, 0 for not at all. While a stream of ours, or one we had stopped, may still count,
// that is what it means: it is nobody else's doing, and nobody is told. After that it is
// asked once more, and then it is somebody we cannot see.
func (l *Line) turnedAway(g *grant) time.Duration {
	now, ended := time.Now(), time.Unix(0, l.hungUp.Load())
	if l.holder != g || l.phase != held {
		return 0
	}
	if u := l.rival(g, now); u != nil && !u.Empty && !g.taking && l.view.asOf.After(ended) {
		l.lookSoon()
		return 0 // there is somebody, and the sheet can say who
	}
	if pause := tailSteps[min(g.turned, len(tailSteps)-1)]; l.tail(now.Add(pause)) {
		g.turned++
		l.log.Debug("line: the provider is waiting for our own last stream to end", "again in", pause, "after", now.Sub(ended).Round(time.Millisecond))
		if g.step != model.StepBytes {
			g.step = model.StepChanging
		}
		l.look() // whoever comes on in the meantime is seen
		return pause
	}
	l.lookSoon()
	first := l.refused.Before(g.at) // under this grant
	if l.refused = now; first {
		return retryAfter
	}
	return 0
}

// gaveUp: our own opening ended without a stream. Nobody is stopped for nothing;
// the next opening arms the takeover again.
func (l *Line) gaveUp(g *grant) {
	g.trace.opened(time.Now())
	if l.take != nil && l.take.grant == g {
		l.take.at = time.Time{}
	}
}

// stopOthers ends the streams a person confirmed taking the line from. Our own
// request is already out, so the engine hands the freed connection to us.
func (l *Line) stopOthers() {
	t, engine := l.take, l.engine
	l.take = nil
	if engine == nil {
		return
	}
	l.wg.Go(func() {
		var failed error
		for _, u := range t.targets {
			err := l.stopOne(engine, u.ID)
			if err != nil {
				select {
				case <-time.After(retryAfter):
				case <-t.grant.revoked:
					return
				case <-l.ctx.Done():
					return
				}
				err = l.stopOne(engine, u.ID)
			}
			if err != nil {
				failed = err
			}
		}
		l.hangUp()
		l.do(func() {
			if failed != nil {
				l.problem = "the engine did not stop the other app"
				l.log.Warn("line: the engine did not stop the other app")
				l.log.Debug("line: stopping failed", "error", failed) // may name an address
			}
			l.lookSoon()
		})
	})
}

func (l *Line) stopOne(engine model.Engine, id string) error {
	ctx, cancel := context.WithTimeout(l.ctx, stopLimit)
	defer cancel()
	return engine.Stop(ctx, id)
}

func viewerOf(u model.ExternalUse) model.Viewer {
	return model.Viewer{Name: u.Client, Where: u.Client, External: true}
}

func useOfOther(u model.ExternalUse) model.LineUse {
	return model.LineUse{
		Use: model.UseExternal, Source: u.Source, Channel: u.Channel, Key: cmp.Or(u.Channel, u.Key), Title: u.Title,
		Viewers: []model.Viewer{viewerOf(u)}, Since: u.Started, External: &u,
	}
}
