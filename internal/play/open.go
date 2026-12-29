package play

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/model"
)

var errSlow = errors.New("play: no picture in time")

// tune tries the sources of a session until one gives a picture. It is bounded: by then
// there is a picture or a sentence. A source that says no is left at once. One that says
// nothing gets as long as this household's engine is known to take (pace.go), because the
// next one would start from nothing and take as long again.
func (p *Player) tune(s *session) {
	p.leftBehind(s)
	it := *s.item
	it.tries = slices.Clone(it.tries)
	began := time.Now()
	deadline := began.Add(tuneLimit)
	usual := p.paceOf(it.way)
	other := sayBackup // what trying the next source is called
	if it.way == wayFilm {
		other = sayOtherSource
	}
	var err, cannot, taken error // taken: the connection was, and what is saved was tried instead
	var quiet []model.SourceID   // gave nothing in their time, which may be the engine's doing
	joinedInstead, once := false, false
	for i := 0; i < len(it.tries) && s.ctx.Err() == nil; i++ {
		left := time.Until(deadline)
		if left <= 0 {
			break
		}
		if (i > 0 || it.odd+it.shut > 0) && !joinedInstead {
			p.stageTo(s, "opening", other)
		}
		last := i == len(it.tries)-1
		patience := func(extra time.Duration) time.Duration {
			if last {
				return left
			}
			return usual.tryFor(left, extra)
		}
		now := it // the session's own from here on; it stays the tuner's
		now.tries = slices.Clone(it.tries)
		tried, before := time.Now(), err
		src := now.tries[i].src
		p.mu.Lock()
		s.item, s.took = &now, ""
		p.mu.Unlock()
		x := now.tries[i]
		x.spare = p.saved(&now, i) >= 0
		if err = p.attempt(s, &now, x, usual, patience, left); err == nil {
			p.gave(slices.DeleteFunc(quiet, func(q model.SourceID) bool { return q == src }))
			p.settled(s, now.tries[i], nil, nil)
			return
		}
		if errors.Is(err, errCrowded) {
			p.settled(s, try{}, nil, errCrowded)
			return
		}
		if odd, is := errors.AsType[*wrongLength](err); is {
			p.gave(quiet) // the provider is there, so whoever was silent has nothing to send
			quiet, err = nil, before
			p.log.Info("play: a copy is far longer or shorter than the film", "source", src, "seconds", odd.choice.Run.Seconds)
			it.setAside(i, odd.choice)
			i--
			continue
		}
		if odd, is := errors.AsType[*otherSound](err); is {
			// The provider is there, so whoever was silent has nothing to send.
			p.gave(quiet)
			quiet, err = nil, before
			p.log.Info("play: a copy is in another language than its label says", "source", src, "labelled", odd.choice.Copy.Lang, "is", odd.choice.Lang)
			it.turnedOut(i, odd.choice)
			i--
			continue
		}
		_, inUse := errors.AsType[*model.Busy](err)
		if inUse = inUse || errors.Is(err, model.ErrLineBusy); !inUse && p.takenByApp(src, tried) != nil {
			inUse, err = true, errors.Join(err, model.ErrLineBusy) // troubleFor finds out who it is
		}
		if it.here != nil && s.ctx.Err() == nil && (inUse || last) {
			it, i = *it.here, -1 // the rest cannot be had, but some of it is in the house
			continue
		}
		if j := p.saved(&it, i); inUse && j >= 0 && s.ctx.Err() == nil {
			taken, i = err, j-1 // nor this copy, but another one is all here
			continue
		}
		if b, busy := errors.AsType[*model.Busy](err); inUse {
			// The holder may have just come on with the very channel we want.
			if busy && !joinedInstead && it.way == wayLive && !it.explicit && b.Holder.Channel != "" &&
				slices.ContainsFunc(it.tries, func(x try) bool { return x.channel == b.Holder.Channel }) {
				joinedInstead, i = true, -1
				p.preferOnAir(&it)
				if s.who.First && b.Holder.External == nil {
					it.prefer(b.Holder.Source, b.Holder.Channel) // also while it is only being opened: the reel waits for that
				}
				continue
			}
			break
		}
		if s.ctx.Err() != nil {
			break
		}
		p.log.Info("play: a source gave no picture", "source", src, "after", time.Since(tried).Round(100*time.Millisecond))
		p.log.Debug("play: why it gave no picture", "source", src, "error", err) // may name an address
		if errors.Is(err, errSlow) {
			quiet = append(quiet, src)
			continue
		}
		if no, ok := errors.AsType[*Problem](err); ok && no.Code == CannotShow {
			if cannot == nil { // not here, which is this screen's doing and says nothing about the source
				cannot = err
			}
			continue
		}
		if !down(err) {
			p.gave([]model.SourceID{src})
			continue
		}
		// The engine or the provider could not be reached. When that was quick and is true of
		// everything, it may be starting: everybody is asked once more.
		if last && !once && len(quiet) == 0 && time.Since(began) < againUntil {
			once, i = true, -1
			sleep(s.ctx, againAfter)
			p.stageTo(s, "opening", sayOnceMore)
			joinedInstead = true // the words are said
		}
	}
	if s.ctx.Err() != nil {
		p.settled(s, try{}, nil, s.ctx.Err())
		return
	}
	if len(quiet) > 0 {
		p.learn(it.way, pace.silent)
	}
	if taken != nil {
		err = taken // what is saved did not play either, and the connection is what can be had
	}
	// A second picture never gets the sheet: that would offer to take the line from somebody.
	p.mu.Lock()
	guest := s.guest
	p.mu.Unlock()
	if _, busy := errors.AsType[*model.Busy](err); guest && (busy || errors.Is(err, model.ErrLineBusy)) {
		p.settled(s, try{}, nil, errNeedsLine)
		return
	}
	if cannot != nil && !errors.Is(err, model.ErrLineBusy) {
		if _, busy := errors.AsType[*model.Busy](err); !busy {
			err = cannot // the one thing that can be said for sure
		}
	}
	if err == nil && it.shut > 0 {
		c, no := p.mayBeAnother(s.who, &it)
		p.settled(s, try{}, c, no)
		return
	}
	p.settled(s, try{}, p.troubleFor(s.ctx, s.who, &it, err), nil)
}

