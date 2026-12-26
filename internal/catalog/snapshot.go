package catalog

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Exploitacious/tallylamp/internal/curate"
	"github.com/Exploitacious/tallylamp/internal/guide"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/search"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// Settings are the household's choices that shape the catalog.
type Settings struct {
	Languages []string // best first: "en", "fr"
	Countries []string // whose channels make the lineup, best first: "US", "CA"
	Market    string   // "Portland OR"
	Zone      *time.Location
	Details   bool // ask about titles while nobody watches (filler.go)
}

// Snapshot is the whole catalog at one moment. It never changes, so any number of
// requests may read it while the next one is built. Its halves are shared between
// snapshots: a refresh of the live rows leaves the films as they are.
type Snapshot struct {
	Version  int64 // rises with every snapshot, also across restarts
	Live     *Live
	Titles   *Titles
	Guide    *guide.Guide // the provider's and the extra ones in one, by channel key
	Settings Settings

	shows   *shows
	aliases map[string]string
	rows    map[model.SourceID]string
	epg     []string                  // per channel: its id in the guide, "" without listings
	airs    map[string][]int32        // guide id to the channels that follow it, best known first
	orders  map[string]func() []int32 // every channel, in each order the guide can be asked for
	index   func() *search.Index
	masks   [Everyone]func() *search.Mask
	hidden  [Everyone]func() []uint64 // pictures only things past that reach have
}

// Live is the half made from the live rows.
type Live struct {
	Channels []model.Channel // lineup order, slots last
	Dividers []model.Channel
	Events   []model.Event // by start, undated last
	Teams    []curate.Team
	Markets  []curate.Market
	Scopes   []Scope

	byKey    map[string]int32
	divider  map[string]int32
	event    map[string]int32
	team     map[string]int32
	number   map[int]int32
	scope    map[string]int32
	folded   []string // per channel, for the guide's filter field
	reach    []Reach
	games    []Reach            // of events
	adult    bool               // there is something for adults only
	eventsOf map[string][]int32 // slot channel key to its events
	listed   []int              // per channel: where the provider lists its first row
	added    []int64            // per channel: when the provider added its oldest row, 0 unknown
}

func newLive(out *curate.Output, events []model.Event, set Settings, rows []model.RawLive) *Live {
	l := &Live{Channels: out.Channels, Dividers: out.Dividers, Events: events, Teams: out.Teams, Markets: out.Markets,
		byKey: make(map[string]int32, len(out.Channels)), divider: make(map[string]int32, len(out.Dividers)), event: make(map[string]int32, len(events)),
		team: make(map[string]int32, len(out.Teams)), number: make(map[int]int32, len(out.Channels)),
		folded: make([]string, len(out.Channels)), reach: make([]Reach, len(out.Channels)), eventsOf: map[string][]int32{}}
	for i := range l.Channels {
		c := &l.Channels[i]
		l.byKey[c.Key] = int32(i)
		if c.Number > 0 {
			l.number[c.Number] = int32(i)
		}
		l.folded[i] = text.Fold(c.Name + " " + c.Call + " " + c.Network + " " + c.Market)
		l.reach[i] = channelReach(c)
		l.adult = l.adult || c.Adult
	}
	l.games = make([]Reach, len(l.Events))
	for i := range l.Dividers {
		l.divider[l.Dividers[i].Key] = int32(i)
	}
	for i := range l.Events {
		e := &l.Events[i]
		l.event[e.Key] = int32(i)
		l.games[i] = l.eventReach(e)
		for _, f := range e.Feeds {
			l.eventsOf[f.Channel] = append(l.eventsOf[f.Channel], int32(i))
		}
	}
	for i := range l.Teams {
		l.team[l.Teams[i].Key] = int32(i)
	}
	l.place(rows)
	l.Scopes = scopes(l.Channels, set)
	l.scope = make(map[string]int32, len(l.Scopes))
	for i := range l.Scopes {
		l.scope[l.Scopes[i].ID] = int32(i)
	}
	return l
}

// place notes for each channel where the provider lists it and since when, by the rows it is
// made of.
func (l *Live) place(rows []model.RawLive) {
	at := make(map[model.SourceID]int, len(rows))
	for i := range rows {
		at[model.SourceID("live:"+strconv.Itoa(rows[i].ID))] = i
	}
	l.listed, l.added = make([]int, len(l.Channels)), make([]int64, len(l.Channels))
	for i := range l.Channels {
		first := len(rows) // one of no row, behind the rest
		for _, v := range l.Channels[i].Variants {
			k, ok := at[v.Source]
			if !ok {
				continue
			}
			first = min(first, k)
			if t := rows[k].Added; !t.IsZero() && (l.added[i] == 0 || t.Unix() < l.added[i]) {
				l.added[i] = t.Unix()
			}
		}
		l.listed[i] = first
	}
}

// The orders the guide can be asked for beside a list's own.
const (
	OrderName     = "name"
	OrderProvider = "provider" // as the provider lists them
	OrderAdded    = "added"    // newest first
)

