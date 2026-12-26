package catalog

import (
	"cmp"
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
const GroupsSetting = store.GroupsSetting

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

// whereabouts finds the channels of a reading that what was kept with an older one is about.
type whereabouts struct {
	at  map[string]int32
	out *curate.Output
}

func newWhereabouts(out *curate.Output) *whereabouts {
	w := &whereabouts{make(map[string]int32, len(out.Channels)), out}
	for i := range out.Channels {
		w.at[out.Channels[i].Key] = int32(i)
	}
	return w
}

// find is where a channel is: by its key, by the one it was renamed to, or by the rows it was made of. Those are in
// several places when the lists have made more than one of it, and nowhere while it is away.
func (w *whereabouts) find(key string, sources []model.SourceID) []int32 {
	var out []int32
	for _, src := range sources {
		if i, ok := w.at[w.out.Rows[src]]; ok && !slices.Contains(out, i) {
			out = append(out, i)
		}
	}
	// One part may still have the old key, or the curator may have picked the larger part
	// as an alias. Neither accounts for all the rows of a split channel.
	if i, here := w.at[key]; here {
		if len(out) < 2 || !slices.Contains(out, i) {
			return []int32{i}
		}
	} else if i, ok := w.at[w.out.Aliases[key]]; ok && len(out) < 2 {
		return []int32{i}
	}
	return out
}

// changes are the edits of the channels there are, by their place. The store follows a channel that the lists have
// renamed, split or joined with another (store.Reconcile), but only when everything was read: until then it is done
// here, or a lock would be off for that long. parts are what became of locked channels that are several now.
func (e *Edits) changes(w *whereabouts) (found map[int]*store.ChannelEdit, parts []int32) {
	if len(e.Channels) == 0 {
		return nil, nil
	}
	found = make(map[int]*store.ChannelEdit, len(e.Channels))
	var moved []*store.ChannelEdit
	for i := range e.Channels {
		if x := &e.Channels[i]; !w.has(x.Key) {
			moved = append(moved, x)
		} else {
			found[int(w.at[x.Key])] = x
			if x.Locked && len(x.Snap.Sources) > 1 {
				if at := w.find(x.Key, x.Snap.Sources); len(at) > 1 {
					parts = append(parts, at...)
				}
			}
		}
	}
	for _, x := range moved {
		switch at := w.find(x.Key, x.Snap.Sources); {
		case len(at) == 1:
			one := *x
			if had := found[int(at[0])]; had != nil {
				one = had.Over(one)
			}
			found[int(at[0])] = &one
		case x.Locked:
			parts = append(parts, at...)
		}
	}
	return found, parts
}

func (w *whereabouts) has(key string) bool { _, ok := w.at[key]; return ok }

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
// the numbers of all others stay as they are, and none is there twice that was not before. Where that
// leads to none, whoever had it gets the next one that is free.
func numbered(auto, own []int) []int {
	holder, top := map[int]int{}, 0
	for i, n := range own {
		if n > 0 {
			if _, taken := holder[n]; !taken {
				holder[n] = i
			}
		}
		top = max(top, auto[i])
	}
	if len(holder) == 0 {
		return auto
	}
	// What was given up for a number, 0 when that was none. A provider may have one number twice, and then
	// the way can lead back to where it began: it is no longer than there are holders.
	given := func(n int) int {
		for range len(holder) + 1 {
			h, taken := holder[n]
			if !taken {
				return n
			}
			if n = auto[h]; n == 0 {
				return 0
			}
		}
		return 0
	}
	ends := map[int]int{} // thousands of channels may have the same number, and that way is gone once
	free := func() int {
		for top++; ; top++ {
			if _, taken := holder[top]; !taken {
				return top
			}
		}
	}
	out := make([]int, len(auto))
	for i, n := range auto {
		if h, has := holder[own[i]]; own[i] > 0 && has && h == i {
			out[i] = own[i]
			continue
		}
		if n == 0 {
			continue
		}
		end, known := ends[n]
		if !known {
			end = given(n)
			ends[n] = end
		}
		if out[i] = end; end == 0 {
			out[i] = free()
		}
	}
	return out
}

// words lays names and locks over the scopes, and puts the house's groups behind them.
func (l *Live) words(e *Edits, cats []model.RawCategory, had map[string]bool, w *whereabouts) {
	place := make(map[string]int, len(cats))
	for i, c := range cats {
		if _, twice := place[c.Name]; !twice {
			place[c.Name] = i
		}
	}
	for _, g := range e.House {
		s := Scope{ID: "house:" + strconv.FormatInt(g.ID, 10), Name: g.Name, Kind: "house"}
		in := make(map[int32]bool, len(g.Items))
		for _, it := range g.Items {
			for _, i := range w.find(it.Key, it.Snap.Sources) {
				if !in[i] {
					in[i] = true
					s.Channels = append(s.Channels, i)
				}
			}
		}
		l.Scopes = append(l.Scopes, s)
	}
	var clean map[string]string
	if e.Rules.Clean || len(e.Rules.Strip) > 0 {
		clean = curate.GroupNames(l.groupNames(), e.Rules.Strip)
	}
	changed := l.follow(e, had, w)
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
	l.keepShut(e, w)
}

// LostGroup is a group the house renamed or locked that is in the lists no more, and that nobody can say what became of.
type LostGroup struct {
	Key      string // of its scope
	Name     string
	Named    bool // somebody gave it that name
	Kind     string
	Locked   bool
	Channels []int32 // what was in it and is in other lists now: with its lock on them, if it has one
}

// following is one of the house's groups as the store is to know it from now on.
type following struct {
	was, now string
	members  []store.Member
}

// follow finds the scope that each change of a group is about, by its id. The provider's groups are known by their
// names, and one that goes by another tomorrow is found by its channels: nearly all that are left of it are in one
// list that is new, and that is mostly made of them. Anything less is not the same group: the lock of a small one that
// was put into a large one would be on strangers, of one that was split half would be open, and one that is only away
// for a day would come back without. Then its channels stay locked one by one, and it is among Lost. The number of a
// category would tell less: another provider, and Dispatcharr after a rename, give numbers of their own.
func (l *Live) follow(e *Edits, had map[string]bool, w *whereabouts) map[string]*store.GroupEdit {
	if len(e.Groups) == 0 {
		return nil
	}
	at := make(map[string]int, len(l.Scopes))
	for i := range l.Scopes {
		at[l.Scopes[i].ID] = i
	}
	on, away := map[string]*store.GroupEdit{}, map[string][]store.Member{}
	var moves []following
	take := func(x *store.GroupEdit, now string, left []store.Member) {
		one := *x
		if had := on[now]; had != nil { // somebody changed the new one too
			one.Name, one.Locked = cmp.Or(had.Name, one.Name), had.Locked || one.Locked
		}
		on[now] = &one
		away[now] = append(away[now], left...)
		moves = append(moves, following{was: x.Key, now: now})
	}
	sort := func(x *store.GroupEdit) (here []int32, left []store.Member) {
		for _, m := range x.Members {
			if places := w.find(m.Key, m.Sources); len(places) > 0 {
				here = append(here, places...)
			} else {
				left = append(left, m)
			}
		}
		slices.Sort(here)
		return slices.Compact(here), left
	}
	var gone []*store.GroupEdit
	for i := range e.Groups {
		x := &e.Groups[i]
		if _, ok := at[x.Key]; !ok {
			gone = append(gone, x)
			continue
		}
		_, left := sort(x)
		take(x, x.Key, left)
	}
	for _, x := range gone {
		here, left := sort(x)
		if now := l.goesBy(x, here, had); now != "" {
			take(x, now, left)
			continue
		}
		l.lost = append(l.lost, LostGroup{Key: x.Key, Name: cmp.Or(x.Name, scopeName(x.Key)), Named: x.Name != "", Kind: scopeKind(x.Key), Locked: x.Locked, Channels: here})
		if x.Locked {
			for _, i := range here {
				l.lock(i)
			}
			l.shut(left)
		}
	}
	for _, m := range moves {
		if strings.HasPrefix(m.now, "house:") {
			continue // the store has its channels anyway
		}
		if on[m.now].Locked {
			l.shut(away[m.now])
		}
		for _, i := range l.Scopes[at[m.now]].Channels {
			c := &l.Plain[i]
			one := store.Member{Key: c.Key}
			for _, v := range c.Variants {
				one.Sources = append(one.Sources, v.Source)
			}
			slices.Sort(one.Sources)
			m.members = append(m.members, one)
		}
		m.members = append(m.members, away[m.now]...)
		slices.SortFunc(m.members, func(a, b store.Member) int { return strings.Compare(a.Key, b.Key) })
		m.members = slices.CompactFunc(m.members, func(a, b store.Member) bool { return a.Key == b.Key })
		l.follows = append(l.follows, m)
	}
	return on
}

// groups are the provider's, by their scopes.
func (l *Live) groups() map[string]bool {
	out := map[string]bool{}
	for i := range l.Scopes {
		if l.Scopes[i].Kind == "group" {
			out[l.Scopes[i].ID] = true
		}
	}
	return out
}

// goesBy is the scope of the provider's new group that has the channels of one that is not in the lists any more, "" for none.
func (l *Live) goesBy(group *store.GroupEdit, here []int32, had map[string]bool) string {
	if !strings.HasPrefix(group.Key, "group:") || len(here) == 0 || had == nil {
		return ""
	}
	best, like := "", 0.0
	for i := range l.Scopes {
		s := &l.Scopes[i]
		if s.Kind != "group" || had[s.ID] {
			continue
		}
		both := 0
		for _, c := range s.Channels {
			if _, ok := slices.BinarySearch(here, c); ok {
				both++
			}
		}
		// Taking a partial match for a rename would open every channel left in another group.
		if group.Locked && both != len(here) {
			continue
		}
		if 5*both < 4*len(here) || 2*both < len(s.Channels) {
			continue
		}
		if x := float64(both) / float64(len(here)+len(s.Channels)-both); x > like {
			best, like = s.ID, x
		}
	}
	return best
}

// keepShut notes what is locked and not in the lists just now: what was recorded there, and who watched it, is
// here all the same.
func (l *Live) keepShut(e *Edits, w *whereabouts) {
	for i := range e.Channels {
		if x := &e.Channels[i]; x.Locked {
			l.locks = true
			if !w.has(x.Key) {
				l.shut([]store.Member{{Key: x.Key, Sources: x.Snap.Sources}})
			}
		}
	}
	for i := range e.Groups {
		l.locks = l.locks || e.Groups[i].Locked
	}
	for _, g := range e.House {
		if s := l.Scopes[slices.IndexFunc(l.Scopes, func(s Scope) bool { return s.ID == "house:"+strconv.FormatInt(g.ID, 10) })]; s.Locked {
			for _, it := range g.Items {
				if !w.has(it.Key) {
					l.shut([]store.Member{{Key: it.Key, Sources: it.Snap.Sources}})
				}
			}
		}
	}
}

func (l *Live) shut(away []store.Member) {
	if l.away == nil {
		l.away = map[string]bool{}
	}
	for _, m := range away {
		l.away[m.Key] = true
		// A game or deleted recording in history remembers the rows it was on.
		// While the channel is away the current lists cannot translate those rows.
		for _, src := range m.Sources {
			l.away[string(src)] = true
		}
	}
}

// scopeKind and scopeName tell of a scope what its id says, for one that is not there.
func scopeKind(id string) string {
	if kind, _, ok := strings.Cut(id, ":"); ok {
		return kind
	}
	return "genre"
}

func scopeName(id string) string {
	kind, rest, _ := strings.Cut(id, ":")
	switch {
	case kind == "group":
		return rest
	case kind == "country":
		return CountryName(strings.ToUpper(rest))
	}
	for _, b := range bars {
		if string(b.hue) == id {
			return b.name
		}
	}
	return cmp.Or(map[string]string{"loop": "24/7", "team": "Team channels", "local": "Local", "mine": "My channels", "all": "All channels"}[id], id)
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

// Locks reports whether the house locked anything, a channel or group that is away just now among them.
func (l *Live) Locks() bool { return l.locks }

// Lost are the groups the house renamed or locked that are in the lists no more.
func (l *Live) Lost() []LostGroup { return l.lost }

// Locked reports whether the house locked a channel, by its place: itself or a group it is in.
func (l *Live) Locked(i int) bool { return l.locked != nil && l.locked[i] }

// LockedBy names the locked groups a channel is in.
func (l *Live) LockedBy(i int) (names []string) {
	for k := range l.Scopes {
		if s := &l.Scopes[k]; s.Locked && slices.Contains(s.Channels, int32(i)) {
			names = append(names, s.Name)
		}
	}
	for k := range l.lost {
		if g := &l.lost[k]; g.Locked && slices.Contains(g.Channels, int32(i)) {
			names = append(names, g.Name)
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
// a locked channel, also one that is in no list just now, or a game that is on no other. opened is a
// channel that is open there all the same.
func (s *Snapshot) Shut(key, opened string) bool {
	if !s.Live.Locks() {
		return false
	}
	if i, ok := s.Live.byKey[key]; ok {
		return s.Live.Locked(int(i)) && key != opened
	}
	if s.Live.away[key] {
		return key != opened
	}
	i, ok := s.Live.event[key]
	if !ok || len(s.Live.Events[i].Feeds) == 0 {
		return false
	}
	return !slices.ContainsFunc(s.Live.Events[i].Feeds, func(f model.Feed) bool {
		c, ok := s.Live.byKey[f.Channel]
		return ok && (!s.Live.Locked(int(c)) || f.Channel == opened)
	})
}

// ---- taking changes in ----

// source is what a snapshot was made of, for making it again with other changes.
type source struct {
	out  *curate.Output
	live liveRows
	// had are the provider's groups at the reading before this one, nil when this is no new reading: one of them is not what
	// another is called now.
	had map[string]bool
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
	c.remember(ctx, s)
	c.cfg.Changed(Change{Snapshot: true, Live: true, Guide: s.shows.merged != old.shows.merged, Edits: true})
	select {
	case c.stale <- struct{}{}:
	default:
	}
	return nil
}

// remember keeps which channels are in the groups that the house changed, and the name a group goes by now. It is
// called with c.pub held, for the snapshot that is the current one. That holds with or without it: what cannot be kept
// now is kept after the next reading.
func (c *Catalog) remember(ctx context.Context, s *Snapshot) {
	had := map[string][]store.Member{}
	for _, x := range c.edits.Load().Groups {
		had[x.Key] = x.Members
	}
	same := func(a, b store.Member) bool { return a.Key == b.Key && slices.Equal(a.Sources, b.Sources) }
	moved := false
	for _, f := range s.Live.follows {
		if f.was == f.now && slices.EqualFunc(had[f.was], f.members, same) {
			continue
		}
		if err := c.cfg.Store.FollowGroup(ctx, f.was, f.now, f.members); err != nil {
			c.log.Error("catalog: the channels of a group that the house changed could not be kept", "err", err)
			return
		}
		moved = true
	}
	if !moved {
		return
	}
	e, err := readEdits(ctx, c.cfg.Store)
	if err != nil {
		c.log.Error("catalog: what the house changed could not be read again", "err", err)
		return
	}
	c.edits.Store(e)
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
	where := newWhereabouts(out)
	changes, parts := e.changes(where)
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
	for _, i := range parts {
		live.lock(i)
	}
	live.words(e, from.live.Categories, from.had, where)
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
