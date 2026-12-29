package browse

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/catalog"
	"github.com/Exploitacious/tallylamp/internal/img"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// ---- scopes ----

// scope lists the channels of a scope this person sees, in its order, by place. A list is made
// once for a snapshot and a person, and kept: a house with thousands of channels pages through
// them, and the rail counts every list there is. Nobody may change one in place.
func (v *view) scope(id string) ([]int32, bool) {
	v.p.mu.Lock()
	defer v.p.mu.Unlock()
	if v.p.shownOf != v.s {
		v.p.shown, v.p.shownOf = map[string][]int32{}, v.s
	}
	if list, ok := v.p.shown[id]; ok {
		return list, true
	}
	list, ok := v.sift(id)
	if ok { // not what there is no such thing as: a request could ask for any name
		list = slices.Clip(list) // whoever appends gets their own
		v.p.shown[id] = list
	}
	return list, ok
}

// sift makes a list of scope. It is called with the person's lock held.
func (v *view) sift(id string) ([]int32, bool) {
	pick := func(keys []string) []int32 {
		out := make([]int32, 0, len(keys))
		for _, k := range keys {
			if i, ok := v.s.ChannelAt(v.s.Resolve(k)); ok && v.s.Live.ChannelReach(i) <= v.p.reach {
				out = append(out, int32(i))
			}
		}
		return out
	}
	switch {
	case id == "fav":
		keys := make([]string, len(v.p.favorites))
		for i, it := range v.p.favorites {
			keys[i] = it.Key
		}
		return pick(keys), true // also a hidden one: they asked for it by name
	case id == recentScope:
		return slices.DeleteFunc(pick(v.p.recent), func(i int32) bool { return v.s.Live.Channels[i].Adult }), true
	case id == "hidden":
		var out []int32
		for i := range v.s.Live.Channels {
			if c := &v.s.Live.Channels[i]; v.p.hides(c) && v.s.Live.ChannelReach(i) <= v.p.reach && c.Type != model.SlotChan {
				out = append(out, int32(i))
			}
		}
		return out, true
	case id == otherLanguages:
		var out []int32
		for i := range v.s.Live.Channels {
			if c := &v.s.Live.Channels[i]; v.strange(c) && !v.p.hides(c) && v.s.Live.ChannelReach(i) <= v.p.reach && c.Type != model.SlotChan && !c.Adult {
				out = append(out, int32(i))
			}
		}
		return out, len(out) > 0 || v.p.reach == catalog.Everyone
	case strings.HasPrefix(id, "list:"):
		for _, l := range v.p.lists {
			if "list:"+strconv.FormatInt(l.ID, 10) == id {
				keys := make([]string, len(l.Items))
				for i, it := range l.Items {
					keys[i] = it.Key
				}
				return pick(keys), true
			}
		}
		return nil, false
	}
	all, ok := v.s.Scope(id)
	if !ok || v.p.reach == catalog.Kids && strings.HasPrefix(id, "group:") {
		return nil, false
	}
	list := v.visible(all, strings.HasPrefix(id, "group:") || strings.HasPrefix(id, "house:"))
	return list, len(list) > 0 || v.p.reach == catalog.Everyone // an empty list with a name would tell a kid what it is of
}

// whole is a list with nothing left out for this person's languages or for what they hid: only
// what they may not see. The lists somebody made themselves, and those of what is left out, are
// whole already (ok false: there is no other way to see them). The rest is as scope has it.
func (v *view) whole(id string) (list []int32, ok bool) {
	if ownOrder(id) || id == "hidden" || id == otherLanguages {
		return nil, false
	}
	all, ok := v.s.Scope(id)
	if !ok || v.p.reach == catalog.Kids && strings.HasPrefix(id, "group:") {
		return nil, false
	}
	if v.p.reach == catalog.Everyone {
		return all, true
	}
	for _, i := range all {
		if v.s.Live.ChannelReach(int(i)) <= v.p.reach {
			list = append(list, i)
		}
	}
	return list, true
}

// The orders of the guide: the list's own, the same by its old name, and those of the catalog
// and of this person. Favorites and their own lists keep the order they were put in.
const (
	sortNumber  = "number"
	sortWatched = "watched"
)

// recentScope is the list of the channels this person watched last, recentShown of them at most.
const (
	recentScope = "recent"
	recentShown = 60
)

// ownOrder: lists that are in an order somebody or something gave them, and are sorted no other way.
func ownOrder(id string) bool {
	return id == "fav" || id == recentScope || strings.HasPrefix(id, "list:")
}

