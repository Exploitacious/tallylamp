package catalog

import (
	"slices"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// Before somebody's press the provider is asked how long the copies of a film run: all of them at
// once, for a short while, and only for their records.
func TestAskingHowLongTheCopiesRun(t *testing.T) {
	w := newWorld(t)
	for _, name := range []string{"EN - Copper Meridian - 2024", "EN - Copper Meridian - 2024", "FR - Copper Meridian - 2024"} {
		w.e.Movie("VOD | EN - DRAMA", name, 2024, 7, w.at)
		id := len(w.e.Films_)
		w.e.Film[id] = model.RawFilmInfo{RuntimeSec: 80 * 60} // a record that says how long, and nothing else
	}
	w.all()
	film := func() *model.Title {
		x, ok := w.c.Current().Title("m:copper-meridian-2024")
		if !ok || len(x.Copies) != 3 {
			t.Fatalf("no film of three copies: %+v", x)
		}
		return x
	}
	lengths := func() (out []int) {
		for i := range film().Copies {
			out = append(out, w.c.Seconds(&film().Copies[i])/60)
		}
		return out
	}

	w.e.Wait = make(chan struct{})
	began := time.Now()
	w.c.AskLengths(ctx, film(), []string{"en"}, 100*time.Millisecond)
	if took := time.Since(began); took < 100*time.Millisecond || took > 5*time.Second || !w.c.Looking("m:copper-meridian-2024") {
		t.Errorf("waited %v", took)
	}
	if got := lengths(); !slices.Equal(got, []int{0, 0, 0}) {
		t.Errorf("lengths %v", got)
	}
	close(w.e.Wait)
	w.c.AskLengths(ctx, film(), []string{"en"}, 10*time.Second) // waits for what is on its way, and asks nothing twice
	if got := lengths(); !slices.Equal(got, []int{80, 80, 80}) {
		t.Errorf("lengths %v", got)
	}
	if n := w.e.Calls("info"); n != 3 {
		t.Errorf("asked %d times", n)
	}
	if most := w.e.MostAtOnce(); most < 2 {
		t.Errorf("at most %d at once", most)
	}
	if w.c.Facts(film().Copies[0].Source) != nil {
		t.Error("a length alone is shown as what the file holds")
	}

	// An engine that makes one film of the copies it is asked about is not asked.
	w.c.cfg.Joins = func() bool { return true }
	w.e.Movie("VOD | EN - DRAMA", "EN - Tin Harbor - 2024", 2024, 7, w.at)
	w.e.Movie("VOD | EN - DRAMA", "EN - Tin Harbor - 2024", 2024, 7, w.at)
	w.read(titleList)
	other, ok := w.c.Current().Title("m:tin-harbor-2024")
	if !ok {
		t.Fatal("no Tin Harbor")
	}
	w.c.AskLengths(ctx, other, []string{"en"}, time.Second)
	if n := w.e.Calls("info"); n != 3 {
		t.Errorf("asked %d times", n)
	}
}
