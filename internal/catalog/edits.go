package catalog

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/Exploitacious/tallylamp/internal/curate"
	"github.com/Exploitacious/tallylamp/internal/guide"
	"github.com/Exploitacious/tallylamp/internal/listings"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// This file lays what the house decided about its channels and groups over what the curator made
// of the lists. The curator's own are never written over: they are in Live.Plain, a new reading
// makes them anew, and what was decided is laid over them again, by the key of a channel. One that
// is in no list for a week finds its changes when it is back.

// GroupsSetting is the setting with the GroupRules, in the store.
const GroupsSetting = "groups"

// How the groups in the guide's rail are ordered.
const (
	GroupsOurs     = "ours"
	GroupsName     = "name"
	GroupsProvider = "provider"
	GroupsHand     = "hand"
)

// GroupRules are how the house wants its groups.
type GroupRules struct {
	By    string   `json:"by,omitempty"`    // "" is GroupsOurs
	Keys  []string `json:"keys,omitempty"`  // with GroupsHand: scopes, in order
	Clean bool     `json:"clean,omitempty"` // the provider's names as curate.GroupNames words them
	Strip []string `json:"strip,omitempty"` // and what else goes from their fronts
}

// Edits is everything the house decided. It never changes once it was read.
type Edits struct {
	Channels []store.ChannelEdit
	Groups   []store.GroupEdit
	House    []store.List
	Rules    GroupRules
}

// readEdits reads them from the store.
func readEdits(ctx context.Context, st *store.Store) (*Edits, error) {
	var e Edits
	var err error
	if e.Channels, err = st.ChannelEdits(ctx); err != nil {
		return nil, fmt.Errorf("catalog: reading what was changed about channels: %w", err)
	}
	if e.Groups, err = st.GroupEdits(ctx); err != nil {
		return nil, fmt.Errorf("catalog: reading what was changed about groups: %w", err)
	}
	if e.House, err = st.HouseGroups(ctx); err != nil {
		return nil, fmt.Errorf("catalog: reading the house's groups: %w", err)
	}
	if _, err = st.Setting(ctx, GroupsSetting, &e.Rules); err != nil {
		return nil, fmt.Errorf("catalog: reading how groups are named: %w", err)
	}
	return &e, nil
}

// changes are the edits of the channels there are, by their place.
func (e *Edits) changes(out *curate.Output) map[int]*store.ChannelEdit {
	if len(e.Channels) == 0 {
		return nil
	}
	at := make(map[string]int, len(out.Channels))
	for i := range out.Channels {
		at[out.Channels[i].Key] = i
	}
	found := make(map[int]*store.ChannelEdit, len(e.Channels))
	for i := range e.Channels {
		x := &e.Channels[i]
		place, ok := at[x.Key]
		if !ok { // the lists may have renamed it a moment ago
			if place, ok = at[out.Aliases[x.Key]]; !ok || found[place] != nil {
				continue
			}
		}
		found[place] = x
	}
	return found
}

// over is the channels with their changes. It returns the curator's own slice when nothing is
// different.
func (e *Edits) over(plain []model.Channel, changes map[int]*store.ChannelEdit, auto []int) []model.Channel {
	own, renumbered := make([]int, len(plain)), false
	for i, x := range changes {
		own[i] = x.Number
	}
	number := numbered(auto, own)
	for i := range plain {
		renumbered = renumbered || number[i] != plain[i].Number
	}
	if len(changes) == 0 && !renumbered {
		return plain
	}
	byKey := func(key string) *model.Channel {
		for i := range plain {
			if plain[i].Key == key {
				return &plain[i]
			}
		}
		return nil
	}
	chans := slices.Clone(plain)
	for i := range chans {
		c := &chans[i]
		c.Number = number[i]
		x := changes[i]
		if x == nil {
			continue
		}
		if x.Name != "" {
			c.Name = x.Name
			c.Aliases = append(slices.Clone(c.Aliases), plain[i].Name) // the search goes on finding it by the old one
		}
		id, own := strings.CutPrefix(x.Logo, store.OwnLogo)
		switch {
		case x.Logo == "":
		case x.Logo == store.NoLogo:
			c.LogoRef, c.LogoID = "", ""
		case own:
			c.LogoRef, c.LogoID = "", id
		default: // one that is in no list just now leaves the channel its own
			if from := byKey(x.Logo); from != nil && from.LogoID != "" {
				c.LogoRef, c.LogoID = from.LogoRef, from.LogoID
			}
		}
	}
	return chans
}