// ordered puts a list in the order asked for.
func (v *view) ordered(ctx context.Context, scope string, list []int32, by string) ([]int32, error) {
	if by == "" || by == sortNumber {
		return list, nil
	}
	all, known := v.s.Order(by)
	if !known && by != sortWatched && by != store.ByHand {
		return nil, bad("Unknown sort order.")
	}
	switch {
	case ownOrder(scope):
		return list, nil
	case by == sortWatched:
		return v.byWatched(ctx, list)
	case by == store.ByHand:
		return v.byHand(scope, list), nil
	}
	in := make([]bool, len(v.s.Live.Channels))
	for _, i := range list {
		in[i] = true
	}
	out := make([]int32, 0, len(list))
	for _, i := range all {
		if in[i] {
			out = append(out, i)
		}
	}
	return out, nil
}

// byHand puts the channels somebody put in order first, in that order; the rest stay as they were,
// newcomers among them.
func (v *view) byHand(scope string, list []int32) []int32 {
	left := make([]bool, len(v.s.Live.Channels))
	for _, i := range list {
		left[i] = true
	}
	out := make([]int32, 0, len(list))
	for _, i := range v.handMade(scope) {
		if left[i] {
			left[i] = false
			out = append(out, i)
		}
	}
	for _, i := range list {
		if left[i] {
			out = append(out, i)
		}
	}
	return out
}

// handMade is where the channels are that somebody put in order, found once for a snapshot: there
// may be thousands.
func (v *view) handMade(scope string) []int32 {
	v.p.mu.Lock()
	defer v.p.mu.Unlock()
	if v.p.handOf != v.s {
		v.p.handAt, v.p.handOf = map[string][]int32{}, v.s
	}
	at, ok := v.p.handAt[scope]
	if !ok {
		for _, k := range v.p.hand[scope] {
			if i, ok := v.s.ChannelAt(v.s.Resolve(k)); ok {
				at = append(at, int32(i))
			}
		}
		v.p.handAt[scope] = at
	}
	return at
}

// favsFirst puts favorites in front of a list, or leaves only them.
func (v *view) favsFirst(list []int32, only bool) []int32 {
	out, rest := make([]int32, 0, len(list)), make([]int32, 0, len(list))
	for _, i := range list {
		if v.p.fav[v.s.Live.Channels[i].Key] {
			out = append(out, i)
		} else {
			rest = append(rest, i)
		}
	}
	if only {
		return out
	}
	return append(out, rest...)
}

// byWatched puts the channels this person watched first, most watched first; the rest stay as
// they were.
func (v *view) byWatched(ctx context.Context, list []int32) ([]int32, error) {
	secs, err := v.watchedSeconds(ctx)
	if err != nil {
		return nil, err
	}
	out, rest := make([]int32, 0, len(list)), make([]int32, 0, len(list))
	for _, i := range list {
		if secs[int(i)] > 0 {
			out = append(out, i)
		} else {
			rest = append(rest, i)
		}
	}
	slices.SortStableFunc(out, func(a, b int32) int { return cmp.Compare(secs[int(b)], secs[int(a)]) })
	return append(out, rest...), nil
}

// watchedSeconds is how long this person watched the channels, by their place. It is read once
// for as long as what is known about the person is kept (historyAge).
func (v *view) watchedSeconds(ctx context.Context) (map[int]float64, error) {
	v.p.mu.Lock()
	defer v.p.mu.Unlock()
	if v.p.secs == nil {
		secs, err := v.b.st.ChannelSeconds(ctx, v.p.id, v.p.prefs.WatchedFrom)
		if err != nil {
			return nil, fmt.Errorf("browse: reading what a person watched: %w", err)
		}
		v.p.secs = secs
	}
	out := make(map[int]float64, len(v.p.secs))
	for key, n := range v.p.secs {
		if i, ok := v.s.ChannelAt(v.s.Resolve(key)); ok {
			out[i] += n
		}
	}
	return out, nil
}

// otherLanguages is the scope of the channels that a person's languages keep out of the others.
const otherLanguages = "other-languages"

// visible leaves out what a person hid or may not see and, unless every language is wanted, what
// they would not understand.
func (v *view) visible(all []int32, every bool) []int32 {
	if every = every || v.p.prefs.Follow == followAll; every && v.p.reach == catalog.Everyone && len(v.p.hidden) == 0 && len(v.p.groups) == 0 {
		return all
	}
	out := make([]int32, 0, len(all))
	for _, i := range all {
		if v.s.Live.ChannelReach(int(i)) <= v.p.reach && !v.p.hides(&v.s.Live.Channels[i]) && (every || !v.strange(&v.s.Live.Channels[i])) {
			out = append(out, i)
		}
	}
	return out
}

// ---- what somebody hid ----

