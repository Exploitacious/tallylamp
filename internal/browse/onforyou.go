package browse

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/catalog"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/taste"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// onForYou is the id of the row, for Prefs.HomeRows.
const onForYou = "on-for-you"

// How well something fits that they chose themselves. What the taste only guesses is below 1.
const (
	fitsAsked   = 1.5 // a reminder, a team
	fitsWatched = 1.35
	fitsSaid    = 1.3
	fitsListed  = 1.25
	fitsLeague  = 0.75
	fitsUsual   = 0.6
	fitsPlain   = 0.4 // only its kind of story speaks for it
	fitsLeast   = 0.3 // less is a guess nobody would thank for
)

// kindsNamed is how many of the genres they like are a reason. Somebody who likes everything a little is told
// nothing by the fifth.
const kindsNamed = 3

const (
	eveningAhead = 5 * 3600
	eveningLate  = 1 // nobody plans for what begins after one at night
	eveningNext  = 2 * 3600
)

// eveningEnd is until when something has to begin.
func (v *view) eveningEnd() int64 {
	at := v.at.In(v.zone())
	bed := time.Date(at.Year(), at.Month(), at.Day(), eveningLate, 0, 0, 0, v.zone())
	if at.Hour() >= 5 {
		bed = bed.AddDate(0, 0, 1)
	}
	return min(v.now+eveningAhead, max(bed.Unix(), v.now+eveningNext))
}

// theirs is what somebody did with a film or show.
type theirs struct {
	at   int // in Titles.All
	fits float64
	why  string
}

// own lists the shows and films somebody chose themselves, by the name the guide would have for them.
func (v *view) own() (byName map[string]theirs, byAt map[int]theirs) {
	byName, byAt = map[string]theirs{}, map[int]theirs{}
	add := func(key string, fits float64, why string) {
		root, _ := catalog.Root(v.s.Resolve(key))
		i, ok := v.s.TitleAt(root)
		if !ok || !v.may(root) {
			return
		}
		t := &v.s.Titles.All[i]
		if have, ok := byAt[i]; t.Adult || v.unwanted(t) || v.p.aside[t.Key] != 0 || ok && have.fits >= fits {
			return
		}
		x := theirs{i, fits, why}
		byAt[i] = x
		if t.Kind == model.Show {
			byName[text.Fold(t.Name)] = x
		}
	}
	for key := range v.p.sat {
		if strings.HasPrefix(v.s.Resolve(key), "s:") {
			add(key, fitsWatched, "You watch this")
		}
	}
	for _, it := range v.p.judged {
		if !it.Less {
			add(it.Key, fitsSaid, "You like this")
		}
	}
	for _, it := range v.p.watchlist {
		if !v.p.marks[it.Key].Seen {
			add(it.Key, fitsListed, "On your watchlist")
		}
	}
	return byName, byAt
}

