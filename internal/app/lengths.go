package app

import (
	"context"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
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

// standIn is what was stated by name in the place of the table of film lengths, for the tests and the demo:
// their films are invented, run a few minutes and share a name with a real one here and there. Nil, for the
// table that comes along, when nothing was stated.
func standIn(stated map[string][2]int) func(model.TitleKind, int, ...string) (int, int) {
	if len(stated) == 0 {
		return nil
	}
	return func(_ model.TitleKind, _ int, names ...string) (least, most int) {
		for _, n := range names {
			if m, ok := stated[strings.ToLower(n)]; ok {
				return m[0], m[1]
			}
		}
		return 0, 0
	}
}
