package app

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/cmd/fakepanel/panel"
	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
)

func rowOf(t testing.TB, src model.SourceID) int {
	t.Helper()
	_, n, _ := strings.Cut(string(src), ":")
	id, err := strconv.Atoi(n)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// opened are the films and episodes the provider was asked for, in order, once each.
func (h *house) opened() (out []string) {
	for _, e := range h.panel.Events() {
		// It is a handover when the one before was a moment late to close.
		if (e.Event == "open" || e.Event == "handover") && !strings.HasPrefix(e.Source, "live:") && !slices.Contains(out, e.Source) {
			out = append(out, e.Source)
		}
	}
	return out
}

// Seen at home: the best copy of a film had another number at the engine than in the lists
// here, answered "not found", and the film went on in other languages. The person gets the copy
// they chose, at the first press, and everything that is kept about it goes along.
func TestTheEngineHasItUnderAnotherNumber(t *testing.T) {
	t.Parallel()
	h := newHouse(t, func(s *setting) {
		s.panel.Timing = panel.FastTiming()
		s.panel.Timing.MovieRate = 1_500_000
	})
	sam := h.signIn("Desk", h.sam)
	var film model.Title
	for _, x := range h.cat.c.Current().Titles.Films.Titles {
		if x.Name == "The Glass Harbor" {
			film = x
		}
	}
	page := func() (out api.TitlePage) {
		sam.do(http.MethodGet, "/api/titles/"+film.Key, nil, &out, http.StatusOK)
		return out
	}

	one := sam.play(film.Key)
	sam.toFirst(one)
	at := slices.IndexFunc(film.Copies, func(c model.Copy) bool {
		return c.Lang == "en" && !slices.Contains(c.Tags, "4K") && c.Source != one.Session.Source
	})
	if at < 0 {
		t.Fatalf("no other copy to choose: %+v", film)
	}
	mine := film.Copies[at]
	sam.beat(one.Session.ID, api.Beat{Pos: 40, State: "playing", Played: 30})
	sam.stop(one.Session.ID)
	sam.do(http.MethodPut, "/api/titles/"+film.Key+"/copy", api.CopyChoice{Source: mine.Source}, nil, http.StatusNoContent)

	if err := h.panel.Renumber("movie", rowOf(t, mine.Source)); err != nil {
		t.Fatal(err)
	}
	before := h.opened()
	two := sam.play(film.Key)
	sam.toFirst(two)
	tried := h.opened()[len(before):]
	if two.Session.Source != mine.Source || len(tried) != 1 || tried[0] == string(mine.Source) {
		t.Errorf("plays %s and not %s; the provider was asked for %v", two.Session.Source, mine.Source, tried)
	}
	if two.Session.Start != 40 {
		t.Errorf("starts at %v, was left at 40", two.Session.Start)
	}
	time.Sleep(8 * time.Second) // longer than it takes when nobody does
	if _, ok := h.cat.c.Current().KeyOf(mine.Source); !ok {
		t.Error("the lists were read again while somebody watched")
	}
	sam.beat(two.Session.ID, api.Beat{Pos: 50, State: "playing", Played: 10})
	sam.stop(two.Session.ID)

	// Nobody watches: the lists are read again, and all of it is where it was.
	now := model.SourceID(tried[0])
	h.until(60*time.Second, "the lists to be read again", func() bool { _, ok := h.cat.c.Current().KeyOf(now); return ok })
	p := page()
	best := p.Copies[0]
	if best.Source != now || !best.Picked || best.RawName != mine.RawName || best.Facts == nil || best.Facts.From != model.FromFile {
		t.Errorf("the page: %+v", best)
	}
	if p.Resume == nil || p.Resume.Progress == nil || p.Resume.Progress.Pos != 50 {
		t.Errorf("the place: %+v", p.Resume)
	}
	if st := h.p.FilmStatus(now); st.Have == 0 || st.Source != now {
		t.Errorf("on the disk: %+v", st)
	}
	if st := h.p.FilmStatus(one.Session.Source); st.Have == 0 || st.Source == one.Session.Source {
		t.Errorf("the other copy on the disk: %+v", st)
	}
	three := sam.play(film.Key, func(r *api.PlayRequest) { r.Target.Source = mine.Source }) // a page from before
	sam.toFirst(three)
	if three.Session.Source != now {
		t.Errorf("plays %s, want %s", three.Session.Source, now)
	}
	sam.stop(three.Session.ID)
	h.noTwo()
}

// The same for a show, whose rows and episodes all have other numbers. And what comes in
// for later is called by its name.
func TestAnEpisodeUnderAnotherNumber(t *testing.T) {
	t.Parallel()
	h := newHouse(t, func(s *setting) {
		s.panel.Timing = panel.FastTiming()
		s.panel.Timing.MovieRate = 400_000
	})
	sam := h.signIn("Desk", h.sam)
	show := h.cat.shows(t, 1)[0]
	eps, err := h.cat.c.Playable().Episodes(t.Context(), show.Key)
	if err != nil || len(eps) < 3 {
		t.Fatalf("%d episodes, %v", len(eps), err)
	}
	if err := h.panel.Renumber("series", rowOf(t, show.Copies[0].Source)); err != nil {
		t.Fatal(err)
	}
	p := sam.play(eps[1].Key)
	sam.toFirst(p)
	if tried := h.opened(); len(tried) != 1 || p.Session.Key != eps[1].Key {
		t.Errorf("plays %s; the provider was asked for %v", p.Session.Key, tried)
	}
	sam.stop(p.Session.ID)

	h.until(15*time.Second, "the line to be free", func() bool { return h.p.play.LineFor(model.Viewer{Profile: h.sam.ID, Adult: true}).State == "free" })
	sam.do(http.MethodPost, "/api/titles/"+strings.ReplaceAll(eps[2].Key, "/", "%2F")+"/fetch", map[string]string{}, nil, http.StatusOK)
	var l api.Line
	h.until(20*time.Second, "it to come in", func() bool {
		sam.do(http.MethodGet, "/api/line", nil, &l, http.StatusOK)
		return l.Use == model.UseFetch
	})
	if l.Card == nil || l.Card.Title != show.Name || l.Fetch == nil || l.Fetch.Card.Title != show.Name || !strings.HasPrefix(l.Say, "Saving "+show.Name+" to server") {
		t.Errorf("the lamp says %q about %+v", l.Say, l.Card)
	}
	h.noTwo()
}
