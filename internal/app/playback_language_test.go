package app

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/cmd/fakepanel/panel"
	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// The copy that would play is labelled English, nobody has looked into it, and its header says
// German. It is put down before anybody hears it and the next English one plays, over one connection
// and at the first press.
func TestACopyThatSpeaksAnotherLanguageThanItsLabel(t *testing.T) {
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
	at := slices.IndexFunc(film.Copies, func(c model.Copy) bool { return c.Lang == "en" && slices.Contains(c.Tags, "Multi-sub") })
	if at < 0 {
		t.Fatalf("no such copy: %+v", film)
	}
	odd := film.Copies[at].Source
	h.panel.Catalog().Movie(rowOf(t, odd)).Reel = "german" // nobody has asked for it yet

	one := sam.play(film.Key)
	sam.toFirst(one)
	if tried := h.opened(); len(tried) != 2 || tried[0] != string(odd) || tried[1] != string(one.Session.Source) {
		t.Errorf("plays %s; the provider was asked for %v, and the first is %s", one.Session.Source, tried, odd)
	}
	if a := one.Session.Audio; len(a) == 0 || slices.ContainsFunc(a, func(x model.Track) bool { return x.Lang == "de" }) {
		t.Errorf("the sound is %+v", a)
	}
	sam.stop(one.Session.ID)
	h.noTwo()

	// The page knows it now, and it is still theirs to choose.
	var page api.TitlePage
	h.until(10*time.Second, "what was learnt", func() bool {
		sam.do(http.MethodGet, "/api/titles/"+film.Key, nil, &page, http.StatusOK)
		return slices.ContainsFunc(page.Copies, func(c api.CopyLine) bool {
			return c.Source == odd && strings.HasPrefix(c.Label, "German, labelled English") && !c.Best
		})
	})
	two := sam.play(film.Key, func(r *api.PlayRequest) { r.Target.Source = odd })
	sam.toFirst(two)
	if two.Session.Source != odd {
		t.Errorf("plays %s", two.Session.Source)
	}
	sam.stop(two.Session.ID)
	h.noTwo()
}
