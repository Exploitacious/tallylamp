package search_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/curate/curatetest"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/search"
)

// Every hit of one kind, for a page that lists them all: more than a shelf holds, in one order, and only
// that kind. A shortcut for short beginnings must not cut it short.
func TestEveryHitOfOneKind(t *testing.T) {
	var titles []model.Title
	var channels []model.Channel
	for i := range 6000 {
		titles = append(titles, title(model.Film, fmt.Sprintf("m:harbor-%d", i), fmt.Sprintf("Harbor %d", i), 2000, "en"))
	}
	for i := range 40 {
		channels = append(channels, model.Channel{Key: fmt.Sprintf("c:us:harbor-%d", i), Name: fmt.Sprintf("Harbor News %d", i), Country: "US", Type: model.Linear, Variants: []model.Variant{{Source: "live:1"}}})
	}
	x := search.Build(search.Catalog{Channels: channels, Titles: titles, Languages: []string{"en"}, Countries: []string{"US"}})
	for q, want := range map[string]int{"harbor": 6000, "h": 6000} {
		kind := search.Film
		r := x.Query(q, search.Options{Now: now, Every: &kind, Limit: 4})
		if len(r.Groups) != 1 || r.Groups[0].ID != "films" || len(r.Groups[0].Hits) != want || r.Groups[0].Total != want {
			t.Fatalf("%q: %d groups, %d of %d", q, len(r.Groups), len(r.Groups[0].Hits), r.Groups[0].Total)
		}
		seen := map[string]bool{}
		for i, h := range r.Groups[0].Hits {
			if seen[h.Key] || i > 0 && h.Score > r.Groups[0].Hits[i-1].Score {
				t.Fatalf("%q: twice or out of order at %d: %+v", q, i, h)
			}
			seen[h.Key] = true
		}
		again := x.Query(q, search.Options{Now: now, Every: &kind, Limit: 4})
		if !slices.EqualFunc(r.Groups[0].Hits, again.Groups[0].Hits, func(a, b search.Hit) bool { return a.Key == b.Key }) {
			t.Errorf("%q: another order the second time, so pages would not fit together", q)
		}
	}
	kind := search.Channel
	if r := x.Query("harbor", search.Options{Now: now, Every: &kind}); len(r.Groups) != 1 || r.Groups[0].ID != "channels" || len(r.Groups[0].Hits) != 40 {
		t.Errorf("channels: %+v", r.Groups)
	}
}

// What has been on is a group of its own, but only for what can still be played: the last time first.
func TestProgramsThatHaveBeenOn(t *testing.T) {
	at := func(h int) int64 { return now.Add(time.Duration(h) * time.Hour).Unix() }
	channel := func(key string) model.Channel {
		return model.Channel{Key: key, Name: key[5:], Country: "US", Type: model.Linear, Variants: []model.Variant{{Source: "live:1"}}}
	}
	x := search.Build(search.Catalog{Channels: []model.Channel{channel("c:us:abc"), channel("c:us:arc")}, Countries: []string{"US"}, Guide: curatetest.Listings{
		{Channel: "c:us:arc", Start: at(-50), Stop: at(-49), Title: "Harbor Report"},
		{Channel: "c:us:arc", Start: at(-26), Stop: at(-25), Title: "Harbor Report"},
		{Channel: "c:us:abc", Start: at(-3), Stop: at(-2), Title: "Harbor Report"},
		{Channel: "c:us:arc", Start: at(5), Stop: at(6), Title: "Harbor Report"},
		{Channel: "c:us:abc", Start: at(-6), Stop: at(-5), Title: "Lantern Hour"},
	}})
	kept := func(channel string, _, _ int64) bool { return channel == "c:us:arc" }
	r := x.Query("harbor", search.Options{Now: now, Replay: kept})
	got := group(r, "past")
	if len(got) != 1 || got[0].Channel != "c:us:arc" || got[0].Start != at(-26) {
		t.Errorf("once a channel, the last time, and only where it is kept: %+v", got)
	}
	if up := group(r, "upcoming"); len(up) != 1 || up[0].Start != at(5) {
		t.Errorf("upcoming stays: %+v", up)
	}
	if got := group(x.Query("lantern", search.Options{Now: now, Replay: kept}), "past"); len(got) != 0 {
		t.Errorf("nothing keeps it: %+v", got)
	}
	if got := group(x.Query("harbor", search.Options{Now: now}), "past"); len(got) != 0 {
		t.Errorf("nobody asked for the past: %+v", got)
	}
}