// onAir gathers what is on for somebody from now to the end of their evening and deals the row. on is what
// the page shows already; the games in the row are added to it. hs are their
// habits.
func (v *view) onAir(ctx context.Context, on shown, hs []habit) []api.Card {
	if slices.Contains(v.p.prefs.HomeRows, "-"+onForYou) {
		return nil // or the games in it would be on no row
	}
	type source struct { // of a showing, in the same place
		program model.Program
		event   int32
		why     string
		name    string // of a program, as names are compared
		about   string // the film or show of the library it is, where that is known
	}
	var all []showing
	var from []source
	until := v.eveningEnd()
	reach := min(v.p.reach, catalog.Family)
	put := func(s showing, f source) {
		all, from = append(all, s), append(from, f)
	}

	// Games: their teams, and the leagues they watch.
	leagues := v.leagues()
	traits := v.traits()
	busy := map[int32][]*model.Event{} // the games on a channel, by its place
	for _, i := range v.games() {
		e := &v.s.Live.Events[i]
		if e.Start.IsZero() || e.Start.Unix() >= until || e.Stop.Unix() <= v.now {
			continue
		}
		for _, f := range e.Feeds {
			if c, ok := v.s.ChannelAt(f.Channel); ok {
				busy[int32(c)] = append(busy[int32(c)], e)
			}
		}
		s := showing{what: e.Key, channel: -1 - i, start: e.Start.Unix(), stop: e.Stop.Unix(), kind: aGame}
		f := source{event: i}
		switch {
		case on[e.Key]:
			continue
		case v.follows(e):
			s.fits, f.why = fitsAsked, "Your team"
		case v.reminded(e.Key) || v.remindedInGuide(e):
			s.fits, f.why = fitsAsked, "You asked for a reminder"
		case leagues[e.League] && e.Home != nil:
			s.fits, f.why, s.like = fitsLeague+float64(traits[i].draw)/1000, "You watch "+e.League, e.League
		default:
			continue
		}
		put(s, f)
	}

	byName, byAt := v.own()
	p := v.taste(ctx)
	var liked []string // the kinds of story that are worth naming, best first
	for _, g := range p.Genres() {
		if !slices.Contains(plain, g) && len(liked) < kindsNamed {
			liked = append(liked, g)
		}
	}
	refused := map[string]bool{} // shows that are not for them, however long the broadcast
	for _, it := range v.p.judged {
		if t, ok := v.s.Title(v.s.Resolve(it.Key)); ok && it.Less && t.Kind == model.Show {
			refused[text.Fold(t.Name)] = true
		}
	}
	recorded := map[string]bool{}
	for _, r := range v.b.house.Recordings(v.who) {
		if r.Series != 0 {
			recorded[text.Fold(r.Card.Title)] = true
		}
	}
	judge := func(i int) (guess, bool) {
		if x, ok := byAt[i]; ok {
			return guess{fits: x.fits, why: x.why}, true
		}
		t := &v.s.Titles.All[i]
		if !p.Knows() || t.Adult || v.unwanted(t) || v.knows(t) || v.p.sat[t.Key] || v.p.aside[t.Key] != 0 || v.abroad(t) {
			return guess{}, false
		}
		g, ok := v.p.guessed(i, p)
		if !ok {
			g = v.guess(ctx, i, p, liked)
			v.p.guess(i, p, g)
		}
		return g, g.why != ""
	}

	// Programs, on the channels they have.
	shows := map[string]string{} // names that were taken for a show of the library, and which
	shelves := v.picked()
	usual := map[int32]bool{}
	list, _ := v.scope("mine")
	list = slices.Clone(list)
	favorites, _ := v.scope("fav")
	for _, h := range hs {
		usual[h.at] = h.strong()
		favorites = append(favorites, h.at)
	}
	for i := range v.p.reminders {
		if at, ok := v.s.ChannelAt(v.s.Resolve(v.p.reminders[i].Channel)); ok {
			favorites = append(favorites, int32(at))
		}
	}
	for _, i := range favorites {
		if !slices.Contains(list, i) {
			list = append(list, i)
		}
	}
	for _, i := range list {
		c := &v.s.Live.Channels[i]
		if c.Type == model.SlotChan || v.s.Live.ChannelReach(int(i)) > reach || v.p.hides(c) || v.shut(int(i)) || v.strange(c) && !v.p.own[c.Key] {
			continue
		}
		for _, x := range v.s.Guide.Schedule(v.s.EPG(int(i)), v.now, until) {
			if x.Stop-v.now < nearlyOver || x.Start <= v.now && on[c.Key] { // that is what leads the page
				continue
			}
			name, lib, ok := v.programOf(shelves, int(i), &x)
			if !ok || refused[name] || !catalog.Suits(v.p.reach, &x) || slices.ContainsFunc(busy[i], func(e *model.Event) bool { return isGame(&x, e) }) {
				continue
			}
			s := showing{channel: i, start: x.Start, stop: x.Stop, kind: aShow}
			f := source{program: x, event: -1, name: name}
			mine, isTheirs := byName[name]
			if isTheirs && x.Flags&(model.FlagMovie|model.FlagSport) == 0 && v.yearAllows(int(i), &x, mine.at) {
				s.fits, f.why, f.about = mine.fits, mine.why, v.s.Titles.All[mine.at].Key
			} else if at := v.madeIn(shelves, int(i), &x, lib); at >= 0 {
				t := &v.s.Titles.All[at]
				if t.Kind == model.Film {
					if on[t.Key] {
						continue // it leads the page, or waits there to be gone on with
					}
					s.kind = aFilm
				}
				f.about = t.Key
				if j, ok := judge(at); ok {
					s.fits, f.why, s.like = j.fits, j.why, j.like
				} else if v.unwanted(t) {
					continue
				}
			}
			if season, episode, ok := strings.Cut(x.Code, " E"); ok && on[f.about+"/"+season[1:]+"/"+episode] {
				continue // the very episode that leads the page, or waits to be gone on with
			}
			s.what = first(f.about, name)
			if s.kind != aFilm && f.about != "" {
				shows[name] = f.about
			}
			switch {
			case len(v.p.reminders) > 0 && v.reminded(c.Key+"@"+strconv.FormatInt(x.Start, 10)):
				s.fits, f.why = fitsAsked, "You asked for a reminder"
			case recorded[name]:
				s.fits, f.why = max(s.fits, fitsWatched), "You record this"
			case s.fits == 0 && usual[i] && x.Start > v.now && x.Start < v.now+3600:
				s.fits, f.why, s.like = fitsUsual, "You often watch this channel", c.Key
			case s.fits == 0:
				continue // nothing speaks for it
			}
			if x.Hue == model.HueNews || x.Hue == "" && c.Hue == model.HueNews {
				s.kind = aNews
			}
			if v.p.fav[c.Key] || usual[i] {
				s.fits += 0.05
			}
			s.fits -= 0.02 * float64(max(slices.Index(v.s.Settings.Countries, c.Country), 0)) // of equals, the one from here
			s.back = v.startsOver(c, x.Start)
			put(s, f)
		}
	}
	// A double or special episode is too long to be taken for its show, and is that show all the same.
	for i := range all {
		if key := shows[from[i].name]; key != "" && all[i].kind != aFilm {
			all[i].what, from[i].about = key, key
		}
	}
	var out []api.Card
	for _, k := range dealEvening(v.now, all) {
		s, f := &all[k], &from[k]
		var c api.Card
		if f.event >= 0 {
			c = v.event(int(f.event))
			on[c.Key] = true
		} else {
			c = v.program(int(s.channel), f.program)
			c.About = f.about
			if c.On != nil && s.late(v.now) {
				c.Play = &api.Target{Key: c.Key, Start: s.start, Stop: s.stop}
				f.why = "From the beginning. " + f.why
			}
		}
		c.Why = f.why
		out = append(out, c)
	}
	return out
}

