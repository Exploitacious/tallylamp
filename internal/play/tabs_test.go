package play

import (
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
)

// Two tabs of one browser are one screen. What the second one plays ends the first one's session, which is told where the
// screen went: without a word it took the session for lost and took the line back. What a page opens in place of its
// own names that, and says nothing.
func TestASecondTabIsToldWhereTheScreenWent(t *testing.T) {
	inHome(t, func(h *home) {
		one := h.play(sam, espn)
		time.Sleep(time.Second)
		h.watch(sam, one, 0, 10*time.Second)
		two := h.play(sam, cnn) // the other tab: it has nothing to replace
		time.Sleep(time.Second)
		st := stopped(t, h, sam.Screen)
		if st == nil || st.Session != one.ID || st.Title != "This device switched to CNN in another tab" || !st.Saved || st.Resume == nil {
			t.Fatalf("the first tab heard %+v", st)
		}
		reply, err := h.p.Beat(t.Context(), sam, one.ID, api.Beat{Seq: 99, State: "playing"})
		if err != nil || reply.OK || reply.Stopped == nil {
			t.Errorf("and its beat: %+v, %v", reply, err)
		}

		three := h.play(sam, espn, func(r *api.PlayRequest) { r.Replace = two.ID }) // the same tab, another channel
		time.Sleep(time.Second)
		reply, err = h.p.Beat(t.Context(), sam, two.ID, api.Beat{Seq: 99, State: "playing"})
		if err != nil || reply.Stopped != nil {
			t.Errorf("what a page replaced itself: %+v, %v", reply, err)
		}
		h.p.Stop(sam, three.ID)
	})
}
