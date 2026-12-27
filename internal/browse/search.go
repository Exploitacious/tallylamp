package browse

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/catalog"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/search"
)

// How many of each kind an answer carries. The rest is a count.
const searchShown = 12

var groupNames = map[string]string{"channels": "Channels", "on-now": "On now", "past": "Earlier", "events": "Games and events", "upcoming": "Coming up", "films": "Movies", "shows": "Shows"}

// Search answers what somebody types.
func (b *Browse) Search(ctx context.Context, who model.Viewer, q string, all bool) (*api.Results, error) {
	return b.search(ctx, who, q, all, false)
}

// search answers a question. named: somebody asks for one thing by its name, and what they could
// not follow is not held back.
func (b *Browse) search(ctx context.Context, who model.Viewer, q string, all, named bool) (*api.Results, error) {
	v, err := b.view(ctx, who)
	if err != nil {
		return nil, err
	}
	began := time.Now()
	out := &api.Results{Query: q, Groups: []api.ResultGroup{}}
	if q = strings.TrimSpace(q); q == "" {
		return out, nil
	}
	if len(q) > 200 {
		return nil, bad("That is a lot to search for. Try a few words.")
	}
	holds := v.holds()
	if named {
		holds = func(search.Kind, int32) bool { return false }
	}
	o := v.searchOptions(all, holds)
	if !named { // somebody asked for by name is what can be watched or waited for
		o.Replay = v.replays
	}
	r := v.s.Index().Query(q, o)
	out.Fixed, out.Hidden = r.Fixed, r.Hidden
	if v.p.reach != catalog.Everyone {
		out.Hidden = 0 // nothing a kid could do about it, and not theirs to know
	}
	var top *search.Hit
	for g := range r.Groups {
		grp := &r.Groups[g]
		var cards []api.Card
		title, total := groupNames[grp.ID], grp.Total
		if grp.ID == "people" {
			title, cards, total = v.people(grp.Hits, holds, all)
		} else {
			grp.Hits = v.settle(grp.Hits, all)
			if len(grp.Hits) > searchShown {
				grp.Hits = grp.Hits[:searchShown]
			}
			for i := range grp.Hits {
				if c, ok := v.hit(ctx, &grp.Hits[i], grp.ID); ok {
					cards = append(cards, c)
				}
			}
		}
		if len(cards) == 0 {
			continue
		}
		if grp.ID == pastGroup {
			total = len(cards) // there are no pages of it, so it promises no more than it has
		}
		out.Groups = append(out.Groups, api.ResultGroup{ID: grp.ID, Title: title, Cards: cards, Total: max(total, len(cards))})
		if len(grp.Hits) > 0 && (top == nil || grp.Hits[0].Score > top.Score) {
			top = &grp.Hits[0]
			card := cards[0]
			out.Top = &card
		}
	}
	if !named {
		v.recorded(out, cmp.Or(r.Fixed, q))
	}
	lists := make([][]api.Card, len(out.Groups))
	for i := range out.Groups {
		lists[i] = out.Groups[i].Cards
	}
	if err := v.places(ctx, lists...); err != nil {
		return nil, err
	}
	if out.Top != nil {
		one := []api.Card{*out.Top}
		if err := v.places(ctx, one); err != nil {
			return nil, err
		}
		out.Top = &one[0]
	}
	out.Took = time.Since(began).Microseconds()
	return out, nil
}

// searchOptions is how this person searches.
func (v *view) searchOptions(all bool, holds func(search.Kind, int32) bool) search.Options {
	return search.Options{Now: v.at, Limit: searchShown + 4, All: all && v.p.reach == catalog.Everyone, Languages: v.p.prefs.Languages, Only: v.s.Mask(v.p.reach, v.who.Shut), Has: v.has, Holds: holds}
}