// saved is the first copy of a film or an episode behind the ith that is all on the server and that this screen
// can play, -1 for none. It plays when the one ahead of it cannot come in because the connection is taken:
// subtitles or a better picture are no reason to ask anybody for it. One the person picked is asked for.
func (p *Player) saved(it *item, i int) int {
	if it.way != wayFilm || it.tries[i].choice.Picked {
		return -1
	}
	for j := i + 1; j < len(it.tries); j++ {
		if it.tries[j].choice.Way.Mode != "" && p.d.Films.Status(it.tries[j].src).Complete {
			return j
		}
	}
	return -1
}

// down: nobody could be reached, which says nothing about this source.
func down(err error) bool { return errors.Is(err, model.ErrUnavailable) }

// gave notes the sources that gave no picture though the engine was there: they are tried last for a while.
func (p *Player) gave(none []model.SourceID) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, src := range none {
		p.failures[src] = time.Now()
	}
}

// takenByApp says whether a grant for a source was lost to another app since a moment.
// It came on in the same moment, and troubleFor finds it on the line.
func (p *Player) takenByApp(src model.SourceID, since time.Time) *model.ExternalUse {
	for _, e := range p.d.Line.Status().Ended {
		if e.To != nil && e.Source == src && !e.At.Before(since) {
			return e.To
		}
	}
	return nil
}

