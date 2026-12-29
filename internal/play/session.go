package play

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// Beat answers POST /api/play/{id}/beat. OK is false when the session is over and
// the screen should play again to go on.
func (p *Player) Beat(ctx context.Context, who model.Viewer, id string, b api.Beat) (api.BeatReply, error) {
	epoch := p.household()
	s := p.of(who, id)
	if s == nil {
		p.mu.Lock()
		quiet := p.hush(id) || p.replacing
		p.mu.Unlock()
		reply := api.BeatReply{Stopped: p.whyStopped(who.Screen, id)}
		if quiet || who.Private {
			return reply, nil // it was watched privately, or the screen is private now
		}
		return reply, p.lateBeat(ctx, epoch, who, b)
	}
	p.heardOf(s, false)
	now := time.Now()
	p.mu.Lock()
	if b.Seq > 0 && b.Seq <= s.seq { // overtaken on the way: a later one is in already
		s.seenAt = now
		ok := !s.ended
		p.mu.Unlock()
		return api.BeatReply{OK: ok}, nil
	}
	s.seq = max(s.seq, b.Seq)
	if s.ended || !s.open {
		ok := !s.ended
		s.seenAt = now
		p.mu.Unlock()
		return api.BeatReply{OK: ok}, nil
	}
	resumed := s.state == "paused" && b.State == "playing"
	watched := s.run.watched
	moved := s.run.beat(b, now.Sub(s.beatAt))
	s.stands(moved, s.run.watched-watched, now)
	s.did(b.Act, actedAt(now, b.Ago))
	s.seenAt, s.beatAt = now, now
	if b.State == "paused" {
		if s.state != "paused" {
			s.pausedAt = now
		}
	} else {
		s.pausedAt = time.Time{}
	}
	if b.Touch || b.Act != "" || resumed || (moved && s.state != "opening") || (b.State == "paused" && s.state != "paused") {
		s.touchAt = now
	}
	s.there = s.there || b.Touch || b.Act != ""
	if b.Front && s.guest {
		p.fronts(s)
	}
	s.gave = s.gave && b.Act == ""
	settled := s.state != b.State || b.Act != "" // pausing, resuming, going somewhere and ending are worth keeping at once
	s.state = b.State
	it, x := s.item, s.playing()
	reader, src, let, private := s.reader, s.src, s.entitled(), s.private
	p.mu.Unlock()

	// The evening's cartoons end, and a small child is still sitting there.
	if it.kind == "channel" || it.kind == "catchup" {
		if p.guard(who, x.channel, it.title, time.Unix(int64(b.Pos), 0)) != nil {
			p.finish(s, sayNextForAdults)
			return api.BeatReply{}, nil
		}
	} else if it.way == wayKept && !who.Adult && !p.d.Recordings.May(who, it.rec.ID) {
		// The guide may have rated the hour since the recording started.
		p.finish(s, sayForAdults)
		return api.BeatReply{}, nil
	}
	// Somebody locked it just now. What was opened with a PIN plays on, also when its time is over.
	if !let && p.shut(who, x.channel) {
		p.finish(s, sayLockedNow)
		return api.BeatReply{}, nil
	}
	err := p.keep(ctx, s, settled)
	if b.Chose != nil && !private {
		if release, ok := p.mayWrite(s.epoch); ok {
			if e := p.d.Store.SaveTracks(ctx, who.Profile, it.tracksKey(), *b.Chose); e != nil {
				err = errors.Join(err, fmt.Errorf("play: remembering the tracks: %w", e))
			}
			release()
		}
	}
	p.describe()
	if b.State == "playing" || b.State == "paused" {
		p.telling(s, it, b.State)
	}
	reply := api.BeatReply{OK: true}
	if it.way == wayFilm {
		st := p.d.Films.Status(src)
		reply.Fetch = &st
		p.filmBeat(s, st)
	} else if it.way != wayKept {
		reply.Live = p.liveInfo(reader, x.channel, x.days, it)
		p.offers(s, reply.Live, it, x.channel, x.days)
		reply.Live.Room = p.room(s, it)
	}
	if screen, ok := reader.(model.LiveScreen); ok {
		if it.way == wayKept {
			reply.Sound = screen.RecordingSound(time.Duration(b.Pos * float64(time.Second)))
		} else {
			at := time.Time{}
			if b.Pos > 0 {
				at = time.UnixMicro(int64(b.Pos * 1e6))
			}
			reply.Sound = screen.Sound(at)
		}
	}
	return reply, err
}

