package search_test

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/curate/curatetest"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/search"
)

func title(kind model.TitleKind, key, name string, year int, langs string, more ...string) model.Title {
	t := model.Title{Key: key, Kind: kind, Name: name, Year: year, Langs: strings.Fields(langs)}
	for _, m := range more {
		switch what, v, _ := strings.Cut(m, ":"); what {
		case "aka":
			t.Aliases = append(t.Aliases, v)
		case "cast":
			t.Cast = append(t.Cast, v)
		case "4k":
			t.UHD = true
		}
	}
	return t
}

// small is a catalog with every kind of thing in it; titles stand best known first.
func small() *search.Index {
	ch := func(key, name, country string, kind model.ChannelType, number, popular int, aliases ...string) model.Channel {
		return model.Channel{Key: key, Name: name, Country: country, Type: kind, Number: number, Popular: popular, Aliases: aliases,
			Variants: []model.Variant{{Source: "live:1", RawName: strings.ToUpper(country + " - " + name + " UHD+")}}}
	}
	keeps := func(days int, c model.Channel) model.Channel { c.Catchup = days; return c }
	at := func(h int) int64 { return now.Add(time.Duration(h) * time.Hour).Unix() }
	return search.Build(search.Catalog{
		Channels: []model.Channel{
			ch("c:us:cnn", "CNN", "US", model.Linear, 14, 98),
			ch("c:us:espn", "ESPN", "US", model.Linear, 20, 96),
			ch("c:us:espn2", "ESPN2", "US", model.Linear, 21, 90),
			keeps(2, ch("c:us:tcm", "TCM", "US", model.Linear, 30, 70, "Turner Classic Movies")),
			ch("c:us:tru-tv", "truTV", "US", model.Linear, 31, 60),
			ch("c:us:kzqa", "NBC 8 Portland", "US", model.Local, 2, 97),
			ch("c:pl:port", "Port TV", "PL", model.Linear, 900, 20),
			ch("c:us:espn-plus-136", "ESPN+ 136", "US", model.SlotChan, 0, 0),
		},
		Events: []model.Event{
			{Key: "e:1:devils-rangers", Title: "Devils at Rangers", League: "NHL", Sport: "hockey", Home: &model.Side{Name: "New York Rangers"}, Away: &model.Side{Name: "New Jersey Devils"}, Start: now.Add(-time.Hour), Stop: now.Add(time.Hour)},
			{Key: "e:0:old", Title: "Rangers at Owls", Start: now.Add(-300 * time.Hour), Stop: now.Add(-297 * time.Hour), Stale: true},
		},
		Titles: []model.Title{
			title(model.Film, "m:dune-2021", "Dune", 2021, "en fr", "4k", "cast:Nora Marlow", "aka:Diuna"),
			title(model.Film, "m:spider-man-2002", "Spider-Man", 2002, "en"),
			title(model.Film, "m:the-quiet-harbor-1972", "The Quiet Harbor", 1972, "en it", "aka:Il porto silenzioso"),
			title(model.Film, "m:dune-1984", "Dune", 1984, "en"),
			title(model.Film, "m:harbor-lights-2019", "Harbor Lights", 2019, "en", "4k", "cast:Nora Marlow"),
			title(model.Film, "m:la-la-harbor-2016", "La La Harbor", 2016, "en"),
			title(model.Film, "m:rocky-road-ii-1979", "Rocky Road II", 1979, "en"),
			title(model.Film, "m:the-duel-1999", "The Duel", 1999, "en"),
			title(model.Film, "m:port-de-nuit-2011", "Port de nuit", 2011, "fr"),
			title(model.Show, "s:lord-of-the-lanterns-2001", "The Lord of the Lanterns: Return", 2001, "en"),
			title(model.Show, "s:severance-2022", "Severance", 2022, "en"),
			title(model.Show, "s:conan-obrien-1993", "Late Night with Conan O'Brien", 1993, "en"),
			title(model.Show, "s:harbor-patrol-smu", "Harbor Patrol: Special Mooring Unit", 1999, "en"),
			title(model.Show, "s:swat-2017", "S.W.A.T.", 2017, "en"),
			title(model.Show, "s:tele-2020", "Téléphone Été", 2020, "en"),
		},
		Guide: curatetest.Listings{
			{Channel: "c:us:espn", Start: at(-1), Stop: at(1), Title: "Harbor Tonight"},
			{Channel: "c:us:cnn", Start: at(3), Stop: at(4), Title: "Harbor Tonight"},
			{Channel: "c:us:cnn", Start: at(-5), Stop: at(-4), Title: "Yesterday's Harvest"},
			{Channel: "c:us:tcm", Start: at(-5), Stop: at(-4), Title: "Copper Kettle"},
			{Channel: "c:us:cnn", Start: at(0), Stop: at(4), Title: "US - CNN UHD+"}, // an engine's filler
			{Channel: "c:pl:port", Start: at(-1), Stop: at(1), Title: "Portowe Wieczory"},
		},
		Languages: []string{"en"}, Countries: []string{"US"}, Market: "Portland OR",
	})
}

