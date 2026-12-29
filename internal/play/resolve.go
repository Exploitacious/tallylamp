package play

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// Problem is a request that cannot be done, in words for the person.
type Problem struct {
	Status  int
	Code    string
	Message string
}

func (p *Problem) Error() string { return "play: " + p.Code }

var (
	errGone       = &Problem{http.StatusNotFound, "gone", "This title is no longer available."}
	errNotAllowed = &Problem{http.StatusForbidden, "not_allowed", "Ask an adult to play this."}
	errNotHere    = &Problem{http.StatusNotFound, "part_gone", "This part of the video is no longer available."}
	errEmpty      = &Problem{http.StatusNotFound, "no_episodes", "No episodes available yet."}
	errSource     = &Problem{http.StatusBadRequest, "not_a_source", "This version belongs to another title. Choose a different version."}
	errNoFilm     = &Problem{http.StatusBadRequest, "not_a_film", "Only movies and episodes can be saved on the server for later."}
	errChanged    = &Problem{http.StatusConflict, "changed", "The active stream changed. Check what's playing before stopping it."}
	errNotYet     = &Problem{http.StatusUnprocessableEntity, "not_yet", "This recording hasn't started."}
	errNotOn      = &Problem{http.StatusUnprocessableEntity, "not_yet", "This program hasn't aired yet."}
)

// ErrShut: the house locked it, and nobody typed a PIN on this screen.
var ErrShut = &Problem{http.StatusForbidden, "locked", "Enter an adult PIN to unlock this."}

// locked is ErrShut with the key a PIN is to be typed for.
type locked struct{ key string }

func (e *locked) Error() string { return ErrShut.Error() } // a game's key is its name, and no log has that
func (e *locked) Unwrap() error { return ErrShut }

// Locked refuses something the house locked. A screen that asks every time opens nothing but key with a PIN, so it
// has to be one that lets the same request through.
func Locked(key string) error { return &locked{key} }

// shut reports whether something is locked and closed to a viewer. Whoever is watching it is in already.
func (p *Player) shut(who model.Viewer, key string) bool {
	w, ok := p.d.Catalog.(Warden)
	return ok && who.Shut && key != "" && w.Shut(who, key)
}

// entitled needs Player.mu. It reports whether whoever began a session was let in to what it plays, by a PIN or because their screen
// asks for none: then it goes on, also when the time of the PIN is over. What was locked since is not theirs.
func (s *session) entitled() bool {
	return !s.who.Shut || s.who.Opened == s.item.key || s.who.Opened == s.playing().channel
}

// goesOn gives a viewer who goes on with what their screen is playing, at another moment or after a reconnect, the right it was
// begun with. It is for that one thing, and ends with the session: a screen that was away for longer asks again.
func (p *Player) goesOn(who model.Viewer, session, key string) model.Viewer {
	if !who.Shut || session == "" {
		return who
	}
	if s := p.of(who, session); s != nil {
		p.mu.Lock()
		if s.item.key == key && s.entitled() {
			who.Opened = key
		}
		p.mu.Unlock()
	}
	return who
}

// OpenHere is what somebody has on their screen, when it is locked and was let in there: it is for as long as it plays what their
// lists may name, though the time of the PIN is over.
func (p *Player) OpenHere(who model.Viewer) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, s := range p.sessions {
		if s.who.Screen != who.Screen || s.who.Profile != who.Profile || !s.entitled() {
			continue
		}
		if s.who.Opened != "" {
			return s.who.Opened
		}
		return cmp.Or(s.playing().channel, s.item.key)
	}
	return ""
}

// asNow is a viewer as their screen is at this moment. A session has them as they were when it began, and the time of a PIN
// may be over since: that is no matter for what they play, and one for what they read about others.
func (p *Player) asNow(v model.Viewer) model.Viewer {
	online := p.d.Hub.Online()
	if i := slices.IndexFunc(online, func(o model.Viewer) bool { return o.Screen == v.Screen && o.Profile == v.Profile }); i >= 0 {
		v.Shut, v.Opened = online[i].Shut, online[i].Opened
	}
	return v
}

// may reports whether a viewer may hear of something, and play it: a child what is for them, and
// everybody what is not locked on their screen. What has no key is for grown-ups.
func (p *Player) may(who model.Viewer, key string) bool {
	return (who.Adult || key != "" && p.d.Catalog.Allowed(who.Profile, key)) && !p.shut(who, key)
}

// way is how an item reaches the screen.
type way int