// A request wakes a resting film before its first read. Only bytes sent keep an external address alive.
func (p *Player) heardOf(s *session, sent bool) {
	p.mu.Lock()
	s.seenAt = time.Now()
	if sent {
		s.fetched = s.seenAt
	}
	f, was := s.film, s.away
	s.away = false
	p.mu.Unlock()
	if was && f != nil {
		f.Rest(false)
	}
}

// keep saves the place and the history entry of a session, as far as they are its to
// save (place.go). now says a change just happened that must not be lost.
func (p *Player) keep(ctx context.Context, s *session, now bool) error {
	release, ok := p.mayWrite(s.epoch)
	if !ok {
		return nil
	}
	defer release()
	p.mu.Lock()
	if s.private {
		p.mu.Unlock()
		return nil
	}
	w, it, over := s.run, s.item, s.ended
	// Its last place is from when it was last heard, which may be a while ago: what the screen
	// saw after that it can still tell (lateBeat), and that is later.
	if !over || s.placeAt.IsZero() {
		s.placeAt = time.Now()
	}
	pl, place := s.placeNow(now, s.placeAt)
	sitting := w.inHistory() && (now || time.Since(s.keptAt) >= idleAfter)
	if sitting {
		s.keptAt = time.Now()
	}
	channel := ""
	if !s.noted && !s.corner && it.way == wayLive && w.watched >= lastAfter.Seconds() {
		channel = s.playing().channel
	}
	p.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), saveLimit)
	defer cancel()
	var errs []error
	if place {
		later, err := p.d.Store.SavePlace(ctx, s.who.Profile, pl)
		if err == nil {
			p.mu.Lock()
			s.saved(pl, later)
			p.mu.Unlock()
			p.tellWatched(ctx, s, it, pl.Done)
		}
		errs = append(errs, err)
		place = !later
	}
	if over {
		p.mu.Lock()
		at, leaves := s.leaves(time.Now())
		p.mu.Unlock()
		if leaves {
			errs = append(errs, p.d.Store.Leave(ctx, s.who.Profile, it.key, at))
		}
	}
	if channel != "" {
		// Not an event slot, which shows another game tomorrow, and nothing for adults: that is
		// reached by asking for it, never by opening the app.
		if c, ok := p.d.Catalog.Channel(channel); ok && c.Type != model.SlotChan && !c.Adult {
			err := p.d.Store.SaveScreenChannel(ctx, s.who.Screen, channel, time.Now())
			if err == nil {
				p.mu.Lock()
				s.noted = true
				p.mu.Unlock()
			}
			errs = append(errs, err)
		}
	}
	if sitting {
		errs = append(errs, p.d.Store.SaveSitting(ctx, s.who.Profile, Sitting{
			ID: s.id, Key: it.key, Screen: s.who.Screen, Where: s.who.Where, At: s.began, Secs: w.watched,
		}))
	}
	switch {
	case place && now:
		p.changed(s.who, "progress", it.key, over)
	case sitting && over:
		p.changed(s.who, "history", it.key, true)
	}
	return errors.Join(errs...)
}

// changed tells a person's other screens, and with here the one it happened on too: the
// last word of a session gets no answer, so its screen cannot know when it was heard.
func (p *Player) changed(who model.Viewer, what, key string, here bool) {
	for _, v := range p.d.Hub.Online() {
		if v.Profile == who.Profile && (here || v.Screen != who.Screen) {
			p.send(v.Screen, "changed", api.Changed{What: what, Key: key})
		}
	}
}

