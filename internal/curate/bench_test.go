package curate_test

import (
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/curate"
	"github.com/Exploitacious/tallylamp/internal/curate/curatetest"
)

var benchNow = time.Date(2026, 12, 23, 5, 30, 0, 0, time.UTC)

// BenchmarkRunFull is the budget in docs/PERFORMANCE.md: a full catalog in under
// three seconds.
func BenchmarkRunFull(b *testing.B) {
	in := curatetest.Synthetic(1, curatetest.FullLive, curatetest.FullFilms, curatetest.FullSeries, benchNow)
	curate.Run(curate.Input{Now: benchNow}) // the rules are parsed once per process
	b.ReportAllocs()
	for b.Loop() {
		out := curate.Run(in)
		b.ReportMetric(float64(len(out.Titles)), "titles")
		b.ReportMetric(float64(len(out.Channels)), "channels")
	}
}

func BenchmarkRunLive(b *testing.B) {
	in := curatetest.Synthetic(1, curatetest.FullLive, 0, 0, benchNow)
	b.ReportAllocs()
	for b.Loop() {
		curate.Run(in)
	}
}