// has says what a title really has, by its place in the catalog, for somebody who types "hdr".
func (v *view) has(title int32) (uhd, hdr, surround bool) {
	w := &v.s.Titles.Films
	if int(title) >= v.s.Titles.Shows.First {
		w = &v.s.Titles.Shows
	}
	f, i := v.formats(w), int(title)-w.First
	return f.UHD.Has(i), f.HDR.Has(i), f.Surround.Has(i)
}

// holds says what the search holds back for its language, as the lists do: never what is theirs
// already.
func (v *view) holds() func(kind search.Kind, at int32) bool {
	type set struct{ hold, keep catalog.Bits }
	of := func(w *catalog.Wall) set { return set{v.leaves(w), v.p.keptOn(w, v.s)} }
	films, shows := of(&v.s.Titles.Films), of(&v.s.Titles.Shows)
	return func(kind search.Kind, at int32) bool {
		if kind == search.Channel {
			c := &v.s.Live.Channels[at]
			return v.strange(c) && !v.p.own[c.Key]
		}
		x, i := films, int(at)
		if i >= v.s.Titles.Shows.First {
			x, i = shows, i-v.s.Titles.Shows.First
		}
		return x.hold.Has(i) && !x.keep.Has(i)
	}
}

// mineEdge is what a favorite, or something on the watchlist, gains on an equal.
const mineEdge = 60

// settle leaves out the channels a person hid and lifts what is theirs. The rest
// keeps the order of the index.
func (v *view) settle(hits []search.Hit, all bool) []search.Hit {
	out := hits[:0]
	for _, h := range hits {
		if h.Kind == search.Channel || h.Kind == search.Program {
			if c, ok := v.s.Channel(h.Key); ok && !all && v.p.hides(c) && !v.p.fav[c.Key] {
				continue
			}
		}
		if v.p.fav[h.Key] || v.p.listed[h.Key] {
			h.Score += mineEdge
		}
		if i, ok := v.s.EventAt(h.Key); ok && v.follows(&v.s.Live.Events[i]) {
			h.Score += mineEdge
		}
		out = append(out, h)
	}
	slices.SortStableFunc(out, func(a, b search.Hit) int { return b.Score - a.Score })
	return out
}

func (v *view) hit(ctx context.Context, h *search.Hit, group string) (api.Card, bool) {
	if h.Kind != search.Program {
		return v.card(ctx, h.Key)
	}
	i, ok := v.s.ChannelAt(h.Channel)
	if !ok || v.shut(i) {
		return api.Card{}, false
	}
	p := model.Program{Start: h.Start, Stop: h.Stop, Title: h.Title}
	for _, x := range v.s.Guide.Schedule(v.s.EPG(i), h.Start, h.Start+1) {
		p = x
	}
	if !catalog.Suits(v.p.reach, &p) {
		return api.Card{}, false
	}
	c := v.program(i, p)
	if group == pastGroup {
		c.Play = &api.Target{Key: c.Key, Start: p.Start, Stop: p.Stop}
		c.InHouse = v.onDisk(c.Key, p.Start)
	}
	return c, group != "upcoming" || c.On == nil
}

// people answers a name with what they are in: that is what somebody typing it is
// after. The best match counts; others of that name are a search away.
func (v *view) people(hits []search.Hit, holds func(search.Kind, int32) bool, all bool) (string, []api.Card, int) {
	for _, h := range hits {
		var cards []api.Card
		for _, key := range h.Titles {
			if i, ok := v.s.TitleAt(key); ok && v.may(key) && (all || !holds(search.Film, int32(i))) {
				cards = append(cards, v.title(i))
			}
		}
		if len(cards) > 0 {
			return "With " + h.Title, cards, len(cards)
		}
	}
	return "", nil, 0
}

// Called is what somebody most likely means by a name: the best answer of the search.
func (b *Browse) Called(ctx context.Context, who model.Viewer, name string) (key string, ok bool) {
	got, err := b.search(ctx, who, name, false, true)
	if err != nil || got.Top == nil {
		return "", false
	}
	if got.Top.Play != nil && got.Top.Play.Key != "" {
		return got.Top.Play.Key, true
	}
	return got.Top.Key, got.Top.Key != ""
}
