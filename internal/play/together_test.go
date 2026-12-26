package play

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
)

// "Still watching?" on a TV that went on by itself, at the hour that TV has chosen: a yes is somebody in front of
// it, and from then on it comes first. Before that it takes the line back from nobody, however long it plays.
func TestAYesOnATVThatWentOnByItself(t *testing.T) {
	withTVs(t, func(h *home) {
		one := 1
		s := h.play(tv, dune, unasked, func(r *api.PlayRequest) { r.Still = &one })
		h.under(func() { h.films.ahead["movie:2"] = 9000 })
		at := 0.0
		for range int(time.Hour/(25*time.Second)) + 1 {
			time.Sleep(25 * time.Second)
			at += 25
			h.beat(tv, s, api.Beat{Pos: at, State: "playing", Played: 25})
		}
		synctest.Wait()
		q := h.open("tv")
		if q == nil || q.Title != sayStill {
			t.Fatalf("after the hour it chose: %+v", q)
		}
		h.play(sam, espn) // the line was free: the movie has enough for now
		h.under(func() { h.films.ahead["movie:2"] = 400 })
		h.watch(tv, s, at, 5*time.Second)
		if u := h.line.Status().Use; u.Source != "live:espn0" {
			t.Fatalf("nobody was there, and it took the line back: %+v", u)
		}
		if err := h.p.Answer(tv, q.ID, "keep"); err != nil {
			t.Fatal(err)
		}
		h.watch(tv, s, at+5, 10*time.Second)
		if u := h.line.Status().Use; u.Source != "movie:2" {
			t.Errorf("somebody said yes there, and it still waits for %+v", u)
		}
		if st := stopped(t, h, "desk"); st == nil || !st.Saved {
			t.Errorf("Sam was told %+v", st)
		}
	})
}
