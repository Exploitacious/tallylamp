package curate

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// Broadcast is a sports program in the guide of an ordinary channel.
type Broadcast struct {
	Feed  model.Feed // the channel, and the version of it to play
	Team  bool       // a team's own channel: what is on there is its game
	Title string
	Sub   string
	Desc  string
	Live  bool
	Start time.Time
	Stop  time.Time
}

// Guides name the two sides in the second line, "Houston Texans at Philadelphia Eagles",
// or only in a sentence: "The New York Knicks (20-9) host the San Antonio Spurs in NBA
// regular-season play at Madison Square Garden."
var (
	recordRE = regexp.MustCompile(`\s*\([\d-]+\)`)
	seedRE   = regexp.MustCompile(`(?i)\b(?:No\. ?|#)\d{1,3}\s+`)
	side     = `([A-Z0-9][\p{L}\d.'’&()\-]*(?: (?:[A-Z0-9][\p{L}\d.'’&()\-]*|of|and|the|de|at))*?)`
	hostRE   = regexp.MustCompile(`^(?:The )?` + side + ` (hosts?|welcomes?|plays? host to|entertains?|visits?|travels? to|takes? on|faces?|plays?(?: against)?|meets?|battles?|squares? off (?:against|with)|clash(?:es)? with) (?:the )?` + side +
		`(?: men's| women's| football| basketball| hockey| baseball| soccer| teams?)*(?:\.|,| (?:in|at|for|on|as|from|to|during|with|when)\b|$)`)
	bothRE = regexp.MustCompile(`^(?:The )?` + side + ` and (?:the )?` + side +
		`(?: men's| women's| football| basketball| hockey| baseball| soccer| teams?)* (?:meet|face off|tip off|square off|clash|battle|play|face each other)\b`)
	overtimeRE = regexp.MustCompile(`(?i)\bpossible overtime$`)
)

// readBroadcast finds the two sides of a program; nil when it is not a game that is
// played while it is shown.
func (r *ruleset) readBroadcast(b *Broadcast) *happening {
	if !b.Live && !b.Team || overtimeRE.MatchString(b.Title) {
		return nil
	}
	h := &happening{row: &parsedLive{group: &group{}}, start: b.Start}
	for _, s := range []string{b.Title, b.Sub, b.Desc} {
		if code := r.leagueIn(text.Fold(s)); code != "" {
			h.league, h.sport = code, r.leagues[code].sport
			break
		}
	}
	if h.sport == "" {
		h.sport = r.sportIn(text.Fold(b.Title))
	}
	for _, s := range []string{b.Sub, b.Title} {
		if h.sides[0] != "" {
			break
		}
		if i := strings.LastIndex(s, ": "); i > 0 { // "NBA: Heat at Celtics"
			s = s[i+2:]
		}
		if versusRE.MatchString(s) || atRE.MatchString(s) && (r.sports[h.sport].teams || b.Team) {
			r.takeSides(h, s)
		}
	}
	if h.sides[0] == "" {
		if !r.sports[h.sport].teams {
			return nil // "The World Darts Championship welcomes the ..."
		}
		desc := seedRE.ReplaceAllString(recordRE.ReplaceAllString(b.Desc, ""), "")
		if m := hostRE.FindStringSubmatch(desc); m != nil {
			h.sides, h.versus = [2]string{m[1], m[3]}, true // the first is at home
			if strings.HasPrefix(m[2], "visit") || strings.HasPrefix(m[2], "travel") {
				h.versus = false
			}
		} else if m := bothRE.FindStringSubmatch(desc); m != nil {
			h.sides, h.versus = [2]string{m[1], m[2]}, true
		} else {
			return nil
		}
		for i, s := range h.sides {
			h.sides[i] = strings.TrimSpace(strings.TrimPrefix(s, "The "))
		}
		r.nameTeams(h)
	}
	for i, s := range h.sides {
		if f := text.Fold(s); f == "" || r.empty[f] || h.teams[i] == nil && strings.Count(f, " ") > 5 {
			return nil
		}
	}
	h.identify()
	return h
}