func TestTop(t *testing.T) {
	x := small()
	for q, want := range map[string]string{
		"cnn": "c:us:cnn", "CNN": "c:us:cnn", "14": "c:us:cnn",
		"espn2": "c:us:espn2", "espn 2": "c:us:espn2", "espn": "c:us:espn",
		"tru tv": "c:us:tru-tv", "trutv": "c:us:tru-tv", "turner classic": "c:us:tcm",
		"nbc portland": "c:us:kzqa", "espn+ 136": "c:us:espn-plus-136", "espn 136": "c:us:espn-plus-136",
		"spiderman": "m:spider-man-2002", "spider man": "m:spider-man-2002", "spider-man": "m:spider-man-2002", "spidrman": "m:spider-man-2002",
		"dune": "m:dune-2021", "dune 1984": "m:dune-1984", "1984 dune": "m:dune-1984", "dune 4k": "m:dune-2021", "diuna": "m:dune-2021", "dune movie": "m:dune-2021",
		"quiet harbor": "m:the-quiet-harbor-1972", "the quiet harbor": "m:the-quiet-harbor-1972", "harbor quiet": "m:the-quiet-harbor-1972", "har qui": "m:the-quiet-harbor-1972",
		"porto silenzioso": "m:the-quiet-harbor-1972", "la la": "m:la-la-harbor-2016", "rocky road 2": "m:rocky-road-ii-1979",
		"harbor patrol smu": "s:harbor-patrol-smu", "smu": "s:harbor-patrol-smu",
		"lotl": "s:lord-of-the-lanterns-2001", "severence": "s:severance-2022", "sevrance": "s:severance-2022", "sevearnce": "s:severance-2022",
		"obrien": "s:conan-obrien-1993", "o'brien": "s:conan-obrien-1993", "swat": "s:swat-2017", "telephone ete": "s:tele-2020",
		"rangers": "e:1:devils-rangers", "new jersey devils": "e:1:devils-rangers", "rangers devils": "e:1:devils-rangers", "rangers hockey": "e:1:devils-rangers",
		"harbor tonight": "c:us:espn", "teh quiet harbor": "m:the-quiet-harbor-1972", "quiet hrbor": "m:the-quiet-harbor-1972",
	} {
		r := x.Query(q, search.Options{Now: now})
		got := "nothing"
		if r.Top != nil {
			got = r.Top.Key
		}
		if got != want {
			t.Errorf("%q leads to %s, want %s", q, got, want)
		}
	}
	for _, q := range []string{"", "   ", "!!!", "xqzvwk", "harbor xqzvwk", strings.Repeat("a", 500), strings.Repeat("harbor ", 200), "\xff\xfe", "дюна"} {
		if r := x.Query(q, search.Options{Now: now}); r.Top != nil && !strings.HasPrefix(q, "harbor harbor") {
			t.Errorf("%q found %+v", q, r.Top)
		}
	}
}

