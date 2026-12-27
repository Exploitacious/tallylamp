package play

import (
	"testing"
	"testing/synctest"
	"time"
)

// One question goes to every grown-up, and each reads its time the way their own clock shows it.
func TestARecordingIsAskedByEachPersonsClock(t *testing.T) {
	inHome(t, func(h *home) {
		h.under(func() { h.store.clock24 = map[string]bool{ada.Profile: true} })
		h.tvIsOn("live:espn1", espn, "ESPN")
		start := time.Date(2000, 1, 1, 19, 0, 0, 0, time.UTC)
		time.Sleep(time.Until(start.Add(-10 * time.Minute)))
		out := make(chan Verdict, 1)
		go func() {
			v, _ := h.p.AskAboutRecording(h.t.Context(), Due{Title: "Jeopardy", Channel: abc, On: "ABC", Start: start, By: start.Add(-time.Minute), Must: true})
			out <- v
		}()
		synctest.Wait()
		for screen, at := range map[string]string{sam.Screen: "7:00 PM", ada.Screen: "19:00"} {
			want := "Jeopardy records at " + at + ", but the living room TV is streaming."
			if q := h.open(screen); q == nil || q.Title != want {
				t.Errorf("%s reads %+v, want %q", screen, q, want)
			}
		}
		if err := h.p.Answer(ada, h.open(ada.Screen).ID, "skip"); err != nil {
			t.Fatal(err)
		}
		<-out
	})
}