// finish ends a session and keeps its place. why is the sentence for its screen;
// empty when the screen did it itself.
func (p *Player) finish(s *session, why string) {
	p.mu.Lock()
	if s.ended {
		p.mu.Unlock()
		return
	}
	s.ended = true
	delete(p.sessions, s.id)
	delete(p.tokens, s.token)
	w, it, open, private := s.run, s.item, s.open && s.err == nil && s.trouble == nil, s.private || p.void(s)
	if private {
		p.hushed[s.id] = time.Now()
	}
	p.inherit(s)
	// What was brought in beside this one to go on with it is now what its screen shows in its place.
	for _, o := range p.sessions {
		if o.after == s.id {
			o.guest, o.corner, o.after = s.guest, s.corner, ""
		}
	}
	if len(p.pictures(s.who.Screen, nil)) == 0 && p.stills[s.who.Screen] != nil {
		p.stills[s.who.Screen]() // nothing is left to ask about
		delete(p.stills, s.who.Screen)
	}
	src, stay := s.src, s.src != "" && s.who.First && len(p.onSource(s.src)) > 0
	p.mu.Unlock()

	s.cancel()
	p.detach(s)
	if stay && p.d.Line.Status().Taken == nil {
		// The TV goes on to something else, maybe to its other app, and somebody here watches on what it had: from
		// now on that is an ordinary stream, which the TV can have.
		p.d.Line.LetIn(src)
	}
	if open {
		if err := p.keep(p.ctx, s, true); err != nil {
			p.log.Error("play: saving the place", "error", err)
		}
		p.telling(s, it, "stopped")
		// Being behind live, or being stopped, is a place too: a moment on the reel.
		behind := time.Since(time.Unix(int64(w.pos), 0))
		if !private && w.live && it.way == wayLive && w.beaten && (why != "" || behind > time.Minute) {
			if release, ok := p.mayWrite(s.epoch); ok { // keep has let go of it, and a file may have come since
				ctx, cancel := context.WithTimeout(context.WithoutCancel(p.ctx), saveLimit)
				_, err := p.d.Store.SavePlace(ctx, s.who.Profile, Place{Key: it.key, Pos: w.pos, Where: s.who.Where, Updated: time.Now(), Screen: s.who.Screen, Acted: s.stamp})
				cancel()
				release()
				if err != nil {
					p.log.Error("play: saving the moment", "error", err)
				}
			}
		}
	}
	p.describe()
	p.tellScreens()
	if why == "" {
		return
	}
	card := p.card(s.who.Profile, it)
	card.Play = &api.Target{Key: it.key}
	if w.live && w.beaten {
		card.Play.Start = int64(w.pos)
	}
	out := api.Stopped{Session: s.id, Title: strings.TrimSuffix(strings.TrimSuffix(why, sayPlaceHeld), ". "), Saved: !private, Resume: &card, Lost: s.dropped}
	if s.lostTo != nil {
		out.Options = p.afterTheTV(p.asNow(s.who), *s.lostTo, card.Play)
	}
	p.mu.Lock()
	p.remember(s.who.Screen, out)
	p.mu.Unlock()
	p.send(s.who.Screen, "stopped", out)
}

// viewersOf lists who watches a source here, leaving one session out.
func (p *Player) viewersOf(src model.SourceID, except *session) []model.Viewer {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []model.Viewer
	for _, s := range p.onSource(src) {
		if s != except {
			v := s.who
			v.Private = s.private // the switch may have been turned on since the session began
			out = append(out, v)
		}
	}
	return out
}

