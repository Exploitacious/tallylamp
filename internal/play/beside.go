package play

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// A second picture on one screen (docs/LINE.md, "A second picture").
//
// All sessions of a screen are pictures that stand beside each other: a play that says it stands
// beside one of them ends none, and every other play ends all of them, but for the one it replaces, whose
// place it takes. The house has one connection to the provider, so a second picture takes it from
// nobody (internal/line/beside.go, which decides): it shows what is in the house, joins what is coming
// in, or brings something in while nobody else does.

// mostPictures is how many pictures one screen can have at once.
const mostPictures = 4

var (
	errNeedsLine = &Problem{http.StatusUnprocessableEntity, "needs_line", sayNeedsLine}
	errFull      = &Problem{http.StatusUnprocessableEntity, "pictures_full", sayFourPictures}
	errCrowded   = &Problem{http.StatusUnprocessableEntity, "cannot_convert_both", sayOneConversion}
)

// converted says whether the path of a session has its picture made anew, which is what two of
// at once can make stutter. Sound alone costs next to nothing.
func converted(path string) bool { return strings.HasPrefix(path, "converted") }

// pictures needs p.mu. They are what a screen shows: its sessions that are neither over nor on their way out, but for one.
func (p *Player) pictures(screen string, except *session) []*session {
	var out []*session
	for _, s := range p.sessions {
		if s != except && s.who.Screen == screen && !s.ended && s.leaving == nil && !s.external {
			out = append(out, s)
		}
	}
	return out
}

// stays needs p.mu. They are the sessions of a screen that go on beside a new one: all of them when it says
// that it stands beside one, or takes the place of one, and none otherwise. What another app plays is no picture of
// this screen, and somebody else's pictures are not kept for whoever sits down there now.
func (p *Player) stays(s *session, beside, replace string) []*session {
	if s.external {
		return nil
	}
	var out []*session
	takes := false
	for _, o := range p.pictures(s.who.Screen, s) {
		switch {
		case o.who.Profile != s.who.Profile:
		case o.id == replace:
			takes = true
		default:
			out = append(out, o)
		}
	}
	if beside == "" && !takes {
		return nil
	}
	return out
}

// fronts needs p.mu. It makes a session the one its screen is on, and the others there second pictures: that is what
// decides who gets the line, who is converted for, and which channel the screen comes up with.
func (p *Player) fronts(s *session) {
	s.guest, s.corner = false, false
	for _, o := range p.pictures(s.who.Screen, s) {
		o.guest, o.corner = true, true
	}
}

// follows needs p.mu. It is the picture of this screen whose next or previous stretch a new one is: it was
// named as what the new one stands beside, and offered that very target (stretch.go).
func (p *Player) follows(s *session, beside string, t api.Target) *session {
	o := p.sessions[beside]
	if o == nil || o.who.Screen != s.who.Screen || o.who.Profile != s.who.Profile {
		return nil
	}
	for _, x := range o.offered {
		if x == t { // including the handover to live, which has only a channel key
			return o
		}
		// A stretch that ends at now has moved on by the next beat: what was offered a moment ago ends a little sooner.
		if x.Key == t.Key && x.Start == t.Start && (x.Stop == t.Stop || t.Stop > t.Start && t.Stop < x.Stop) && (x.Start != 0 || x.Stop != 0) {
			return o
		}
	}
	return nil
}

// instead needs p.mu. It is the grant that a picture beside others may have: that of a picture of its own
// screen whose place it takes, or whose next stretch it is, when no picture that stays brings that in.
func (p *Player) instead(s *session, st model.LineStatus) string {
	if st.Grant == "" {
		return ""
	}
	if s.grant == st.Grant {
		return st.Grant // it asks again for what it had
	}
	held := slices.ContainsFunc(p.pictures(s.who.Screen, s), func(o *session) bool { return o.id != s.after && o.grant == st.Grant })
	for _, o := range p.sessions {
		if (o.leaving == s || o.id == s.after && o.who.Screen == s.who.Screen) && (o.grant == st.Grant || !held && o.src != "" && o.src == st.Use.Source) {
			return st.Grant
		}
	}
	return ""
}

// besides needs p.mu. It says whether a claim of a session may take nothing from anybody: it is a second
// picture, or it is running already with others beside it, which a film that asks for the rest of itself must not stop.
func (p *Player) besides(s *session) bool {
	return s.guest || s.open && len(p.pictures(s.who.Screen, s)) > 0
}

// bringing needs p.mu. It says whether a picture of this screen that stays beside s is what has the line.
func (p *Player) bringing(screen string, stays []*session) bool {
	st := p.d.Line.Status()
	return st.Grant != "" && slices.ContainsFunc(stays, func(o *session) bool {
		return o.grant == st.Grant || o.src == st.Use.Source && o.src != ""
	})
}

