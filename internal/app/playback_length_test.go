package app

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/auth"
	"github.com/Exploitacious/tallylamp/internal/config"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// A provider lists other movies under a film's name (cmd/fakepanel: The Tin Meridian and Small Hours
// in Vell). Play on a film whose page was never opened asks how long the copies run, and the other
// movie does not start: not beside the right one, and not when it is all there is.
func TestPlayOnAFilmWithAnotherMovieUnderItsName(t *testing.T) {
	t.Parallel()
	h := newHouse(t, func(s *setting) {
		s.provider = config.Provider{Username: "provider", Password: "provider"}
	})
	sam := h.signIn("Desk", h.sam)
	film := func(name string) model.Title {
		for _, x := range h.cat.c.Current().Titles.Films.Titles {
			if x.Name == name {
				return x
			}
		}
		t.Fatalf("no %s", name)
		return model.Title{}
	}
	page := func(key string) (out api.TitlePage) {
		sam.do(http.MethodGet, "/api/titles/"+key, nil, &out, http.StatusOK)
		return out
	}

	two := film("The Tin Meridian")
	on := sam.play(two.Key)
	sam.toFirst(on)
	if on.Session.Duration < 100 || on.Session.Duration > 140 {
		t.Errorf("plays something of %v seconds", on.Session.Duration)
	}
	if opened := h.opened(); !slices.Equal(opened, []string{string(on.Session.Source)}) {
		t.Errorf("opened %v", opened)
	}
	sam.stop(on.Session.ID)
	p := page(two.Key)
	if len(p.Copies) != 2 || p.Copies[0].Source != on.Session.Source || !p.Copies[1].Odd || !strings.HasPrefix(p.Copies[1].Here, "Runs 8 minutes instead of 2 minutes: probably another movie") || p.Title.RuntimeMin != 2 {
		t.Errorf("the page says %d min, %+v", p.Title.RuntimeMin, p.Copies)
	}

	// A child picks the other movie from the versions: told who can play it, and nothing is kept. One that was picked
	// before does not count for them either.
	if _, err := h.au.SaveProfile(t.Context(), h.mila.ID, auth.ProfileEdit{Name: h.mila.Name, Kind: h.mila.Kind, Color: h.mila.Color, Sees: store.SeesFamily}); err != nil {
		t.Fatal(err)
	}
	kid := h.signIn("Room", h.mila)
	code, said, err := kid.call(http.MethodPut, "/api/titles/"+two.Key+"/copy", api.CopyChoice{Source: p.Copies[1].Source}, nil)
	if err != nil || code != http.StatusUnprocessableEntity || !strings.Contains(string(said), `"may_be_another","message":"This may be another movie. An adult can play it."`) {
		t.Errorf("a child is told %d %s, %v", code, said, err)
	}
	if kept, err := h.st.Picked(t.Context(), h.mila.ID, two.Key); err != nil || kept != "" {
		t.Errorf("kept %q, %v", kept, err)
	}
	if err := h.st.SavePicked(t.Context(), h.mila.ID, two.Key, p.Copies[1].Source); err != nil {
		t.Fatal(err)
	}
	var theirs api.TitlePage
	kid.do(http.MethodGet, "/api/titles/"+two.Key, nil, &theirs, http.StatusOK)
	if x := theirs.Copies; len(x) != 2 || x[0].Source != on.Session.Source || !x[0].Best || x[1].Picked || theirs.Title.RuntimeMin != 2 {
		t.Errorf("the child's page says %d min, %+v", theirs.Title.RuntimeMin, x)
	}

	one := film("Small Hours in Vell")
	c := sam.sheet(one.Key)
	if c.Title != "This may be another movie" || c.Body != "The only version of Small Hours in Vell runs 8 minutes, but the movie is 2 minutes long." || len(c.Options) != 1 || c.Options[0].Label != "Play it anyway" {
		t.Fatalf("%+v", c)
	}
	if n := len(h.opened()); n != 1 {
		t.Errorf("something was opened before anybody said so: %v", h.opened())
	}
	anyway := sam.play(one.Key, func(r *api.PlayRequest) { r.Choice, r.Target = c.Options[0].ID, *c.Options[0].Target })
	sam.toFirst(anyway)
	sam.stop(anyway.Session.ID)
	if x := page(one.Key).Copies[0]; !x.Picked || !x.Best {
		t.Errorf("it is not kept as picked: %+v", x)
	}
}

