package curate

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

var titleCats = []model.RawCategory{
	{ID: "en", Name: "VOD | EN - LATEST MOVIES"}, {ID: "fr", Name: "VOD | FR - COMÉDIE"}, {ID: "de", Name: "VOD | DE - HORROR & THRILLER"},
	{ID: "top", Name: "VOD | IMDB TOP 500"}, {ID: "te", Name: "VOD | IN | TELUGU"}, {ID: "nf", Name: "VOD | EN - NETFLIX MOVIES 4K"},
	{ID: "alb", Name: "VOD | ALB - ALBANIA"}, {ID: "ar", Name: "VOD | ARABIC"}, {ID: "x", Name: "XXX | ADULTS"}, {ID: "ir", Name: "SERIES | PERSIAN"},
}

// films makes rows from "category > name > poster hash".
func films(rows ...string) Input {
	in := Input{Now: time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC), FilmCategories: titleCats, SeriesCategories: titleCats, Settings: Settings{Languages: []string{"en", "fr"}}}
	for i, r := range rows {
		f := strings.Split(r, " > ")
		x := model.RawFilm{ID: i + 1, Name: f[1], CategoryIDs: []string{f[0]}, Ext: "mkv", Rating: 7}
		if len(f) > 2 {
			x.Icon = "http://engine.test/movies/" + fmt.Sprint(i) + "/image/?kind=movie_image&v=" + f[2]
		}
		in.Films = append(in.Films, x)
	}
	return in
}

