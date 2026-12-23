package listings

import (
	"cmp"
	"slices"
	"strings"

	"github.com/Exploitacious/tallylamp/internal/guide"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// Channel is a channel of the household's catalog that could use better listings.
type Channel struct {
	Key     string // "c:us:cnn"
	Name    string
	Aliases []string
	Type    model.ChannelType
	Country string
	Network string
	Call    string
	Raw     string // the provider's own name of the version that is tried first
	Coast   string // "East" or "West" when the provider says so
	Own     string // its id in the provider's guide, "" when that has nothing for it
	Days    int    // of catch-up
}

// Choice is what a person decided for a channel: a guide's channel, or none.
type Choice struct {
	Guide string `json:"guide,omitempty"` // id of the source
	ID    string `json:"id,omitempty"`    // of the channel in it; "" is none
}

// Why says what a match rests on, for the channel's page.
type Why string

// Reasons for a match.
const (
	ByCall   Why = "call"   // the station's call sign
	ByName   Why = "name"   // the same name
	ByShows  Why = "shows"  // what is on, compared with the provider's own listings
	ByChoice Why = "chosen" // a person said so
)

// Match is a channel and the guide's channel it follows.
type Match struct {
	Guide    string  // id of the source
	ID       string  // of the channel in it
	Name     string  // what the guide calls it
	Why      Why     //
	Shift    int64   // seconds this channel runs behind the guide's
	Programs int     // of the provider's own listings that could be compared
	Agree    float64 // the share of them with the same titles
}

// station is a channel of one guide.
type station struct {
	doc  *doc
	id   string
	name string
	reading
}

// doc is one guide while it is being matched.
type doc struct {
	source  string // id
	country string // whose channels it lists; "" when nobody said
	named   []guide.Named
	shows   *guide.Guide // the programs of the candidates

	all    []station
	byKey  map[string][]*station
	byPart map[string][]*station
	byCall map[string][]*station
	byID   map[string]*station
}

func newDoc(source, country string, named []guide.Named) *doc {
	d := &doc{source: source, country: country, named: named, all: make([]station, 0, len(named)), byKey: map[string][]*station{}, byPart: map[string][]*station{},
		byCall: map[string][]*station{}, byID: make(map[string]*station, len(named))}
	for _, n := range named {
		for _, name := range n.Names {
			d.all = append(d.all, station{doc: d, id: n.ID, name: n.Names[0], reading: readName(name, country)})
		}
	}
	for i := range d.all {
		s := &d.all[i]
		if d.byID[s.id] == nil {
			d.byID[s.id] = s
		}
		if s.key != "" {
			d.byKey[s.key] = append(d.byKey[s.key], s)
		}
		for _, p := range s.parts {
			d.byPart[p] = append(d.byPart[p], s)
		}
		if s.call != "" {
			d.byCall[s.call] = append(d.byCall[s.call], s)
		}
	}
	return d
}

// How sure a candidate is before anybody has looked at what is on.
const (
	weak   = 1 // has to prove itself with the same programs at the same hours
	strong = 2 // good enough when there is nothing to compare
)

type candidate struct {
	*station
	sure int
	why  Why
}

// neighbors are countries whose channels appear in each other's guides as they are.
var neighbors = map[string]string{"UK": "IE", "IE": "UK"}

// candidates lists the stations of all guides that may be this channel.
func candidates(c *Channel, docs []*doc) []candidate {
	var out []candidate
	add := func(s *station, sure int, why Why) {
		for i := range out {
			if out[i].doc == s.doc && out[i].id == s.id {
				out[i].sure = max(out[i].sure, sure)
				return
			}
		}
		out = append(out, candidate{s, sure, why})
	}
	names, sound := namesOf(c)
	kind, sub := wanted(c.Raw, c.Call)
	for _, d := range docs {
		sure := strong
		switch {
		case d.country == "" || d.country == c.Country:
		case c.Country != "" && neighbors[d.country] == c.Country:
		default:
			sure = weak // a channel of that name in another country
		}
		if c.Call != "" {
			// A station is its call sign. Its other signals carry other networks, so one of
			// them is only taken when the provider names it, or when it shows the same.
			full := slices.ContainsFunc(d.byCall[c.Call], func(s *station) bool { return s.sub == sub && !low(s.kind) })
			for _, s := range d.byCall[c.Call] {
				is := sure
				if s.sub != sub || kind != "" && s.kind != "" && low(kind) != low(s.kind) || kind == "" && low(s.kind) && full {
					is = weak
				}
				add(s, is, ByCall)
			}
			continue
		}
		for i, n := range names {
			for _, s := range d.byKey[n] {
				is := sure
				if i >= sound || !sameCoast(c.Coast, s.coast) || s.call != "" {
					is = weak
				}
				add(s, is, ByName)
			}
			for _, s := range d.byPart[n] {
				add(s, weak, ByName)
			}
		}
	}
	return out
}

// low reports a low power license, which is another station than the full power one
// with the same letters.
func low(kind string) bool { return kind == "LD" || kind == "CD" || kind == "LP" || kind == "CA" }

// sameCoast: a feed nobody marked is the eastern one.
func sameCoast(want, have string) bool { return (want == "West") == (have == "West") }

// namesOf lists the keys a channel may be found under. The first sound ones are its
// name and other spellings of it; the rest prove less.
func namesOf(c *Channel) (keys []string, sound int) {
	add := func(s string) {
		if k := keyOf(s); k != "" {
			keys = append(keys, k)
		}
	}
	if c.Type == model.TeamChan { // "NHL - Edmonton Oilers", and only the key has the league
		_, slug, _ := strings.Cut(strings.TrimPrefix(c.Key, "c:"), ":")
		return []string{text.Glue(strings.ReplaceAll(slug, "-", " "))}, 1
	}
	name := text.Fold(c.Name)
	add(name)
	for _, a := range c.Aliases {
		add(text.Fold(a))
	}
	for _, a := range c.Aliases { // "FS1 Fox Sports 1"
		add(name + " " + text.Fold(a))
		add(text.Fold(a) + " " + name)
	}
	sound = len(keys)
	for _, x := range shorter(strings.Fields(name)) {
		add(x)
	}
	return keys, sound
}

// Enough to compare: three programs and an hour and a half, most of which agree.
const (
	leastPrograms = 3
	leastSeconds  = 90 * 60
	agrees        = 0.5
	differs       = 0.2 // below this, two channels only share a program now and then
	proven        = 0.7 // what somebody else's word has to reach
)

// matcher holds what matching needs besides the channel.
type matcher struct {
	own     *guide.Guide
	docs    []*doc
	compare *guide.Comparer
	marks   networks
}

// verdict is a candidate after its programs were looked at.
type verdict struct {
	candidate
	shift int64
	guide.Agreement
	rank int // 0: no
}

// judge holds a candidate against the provider's own listings, unless those are known to
// be another channel's.
func (m *matcher) judge(c *Channel, x candidate, astray bool) verdict {
	v := verdict{candidate: x}
	if from, _ := x.doc.shows.Span(x.id); from == 0 {
		return v // the guide names it and has nothing for it
	}
	if astray {
		if x.sure == strong && x.later == 0 && !m.marks.deny(c, x.station) {
			v.rank = 1
		}
		return v
	}
	shift := x.later // "+1" by its name, on a channel that is not
	if strings.HasSuffix(keyOf(text.Fold(c.Name)), "plus1") {
		shift = 0
	}
	a := m.compare.Compare(m.own, c.Own, x.doc.shows, x.id, shift)
	v.Agreement, v.shift = a, shift
	if a.Programs < leastPrograms || a.Seconds < leastSeconds {
		if x.sure == strong && x.later == 0 && !m.marks.deny(c, x.station) {
			v.rank = 2
		}
		return v
	}
	r := a.Ratio()
	switch {
	case r >= proven || r >= agrees && x.sure == strong:
		v.rank = 4
		return v
	}
	// Whole hours apart all along: the feed of another coast. A station has only the one,
	// and a country with one clock has none; there it is the provider who is mistaken.
	if best, at := m.shifted(c, x); best.Ratio() >= proven && best.Programs > leastPrograms && best.Ratio() >= r+0.3 {
		if x.why == ByCall || !coasts[c.Country] {
			at = shift
			if x.sure != strong {
				return v
			}
		}
		v.Agreement, v.shift, v.rank = best, at, 3
		return v
	}
	if r > differs && x.sure == strong && !m.marks.deny(c, x.station) {
		v.rank = 2 // it is named so, and not contradicted
	}
	return v
}

// coasts are countries whose channels run separate feeds for their time zones.
var coasts = map[string]bool{"US": true, "CA": true, "AU": true, "MX": true, "BR": true}

func (m *matcher) shifted(c *Channel, x candidate) (best guide.Agreement, at int64) {
	for h := int64(1); h <= 4; h++ {
		for _, by := range [2]int64{h * 3600, -h * 3600} {
			if a := m.compare.Compare(m.own, c.Own, x.doc.shows, x.id, by); a.Ratio() > best.Ratio() || a.Ratio() == best.Ratio() && a.Same > 0 && a.ExactRatio() > best.ExactRatio() {
				best, at = a, by
			}
		}
	}
	return best, at
}

// match finds the guide channel a channel follows.
func (m *matcher) match(c *Channel, order map[string]int) (Match, bool) {
	list := candidates(c, m.docs)
	best := m.pick(c, list, order, false)
	if best == nil || best.rank < 3 { // nothing that the provider's listings confirm
		if v, ok := m.byShows(c); ok {
			best = &v
		}
	}
	if best == nil && len(list) > 0 && m.astray(c, list) {
		best = m.pick(c, list, order, true)
	}
	if best == nil {
		return Match{}, false
	}
	return Match{Guide: best.doc.source, ID: best.id, Name: best.name, Why: best.why, Shift: best.shift, Programs: best.Programs, Agree: best.Ratio()}, true
}

func (m *matcher) pick(c *Channel, list []candidate, order map[string]int, astray bool) *verdict {
	var best *verdict
	for _, x := range list {
		if v := m.judge(c, x, astray); v.rank > 0 && (best == nil || better(&v, best, order, c.Country)) {
			best = &v
		}
	}
	return best
}

// astray reports that the provider filed another channel's listings under this one, which
// they do a lot: a film channel with the evening of a public station. They then say
// nothing against a guide that has the right name.
func (m *matcher) astray(c *Channel, list []candidate) bool {
	for _, d := range m.docs {
		if d.country != c.Country && d.country != "" {
			continue
		}
		for _, id := range d.shows.Twins(m.own, c.Own, 0.8, leastPrograms+1) {
			if !slices.ContainsFunc(list, func(x candidate) bool { return x.doc == d && x.id == id }) {
				return true
			}
		}
	}
	return false
}

// better orders two candidates that would both do: what agrees with the provider, then
// the same episodes (which tells two coasts apart), then the surer name.
func better(a, b *verdict, order map[string]int, country string) bool {
	home := func(v *verdict) int { return btoi(v.doc.country == country) }
	tenth := func(f float64) int { return int(f*10 + 0.5) }
	return cmp.Or(
		cmp.Compare(a.rank, b.rank),
		cmp.Compare(tenth(a.ExactRatio()), tenth(b.ExactRatio())),
		cmp.Compare(tenth(a.Ratio()), tenth(b.Ratio())),
		cmp.Compare(a.sure, b.sure),
		cmp.Compare(home(a), home(b)),
		-cmp.Compare(kinds[a.kind], kinds[b.kind]),
		-cmp.Compare(order[a.doc.source], order[b.doc.source]),
	) > 0
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// kinds orders the licenses behind one call sign, full power first.
var kinds = map[string]int{"DT": 0, "": 1, "TV": 1, "CD": 2, "LD": 3, "D": 4, "LP": 5, "CA": 5, "TDT": 6}

// byShows finds a station by what it shows. A provider lists "NBC" and means the one of
// some city, and its own listings, local news and all, say which.
func (m *matcher) byShows(c *Channel) (verdict, bool) {
	if c.Own == "" || c.Call != "" {
		return verdict{}, false
	}
	network := c.Network
	if network == "" {
		network = m.marks.named(c)
	}
	if network == "" {
		return verdict{}, false
	}
	var first, second verdict
	for _, s := range m.marks.stations[network] {
		a := m.compare.Compare(m.own, c.Own, s.doc.shows, s.id, 0)
		if a.Programs < leastPrograms+2 || a.Seconds < 2*leastSeconds {
			continue
		}
		v := verdict{candidate: candidate{s, weak, ByShows}, Agreement: a, rank: 4}
		switch {
		case first.station == nil || a.Ratio() > first.Ratio():
			first, second = v, first
		case second.station == nil || a.Ratio() > second.Ratio():
			second = v
		}
	}
	// Stations of one network agree on the network's programs. The right one agrees on
	// the city's too, and stands out.
	if first.station == nil || first.Ratio() < 0.85 || second.station != nil && first.Ratio()-second.Ratio() < 0.08 {
		return verdict{}, false
	}
	return first, true
}