// Hidden names the channels and groups a person hid, so that they can be brought back. What
// is beyond their reach is not named, as in the rail.
func (b *Browse) Hidden(ctx context.Context, who model.Viewer) (*api.Hidden, error) {
	v, err := b.view(ctx, who)
	if err != nil {
		return nil, err
	}
	saved, err := b.st.Hidden(ctx, who.Profile)
	if err != nil {
		return nil, err
	}
	out := &api.Hidden{Channels: []api.Card{}, Groups: []api.HiddenGroup{}}
	for _, it := range saved {
		if name, ok := strings.CutPrefix(it.Key, "group:"); ok {
			// Kids have no groups (scope above), so their names are none of their business.
			if v.p.reach == catalog.Kids {
				continue
			}
			out.Groups = append(out.Groups, v.hiddenList(it.Key, it.Key, name)...)
			continue
		}
		if id, ok := strings.CutPrefix(it.Key, "scope:"); ok {
			out.Groups = append(out.Groups, v.hiddenList(it.Key, id, cmp.Or(it.Snap.Title, id))...)
			continue
		}
		if kind, slug, _ := strings.Cut(it.Key, ":"); kind == "films" || kind == "shows" {
			of := model.Film
			if kind == "shows" {
				of = model.Show
			}
			w, _ := v.wall(of)
			// As the list of genres has it: a switch keeps its name when it is turned off.
			out.Groups = append(out.Groups, api.HiddenGroup{Key: it.Key, Name: cmp.Or(it.Snap.Title, w.GenreName(slug), first(genreNames[slug], slug))})
			continue
		}
		if !strings.HasPrefix(it.Key, "c:") {
			continue // shows that are set aside live in the same place (store.SetAside)
		}
		if i, ok := v.s.ChannelAt(v.s.Resolve(it.Key)); ok {
			if v.s.Live.ChannelReach(i) <= v.p.reach {
				card := v.channel(i)
				card.Key = it.Key // what DELETE takes, also after a rename
				out.Channels = append(out.Channels, card)
			}
		} else if v.p.reach == catalog.Everyone {
			out.Channels = append(out.Channels, api.Card{Key: it.Key, Kind: "channel", Title: cmp.Or(it.Snap.Title, it.Key), Fav: v.p.fav[it.Key]})
		}
	}
	// The ones the lists have lost have no number and come last.
	slices.SortFunc(out.Channels, func(a, b api.Card) int {
		return cmp.Or(cmp.Compare(cmp.Or(a.Number, math.MaxInt), cmp.Or(b.Number, math.MaxInt)), strings.Compare(a.Title, b.Title), strings.Compare(a.Key, b.Key))
	})
	slices.SortFunc(out.Groups, func(a, b api.HiddenGroup) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

// hiddenList is a list of the guide that somebody hid, by the name it goes by; nothing when there
// is nothing in it for this person.
func (v *view) hiddenList(key, scope, name string) []api.HiddenGroup {
	g := api.HiddenGroup{Key: key, Name: name}
	if x := v.s.ScopeOf(scope); x != nil {
		g.Name = x.Name
		for _, i := range x.Channels {
			if v.s.Live.ChannelReach(int(i)) <= v.p.reach {
				g.Count++
			}
		}
	}
	if g.Count == 0 && v.p.reach != catalog.Everyone {
		return nil
	}
	return []api.HiddenGroup{g}
}

// ---- the guide ----

// GuideAsk is a window onto the guide.
type GuideAsk struct {
	Scope  string
	Offset int
	Limit  int
	From   int64
	Hours  float64
	Words  string
	Sort   string // "": as this person sorts it; "number": the list's own order; "numbers", "name", "provider", "added", "watched", "hand"
	All    bool   // also what their languages and what they hid would leave out
	Favs   string // "first": favorites in front, "only", "mixed": as they come; "": as this person has it
	Bare   bool   // only channels without listings
	Names  bool   // Words are looked for in the names, numbers and cities of channels, and not in what is on
}

// listed is the channels of a list as it was asked for, and how many of them their languages and
// what they hid leave out.
func (v *view) listed(ctx context.Context, q GuideAsk) (list []int32, held int, err error) {
	list, ok := v.scope(q.Scope)
	if !ok {
		return nil, 0, gone("That list")
	}
	if all, more := v.whole(q.Scope); more {
		if q.All {
			list = all
		}
		held = len(all) - len(list)
	}
	if list, err = v.ordered(ctx, q.Scope, list, cmp.Or(q.Sort, v.p.sorts[q.Scope])); err != nil {
		return nil, 0, err
	}
	switch {
	case q.Favs == "only":
		list = v.favsFirst(list, true)
	case !ownOrder(q.Scope) && (q.Favs == "first" || q.Favs == "" && v.p.prefs.FavsFirst):
		list = v.favsFirst(list, false)
	case q.Favs != "" && q.Favs != "first" && q.Favs != "mixed":
		return nil, 0, bad("Choose favorites first, mixed or only.")
	}
	if q.Bare {
		list = slices.DeleteFunc(slices.Clone(list), func(i int32) bool { return v.s.EPG(int(i)) != "" || v.s.Live.Channels[i].Type == model.SlotChan })
	}
	return list, held, nil
}

const (
	guideRows  = 30
	guideMost  = 100
	guideHours = 4
	guideLong  = 48
)

// asked is the list a question about the guide is about: what a window is cut from and what a
// place in it is counted in, so that the two can't disagree.
type asked struct {
	list    []int32
	to      int64
	held    int
	version int64
}

// ask reads the list of a question, and fills in what the question left to be taken for granted.
func (v *view) ask(ctx context.Context, q *GuideAsk) (asked, error) {
	q.Scope = cmp.Or(q.Scope, "mine")
	list, held, err := v.listed(ctx, *q)
	if err != nil {
		return asked{}, err
	}
	if q.From == 0 {
		q.From = v.now - v.now%1800
	}
	if q.Hours <= 0 {
		q.Hours = guideHours
	}
	out := asked{list: list, to: q.From + int64(min(q.Hours, guideLong)*3600), held: held}
	out.version = v.version(list) // before the words: what they find changes with the hours asked for
	if words := strings.Fields(text.Fold(q.Words)); len(words) > 0 {
		out.list = v.filter(list, words, q.Names, q.From, out.to)
	}
	return out, nil
}

// version names what the places of a list point into: the snapshot, and the channels this person
// has in it in the order asked for. Both move places: a new reading of the provider, and what they
// hid, saved or watched in the meantime. Pages that agree on it fit together.
func (v *view) version(list []int32) int64 {
	const prime = 1099511628211 // FNV-1a, a word at a time
	h := (uint64(14695981039346656037) ^ uint64(v.s.Version)) * prime
	for _, i := range list {
		h = (h ^ uint64(i)) * prime
	}
	return int64(h >> 11) // a browser holds whole numbers of 53 bits
}

// Guide is a window of channels by hours.
func (b *Browse) Guide(ctx context.Context, who model.Viewer, q GuideAsk) (*api.GuideWindow, error) {
	v, err := b.view(ctx, who)
	if err != nil {
		return nil, err
	}
	a, err := v.ask(ctx, &q)
	if err != nil {
		return nil, err
	}
	if q.Limit <= 0 {
		q.Limit = guideRows
	}
	q.Offset = min(max(q.Offset, 0), len(a.list))
	cut := a.list[q.Offset:min(q.Offset+min(q.Limit, guideMost), len(a.list))]
	whole := v.s.Guide.Stats()
	out := &api.GuideWindow{Scope: q.Scope, From: q.From, To: a.to, Offset: q.Offset, Total: len(a.list), Held: a.held, Version: a.version, First: whole.From, Last: whole.To}
	out.Channels, out.Rows = v.rows(cut, q.From, a.to)
	return out, nil
}

// Place is the row of one channel in a list of the guide: the channel with a key, or else
// the first with a number. Offset and limit mean nothing to it.
func (b *Browse) Place(ctx context.Context, who model.Viewer, q GuideAsk, key string, number int) (*api.GuidePlace, error) {
	if (key == "") == (number <= 0) {
		return nil, bad("Choose a channel by its key or number.")
	}
	v, err := b.view(ctx, who)
	if err != nil {
		return nil, err
	}
	a, err := v.ask(ctx, &q)
	if err != nil {
		return nil, err
	}
	is := func(i int32) bool { return v.s.Live.Channels[i].Number == number }
	if key != "" {
		want, ok := v.s.ChannelAt(v.s.Resolve(b.st.Resolve(key)))
		is = func(i int32) bool { return ok && int(i) == want }
	}
	// The list holds only what this person may see, so nothing beyond it is ever named.
	at := slices.IndexFunc(a.list, is)
	if at < 0 {
		return nil, &api.Fail{Status: http.StatusNotFound, Code: "not_found", Message: "That channel isn't in this list."}
	}
	c := &v.s.Live.Channels[a.list[at]]
	return &api.GuidePlace{Scope: q.Scope, Index: at, Total: len(a.list), Key: c.Key, Number: c.Number, Version: a.version}, nil
}

// What one copy of the guide may hold. It is for the lineup somebody zaps through, kept on a
// small box: a few hundred channels for two days. Listings of thousands of channels would take
// the box's memory and seconds of the server; the whole house is read a page at a time.
const (
	syncHours    = 24
	syncChannels = 1000
	syncCells    = 24_000 // channels times hours: 500 channels for two days
)

// Sync is a list and all its listings in a window.
func (b *Browse) Sync(ctx context.Context, who model.Viewer, q GuideAsk) (*api.GuideSync, error) {
	v, err := b.view(ctx, who)
	if err != nil {
		return nil, err
	}
	q.Scope = cmp.Or(q.Scope, "mine")
	if q.Hours <= 0 {
		q.Hours = syncHours
	}
	if q.Hours > guideLong {
		return nil, tooMuch(fmt.Sprintf("You can save up to %d hours of the guide at once.", guideLong))
	}
	list, _, err := v.listed(ctx, q)
	if err != nil {
		return nil, err
	}
	if most := min(syncChannels, int(syncCells/q.Hours)); len(list) > most {
		return nil, tooMuch(fmt.Sprintf("This list has %d channels, but only %d fit with that many hours of the guide. Choose a smaller list or fewer hours.", len(list), most))
	}
	if q.From == 0 {
		q.From = v.now - v.now%1800
	}
	out := &api.GuideSync{Scope: q.Scope, From: q.From, To: q.From + int64(q.Hours*3600)}
	out.Channels, out.Rows = v.rows(list, out.From, out.To)
	return out, nil
}

// rows are the guide's channels and what each shows in a window.
func (v *view) rows(list []int32, from, to int64) ([]api.GuideChannel, [][]model.Program) {
	channels := make([]api.GuideChannel, len(list))
	ids := make([]string, len(list))
	for k, i := range list {
		ids[k] = v.s.EPG(int(i))
		channels[k] = v.guideChannel(int(i))
	}
	rows := v.s.Guide.Window(ids, from, to)
	v.veilAll(rows...)
	for k, i := range list {
		if v.shut(int(i)) {
			rows[k] = []model.Program{}
		} else if c := &v.s.Live.Channels[i]; c.Type == model.SlotChan {
			rows[k] = v.slotRow(c.Key, from, to)
		}
	}
	return channels, rows
}

// filter keeps the channels whose name holds the words, or, unless only names count, that show something in
// the window whose title does. Names come first.
func (v *view) filter(list []int32, words []string, names bool, from, to int64) []int32 {
	n := -1
	if len(words) == 1 {
		if k, err := strconv.Atoi(words[0]); err == nil {
			n = k
		}
	}
	var showing map[string]bool
	if !names {
		showing = v.s.Guide.Showing(words, from, to)
	}
	var named, airing []int32
	for _, i := range list {
		switch {
		case v.s.Live.Matches(int(i), words), n > 0 && v.s.Live.Channels[i].Number == n:
			named = append(named, i)
		case showing[v.s.EPG(int(i))] && !v.shut(int(i)) && v.shows(int(i), words, from, to):
			airing = append(airing, i)
		}
	}
	return append(named, airing...)
}

// shows reports whether what a filter found on a channel is something this person may know of.
func (v *view) shows(i int, words []string, from, to int64) bool {
	if v.p.reach == catalog.Everyone {
		return true
	}
	return slices.ContainsFunc(v.s.Guide.Schedule(v.s.EPG(i), from, to), func(p model.Program) bool {
		title := text.Glue(text.Fold(p.Title))
		return catalog.Suits(v.p.reach, &p) && !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(title, w) })
	})
}

