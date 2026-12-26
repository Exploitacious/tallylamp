package browse

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// near orders channels by how much they are this person's own: favorites, then the everyday ones of the
// house, then the rest.
func (v *view) near(c *model.Channel) int {
	switch {
	case v.p.fav[c.Key]:
		return 0
	case c.Type == model.Local && text.Fold(c.Market) == text.Fold(v.s.Settings.Market), c.Type == model.Linear && slices.Contains(v.s.Settings.Countries, c.Country):
		return 1
	}
	return 2
}

// Airs is a show on one channel, with its listings since yesterday, soonest first.
type Airs struct {
	Title    string // as the guide writes it
	Channel  api.Card
	Programs []model.Program
}

// Airing finds shows in the guide by a name or a part of one, on the channels this person has. sameShow
// tells which titles are one show.
func (b *Browse) Airing(ctx context.Context, who model.Viewer, name string, limit int, sameShow func(a, b string) bool) ([]Airs, error) {
	v, err := b.view(ctx, who)
	if err != nil {
		return nil, err
	}
	want := text.Glue(text.Fold(name))
	type found struct {
		Airs
		rank, near int
	}
	at := map[int32][]*found{}
	var all []*found
	v.s.Guide.Find(name, v.at.Add(-26*time.Hour).Unix(), func(id string, p model.Program) {
		for _, i := range v.s.Following(id) {
			c := &v.s.Live.Channels[i]
			if v.s.Live.ChannelReach(int(i)) > v.p.reach || v.shut(int(i)) || v.p.hides(c) || v.forAdults(c.Key) ||
				c.Type == model.Local && !v.p.fav[c.Key] && text.Fold(c.Market) != text.Fold(v.s.Settings.Market) {
				continue
			}
			k := slices.IndexFunc(at[i], func(f *found) bool { return f.Title == p.Title || sameShow(f.Title, p.Title) })
			if k < 0 {
				f := &found{Airs: Airs{Title: p.Title, Channel: v.channel(int(i))}, near: v.near(c), rank: 2}
				switch have := text.Glue(strings.TrimPrefix(text.Fold(p.Title), "the ")); {
				case have == want || sameShow(p.Title, name):
					f.rank = 0
				case strings.HasPrefix(have, want):
					f.rank = 1
				}
				at[i], all, k = append(at[i], f), append(all, f), len(at[i])
			}
			at[i][k].Programs = append(at[i][k].Programs, p)
		}
	})
	slices.SortFunc(all, func(a, b *found) int {
		return cmp.Or(a.rank-b.rank, a.near-b.near, len(b.Programs)-len(a.Programs), strings.Compare(a.Title, b.Title), strings.Compare(a.Channel.Key, b.Channel.Key))
	})
	out := make([]Airs, 0, min(len(all), limit))
	for _, f := range all[:min(len(all), limit)] {
		slices.SortFunc(f.Programs, func(a, b model.Program) int { return cmp.Compare(a.Start, b.Start) })
		out = append(out, f.Airs)
	}
	return out, nil
}