// inHouseOnly leaves a second picture of a film the copies that are here, unless it may bring one in: no
// picture of this screen does, and nobody has the line. false: there is none.
func (p *Player) inHouseOnly(screen string, it *item) bool {
	if it.way != wayFilm {
		return true
	}
	p.mu.Lock()
	busy := p.bringing(screen, p.pictures(screen, nil))
	p.mu.Unlock()
	if !busy && p.quiet() {
		return true
	}
	it.tries = slices.DeleteFunc(it.tries, func(x try) bool { return !p.d.Films.Status(x.src).Complete })
	it.others = slices.DeleteFunc(it.others, func(x try) bool { return !p.d.Films.Status(x.src).Complete })
	return len(it.tries) > 0
}

// converting needs p.mu. It says whether any session in the house but these has its picture made anew.
func (p *Player) converting(except ...*session) bool {
	for _, s := range p.sessions {
		if s.converts && !s.ended && s.leaving == nil && !slices.Contains(except, s) {
			return true
		}
	}
	return false
}

// makes notes what becomes of a session's picture, and refuses a second one that would have to be made
// anew while another is. Of a first picture it may be known only after its screen has its answer.
func (p *Player) makes(s *session, path string) error {
	p.mu.Lock()
	now := converted(path)
	if now && s.guest && p.converting(s, p.sessions[s.after]) {
		p.mu.Unlock()
		return errCrowded
	}
	s.converts = now
	var end []*session
	if s.replied { // before that, start does it, once it is sure that there is a first picture at all
		end = p.crowdedOut(s)
	}
	p.mu.Unlock()
	p.crowd(end)
	return nil
}

// firstConverts ends the second pictures of a screen that are being converted when the first one turns out to need it:
// it is the first one that must not stutter.
func (p *Player) firstConverts(s *session) {
	p.mu.Lock()
	end := p.crowdedOut(s)
	p.mu.Unlock()
	p.crowd(end)
}

// crowdedOut needs p.mu. It gives the second pictures that have to end for s, and tells the press of one that is
// still opening why: the others are ended with crowd.
func (p *Player) crowdedOut(s *session) (end []*session) {
	if !s.converts || s.guest || s.ended || s.leaving != nil {
		return nil
	}
	for _, o := range p.pictures(s.who.Screen, s) {
		switch {
		case !o.guest || !o.converts || o.after == s.id: // its own next stretch takes its place
		case o.replied:
			end = append(end, o)
		default:
			o.err = errCrowded
			o.cancel()
		}
	}
	return end
}

func (p *Player) crowd(end []*session) {
	for _, o := range end {
		p.finish(o, sayOneConversion)
	}
}

// inherit needs p.mu. What a session brought in stays the business of a picture beside it that watches the
// same, when that one goes.
func (p *Player) inherit(gone *session) {
	if gone.grant == "" || gone.src == "" || p.d.Line.Status().Grant != gone.grant {
		return // nothing it still has
	}
	for _, o := range p.pictures(gone.who.Screen, gone) {
		if o.src == gone.src && !o.loose {
			o.grant = gone.grant
			return
		}
	}
}

// ---- what can stand beside what plays ----

// reeled may be implemented by a Live: which channels have something on the disk.
type reeled interface{ Channels() []string }

// lister may be implemented by a Recordings: what a person has on the recorder.
type lister interface {
	List(who model.Viewer) []api.Recording
}

const (
	mostOffered = 12
	worthOne    = 2 * time.Minute // of a stretch on the reel
)