// slotRow makes a guide row of what a slot's name announces.
func (v *view) slotRow(channel string, from, to int64) []model.Program {
	row := []model.Program{}
	for _, i := range v.s.Live.EventsOf(channel) {
		e := &v.s.Live.Events[i]
		if !e.Start.IsZero() && e.Start.Unix() < to && e.Stop.Unix() > from {
			row = append(row, model.Program{Start: e.Start.Unix(), Stop: e.Stop.Unix(), Title: e.Title, Sub: e.League, Hue: e.Hue})
		}
	}
	return row
}

func (v *view) guideChannel(i int) api.GuideChannel {
	c := &v.s.Live.Channels[i]
	g := api.GuideChannel{Key: c.Key, Name: c.Name, Number: c.Number, Logo: c.LogoID, Hue: c.Hue, Catchup: c.Catchup, Fav: v.p.fav[c.Key], Variants: len(c.Variants), Lock: v.lock(i), Adult: c.Adult}
	g.Plate = v.plate(g.Logo)
	g.Spec = v.bestSpec(c)
	return g
}

// bestSpec is the best picture any variant of a channel really showed.
func (v *view) bestSpec(c *model.Channel) string {
	var best model.Quality
	for i := range c.Variants {
		if q, ok := v.b.house.Measured(c.Variants[i].Source); ok && (q.Height > best.Height || q.Height == best.Height && q.FPS > best.FPS) {
			best = q
		}
	}
	return spec(best, best.Height > 0)
}