// isGame reports whether a program of a channel is the game that is known to be on it. A game's end is a guess, so
// what follows it is not taken for it.
func isGame(x *model.Program, e *model.Event) bool {
	start, stop := e.Start.Unix(), e.Stop.Unix()
	return max(x.Start-start, start-x.Start) < 20*60 || x.Flags&model.FlagSport != 0 && x.Start < stop && x.Stop > start
}

// guess is how well something fits by somebody's taste. Without a why it is not worth a card.
type guess struct {
	fits float64
	why  string
	like string // the title or the genre in why
}

// plain are kinds that say nothing: half of everything is a drama.
var plain = []string{"drama", "classic", "tv-movie"}

// stories are the slugs of the genres that say something, in their order.
func stories(genres []string) []string {
	var out []string
	for _, g := range genres {
		if s := text.Slug(text.Fold(g)); !slices.Contains(plain, s) {
			out = append(out, s)
		}
	}
	return out
}

// because is what a card that the taste chose can say: the title they liked, when both are first or second a story of
// one kind; else the kind of story it is before any other, when they like that; else nothing, and no card. The
// likeness of the taste also counts shelves and years, which make no reason to somebody who reads it.
func because(t, like *model.Title, fits float64, liked []string) (*model.Title, string) {
	two := func(g []string) []string { return stories(g[:min(len(g), 2)]) }
	if like != nil && like.Kind == t.Kind && slices.ContainsFunc(two(t.Genres), func(k string) bool { return slices.Contains(two(like.Genres), k) }) {
		return like, ""
	}
	if k := stories(t.Genres); fits >= fitsPlain && len(k) > 0 && slices.Contains(liked, k[0]) {
		return nil, k[0]
	}
	return nil, ""
}

func (v *view) guess(ctx context.Context, i int, p *taste.Profile, liked []string) guess {
	t := &v.s.Titles.All[i]
	w, _ := v.wall(t.Kind)
	t = v.told(ctx, t)
	fits, like := p.Fit(t, w.Good[i-w.First], w.Fame[i-w.First])
	g := guess{fits: min(fits, 1)}
	if fits < fitsLeast || !fit(t, w.Fame[i-w.First], w.Good[i-w.First]) {
		return g
	}
	if like, kind := because(t, like, fits, liked); like != nil {
		g.why, g.like = "Like "+like.Name, like.Key
	} else if kind != "" {
		g.why, g.like = "You like "+strings.ToLower(first(genreNames[kind], v.picked().names[kind], kind)), kind
	}
	return g
}

// guessed is what was worked out for a title before, and guess keeps it: a guide asks about the same few
// hundred at every look. It holds as long as the taste does.
func (p *person) guessed(i int, by *taste.Profile) (guess, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.guessesOf != by {
		return guess{}, false
	}
	g, ok := p.guesses[i]
	return g, ok
}

func (p *person) guess(i int, by *taste.Profile, g guess) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.guessesOf != by {
		p.guesses, p.guessesOf = map[int]guess{}, by
	}
	p.guesses[i] = g
}

// named is what the title of a program says, for a kind of slot: see programOf.
type named struct {
	title string
	slot  uint8
	year  int
}