// attempt opens one source and waits for its first picture: as long as patience says when
// nothing at all arrives, most once bytes are coming in and a picture is only a matter of time.
func (p *Player) attempt(s *session, it *item, x try, usual pace, patience func(extra time.Duration) time.Duration, most time.Duration) error {
	// The context outlives the attempt when it works out: what is opened with it may
	// hold on to it.
	ctx, cancel := context.WithCancel(s.ctx)
	needsLine := it.way == wayLive || it.way == wayCatchup || it.way == wayFilm
	var over atomic.Bool // decided: by the picture, or by the clock
	watch, watched := context.WithCancel(ctx)
	defer watched()
	go func() {
		if p.outOfTime(watch, s, x, usual, patience, most) && over.CompareAndSwap(false, true) {
			cancel()
		}
	}()
	fail := func(err error) error {
		tooLate := !over.CompareAndSwap(false, true) && s.ctx.Err() == nil
		cancel()
		p.detach(s)
		if tooLate {
			return errSlow
		}
		return err
	}
	var asked atomic.Bool // written where the line is given, which can be another goroutine
	won := func() error {
		if !over.CompareAndSwap(false, true) {
			return fail(errSlow) // the picture and the end of our patience crossed
		}
		p.mu.Lock()
		took := s.took
		p.mu.Unlock()
		// How quick the engine was, when it was asked for this and had nobody to stop first.
		if st := p.d.Line.Status(); asked.Load() && took == "" && st.Grant != "" && st.Use.Source == x.src && !st.Asked.IsZero() && !st.Bytes.IsZero() {
			p.learn(it.way, func(c pace) pace { return c.answered(st.Bytes.Sub(st.Asked)) })
		}
		return nil
	}

	p.mu.Lock()
	if needsLine {
		s.src = x.src
	}
	p.mu.Unlock()
	grant := func(pri model.Priority) (model.Grant, error) {
		asked.Store(true)
		return p.claim(ctx, s, it, x, pri)
	}

	if it.way == wayFilm {
		p.begin(s, it, x.runs())
		film, err := p.d.Films.Open(ctx, FilmAsk{Source: x.src, Ext: x.ext, From: it.at, View: s.view, Stereo: it.wish.Stereo, Surround: it.wish.Surround, Save: it.wish.Picture == "save", Languages: it.listens(), Grant: grant,
			Original: s.external})
		if err != nil {
			return fail(err)
		}
		info := film.Info()
		if now, far := it.ofAnotherLength(x, info.Seconds); far {
			film.Close() // as below
			return fail(&wrongLength{now})
		}
		if now, odd := it.surprises(x, info, p.asks(s.view)); odd {
			film.Close() // before anybody hears it, and before the next one asks for the line
			return fail(&otherSound{now})
		}
		if err := p.makes(s, film.Path()); err != nil {
			film.Close()
			return fail(err)
		}
		if i := slices.IndexFunc(it.tries, func(t try) bool { return t.src == x.src }); i >= 0 {
			p.opens(it, i, info.Seconds)
		}
		if info.Seconds > 0 {
			p.begin(s, it, info.Seconds)
		}
		p.mu.Lock()
		s.film, s.path, s.quality, s.joined = film, film.Path(), info.Quality, !asked.Load()
		if info.Seconds > 0 {
			s.run.dur, it.dur = info.Seconds, info.Seconds
		}
		s.run.credits = film.Credits()
		p.mu.Unlock()
		return won()
	}

	var r model.LiveReader
	var err error
	live := func() (model.Grant, error) { return grant(model.PriPerson) }
	switch it.way {
	case wayLive:
		r, err = p.d.Live.Join(ctx, x.src, x.channel, live)
	case wayCatchup:
		r, err = p.d.Live.Catchup(ctx, x.src, x.channel, it.from, it.to, live)
	case wayReel:
		r, err = p.d.Live.Replay(ctx, x.channel, it.from, it.to)
	case wayKept:
		r, err = p.d.Recordings.Open(ctx, it.rec.ID)
	}
	if err != nil {
		return fail(err)
	}
	if err := p.keptTo(s, it, x.channel, r); err != nil {
		r.Close()
		return fail(err)
	}
	view := s.view
	view.Wish, view.Safe = it.wish, p.careful(s.who.Screen, x.src, view.Safe)
	fitted := p.d.Live.Fit(r, view)
	p.mu.Lock()
	s.reader, s.joined = fitted, !asked.Load()
	p.mu.Unlock()
	s.gotOnce.Do(func() { close(s.got) })
	// What is on the disk already says before anything is made of it.
	if screen, ok := fitted.(model.LiveScreen); ok {
		if err := p.makes(s, screen.Path()); err != nil {
			return fail(err)
		}
	}
	if err := fitted.Playlist(ctx, io.Discard); err != nil {
		return fail(err)
	}
	if it.way == wayKept {
		p.atProgram(s, it, fitted)
	}
	q, path := fitted.Quality(), "as is"
	if screen, ok := fitted.(model.LiveScreen); ok {
		path = screen.Path()
	}
	if err := p.makes(s, path); err != nil {
		return fail(err)
	}
	p.mu.Lock()
	s.quality, s.path = q, path
	p.mu.Unlock()
	return won()
}