// ---- one channel ----

// maxBack is as far as the house moves the listings of a channel, in hours, and two for the program that began before.
const maxBack = 26

// Channel is a channel's page. Its schedule begins where its archive does. back asks for so many hours
// before now all the same: whoever moves the listings has to see what was on, also where nothing keeps it.
func (b *Browse) Channel(ctx context.Context, who model.Viewer, key string, back int) (*api.ChannelDetail, error) {
	v, err := b.view(ctx, who)
	if err != nil {
		return nil, err
	}
	i, ok := v.s.ChannelAt(v.s.Resolve(b.st.Resolve(key)))
	if !ok || v.s.Live.ChannelReach(i) > v.p.reach {
		return nil, gone("That channel")
	}
	c := &v.s.Live.Channels[i]
	out := &api.ChannelDetail{Card: v.channel(i), Channel: *c, Reel: b.house.Reel(c.Key), Schedule: []model.Program{}, LockedBy: v.s.Live.LockedBy(i)}
	if who.Adult {
		v.changed(i, out)
	}
	for _, x := range c.Variants {
		if s := spec(b.house.Measured(x.Source)); s != "" {
			if out.Measured == nil {
				out.Measured = map[string]string{}
			}
			out.Measured[string(x.Source)] = s
		}
	}
	chosen, err := b.st.FirstVariants(ctx)
	if err != nil {
		return nil, err
	}
	out.First = chosen[c.Key]
	out.Guide = v.listedBy(c.Key)
	if v.shut(i) {
		out.Reel = nil
		if c.Type == model.SlotChan { // its name in the lists is the game that is on
			out.Channel.Variants = slices.Clone(c.Variants)
			for k := range out.Channel.Variants {
				out.Channel.Variants[k].RawName = ""
			}
		}
		return out, nil
	}
	from := v.at.Add(-time.Duration(max(c.Catchup*24, min(back, maxBack), 0)) * time.Hour)
	if c.Type == model.SlotChan {
		out.Schedule = v.slotRow(c.Key, from.Unix(), 1<<60)
	} else if p := v.s.Programs(c.Key, from, time.Unix(1<<40, 0)); p != nil {
		v.veilAll(p)
		out.Schedule = p
	}
	return out, nil
}

