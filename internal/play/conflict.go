package play

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// troubleFor turns why nothing plays into the sheet for it.
func (p *Player) troubleFor(ctx context.Context, who model.Viewer, it *item, err error) *api.Conflict {
	if err == nil && it.odd > 0 {
		return p.unexpected(who, it)
	}
	if said, ok := errors.AsType[*Problem](err); ok {
		if ch, known := p.d.Catalog.Channel(it.key); known && said.Code == CannotShow && it.explicit && len(ch.Variants) > 1 {
			// They picked this one. What the others have is worth a try, and it is theirs to say.
			return p.aside(who, said.Message, "", api.ConflictOption{ID: "other", Label: sayOtherFeed, Target: &api.Target{Key: it.key}}, again)
		}
		return p.without(who, it, said.Message) // it knows better than we do why
	}
	b, busy := errors.AsType[*model.Busy](err)
	if busy && !b.Unknown {
		return p.busyWith(who, it, b)
	}
	if busy || errors.Is(err, model.ErrLineBusy) {
		// The provider refused although nobody was seen. Look once more: whoever took
		// it a moment ago may show up now.
		look, cancel := context.WithTimeout(ctx, 3*time.Second)
		p.d.Line.Look(look)
		cancel()
		if st := p.d.Line.Status(); len(st.Others) > 0 && st.Grant == "" {
			return p.busyWith(who, it, &model.Busy{Holder: st.Use, CanTake: who.Adult})
		}
		return p.sheet(who, sayUnseen, "", again)
	}
	if errors.Is(err, errSlow) && it.odd+it.shut == 0 {
		return p.without(who, it, sayDown)
	}
	if errors.Is(err, model.ErrUnavailable) && it.odd+it.shut == 0 { // else it has just sent another copy
		return p.aside(who, sayDown, "", again) // for every copy alike
	}
	// It said no, or what it sent has no picture in it: the provider is there, this isn't.
	return p.without(who, it, it.notComing())
}

var again = api.ConflictOption{ID: "again", Label: sayAgain}

// sheet adds what every sheet has: who has the line, and what plays right now.
func (p *Player) sheet(who model.Viewer, title, body string, options ...api.ConflictOption) *api.Conflict {
	c := &api.Conflict{Title: title, Body: body, Holder: p.LineFor(who), Options: options}
	c.ID = c.Holder.Holder
	if c.Options == nil {
		c.Options = []api.ConflictOption{}
	}
	// The big button never stops anybody.
	if i := slices.IndexFunc(options, func(o api.ConflictOption) bool { return !o.Stops }); i >= 0 {
		options[i].Primary = true
	}
	c.Free = p.playsNow(who)
	return c
}

// aside is a sheet about a film or the provider and not about who has the line. Nobody is named in it, also not in what a
// screen is sent and does not draw, and it names no holder: it stays as it is when somebody else starts or stops.
func (p *Player) aside(who model.Viewer, title, body string, options ...api.ConflictOption) *api.Conflict {
	c := p.sheet(who, title, body, options...)
	c.ID, c.Holder = "", api.Line{State: c.Holder.State}
	return c
}

// which is an aside about which version to play. The film is here, so nothing else is offered in its place.
func (p *Player) which(who model.Viewer, title, body string, options ...api.ConflictOption) *api.Conflict {
	c := p.aside(who, title, body, options...)
	c.Free = nil
	return c
}

// playsNow is docs/LINE.md rule 5: the channel that is on, then what is on the disk.
func (p *Player) playsNow(who model.Viewer) []api.Card {
	var out []api.Card
	st := p.d.Line.Status()
	if _, ch, on := p.d.Live.OnAir(); on && p.d.Catalog.Allowed(who.Profile, ch) && !p.shut(who, ch) && !(st.Use.Channel == ch && hidden(who, st.Use)) {
		if c, ok := p.d.Catalog.Card(who.Profile, ch); ok {
			out = append(out, c)
		}
	}
	for _, c := range p.d.Catalog.InHouse(who.Profile, 8) {
		if !p.shut(who, c.Key) {
			out = append(out, c)
		}
	}
	return out
}

// holding is the holder as one person may hear about it.
type holding struct {
	use     model.LineUse
	channel string // "ESPN"
	what    string // "Bake Off", or the channel when the guide doesn't know
	known   bool   // this person may hear what it is, and join it
	ask     bool   // there is a person here to ask
	no      string // unless they have just said no: the sentence for that
	rec     *api.Recording
}