// Games adds the games that the guide names on ordinary channels to the events found in
// slot names. One that is there already gets the channel as another feed, and in front:
// a channel people know is on whether or not the provider remembered to fill a slot.
func Games(events []model.Event, found []Broadcast, now time.Time, zone *time.Location) []model.Event {
	if len(found) == 0 {
		return events
	}
	r := rules()
	if zone == nil {
		zone = time.UTC
	}
	type game struct {
		*happening
		stop  time.Time
		feeds []model.Feed
		own   []model.Feed // the teams' channels, which come last
	}
	var games []*game
	byID := map[string][]*game{}
	for i := range found {
		b := &found[i]
		h := r.readBroadcast(b)
		if h == nil {
			continue
		}
		k := slices.IndexFunc(byID[h.id], func(g *game) bool { return g.start.Sub(h.start).Abs() <= 150*time.Minute })
		if k < 0 {
			k = len(byID[h.id])
			g := &game{happening: h, stop: b.Stop}
			byID[h.id], games = append(byID[h.id], g), append(games, g)
		}
		g := byID[h.id][k]
		if b.Team {
			g.own = append(g.own, b.Feed)
		} else {
			g.feeds = append(g.feeds, b.Feed)
		}
		if h.start.Before(g.start) {
			g.start = h.start
		}
		if b.Stop.After(g.stop) {
			g.stop = b.Stop
		}
	}
	out := slices.Clone(events)
	keys := make(map[string]int, len(out))
	dated := map[int64][]int{} // by half hour, the events with two sides
	for i := range out {
		keys[out[i].Key] = i
		if e := &out[i]; e.Home != nil && e.Away != nil && !e.Start.IsZero() {
			dated[e.Start.Unix()/1800] = append(dated[e.Start.Unix()/1800], i)
		}
	}
	for _, g := range games {
		at := -1
		for half := g.start.Unix()/1800 - 3; half <= g.start.Unix()/1800+3 && at < 0; half++ {
			for _, i := range dated[half] {
				if sameGame(&out[i], g.happening) {
					at = i
					break
				}
			}
		}
		m := &meeting{feeds: []*happening{g.happening}}
		if at < 0 {
			r.describe(m)
			a, b := text.Slug(text.Fold(r.shortSide(g.happening, 0))), text.Slug(text.Fold(r.shortSide(g.happening, 1)))
			if b < a {
				a, b = b, a
			}
			m.Key = "e:" + g.start.In(zone).Format("20060102") + ":" + cmp.Or(strings.Trim(a+"-"+b, "-"), "event")
			if i, ok := keys[m.Key]; ok && out[i].Start.Sub(g.start).Abs() < 6*time.Hour {
				at = i // the same two on the same day, an hour apart by one of the clocks
			} else if ok {
				m.Key += "-" + strconv.Itoa(2)
			}
		}
		if at < 0 {
			if length := g.stop.Sub(g.start); length >= time.Hour && length <= 8*time.Hour {
				m.Stop = g.stop
			}
			m.Start = g.start
			m.Stale = m.Stop.Before(now.Add(-leftover))
			if _, ok := keys[m.Key]; ok {
				continue // a third one under this name: not worth a guess
			}
			at = len(out)
			out, keys[m.Key] = append(out, m.Event), at
		}
		e := &out[at]
		have := func(f model.Feed) bool {
			return slices.ContainsFunc(e.Feeds, func(x model.Feed) bool { return x.Channel == f.Channel })
		}
		first := slices.DeleteFunc(slices.Clone(g.feeds), have)
		e.Feeds = append(first, e.Feeds...)
		e.Feeds = append(e.Feeds, slices.DeleteFunc(slices.Clone(g.own), have)...)
	}
	slices.SortStableFunc(out, func(a, b model.Event) int {
		if a.Start.IsZero() != b.Start.IsZero() {
			return btoi(a.Start.IsZero()) - btoi(b.Start.IsZero())
		}
		return cmp.Or(a.Start.Compare(b.Start), strings.Compare(a.Title, b.Title))
	})
	return out
}

// sameGame reports whether an event is this game: both sides by their team where both name
// one, or by a shorter form of the name. Where only one side fits, the other must at least
// begin the same: "Miami OH" and "Miami RedHawks".
func sameGame(e *model.Event, h *happening) bool {
	if e.Sport != "" && h.sport != "" && e.Sport != h.sport {
		return false
	}
	is := func(s *model.Side, i int) (same, close bool) {
		if t := h.teams[i]; t != nil && strings.Count(s.Key, ":") > 1 {
			return s.Key == t.key, false
		}
		a, b := text.Fold(s.Name), text.Fold(h.sides[i])
		x, _, _ := strings.Cut(a, " ")
		y, _, _ := strings.Cut(b, " ")
		return a == b || shorter(a, b), x == y && len(x) > 3
	}
	for _, turn := range [2][2]int{{0, 1}, {1, 0}} {
		home, nearHome := is(e.Home, turn[0])
		away, nearAway := is(e.Away, turn[1])
		if home && (away || nearAway) || away && nearHome {
			return true
		}
	}
	return false
}
