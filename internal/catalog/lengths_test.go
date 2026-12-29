package catalog

import (
	"fmt"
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

// copiesOf lists a film in so many copies whose records say how long they run, 0 for nothing.
func copiesOf(w *world, name string, seconds ...int) {
	for _, sec := range seconds {
		w.e.Movie("VOD | EN - DRAMA", "EN - "+name+" - 2024", 2024, 7, w.at)
		w.e.Film[len(w.e.Films_)] = model.RawFilmInfo{RuntimeSec: sec}
	}
}

func (w *world) film(key string) *model.Title {
	w.t.Helper()
	x, ok := w.c.Current().Title(key)
	if !ok {
		w.t.Fatalf("no %s", key)
	}
	return x
}

// Opening page after page asks in its turn: a few at once however many pages there are, so that what
// somebody is waiting for does not come last. A press does not wait behind them.
func TestPagesAskInTheirTurnHowLongCopiesRun(t *testing.T) {
	w := newWorld(t)
	for i := range 3 {
		copiesOf(w, fmt.Sprintf("Copper Meridian %d", i+1), 80*60, 80*60, 80*60, 0)
	}
	copiesOf(w, "Tin Harbor", 90*60, 90*60)
	w.all()
	w.e.Wait = make(chan struct{})
	pages := []string{"m:copper-meridian-1-2024", "m:copper-meridian-2-2024", "m:copper-meridian-3-2024"}
	for _, key := range pages {
		for range 2 { // a page is read again when something arrives
			w.c.AskLengths(ctx, w.film(key), []string{"en"}, 0)
		}
	}
	for over := time.Now().Add(20 * time.Second); w.e.Calls("info") < detailJobs-1 && time.Now().Before(over); {
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(100 * time.Millisecond)
	if most := w.e.MostAtOnce(); most != detailJobs-1 || !w.c.Looking(pages[0]) {
		t.Errorf("%d questions at once for three pages", most)
	}
	pressed := make(chan struct{})
	go func() {
		w.c.AskLengths(ctx, w.film("m:tin-harbor-2024"), []string{"en"}, 30*time.Second)
		close(pressed)
	}()
	for over := time.Now().Add(20 * time.Second); w.e.Calls("info") < detailJobs+1 && time.Now().Before(over); {
		time.Sleep(5 * time.Millisecond)
	}
	if n := w.e.Calls("info"); n != detailJobs+1 {
		t.Errorf("the press waits behind the pages: %d questions out", n)
	}
	close(w.e.Wait)
	<-pressed
	for over := time.Now().Add(30 * time.Second); slices.ContainsFunc(pages, w.c.Looking) && time.Now().Before(over); {
		time.Sleep(20 * time.Millisecond)
	}
	if n := w.e.Calls("info"); n != 14 {
		t.Errorf("%d questions for 14 copies", n)
	}
	// A record that says no length will say none tomorrow: it is asked about once.
	for _, key := range pages {
		w.c.AskLengths(ctx, w.film(key), []string{"en"}, 0)
		w.c.AskLengths(ctx, w.film(key), []string{"en"}, 10*time.Second)
	}
	if n := w.e.Calls("info"); n != 14 || slices.ContainsFunc(pages, w.c.Looking) {
		t.Errorf("asked again: %d questions", n)
	}
}

// The person's languages are asked about first, also where the household's copies stand in front: the press
// does not wait for the rest.
func TestTheirLanguagesAreAskedAboutFirst(t *testing.T) {
	w := newWorld(t)
	for i := range 12 {
		lang := "EN"
		if i >= 6 {
			lang = "FR"
		}
		w.e.Movie("VOD | EN - DRAMA", lang+" - Copper Meridian - 2024", 2024, 7, w.at)
		w.e.Film[len(w.e.Films_)] = model.RawFilmInfo{RuntimeSec: 80 * 60}
	}
	w.all()
	film := w.film("m:copper-meridian-2024")
	w.e.Wait = make(chan struct{})
	w.c.AskLengths(ctx, film, []string{"fr"}, time.Millisecond)
	for over := time.Now().Add(20 * time.Second); len(w.e.Asked())+w.e.Calls("info") < lengthJobs && time.Now().Before(over); {
		time.Sleep(5 * time.Millisecond)
	}
	close(w.e.Wait)
	w.c.AskLengths(ctx, film, []string{"fr"}, 30*time.Second)
	for over := time.Now().Add(30 * time.Second); w.c.Looking(film.Key) && time.Now().Before(over); {
		time.Sleep(20 * time.Millisecond)
	}
	asked := w.e.Asked()
	if len(asked) != 12 {
		t.Fatalf("asked about %v", asked)
	}
	for _, id := range asked[:lengthJobs] {
		i := slices.IndexFunc(film.Copies, func(x model.Copy) bool { return x.Source == model.SourceID(fmt.Sprintf("movie:%d", id)) })
		if i < 0 || film.Copies[i].Lang != "fr" {
			t.Errorf("asked first about %v, a %d of which is not in their language: %v", asked[:lengthJobs], id, film.Copies)
			break
		}
	}
}

// A copy that was asked about before lengths were kept has a note that says nothing. What the provider says
// now is taken in all the same, and kept.
func TestALengthIsKeptForACopyAskedAboutBefore(t *testing.T) {
	w := newWorld(t)
	copiesOf(w, "Copper Meridian", 80*60, 80*60)
	w.all()
	film := w.film("m:copper-meridian-2024")
	for i := range film.Copies {
		w.c.Learn(ctx, film.Copies[i].Source, model.Facts{From: model.FromProvider})
	}
	w.c.AskLengths(ctx, film, []string{"en"}, 30*time.Second)
	for range 2 {
		for i := range film.Copies {
			if got := w.c.Seconds(&film.Copies[i]); got != 80*60 {
				t.Errorf("it runs %d", got)
			}
		}
		w.open() // also after a restart
		w.all()
		film = w.film("m:copper-meridian-2024")
	}
}