// heard is a title inside a sentence that has named something already: "Noor switched to
// something else", for somebody who is not to know what.
func (h holding) heard() string {
	if h.channel == something {
		return somethingElse
	}
	return h.channel
}

func (p *Player) hear(who model.Viewer, use model.LineUse) holding {
	h := holding{use: veiled(who, use), channel: use.Title, what: use.Title}
	key := use.Key
	if key == "" {
		key = use.Channel
	}
	for _, v := range use.Viewers {
		who.Shut = who.Shut && v.Screen != who.Screen // they are watching it: it was opened there
	}
	h.known = use.Title != "" && !hidden(who, use) && p.may(who, key)
	if !h.known {
		h.channel, h.what = something, something
	} else if use.Channel != "" && (use.Use == model.UseLive || use.Use == model.UseExternal) { // else it is no program of this moment
		now := time.Now()
		if pr := p.d.Catalog.Programs(use.Channel, now, now.Add(time.Second)); len(pr) > 0 && pr[0].Title != "" {
			h.what = pr[0].Title
		}
	}
	for _, v := range h.use.Viewers {
		h.ask = h.ask || !v.External && v.Screen != who.Screen && !own(who, v)
	}
	h.no = p.toldNo(who, h.use.Viewers)
	h.ask = h.ask && h.no == "" && use.External == nil && use.Use != model.UseRecording
	if h.known && use.Use == model.UseRecording {
		// It goes by its booking, and may be one this person is not to hear of on a channel they may.
		if r, ok := p.d.Recordings.Heard(who); ok {
			h.rec, h.what = &r, r.Card.Title
		} else if _, on := p.d.Recordings.Running(); on {
			h.what = something
		}
	}
	return h
}

// part reports whether the recording on the line keeps only a part of what its channel shows.
func (h holding) part() bool { return h.rec != nil && h.rec.Part != "" }

// named is what a sheet says it would stop: people's screens, and other apps with
// what they are showing. An app that has moved on to something else is not what was
// confirmed.
func named(use model.LineUse, others []model.ExternalUse) []string {
	var out []string
	for _, v := range use.Viewers {
		if !v.External {
			out = append(out, "screen "+v.Screen)
		}
	}
	if use.External != nil {
		others = append(others[:len(others):len(others)], *use.External)
	}
	for _, u := range others {
		what := string(u.Source)
		if what == "" {
			what = u.Title
		}
		out = append(out, "app "+u.Client+" "+what)
	}
	return out
}

// holderID names whoever has the line, for as long as they have it: our own grant, or
// the other app and what it shows.
func holderID(st model.LineStatus) string {
	name := "g" + st.Grant
	if st.Grant == "" {
		if name = strings.Join(named(st.Use, nil), "\n"); name == "" {
			return ""
		}
	}
	sum := sha256.Sum256([]byte(name))
	return hex.EncodeToString(sum[:6])
}