const (
	wayLive    way = iota // what the channel shows now, or a moment still on the running reel
	wayReel               // a stretch on the disk
	wayCatchup            // the provider's archive
	wayFilm               // a film or an episode
	wayKept               // a recording
)

// item is a target resolved to something that can be opened.
type item struct {
	key      string // what progress attaches to: an episode when a show was asked for
	kind     string // as in api.Session
	way      way
	title    string // for sentences
	noun     string // movie, show, game, channel
	tries    []try  // best first
	feeds    []try  // of a channel or a game whose feed somebody picked by hand: all of them, in the order they would have been tried
	others   []try  // copies nobody plays without asking: in a language this person may not understand, or not the one they picked
	odd      int    // so many of them, the first, were tried and turned out to be in such a language
	sound    string // films: the language they chose to hear it in, "" when they never did
	explicit bool   // the person picked the source: no other is tried
	from, to time.Time
	at       float64
	dur      float64
	prev     string
	next     string
	gap      string // what is missing between it and next, in words
	lengths         // of a film's copies (length.go)
	rec      api.Recording
	lead     float64     // of a recording: seconds in front of its program
	whole    float64     // and the length of all of it
	wish     copies.Wish // what the person prefers
	caps     api.Caps    // of the screen it is for
	here     *item       // the part of it that is on the disk, for when the rest cannot be had

	target  api.Target // what was asked for
	pressed time.Time  // and when somebody pressed for it; zero when nobody did

	was   Place     // where this person was in it
	had   bool      // and that is somewhere to go on from
	acted time.Time // when somebody did something about the place, for the session (place.go)
	meant bool      // and chose where to begin
	kept  bool      // or the place was not named: then it is the one that was kept
}

// listens are the languages to hear a film in, best first.
func (it *item) listens() []string {
	if it.sound == "" {
		return it.wish.Languages
	}
	return append([]string{it.sound}, it.wish.Languages...)
}

// tracksKey is what a choice of sound and subtitles is remembered for.
func (it *item) tracksKey() string {
	show, _, _ := strings.Cut(it.key, "/")
	return show
}

// ErrBehind: a part of a channel has to be converted for this screen, and that took longer than a request can wait. The
// work goes on, so whoever asks again gets it, or has less to wait for.
var ErrBehind = &Problem{http.StatusServiceUnavailable, "not_ready", "The server is still converting this part."}

// CannotShow is the Code of a Problem with a source that comes in and that this screen cannot be given.
const CannotShow = "cannot_show"

// try is one source to attempt.
type try struct {
	src     model.SourceID
	row     model.SourceID // films: what stays the same from one episode of a show to the next, else src
	ext     string
	channel string
	label   string
	rawName string
	days    int            // of catch-up
	choice  *copies.Choice // films: all that is known about the copy
	spare   bool           // and another copy that would play is all on the server
}

func (it *item) channel() string {
	if len(it.tries) == 0 {
		return ""
	}
	return it.tries[0].channel
}