// careful says whether a screen is given a source converted because it could not decode it as it comes, now
// or another time since the start. That is this screen's trouble and nobody else's.
func (p *Player) careful(screen string, src model.SourceID, now bool) bool {
	if src == "" {
		return now
	}
	k := [2]string{screen, string(src)}
	p.mu.Lock()
	defer p.mu.Unlock()
	if now {
		p.fragile[k] = true
	}
	return p.fragile[k]
}

// outOfTime watches an attempt, says how it is going, and returns true when it has had its
// time. The time counts from when the provider was asked, not from the press: the line may
// have had to come free first. Once bytes come in there is no hurry, and what is on its way
// at the very end gets a moment more: it would be a pity to hang up on a picture.
func (p *Player) outOfTime(ctx context.Context, s *session, x try, usual pace, patience func(extra time.Duration) time.Duration, most time.Duration) bool {
	began := time.Now()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-tick.C:
		case <-ctx.Done():
			return false
		}
		now, st := time.Now(), p.d.Line.Status()
		ours := st.Grant != "" && st.Use.Source == x.src
		if ours && st.Step == model.StepBytes {
			if now.Sub(began) >= most+comesFor {
				return true
			}
			continue
		}
		if now.Sub(began) >= most {
			return true
		}
		asked := began.Add(handover)
		if ours && !st.Asked.IsZero() {
			asked = st.Asked
		}
		p.mu.Lock()
		took := s.took
		p.mu.Unlock()
		more := extra(st, took != "", now)
		waited := now.Sub(asked)
		if waited >= patience(more) {
			return true
		}
		if ours && !st.Asked.IsZero() {
			switch {
			case waited >= max(longWait, 2*usual.slow()):
				p.stageTo(s, "opening", sayStillNothing)
			case waited < usual.slow():
			case more >= wakeExtra:
				p.stageTo(s, "opening", sayWaking)
			default:
				p.stageTo(s, "opening", slowProvider)
			}
		}
	}
}

func sleep(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
	case <-ctx.Done():
	}
}

func (p *Player) detach(s *session) {
	p.mu.Lock()
	r, f := s.reader, s.film
	s.reader, s.film, s.src = nil, nil, ""
	p.mu.Unlock()
	if r != nil {
		r.Close()
	}
	if f != nil {
		f.Close()
	}
}

// claim asks for the line on behalf of a session. It is also what a film calls
// later on, whenever it needs more bytes.
func (p *Player) claim(ctx context.Context, s *session, it *item, x try, pri model.Priority) (model.Grant, error) {
	p.mu.Lock()
	if s.ended || s.leaving != nil {
		p.mu.Unlock()
		return nil, errOver
	}
	before := p.d.Line.Status()
	// A second picture takes nothing and comes first nowhere, also on a screen that does.
	beside, instead := p.besides(s), ""
	if beside {
		instead = p.instead(s, before)
	}
	// A screen that comes first takes nothing to fetch what is saved in another copy. One that is running on
	// this copy and needs the rest of it is another matter.
	first := s.who.First && s.there && !s.gave && pri == model.PriPerson && !beside && (s.open || !x.spare)
	if first && !s.same && it.way == wayLive && !it.explicit && before.Grant != "" && before.Use.Use == model.UseLive &&
		before.Use.Channel == x.channel && before.Use.Source != x.src {
		// Somebody has just come on with the very channel this one wants, in another feed. That is
		// for joining, not for taking.
		s.same = true
		p.mu.Unlock()
		return nil, &model.Busy{Holder: before.Use, CanTake: true}
	}
	take := s.take && !beside
	s.take = false // one confirmation is good for one takeover
	pressed, rest := s.pressed, s.open
	if rest {
		pressed = s.anew // a film that needs the rest of itself, for which mostly nobody has pressed
	}
	p.mu.Unlock()
	c := model.Claim{
		Use: model.UseLive, Source: x.src, Channel: x.channel, Key: it.key, Title: it.title, Priority: pri,
		Who: s.who, Take: take, First: first, Pressed: pressed, Reason: saySwitched(s.who.Name, it.title), Beside: beside, Instead: instead,
	}
	p.mu.Lock()
	if s.private {
		c.Who.Private, c.Reason = true, saySwitched(s.who.Name, somethingElse)
	}
	p.mu.Unlock()
	switch it.way {
	case wayCatchup:
		c.Use = model.UseCatchup
	case wayFilm:
		c.Use = model.UseFilm
		if pri == model.PriFetch {
			c.Use = model.UseFetch
		}
	}
	ctx, cancel := context.WithTimeout(ctx, claimFor)
	defer cancel()
	g, err := p.d.Line.Claim(ctx, c)
	if err != nil {
		if b, busy := errors.AsType[*model.Busy](err); busy && b.Kept && first && !rest && !pressed.IsZero() {
			p.mu.Lock()
			s.wished = true
			p.mu.Unlock()
		}
		return nil, err
	}
	p.mu.Lock()
	delete(p.agreed, x.src)
	s.grant = g.ID()
	s.back = s.back || first && rest && before.Grant != "" && before.Use.Source != x.src
	if rest {
		s.anew = time.Time{}
	}
	if take && len(before.Others) > 0 {
		s.took = before.Others[0].Client
	}
	p.mu.Unlock()
	return g, nil
}