// Order is every channel's place in Live.Channels, in the order asked for; false for an order
// there is no such thing as. It is made when it is first asked for and kept with the snapshot.
func (s *Snapshot) Order(by string) ([]int32, bool) {
	f, ok := s.orders[by]
	if !ok {
		return nil, false
	}
	return f(), true
}

func (l *Live) order(by func(a, b int) int) func() []int32 {
	return sync.OnceValue(func() []int32 {
		out := make([]int32, len(l.Channels))
		for i := range out {
			out[i] = int32(i)
		}
		slices.SortFunc(out, func(a, b int32) int {
			return cmp.Or(by(int(a), int(b)), cmp.Compare(l.Channels[a].Number, l.Channels[b].Number), cmp.Compare(a, b))
		})
		return out
	})
}

// assemble puts the halves together.
func assemble(version int64, l *Live, t *Titles, g *shows, out *curate.Output, set Settings) *Snapshot {
	s := &Snapshot{Version: version, Live: l, Titles: t, Guide: g.merged, Settings: set, shows: g, aliases: out.Aliases, rows: out.Rows, epg: g.epg}
	name := sync.OnceValue(func() []string {
		out := make([]string, len(l.Channels))
		for i := range out {
			out[i] = text.Fold(l.Channels[i].Name)
		}
		return out
	})
	s.orders = map[string]func() []int32{
		OrderName:     l.order(func(a, b int) int { return strings.Compare(name()[a], name()[b]) }),
		OrderProvider: l.order(func(a, b int) int { return cmp.Compare(l.listed[a], l.listed[b]) }),
		OrderAdded:    l.order(func(a, b int) int { return cmp.Compare(l.added[b], l.added[a]) }),
	}
	s.airs = map[string][]int32{}
	for i, id := range s.epg {
		if id != "" {
			s.airs[id] = append(s.airs[id], int32(i))
		}
	}
	for _, on := range s.airs {
		slices.SortStableFunc(on, func(a, b int32) int { return cmp.Compare(l.Channels[b].Popular, l.Channels[a].Popular) })
	}
	s.index = sync.OnceValue(func() *search.Index {
		return search.Build(search.Catalog{Channels: l.Channels, Events: l.Events, Titles: t.All, Guide: airing{s},
			Languages: set.Languages, Countries: set.Countries, Market: set.Market})
	})
	for r := range Everyone {
		s.hidden[r] = sync.OnceValue(func() []uint64 { return s.hiddenPictures(r) })
		s.masks[r] = sync.OnceValue(func() *search.Mask {
			return s.index().Mask(func(kind search.Kind, key string) bool {
				if kind == search.Channel || kind == search.Event {
					return s.reachLive(key) <= r
				}
				i, ok := t.byKey[key]
				return ok && t.reach[i] <= r
			}, func(channel, _ string, start int64) bool {
				p, ok := s.Guide.Program(channel, start)
				return ok && Suits(r, &p)
			})
		})
	}
	return s
}

// airing feeds the guide to the search index: what is on from now to a week ahead, and what is over
// as far back as its channel keeps it, under the channel's own key.
type airing struct{ s *Snapshot }

// searchedBack is how many days back a search goes at most, however long a channel keeps things.
const searchedBack = 7

func (l airing) Each(fn func(channel string, start, stop int64, title string)) {
	from := time.Now().Add(-12 * time.Hour)
	l.s.Guide.Each(from.AddDate(0, 0, -searchedBack).Unix(), from.AddDate(0, 0, 8).Unix(), func(id string, p model.Program) bool {
		for _, i := range l.s.airs[id] {
			if p.Stop <= from.Unix() && from.Unix()-p.Start >= int64(l.s.Live.Channels[i].Catchup)*24*3600 {
				continue // over, and nobody can play it any more
			}
			fn(l.s.Live.Channels[i].Key, p.Start, p.Stop, p.Title)
		}
		return true
	})
}

// Index is the search index. The first call builds it, which takes about a
// second at full size; the catalog makes that call before anybody else can.
func (s *Snapshot) Index() *search.Index { return s.index() }

// Mask is what search may find for a reach; nil is everything. Titles and channels
// for adults only are left out for adults too: they are found by asking for them,
// never by accident.
func (s *Snapshot) Mask(r Reach) *search.Mask {
	if r >= Family {
		if !s.Titles.adult && !s.Live.adult {
			return nil
		}
		r = Family
	}
	return s.masks[r]()
}

// Resolve follows a key that the catalog has renamed. A show's new name covers its
// episodes.
func (s *Snapshot) Resolve(key string) string {
	root, rest := Root(key)
	if s.has(root) {
		return key
	}
	if to, ok := s.aliases[root]; ok {
		return to + rest
	}
	return key
}

// Root splits an episode or season key into its show and the remainder.
func Root(key string) (root, rest string) {
	if strings.HasPrefix(key, "s:") {
		if i := strings.IndexByte(key, '/'); i > 0 {
			return key[:i], key[i:]
		}
	}
	return key, ""
}