func (p *Player) resolve(ctx context.Context, who model.Viewer, t api.Target, v View) (*item, error) {
	allowed := func(key string) bool { return p.d.Catalog.Allowed(who.Profile, key) }
	kind, rest, _ := strings.Cut(t.Key, ":")
	if kind == "c" || kind == "e" || kind == "r" { // films ask for more than this
		prefs, err := p.d.Store.Prefs(ctx, who.Profile)
		if err != nil {
			return nil, fmt.Errorf("play: reading preferences: %w", err)
		}
		v.Wish = prefs.Wish()
	}
	switch {
	case kind == "c":
		ch, ok := p.d.Catalog.Channel(t.Key)
		if !ok {
			return nil, errGone
		}
		if !allowed(ch.Key) {
			return nil, errNotAllowed
		}
		if p.shut(who, ch.Key) {
			return nil, Locked(ch.Key)
		}
		if err := p.guard(who, ch.Key, ch.Name, time.Unix(t.Start, 0)); err != nil {
			return nil, err
		}
		it := &item{key: ch.Key, kind: "channel", title: ch.Name, noun: "channel", wish: v.Wish, caps: v.Caps}
		for _, x := range rankVariants(ch.Variants, p.factsFor(ch.Key), v) {
			it.tries = append(it.tries, try{src: x.Source, channel: ch.Key, label: x.Label, rawName: x.RawName, days: x.Catchup})
		}
		return p.pastItem(who, it, t)
	case kind == "e":
		ev, ok := p.d.Catalog.Event(t.Key)
		if !ok || len(ev.Feeds) == 0 {
			return nil, errGone
		}
		if !allowed(ev.Key) {
			return nil, errNotAllowed
		}
		if p.shut(who, ev.Key) {
			return nil, Locked(ev.Key)
		}
		it := &item{key: ev.Key, kind: "event", title: ev.Title, noun: "game", wish: v.Wish, caps: v.Caps}
		for _, f := range ev.Feeds {
			if who.Opened != ev.Key && p.shut(who, f.Channel) {
				continue // it is on another one that is not locked
			}
			it.tries = append(it.tries, try{src: f.Source, channel: f.Channel, label: f.Label, rawName: f.Label})
		}
		slices.SortStableFunc(it.tries, func(a, b try) int { return flag(p.failed(a.src)) - flag(p.failed(b.src)) })
		return p.pastItem(who, it, t)
	case kind == "m":
		film, ok := p.d.Catalog.Title(t.Key)
		if !ok || len(film.Copies) == 0 {
			return nil, errGone
		}
		if !allowed(film.Key) {
			return nil, errNotAllowed
		}
		it := &item{key: film.Key, kind: "film", way: wayFilm, title: film.Name, noun: "movie", dur: float64(film.RuntimeMin) * 60}
		p.lengthsOf(it, film)
		it.child = !who.Adult
		return p.filmItem(ctx, who, it, film.Copies, t, v)
	case kind == "s":
		show, _, one := strings.Cut(t.Key, "/")
		if !allowed(show) {
			return nil, errNotAllowed
		}
		if one {
			return p.episodeItem(ctx, who, show, t, v)
		}
		key, err := p.nextUp(ctx, who.Profile, show)
		if err != nil {
			return nil, err
		}
		t.Key = key
		return p.episodeItem(ctx, who, show, t, v)
	case kind == "r":
		id, err := strconv.ParseInt(rest, 10, 64)
		if err != nil {
			return nil, errGone
		}
		rec, err := p.d.Recordings.Recording(ctx, id)
		if errors.Is(err, ErrNotFound) {
			return nil, errGone
		}
		if err != nil {
			return nil, fmt.Errorf("play: reading recording %d: %w", id, err)
		}
		// Its number is no secret: what the recorder hides from somebody is not played to them either.
		if !allowed(t.Key) || !allowed(rec.Channel) || !p.d.Recordings.May(who, id) {
			return nil, errNotAllowed
		}
		if who.Opened != t.Key && p.shut(who, rec.Channel) {
			return nil, Locked(t.Key)
		}
		if rec.State == "scheduled" || rec.State == "missed" {
			return nil, errNotYet
		}
		it := &item{key: t.Key, kind: "recording", way: wayKept, title: rec.Card.Title, noun: "recording", rec: rec, wish: v.Wish, caps: v.Caps,
			tries: []try{{channel: rec.Channel}}, dur: float64(rec.Stop - rec.Start)}
		if err := p.beside(ctx, who.Profile, it); err != nil {
			return nil, err
		}
		return it, p.whereFrom(ctx, who.Profile, it, t.At)
	}
	return nil, errGone
}

// pastItem is liveItem for a viewer: a replay that has to begin later than was asked for, because the disk
// does, must still begin with something they may watch.
func (p *Player) pastItem(who model.Viewer, it *item, t api.Target) (*item, error) {
	it, err := p.liveItem(it, t)
	if err == nil && it.from.After(time.Unix(t.Start, 0)) {
		err = p.guard(who, it.channel(), it.title, it.from)
	}
	if err != nil {
		return nil, err
	}
	return it, nil
}

// guard refuses what a channel shows at a moment to somebody who is too young for it. The
// beginning of time is now.
func (p *Player) guard(who model.Viewer, channel, name string, at time.Time) error {
	g, ok := p.d.Catalog.(Guardian)
	if !ok || who.Adult {
		return nil
	}
	now := at.Unix() <= 0 || time.Since(at) < nearEdge
	if now {
		at = time.Now()
	}
	open, until := g.OpenAt(who.Profile, channel, at)
	if open {
		return nil
	}
	if !now {
		return &Problem{http.StatusForbidden, "not_allowed", "This program requires an adult profile."}
	}
	say := "The current program on " + name + " requires an adult profile."
	if left := time.Until(until); !until.IsZero() && left < 14*time.Hour {
		say += " Something for you starts at " + Clock(until.In(p.o.Zone()), p.clock24(who)) + "."
	}
	return &Problem{http.StatusForbidden, "not_allowed", say}
}

