package app

import (
	"context"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/origin"
	"github.com/Exploitacious/tallylamp/internal/play"
)

var _ play.Timekeeper = Playable{}

// Seconds is how long a copy runs; 0 when nobody knows.
func (p Playable) Seconds(x *model.Copy) int { return p.c.Seconds(x) }

// Cuts is the shortest and the longest length of a film that the table has.
func (p Playable) Cuts(t *model.Title) (least, most int) { return p.c.Cuts(t) }

// AskLengths asks about the copies of a film whose length nobody knows.
func (p Playable) AskLengths(ctx context.Context, t *model.Title, languages []string, wait time.Duration) {
	p.c.AskLengths(ctx, t, languages, wait)
}

// standIn is the table of film lengths with those that were stated in front of it, by name: how the
// tests and the demo say how long an invented film runs. Nil, for the table alone, when none are.
func standIn(stated map[string][2]int) func(model.TitleKind, int, ...string) (int, int) {
	if len(stated) == 0 {
		return nil
	}
	return func(kind model.TitleKind, year int, names ...string) (least, most int) {
		for _, n := range names {
			if m, ok := stated[strings.ToLower(n)]; ok {
				return m[0], m[1]
			}
		}
		return origin.Minutes(kind, year, names...)
	}
}
