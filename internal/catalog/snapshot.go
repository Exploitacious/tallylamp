package catalog

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Exploitacious/tallylamp/internal/curate"
	"github.com/Exploitacious/tallylamp/internal/guide"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/search"
	"github.com/Exploitacious/tallylamp/internal/store"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// Settings are the household's choices that shape the catalog.
type Settings struct {
	Languages []string // best first: "en", "fr"
	Countries []string // whose channels make the lineup, best first: "US", "CA"
	Market    string   // "Portland OR"
	Zone      *time.Location
	Details   bool // ask about titles while nobody watches (filler.go)
	// Numbers is whose numbers the channels have: "" our own, NumbersProvider the ones in the
	// provider's list. What the house gave a channel itself wins over both.
	Numbers string
}

// NumbersProvider is for Settings.Numbers.
const NumbersProvider = "provider"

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
	finder  atomic.Pointer[finder]
	hidden  [Everyone]func() []uint64 // pictures only things past that reach have
	edits   *Edits
	from    *source
}

// Live is the half made from the live rows.
type Live struct {
	Channels []model.Channel // lineup order, slots last; with what the house changed about them
	Plain    []model.Channel // the same without that, in the same places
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
	edits    map[int]*store.ChannelEdit
	locked   []bool // per channel; nil when none of these is locked

	locks   bool            // the house locked something
	away    map[string]bool // keys of locked channels that are in no list just now
	lost    []LostGroup
	follows []following // what the store is to know about the groups the house changed
}

