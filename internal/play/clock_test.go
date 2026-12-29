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
			q := h.open(screen)
			if q == nil || q.Title != want {
				t.Errorf("%s reads %+v, want %q", screen, q, want)
				continue
			}
			// And the moment beside it, for a screen in another time zone.
			if moment := "Jeopardy records at " + Stamp(start) + ", but the living room TV is streaming."; q.TitleTimed != moment {
				t.Errorf("%s reads the moment as %q, want %q", screen, q.TitleTimed, moment)
			}
		}
		if err := h.p.Answer(ada, h.open(ada.Screen).ID, "skip"); err != nil {
			t.Fatal(err)
		}
		<-out
	})
}

// Whoever finds the provider connection taken by a recording is told until when, also by the moment.
func TestARecordingInTheWaySaysItsEndByTheMomentToo(t *testing.T) {
	half := time.Date(2000, 1, 1, 7, 32, 0, 0, time.UTC)
	withTVs(t, func(h *home) {
		defer h.record(abc, "Jeopardy", half)()
		c := h.sheet(tv, cnn, unasked)
		if c == nil || c.TitleTimed != "Recording Jeopardy until "+Stamp(half) {
			t.Errorf("sheet %+v", c)
		}
	})
}
