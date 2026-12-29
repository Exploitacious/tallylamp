package app

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/config"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// A provider lists other movies under a film's name (cmd/fakepanel: The Tin Meridian and Small Hours
// in Vell). Play on a film whose page was never opened asks how long the copies run, and the other
// movie does not start: not beside the right one, and not when it is all there is.
func TestPlayOnAFilmWithAnotherMovieUnderItsName(t *testing.T) {
	t.Parallel()
	h := newHouse(t, func(s *setting) {
		s.lengths = config.Lengths{"the tin meridian": {2, 2}, "small hours in vell": {2, 2}}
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
	if len(p.Copies) != 2 || p.Copies[0].Source != on.Session.Source || !p.Copies[1].Odd || !strings.HasPrefix(p.Copies[1].Here, "Runs 8 min instead of 2 min: probably another movie") || p.Title.RuntimeMin != 2 {
		t.Errorf("the page says %d min, %+v", p.Title.RuntimeMin, p.Copies)
	}

	one := film("Small Hours in Vell")
	c := sam.sheet(one.Key)
	if c.Title != "This may be another movie" || c.Body != "The only version of Small Hours in Vell runs 8 min, but the movie is 2 min long." || len(c.Options) != 1 || c.Options[0].Label != "Play it anyway" {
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