// newLive is the live half of chans, which are the channels of out with what the house changed.
func newLive(out *curate.Output, chans []model.Channel, events []model.Event, set Settings, first listedAt) *Live {
	l := &Live{Channels: chans, Plain: out.Channels, listed: first.at, added: first.added, Dividers: out.Dividers, Events: events, Teams: out.Teams, Markets: out.Markets,
		byKey: make(map[string]int32, len(out.Channels)), divider: make(map[string]int32, len(out.Dividers)), event: make(map[string]int32, len(events)),
		team: make(map[string]int32, len(out.Teams)), number: make(map[int]int32, len(out.Channels)),
		folded: make([]string, len(out.Channels)), reach: make([]Reach, len(out.Channels)), eventsOf: map[string][]int32{}}
	for i := range l.Channels {
		c := &l.Channels[i]
		l.byKey[c.Key] = int32(i)
		if _, twice := l.number[c.Number]; c.Number > 0 && !twice { // a provider's numbers may be there twice
			l.number[c.Number] = int32(i)
		}
		l.folded[i] = folded(c, &l.Plain[i])
		l.reach[i] = channelReach(&l.Plain[i]) // by the name in the lists: another one makes nothing fit for children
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
	l.Scopes = scopes(l.Channels, set)
	return l
}

func (l *Live) byScope() {
	l.scope = make(map[string]int32, len(l.Scopes))
	for i := range l.Scopes {
		l.scope[l.Scopes[i].ID] = int32(i)
	}
}

// listedAt is for each channel where the provider lists its first row, and when it added the
// oldest, 0 when nobody knows.
type listedAt struct {
	at    []int
	added []int64
}

// places finds the channels in the provider's rows, by the ones they are made of.
func places(chans []model.Channel, rows []model.RawLive) listedAt {
	at := make(map[model.SourceID]int, len(rows))
	for i := range rows {
		at[model.SourceID("live:"+strconv.Itoa(rows[i].ID))] = i
	}
	out := listedAt{make([]int, len(chans)), make([]int64, len(chans))}
	for i := range chans {
		first := len(rows) // one of no row, behind the rest
		for _, v := range chans[i].Variants {
			k, ok := at[v.Source]
			if !ok {
				continue
			}
			first = min(first, k)
			if t := rows[k].Added; !t.IsZero() && (out.added[i] == 0 || t.Unix() < out.added[i]) {
				out.added[i] = t.Unix()
			}
		}
		out.at[i] = first
	}
	return out
}

// The orders the guide can be asked for beside a list's own.
const (
	OrderName     = "name"
	OrderProvider = "provider" // as the provider lists them
	OrderAdded    = "added"    // newest first
	OrderNumbers  = "numbers"  // by the numbers they have, own ones among them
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
		OrderNumbers: l.order(func(a, b int) int { // those without one last
			return cmp.Or(cmp.Compare(btoi(l.Channels[a].Number == 0), btoi(l.Channels[b].Number == 0)), cmp.Compare(l.Channels[a].Number, l.Channels[b].Number))
		}),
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
	for r := range Everyone {
		s.hidden[r] = sync.OnceValue(func() []uint64 { return s.hiddenPictures(r) })
	}
	s.finder.Store(newFinder(s, nil))
	return s
}

// finder is how a snapshot is searched. After a change of the house a snapshot goes by the index of
// the one before for a moment (Edited): what it finds are keys, and those are the same.
type finder struct {
	index func() *search.Index
	own   bool // the index was made from this very snapshot
	masks [Everyone][2]func() *search.Mask
}

// newFinder searches s with an index, or one of its own when that is nil.
func newFinder(s *Snapshot, index func() *search.Index) *finder {
	f := &finder{index: index, own: index == nil}
	l, t := s.Live, s.Titles
	if f.own {
		f.index = sync.OnceValue(func() *search.Index {
			return search.Build(search.Catalog{Channels: l.Channels, Events: l.Events, Titles: t.All, Guide: airing{s},
				Languages: s.Settings.Languages, Countries: s.Settings.Countries, Market: s.Settings.Market})
		})
	}
	for r := range Everyone {
		for shut := range 2 {
			f.masks[r][shut] = sync.OnceValue(func() *search.Mask {
				return f.index().Mask(func(kind search.Kind, key string) bool {
					if kind == search.Channel || kind == search.Event {
						return s.reachLive(key) <= r && (shut == 0 || kind == search.Channel || !s.Shut(key, ""))
					}
					i, ok := t.byKey[key]
					return ok && t.reach[i] <= r
				}, func(channel, _ string, start int64) bool {
					if shut == 1 && s.Shut(channel, "") {
						return false
					}
					p, ok := s.Guide.Program(channel, start)
					return ok && Suits(r, &p)
				})
			})
		}
	}
	return f
}

// warm makes what the first question would wait for.
func (f *finder) warm() {
	f.index()
	f.masks[Kids][0]()
	f.masks[Family][0]()
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// airing feeds the guide to the search index: what is on from now to a week ahead, under
// the channel's own key, and of channels with an archive also what has been on as far back as that reaches.
type airing struct{ s *Snapshot }

func (l airing) Each(fn func(channel string, start, stop int64, title string)) {
	now := time.Now()
	recent, to := now.Add(-12*time.Hour).Unix(), now.AddDate(0, 0, 8).Unix()
	l.s.Guide.Each(now.AddDate(0, 0, -7).Unix(), to, func(id string, p model.Program) bool {
		for _, i := range l.s.airs[id] {
			c := &l.s.Live.Channels[i]
			if p.Stop > recent || p.Stop > now.Unix()-int64(c.Catchup)*24*3600 {
				fn(c.Key, p.Start, p.Stop, p.Title)
			}
		}
		return true
	})
}

// Index is the search index. The first call builds it, which takes about a
// second at full size; the catalog makes that call before anybody else can.
func (s *Snapshot) Index() *search.Index { return s.finder.Load().index() }

// Mask is what search may find for a reach; nil is everything. Titles and channels
// for adults only are left out for adults too: they are found by asking for them,
// never by accident. shut: what the house locked is closed on this screen, so nothing that is on
// there is found, and nothing is counted either.
func (s *Snapshot) Mask(r Reach, shut bool) *search.Mask {
	shut = shut && s.Live.Locks()
	if r >= Family {
		if !s.Titles.adult && !s.Live.adult && !shut {
			return nil
		}
		r = Family
	}
	return s.finder.Load().masks[r][btoi(shut)]()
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

// ListNumbers are the places of the channels by the numbers their rows have in the provider's list, which may be there twice.
func (s *Snapshot) ListNumbers() map[int][]int {
	out := map[int][]int{}
	for i := range s.from.live.Rows {
		r := &s.from.live.Rows[i]
		if at, ok := s.Live.byKey[s.rows[model.SourceID("live:"+strconv.Itoa(r.ID))]]; ok && r.Num > 0 && !slices.Contains(out[r.Num], int(at)) {
			out[r.Num] = append(out[r.Num], int(at))
		}
	}
	return out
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