// settled ends the tuning, one way or the other, and tells whoever is waiting: the
// request that started it, or the screen when it already has its session.
func (p *Player) settled(s *session, x try, trouble *api.Conflict, err error) {
	now := time.Now()
	p.mu.Lock()
	s.open, s.trouble = true, trouble
	if s.err == nil {
		s.err = err
	}
	s.seenAt, s.beatAt, s.fetched = now, now, now
	ok := trouble == nil && s.err == nil
	failed := s.err
	if ok {
		s.state = "playing"
		delete(p.failures, x.src)
	}
	replied, q, wished := s.replied, s.quality, s.wished && trouble != nil
	p.mu.Unlock()
	if wished {
		p.waitsAnyway(s)
	}
	close(s.opened)

	if !ok {
		if replied {
			if no, is := errors.AsType[*Problem](failed); trouble == nil && is {
				// A second picture that was refused after its screen had the session: the sentence, and nothing to press.
				trouble = &api.Conflict{Title: no.Message, Holder: nobody(p.LineFor(s.who)), Options: []api.ConflictOption{}}
			}
			if trouble != nil {
				p.send(s.who.Screen, "stage", api.Stage{Session: s.id, Stage: "failed", Ms: time.Since(s.began).Milliseconds(), Say: trouble.Title, Trouble: trouble})
			}
			p.finish(s, "")
		}
		return
	}
	p.stageTo(s, "picture", sayPicture)
	p.describe()
	if x.src != "" && q.Measured {
		if old, known := p.d.Store.Measured(x.src); !known || old != q {
			ctx, cancel := context.WithTimeout(p.ctx, saveLimit)
			defer cancel()
			if err := p.d.Store.SaveMeasured(ctx, x.src, q); err != nil {
				p.log.Error("play: saving what a source really is", "error", err)
			}
		}
	}
}

// ---- what the browser gets ----

func (p *Player) card(profile string, it *item) api.Card {
	if it.way == wayKept {
		return it.rec.Card
	}
	if c, ok := p.d.Catalog.Card(profile, it.key); ok {
		return c
	}
	return api.Card{Key: it.key, Kind: it.kind, Title: it.title}
}

// marked is card with their marks and place on a recording too, which the recorder's card comes without. Only for
// an answer, never under p.mu: it looks through the recordings.
func (p *Player) marked(profile string, it *item) api.Card {
	c := p.card(profile, it)
	if it.way == wayKept {
		// What the recorder hides of a locked channel stays hidden.
		if m, ok := p.d.Catalog.Card(profile, it.key); ok {
			c.Seen, c.Progress = m.Seen, m.Progress
		}
	}
	return c
}

