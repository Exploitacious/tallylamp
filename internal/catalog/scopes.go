package catalog

import (
	"cmp"
	"slices"
	"strings"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// Scope is one way to slice the channels.
type Scope struct {
	ID       string // "mine", "local", "news", "country:us", "group:USA | NEWS", "house:4"
	Name     string
	Kind     string // "lineup", "genre", "country", "group", "house"
	Hue      model.Hue
	Channels []int32

	// What the house decided (edits.go), and what the provider's list says.
	Was    string // its own name
	Named  bool   // somebody gave it the one it has
	Locked bool
	Adult  bool // a provider's group that is mostly for adults
	Place  int  // of a provider's group in their list
}

var bars = []struct {
	hue  model.Hue
	name string
}{
	{model.HueNews, "News"}, {model.HueSport, "Sports"}, {model.HueFilm, "Movies"}, {model.HueKids, "Kids"},
	{model.HueDocs, "Documentaries"}, {model.HueMusic, "Music"}, {model.HueGeneral, "Entertainment"},
}

var countryNames = map[string]string{
	"US": "United States", "UK": "United Kingdom", "CA": "Canada", "IE": "Ireland", "AU": "Australia", "NZ": "New Zealand",
	"FR": "France", "DE": "Germany", "IT": "Italy", "ES": "Spain", "PT": "Portugal", "NL": "Netherlands", "BE": "Belgium",
	"LAT": "Latin America", "MX": "Mexico", "BR": "Brazil", "IN": "India", "PK": "Pakistan", "AR": "Arabic", "TR": "Turkey",
	"AL": "Albania", "GR": "Greece", "PL": "Poland", "RO": "Romania", "SE": "Sweden", "NO": "Norway", "DK": "Denmark", "FI": "Finland",
	"CH": "Switzerland", "AT": "Austria", "RU": "Russia", "UA": "Ukraine", "ZA": "South Africa", "PH": "Philippines",
}

// CountryName is a country as people call it.
func CountryName(code string) string { return cmp.Or(countryNames[code], code) }

// known is where a channel stops being one people name from memory. The curator
// gives everything in its registry more than this and an unknown one 22.
const known = 30

// fewKnown is how many known channels make a lineup by themselves. With fewer, the
// curator does not know this country, and every channel of it is better than a handful.
const fewKnown = 40

// everyday tells which channels belong in the lineup people zap through: ordinary
// ones of the household's countries that are known, and the stations of its own city.
func everyday(chans []model.Channel, set Settings, market string) func(c *model.Channel) bool {
	of := func(c *model.Channel) bool {
		return !c.Adult && c.Type == model.Linear && slices.Contains(set.Countries, c.Country)
	}
	n := 0
	for i := range chans {
		if c := &chans[i]; c.Popular >= known && of(c) {
			n++
		}
	}
	return func(c *model.Channel) bool {
		if c.Type == model.Local {
			return !c.Adult && market != "" && text.Fold(c.Market) == market
		}
		return of(c) && (c.Popular >= known || n < fewKnown)
	}
}

// foldMarket is the household's city as channels are compared with it.
func foldMarket(set Settings) string { return text.Fold(set.Market) }

// scopes slices the channels every way the guide's rail offers. Channels are in
// lineup order already, so every scope is too.
func scopes(chans []model.Channel, set Settings) []Scope {
	market := foldMarket(set)
	mine := Scope{ID: "mine", Name: "My channels", Kind: "lineup"}
	local := Scope{ID: "local", Name: "Local", Kind: "lineup"}
	loops := Scope{ID: "loop", Name: "24/7", Kind: "genre"}
	teams := Scope{ID: "team", Name: "Team channels", Kind: "genre", Hue: model.HueSport}
	hues := map[model.Hue]*Scope{}
	countries, groups := map[string]*Scope{}, map[string]*Scope{}
	put := func(m map[string]*Scope, s Scope, i int) {
		if m[s.ID] == nil {
			m[s.ID] = &s
		}
		m[s.ID].Channels = append(m[s.ID].Channels, int32(i))
	}
	daily := everyday(chans, set, market)
	every := Scope{ID: "all", Name: "All channels", Kind: "lineup"}
	for i := range chans {
		c := &chans[i]
		for _, g := range c.Groups {
			put(groups, Scope{ID: "group:" + g, Name: g, Kind: "group"}, i)
		}
		if c.Adult {
			continue // only ever in its own group
		}
		if c.Type != model.SlotChan { // a slot is shown through its games
			every.Channels = append(every.Channels, int32(i))
		}
		if daily(c) {
			mine.Channels = append(mine.Channels, int32(i))
		}
		switch c.Type {
		case model.Local:
			local.Channels = append(local.Channels, int32(i))
		case model.Loop:
			loops.Channels = append(loops.Channels, int32(i))
		case model.TeamChan:
			teams.Channels = append(teams.Channels, int32(i))
		case model.Linear:
			if len(set.Countries) == 0 || slices.Contains(set.Countries, c.Country) {
				if hues[c.Hue] == nil {
					hues[c.Hue] = &Scope{}
				}
				hues[c.Hue].Channels = append(hues[c.Hue].Channels, int32(i))
			}
			if c.Country != "" {
				put(countries, Scope{ID: "country:" + strings.ToLower(c.Country), Name: CountryName(c.Country), Kind: "country"}, i)
			}
		}
	}
	// The own city first, then city by city, not the provider's jumble.
	slices.SortStableFunc(local.Channels, func(a, b int32) int {
		x, y := &chans[a], &chans[b]
		return cmp.Or(cmp.Compare(away(x, market), away(y, market)), strings.Compare(x.Market, y.Market))
	})
	out := []Scope{mine, local}
	for _, b := range bars {
		if s := hues[b.hue]; s != nil {
			out = append(out, Scope{ID: string(b.hue), Name: b.name, Kind: "genre", Hue: b.hue, Channels: s.Channels})
		}
	}
	out = append(out, loops, teams)
	place := func(id string) int {
		i := slices.Index(set.Countries, strings.ToUpper(strings.TrimPrefix(id, "country:")))
		if i < 0 {
			return len(set.Countries)
		}
		return i
	}
	out = append(out, sorted(countries, func(a, b Scope) int {
		return cmp.Or(cmp.Compare(place(a.ID), place(b.ID)), cmp.Compare(len(b.Channels), len(a.Channels)), strings.Compare(a.ID, b.ID))
	})...)
	out = append(out, sorted(groups, func(a, b Scope) int { return strings.Compare(a.Name, b.Name) })...)
	// By number, which a newcomer does not have in lineup order. Last, so that whoever looks for a
	// channel's neighbors finds its own shelf first (app.Playable.Around).
	slices.SortStableFunc(every.Channels, func(a, b int32) int { return cmp.Compare(chans[a].Number, chans[b].Number) })
	out = append(out, every)
	return slices.DeleteFunc(out, func(s Scope) bool { return len(s.Channels) == 0 })
}

func away(c *model.Channel, market string) int {
	switch {
	case market != "" && text.Fold(c.Market) == market:
		return 0
	case c.Market == "":
		return 2
	}
	return 1
}

func sorted(m map[string]*Scope, by func(a, b Scope) int) []Scope {
	out := make([]Scope, 0, len(m))
	for _, s := range m {
		out = append(out, *s)
	}
	slices.SortFunc(out, by)
	return out
}

// Scope returns the places of the channels in a scope of the catalog. The
// personal ones ("fav", "list:4") are not known here.
func (s *Snapshot) Scope(id string) ([]int32, bool) {
	i, ok := s.Live.scope[id]
	if !ok {
		return nil, false
	}
	return s.Live.Scopes[i].Channels, true
}

// ScopeOf is a scope of the catalog, nil when there is none.
func (s *Snapshot) ScopeOf(id string) *Scope {
	if i, ok := s.Live.scope[id]; ok {
		return &s.Live.Scopes[i]
	}
	return nil
}
