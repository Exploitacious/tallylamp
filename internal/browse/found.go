package browse

// What the search adds beside its shelves: every hit of one kind, a page at a time, and the group of what
// has been on and can still be played.

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/catalog"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/search"
	"github.com/Exploitacious/tallylamp/internal/text"
)

const (
	pastGroup = "past"
	// recordingsShown is how many recordings lead the group of what has been on.
	recordingsShown = 6
	pageSize        = 60
	mostPage        = 200
)

// pageKinds are the groups that can be asked for in full.
var pageKinds = map[string]search.Kind{"channels": search.Channel, "films": search.Film, "shows": search.Show}

// SearchPage is every channel, film or show that matches, in the order of the search, a page at a time.
func (b *Browse) SearchPage(ctx context.Context, who model.Viewer, q string, all bool, kind string, offset, limit int) (*api.Results, error) {
	want, ok := pageKinds[kind]
	switch {
	case !ok:
		return nil, bad("Show all works only for channels, movies and shows.")
	case offset < 0 || limit < 0:
		return nil, bad("Paging numbers start at 0.")
	}
	if limit == 0 {
		limit = pageSize
	}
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
		return nil, bad("That search is too long. Try fewer words.")
	}
	o := v.searchOptions(all, v.holds())
	o.Every = &want
	r := v.s.Index().Query(q, o)
	out.Fixed, out.Hidden = r.Fixed, r.Hidden
	if v.p.reach != catalog.Everyone {
		out.Hidden = 0
	}
	var hits []search.Hit
	for g := range r.Groups {
		hits = v.settle(r.Groups[g].Hits, all)
	}
	group := api.ResultGroup{ID: kind, Title: groupNames[kind], Cards: []api.Card{}, Total: len(hits)}
	for _, h := range hits[min(offset, len(hits)):min(offset+min(limit, mostPage), len(hits))] {
		if c, ok := v.hit(ctx, &h, kind); ok {
			group.Cards = append(group.Cards, c)
		}
	}
	if err := v.places(ctx, group.Cards); err != nil {
		return nil, err
	}
	out.Groups = append(out.Groups, group)
	out.Took = time.Since(began).Microseconds()
	return out, nil
}

// recorded puts the recordings whose names fit the question in front of what has been on, and takes out the
// airings they hold. A recording of a locked channel has no name here, so none is found by it.
func (v *view) recorded(out *api.Results, q string) {
	words := strings.Fields(text.Fold(q))
	words = slices.DeleteFunc(words, func(w string) bool { return text.Article(w) })
	if len(words) == 0 {
		return
	}
	var cards []api.Card
	var held []api.Recording
	for _, r := range v.kept() {
		if r.Card.Lock == api.LockShut || len(cards) == recordingsShown {
			continue
		}
		name := strings.Fields(text.Fold(r.Card.Title + " " + r.Card.Sub))
		if !slices.ContainsFunc(words, func(w string) bool {
			return !slices.ContainsFunc(name, func(n string) bool { return strings.HasPrefix(n, w) })
		}) {
			cards, held = append(cards, v.recording(r)), append(held, r)
		}
	}
	if len(cards) == 0 {
		return
	}
	at := slices.IndexFunc(out.Groups, func(g api.ResultGroup) bool { return g.ID == pastGroup })
	if at < 0 {
		// In front of what is still to come: these play now.
		if at = slices.IndexFunc(out.Groups, func(g api.ResultGroup) bool { return g.ID == "upcoming" }); at < 0 {
			at = len(out.Groups)
		}
		out.Groups = slices.Insert(out.Groups, at, api.ResultGroup{ID: pastGroup, Title: groupNames[pastGroup]})
	}
	g := &out.Groups[at]
	for _, c := range g.Cards {
		if !slices.ContainsFunc(held, func(r api.Recording) bool {
			return v.s.Resolve(r.Channel) == c.Key &&
				model.Keeps(r.Start, r.Stop, c.Starts, c.Ends, madeOf(r, c.Title), strings.EqualFold(r.Card.Title, c.Title))
		}) {
			cards = append(cards, c)
		}
	}
	g.Cards = cards[:min(len(cards), searchShown)]
	g.Total = len(g.Cards)
	if out.Top == nil {
		top := g.Cards[0]
		out.Top = &top
	}
}
