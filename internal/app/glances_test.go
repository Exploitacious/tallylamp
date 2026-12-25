package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/catalog"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// home is where the nights are played, a minute or less at a time.
var home = time.FixedZone("home", -5*3600)

// nights plays some of them and returns how many films each looked into. fails says what comes of film n.
func nights(t *testing.T, many, films int, on bool, calm func(time.Time) bool, fails func(n int) error) (each []int, known int) {
	t.Helper()
	at := time.Date(2026, 12, 23, 22, 0, 0, 0, home)
	read, looked := map[model.SourceID]bool{}, 0
	g := &glances{now: func() time.Time { return at }, zone: func() *time.Location { return home }, on: func() bool { return on }, calm: func() bool { return calm(at) },
		next: func(leave func(model.SourceID) bool) (catalog.Doubt, bool) {
			for n := range films { // the best known first, as Catalog.Doubtful has them
				if row := model.SourceID(fmt.Sprint("movie:", n)); !read[row] && !leave(row) {
					return catalog.Doubt{Row: row, Ext: fmt.Sprint(n)}, true
				}
			}
			return catalog.Doubt{}, false
		},
		glance: func(_ context.Context, d catalog.Doubt) error {
			if h := at.Hour(); h < glanceFrom || h >= glanceUntil {
				t.Fatalf("it looks into films at %s", at.Format(time.Kitchen))
			}
			looked++
			n, err := strconv.Atoi(d.Ext)
			if err == nil {
				err = fails(n)
			}
			if err == nil {
				read[d.Row] = true
			}
			return err
		},
		saved: func(glanced) {}, log: slog.New(slog.DiscardHandler)}
	for range many {
		looked = 0
		for end := at.Add(24 * time.Hour); at.Before(end); {
			at = at.Add(g.step(t.Context()))
		}
		each = append(each, looked)
	}
	return each, len(read)
}

func TestGlancesAtNight(t *testing.T) {
	always, fine := func(time.Time) bool { return true }, func(int) error { return nil }
	for _, c := range []struct {
		name        string
		on          bool
		calm        func(at time.Time) bool
		films       int
		fails       func(int) error
		least, most int
	}{
		{"a quiet night", true, always, 1000, fine, glanceMost, glanceMost},
		{"the household does not want it", false, always, 1000, fine, 0, 0},
		{"somebody watches all night", true, func(time.Time) bool { return false }, 1000, fine, 0, 0},
		{"somebody watches until six", true, func(at time.Time) bool { return at.Hour() >= 6 && at.Hour() < 12 }, 1000, fine, 100, 125},
		{"few films", true, always, 7, fine, 7, 7},
		{"the provider is in trouble", true, always, 1000, func(int) error { return model.ErrUnavailable }, glanceTired, glanceTired},
		{"those are gone", true, always, 30, func(int) error { return model.ErrGone }, 30, 30},
	} {
		t.Run(c.name, func(t *testing.T) {
			if each, _ := nights(t, 1, c.films, c.on, c.calm, c.fails); each[0] < c.least || each[0] > c.most {
				t.Errorf("%d films, want %d to %d", each[0], c.least, c.most)
			}
		})
	}
}

// A few films in a hundred can never be read. They must not stand in the way of the others.
func TestGlancesGetPastWhatCannotBeRead(t *testing.T) {
	for name, err := range map[string]error{"not a film": errors.New("no film"), "refused": model.ErrDenied, "gone": model.ErrGone} {
		each, known := nights(t, 6, 1200, true, func(time.Time) bool { return true }, func(n int) error {
			if n%50 == 3 {
				return err
			}
			return nil
		})
		if known != 1200-24 {
			t.Errorf("%s: %d of 1200 are known after nights of %v", name, known, each)
		}
	}
}