// onSource needs p.mu. Oldest first.
func (p *Player) onSource(src model.SourceID) []*session {
	var out []*session
	for _, s := range p.sessions {
		if src != "" && s.src == src && !s.ended && s.leaving == nil && !s.loose {
			out = append(out, s)
		}
	}
	slices.SortFunc(out, func(a, b *session) int { return cmp.Or(a.began.Compare(b.began), cmp.Compare(a.id, b.id)) })
	return out
}

// onUse needs p.mu. It is onSource without the sessions that only used to need the
// source for something else: a program from the archive that is all here, while the
// same channel is on live.
func (p *Player) onUse(use model.LineUse) []*session {
	return slices.DeleteFunc(p.onSource(use.Source), func(s *session) bool {
		return (s.item.way == wayCatchup) != (use.Use == model.UseCatchup)
	})
}

// wouldKeep needs Player.mu. A stream that has been paused for a while and whose
// rest can be fetched again later can be given to somebody else without a question.
// Live without an archive cannot: what goes on meanwhile would be lost.
func (s *session) wouldKeep(now time.Time) bool {
	return !s.pausedAt.IsZero() && now.Sub(s.pausedAt) >= yieldPaused &&
		(s.item.way == wayCatchup || s.item.way == wayFilm || s.playing().days > 0)
}

// describe tells the line who is on the holder's stream and whether they would
// mind losing it: nobody minds a stream that has been paused for a while, a film
// that is paused or has minutes in the house, or one they agreed to give up.
func (p *Player) describe() {
	p.describing.Lock()
	defer p.describing.Unlock()
	st := p.d.Line.Status()
	src := st.Use.Source
	if st.Grant == "" {
		return
	}
	now := time.Now()
	p.mu.Lock()
	on := p.onUse(st.Use)
	yield := len(on) > 0
	var films []float64 // where films that are playing are
	back := false       // one of them had lent the line, and has it again
	who := make([]model.Viewer, 0, len(on))
	for _, s := range on {
		v := s.who
		v.Private = s.private
		if i := slices.IndexFunc(who, func(o model.Viewer) bool { return o.Screen == v.Screen }); i >= 0 {
			who[i].Private = who[i].Private && v.Private // two pictures of one screen are one to everybody else
		} else {
			who = append(who, v)
		}
		paused := !s.pausedAt.IsZero()
		switch {
		case s.item.way == wayFilm && !paused:
			films = append(films, s.run.pos)
			back = back || s.back
		case s.item.way != wayFilm && !s.wouldKeep(now):
			yield = false
		}
	}
	agreed := now.Before(p.agreed[src])
	p.mu.Unlock()
	if yield && back { // whoever had it for a few minutes and lost it is not to go through that again and again
		yield = p.d.Films.Status(src).Complete
	}
	for _, pos := range films {
		if yield && !p.d.Films.Status(src).Complete && p.d.Films.Ahead(src, pos) < enoughAhead {
			yield = false
		}
	}
	// Only sessions make this the player's to describe. A recording, or a film
	// coming in for later, speaks for itself.
	here := slices.DeleteFunc(slices.Clone(st.Use.Viewers), func(v model.Viewer) bool { return v.External })
	if st.Use.Use != model.UseFetch && !slices.Equal(here, who) {
		p.d.Line.Watching(src, who)
	}
	p.d.Line.Yield(src, yield || agreed)
}

// ---- what happens by itself ----

// Run watches the clock and the line until ctx ends, then ends every session and
// keeps every place.
func (p *Player) Run(ctx context.Context) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for ctx.Err() == nil {
		changed := p.d.Line.Changed()
		st := p.d.Line.Status()
		p.stagesFromLine(st)
		p.lamp()
		select {
		case <-changed:
		case <-tick.C:
		case <-ctx.Done():
			continue
		}
		p.tend(time.Now())
		// Changes come in bursts, and every one of them would be a round of this.
		sleep(ctx, 20*time.Millisecond)
	}
	p.mu.Lock()
	all := make([]*session, 0, len(p.sessions))
	for _, s := range p.sessions {
		all = append(all, s)
	}
	p.mu.Unlock()
	for _, s := range all {
		p.finish(s, "")
	}
	p.stop()
	p.mu.Lock()
	p.closed = true
	p.mu.Unlock()
	p.wg.Wait()
}