func group(r search.Results, id string) []search.Hit {
	for _, g := range r.Groups {
		if g.ID == id {
			return g.Hits
		}
	}
	return nil
}

func TestProgramsOnNowAndLater(t *testing.T) {
	r := small().Query("harbor tonight", search.Options{Now: now})
	on, next := group(r, "on-now"), group(r, "upcoming")
	if len(on) != 1 || on[0].Channel != "c:us:espn" || on[0].Title != "Harbor Tonight" || on[0].Stop != now.Add(time.Hour).Unix() {
		t.Errorf("on now: %+v", on)
	}
	if len(next) != 1 || next[0].Channel != "c:us:cnn" {
		t.Errorf("upcoming: %+v", next)
	}
	if r := small().Query("harvest", search.Options{Now: now}); len(r.Groups) != 0 {
		t.Errorf("a program that is over: %+v", r.Groups)
	}
	// What is over is an answer as long as its channel can still play it.
	r = small().Query("copper kettle", search.Options{Now: now})
	if was := group(r, "past"); len(r.Groups) != 1 || len(was) != 1 || was[0].Channel != "c:us:tcm" || was[0].Start != now.Add(-5*time.Hour).Unix() {
		t.Errorf("in the archive: %+v", r.Groups)
	}
	if r := small().Query("copper kettle", search.Options{Now: now.Add(48 * time.Hour)}); len(r.Groups) != 0 {
		t.Errorf("two days later the channel has let go of it: %+v", r.Groups)
	}
	if r := small().Query("harbor tonight", search.Options{Now: now.Add(3 * time.Hour)}); len(group(r, "on-now")) != 1 || group(r, "on-now")[0].Channel != "c:us:cnn" {
		t.Errorf("three hours on: %+v", r.Groups)
	}
}

func TestHeldBack(t *testing.T) {
	x := small()
	r := x.Query("port", search.Options{Now: now})
	has := func(id, key string) bool {
		return slices.ContainsFunc(group(r, id), func(h search.Hit) bool { return h.Key == key })
	}
	if r.Hidden != 2 || has("films", "m:port-de-nuit-2011") || has("channels", "c:pl:port") || len(group(r, "on-now")) != 0 {
		t.Errorf("hidden %d, %+v", r.Hidden, r.Groups)
	}
	r = x.Query("port", search.Options{Now: now, All: true})
	if r.Hidden != 0 || !has("films", "m:port-de-nuit-2011") || !has("channels", "c:pl:port") || len(group(r, "on-now")) != 1 {
		t.Errorf("asked for everything: hidden %d, %+v", r.Hidden, r.Groups)
	}
	if r = x.Query("port de nuit", search.Options{Now: now, Languages: []string{"fr"}}); r.Top == nil || r.Top.Key != "m:port-de-nuit-2011" {
		t.Errorf("for a French profile: %+v", r.Top)
	}
	if r = x.Query("owls", search.Options{Now: now}); r.Top != nil {
		t.Errorf("a leftover event: %+v", r.Top)
	}
	if r = x.Query("us cnn uhd", search.Options{Now: now, All: true}); r.Top == nil || r.Top.Key != "c:us:cnn" {
		t.Errorf("the provider's own name: %+v", r.Top)
	}
}

// What one person's languages hold back beyond the house's is counted once, however often the
// question is tried again, and a program on such a channel goes with it.
func TestHeldBackForOnePerson(t *testing.T) {
	x := small()
	espn := func(kind search.Kind, at int32) bool {
		return kind == search.Channel && at == 1 || kind == search.Show && at == 10
	}
	for q, hidden := range map[string]int{"severance": 1, "espn": 1, "harbor tonight": 0} {
		for _, all := range []bool{false, true} {
			r := x.Query(q, search.Options{Now: now, Holds: espn, All: all})
			shown := false
			for _, g := range r.Groups {
				for _, h := range g.Hits {
					shown = shown || h.Key == "c:us:espn" || h.Key == "s:severance-2022"
				}
			}
			if shown != all {
				t.Errorf("%q, everything %v: shown %v", q, all, shown)
			}
			if !all && r.Hidden != hidden || all && r.Hidden != 0 {
				t.Errorf("%q, everything %v: %d held back", q, all, r.Hidden)
			}
		}
	}
	// On no other channel at all: then there must be a word of it, and "Show everything" has it.
	both := func(kind search.Kind, at int32) bool { return kind == search.Channel && at <= 1 }
	if r := x.Query("harbor tonight", search.Options{Now: now, Holds: both}); r.Hidden != 1 || len(group(r, "on-now"))+len(group(r, "upcoming")) != 0 {
		t.Errorf("a program that is only on such channels: %d held back, %+v", r.Hidden, r.Groups)
	}
	if h := x.Query("20", search.Options{Now: now, Holds: espn}).Top; h == nil || h.Key != "c:us:espn" {
		t.Errorf("by its number: %+v", h)
	}
}