func showTitles(ts []model.Title) string {
	ts = slices.Clone(ts)
	slices.SortFunc(ts, func(a, b model.Title) int { return strings.Compare(a.Key, b.Key) })
	var b strings.Builder
	for _, t := range ts {
		fmt.Fprintf(&b, "%s = %s", t.Key, t.Name)
		for _, c := range t.Copies {
			fmt.Fprintf(&b, " | %s %s", c.Lang, strings.Join(c.Tags, "+"))
		}
		if len(t.Aliases) > 0 {
			fmt.Fprintf(&b, " aka %s", strings.Join(t.Aliases, ", "))
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func TestTitles(t *testing.T) {
	for name, c := range map[string]struct {
		rows []string
		want string
	}{
		"copies in household order, bad pictures last": {
			[]string{"alb > ALB - The Quiet Harbor - 1972", "fr > FR - The Quiet Harbor - 1972 [VOSTFR]", "en > EN - The Quiet Harbor - 1972 [HDCAM]", "en > EN - The Quiet Harbor - 1972", "top > 02 - The Quiet Harbor - 1972 [Multi sub]", "en > EN - The Quiet Harbor [MUTLI-SUB] - 1972 [4K]"},
			"m:the-quiet-harbor-1972 = The Quiet Harbor | en 4K+Multi-sub | en Multi-sub | en  | fr French subs | en CAM | sq \n",
		},
		"one poster joins languages": {
			[]string{"en > EN - Earth and Bone - 2020 > aa", "fr > FR - La Terre et l'Os - 2020 > aa", "de > DE - Erde und Knochen - 2020 > aa", "de > DE - Ganz anders - 2020 > bb"},
			"m:earth-and-bone-2020 = Earth and Bone | en  | fr  | de  aka La Terre et l'Os, Erde und Knochen\nm:ganz-anders-2020 = Ganz anders | de \n",
		},
		"a poster used for everything joins nothing": {
			[]string{"en > EN - Harbor Lights 2026 - Opening > cc", "en > EN - Harbor Lights 2026 - Finale > cc", "fr > FR - Finale du port > cc", "en > EN - Night One Part 1 > dd", "en > EN - Night One Part 2 > dd"},
			"m:finale-du-port = Finale du port | fr \nm:harbor-lights-2026-finale = Harbor Lights 2026 - Finale | en \nm:harbor-lights-2026-opening = Harbor Lights 2026 - Opening | en \nm:night-one-part-1 = Night One Part 1 | en \nm:night-one-part-2 = Night One Part 2 | en \n",
		},
		"years keep works apart, unless the name is long and the year one off": {
			[]string{"en > EN - Prowl - 2019", "en > EN - Prowl - 2020", "en > EN - The Sailor Who Knew Nothing - 2015", "fr > FR - The Sailor Who Knew Nothing - 2016", "en > EN - The Lantern - 1978", "en > EN - The Lantern - 2018 > ee", "fr > FR - The Lantern > ee"},
			"m:prowl-2019 = Prowl | en \nm:prowl-2020 = Prowl | en \nm:the-lantern-1978 = The Lantern | en \nm:the-lantern-2018 = The Lantern | en  | fr \nm:the-sailor-who-knew-nothing-2015 = The Sailor Who Knew Nothing | en  | fr \n",
		},
		"what comes round every year is not one work": {
			[]string{"en > EN - Harbor Grand Slam Night 2018 - 2018", "en > EN - Harbor Grand Slam Night 2019 - 2019", "en > EN - WWE Harbor Rumble - 2020", "en > EN - WWE Harbor Rumble - 2021"},
			"m:harbor-grand-slam-night-2018 = Harbor Grand Slam Night | en \nm:harbor-grand-slam-night-2019 = Harbor Grand Slam Night | en \nm:wwe-harbor-rumble-2020 = WWE Harbor Rumble | en \nm:wwe-harbor-rumble-2021 = WWE Harbor Rumble | en \n",
		},
		"names keep their own numbers": {
			[]string{"en > EN - Runner 2049 - 2017", "en > EN - 1917 - 2019", "en > EN - 2012 (2009)", "en > EN - Rocky Road II - 1979", "fr > FR - Rocky Road 2 - 1979", "top > 41 - 127 Steps - 2010"},
			"m:127-steps-2010 = 127 Steps | en \nm:1917-2019 = 1917 | en \nm:2012-2009 = 2012 | en \nm:rocky-road-ii-1979 = Rocky Road II | en  | fr  aka Rocky Road 2\nm:runner-2049-2017 = Runner 2049 | en \n",
		},
		"part two is two": {
			[]string{"en > EN - The Lantern: Part II - 1974", "en > EN - The Lantern 2 - 1974", "fr > FR - The Lantern Part Two - 1974", "en > EN - The Best Part of Me - 1974", "en > EN - The Lantern Part 2 - 1999"},
			"m:the-best-part-of-me-1974 = The Best Part of Me | en \nm:the-lantern-2-1974 = The Lantern 2 | en  | en  | fr  aka The Lantern: Part II, The Lantern Part Two\nm:the-lantern-part-2-1999 = The Lantern Part 2 | en \n",
		},
		"codes and marks as they really come": {
			[]string{"te > IN - TELUGU -Lantern Raja - 2025 [HDTS]", "en > EN -The Baker", "fr > FR| Le Boulanger 2", "en > It: The Return - 2019", "en > X-Ray Men - 2000", "ar > EAR - 72 HOURS [Part 2] - 2026", "de > Harbor.Night.Returns"},
			"m:72-hours-part-2-2026 = 72 Hours Part 2 | ar \nm:harbor-night-returns = Harbor Night Returns | de \nm:it-the-return-2019 = It: The Return | en \nm:lantern-raja-2025 = Lantern Raja | te CAM\nm:le-boulanger-2 = Le Boulanger 2 | fr \nm:the-baker = The Baker | en \nm:x-ray-men-2000 = X-Ray Men | en \n",
		},
		"two scripts": {
			[]string{"ir > IR - Malak - ملک"},
			"m:malak = Malak | fa  aka ملک\n",
		},
	} {
		in := films(c.rows...)
		out := Run(in)
		if got := showTitles(out.Titles); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", name, got, c.want)
		}
		for _, f := range in.Films {
			if key := out.Rows[model.SourceID(fmt.Sprint("movie:", f.ID))]; !slices.ContainsFunc(out.Titles, func(t model.Title) bool { return t.Key == key }) {
				t.Errorf("%s: %q leads to %q, which is no title", name, f.Name, key)
			}
		}
	}
}

// "1917 - 2019" is a film of 2019 whatever the engine made of it.
func TestAYearInTheNameIsNotTheYear(t *testing.T) {
	in := films("en > EN - 1917 - 2019", "en > EN - 2001: A Lantern Odyssey [MULTI-SUB] - 1968", "en > EN - Runner 2049 - 2017", "en > EN - The Lantern (1978)")
	for i, y := range []int{1917, 2001, 2017, 1978} {
		in.Films[i].Year = y
	}
	want := map[string]bool{"m:1917-2019": true, "m:2001-a-lantern-odyssey-1968": true, "m:runner-2049-2017": true, "m:the-lantern-1978": true}
	for _, x := range Run(in).Titles {
		if !want[x.Key] {
			t.Errorf("%s %q", x.Key, x.Name)
		}
	}
}

func TestOneTenAmongSevensIsNoTen(t *testing.T) {
	in := films("en > EN - The Lantern - 1978 [MULTI-SUB]", "en > EN - The Lantern - 1978", "fr > FR - The Lantern - 1978", "de > DE - The Lantern - 1978")
	for i, r := range []float32{10, 7.1, 6.9, 0} {
		in.Films[i].Rating = r
	}
	if got := Run(in).Titles[0].Rating; got != 7.1 {
		t.Errorf("rating %v", got)
	}
}

func TestShelves(t *testing.T) {
	out := Run(films("nf > EN - Harbor Night - 2024", "top > 02 - Second Best - 1972", "top > 01 - The Best - 1994", "x > EN - Nothing for Children - 2020", "de > DE - Dunkler Hafen - 2011", "en > EN - Adult Swim: The Harbor - 2019"))
	by := map[string]model.Title{}
	for _, x := range out.Titles {
		by[x.Name] = x
	}
	if x := by["Harbor Night"]; !x.UHD || !slices.Equal(x.Collections, []string{"Netflix"}) {
		t.Errorf("4K Netflix category: %+v", x)
	}
	if !by["Nothing for Children"].Adult || by["Adult Swim: The Harbor"].Adult {
		t.Error("adult marks")
	}
	if g := by["Dunkler Hafen"].Genres; !slices.Equal(g, []string{"Horror", "Thriller"}) {
		t.Errorf("genres %v", g)
	}
	i := slices.IndexFunc(out.Collections, func(c Collection) bool { return c.Name == "IMDb Top 500" })
	if i < 0 || !slices.Equal(out.Collections[i].Titles, []string{"m:the-best-1994", "m:second-best-1972"}) {
		t.Errorf("ranked shelf %+v", out.Collections)
	}
}

// A list that numbers its films says so in its rows, not in its name; one film that
// begins with a number does not make a list.
func TestNumberedCategory(t *testing.T) {
	rows := []string{"en > EN - 300 - The Long Harbor - 2014", "en > EN - Quiet Water - 2011"}
	for i := range 12 {
		rows = append(rows, fmt.Sprintf("en-hits > %d- Lucky Number %c - 1994", i+60, 'A'+i))
	}
	in := films(rows...)
	in.FilmCategories = append(slices.Clone(titleCats), model.RawCategory{ID: "en-hits", Name: "VOD | EN - THE BEST"})
	names := []string{}
	for _, x := range Run(in).Titles {
		names = append(names, x.Name)
	}
	if !slices.Contains(names, "Lucky Number A") || slices.ContainsFunc(names, func(n string) bool { return strings.HasPrefix(n, "6") || strings.HasPrefix(n, "7") }) {
		t.Errorf("places left in names: %q", names)
	}
	if !slices.ContainsFunc(names, func(n string) bool { return strings.Contains(n, "300") }) {
		t.Errorf("a number that belongs to a name is gone: %q", names)
	}
}

func TestReadGenres(t *testing.T) {
	for in, want := range map[string]string{
		"Drama, Comédie & Krimi":   "Drama Comedy Crime",
		"ﺩﺭاﻣﺎ  ﺗﺸﻮﻳﻖ ﻭﺇﺛﺎﺭﺓ":      "Drama Thriller",
		"Sci-Fi & Fantasy":         "Sci-Fi Fantasy",
		"خيال علمي وفانتازيا":      "Sci-Fi Fantasy",
		"Επ. Φαντασία - Φαντασίας": "Sci-Fi Fantasy",
		"nm0000123": "",
	} {
		if got := strings.Join(Genres(in), " "); got != want {
			t.Errorf("Genres(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEpisodes(t *testing.T) {
	show := model.Title{Key: "s:harbor-2022", Name: "Harbor", Copies: []model.Copy{{Source: "series:1", Lang: "en"}, {Source: "series:2", Lang: "fr", Tags: []string{"Dubbed"}}, {Source: "series:3"}}}
	got := Episodes(show, map[model.SourceID]model.RawSeriesInfo{
		"series:2": {Episodes: []model.RawEpisode{{ID: 21, Season: 1, Number: 1, Title: "FR - Harbor - S01E01 - Le Phare", Plot: "Un phare."}, {ID: 22, Season: 1, Number: 2, Title: "FR - Harbor - S01E02 - Épisode 2", RuntimeSec: 2700}}},
		"series:1": {Episodes: []model.RawEpisode{
			{ID: 13, Season: 0, Number: 1, Title: "EN - Harbor - S00E01 - Behind the Scenes"},
			{ID: 12, Season: 1, Number: 2, Title: "Harbor S01 E02", Aired: "2022-02-25 00:00:00"},
			{ID: 11, Season: 1, Number: 1, Title: "EN - Harbor - S01E01 - THE LIGHTHOUSE [4K]", Aired: "0000-00-00"},
			{ID: 14, Title: "Harbor - 2x03 - Storm"},
		}},
	})
	var b strings.Builder
	for _, e := range got {
		fmt.Fprintf(&b, "%s %q %q %s %d", e.Key, e.Name, e.Plot, e.Aired, e.RuntimeMin)
		for _, c := range e.Copies {
			fmt.Fprintf(&b, " %s/%s", c.Source, c.Lang)
		}
		b.WriteByte('\n')
	}
	want := `s:harbor-2022/1/1 "The Lighthouse" "Un phare."  0 episode:11/en episode:21/fr
s:harbor-2022/1/2 "" "" 2022-02-25 45 episode:12/en episode:22/fr
s:harbor-2022/2/3 "Storm" ""  0 episode:14/en
s:harbor-2022/0/1 "Behind the Scenes" ""  0 episode:13/en
`
	if b.String() != want {
		t.Errorf("got\n%swant\n%s", b.String(), want)
	}
}

func TestEnrichKeepsTheKey(t *testing.T) {
	old := model.Title{Key: "m:harbor", Name: "Harbor", Genres: []string{"Drama", "Romance"}, Plot: "Old."}
	got := Enrich(old, model.RawFilmInfo{Plot: " New. ", Genre: "Thriller, Krimi", Cast: "Ada Quill, Milo Birch,", ReleaseDate: "1999-01-02", RuntimeSec: 5400, Backdrops: []string{"b"}})
	if got.Key != "m:harbor" || got.Plot != "New." || got.Year != 1999 || got.RuntimeMin != 90 || got.BackdropRef != "b" || !slices.Equal(got.Genres, []string{"Thriller", "Crime"}) || len(got.Cast) != 2 {
		t.Errorf("%+v", got)
	}
	if got := Enrich(old, model.RawSeriesInfo{}); got.Plot != "Old." || len(got.Genres) != 2 {
		t.Errorf("nothing new must change nothing: %+v", got)
	}
}

// A title is named elsewhere by its number only when the rows that carry one agree.
func TestOneNumberOnlyWhenTheyAgree(t *testing.T) {
	for _, c := range []struct {
		rows []string
		want string
	}{
		{[]string{"", "550", "550", ""}, "550"},
		{[]string{"550", "551"}, ""},
		{[]string{"0", "", "null", "tt0137523", "12x"}, ""},
		{[]string{"00042", "42"}, "42"},
		{[]string{"1234567890123"}, ""},
	} {
		if got := OneNumber(c.rows...); got != c.want {
			t.Errorf("%q: %q, want %q", c.rows, got, c.want)
		}
	}
}
