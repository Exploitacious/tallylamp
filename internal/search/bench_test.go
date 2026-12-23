package search_test

import (
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/curate"
	"github.com/Exploitacious/tallylamp/internal/curate/curatetest"
	"github.com/Exploitacious/tallylamp/internal/search"
)

var now = time.Date(2026, 12, 23, 5, 30, 0, 0, time.UTC)

// full is a catalog of the real size: 9,300 live rows, 208,000 titles, 140,000
// programs.
var full = sync.OnceValue(func() search.Catalog {
	in := curatetest.Synthetic(1, curatetest.FullLive, curatetest.FullFilms, curatetest.FullSeries, now)
	out := curate.Run(in)
	return search.Catalog{Channels: out.Channels, Events: out.Events, Titles: out.Titles, Guide: curatetest.Guide(1, out.Channels, 140000, now),
		Languages: in.Settings.Languages, Countries: in.Settings.Countries, Market: in.Settings.Market}
})

var fullIndex = sync.OnceValue(func() *search.Index { return search.Build(full()) })

func BenchmarkBuild(b *testing.B) {
	c := full()
	b.ReportAllocs()
	for b.Loop() {
		search.Build(c)
	}
}

// BenchmarkQuery reports the 99th percentile of each kind of question; the budget
// is three milliseconds.
func BenchmarkQuery(b *testing.B) {
	x := fullIndex()
	var one, two []string
	for c := 'a'; c <= 'z'; c++ {
		one = append(one, string(c))
		for d := 'a'; d <= 'z'; d++ {
			two = append(two, string(c)+string(d))
		}
	}
	for _, set := range []struct {
		name string
		q    []string
	}{
		{"one-letter", one},
		{"two-letters", two},
		{"common-words", []string{"the", "harbor", "the harbor", "winter", "a s", "the l", "silver s", "harbor 2021", "of", "part 2"}},
		{"titles", []string{"the quiet harbor", "ada and the frozen", "harbor of paris", "nora marlow", "news tv", "badgers", "4k", "espn 12"}},
		{"typos", []string{"harbr", "quite harobr", "detectve", "lantren", "midnigth marathn", "stragner", "kingdmo riisng", "zzzyzx", "qwertyuiop"}},
	} {
		b.Run(set.name, func(b *testing.B) {
			var took []time.Duration
			for i := 0; b.Loop(); i++ {
				at := time.Now()
				x.Query(set.q[i%len(set.q)], search.Options{Now: now})
				took = append(took, time.Since(at))
			}
			slices.Sort(took)
			b.ReportMetric(float64(took[len(took)*99/100].Microseconds())/1000, "ms-p99")
		})
	}
}