func (p *Player) facts() facts {
	return facts{
		measured: p.d.Store.Measured,
		inHouse:  func(s model.SourceID) bool { return p.d.Films.Status(s).Complete },
		failed:   p.failed,
	}
}

// factsFor adds what an adult decided about one channel.
func (p *Player) factsFor(channel string) facts {
	f := p.facts()
	if c, ok := p.d.Catalog.(Chooser); ok {
		f.first = c.FirstVariant(channel)
	}
	return f
}

// Sources lists what to try for a channel, best first, for the recorder.
func (p *Player) Sources(channel string) []model.SourceID {
	ch, ok := p.d.Catalog.Channel(channel)
	if !ok {
		return nil
	}
	var out []model.SourceID
	for _, v := range rankVariants(ch.Variants, p.factsFor(ch.Key), View{}) {
		out = append(out, v.Source)
	}
	return out
}

// choose narrows tries to the source a person picked. Trying another one behind
// their back would be a different thing than they asked for.
func (it *item) choose(src model.SourceID) error {
	if src == "" {
		return nil
	}
	i := slices.IndexFunc(it.tries, func(x try) bool { return x.src == src })
	if i < 0 {
		return errSource
	}
	it.feeds = it.tries
	it.tries, it.explicit = []try{it.tries[i]}, true // a list of its own: what is taken out of it stays in feeds
	return nil
}

// ---- live, and moments of live that have passed ----

const (
	nearEdge   = 30 * time.Second // a moment this close to now is now
	spanSlack  = 10 * time.Second // this little may be missing from a stretch without the archive being asked for it
	clockSlack = time.Minute      // a screen's clock may be this far ahead of ours when it asks for now
	catchupMax = 6 * time.Hour
)

func (p *Player) liveItem(it *item, t api.Target) (*item, error) {
	if err := it.choose(t.Source); err != nil {
		return nil, err
	}
	p.preferOnAir(it)
	now := time.Now()
	if t.Start != 0 && time.Unix(t.Start, 0).After(now.Add(clockSlack)) {
		return nil, errNotOn // else the channel as it is now would play under that program's name
	}
	if t.Start == 0 || time.Unix(t.Start, 0).After(now.Add(-nearEdge)) {
		return it, nil
	}
	it.from = time.Unix(t.Start, 0)
	if t.Stop > t.Start {
		it.to = time.Unix(t.Stop, 0)
	}
	// What the disk has as good as from the beginning, else what it has from a little later (model.LateStart).
	here, running := p.onDisk(it, spanSlack)
	short := here == nil
	if short {
		here, running = p.onDisk(it, model.LateStart)
	}
	it.tries = slices.DeleteFunc(it.tries, func(x try) bool {
		return x.days == 0 || now.Sub(it.from) > time.Duration(x.days)*24*time.Hour
	})
	// The archive has the beginning that the disk is short of: it is asked, and what is here stands in.
	if here != nil && (len(it.tries) == 0 || running && !short) {
		return here, nil
	}
	if len(it.tries) == 0 {
		return nil, errNotHere
	}
	it.way, it.kind = wayCatchup, "catchup"
	if it.to.IsZero() {
		it.to = it.from.Add(time.Hour)
		for _, pr := range p.d.Catalog.Programs(it.channel(), it.from, it.from.Add(time.Second)) {
			it.to = time.Unix(pr.Stop, 0)
		}
	}
	if last := it.from.Add(catchupMax); it.to.After(last) {
		it.to = last
	}
	if here != nil && !short && !here.to.Before(it.to.Add(-spanSlack)) {
		return here, nil // all of it is here
	}
	it.dur, it.here = it.to.Sub(it.from).Seconds(), here
	return it, nil
}