type nameOf struct {
	fold    string
	at      int32 // in Titles.All; -1 when it is nothing of the library
	nothing bool
}

const namesKept = 50_000

// programOf reads the title of a program: its plain form, the film or show of the library it is, or -1,
// and whether it is a program at all. The lists of a guide say the same names over and over, so the answers are
// kept with the titles.
func (v *view) programOf(p *picks, channel int, x *model.Program) (name string, at int, ok bool) {
	c := &v.s.Live.Channels[channel]
	slot := uint8(btoi(fits(model.Film, *x, c)) | btoi(fits(model.Show, *x, c))<<1 | btoi(x.Stop-x.Start >= 80*60 || x.Flags&model.FlagMovie != 0)<<2)
	key := named{x.Title, slot, x.Year}
	p.mu.Lock()
	n, had := p.programs[key]
	p.mu.Unlock()
	if !had {
		n = nameOf{fold: text.Fold(x.Title), at: -1, nothing: filler(x.Title)}
		if i, ok := v.inLibrary(*x, c); ok && !n.nothing {
			n.at = int32(i)
		}
		p.mu.Lock()
		if p.programs == nil || len(p.programs) > namesKept {
			p.programs = map[named]nameOf{}
		}
		p.programs[key] = n
		p.mu.Unlock()
	}
	return n.fold, int(n.at), !n.nothing && x.Title != c.Name
}

// madeIn looks again at what the name was found for, with the year, which lists of programs do not tell.
// What children's channels show are children's titles, whatever else goes by the name.
func (v *view) madeIn(p *picks, channel int, x *model.Program, at int) int {
	if at < 0 {
		return -1
	}
	c := &v.s.Live.Channels[channel]
	if whole, ok := v.s.Guide.Program(v.s.EPG(channel), x.Start); ok && whole.Year != 0 {
		if _, at, _ = v.programOf(p, channel, &whole); at < 0 {
			return -1
		}
	}
	if c.Hue == model.HueKids && !v.s.Allows(catalog.Kids, v.s.Titles.All[at].Key) {
		return -1
	}
	return at
}

// yearAllows reports whether what a channel shows under the name of a title can be it, by the year the guide gives.
func (v *view) yearAllows(channel int, x *model.Program, at int) bool {
	whole, ok := v.s.Guide.Program(v.s.EPG(channel), x.Start)
	return !ok || sameYear(&v.s.Titles.All[at], whole)
}

// startsOver reports whether a program that is on can be played from its start and on to now: from the catch-up, or
// from the reel that is still running. A stretch that stopped gives what it has and no more, and Home does not offer
// two minutes of a film as the film. It also asks for nearly all of the beginning, less than a press would still play
// (model.LateStart): this is Home suggesting it, not somebody asking.
func (v *view) startsOver(c *model.Channel, start int64) bool {
	if v.now-start < int64(c.Catchup)*24*3600 {
		return true
	}
	for _, s := range v.b.house.Reel(c.Key) {
		if s.From.Unix() <= start+10 && v.now-s.To.Unix() <= 30 {
			return true
		}
	}
	return false
}

func (v *view) reminded(key string) bool {
	for i := range v.p.reminders {
		if v.p.reminders[i].Key == key {
			return true
		}
	}
	return false
}

// remindedInGuide reports whether they asked for a reminder of a game where it stands in the guide: what is
// kept of that names a channel and an hour, not the game.
func (v *view) remindedInGuide(e *model.Event) bool {
	for i := range v.p.reminders {
		r := &v.p.reminders[i]
		key := v.s.Resolve(r.Channel)
		if !slices.ContainsFunc(e.Feeds, func(f model.Feed) bool { return f.Channel == key }) {
			continue
		}
		if c, ok := v.s.ChannelAt(key); ok {
			if x, ok := v.s.Guide.Program(v.s.EPG(c), r.Start); ok && isGame(&x, e) {
				return true
			}
		}
	}
	return false
}

// leagues are those of which somebody watched some games lately.
func (v *view) leagues() map[string]bool {
	games := map[string]map[string]bool{}
	for i := range v.p.watched {
		w := &v.p.watched[i]
		if !strings.HasPrefix(w.Key, "e:") || w.Secs < 600 || w.Snap.Sub == "" || v.now-w.At > 60*24*3600 {
			continue
		}
		if games[w.Snap.Sub] == nil {
			games[w.Snap.Sub] = map[string]bool{}
		}
		games[w.Snap.Sub][w.Key] = true
	}
	out := map[string]bool{}
	for league, n := range games {
		out[league] = len(n) > 1
	}
	return out
}
