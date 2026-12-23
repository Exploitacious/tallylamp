package line

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// watched is a house whose engine says whom it turned away.
type watched struct {
	*house
	asked []model.SourceID
	mute  bool
}

func (w *watched) TurnedAway(context.Context) ([]model.SourceID, bool, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := w.asked
	w.asked = nil
	return out, !w.mute, nil
}

// tries is a TV app that goes on asking for a channel, until it has it or ctx ends.
func (w *watched) tries(ctx context.Context, src model.SourceID, title string) {
	for ctx.Err() == nil && !w.watchTV(src, title) {
		w.with(func() { w.asked = append(w.asked, src) })
		time.Sleep(4 * time.Second)
	}
}

func taking(t *testing.T, h *house, l *Line) *watched {
	t.Helper()
	w := &watched{house: h}
	l.SetEngine(w)
	l.Gate(h)
	w.with(func() { w.mayStop = true })
	w.watchTV(cnn, "CNN")
	time.Sleep(time.Second)
	c := person(sam, espn)
	c.Take = true
	stubborn(t, h, l, must(t, l, c), espn)
	time.Sleep(3 * time.Second)
	return w
}

// An adult has taken the line from the TV. It is told who waits, for as long as that lasts,
// and a press gives it back.
func TestTheTVWaitsAndIsGivenTheLineBack(t *testing.T) {
	withDoor(t, func(t *testing.T, h *house, l *Line) {
		w := taking(t, h, l)
		time.Sleep(20 * time.Second)
		s := l.Status()
		if s.Taken == nil || !s.Taken.Told || !s.Taken.Yields || s.Taken.From.Client != "Living room TV" || s.Taken.By.Name != "Sam" {
			t.Fatalf("taken = %+v", s.Taken)
		}
		if s.Taken.Waiting(time.Now()) {
			t.Error("nobody has asked, and somebody waits")
		}
		// A refusal of our own is not the TV's.
		w.with(func() { w.asked = append(w.asked, espn) })
		time.Sleep(10 * time.Second)
		if l.Status().Taken.Waiting(time.Now()) {
			t.Error("we wait for ourselves")
		}
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		go w.tries(ctx, dune, "Dune")
		time.Sleep(time.Minute)
		s = l.Status()
		if now := time.Now(); !s.Taken.Waiting(now) || s.Taken.Wants != dune || now.Sub(s.Taken.Since) < 45*time.Second {
			t.Fatalf("taken = %+v", s.Taken)
		}
		l.GiveBack("somebody else's", sam, "")
		if l.Status().Grant != s.Grant {
			t.Fatal("ended a stream that was not the one shown")
		}
		l.GiveBack(s.Grant, sam, "Sam gave the line back to the TV.")
		time.Sleep(6 * time.Second)
		l.Look(t.Context())
		s = l.Status()
		if s.Taken != nil || s.Use.External == nil || s.Use.Title != "Dune" {
			t.Errorf("the TV did not get it: %+v", s)
		}
		if e := s.Ended[len(s.Ended)-1]; e.Reason != "Sam gave the line back to the TV." || e.For.Title != "" {
			t.Errorf("ended = %+v", e)
		}
	})
}

// The program it was taken for is over: the TV may have it when it asks. Whoever watches on
// does not notice, as long as it does not.
func TestLettingTheTVInAgain(t *testing.T) {
	for _, waits := range []bool{true, false} {
		withDoor(t, func(t *testing.T, h *house, l *Line) {
			w := taking(t, h, l)
			ctx, stop := context.WithCancel(t.Context())
			defer stop()
			if waits {
				go w.tries(ctx, dune, "Dune")
			}
			time.Sleep(3 * time.Minute)
			l.LetIn(cnn) // not what we have
			if l.Status().Taken == nil {
				t.Fatal("let in by a word about something else")
			}
			opens := h.opens
			l.LetIn(espn)
			time.Sleep(12 * time.Second)
			s := l.Status()
			if waits {
				if s.Grant != "" || s.Use.Title != "Dune" || s.Ended[len(s.Ended)-1].To == nil {
					t.Errorf("the TV waited and did not get it: %+v", s)
				}
				return
			}
			if s.Grant == "" || s.Taken != nil || h.opens != opens+1 || !slices.Equal(h.names[len(h.names)-1:], []string{"tv"}) {
				t.Errorf("opened %d more times as %v, %+v", h.opens-opens, h.names, s)
			}
			if !h.watchTV(cnn, "CNN") {
				t.Error("the TV is still kept out")
			}
		})
	}
}

// An engine that cannot say whom it turned away: nobody claims to know.
func TestNobodyKnowsWhetherTheTVWaits(t *testing.T) {
	withDoor(t, func(t *testing.T, h *house, l *Line) {
		w := taking(t, h, l)
		w.with(func() { w.mute = true })
		time.Sleep(20 * time.Second)
		if s := l.Status().Taken; s == nil || s.Told || s.Waiting(time.Now()) {
			t.Errorf("taken = %+v", s)
		}
	})
}
