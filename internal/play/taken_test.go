package play

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// knocking is an engine that says whom it turned away: a TV that goes on asking for asks.
type knocking struct {
	*fakeEngine
	asks model.SourceID
	mute bool
}

func (k *knocking) TurnedAway(context.Context) ([]model.SourceID, bool, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.asks == "" || k.mute {
		return nil, !k.mute, nil
	}
	return []model.SourceID{k.asks}, true, nil
}

// takes puts the TV on ESPN and Sam on CNN over it, with a program that ends in half an hour
// and one of an hour after it.
func takes(t *testing.T, h *home, k *knocking) *api.Session {
	t.Helper()
	k.fakeEngine = h.tv
	h.line.SetEngine(k)
	now := time.Now()
	h.under(func() {
		h.cat.programs[cnn] = []model.Program{
			{Start: now.Unix(), Stop: now.Add(30 * time.Minute).Unix(), Title: "News at Nine"},
			{Start: now.Add(30 * time.Minute).Unix(), Stop: now.Add(90 * time.Minute).Unix(), Title: "Late Desk"},
		}
	})
	h.tvIsOn("live:espn1", espn, "ESPN")
	h.sheet(sam, cnn)
	s := h.play(sam, cnn, choose("switch"))
	h.watch(sam, s, 0, 10*time.Second)
	return s
}

// The living room waits while a grown-up watches what they took the line for. Everybody sees
// that, the one who took it is told, and asked when their program is over.
func TestTheTVWaitsForTheLine(t *testing.T) {
	inHome(t, func(h *home) {
		s := takes(t, h, &knocking{asks: "live:espn1"})
		on := h.p.LineFor(sam).Taken
		if on == nil || !on.Waiting || !on.Back || on.Say != "Living room TV is waiting" || on.Note != "It keeps trying to stream while the connection is busy." {
			t.Fatalf("Sam sees %+v", on)
		}
		if kid := h.p.LineFor(mila).Taken; kid == nil || !kid.Waiting || kid.Back {
			t.Errorf("Mila sees %+v", kid)
		}
		h.watch(sam, s, 0, 5*time.Minute)
		var told []api.Notice
		for _, n := range got[api.Notice](h.hub, "desk") {
			if n.Action != nil && n.Action.ID == "give-back" {
				told = append(told, n)
			}
		}
		if len(told) != 1 || told[0].Say != "Living room TV is waiting to stream." {
			t.Errorf("Sam was told %+v", told)
		}
		if q := h.open("desk"); q != nil {
			t.Fatalf("asked in the middle of the program: %+v", q)
		}
		h.watch(sam, s, 0, 25*time.Minute)
		q := h.open("desk")
		if q == nil || q.Title != "News at Nine is over. Living room TV is waiting to stream." || q.Default != "back" || h.open("sofa") != nil {
			t.Fatalf("asked %+v", q)
		}
		if err := h.p.Answer(sam, q.ID, "keep"); err != nil {
			t.Fatal(err)
		}
		h.watch(sam, s, 0, 55*time.Minute)
		if q := h.open("desk"); q != nil || h.line.Status().Taken == nil {
			t.Fatalf("asked %+v, taken %+v", q, h.line.Status().Taken)
		}
		// The next one is over too, and nobody is there to say anything.
		h.watch(sam, s, 0, 5*time.Minute)
		if h.open("desk") == nil {
			t.Fatal("not asked again")
		}
		h.watch(sam, s, 0, 40*time.Second)
		time.Sleep(20 * time.Second)
		if st := stopped(t, h, "desk"); st == nil || st.Title != "Tallylamp returned the connection to the living room TV" || !st.Saved {
			t.Errorf("Sam was told %+v", st)
		}
		if h.line.Status().Grant != "" {
			t.Error("the line is still ours")
		}
	})
}

func TestGivingTheLineBack(t *testing.T) {
	inHome(t, func(h *home) {
		takes(t, h, &knocking{asks: "live:espn1"})
		if _, err := h.p.GiveBack(mila, ""); !errors.Is(err, errNotAllowed) {
			t.Errorf("a kid who is not watching: %v", err)
		}
		if _, err := h.p.GiveBack(ada, "somebody else"); !errors.Is(err, errChanged) {
			t.Errorf("another holder: %v", err)
		}
		b, err := h.p.GiveBack(ada, h.p.LineFor(ada).Holder)
		if err != nil || b.Say != "Living room TV can stream again." {
			t.Fatalf("%+v, %v", b, err)
		}
		if st := stopped(t, h, "desk"); st == nil || st.Title != "Ada returned the connection to the living room TV" {
			t.Errorf("Sam was told %+v", st)
		}
		if _, err := h.p.GiveBack(ada, ""); !errors.Is(err, errNotKept) {
			t.Errorf("twice: %v", err)
		}
	})
}

// What is not known is not claimed, and nobody is asked for nobody's sake.
func TestTheTVMayNotBeWaiting(t *testing.T) {
	inHome(t, func(h *home) {
		s := takes(t, h, &knocking{})
		if on := h.p.LineFor(sam).Taken; on == nil || on.Waiting || on.Say != "Playback on the living room TV was interrupted." || on.Note != sayHasNotAsked {
			t.Errorf("%+v", on)
		}
		h.watch(sam, s, 0, 32*time.Minute)
		if q := h.open("desk"); q != nil || h.line.Status().Grant == "" {
			t.Errorf("asked %+v", q)
		}
	})
	inHome(t, func(h *home) {
		s := takes(t, h, &knocking{mute: true})
		if on := h.p.LineFor(sam).Taken; on == nil || on.Waiting || on.Note != sayCantTell {
			t.Errorf("%+v", on)
		}
		h.watch(sam, s, 0, 30*time.Minute)
		if q := h.open("desk"); q == nil || q.Title != "News at Nine is over. Playback on the living room TV was interrupted." {
			t.Errorf("asked %+v", q)
		}
	})
}
