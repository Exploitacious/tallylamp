package catalog

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/search"
)

// The job that asks about titles gives way to everybody, stays under its count, and leaves
// an engine alone that has trouble.
func TestAskingWhileNobodyWatches(t *testing.T) {
	w := newWorld(t)
	calm := true
	wanted := []string{"m:the-lantern-of-oslo-150-2020", "s:harbor-lights-2020/1/1"}
	restart := func() {
		w.open()
		w.c.cfg.Calm = func() bool { return calm }
		w.c.cfg.Wanted = func(context.Context) ([]string, error) { return wanted, nil }
		w.c.filler.skip = map[string]time.Time{}
		w.all()
	}
	w.set.Details = true
	restart()
	for id := range 200 {
		w.e.Edit(func() {
			w.e.Film[id] = model.RawFilmInfo{Plot: "Someone keeps a light.", Cast: "Ida Quill, Omar Vane", Director: "R. Moss", RuntimeSec: 5400, Genre: "Horror"}
		})
	}
	step := func(n int) (asked int) {
		t.Helper()
		before := w.e.Calls("info")
		for range n {
			w.at = w.at.Add(max(w.c.fillOne(ctx), time.Second))
		}
		return w.e.Calls("info") - before
	}
	state := func(want string) {
		t.Helper()
		if s := w.c.Filling(); s.State != want {
			t.Errorf("%+v, want %s", s, want)
		}
	}

	// It waits until it has been quiet for a while, and first asks about what people keep.
	if n := step(5); n != 0 {
		t.Errorf("asked %d times at once", n)
	}
	for w.e.Calls("info") == 0 {
		step(1)
	}
	if first := <-w.got; first != "m:the-lantern-of-oslo-150-2020" {
		t.Errorf("asked about %s first", first)
	}
	state("working")
	step(1)
	if next := <-w.got; next != "s:harbor-lights-2020" {
		t.Errorf("then about %s", next)
	}
	if s := w.c.Filling(); s.Known != 2 || s.Of < 60 || s.Today != w.e.Calls("info") {
		t.Errorf("progress %+v", s)
	}

	// Somebody watches.
	calm = false
	if n := step(10); n != 0 {
		t.Errorf("asked %d times while somebody watched", n)
	}
	state("waiting")
	calm = true

	// After a restart it goes on, and what is known is not asked for again.
	today := w.c.Filling().Today
	restart()
	w.c.filler.at.Today, w.c.filler.day = today, w.at.Format("2006-01-02")
	step(14)
	for len(w.got) > 0 {
		if key := <-w.got; slices.Contains([]string{"m:the-lantern-of-oslo-150-2020", "s:harbor-lights-2020"}, key) {
			t.Errorf("asked about %s again", key)
		}
	}

	// The engine has trouble: longer and longer rests.
	w.e.Edit(func() { w.e.Fail = map[string]error{"info": model.ErrUnavailable} })
	began, before := w.at, w.e.Calls("info")
	for w.e.Calls("info") < before+3 {
		step(1)
	}
	if d := w.at.Sub(began); d < fillRest[0]+fillRest[1] {
		t.Errorf("three questions to an engine in trouble within %v", d)
	}
	step(1)
	state("resting")
	w.e.Edit(func() { w.e.Fail = nil })
	w.at = w.at.Truncate(24 * time.Hour).Add(36 * time.Hour) // noon

	// Enough for today, and a new day.
	w.c.filler.at.Today, w.c.filler.day = fillDay, w.at.Format("2006-01-02")
	if n := step(20); n != 0 {
		t.Errorf("asked %d times past the day's count", n)
	}
	state("enough")
	w.at = w.at.Add(24 * time.Hour)
	if n := step(3); n == 0 || w.c.Filling().Today > 10 {
		t.Errorf("the new day: %d, %+v", n, w.c.Filling())
	}

	// Turned off.
	w.set.Details = false
	w.c.Rebuild()
	w.c.remake(ctx)
	if n := step(5); n != 0 {
		t.Errorf("asked %d times although it is off", n)
	}
	state("off")

	// The next reading of the lists knows what was told: people can be found, and what a
	// child may see does not follow the provider's word for one title.
	w.at = w.at.Add(7 * time.Hour)
	w.read(titleList)
	title, ok := w.c.Current().Title("m:the-lantern-of-oslo-150-2020")
	if !ok || title.Plot == "" || title.RuntimeMin != 90 || len(title.Cast) != 2 || slices.Contains(title.Genres, "Horror") {
		t.Errorf("after the next reading: %+v", title)
	}
	found := false
	for _, g := range w.c.Current().Index().Query("ida quill", search.Options{}).Groups {
		found = found || g.ID == "people"
	}
	if !found {
		t.Error("nobody finds the people in it")
	}
}

// Dispatcharr makes one film of the copies it is asked about and deletes the others, for every app
// in the house. So it is asked as a TV app asks: about one copy, when somebody opens the page.
func TestAnEngineThatJoinsCopies(t *testing.T) {
	w := newWorld(t)
	w.set.Details = true
	w.all()
	w.c.cfg.Calm = func() bool { return true }
	w.c.cfg.Joins = func() bool { return true }
	w.c.filler.skip = map[string]time.Time{}
	film := "m:the-lantern-of-oslo-100-2020"
	title, ok := w.c.Current().Title(film)
	if !ok || len(title.Copies) != 2 {
		t.Fatalf("%+v", title)
	}
	for i := range 4 {
		w.at = w.at.Add(time.Duration(i) * filmFresh) // also when the answer has grown old
		if w.c.Ask(ctx, film) {
			<-w.got
		}
		time.Sleep(20 * time.Millisecond)
	}
	asked := w.e.Asked()
	if len(asked) == 0 || slices.ContainsFunc(asked, func(id int) bool { return id != asked[0] }) {
		t.Errorf("asked about copies %v of one film", asked)
	}
	before := len(asked)
	for range 60 {
		w.at = w.at.Add(max(w.c.fillOne(ctx), time.Second))
	}
	if now := w.e.Asked(); len(now) != before {
		t.Errorf("asked about films nobody opened: %v", now[before:])
	}
	if w.c.Filling().State != "done" {
		t.Errorf("%+v", w.c.Filling())
	}
}