// changed tells what the house decided about a channel, and how the lists have it.
func (v *view) changed(i int, out *api.ChannelDetail) {
	if x, ok := v.s.Live.Edit(i); ok {
		out.Edit, out.Was = editOf(x), v.was(i)
	} else if was := v.was(i); was.Number != v.s.Live.Channels[i].Number { // another channel has its number
		out.Was = was
	}
}

func (v *view) was(i int) *api.ChannelWas {
	c := &v.s.Live.Plain[i]
	return &api.ChannelWas{Name: c.Name, Number: c.Number, Logo: c.LogoID, Plate: v.plate(c.LogoID)}
}

func editOf(x store.ChannelEdit) *api.ChannelEdit {
	out := &api.ChannelEdit{Name: x.Name, Number: x.Number, Logo: x.Logo, Shift: int(x.Shift / 60), Locked: x.Locked}
	if strings.HasPrefix(x.Logo, store.OwnLogo) {
		out.Logo = "own"
	}
	return out
}

// Edits lists every channel the house changed.
func (b *Browse) Edits(ctx context.Context, who model.Viewer) (*api.ChannelEdits, error) {
	v, err := b.view(ctx, who)
	if err != nil {
		return nil, err
	}
	all, err := b.st.ChannelEdits(ctx)
	if err != nil {
		return nil, err
	}
	out := &api.ChannelEdits{Channels: []api.EditedChannel{}}
	for _, x := range all {
		i, ok := v.s.ChannelAt(v.s.Resolve(x.Key))
		if !ok {
			out.Channels = append(out.Channels, api.EditedChannel{Card: api.Card{Key: x.Key, Kind: "channel", Title: cmp.Or(x.Name, x.Snap.Title, x.Key), Number: x.Number, Fav: v.p.fav[x.Key]},
				Edit: *editOf(x), Was: api.ChannelWas{Name: cmp.Or(x.Snap.Title, x.Key)}, Gone: true})
			continue
		}
		out.Channels = append(out.Channels, api.EditedChannel{Card: v.channel(i), Edit: *editOf(x), Was: *v.was(i)})
	}
	slices.SortStableFunc(out.Channels, func(a, b api.EditedChannel) int {
		return cmp.Or(btoi(a.Gone)-btoi(b.Gone), cmp.Compare(cmp.Or(a.Card.Number, math.MaxInt), cmp.Or(b.Card.Number, math.MaxInt)), strings.Compare(a.Card.Title, b.Card.Title))
	})
	return out, nil
}

// Listed is the keys of a list of the guide as somebody sees it, and how the channels go by the
// lists, for a change of all of them.
func (b *Browse) Listed(ctx context.Context, who model.Viewer, q GuideAsk) ([]string, error) {
	v, err := b.view(ctx, who)
	if err != nil {
		return nil, err
	}
	a, err := v.ask(ctx, &q)
	if err != nil {
		return nil, err
	}
	keys := make([]string, len(a.list))
	for k, i := range a.list {
		keys[k] = v.s.Live.Channels[i].Key
	}
	return keys, nil
}

// listedBy tells where a channel's listings come from beside the provider.
func (v *view) listedBy(key string) *api.ChannelGuide {
	m, ok := v.s.Match(key)
	if !ok {
		return nil
	}
	out := &api.ChannelGuide{Guide: m.Guide, ID: m.ID, Channel: m.Name, Why: string(m.Why), Shift: m.Shift, Compared: m.Programs, Agree: int(m.Agree*100 + 0.5)}
	_, out.Until = v.s.Guide.Span(key)
	return out
}

