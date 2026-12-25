package taste

import (
	"fmt"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/model"
)

func title(kind model.TitleKind, key string, year int, orig string, genres ...string) *model.Title {
	return &model.Title{Key: key, Name: key, Kind: kind, Year: year, Orig: orig, Genres: genres}
}

// shop is a library with forty titles of each of six kinds, films and shows by turns; every
// second one of them was made in Korea.
func shop() (all []*model.Title, x *Index) {
	for _, g := range []string{"Crime", "Science fiction", "Comedy", "Reality", "Romance", "Western"} {
		for i := range 40 {
			kind, orig := model.Film, "en"
			if i%2 == 1 {
				kind = model.Show
			}
			if i%4 > 1 {
				orig = "ko"
			}
			all = append(all, title(kind, fmt.Sprintf("%s %d", g, i), 2000+i%20, orig, g, "Drama"))
		}
	}
	return all, New(len(all), func(i int) (*model.Title, float32, float32) { return all[i], 7.5, 0.5 })
}

func english(l string) bool { return l == "en" }

func deal(all []*model.Title, p *Profile) []Pick {
	return p.Picks(Ask{N: 20, Want: func(int) bool { return true }, Abroad: func(t *model.Title) bool { return !english(t.Orig) }, Jitter: func(int) float64 { return 0 }})
}

func TestPicks(t *testing.T) {
	all, x := shop()
	liked := []Seed{
		{Title: title(model.Film, "a", 2005, "en", "Crime", "Drama"), Weight: Listed}, {Title: title(model.Film, "b", 2010, "en", "Crime"), Weight: Listed},
		{Title: title(model.Show, "c", 2015, "en", "Science fiction"), Weight: Listed}, {Title: title(model.Film, "d", 2012, "en", "Science fiction", "Drama"), Weight: Finished},
	}
	for _, c := range []struct {
		name  string
		seeds []Seed
		check func(got map[string]int, abroad, shows int, picks []Pick) string
	}{
		{"too little to go by", liked[:2], func(_ map[string]int, _, _ int, picks []Pick) string {
			if len(picks) != 0 {
				return "picks for a stranger"
			}
			return ""
		}},
		{"what they like, both kinds, few from abroad", liked, func(got map[string]int, abroad, shows int, picks []Pick) string {
			if len(picks) != 20 || got["Crime"] < 4 || got["Science fiction"] < 4 || got["Crime"]+got["Science fiction"] < 11 {
				return "not their taste"
			}
			if abroad > 2 || shows < 5 || shows > 15 {
				return "abroad or shows out of measure"
			}
			if got["Comedy"] > 1 || got["Reality"] > 1 || got["Romance"] > 1 || got["Western"] > 1 {
				return "the same surprise twice"
			}
			for _, p := range picks[:calm] {
				if all[p.At].Orig != "en" {
					return "the first cards are from abroad"
				}
			}
			return ""
		}},
		{"a binge is one opinion", append([]Seed{{Title: title(model.Show, "z", 2015, "en", "Reality"), Weight: Watched(model.Show, 80, 0, 3e5, 0)}}, liked...),
			func(got map[string]int, _, _ int, _ []Pick) string {
				if got["Reality"] > perGenre || got["Crime"] < 3 {
					return "reality took over"
				}
				return ""
			}},
		{"what is not for them stays away", append([]Seed{{Title: title(model.Film, "n", 2012, "en", "Crime", "Drama"), Weight: SaidLess}, {Title: title(model.Film, "m", 2008, "en", "Crime"), Weight: SaidLess},
			{Title: title(model.Film, "e", 2012, "en", "Western"), Weight: SaidMore}}, liked...),
			func(got map[string]int, _, _ int, _ []Pick) string {
				if got["Crime"] > 1 || got["Western"] < 3 {
					return "a verdict was not heard"
				}
				return ""
			}},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := x.Profile(c.seeds, english)
			picks := deal(all, p)
			got, abroad, shows := map[string]int{}, 0, 0
			for _, k := range picks {
				got[all[k.At].Genres[0]]++
				if all[k.At].Orig != "en" {
					abroad++
				}
				if all[k.At].Kind == model.Show {
					shows++
				}
			}
			if say := c.check(got, abroad, shows, picks); say != "" {
				t.Errorf("%s: %v, %d from abroad, %d shows, %d cards", say, got, abroad, shows, len(picks))
			}
		})
	}
}

func TestDrawnIsAnotherThing(t *testing.T) {
	drawn, played := title(model.Show, "drawn", 2015, "en", "Animation", "Science fiction"), title(model.Show, "played", 2015, "en", "Comedy", "Science fiction")
	all := []*model.Title{drawn, played, title(model.Film, "x", 2015, "en", "Animation"), title(model.Film, "y", 2015, "en", "Comedy")}
	x := New(len(all), func(i int) (*model.Title, float32, float32) { return all[i], 7, 0.5 })
	seeds := []Seed{{Title: title(model.Film, "a", 2015, "en", "Science fiction"), Weight: 1}}
	p := x.Profile(seeds, english)
	if a, b := p.Rank(drawn, 7, 0.5), p.Rank(played, 7, 0.5); a >= b {
		t.Errorf("a cartoon %v, before a series with actors %v", a, b)
	}
	p = x.Profile(append(seeds, Seed{Title: title(model.Film, "b", 2015, "en", "Animation"), Weight: 1}), english)
	if a, b := p.Rank(drawn, 7, 0.5), p.Rank(played, 7, 0.5); a <= b {
		t.Errorf("for somebody who watches cartoons one has %v, and the other %v", a, b)
	}
}

func TestAbroadFollowsWhatTheyWatch(t *testing.T) {
	_, x := shop()
	var seeds []Seed
	if got := x.Profile(nil, english).Abroad(); got != 0.1 {
		t.Errorf("a stranger gets %v", got)
	}
	for i := range 12 {
		seeds = append(seeds, Seed{Title: title(model.Show, fmt.Sprint("k", i), 2020, "ko", "Romance"), Weight: 1})
	}
	if got := x.Profile(seeds, english).Abroad(); got < 0.55 {
		t.Errorf("somebody who watches nothing else gets %v", got)
	}
	if got := x.Profile(seeds[:1], english).Abroad(); got > 0.5 {
		t.Errorf("one show makes it %v", got)
	}
}

func TestWatched(t *testing.T) {
	for _, c := range []struct {
		name              string
		kind              model.TitleKind
		sat               int
		share, secs, days float64
		least, most       float64
	}{
		{"a film to its end", model.Film, 1, 0.95, 6000, 0, 1, 1},
		{"half a film", model.Film, 1, 0.5, 3300, 0, Halfway, Halfway},
		{"left after five minutes", model.Film, 0, 0.05, 300, 5, -0.25, -0.2},
		{"five minutes just now: they may go on", model.Film, 0, 0.05, 300, 0.1, 0, 0},
		{"pressed by mistake", model.Show, 0, 0, 40, 30, 0, 0},
		{"one episode", model.Show, 1, 0, 2500, 0, 0.75, 0.85},
		{"ten seasons", model.Show, 200, 0, 5e5, 0, showMost, showMost},
		{"a film three months ago", model.Film, 1, 1, 6000, 90, 0.49, 0.51},
		{"a film ten years ago", model.Film, 1, 1, 6000, 3650, 0.25, 0.25},
	} {
		if got := Watched(c.kind, c.sat, c.share, c.secs, c.days); got < c.least || got > c.most {
			t.Errorf("%s: %v, want %v to %v", c.name, got, c.least, c.most)
		}
	}
}
