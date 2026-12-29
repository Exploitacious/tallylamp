package browse

import (
	"slices"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// Too few titles for any shelf of their own are still on the page: a page without them says that
// there are none, over a wall that counts them.
func TestTooFewForAShelfAreStillShown(t *testing.T) {
	w := newWorld(t) // it has two shows, and a shelf wants four
	rows, err := w.b.Shelves(ctx, w.sam, model.Show)
	w.ok(err)
	wall, err := w.b.Wall(ctx, w.sam, WallAsk{Kind: model.Show})
	w.ok(err)
	if wall.Total != 2 {
		t.Fatalf("the wall counts %d shows, want 2", wall.Total)
	}
	keys := func(cards []api.Card) (out []string) {
		for _, c := range cards {
			out = append(out, c.Key)
		}
		slices.Sort(out)
		return out
	}
	if len(rows) != 1 || rows[0].ID != "all" || rows[0].Title != "All shows" || rows[0].More != "/shows/all?sort=new" || !slices.Equal(keys(rows[0].Cards), keys(wall.Cards)) {
		t.Errorf("the shelves are %+v, want one with what the wall has", rows)
	}

	// Nothing they can follow: nothing to show, and the page may say so.
	w.prefer(w.sam, func(p *api.Prefs) { p.Languages, p.Follow = []string{"fi"}, "spoken" })
	rows, err = w.b.Shelves(ctx, w.sam, model.Show)
	w.ok(err)
	if len(rows) != 0 {
		t.Errorf("with nothing they can follow the shelves are %+v", rows)
	}
}
