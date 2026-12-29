package play

import (
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
)

// The line names a running recording by its booking, says when it ends and that it keeps only a part, and tells somebody
// who is not to hear of it neither its name nor the next one's.
func TestTheLineNamesTheBooking(t *testing.T) {
	inHome(t, func(h *home) {
		end := time.Now().Add(20 * time.Minute)
		defer h.record(abc, "Last fifteen minutes", end)()
		if l := h.p.LineFor(sam); l.Recording == nil || l.Recording.Card.Title != "Last fifteen minutes" || l.Until != end.Unix() || l.Say != "Recording Last fifteen minutes" {
			t.Errorf("the line: %q until %d, %+v", l.Say, l.Until, l.Recording)
		}
		h.under(func() {
			h.recs.running.Part, h.recs.running.Bytes = "Harbor News", 1<<20
			h.recs.next = &api.Recording{ID: 8, Channel: cnn, State: "scheduled", Card: api.Card{Key: "r:8", Title: "Late film"}}
		})
		l := h.p.LineFor(sam)
		if l.Say != "Recording part: Last fifteen minutes" || l.Recording == nil || l.Recording.Bytes != 0 || l.Next == nil {
			t.Errorf("a part: %q, %+v, next %+v", l.Say, l.Recording, l.Next)
		}
		h.under(func() { h.recs.hidden = map[int64]bool{7: true, 8: true} })
		if l := h.p.LineFor(mila); l.Say != "Recording something" || l.Recording != nil || l.Next != nil {
			t.Errorf("a child: %q, %+v, next %+v", l.Say, l.Recording, l.Next)
		}
	})
}

// A screen that began a recording while it was still to grow goes by its real length once it is over, and so does
// everybody's place in it.
func TestAPlaceInARecordingThatEnds(t *testing.T) {
	inHome(t, func(h *home) {
		now := time.Now().Unix()
		h.under(func() {
			h.recs.all = map[int64]api.Recording{4: {ID: 4, Channel: cnn, State: "recording", Start: now, Stop: now + 900, Card: api.Card{Key: "r:4"}}}
		})
		s := h.play(sam, "r:4")
		if s.Duration != 900 {
			t.Fatalf("runs %v", s.Duration)
		}
		h.watch(sam, s, 0, 40*time.Second)
		h.under(func() { h.recs.lengths = map[int64]float64{4: 73} })
		h.p.Measured(t.Context(), 4, 73)
		place := func() Place {
			t.Helper()
			pl, ok, err := h.store.Place(t.Context(), sam.Profile, "r:4")
			if err != nil || !ok {
				t.Fatalf("no place: %v", err)
			}
			return pl
		}
		if pl := place(); pl.Pos != 40 || pl.Dur != 73 || pl.Done {
			t.Errorf("at the end of it: %+v", pl)
		}
		h.watch(sam, s, 40, 10*time.Second)
		if pl := place(); pl.Pos != 50 || pl.Dur != 73 || pl.Done {
			t.Errorf("watching on: %+v", pl)
		}
		h.watch(sam, s, 50, 20*time.Second)
		if pl := place(); !pl.Done {
			t.Errorf("near its end it is watched: %+v", pl)
		}
		h.p.Stop(sam, s.ID)

		// Played again, it is as long as there is of it, whatever was booked.
		h.under(func() {
			r := h.recs.all[4]
			r.State = "partial"
			h.recs.all[4] = r
		})
		if s := h.play(sam, "r:4"); s.Duration != 73 {
			t.Errorf("runs %v", s.Duration)
		}
	})
}