// onDisk is what the disk has of a moment that has passed, from a stretch that begins at most late after it:
// the item then begins where the stretch does. running: it is on the reel that is still being written.
func (p *Player) onDisk(it *item, late time.Duration) (here *item, running bool) {
	now := time.Now()
	src, onChannel, on := p.d.Live.OnAir()
	for _, x := range it.tries {
		for _, s := range p.d.Live.Span(x.channel) {
			if it.from.Before(s.From.Add(-late)) || !it.from.Before(s.To) {
				continue
			}
			part := *it
			if s.From.After(part.from) { // on a whole second, so that it is inside what is there
				part.from = s.From.Add(time.Second - 1).Truncate(time.Second)
			}
			if !part.from.Before(s.To) || !part.to.IsZero() && !part.from.Before(part.to) {
				continue // nothing of what was asked for
			}
			part.tries = []try{x}
			if on && onChannel == x.channel && now.Sub(s.To) < nearEdge {
				part.tries[0].src = src
				return &part, true // on the reel that is still running: one player, from there to live
			}
			part.way = wayReel
			if part.to.IsZero() || part.to.After(s.To) {
				part.to = s.To
			}
			part.dur = part.to.Sub(part.from).Seconds()
			return &part, false
		}
	}
	return nil, false
}

// preferOnAir moves the variant that is already coming in to the front: ours, or
// the one another app has open, which the engine shares. It costs nothing.
func (p *Player) preferOnAir(it *item) {
	if it.explicit {
		return
	}
	if src, ch, ok := p.d.Live.OnAir(); ok && it.prefer(src, ch) {
		return
	}
	for _, u := range p.d.Line.Status().Others {
		if u.Sharable && u.Source != "" && it.prefer(u.Source, u.Channel) {
			return
		}
	}
}

// prefer moves a feed of the channel to the front, whether or not it was among those to try.
func (it *item) prefer(src model.SourceID, channel string) bool {
	i := slices.IndexFunc(it.tries, func(x try) bool { return x.src == src })
	if i < 0 {
		i = slices.IndexFunc(it.tries, func(x try) bool { return x.channel == channel })
	}
	if i < 0 {
		return false
	}
	x := it.tries[i]
	if x.src != src {
		x.src, x.label, x.rawName = src, "", ""
	}
	it.tries = slices.Insert(slices.Delete(it.tries, i, i+1), 0, x)
	return true
}

// ---- films and episodes ----

func (p *Player) filmItem(ctx context.Context, who model.Viewer, it *item, list []model.Copy, t api.Target, v View) (*item, error) {
	prefs, err := p.d.Store.Prefs(ctx, who.Profile)
	if err != nil {
		return nil, fmt.Errorf("play: reading preferences: %w", err)
	}
	picked, err := p.d.Store.Picked(ctx, who.Profile, it.tracksKey())
	if err != nil {
		return nil, fmt.Errorf("play: reading the chosen copy: %w", err)
	}
	tracks, err := p.d.Store.Tracks(ctx, who.Profile, it.tracksKey())
	if err != nil {
		p.log.Error("play: reading the chosen sound", "error", err) // their languages are known without it
	}
	it.wish, it.sound = prefs.Wish(), tracks.Audio
	// What was picked once does not count for a child where it is another movie.
	if i := slices.Index(it.srcs, picked); it.child && i >= 0 && it.runs.Copies[i].Fit == copies.Far {
		picked = ""
	}
	for _, c := range p.order(list, it.wish, picked, v, it.measure) {
		x := list[slices.IndexFunc(list, func(x model.Copy) bool { return x.Source == c.Source })]
		it.tries = append(it.tries, try{src: c.Source, row: cmp.Or(x.Of, x.Source), ext: c.Ext, rawName: x.RawName, choice: &c})
	}
	if t.Source != "" {
		if r, ok := p.d.Catalog.(Registry); ok {
			t.Source = r.Kept(t.Source)
		}
		all := it.tries
		if err := it.choose(t.Source); err != nil {
			return nil, err
		}
		it.others = slices.DeleteFunc(slices.Clone(all), func(x try) bool { return x.src == t.Source })
	} else {
		it.staysWith(p.startedWith(who.Profile, it))
	}
	it.leaveOut()
	it.kept = t.At == nil
	return it, p.whereFrom(ctx, who.Profile, it, t.At)
}

// staysWith keeps to the copies this person can follow: in a language they understand, in the
// sound they chose for this title, without a word about it, or, when there is nothing they
// understand, in the language of the copy that comes first. That is the one they started with the last
// time, if they did: it may have failed since and stand behind one in yet another language. When none
// of those gives a picture they are asked, not surprised with another language.
func (it *item) staysWith(began model.SourceID) {
	if len(it.tries) == 0 {
		return
	}
	first := it.tries[0].choice
	if i := slices.IndexFunc(it.tries, func(x try) bool { return x.row == began }); i >= 0 && first.Foreign && !first.Picked {
		first = it.tries[i].choice
	}
	// One they picked in another language is meant like that: then their own would be the surprise.
	meant := false
	if i := slices.IndexFunc(it.tries, func(x try) bool { return x.choice.Picked }); i >= 0 && it.tries[i].choice.Foreign {
		first, meant = it.tries[i].choice, true
	}
	follows := func(x try) bool {
		c := x.choice
		if meant {
			return c.Picked || strings.EqualFold(c.Lang, first.Lang)
		}
		return !c.Foreign || it.sound != "" && strings.EqualFold(c.Lang, it.sound) || strings.EqualFold(c.Lang, first.Lang)
	}
	it.others = slices.DeleteFunc(slices.Clone(it.tries), follows)
	it.tries = slices.DeleteFunc(it.tries, func(x try) bool { return !follows(x) })
}

