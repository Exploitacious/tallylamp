package browse

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/catalog/catalogtest"
	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// A provider lists another movie under a film's name: the page says the film's own length and puts
// that one last, and nothing of it counts as the film.
func TestThePageOfAFilmWithAnotherMovieUnderItsName(t *testing.T) {
	var right, other, only model.SourceID
	w := newWorld(t, func(e *catalogtest.Engine) {
		add := func(name string, height, minutes int) model.SourceID {
			e.Movie("VOD | EN - DRAMA", name, 2024, 7, evening.AddDate(0, 0, -30))
			id := len(e.Films_)
			e.Film[id] = model.RawFilmInfo{Plot: "What it is about.", RuntimeSec: minutes * 60, Facts: &model.Facts{From: model.FromProvider, Width: height * 16 / 9, Height: height, Video: "h264",
				Seconds: minutes * 60, Audio: []model.Sound{{Codec: "aac", Channels: 2, Lang: "en"}}}}
			return model.SourceID(fmt.Sprint("movie:", id))
		}
		other = add("EN - Copper Meridian - 2024", 1080, 116)
		right = add("EN - Copper Meridian - 2024", 720, 83)
		only = add("EN - Tin Harbor - 2024", 1080, 128)
	})
	const film, lone = "m:copper-meridian-2024", "m:tin-harbor-2024"
	page := func(key string) *api.TitlePage {
		t.Helper()
		for end := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
			p, err := w.b.Title(ctx, w.sam, key, copies.Ask{Caps: copies.Screen{NativeHLS: true}})
			w.ok(err)
			if !p.Pending && !p.Looking && (len(p.Copies) == 0 || p.Copies[0].Facts != nil) {
				return p
			}
			if time.Now().After(end) {
				t.Fatalf("the facts never came: %+v", p)
			}
		}
	}
	p := page(film)
	if p.Title.RuntimeMin != 83 || len(p.Copies) != 2 || p.Copies[0].Source != right || !p.Copies[0].Best || p.Copies[0].Odd {
		t.Fatalf("%d min, %+v", p.Title.RuntimeMin, p.Copies)
	}
	// All else being well, the sentence stands alone.
	if x := p.Copies[1]; x.Source != other || !x.Odd || x.Best || x.Here != "Runs 1 hour 56 minutes instead of 1 hour 23 minutes: probably another movie" {
		t.Errorf("the other one: %+v", x)
	}
	if x := page(lone); x.Title.RuntimeMin != 48 || x.Copies[0].Source != only || x.Copies[0].Best || x.Copies[0].Why != "" || !x.Copies[0].Odd {
		t.Errorf("the only one: %d min, %+v", x.Title.RuntimeMin, x.Copies[0])
	} else if x.Line != "Runs 2 hours 8 minutes instead of 48 minutes: probably another movie" || x.Copies[0].Line == "" {
		t.Errorf("the page's line %q, the copy's %q", x.Line, x.Copies[0].Line) // the TV app shows the page's
	}
	if p.Line != p.Copies[0].Line {
		t.Errorf("the line of a film whose first version is right: %q", p.Line)
	}

	// A place kept in the other movie is not one in this film; one kept in the right version is.
	wrote := w.at.Add(-time.Hour)
	next := func() time.Time { // each write is later than the one before
		wrote = wrote.Add(time.Minute)
		return wrote
	}
	keep := func(minutes float64) {
		t.Helper()
		at := next()
		_, err := w.st.SaveProgress(ctx, "sam", store.Progress{Key: film, Pos: 2400, Dur: minutes * 60, Updated: at, Acted: at, Place: "Desk", Snap: store.Snap{Title: "Copper Meridian"}, Meant: true})
		w.ok(err)
	}
	going := func() bool {
		return slices.Contains(row(w.home(), "continue"), film) || strings.HasSuffix(lead(w.home()), film)
	}
	keep(116)
	if x := page(film); x.Resume.Progress != nil || going() {
		t.Errorf("a place in another movie: %+v, continued %v", x.Resume.Progress, going())
	}
	// Nor is it offered as the way back from somewhere in the film.
	at := next()
	if _, err := w.st.SaveProgress(ctx, "sam", store.Progress{Key: film, Pos: 60, Dur: 83 * 60, Updated: at, Screen: "other", Acted: at, Fresh: true, Meant: true}); err != nil {
		t.Fatal(err)
	}
	w.ok(w.st.Leave(ctx, "sam", film, store.Spot{Pos: 3000, Dur: 116 * 60, At: at}))
	if at, err := w.st.Before(ctx, "sam", film); err != nil || at.Pos != 3000 {
		t.Fatalf("no spot to test with: %+v %v", at, err)
	}
	if x := page(film); x.Before != nil {
		t.Errorf("the way back leads into another movie: %+v", x.Before)
	}
	keep(83)
	if x := page(film); x.Resume.Progress == nil || !going() {
		t.Errorf("a place in the film: %+v, continued %v", x.Resume, going())
	}
	// Watched in the other movie since, the place in the film is kept apart and is still the one shown.
	keep(116)
	if x := page(film); x.Resume.Progress == nil || x.Resume.Progress.Dur != 83*60 || x.Resume.Progress.Pos != 2400 || !going() {
		t.Errorf("the place in the right version, behind one in the other movie: %+v, continued %v", x.Resume.Progress, going())
	}
	keep(83)

	// The file of the other movie on the disk is not the film in the house.
	inHouse := func() bool {
		return slices.ContainsFunc(w.b.InHouse(ctx, w.sam, 10), func(c api.Card) bool { return c.Key == film })
	}
	w.h.films = []model.FilmStatus{{Source: other, Complete: true, Have: 1, Total: 1}}
	if x := page(film); inHouse() || x.Card.InHouse || x.Fetch != nil {
		t.Errorf("the other movie counts: %v %v %+v", inHouse(), x.Card.InHouse, x.Fetch)
	}
	w.h.films = []model.FilmStatus{{Source: right, Complete: true, Have: 1, Total: 1}}
	if x := page(film); !inHouse() || !x.Card.InHouse || x.Fetch == nil {
		t.Errorf("the film does not count: %v %v %+v", inHouse(), x.Card.InHouse, x.Fetch)
	}

	// A child gets no other movie, so theirs is not the picked one: not now, and not when it was picked before.
	child := w.sam
	child.Adult = false
	theirs := func() *api.TitlePage {
		p, err := w.b.Title(ctx, child, film, copies.Ask{Caps: copies.Screen{NativeHLS: true}})
		w.ok(err)
		return p
	}
	if no, ok := errors.AsType[*api.Fail](w.b.Pick(ctx, child, film, other)); !ok || no.Message != "This may be another movie. An adult can play it." {
		t.Errorf("a child picks the other movie: %v", no)
	}
	if x := theirs(); x.Copies[0].Source != right || slices.ContainsFunc(x.Copies, func(c api.CopyLine) bool { return c.Picked }) {
		t.Errorf("after the refusal: %+v", x.Copies)
	}
	w.ok(w.b.Pick(ctx, child, film, right))
	if x := theirs(); !x.Copies[0].Picked || x.Copies[0].Source != right {
		t.Errorf("the movie itself, picked by a child: %+v", x.Copies[0])
	}

	// Picked, it is what plays.
	w.ok(w.b.Pick(ctx, w.sam, film, other))
	if x := page(film); x.Copies[0].Source != other || !x.Copies[0].Best || !x.Copies[0].Odd {
		t.Errorf("the picked one: %+v", x.Copies[0])
	} else if x.Line != "Runs 1 hour 56 minutes instead of 1 hour 23 minutes: probably another movie" {
		t.Errorf("the page's line: %q", x.Line)
	}
	// It is the movie then: its file counts, and so does a place kept in it.
	w.h.films = []model.FilmStatus{{Source: other, Complete: true, Have: 1, Total: 1}}
	if x := page(film); !inHouse() || !x.Card.InHouse || x.Fetch == nil {
		t.Errorf("the picked one does not count: %v %v %+v", inHouse(), x.Card.InHouse, x.Fetch)
	}
	wrote = w.at
	keep(116)
	if x := page(film); x.Resume.Progress == nil || x.Resume.Progress.Dur != 116*60 || !going() {
		t.Errorf("a place in the picked one: %+v, continued %v", x.Resume.Progress, going())
	}
	if x := theirs(); x.Copies[0].Source != right || !x.Copies[0].Best || x.Copies[1].Picked || x.Line != x.Copies[0].Line || x.Fetch != nil || x.Resume.Progress != nil && x.Resume.Progress.Dur == 116*60 {
		t.Errorf("a child's page of a movie whose other version was picked: %q, %+v", x.Line, x.Copies)
	}
}