func (p *Player) answer(s *session) *api.Session {
	p.mu.Lock()
	it, x, q, path := *s.item, s.playing(), s.quality, s.path
	reader, film, joined, src := s.reader, s.film, s.joined, s.src
	p.mu.Unlock()
	if !q.Measured {
		if m, ok := p.d.Store.Measured(x.src); ok {
			q = m
		}
	}
	profile := s.who.Profile
	ctx, cancel := context.WithTimeout(p.ctx, saveLimit)
	defer cancel()
	chosen, err := p.d.Store.Tracks(ctx, profile, it.tracksKey())
	if err != nil {
		p.log.Error("play: reading the chosen tracks", "error", err) // it plays with the usual ones
	}
	out := &api.Session{
		ID: s.id, Key: it.key, Kind: it.kind, Mode: "hls", URL: p.mediaURL(s, "index.m3u8"),
		Card: p.marked(profile, &it), Duration: it.dur, Quality: q, Path: path, Joined: joined && it.way == wayLive,
		With: p.with(s, src), External: s.external,
	}
	p.mu.Lock()
	out.Private = s.private
	p.mu.Unlock()
	if chosen != (api.TracksChoice{}) {
		out.Choice = &chosen
	}
	neighbour := func(key string) *api.Card {
		if key == "" || !p.d.Catalog.Allowed(profile, key) {
			return nil
		}
		c, ok := p.d.Catalog.Card(profile, key)
		if !ok {
			return nil
		}
		if p.shut(s.who, key) {
			if strings.HasPrefix(key, "r:") {
				return nil
			}
			c.On, c.Lock = nil, api.LockShut // the channel is no secret, what is on is
		}
		if c.Play == nil {
			c.Play = &api.Target{Key: key}
		}
		return &c
	}
	if it.way != wayKept {
		out.Source = x.src
	}
	switch it.way {
	case wayFilm:
		out.Start = it.at
		if film != nil {
			out.Chapters = film.Info().Chapters
			if film.Mode() == "file" {
				out.Mode, out.URL = "file", p.mediaURL(s, "file")
			}
			for _, t := range film.Info().Tracks {
				if t.Kind == "audio" {
					out.Audio = append(out.Audio, t)
				}
			}
			for _, t := range film.Text() {
				if t.URL != "" {
					t.URL = p.mediaURL(s, t.URL)
				}
				out.Text = append(out.Text, t)
			}
			out.Credits = film.Credits()
		}
		p.houseTracks(ctx, s, &it, out, s.view.Caps)
		out.Prev, out.Next = neighbour(it.prev), neighbour(it.next)
		if out.Next != nil && out.Credits == 0 {
			out.Credits = guessCredits(it.dur)
		}
		for i, t := range slices.Concat(it.tries, it.others, it.far) {
			c := *t.choice
			if t.src == x.src && film != nil { // open by now, so its header is known
				c = c.Opened(copies.Of(film.Info()), it.wish, p.asks(s.view))
			}
			line := api.CopyOf(&c, it.wish)
			line.RawName, line.Best = t.rawName, i == 0
			out.Variants = append(out.Variants, asRow(line))
			if t.src == x.src {
				out.Line = line.Line
				if line.Way == "changed" || c.Way.Path == "audio converted" || c.Facts.HDR() && !s.view.Caps.HDR {
					out.Here = line.Here
				}
			}
		}
	case wayKept:
		if c := comes(reader, it.caps); c != nil {
			out.Line, out.Here, out.Rate, out.Audio, out.Text = c.Line, c.Here, c.Rate, c.Audio, c.Text
		}
		out.Start = it.at
		out.Chapters = it.parts()
		out.Prev, out.Next = neighbour(it.prev), neighbour(it.next)
		out.Credits = it.goesOn()
	default:
		out.Live = p.liveInfo(reader, x.channel, x.days, &it)
		p.offers(s, out.Live, &it, x.channel, x.days)
		out.Live.Room = p.room(s, &it)
		if !it.from.IsZero() {
			out.Start = max(0, float64(out.Live.Edge-it.from.Unix()))
		}
		if it.kind == "channel" {
			prev, next := p.d.Catalog.Around(it.key)
			out.Prev, out.Next = neighbour(prev), neighbour(next)
		}
		if it.way == wayCatchup || it.way == wayReel {
			// It ends with the program, and then there is the one that followed.
			out.Prev, out.Next = nil, p.following(s.who, &it)
			out.Credits = float64(it.to.Unix()) - pastOffer
		}
		if c := out.Live.Comes; c != nil {
			out.Line, out.Here, out.Rate, out.Audio, out.Text = c.Line, c.Here, c.Rate, c.Audio, c.Text
		}
		feeds := it.tries
		if it.explicit { // no other one is tried, and all of them can still be picked
			feeds = it.feeds
		}
		for i, t := range feeds {
			m, _ := p.d.Store.Measured(t.src)
			out.Variants = append(out.Variants, api.CopyLine{Source: t.src, Label: t.label, RawName: t.rawName, Spec: spec(m), Best: i == 0})
		}
		out.Actions = p.liveActions(&it, out.Live)
	}
	return out
}