// tend is one look at every session.
func (p *Player) tend(now time.Time) {
	st := p.d.Line.Status()
	onAir, _, on := p.d.Live.OnAir()
	recording, isRecording := p.d.Recordings.Running()

	type end struct {
		s   *session
		why string
		to  *model.LineEnd
	}
	var ends []end
	var there []*session
	var away []Film
	var gone []string // screens whose picture lives off a feed that has gone to another of their pictures
	screens := map[string]*sitting{}
	var silent []model.SourceID // of screens that come first
	p.mu.Lock()
	for src, at := range p.failures {
		if now.Sub(at) >= failedFor {
			delete(p.failures, src)
		}
	}
	for k, b := range p.began {
		if now.Sub(b.at) >= beganFor {
			delete(p.began, k)
		}
	}
	for src, at := range p.agreed {
		if now.After(at) {
			delete(p.agreed, src)
		}
	}
	for k, n := range p.nos {
		if now.After(n.until) {
			delete(p.nos, k)
		}
	}
	for _, s := range p.sessions {
		if s.leaving != nil || s.ended {
			continue
		}
		if !s.open {
			continue
		}
		last := s.seenAt
		if s.external {
			last = s.fetched
		}
		if now.Sub(last) >= s.unfetched() {
			ends = append(ends, end{s: s})
			continue
		}
		loose := s.loose
		if why, to, gone := p.lost(s, st, onAir, on, now); gone {
			ends = append(ends, end{s, why, to})
			continue
		}
		if s.loose && !loose && s.item.way == wayLive {
			gone = append(gone, s.who.Screen)
			p.send(s.who.Screen, "notice", api.Notice{Say: sayFeedGone(s.item.title), Kind: "info"})
		}
		if s.external {
			// Nobody can be asked, so after the time for that question it is over.
			if s.still > 0 && now.Sub(s.began) >= s.still {
				ends = append(ends, end{s: s})
			} else if !s.away && now.Sub(s.seenAt) >= 3*awayAfter {
				s.away = true
				if s.film != nil {
					away = append(away, s.film)
				}
			}
			continue
		}
		if !s.away && now.Sub(s.seenAt) >= awayAfter {
			s.away = true
			if s.film != nil {
				away = append(away, s.film)
			}
			if s.who.First && s.src != "" {
				silent = append(silent, s.src)
			}
		}
		paused := !s.pausedAt.IsZero()
		alone := !slices.ContainsFunc(p.onSource(s.src), func(o *session) bool { return o.who.Screen != s.who.Screen }) &&
			!(isRecording && recording.Channel == s.playing().channel)
		if s.item.way == wayLive && paused && now.Sub(s.pausedAt) >= askPaused && alone && !s.loose &&
			!slices.ContainsFunc(there, func(o *session) bool { return o.who.Screen == s.who.Screen }) {
			there = append(there, s)
		} else {
			sits(screens, s)
		}
	}
	p.mu.Unlock()

	for _, f := range away {
		f.Rest(true)
	}
	if st.Taken == nil { // else it is kept from somebody, and they are told
		for _, src := range silent {
			p.d.Line.LetIn(src) // the TV may be on its other app by now
		}
	}
	for _, e := range ends {
		if e.to != nil { // who may read what is asked of the store, which nobody waits for with p.mu
			e.why = p.whyLost(p.asNow(e.s.who), e.s.item.title, *e.to)
		}
		p.finish(e.s, e.why)
	}
	for _, s := range there {
		p.askStill(s, sayStillThere(s.item.title), sayKeepIt, stillFor)
	}
	for screen, x := range screens {
		if x.due(now) {
			p.askStillWatching(screen, x)
		}
	}
	p.allowedOutside(now)
	p.describe()
	p.tellWaiting(st, now)
	p.tendTaken(st, now)
}

