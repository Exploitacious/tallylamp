package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/catalog"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// One night after another, a minute or less at a time.
func TestGlancesAtNight(t *testing.T) {
	zone := time.FixedZone("home", -5*3600)
	evening := time.Date(2026, 12, 23, 22, 0, 0, 0, zone)
	for _, c := range []struct {
		name        string
		on          bool
		calm        func(at time.Time) bool
		films       int
		err         error
		least, most int
	}{
		{"a quiet night", true, func(time.Time) bool { return true }, 1000, nil, glanceMost, glanceMost},
		{"the household does not want it", false, func(time.Time) bool { return true }, 1000, nil, 0, 0},
		{"somebody watches all night", true, func(time.Time) bool { return false }, 1000, nil, 0, 0},
		{"somebody watches until six", true, func(at time.Time) bool { return at.Hour() >= 6 && at.Hour() < 12 }, 1000, nil, 100, 125},
		{"few films", true, func(time.Time) bool { return true }, 7, nil, 7, 7},
		{"the provider is in trouble", true, func(time.Time) bool { return true }, 1000, errors.New("500"), glanceTired, glanceTired},
		{"those are gone", true, func(time.Time) bool { return true }, 30, model.ErrGone, 30, 30},
	} {
		t.Run(c.name, func(t *testing.T) {
			at, looked := evening, 0
			g := &glances{now: func() time.Time { return at }, zone: func() *time.Location { return zone }, on: func() bool { return c.on }, calm: func() bool { return c.calm(at) },
				next: func(tried map[model.SourceID]bool) (catalog.Doubt, bool) {
					return catalog.Doubt{Row: model.SourceID(fmt.Sprint("movie:", len(tried)))}, len(tried) < c.films
				},
				glance: func(context.Context, catalog.Doubt) error {
					if h := at.Hour(); h < glanceFrom || h >= glanceUntil {
						t.Fatalf("it looks into films at %s", at.Format(time.Kitchen))
					}
					looked++
					return c.err
				},
				saved: func(string, int) {}, log: slog.New(slog.DiscardHandler)}
			for at.Before(evening.Add(14 * time.Hour)) {
				at = at.Add(g.step(t.Context()))
			}
			if looked < c.least || looked > c.most {
				t.Errorf("%d films, want %d to %d", looked, c.least, c.most)
			}
		})
	}
}