// following is the program after the one an item shows, on the same channel.
func (p *Player) following(who model.Viewer, it *item) *api.Card {
	for _, pr := range p.d.Catalog.Programs(it.channel(), it.to.Add(time.Second), it.to.Add(time.Hour)) {
		if pr.Start < it.to.Add(-time.Minute).Unix() || pr.Start > time.Now().Unix() || pr.Title == "" { // what has not been on cannot be played
			continue
		}
		if p.guard(who, it.channel(), it.title, time.Unix(pr.Start, 0)) != nil {
			return nil
		}
		c := p.card(who.Profile, it)
		if c.Sub = c.Title; c.Sub == pr.Title {
			c.Sub = ""
		}
		c.Kind, c.Title, c.Starts, c.On, c.Progress = "program", pr.Title, pr.Start, nil, nil
		c.Play = &api.Target{Key: it.key, Start: pr.Start, Stop: pr.Stop}
		return &c
	}
	return nil
}

func (p *Player) liveInfo(r model.LiveReader, channel string, days int, it *item) *api.LiveInfo {
	now := time.Now()
	start, edge := now, now
	if r != nil {
		if a, b := r.Window(); !b.IsZero() {
			start, edge = a, b
		}
	}
	l := &api.LiveInfo{WindowStart: start.Unix(), Edge: edge.Unix(), Catchup: days}
	switch past := it.way == wayCatchup || it.way == wayReel; {
	case past && !it.to.IsZero() && it.to.Before(now):
		l.Ends = max(l.Edge, it.to.Unix())
	case past:
		l.Now = now.Unix()
	}
	// Never null on the wire: the web app looks through the list, and a channel without listings has an empty one.
	l.Programs = append([]model.Program{}, p.d.Catalog.Programs(channel, start, edge.Add(3*time.Hour))...)
	l.Comes = comes(r, it.caps)
	return l
}

// comes says what a channel sends and what becomes of it on this screen; nil before anybody knows.
func comes(r model.LiveReader, caps api.Caps) *api.Comes {
	screen, ok := r.(model.LiveScreen)
	if !ok {
		return nil
	}
	q := r.Quality()
	if !q.Measured {
		return nil
	}
	c := &api.Comes{Quality: q, Rate: screen.Rate(), Path: screen.Path(), Line: spec(q)}
	f := &model.Facts{Width: q.Width, Height: q.Height, Range: q.Range, Audio: []model.Sound{{Codec: q.Audio, Channels: q.Channels}}}
	if s := copies.SoundName(q.Channels); s != "" {
		c.Line = strings.TrimPrefix(c.Line+", "+s, ", ")
	}
	if g, ok := r.(interface{ Gets() copies.Gets }); ok {
		c.Here = copies.ChannelHere(f, g.Gets(), copies.Screen(caps))
	}
	for _, t := range screen.Tracks() {
		if t.Kind == "audio" {
			c.Audio = append(c.Audio, t)
		} else {
			c.Text = append(c.Text, api.TextTrack{Track: t})
		}
	}
	return c
}

// liveActions are the two things worth a button: the beginning, and keeping it.
func (p *Player) liveActions(it *item, l *api.LiveInfo) []api.Action {
	var out []api.Action
	now := time.Now().Unix()
	for _, pr := range l.Programs {
		if pr.Start > now || pr.Stop <= now {
			continue
		}
		if pr.Start >= l.WindowStart-int64(model.LateStart.Seconds()) && pr.Start < l.Edge-60 {
			out = append(out, api.Action{ID: "start-over", Label: sayFromStart, Target: &api.Target{Key: it.key, Start: pr.Start}})
		}
		rec, on := p.d.Recordings.Running()
		if !on || rec.Channel != it.channel() {
			out = append(out, api.Action{ID: "record", Label: sayRecordIt, Note: pr.Title, Target: &api.Target{Key: it.key, Start: pr.Start, Stop: pr.Stop}})
		}
		break
	}
	return out
}

