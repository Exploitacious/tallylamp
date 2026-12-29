package browse

import (
	"cmp"
	"context"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/catalog"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// States of a game.
const (
	live    = "live"
	soon    = "soon"
	later   = "later"
	over    = "over"
	undated = "undated"
)

const soonIs = 90 * 60 // seconds

func stateOf(e *model.Event, now int64) string {
	if e.Start.IsZero() {
		return undated
	}
	start := e.Start.Unix()
	switch {
	case e.Stop.Unix() <= now:
		return over
	case start <= now:
		return live
	case start-now <= soonIs:
		return soon
	}
	return later
}

// draw is how many people look for a league, roughly, so that a full evening
// begins with what most came for. Leagues not listed count 10, games without one 6.
var draw = map[string]int{
	"NFL": 100, "NBA": 90, "NHL": 85, "MLB": 85, "College football": 80, "Premier League": 80, "Champions League": 80, "World Cup": 95,
	"UFC": 78, "Formula 1": 75, "Men's college basketball": 60, "MLS": 55, "WNBA": 55, "LaLiga": 55, "Serie A": 50, "Bundesliga": 50, "Europa League": 50,
	"WWE": 50, "AEW": 45, "FA Cup": 50, "EFL Cup": 48, "Ligue 1": 42, "Championship": 40, "MotoGP": 40, "NASCAR": 45, "Women's college basketball": 38,
	"World Juniors": 45, "PWHL": 35, "PDC Darts": 30, "Scottish Premiership": 30, "AHL": 20, "NBA G League": 18, "EuroLeague": 25,
}

// studio finds the shows about sport among the games: they fill the same slots,
// and nobody looking for a game wants to wade through them.
var studio = regexp.MustCompile(`\b(show|sportscenter|central|podcast|total access|good morning|rewind|highlights|multiview|tonight|report|classics?|countdown|pregame|postgame|press conference|get up|first take|golics)\b`)

// teamSports are played by two sides, so a broadcast of one without sides is people
// talking about it, unless it is one of the big days whose sides are not known yet.
var (
	teamSports = []string{"hockey", "basketball", "american football", "baseball", "soccer", "rugby", "cricket"}
	bigDay     = regexp.MustCompile(`\b(super bowl|final|finals|all star|draft|cup|gala)\b`)
)

func isStudio(e *model.Event) bool {
	if e.Home != nil {
		return false
	}
	f := text.Fold(e.Title)
	return studio.MatchString(f) || slices.Contains(teamSports, e.Sport) && !bigDay.MatchString(f)
}

// sportOf is the sport as the chips name it.
func sportOf(e *model.Event) string {
	if isStudio(e) {
		return "Shows"
	}
	return sportName(e.Sport)
}

func drawOf(e *model.Event) int {
	if isStudio(e) {
		return 1
	}
	n := 6
	if e.League != "" {
		n = 10
		if d, ok := draw[e.League]; ok {
			n = d
		}
	}
	if e.Home == nil {
		n -= 2 // a stream with a title, not a match
	}
	return n + min(2*(len(e.Feeds)-1), 8) // providers carry what is asked for on more slots
}

// trait is what a game is for lists: read from its title once per snapshot, because
// sorting an evening asks for it thousands of times.
type trait struct {
	sport, slug string
	draw        int
}

func (v *view) traits() []trait {
	b, l := v.b, v.s.Live
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.gamesOf != l {
		b.games = make([]trait, len(l.Events))
		for i := range l.Events {
			sport := sportOf(&l.Events[i])
			b.games[i] = trait{sport, text.Slug(text.Fold(sport)), drawOf(&l.Events[i])}
		}
		b.gamesOf = l
	}
	return b.games
}

// dayEnd is when the evening is over: five in the morning, not midnight.
func (v *view) dayEnd() int64 {
	at := v.at.In(v.zone())
	end := time.Date(at.Year(), at.Month(), at.Day(), 5, 0, 0, 0, v.zone())
	if at.Hour() >= 5 {
		end = end.AddDate(0, 0, 1)
	}
	return end.Unix()
}

// listed are the games a person can be shown at all, by place in Live.Events.
func (v *view) games() []int32 {
	out := make([]int32, 0, len(v.s.Live.Events))
	for i := range v.s.Live.Events {
		if e := &v.s.Live.Events[i]; !e.Stale && len(e.Feeds) > 0 && v.s.Live.EventReach(i) <= min(v.p.reach, catalog.Family) && !v.shutKey(e.Key) {
			out = append(out, int32(i))
		}
	}
	return out
}

// within reports whether a game belongs on a tab of the Events page.
func (v *view) within(e *model.Event, when string, dayEnd int64) bool {
	switch s := stateOf(e, v.now); when {
	case "now":
		return s == live
	case "today":
		return s == live || (s == soon || s == later) && e.Start.Unix() < dayEnd
	case "week":
		return s == live || (s == soon || s == later) && e.Start.Unix() < dayEnd+6*24*3600
	case "undated":
		return s == undated
	}
	return false
}

// order puts followed teams first, then what is on, then by the hour, and within
// an hour what more people look for.
func (v *view) order(list []int32) {
	traits := v.traits()
	type place struct { // worked out once for each game, not at every comparison
		i     int32
		group int
		at    int64
		draw  int
		start time.Time
	}
	places := make([]place, len(list))
	for k, i := range list {
		e := &v.s.Live.Events[i]
		p := place{i: i, group: 2, draw: traits[i].draw, start: e.Start}
		if v.follows(e) {
			p.group = 0
		}
		s := stateOf(e, v.now)
		if s != live {
			p.group++
		}
		if s == soon || s == later {
			p.at = e.Start.Unix() / 1800
		}
		places[k] = p
	}
	slices.SortStableFunc(places, func(a, b place) int {
		return cmp.Or(cmp.Compare(a.group, b.group), cmp.Compare(a.at, b.at), cmp.Compare(b.draw, a.draw), a.start.Compare(b.start))
	})
	for k := range places {
		list[k] = places[k].i
	}
}

// planned are the recordings that are still to be made, for eventCard.
func (v *view) planned() []api.Recording {
	return slices.DeleteFunc(slices.Clone(v.b.house.Recordings(v.who)), func(r api.Recording) bool { return !open(r) })
}

// eventCard is a game as pages show it; planned says which are to be recorded.
func (v *view) eventCard(i int32, planned []api.Recording) api.EventCard {
	e := &v.s.Live.Events[i]
	c := api.EventCard{Event: *e, State: stateOf(e, v.now), Follow: v.follows(e), Lock: v.openGame(e.Key)}
	if v.who.Shut && v.who.Opened != e.Key && slices.ContainsFunc(e.Feeds, func(f model.Feed) bool { return v.shutKey(f.Channel) }) {
		c.Feeds = slices.DeleteFunc(slices.Clone(e.Feeds), func(f model.Feed) bool { return v.shutKey(f.Channel) })
	}
	if !e.Start.IsZero() {
		c.Begins, c.Ends = e.Start.Unix(), e.Stop.Unix()
	}
	for _, r := range v.p.reminders {
		c.Reminder = c.Reminder || r.Key == e.Key && !r.Fired
	}
	// The one asked for this game, else one that keeps all of it. What keeps a part is not said here: the game would be shown
	// as recorded.
	at := slices.IndexFunc(planned, func(r api.Recording) bool { return r.Event == e.Key })
	if at < 0 {
		at = slices.IndexFunc(planned, func(r api.Recording) bool {
			if _, another := v.s.EventAt(r.Event); another || c.Begins == 0 {
				return false // asked for another game that is on the same channel around then, or nobody knows the hour
			}
			return (r.Card.Title == e.Title || slices.ContainsFunc(e.Feeds, func(f model.Feed) bool { return f.Channel == r.Channel })) &&
				model.Covers(r.Start, r.Stop, c.Begins, c.Ends, madeOf(r, e.Title), false) >= model.CoversAll
		})
	}
	if at >= 0 {
		c.Record, c.RecordState = true, recordState(planned[at])
	}
	return c
}

// recordState is what a mark says of one that is still to be made, as the web app reads it from a recording (lib/record.ts).
func recordState(r api.Recording) string {
	switch {
	case r.State == "waiting", r.State == "recording" && r.Since == 0: // nothing of it is coming in yet
		return "waiting"
	case r.Clash != "":
		return "conflict"
	}
	return r.State
}

// open reports a recording that is still to be made.
func open(r api.Recording) bool {
	return r.State == "scheduled" || r.State == "recording" || r.State == "waiting"
}

func sportName(s string) string {
	if s == "" {
		return "Other"
	}
	if s == "mma" {
		return "MMA"
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// Events is the Events page.
func (b *Browse) Events(ctx context.Context, who model.Viewer, when, sport, q string) (*api.Events, error) {
	v, err := b.view(ctx, who)
	if err != nil {
		return nil, err
	}
	if when == "" {
		when = "today"
	}
	if !slices.Contains([]string{"now", "today", "week", "undated"}, when) {
		return nil, bad("Choose now, today, this week or no time given.")
	}
	words := strings.Fields(text.Fold(q))
	end := v.dayEnd()
	out := &api.Events{Sports: []api.Facet{}, Events: []api.EventCard{}}
	sports := map[string]int{}
	traits := v.traits()
	tabs := []struct {
		when string
		n    *int
	}{{"now", &out.Counts.Now}, {"today", &out.Counts.Today}, {"week", &out.Counts.Week}, {"undated", &out.Counts.Undated}}
	var list []int32
	for _, i := range v.games() {
		e := &v.s.Live.Events[i]
		if len(words) > 0 && !v.says(e, words) {
			continue
		}
		for _, tab := range tabs {
			if v.within(e, tab.when, end) {
				*tab.n++
			}
		}
		if !v.within(e, when, end) {
			continue
		}
		slug := traits[i].slug
		sports[slug]++
		if sport == "" || sport == slug {
			list = append(list, i)
		}
	}
	for _, t := range traits { // names, in a stable order
		if n := sports[t.slug]; n > 0 {
			out.Sports = append(out.Sports, api.Facet{ID: t.slug, Name: t.sport, Count: n})
			delete(sports, t.slug)
		}
	}
	slices.SortStableFunc(out.Sports, func(a, b api.Facet) int {
		return cmp.Or(btoi(a.ID == "other" || a.ID == "shows")-btoi(b.ID == "other" || b.ID == "shows"), cmp.Compare(b.Count, a.Count), strings.Compare(a.ID, b.ID))
	})
	v.order(list)
	planned := v.planned()
	out.Events = slices.Grow(out.Events, len(list))
	for _, i := range list {
		out.Events = append(out.Events, v.eventCard(i, planned))
	}
	return out, nil
}

func (v *view) says(e *model.Event, words []string) bool {
	hay := e.Title + " " + e.League + " " + e.Sport + " " + e.Note
	for _, s := range []*model.Side{e.Home, e.Away} {
		if s != nil {
			hay += " " + s.Name
		}
	}
	for _, f := range e.Feeds {
		hay += " " + f.Label
	}
	hay = text.Fold(hay)
	return !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(hay, w) })
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}
