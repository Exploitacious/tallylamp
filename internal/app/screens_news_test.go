package app

import (
	"net/http"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
)

// The list of screens says who is watching what. A screen that joins what is on, or leaves it, changes nothing
// about the line, so every screen has to be told that the list is another one (docs/API.md, "changed").
func TestEveryScreenHearsWhoJoinsAndLeaves(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	desk, sofa, kitchen := h.signIn("Desk", h.sam), h.signIn("Sofa", h.sam), h.signIn("Kitchen", h.sam)
	ch := h.cat.plain(t, 1, nil)[0]
	news := func() (n int) {
		for _, c := range heard[api.Changed](sofa, "changed") {
			if c.What == "screens" {
				n++
			}
		}
		return n
	}
	playing := func() (n int) {
		var list []api.Screen
		sofa.do(http.MethodGet, "/api/screens", nil, &list, http.StatusOK)
		for _, s := range list {
			if s.Playing != nil {
				n++
			}
		}
		return n
	}
	quiet := func() int {
		n := news()
		for still := time.Now(); time.Since(still) < 600*time.Millisecond; time.Sleep(20 * time.Millisecond) {
			if m := news(); m != n {
				n, still = m, time.Now()
			}
		}
		return n
	}

	one := desk.play(ch.Key)
	desk.toFirst(one)
	before := quiet()

	two := kitchen.play(ch.Key)
	h.until(3*time.Second, "word that the kitchen joined", func() bool { return news() > before })
	if n := playing(); n != 2 {
		t.Errorf("%d screens play", n)
	}
	before = quiet()

	kitchen.stop(two.Session.ID)
	h.until(3*time.Second, "word that the kitchen left", func() bool { return news() > before })
	if n := playing(); n != 1 {
		t.Errorf("%d screens play", n)
	}
	before = quiet()

	// Who watches privately is in no list, and nothing is said about them.
	kitchen.play(ch.Key, func(r *api.PlayRequest) { r.Private = true })
	if after := quiet(); after != before {
		t.Errorf("%d words about a screen that watches privately", after-before)
	}
	h.noTwo()
}