// lost needs p.mu. A live session is over when its channel is no longer coming in:
// at once when the line was taken from it, after a few seconds otherwise, because
// the reel may be reconnecting. to is whom it was given to, when it was; the sentence is about that then.
func (p *Player) lost(s *session, st model.LineStatus, onAir model.SourceID, on bool, now time.Time) (why string, to *model.LineEnd, gone bool) {
	if s.item.way != wayLive && s.item.way != wayCatchup || s.loose {
		return "", nil, false
	}
	taken := slices.IndexFunc(st.Ended, func(e model.LineEnd) bool {
		if s.grant != "" { // the one it asked for itself; one before it may have been for the same source
			return e.Grant == s.grant
		}
		return e.Source == s.src && e.At.After(s.began) && (st.Use.Source != s.src || st.Grant == "")
	})
	if s.item.way == wayCatchup {
		if taken < 0 {
			return "", nil, false
		}
	} else if on && onAir == s.src {
		s.goneAt = time.Time{}
		return "", nil, false
	}
	if taken >= 0 {
		e := st.Ended[taken]
		// Another picture of this very screen has the line now: what this one shows of the channel is on the disk, and
		// it plays that (beside.go). Nobody else took it.
		if e.To == nil && e.For.Source != "" && e.For.Who.Screen == s.who.Screen && len(p.pictures(s.who.Screen, s)) > 0 {
			s.loose = true
			return "", nil, false
		}
		s.lostTo = tvOf(s.who, e)
		return "", &e, true
	}
	if s.goneAt.IsZero() {
		s.goneAt = now
	}
	s.dropped = now.Sub(s.goneAt) >= goneFor
	return "The provider stopped sending " + s.item.title + ". " + sayPlaceHeld, nil, s.dropped
}

// askStill asks a screen where nothing has moved for a long time, and stops it
// when nobody answers.
func (p *Player) askStill(s *session, title, yes string, wait time.Duration) {
	p.mu.Lock()
	if s.asked {
		p.mu.Unlock()
		return
	}
	s.asked = true
	name, since := s.item.title, time.Now()
	p.mu.Unlock()
	p.spawn(func() {
		a := p.ask(s.ctx, []string{s.who.Screen}, api.Prompt{
			Title: title, Options: []api.PromptOption{{ID: "keep", Label: yes}}, Default: "stop",
		}, wait)
		p.mu.Lock()
		s.asked = false
		// Coming back to life counts as an answer.
		s.there = s.there || a.option == "keep" // a press like any other: a screen that went on by itself has somebody in front of it now
		alive := a.option == "keep" || s.touchAt.After(since)
		if alive {
			s.touchAt = time.Now()
			if !s.pausedAt.IsZero() {
				s.pausedAt = time.Now()
			}
		}
		over := s.ctx.Err() != nil
		p.mu.Unlock()
		if !alive && !over {
			p.finish(s, name+" stopped. "+sayPlaceHeld)
		}
	})
}

// filmBeat looks after what a film needs next: the rest of itself, or the next
// episode while there is time.
func (p *Player) filmBeat(s *session, st model.FilmStatus) {
	if st.BytesSec > 0 {
		p.mu.Lock()
		p.bytesSec, p.timed = st.BytesSec, true
		p.mu.Unlock()
	}
	if st.Complete {
		p.fetchNext(s)
		return
	}
	line := p.d.Line.Status()
	p.mu.Lock()
	pos, src := s.run.pos, s.src
	starved := st.Waiting != "disk" && line.Use.Source != src && !st.Fetching && line.State == model.LineBusy && line.Use.Use != model.UseFetch
	first := starved && !s.starved
	p.mu.Unlock()
	if first && p.d.Films.Ahead(src, pos) > 10 {
		return
	}
	p.mu.Lock()
	first = starved && !s.starved
	s.starved = starved
	p.mu.Unlock()
	if first {
		p.restIsWaiting(s, line)
	}
}

