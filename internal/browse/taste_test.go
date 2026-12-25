package browse

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/catalog/catalogtest"
	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// What a profile saved while it could see more is no reason to give once it sees less (T4).
func TestANarrowedProfileHearsNothingOfWhatItSaved(t *testing.T) {
	w := newWorld(t, func(e *catalogtest.Engine) {
		for i := range 30 {
			e.Movie("VOD | EN - KIDS & FAMILY", fmt.Sprintf("EN - Puppy Town %d - 2026", i+200), 2026, 8, evening)
			e.Movie("VOD | EN - HORROR", fmt.Sprintf("EN - Cellar Door %d - 2026", i+300), 2026, 8, evening)
		}
	})
	w.ok(w.st.CreateProfile(ctx, store.Profile{ID: "theo", Name: "Theo", Kind: store.Kid, Sees: store.SeesFamily, Color: "kids"}))
	theo := model.Viewer{Profile: "theo", Name: "Theo", Screen: "here"}
	for i := range 5 {
		w.ok(w.st.AddWatch(ctx, "theo", fmt.Sprintf("m:cellar-door-%d-2026", 300+i), store.Snap{Title: "Cellar Door"}))
		w.ok(w.st.Judge(ctx, "theo", fmt.Sprintf("m:puppy-town-%d-2026", 200+i), false, store.Snap{Title: "Puppy Town"}))
	}
	before, err := w.b.Taste(ctx, theo)
	w.ok(err)
	if before.From != 10 {
		t.Fatalf("the test shows nothing: it goes by %d titles", before.From)
	}
	p, err := w.st.Profile(ctx, "theo")
	w.ok(err)
	p.Sees = store.SeesKids
	w.ok(w.st.UpdateProfile(ctx, p))
	after, err := w.b.Taste(ctx, theo)
	w.ok(err)
	if after.From != 5 {
		t.Errorf("it still goes by %d titles, 5 of them may be seen", after.From)
	}
	home, err := w.b.Home(ctx, theo)
	w.ok(err)
	for _, r := range home.Rows {
		for _, c := range r.Cards {
			if strings.Contains(r.Title+c.Title+c.Why, "Cellar") {
				t.Errorf("%s: %s, %q", r.Title, c.Title, c.Why)
			}
		}
	}
}

// Whoever points at films they like knows them.
func TestPicksAreNotWhatTheySaid(t *testing.T) {
	w := newWorld(t)
	var said []string
	for i := range 6 {
		key := fmt.Sprintf("m:bridge-of-oslo-%d-2026", 100+i)
		said = append(said, key)
		w.ok(w.st.Judge(ctx, "sam", key, false, store.Snap{Title: "x"}))
	}
	h, err := w.b.Home(ctx, w.sam)
	w.ok(err)
	picked := shelf(h, "picked")
	if picked == nil {
		t.Fatal("no picks")
	}
	for _, c := range picked.Cards {
		if slices.Contains(said, c.Key) || c.Why == "Like "+c.Title {
			t.Errorf("%s, %q", c.Key, c.Why)
		}
	}
}

// A film from Hollywood that is here with a French label only was dubbed.
func TestAFrenchLabelIsNoEnglishFilm(t *testing.T) {
	w := newWorld(t, func(e *catalogtest.Engine) {
		for _, n := range []string{"Titanic - 1997", "Gladiator - 2000", "Heat - 1995", "Fargo - 1996"} {
			e.Movie("VOD | FR - DRAME", "FR - "+n, 0, 8, evening)
		}
	})
	const film = "m:titanic-1997"
	if p, err := w.b.Title(ctx, w.sam, film, copies.Ask{}); err != nil || p.Title.Orig != "en" {
		t.Fatalf("the test shows nothing: %+v %v", p, err)
	}
	held := 0
	wall := func() int {
		p, err := w.b.Wall(ctx, w.sam, WallAsk{Kind: model.Film, Words: "titanic"})
		w.ok(err)
		held = p.Held
		return p.Total
	}
	if n := wall(); n != 0 || held != 1 {
		t.Errorf("the wall of somebody who speaks English has %d, and says that it leaves out %d", n, held)
	}
	w.prefer(w.sam, func(p *api.Prefs) { p.Follow = "all" })
	if n := wall(); n != 1 || held != 0 {
		t.Errorf("who wants everything gets %d and is told of %d", n, held)
	}
	w.prefer(w.sam, func(p *api.Prefs) { p.Follow = "read" })
	// For the French it is nothing from abroad.
	w.prefer(w.sam, func(p *api.Prefs) { p.Languages = []string{"fr"} })
	v, err := w.b.view(ctx, w.sam)
	w.ok(err)
	x, _ := v.s.Title(film)
	if n := wall(); n != 1 || v.abroad(x) || !v.speaks(x) {
		t.Errorf("for the French: %d on the wall, abroad %v", n, v.abroad(x))
	}
}