// confirmed reports whether the last sheet this screen saw named everything that
// taking the line would stop now. Somebody who came on since then was not in the
// sentence that was confirmed, so there has to be a new one.
func (p *Player) confirmed(screen string) bool {
	st := p.d.Line.Status()
	now := named(st.Use, st.Others)
	if st.Next != nil { // the line is just changing hands
		now = append(now, "screen "+st.Next.Who.Screen)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	shown, ok := p.shown[screen]
	delete(p.shown, screen) // good once
	return ok && !slices.ContainsFunc(now, func(n string) bool { return n != "screen "+screen && !slices.Contains(shown, n) })
}

func (p *Player) show(screen string, use model.LineUse) {
	names := named(use, nil)
	if st := p.d.Line.Status(); st.Grant != "" { // apps that share the channel would lose it too
		names = named(use, st.Others)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.shown[screen] = names
}

// heardTitle is what the TV shows, as far as this person may hear it.
func (p *Player) heardTitle(who model.Viewer, use model.LineUse) string {
	key := cmp.Or(use.Key, use.Channel)
	if use.Title == "" || hidden(who, use) || !p.may(who, key) {
		return something
	}
	return use.Title
}

// titleFor is a title in a sentence for somebody it may not be for.
func (p *Player) titleFor(who model.Viewer, key, title string) string {
	if title == "" || !p.may(who, key) {
		return somethingElse
	}
	return title
}

// whyLost is the sentence for a screen whose stream was given to somebody. A child reads
// who it was and never what a grown-up put on, and nobody reads their own name.
func (p *Player) whyLost(who model.Viewer, title string, e model.LineEnd) string {
	c := e.For
	if c.Who.Private && c.Who.Screen != who.Screen {
		c.Key, c.Channel, c.Title = "", "", somethingElse // what was taken for is not said
		if c.Who.First {
			return saySwitched(c.Who.Where, somethingElse)
		}
	}
	switch {
	case e.To != nil:
		return saySwitched(e.To.Client, p.titleFor(who, cmp.Or(e.To.Channel, e.To.Key), e.To.Title))
	case c.Priority == model.PriPerson && c.Who.First && c.Title != "": // as for the TV's other apps: it is the TV that has it, whoever sits there
		return saySwitched(c.Who.Where, p.titleFor(who, cmp.Or(c.Key, c.Channel), c.Title))
	case c.Priority == model.PriRecording && !p.may(who, cmp.Or(c.Channel, c.Key)):
		return sayRecordingNeedsIt
	case c.Priority == model.PriPerson && c.Title != "":
		what := p.titleFor(who, cmp.Or(c.Key, c.Channel), c.Title)
		if own(who, e.By) {
			return sayYouSwitched(what, e.By.Where)
		}
		return saySwitched(e.By.Name, what)
	case e.Reason == "":
		return title + " stopped. " + sayPlaceHeld
	}
	if rest, is := strings.CutPrefix(e.Reason, e.By.Name+" "); is && own(who, e.By) {
		return "You " + rest
	}
	return e.Reason
}

// tvOf is the TV that got the line when a stream of who ended, in its own way: another app, which got it from the
// engine, or a screen here that comes first. Nil when it was somebody else.
func tvOf(who model.Viewer, e model.LineEnd) *model.LineUse {
	c := e.For
	switch {
	case e.To != nil:
		u := e.To
		return &model.LineUse{
			Use: model.UseExternal, Source: u.Source, Channel: u.Channel, Key: cmp.Or(u.Channel, u.Key), Title: u.Title, External: u,
			Viewers: []model.Viewer{{Name: u.Client, Where: u.Client, External: true}},
		}
	case c.Priority == model.PriPerson && c.Who.First && c.Who.Screen != who.Screen:
		return &model.LineUse{Use: c.Use, Source: c.Source, Channel: c.Channel, Key: c.Key, Title: c.Title, Private: c.Who.Private, Viewers: []model.Viewer{c.Who}}
	}
	return nil
}

// afterTheTV is what somebody can do whose stream the TV has just ended.
func (p *Player) afterTheTV(who model.Viewer, use model.LineUse, back *api.Target) []api.ConflictOption {
	p.show(who.Screen, use)
	var out []api.ConflictOption
	if what := p.heardTitle(who, use); what != something && use.Channel != "" && (use.Use == model.UseLive || use.External != nil && use.External.Sharable) {
		out = append(out, api.ConflictOption{ID: "join", Label: sayWatchToo(what), Target: joinTarget(use), Primary: true})
	}
	if who.Adult || who.First && use.External == nil {
		out = append(out, api.ConflictOption{ID: "switch", Label: sayTakeBack, Note: sayStops(who, use), Confirm: confirmOf(who, use), Stops: true, Target: back})
	}
	return out
}

// confirmOf is what a second press says before the TV is stopped: whoever sits in front of an app
// outside cannot be asked, and would lose the picture to one tap, and a screen that always comes
// first is somebody's evening too. Empty when nobody
// but other screens here is stopped, who can be asked and keep their place, and on a screen that comes first
// itself: there the sheet is the one question, and nobody gets that far with a thumb that was only passing.
func confirmOf(who model.Viewer, use model.LineUse) string {
	if who.First {
		return ""
	}
	_, tvs := company(who, use.Viewers)
	for _, v := range others(who, use.Viewers) {
		if v.First {
			tvs = once(tvs, text.InSentence(v.Where))
		}
	}
	if len(tvs) == 0 {
		return ""
	}
	return sayStopNow(tvs)
}

// busyWith is the table in docs/LINE.md.
func (p *Player) busyWith(who model.Viewer, it *item, b *model.Busy) *api.Conflict {
	p.show(who.Screen, b.Holder)
	h := p.hear(who, b.Holder)
	use := h.use
	// What is watched privately is not told by its kind either: no word for a film or a show, or that it is a children's one.
	key, noun := use.Key, nounOf(use.Key)
	if hidden(who, use) {
		key, noun = "", "download"
	}
	why := h.no
	if b.Kept {
		why = strings.TrimSpace(p.whyKept(who) + " " + why)
	}
	h.ask = h.ask && !b.Gives // one press here and it is theirs: there is nobody to ask
	join := func(label string) []api.ConflictOption {
		if !h.known || use.Channel == "" || (use.Use != model.UseLive && use.Use != model.UseRecording && (use.External == nil || !use.External.Sharable)) {
			return nil
		}
		return []api.ConflictOption{{ID: "join", Label: label, Target: joinTarget(use)}}
	}
	when := func(ok bool, o api.ConflictOption) []api.ConflictOption {
		if !ok {
			return nil
		}
		return []api.ConflictOption{o}
	}

	switch {
	case use.Use == model.UseRecording:
		zone := p.o.Zone()
		opts := []api.ConflictOption{}
		if rec, on := p.d.Recordings.Running(); on && h.known {
			start := 0.0
			opts = append(opts, api.ConflictOption{ID: "from-start", Label: sayFromStart, Target: &api.Target{Key: recordingKey(rec), At: &start}})
			opts = append(opts, api.ConflictOption{ID: "live", Label: sayLive, Target: joinTarget(use)})
		}
		opts = append(opts, when(who.Adult, api.ConflictOption{ID: "stop-recording", Label: sayStopRec, Stops: true})...)
		// An ordinary one gives way to a screen that comes first, as soon as somebody presses there.
		opts = append(opts, when(b.Gives, api.ConflictOption{ID: "switch", Label: saySwitchTo(it.title), Note: sayGoesOnLater, Stops: true})...)
		opts = append(opts, api.ConflictOption{ID: "notify", Label: sayTellDone})
		title, body, timed := SayRecording(h.what, h.part()), "", ""
		if !use.Until.IsZero() {
			title, body = sayRecordingUntil(h.what, h.part(), Clock(use.Until.In(zone), p.clock24(who))), sayHasToWait(it.title)
			timed = sayRecordingUntil(h.what, h.part(), Stamp(use.Until))
		}
		sheet := p.sheet(who, title, body, opts...)
		sheet.TitleTimed = timed
		return sheet

	case use.Use == model.UseExternal:
		where := appOf(use.Viewers)
		title, body, note := sayAppHas(where, h.channel), sayOnlyOne, sayStops(who, use)
		if h.known && use.External != nil && !use.External.Sharable { // a film: nobody "watches CNN" there
			title = sayIsOn(h.what, where)
		}
		if b.CanTake && p.forKids(key) {
			body, note = sayLittleOne+" "+body, sayStopsKids(where)
		}
		opts := slices.Concat(
			join(sayWatchToo(h.channel)),
			when(b.CanTake, api.ConflictOption{ID: "switch", Label: saySwitchTo(it.title), Note: note, Confirm: confirmOf(who, use), Stops: true}),
			when(true, api.ConflictOption{ID: "notify", Label: sayTellFree}),
		)
		return p.sheet(who, title, body, opts...)

	case use.Use == model.UseFilm:
		opts := slices.Concat(
			when(true, api.ConflictOption{ID: "after", Label: sayWhenIn}),
			when(b.CanTake, api.ConflictOption{ID: "start-now", Label: sayStartNow, Note: sayMayPause(who, use, noun), Confirm: confirmOf(who, use), Stops: true}),
			when(!b.CanTake && h.ask, api.ConflictOption{ID: "ask", Label: sayAsk}),
		)
		return p.sheet(who, sayComingIn(h.what, who, use, p.leftOf(use.Source)), why, opts...)

	case it.way == wayFilm:
		opts := slices.Concat(
			when(true, api.ConflictOption{ID: "after", Label: sayBringLater}),
			when(b.CanTake, api.ConflictOption{ID: "start-now", Label: sayStartNow, Note: sayPauses(h.channel, who, use), Confirm: confirmOf(who, use), Stops: true}),
			when(!b.CanTake && h.ask, api.ConflictOption{ID: "ask", Label: sayAsk}),
		)
		return p.sheet(who, sayNeeds(it.title, p.takes(it)), why, opts...)
	}

	opts := slices.Concat(
		join(sayWatchIt),
		when(h.ask, api.ConflictOption{ID: "ask", Label: sayAsk}),
		when(b.CanTake, api.ConflictOption{ID: "switch", Label: saySwitchNow, Note: sayStops(who, use), Confirm: confirmOf(who, use), Stops: true}),
		when(h.no != "", api.ConflictOption{ID: "notify", Label: sayTellFree}),
	)
	return p.sheet(who, sayWatching(who, use, h.what), why, opts...)
}

func (p *Player) forKids(key string) bool {
	n, ok := p.d.Catalog.(Nursery)
	return ok && n.ForKids(key)
}

// saidNo is the sheet after somebody was asked and kept watching.
func (p *Player) saidNo(who model.Viewer, use model.LineUse, by model.Viewer) *api.Conflict {
	p.show(who.Screen, use)
	h := p.hear(who, use)
	var opts []api.ConflictOption
	if h.known && use.Channel != "" {
		opts = append(opts, api.ConflictOption{ID: "join", Label: sayWatchIt, Target: joinTarget(use)})
	}
	if who.Adult {
		opts = append(opts, api.ConflictOption{ID: "switch", Label: saySwitchNow, Note: sayStops(who, use), Confirm: confirmOf(who, use), Stops: true})
	}
	// There is always something to press: a child who may neither join nor take over is not
	// left with a sentence and an empty player.
	opts = append(opts, api.ConflictOption{ID: "notify", Label: sayTellFree})
	return p.sheet(who, sayStillWatching(called(who, by)), "", opts...)
}

// joinTarget is what plays what is on: the game when it is one, so that it is
// remembered as the game and not as the channel it happened to be on.
func joinTarget(use model.LineUse) *api.Target {
	if strings.HasPrefix(use.Key, "e:") {
		return &api.Target{Key: use.Key}
	}
	return &api.Target{Key: use.Channel}
}

func nounOf(key string) string {
	if strings.HasPrefix(key, "s:") {
		return "show"
	}
	return "movie"
}

// leftOf is how long a film that is coming in still needs.
func (p *Player) leftOf(src model.SourceID) time.Duration {
	st := p.d.Films.Status(src)
	if left := time.Until(st.ETA); !st.ETA.IsZero() && left > 0 {
		return left
	}
	return p.transfer(st.Total - st.Have)
}

// takes is how long a film needs to come in, from its size or a fair guess at it.
func (p *Player) takes(it *item) time.Duration {
	src := it.tries[0].src
	if st := p.d.Films.Status(src); st.Total > 0 {
		return p.transfer(st.Total - st.Have)
	}
	kbps := 3000.0
	if q, ok := p.d.Store.Measured(src); ok && q.Kbps > 0 {
		kbps = float64(q.Kbps)
	}
	return p.transfer(int64(it.dur * kbps * 1000 / 8))
}

func (p *Player) transfer(bytes int64) time.Duration {
	p.mu.Lock()
	rate := p.bytesSec
	p.mu.Unlock()
	if bytes <= 0 || rate <= 0 {
		return 0
	}
	return time.Duration(float64(bytes) / float64(rate) * float64(time.Second))
}

func (p *Player) clock24(who model.Viewer) bool {
	ctx, cancel := context.WithTimeout(p.ctx, time.Second)
	defer cancel()
	prefs, err := p.d.Store.Prefs(ctx, who.Profile)
	return err == nil && prefs.Clock24 // unreadable: the way most people here read a clock
}

// ---- the lamp ----

// filmOn finishes the card of what another app plays: which episode it is, and for a film
// that is in no list at least its name.
func filmOn(c *api.Card, use model.LineUse) *api.Card {
	if c == nil {
		if use.External.Sharable {
			return nil
		}
		return &api.Card{Kind: "film", Title: use.Title, Hue: model.HueFilm}
	}
	if part := strings.Split(c.Key, "/"); c.Kind == "episode" && len(part) == 3 {
		on := *c
		on.Sub = strings.TrimSuffix("S"+part[1]+" E"+part[2]+", "+c.Sub, ", ")
		return &on
	}
	return c
}

// LineNow is LineFor for whoever just asks, without a screen that listens: home automation
// does. While nobody listens nobody looks who is on, so this does, unless somebody has in the
// last few seconds. Everybody who asks at that moment waits for the same answer, and not long.
func (p *Player) LineNow(ctx context.Context, who model.Viewer) api.Line {
	if st := p.d.Line.Status(); st.Sees && time.Since(st.Checked) > lampAge {
		look, cancel := context.WithTimeout(ctx, lampWait)
		p.d.Line.Look(look)
		cancel()
	}
	return p.LineFor(who)
}

// LineFor is the line as one person may see it: GET /api/line and the "line" event.
func (p *Player) LineFor(who model.Viewer) api.Line {
	st := p.d.Line.Status()
	l := api.Line{State: string(st.State), Say: sayFree, Holder: holderID(st)}
	// May, not the channel alone: what is next can be a program this person is too young for.
	if r, ok := p.d.Recordings.Upcoming(); ok && p.d.Recordings.May(who, r.ID) && !p.shut(who, r.Channel) {
		l.Next = &r
	}
	use := st.Use
	if use.Use == "" {
		if st.State == model.LineUnknown {
			l.Say = sayBlind
		}
		return l
	}
	if st.Grant != "" && len(use.Viewers) == 0 && use.Use != model.UseRecording && use.Use != model.UseFetch {
		// Our own stream with nobody left on it: it is being let go, and gives way to anybody.
		l.State, l.Holder = string(model.LineFree), ""
		return l
	}
	h := p.hear(who, use)
	l.Use, l.Since, l.CanStop = use.Use, use.Since.Unix(), who.Adult
	mine := slices.ContainsFunc(use.Viewers, func(v model.Viewer) bool { return v.Screen != "" && v.Screen == who.Screen })
	use = h.use // whoever watches privately beside others is not said to be on this
	l.Viewers = onWire(use.Viewers)
	if !use.Private {
		// A screen ID would identify a private viewer even without their name.
		l.Viewers = slices.DeleteFunc(l.Viewers, func(v model.Viewer) bool { return v.Private && v.Screen != who.Screen })
	}
	if !use.Until.IsZero() {
		l.Until = use.Until.Unix()
	}
	l.Mine = mine
	l.Taken = p.takenFor(who, st, l.Mine)
	here, apps := company(model.Viewer{}, use.Viewers)
	if len(here) > 0 || len(apps) > 1 { // the lamp names a single app already
		l.Watching = capital(list(once(here, apps...)))
	}
	if who.Adult {
		l.Stops = sayEnds(model.Viewer{Profile: who.Profile}, use, h.what)
	}
	where := anotherApp
	if len(use.Viewers) > 0 {
		if w := use.Viewers[0].Where; w != "" {
			where = w
		}
		l.Where = where
	}
	key := use.Channel
	if key == "" || use.Use == model.UseFilm || use.Use == model.UseFetch {
		key = use.Key
	}
	if h.known && key != "" {
		if c, ok := p.d.Catalog.Card(who.Profile, key); ok {
			l.Card = &c
		}
		live := use.Use == model.UseLive || use.Use == model.UseRecording || (use.External != nil && use.External.Sharable)
		if live && use.Channel != "" && !l.Mine {
			l.Join = joinTarget(use)
		}
	}
	if use.External != nil && h.known {
		l.Card = filmOn(l.Card, use)
	}
	if u := use.External; u != nil && who.Adult && p.o.Unnamed != nil && p.o.Unnamed(u.Addr) {
		l.Unnamed = &api.Unnamed{Addr: u.Addr, Say: u.Client}
	}
	switch use.Use {
	case model.UseRecording:
		l.Say = SayRecording(h.what, h.part())
		if r := h.rec; r != nil {
			r.Bytes = 0 // it grows all the time, and nothing about the line shows it
			l.Recording, l.Until = r, r.Until
		}
	case model.UseFetch:
		l.Say = sayBringing(h.what, p.leftOf(use.Source))
	default:
		l.Say = sayLamp(where, h.channel)
	}
	if use.Use == model.UseFilm || use.Use == model.UseFetch {
		fs := p.d.Films.Status(use.Source)
		f := &api.FetchLine{}
		if l.Card != nil {
			f.Card = *l.Card
		} else {
			f.Card = api.Card{Kind: "film", Title: h.what}
		}
		if fs.Total > 0 {
			f.Part = float64(fs.Have) / float64(fs.Total)
		}
		if !fs.ETA.IsZero() {
			f.ETA = fs.ETA.Unix()
		}
		l.Fetch = f
	}
	return l
}