func (s *Snapshot) has(key string) bool {
	switch {
	case strings.HasPrefix(key, "c:"):
		_, ok := s.Live.byKey[key]
		if !ok {
			_, ok = s.Live.divider[key]
		}
		return ok
	case strings.HasPrefix(key, "e:"):
		_, ok := s.Live.event[key]
		return ok
	}
	_, ok := s.Titles.byKey[key]
	return ok
}

// Has reports whether something goes by this key now. With KeyOf it is what the
// store follows saved keys by.
func (s *Snapshot) Has(key string) bool { return s.has(key) }

// KeyOf is the channel or title a row of the engine's lists belongs to.
func (s *Snapshot) KeyOf(src model.SourceID) (string, bool) {
	key, ok := s.rows[src]
	return key, ok && s.has(key)
}

// ---- channels ----

// ChannelAt returns the place of a channel in Live.Channels.
func (s *Snapshot) ChannelAt(key string) (int, bool) {
	i, ok := s.Live.byKey[key]
	return int(i), ok
}

// Channel looks a channel up, dividers included: they can be asked for by key.
func (s *Snapshot) Channel(key string) (*model.Channel, bool) {
	if i, ok := s.Live.byKey[key]; ok {
		return &s.Live.Channels[i], true
	}
	if i, ok := s.Live.divider[key]; ok {
		return &s.Live.Dividers[i], true
	}
	return nil, false
}

// Numbered returns the place of the channel with this number.
func (s *Snapshot) Numbered(n int) (int, bool) {
	i, ok := s.Live.number[n]
	return int(i), ok
}

// Matches reports whether a channel's name, call sign, network or city holds all
// these folded words.
func (l *Live) Matches(i int, words []string) bool {
	for _, w := range words {
		if !strings.Contains(l.folded[i], w) {
			return false
		}
	}
	return true
}

// EPG is the guide id a channel's listings are filed under, "" when it has none.
func (s *Snapshot) EPG(i int) string { return s.epg[i] }

// Following lists the channels that follow a guide id, best known first.
func (s *Snapshot) Following(id string) []int32 { return s.airs[id] }

// OnNow is what a channel shows at t and what follows.
func (s *Snapshot) OnNow(i int, t int64) (now, next *model.Program) {
	if s.epg[i] == "" {
		return nil, nil
	}
	return s.Guide.NowNext(s.epg[i], t)
}

// Programs lists a channel's programs that touch [from, to).
func (s *Snapshot) Programs(key string, from, to time.Time) []model.Program {
	i, ok := s.Live.byKey[key]
	if !ok || s.epg[i] == "" {
		return nil
	}
	return s.Guide.Schedule(s.epg[i], from.Unix(), to.Unix())
}

// Listings is Programs with everything the guide tells about each of them.
func (s *Snapshot) Listings(key string, from, to time.Time) []model.Program {
	i, ok := s.Live.byKey[key]
	if !ok || s.epg[i] == "" {
		return nil
	}
	return s.Guide.Listings(s.epg[i], from.Unix(), to.Unix())
}

// ---- events and teams ----

// EventAt returns the place of an event in Live.Events.
func (s *Snapshot) EventAt(key string) (int, bool) {
	i, ok := s.Live.event[key]
	return int(i), ok
}

// EventsOf lists the events a slot's name announces.
func (l *Live) EventsOf(channel string) []int32 { return l.eventsOf[channel] }

// Team looks a team up.
func (s *Snapshot) Team(key string) (*curate.Team, bool) {
	i, ok := s.Live.team[key]
	if !ok {
		return nil, false
	}
	return &s.Live.Teams[i], true
}

// ---- titles ----

// TitleAt returns the place of a film or show in Titles.All.
func (s *Snapshot) TitleAt(key string) (int, bool) {
	i, ok := s.Titles.byKey[key]
	return int(i), ok
}

// Title looks a film or show up.
func (s *Snapshot) Title(key string) (*model.Title, bool) {
	i, ok := s.Titles.byKey[key]
	if !ok {
		return nil, false
	}
	return &s.Titles.All[i], true
}

// Listed finds a film or a show by the name the engine lists one of its copies under.
// It walks every title, a few milliseconds, so it is for what is asked now and then:
// what another app has on, which the engine tells only by name.
func (s *Snapshot) Listed(name string, show bool) *model.Title {
	w := &s.Titles.Films
	if show {
		w = &s.Titles.Shows
	}
	name = bareName(name)
	for i := range w.Titles {
		for k := range w.Titles[i].Copies {
			if bareName(w.Titles[i].Copies[k].RawName) == name {
				return &w.Titles[i]
			}
		}
	}
	return nil
}

// bareName is a listed name without the language that Dispatcharr adds to the names in its
// lists, " [EN]", and leaves out where it says what is on.
func bareName(s string) string {
	s = strings.TrimSpace(s)
	if n := len(s); n > 5 && s[n-1] == ']' {
		if i := strings.LastIndexByte(s, '['); i > 0 && n-i <= 6 {
			return strings.TrimSpace(s[:i])
		}
	}
	return s
}