// Speed is what the provider sent of the last film, in bytes per second; 0 when there was none.
func (p *Player) Speed() int64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.timed {
		return 0
	}
	return p.bytesSec
}

// order puts the copies of a film or an episode in the order they are tried. measure adds what is
// known besides about each, in the order of list.
func (p *Player) order(list []model.Copy, w copies.Wish, picked model.SourceID, v View, measure func([]copies.Copy)) []copies.Choice {
	in := make([]copies.Copy, len(list))
	chosen := model.SourceID("")
	for i := range list {
		x := &list[i]
		in[i] = copies.Copy{Source: x.Source, Lang: x.Lang, Tags: x.Tags, Ext: x.Ext, Rank: x.Rank, Facts: p.d.Catalog.Facts(x),
			InHouse: p.d.Films.Status(x.Source).Complete, Failed: p.failed(x.Source)}
		if picked != "" && (x.Source == picked || x.Of == picked) {
			chosen = x.Source
		}
	}
	measure(in)
	return copies.Order(in, w, p.asks(v), chosen, p.Speed())
}

// asks is what a screen wants, for a decision about copies.
func (p *Player) asks(v View) copies.Ask {
	return api.AskOf(v.Caps, v.Quality, v.Away, p.o.AwayKbps(), v.Safe)
}

func (p *Player) episodeItem(ctx context.Context, who model.Viewer, show string, t api.Target, v View) (*item, error) {
	eps, err := p.episodes(ctx, show)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(eps, func(e model.Episode) bool { return e.Key == t.Key })
	if i < 0 {
		return nil, errGone
	}
	ep := eps[i]
	it := &item{key: ep.Key, kind: "episode", way: wayFilm, title: ep.Name, noun: "show", dur: float64(ep.RuntimeMin) * 60}
	if s, ok := p.d.Catalog.Title(show); ok {
		it.title = s.Name
		if it.dur == 0 {
			it.dur = float64(s.RuntimeMin) * 60
		}
	}
	before, after := beside(eps, i)
	if before >= 0 {
		it.prev = eps[before].Key
	}
	if after >= 0 {
		it.next, it.gap = eps[after].Key, gap(eps, i, after)
	}
	return p.filmItem(ctx, who, it, ep.Copies, t, v)
}

func (p *Player) episodes(ctx context.Context, show string) ([]model.Episode, error) {
	eps, err := p.d.Catalog.Episodes(ctx, show)
	if errors.Is(err, ErrNotFound) {
		return nil, errGone
	}
	if err != nil {
		return nil, fmt.Errorf("play: reading the episodes: %w", err)
	}
	return slices.DeleteFunc(slices.Clone(eps), func(e model.Episode) bool { return len(e.Copies) == 0 }), nil
}

// beside finds the episodes around one, crossing seasons; -1 for none. Specials
// (season 0) are skipped unless a special is what is playing.
func beside(eps []model.Episode, i int) (prev, next int) {
	regular := eps[i].Season != 0
	prev, next = i-1, i+1
	for prev >= 0 && (eps[prev].Season != 0) != regular {
		prev--
	}
	for next < len(eps) && (eps[next].Season != 0) != regular {
		next++
	}
	if next == len(eps) {
		next = -1
	}
	return prev, next
}

// nextUp is what playing a show means: the episode its page puts on the button.
func (p *Player) nextUp(ctx context.Context, profile, show string) (string, error) {
	eps, err := p.episodes(ctx, show)
	if err != nil {
		return "", err
	}
	if len(eps) == 0 {
		return "", errEmpty
	}
	key, err := p.d.Catalog.NextUp(ctx, profile, show, eps)
	if err != nil {
		return "", fmt.Errorf("play: finding the next episode: %w", err)
	}
	return key, nil
}