func TestReasonsAndCorrections(t *testing.T) {
	x := small()
	if h := x.Query("diuna", search.Options{Now: now}).Top; h.Why != search.ByOther || h.Match != "Diuna" {
		t.Errorf("another name: %+v", h)
	}
	if r := x.Query("severence", search.Options{Now: now}); r.Fixed != "severance" {
		t.Errorf("fixed %q", r.Fixed)
	}
	if r := x.Query("teh quiet harbor", search.Options{Now: now}); r.Fixed != "quiet harbor" {
		t.Errorf("fixed %q", r.Fixed)
	}
	if r := x.Query("dune", search.Options{Now: now}); r.Fixed != "" || slices.ContainsFunc(group(r, "films"), func(h search.Hit) bool { return h.Key == "m:the-duel-1999" }) {
		t.Errorf("a good match needs no guesses: %q %+v", r.Fixed, group(r, "films"))
	}
	p := group(x.Query("nora marlow", search.Options{Now: now}), "people")
	if len(p) != 1 || p[0].Title != "Nora Marlow" || !slices.Equal(p[0].Titles, []string{"m:dune-2021", "m:harbor-lights-2019"}) {
		t.Errorf("people %+v", p)
	}
	if f := group(x.Query("4k", search.Options{Now: now}), "films"); len(f) != 2 {
		t.Errorf("4k alone: %+v", f)
	}
}

// T4: nothing a profile may not see comes back, in any group, count or name.
func TestMaskHoldsEverywhere(t *testing.T) {
	x := small()
	m := x.Mask(func(k search.Kind, key string) bool { return key == "m:harbor-lights-2019" || key == "c:us:cnn" }, nil)
	for _, all := range []bool{false, true} {
		for _, q := range []string{"dune", "espn", "14", "20", "harbor", "nora marlow", "rangers", "h", "e", "d", "lotl", "severence", "port", "4k", "spiderman", "harbor tonight"} {
			r := x.Query(q, search.Options{Now: now, Only: m, All: all})
			for _, g := range r.Groups {
				if g.Total != len(g.Hits) {
					t.Errorf("%q: %s counts %d, shows %d", q, g.ID, g.Total, len(g.Hits))
				}
				for _, h := range g.Hits {
					ok := h.Key == "m:harbor-lights-2019" || h.Key == "c:us:cnn" || h.Kind == search.Person && slices.Equal(h.Titles, []string{"m:harbor-lights-2019"})
					if !ok {
						t.Errorf("%q (all %v) shows %+v", q, all, h)
					}
				}
			}
			if r.Hidden != 0 || strings.Contains(r.Fixed, "severance") {
				t.Errorf("%q gives away %d hidden, fixed %q", q, r.Hidden, r.Fixed)
			}
		}
	}
}

func TestConcurrentQueries(t *testing.T) {
	x := small()
	want := fmt.Sprint(x.Query("harbor", search.Options{Now: now}).Groups)
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			for range 200 {
				x.Query("severence", search.Options{Now: now})
				if got := fmt.Sprint(x.Query("harbor", search.Options{Now: now}).Groups); got != want {
					t.Errorf("got %s", got)
					return
				}
			}
		})
	}
	wg.Wait()
}