// ---- one program ----

// Program is a program's sheet: what it is, what can be done with it, where else
// it airs and whether it is in the library.
func (b *Browse) Program(ctx context.Context, who model.Viewer, key string, start int64) (*api.ProgramDetail, error) {
	v, err := b.view(ctx, who)
	if err != nil {
		return nil, err
	}
	i, ok := v.s.ChannelAt(v.s.Resolve(b.st.Resolve(key)))
	if !ok || v.s.Live.ChannelReach(i) > v.p.reach {
		return nil, gone("That channel")
	}
	c := &v.s.Live.Channels[i]
	if v.shut(i) {
		return nil, shutAt(c.Key)
	}
	var p model.Program
	if c.Type == model.SlotChan {
		for _, x := range v.slotRow(c.Key, start, start+1) {
			p, ok = x, true
		}
	} else {
		p, ok = v.s.Guide.Program(v.s.EPG(i), start)
	}
	if !ok || p.Title == "" {
		return nil, gone("That program")
	}
	if !catalog.Suits(v.p.reach, &p) {
		return &api.ProgramDetail{Channel: v.channel(i), Program: v.veil(p), Actions: []api.Action{}}, nil
	}
	out := &api.ProgramDetail{Channel: v.channel(i), Program: p, Desc: p.Desc, Year: p.Year, Aired: p.Aired, Rating: p.Rating, Actions: v.actions(c, p)}
	out.Saved = v.p.saved[savedKey(c.Key, p.Start)]
	out.Savable = v.savable(i, p)
	if v.im != nil {
		out.Art = v.im.Register(img.Still, p.Art)
	}
	out.Also = v.airings(p.Title, 6, func(j int, q model.Program) bool { return !(j == i && q.Start == p.Start) })
	if t, ok := v.inLibrary(p, c); ok {
		card := v.title(t)
		one := []api.Card{card}
		if err := v.places(ctx, one); err != nil {
			return nil, err
		}
		out.Title = &one[0]
	}
	return out, nil
}

// actions lists what a button can do with a program now, best first.
func (v *view) actions(c *model.Channel, p model.Program) []api.Action {
	out := []api.Action{}
	whole := &api.Target{Key: c.Key, Start: p.Start, Stop: p.Stop}
	back := v.now-p.Start < int64(c.Catchup)*24*3600 || v.onDisk(c.Key, p.Start)
	on, past := p.Start <= v.now && p.Stop > v.now, p.Stop <= v.now
	switch {
	case on:
		out = append(out, api.Action{ID: "watch", Label: "Watch " + c.Name, Target: &api.Target{Key: c.Key}})
		if back && v.now-p.Start > 60 {
			out = append(out, api.Action{ID: "start-over", Label: "Start over", Target: whole})
		}
	case past && back:
		out = append(out, api.Action{ID: "catchup", Label: "Watch from beginning", Target: whole})
	}
	if past {
		return out
	}
	if v.who.Adult {
		kept, parts := v.booked(c.Key, p)
		if kept != nil {
			out = append(out, v.cancels(*kept, p))
		} else {
			out = append(out, api.Action{ID: "record", Label: "Record", Target: whole})
			for _, r := range parts {
				out = append(out, v.cancels(r, p))
			}
		}
		if kept == nil || kept.Series == 0 {
			out = append(out, api.Action{ID: "record-series", Label: "Record series", Target: whole})
		}
	}
	if p.Start > v.now {
		key := c.Key + "@" + strconv.FormatInt(p.Start, 10)
		reminded := slices.ContainsFunc(v.p.reminders, func(r store.Reminder) bool { return r.Key == key || r.Channel == c.Key && r.Start == p.Start })
		if reminded {
			out = append(out, api.Action{ID: "cancel-remind", Label: "Cancel reminder", Target: &api.Target{Key: key}})
		} else {
			out = append(out, api.Action{ID: "remind", Label: "Remind me", Target: whole})
		}
	}
	return out
}

// booked is what is still to be recorded of a program: the booking that keeps all of it, its own before another, and else
// those that keep a part of it.
func (v *view) booked(channel string, p model.Program) (kept *api.Recording, parts []api.Recording) {
	best := model.CoversPart
	for _, r := range v.b.house.Recordings(v.who) {
		if r.Channel != channel || !open(r) {
			continue
		}
		switch cover := model.Covers(r.Start, r.Stop, p.Start, p.Stop, madeOf(r, p.Title), strings.EqualFold(r.Card.Title, p.Title)); {
		case cover == model.CoversPart:
			parts = append(parts, r)
		case cover > best:
			kept, best = &r, cover
		}
	}
	return kept, parts
}

// madeOf: the recording was asked for as a program of this name, not for hours somebody chose and called so.
func madeOf(r api.Recording, title string) bool {
	return r.OfProgram && strings.EqualFold(r.Card.Title, title)
}