// fetchNext brings the next episode in once this one is here and nobody needs the
// line. It is asked for once; the film side queues it behind everything else.
func (p *Player) fetchNext(s *session) {
	p.mu.Lock()
	next, sent := s.item.next, s.next || s.guest || s.private // what comes in ahead says what is watched
	p.mu.Unlock()
	if sent || next == "" || !p.quiet() {
		return
	}
	p.mu.Lock()
	sent, s.next = s.next, true
	p.mu.Unlock()
	if sent {
		return
	}
	p.spawn(func() {
		ctx, cancel := context.WithTimeout(s.ctx, claimFor)
		defer cancel()
		it, err := p.resolve(ctx, s.who, api.Target{Key: next}, s.view)
		if err == nil && len(it.tries) > 0 && !p.d.Films.Status(it.tries[0].src).Complete {
			err = p.d.Films.Fetch(ctx, it.tries[0].src, it.tries[0].ext)
		}
		if err != nil {
			p.log.Warn("play: the next episode could not be fetched ahead")
			p.log.Debug("play: why the next episode could not be fetched", "error", err)
		}
	})
}

// Bring answers POST /api/titles/{key}/fetch: a film, an episode or the next one of a
// show comes into the house when nobody needs the line.
func (p *Player) Bring(ctx context.Context, who model.Viewer, key string, src model.SourceID) (model.FilmStatus, error) {
	p.mu.Lock()
	view := p.views[who.Screen]
	p.mu.Unlock()
	p.askLengths(ctx, who, api.Target{Key: key})
	it, err := p.resolve(ctx, who, api.Target{Key: key, Source: src}, view)
	if err != nil {
		return model.FilmStatus{}, err
	}
	if it.way != wayFilm {
		return model.FilmStatus{}, errNoFilm
	}
	// The page sends the version it puts first, which is no pick: another movie is not brought in ahead.
	if len(it.tries) == 0 || it.tries[0].choice.Run.Fit == copies.Far && !it.tries[0].choice.Picked {
		return model.FilmStatus{}, errMayBeAnother
	}
	x := it.tries[0]
	if err := p.d.Films.Fetch(ctx, x.src, x.ext); err != nil {
		return model.FilmStatus{}, fmt.Errorf("play: sending for a film: %w", err)
	}
	return p.d.Films.Status(x.src), nil
}

// DontBring answers DELETE /api/titles/{key}/fetch.
func (p *Player) DontBring(ctx context.Context, who model.Viewer, key string) error {
	it, err := p.resolve(ctx, who, api.Target{Key: key}, View{})
	if err != nil {
		return err
	}
	for _, x := range slices.Concat(it.tries, it.others, it.far) { // whichever copy it was
		if it.way == wayFilm && p.d.Films.Status(x.src).Queued {
			err = errors.Join(err, p.d.Films.Unfetch(x.src))
		}
	}
	return err
}

// quiet: nobody is known to use the line. Without engine extras other apps cannot
// be seen, and the provider's refusal is what protects them.
func (p *Player) quiet() bool {
	st := p.d.Line.Status()
	return st.State == model.LineFree || (st.State == model.LineUnknown && !st.Sees)
}

// lamp sends every screen the line as it may see it, when that changed.
func (p *Player) lamp() {
	online := p.d.Hub.Online()
	here := map[string]bool{}
	for _, v := range online {
		here[v.Screen] = true
		now := p.LineFor(v)
		p.mu.Lock()
		same := reflect.DeepEqual(p.lamps[v.Screen], now)
		p.lamps[v.Screen] = now
		p.mu.Unlock()
		if !same {
			p.send(v.Screen, "line", now)
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for screen := range p.lamps {
		if !here[screen] {
			delete(p.lamps, screen)
		}
	}
}