// numbered gives channels their numbers: own is what the house gave them, 0 for nothing, and auto
// what they have by themselves. An own number wins. Whoever had it by itself takes the one that its
// new holder gave up, or, when that is somebody's own as well, the one given up for that, and so on:
// the numbers of all others stay as they are, and none is there twice that was not before.
func numbered(auto, own []int) []int {
	holder, top := map[int]int{}, 0
	for i, n := range own {
		if n > 0 {
			if _, taken := holder[n]; !taken {
				holder[n] = i
			}
		}
		top = max(top, n, auto[i])
	}
	if len(holder) == 0 {
		return auto
	}
	out := make([]int, len(auto))
	for i, n := range auto {
		if h, has := holder[own[i]]; own[i] > 0 && has && h == i {
			out[i] = own[i]
			continue
		}
		for n > 0 {
			h, taken := holder[n]
			if !taken {
				break
			}
			if n = auto[h]; n == 0 { // its new holder had none to give up
				top++
				n = top
				break
			}
		}
		out[i] = n
	}
	return out
}

// words lays names and locks over the scopes, and puts the house's groups behind them.
func (l *Live) words(e *Edits, cats []model.RawCategory, resolve func(string) (int32, bool)) {
	place := make(map[string]int, len(cats))
	for i, c := range cats {
		if _, twice := place[c.Name]; !twice {
			place[c.Name] = i
		}
	}
	for _, g := range e.House {
		s := Scope{ID: "house:" + strconv.FormatInt(g.ID, 10), Name: g.Name, Kind: "house"}
		for _, it := range g.Items {
			if i, ok := resolve(it.Key); ok && !slices.Contains(s.Channels, i) {
				s.Channels = append(s.Channels, i)
			}
		}
		l.Scopes = append(l.Scopes, s)
	}
	var clean map[string]string
	if e.Rules.Clean || len(e.Rules.Strip) > 0 {
		clean = curate.GroupNames(l.groupNames(), e.Rules.Strip)
	}
	changed := make(map[string]*store.GroupEdit, len(e.Groups))
	for i := range e.Groups {
		changed[e.Groups[i].Key] = &e.Groups[i]
	}
	for i := range l.Scopes {
		s := &l.Scopes[i]
		s.Was = s.Name
		if s.Kind == "group" {
			s.Place = place[s.Name]
			grown := 0
			for _, c := range s.Channels {
				if l.Channels[c].Adult {
					grown++
				}
			}
			s.Adult = grown*2 > len(s.Channels)
			if name := clean[s.Name]; name != "" {
				s.Name = name
			}
		}
		if x := changed[s.ID]; x != nil {
			if x.Name != "" {
				s.Name, s.Named = x.Name, true
			}
			s.Locked = x.Locked
		}
		if s.Locked {
			for _, c := range s.Channels {
				l.lock(c)
			}
		}
	}
}

func (l *Live) groupNames() []string {
	var out []string
	for i := range l.Scopes {
		if l.Scopes[i].Kind == "group" {
			out = append(out, l.Scopes[i].Name)
		}
	}
	return out
}

func (l *Live) lock(i int32) {
	if l.locked == nil {
		l.locked = make([]bool, len(l.Channels))
	}
	l.locked[i] = true
}

// Locks reports whether the house locked any channel there is.
func (l *Live) Locks() bool { return l.locked != nil }

// Locked reports whether the house locked a channel, by its place: itself or a group it is in.
func (l *Live) Locked(i int) bool { return l.locked != nil && l.locked[i] }

// LockedBy names the locked groups a channel is in.
func (l *Live) LockedBy(i int) (names []string) {
	for k := range l.Scopes {
		if s := &l.Scopes[k]; s.Locked && slices.Contains(s.Channels, int32(i)) {
			names = append(names, s.Name)
		}
	}
	return names
}

// Edit is what the house decided about a channel, by its place; false when that is nothing.
func (l *Live) Edit(i int) (store.ChannelEdit, bool) {
	if x := l.edits[i]; x != nil {
		return *x, true
	}
	return store.ChannelEdit{}, false
}

// Edited lists the places of the channels the house changed, in lineup order.
func (l *Live) Edited() []int { return slices.Sorted(maps.Keys(l.edits)) }

// Rules are how the house wants its groups.
func (s *Snapshot) Rules() GroupRules { return s.edits.Rules }

// GroupNames is how the provider's groups would read with other rules, by their own names.
func (s *Snapshot) GroupNames(r GroupRules) map[string]string {
	var raw []string
	for i := range s.Live.Scopes {
		if x := &s.Live.Scopes[i]; x.Kind == "group" {
			raw = append(raw, x.Was)
		}
	}
	if !r.Clean && len(r.Strip) == 0 {
		out := map[string]string{}
		for _, n := range raw {
			out[n] = n
		}
		return out
	}
	return curate.GroupNames(raw, r.Strip)
}