// Somebody half sees the right version, picks the other one all the same and watches that. Each has its
// own place: the picked one is gone on from and counts as watched at its end, and the right one is still
// where it was.
func TestEachVersionOfAFilmKeepsItsOwnPlace(t *testing.T) {
	t.Parallel()
	h := newHouse(t, func(s *setting) {
		s.provider = config.Provider{Username: "provider", Password: "provider"}
	})
	sam := h.signIn("Desk", h.sam)
	var key string
	for _, x := range h.cat.c.Current().Titles.Films.Titles {
		if x.Name == "The Tin Meridian" {
			key = x.Key
		}
	}
	page := func() (out api.TitlePage) {
		sam.do(http.MethodGet, "/api/titles/"+key, nil, &out, http.StatusOK)
		return out
	}
	// at is where the page says they are, 0 for nowhere, and whether the film is among what they go on with.
	at := func() (float64, bool) {
		var home api.Home
		sam.do(http.MethodGet, "/api/home", nil, &home, http.StatusOK)
		going := home.Lead != nil && home.Lead.Card.Key == key && home.Lead.Reason == "Continue"
		for _, r := range home.Rows {
			if r.ID == "continue" {
				going = going || slices.ContainsFunc(r.Cards, func(c api.Card) bool { return c.Key == key })
			}
		}
		if r := page().Resume; r != nil && r.Progress != nil {
			return r.Progress.Pos, going
		}
		return 0, going
	}
	// watch presses play, expects to begin there, and says where it got to.
	watch := func(begins, to float64, state string) model.SourceID {
		t.Helper()
		p := sam.play(key)
		sam.toFirst(p)
		if p.Session.Start != begins {
			t.Errorf("begins at %v, want %v", p.Session.Start, begins)
		}
		sam.beat(p.Session.ID, api.Beat{Pos: to, State: state, Played: 30, Act: "seek"})
		sam.stop(p.Session.ID)
		return p.Session.Source
	}

	right := watch(0, 45, "playing")
	if pos, going := at(); pos != 45 || !going {
		t.Fatalf("at %v, continued %v", pos, going)
	}
	other := page().Copies[1].Source
	sam.do(http.MethodPut, "/api/titles/"+key+"/copy", api.CopyChoice{Source: other}, nil, http.StatusNoContent)
	if pos, _ := at(); pos != 0 {
		t.Errorf("the other version is said to be at %v", pos)
	}
	if got := watch(0, 300, "playing"); got != other {
		t.Fatalf("plays %s, picked %s", got, other)
	}
	if pos, going := at(); pos != 300 || !going {
		t.Errorf("in the picked one at %v, continued %v", pos, going)
	}
	watch(300, 320, "playing")

	// "Choose for me again": the right one, where it was left.
	sam.do(http.MethodDelete, "/api/titles/"+key+"/copy", struct{}{}, nil, http.StatusNoContent)
	if pos, going := at(); pos != 45 || !going {
		t.Errorf("back in the right one at %v, continued %v", pos, going)
	}
	if got := watch(45, 60, "playing"); got != right {
		t.Fatalf("plays %s, the right one is %s", got, right)
	}

	sam.do(http.MethodPut, "/api/titles/"+key+"/copy", api.CopyChoice{Source: other}, nil, http.StatusNoContent)
	watch(320, 480, "ended")
	if x := page(); !x.Card.Seen {
		t.Errorf("watched to its end and not seen: %+v", x.Card)
	}
	sam.do(http.MethodDelete, "/api/titles/"+key+"/copy", struct{}{}, nil, http.StatusNoContent)
	watch(60, 70, "playing")
}