// Beside answers GET /api/play/{id}/beside. Every card in it is tried the way playing it would be, and
// what would be refused is left out.
func (p *Player) Beside(ctx context.Context, who model.Viewer, id string) (api.Beside, error) {
	s := p.of(who, id)
	if s == nil {
		return api.Beside{}, errGone
	}
	p.mu.Lock()
	view, now := s.view, p.pictures(who.Screen, nil)
	on := map[string]bool{}
	for _, o := range now {
		on[o.item.key] = true
	}
	brings := p.bringing(who.Screen, now)
	crowded := p.converting()
	p.mu.Unlock()
	out := api.Beside{Rows: []api.Row{}}
	if len(now) >= mostPictures {
		out.Full = sayFourPictures
		return out, nil
	}
	add := func(id, title, shape string, cards []api.Card) {
		if len(cards) > 0 {
			out.Rows = append(out.Rows, api.Row{ID: id, Title: title, Shape: shape, Cards: cards})
		}
	}
	// offer is what playing a target beside this would do: the item, when it needs nothing that would be refused.
	offer := func(t api.Target) *item {
		it, err := p.resolve(ctx, who, t, view)
		if err != nil {
			return nil
		}
		return it
	}
	card := func(it *item, t api.Target) api.Card {
		c := p.marked(who.Profile, it)
		c.Play = &t
		return c
	}

	// What comes in now, for somebody else or for the house: joining it costs nothing.
	st := p.d.Line.Status()
	secret := "" // the channel somebody watches privately is not offered, or the picker would say what it is
	if hidden(who, st.Use) {
		secret = st.Use.Channel
	}
	var coming []model.ExternalUse
	air, channel, onAir := p.d.Live.OnAir()
	if onAir {
		coming = append(coming, model.ExternalUse{Source: air, Channel: channel})
	}
	if st.Grant == "" && !brings {
		for _, u := range st.Others {
			if u.Sharable && u.Source != "" && u.Channel != "" {
				coming = append(coming, u)
			}
		}
	}
	var cards []api.Card
	joined := map[string]bool{}
	for _, u := range coming {
		t := api.Target{Key: u.Channel}
		if on[u.Channel] || joined[u.Channel] || u.Channel == secret {
			continue
		}
		if it := offer(t); it != nil && it.way == wayLive && len(it.tries) > 0 && it.tries[0].src == u.Source {
			joined[u.Channel] = true
			cards = append(cards, card(it, t))
		}
	}
	// Not "on other devices": what comes in may be for a recording, or what this device left a moment ago.
	add("on", "Streaming now", "wide", cards)
	out.Free = !brings && p.quiet()

	// The hours of channels that are on the disk.
	cards = nil
	if r, ok := p.d.Live.(reeled); ok {
		channels := r.Channels()
		slices.Sort(channels)
		for _, ch := range channels {
			spans := p.d.Live.Span(ch)
			if len(cards) == mostOffered || joined[ch] || len(spans) == 0 || ch == secret && channel == ch && onAir {
				continue
			}
			span := slices.MaxFunc(spans, func(a, b model.Stretch) int { return a.To.Compare(b.To) })
			if span.To.Sub(span.From) < worthOne {
				continue
			}
			t := api.Target{Key: ch, Start: span.From.Add(1e9).Unix(), Stop: span.To.Unix()}
			it := offer(t)
			if it == nil || it.way != wayReel && (it.way != wayLive || !onAir || channel != ch) || crowded && p.wouldConvert(ctx, it, view) {
				continue
			}
			c := card(it, t)
			h24 := p.clock24(who)
			hours := func(write func(time.Time) string) string { return write(span.From) + " to " + write(span.To) }
			c.Sub = hours(func(t time.Time) string { return Clock(t.In(p.o.Zone()), h24) })
			c.SubTimed = hours(Stamp) // for an app on a clock of its own
			c.On, c.InHouse = nil, true
			cards = append(cards, c)
		}
	}
	add("reel", "Earlier on these channels", "wide", cards)

	cards = nil
	if r, ok := p.d.Recordings.(lister); ok {
		for _, rec := range r.List(who) {
			t := api.Target{Key: recordingKey(rec)}
			if len(cards) == mostOffered || on[t.Key] || rec.Card.Lock == api.LockShut {
				continue
			}
			if it := offer(t); it != nil && !(crowded && p.wouldConvert(ctx, it, view)) {
				cards = append(cards, card(it, t))
			}
		}
	}
	add("recordings", "Recordings", "wide", cards)

	cards = nil
	for _, c := range p.d.Catalog.InHouse(who.Profile, 4*mostOffered) {
		if len(cards) == mostOffered || on[c.Key] || c.Kind != "film" && c.Kind != "episode" {
			continue
		}
		t := api.Target{Key: c.Key}
		it := offer(t)
		if it == nil || it.way != wayFilm {
			continue
		}
		i := slices.IndexFunc(it.tries, func(x try) bool { return p.d.Films.Status(x.src).Complete })
		if i < 0 || crowded && it.tries[i].choice != nil && converted(it.tries[i].choice.Way.Path) {
			continue
		}
		if i > 0 {
			t.Source = it.tries[i].src // the first one in the usual order is not here
		}
		c.Play, c.InHouse = &t, true
		cards = append(cards, c)
	}
	add("films", "Movies and episodes", "wide", cards)
	return out, nil
}

// wouldConvert opens what is on the disk for a moment, to see whether this screen would get its
// picture made anew.
func (p *Player) wouldConvert(ctx context.Context, it *item, view View) bool {
	var r model.LiveReader
	var err error
	switch it.way {
	case wayKept:
		r, err = p.d.Recordings.Open(ctx, it.rec.ID)
	case wayReel:
		r, err = p.d.Live.Replay(ctx, it.channel(), it.from, it.to)
	default:
		return false
	}
	if err != nil {
		p.log.Debug("play: looking what a second picture would need", "error", err)
		return true // what cannot be opened is not offered
	}
	view.Wish = it.wish
	f := p.d.Live.Fit(r, view)
	defer f.Close()
	screen, ok := f.(model.LiveScreen)
	return ok && converted(screen.Path())
}