// Shut reports whether what the house locked keeps a key from a screen that has not had a PIN:
// a locked channel, or a game that is on no other. opened is a channel that is open there all the
// same.
func (s *Snapshot) Shut(key, opened string) bool {
	if !s.Live.Locks() {
		return false
	}
	if i, ok := s.Live.byKey[key]; ok {
		return s.Live.locked[i] && key != opened
	}
	i, ok := s.Live.event[key]
	if !ok || len(s.Live.Events[i].Feeds) == 0 {
		return false
	}
	return !slices.ContainsFunc(s.Live.Events[i].Feeds, func(f model.Feed) bool {
		c, ok := s.Live.byKey[f.Channel]
		return ok && (!s.Live.locked[c] || f.Channel == opened)
	})
}

// ---- taking changes in ----

// source is what a snapshot was made of, for making it again with other changes.
type source struct {
	out  *curate.Output
	live liveRows
}

// Edited takes in what the house has just decided. When it returns the next answer has it: only
// the search goes on by the old names for a moment, because its index takes a second to make.
func (c *Catalog) Edited(ctx context.Context) error {
	c.pub.Lock()
	defer c.pub.Unlock()
	e, err := readEdits(ctx, c.cfg.Store)
	if err != nil {
		return err
	}
	old := c.current.Load()
	c.edits.Store(e)
	s := c.snapshot(old.from, old.Titles, old.Settings, old.shows.own, old.shows.extra, old.shows, e)
	s.finder.Store(newFinder(s, old.finder.Load().index))
	c.current.Store(s)
	c.cfg.Changed(Change{Snapshot: true, Live: true, Guide: s.shows.merged != old.shows.merged, Edits: true})
	select {
	case c.stale <- struct{}{}:
	default:
	}
	return nil
}

// reindex makes the search index of a snapshot that still goes by an older one's, until ctx
// ends. Many changes in a row cost one index.
func (c *Catalog) reindex(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.stale:
		}
		s := c.current.Load()
		if s.finder.Load().own {
			continue
		}
		f := newFinder(s, nil)
		f.warm()
		s.finder.Store(f)
	}
}

// shifts is how far the house moved the listings of its channels, in seconds.
func shifts(n int, changes map[int]*store.ChannelEdit) []int64 {
	var out []int64
	for i, x := range changes {
		if x.Shift != 0 {
			if out == nil {
				out = make([]int64, n)
			}
			out[i] = x.Shift
		}
	}
	return out
}

// snapshot makes the next one.
func (c *Catalog) snapshot(from *source, titles *Titles, set Settings, own *guide.Guide, extra *listings.Set, old *shows, e *Edits) *Snapshot {
	c.mu.Lock()
	c.version = max(c.version+1, c.now().UnixMilli())
	version := c.version
	c.mu.Unlock()
	return c.make(version, from, titles, set, own, extra, old, e)
}

func (c *Catalog) make(version int64, from *source, titles *Titles, set Settings, own *guide.Guide, extra *listings.Set, old *shows, e *Edits) *Snapshot {
	out := from.out
	changes := e.changes(out)
	first := places(out.Channels, from.live.Rows)
	auto := make([]int, len(out.Channels))
	for i := range auto {
		if auto[i] = out.Channels[i].Number; set.Numbers == NumbersProvider && out.Channels[i].Type != model.SlotChan && first.at[i] < len(from.live.Rows) {
			auto[i] = max(from.live.Rows[first.at[i]].Num, 0)
		}
	}
	chans := e.over(out.Channels, changes, auto)
	g := join(chans, shifts(len(chans), changes), own, extra, old)
	live := newLive(out, chans, curate.Games(out.Events, broadcasts(chans, g, set, c.now()), c.now(), set.Zone), set, first)
	live.edits = changes
	for i, x := range changes {
		if x.Locked {
			live.lock(int32(i))
		}
	}
	live.words(e, from.live.Categories, func(key string) (int32, bool) {
		i, ok := live.byKey[key]
		if !ok {
			i, ok = live.byKey[out.Aliases[key]]
		}
		return i, ok
	})
	live.byScope()
	s := assemble(version, live, titles, g, out, set)
	s.from, s.edits = from, e
	return s
}

// folded is a channel as the guide's filter reads it: by its name here and in the lists.
func folded(c, plain *model.Channel) string {
	s := c.Name + " " + c.Call + " " + c.Network + " " + c.Market
	if c.Name != plain.Name {
		s += " " + plain.Name
	}
	return text.Fold(s)
}