// cancels is the button that takes a booking away. It names what goes, where that is not this program's own recording.
func (v *view) cancels(r api.Recording, p model.Program) api.Action {
	a := api.Action{ID: "cancel-record", Label: "Cancel recording", Target: &api.Target{Key: r.Card.Key}}
	running := r.State == "recording"
	if running {
		a.Label = "Stop recording"
	}
	if r.Card.Lock == api.LockShut || model.Covers(r.Start, r.Stop, p.Start, p.Stop, madeOf(r, p.Title), strings.EqualFold(r.Card.Title, p.Title)) == model.CoversOwn {
		return a
	}
	a.Label, a.Note = "Cancel “"+r.Card.Title+"”", v.hours(r.Start, cmp.Or(r.Until, r.Stop))
	if running {
		a.Label = "Stop and delete “" + r.Card.Title + "”"
	}
	return a
}

// hours is "8:00 to 9:30 PM" by this person's clock, the half of the day said once where it is the same.
func (v *view) hours(from, to int64) string {
	layout := "3:04 PM"
	if v.p.prefs.Clock24 {
		layout = "15:04"
	}
	a, b := time.Unix(from, 0).In(v.zone()).Format(layout), time.Unix(to, 0).In(v.zone()).Format(layout)
	if !v.p.prefs.Clock24 && a[len(a)-2:] == b[len(b)-2:] {
		a = a[:len(a)-3]
	}
	return a + " to " + b
}

// airingsRead is how many airings of a title are looked at: a network's film is on two
// hundred stations at once, and behind them somewhere on a channel people here have.
const airingsRead = 1500

// airings lists where a title is on or comes up, the household's everyday channels
// before the rest, one airing per channel. Other cities' stations are left out: each
// network has the same on all of them.
func (v *view) airings(title string, limit int, want func(channel int, p model.Program) bool) []api.Card {
	type hit struct {
		i    int
		p    model.Program
		rank int
	}
	var hits []hit
	used := map[int32]bool{}
	for _, a := range v.s.Guide.Airings(title, v.now, airingsRead) {
		for _, i := range v.s.Following(a.ID) {
			c := &v.s.Live.Channels[i]
			if used[i] || v.s.Live.ChannelReach(int(i)) > v.p.reach || v.shut(int(i)) || v.p.hides(c) || !catalog.Suits(v.p.reach, &a.Program) || !want(int(i), a.Program) {
				continue
			}
			used[i] = true
			if c.Type == model.Local && !v.p.fav[c.Key] && text.Fold(c.Market) != text.Fold(v.s.Settings.Market) {
				continue
			}
			rank := v.near(c)
			if v.strange(c) && !v.p.own[c.Key] {
				rank += 3 // behind all that they understand
			}
			hits = append(hits, hit{int(i), a.Program, rank})
		}
	}
	slices.SortStableFunc(hits, func(a, b hit) int { return cmp.Or(a.rank-b.rank, cmp.Compare(a.p.Start, b.p.Start)) })
	hits = hits[:min(len(hits), limit)]
	slices.SortStableFunc(hits, func(a, b hit) int { return cmp.Compare(a.p.Start, b.p.Start) })
	out := make([]api.Card, 0, len(hits))
	for _, h := range hits {
		out = append(out, v.program(h.i, h.p))
	}
	return out
}

// ---- numbers ----

const tuneShown = 8

// Tune answers digits typed on a remote: the channel with that number, then
// stations people know by it ("7" is WSVN 7), then what the digits may still become.
func (b *Browse) Tune(ctx context.Context, who model.Viewer, digits string) ([]api.Card, error) {
	v, err := b.view(ctx, who)
	if err != nil {
		return nil, err
	}
	n, err := strconv.Atoi(digits)
	if err != nil || n <= 0 || len(digits) > 5 {
		return nil, bad("Enter a channel number.")
	}
	var found []int32
	add := func(i int32) {
		if len(found) < tuneShown && !slices.Contains(found, i) && v.s.Live.ChannelReach(int(i)) <= min(v.p.reach, catalog.Family) {
			found = append(found, i)
		}
	}
	if i, ok := v.s.Numbered(n); ok {
		add(int32(i))
	}
	mine, _ := v.scope("mine")
	for _, i := range mine {
		if c := &v.s.Live.Channels[i]; c.Type == model.Local && slices.Contains(strings.FieldsFunc(c.Name, func(r rune) bool { return r == ' ' || r == '/' }), strconv.Itoa(n)) {
			add(i)
		}
	}
	for _, i := range mine {
		if strings.HasPrefix(strconv.Itoa(v.s.Live.Channels[i].Number), strconv.Itoa(n)) {
			add(i)
		}
	}
	out := make([]api.Card, 0, len(found))
	for _, i := range found {
		out = append(out, v.channel(int(i)))
	}
	return out, nil
}