// onWire is some viewers without what stays on the server.
func onWire(vs []model.Viewer) []model.Viewer {
	out := slices.Clone(vs)
	for i := range out {
		out[i].Addr = ""
	}
	return out
}

// with lists who else is on the same stream.
func (p *Player) with(s *session, src model.SourceID) []model.Viewer {
	if src == "" {
		return nil
	}
	out := onWire(slices.DeleteFunc(p.viewersOf(src, s), func(v model.Viewer) bool { return v.Screen == s.who.Screen || v.Private }))
	for _, u := range p.d.Line.Status().Others {
		if u.Source == src && !s.who.SameBox(u) { // the other app on this very box is no company
			out = append(out, model.Viewer{Name: u.Client, Where: u.Client, External: true})
		}
	}
	return out
}

// noteJoined tells a screen whose company it is in.
func (p *Player) noteJoined(s *session) {
	p.mu.Lock()
	it, src := *s.item, s.src
	p.mu.Unlock()
	if it.way != wayLive {
		return
	}
	if w := p.with(s, src); len(w) > 0 && w[0].Where != "" {
		p.send(s.who.Screen, "notice", api.Notice{Say: sayJoined(w[0], it.title), Kind: "info"})
	}
}

// ---- stages ----

var stages = map[string]int{"line": 1, "opening": 2, "bytes": 3, "picture": 4}

// How far along a step its words are. A later one replaces an earlier one, never the
// other way round.
var words = map[string]int{sayChanging: 1, slowProvider: 2, sayWaking: 2, sayStillNothing: 3}

// stageTo reports a step once; the words of a step may change while it lasts. Trying
// something else begins the step again.
func (p *Player) stageTo(s *session, stage, say string) { p.stageAt(s, stage, say, time.Time{}) }

// stageAt is stageTo with the moment the words are about.
func (p *Player) stageAt(s *session, stage, say string, at time.Time) {
	n := stages[stage]
	other := say == sayOtherSource || say == sayBackup || say == sayOnceMore
	p.mu.Lock()
	if !other && (n < s.stage || n == s.stage && words[say] <= s.said) {
		p.mu.Unlock()
		return
	}
	s.stage, s.said = n, words[say]
	usual := p.paces[s.item.way.pace()]
	p.mu.Unlock()
	out := api.Stage{Session: s.id, Stage: stage, Ms: time.Since(s.began).Milliseconds(), Say: say, Usual: int64(usual.Usual * 1000)}
	if !at.IsZero() {
		out.At = at.Unix()
	}
	p.send(s.who.Screen, "stage", out)
}

// stagesFromLine passes on how far the opening has come at the provider's end.
func (p *Player) stagesFromLine(st model.LineStatus) {
	if st.Grant == "" {
		return
	}
	waiting, going := map[*session]string{}, map[*session]time.Time{}
	p.mu.Lock()
	var tuning []*session
	for _, s := range p.sessions {
		if !s.open && s.src == st.Use.Source {
			tuning = append(tuning, s)
			waiting[s] = sayWaiting
			if s.item.way == wayCatchup {
				going[s] = s.item.from
			}
			if s.took != "" {
				waiting[s] = sayTaking(s.took)
			}
		}
	}
	p.mu.Unlock()
	for _, s := range tuning {
		switch st.Step {
		case model.StepOpening:
			p.stageTo(s, "opening", waiting[s])
		case model.StepChanging: // the last thing we had on still counts at the provider
			if waiting[s] == sayWaiting {
				waiting[s] = sayChanging
			}
			p.stageTo(s, "opening", waiting[s])
		case model.StepBytes:
			p.stageTo(s, "opening", waiting[s]) // in case it went by too fast to see
			if at, ok := going[s]; ok {         // the archive begins on a minute, and winds on to the moment
				p.stageAt(s, "bytes", sayWinding(Clock(at.In(p.o.Zone()), p.clock24(s.who))), at)
				continue
			}
			p.stageTo(s, "bytes", sayFirstBytes)
		}
	}
}

func (p *Player) send(screen, event string, data any) {
	if screen != "" {
		p.d.Hub.Send(screen, event, data)
	}
}
