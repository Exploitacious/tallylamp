package play

import (
	"slices"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// Two apps of ours on one box, as an old one and the one that takes its place: what the one that is gone has
// left on the line is no reason to ask whoever sits in front of the box about it.
func TestAnAppThatIsGoneGivesWayOnItsOwnBox(t *testing.T) {
	old := model.Viewer{Profile: "p1", Name: "Sam", Screen: "old", Where: "Probe on the box", Adult: true, Near: "192.0.2.7"}
	now := model.Viewer{Profile: "p3", Name: "Ada", Screen: "new", Where: "Living room TV", Adult: true, Near: "192.0.2.7"}
	elsewhere := now
	elsewhere.Screen, elsewhere.Near = "bed", "192.0.2.8"
	unknown := now
	unknown.Near = ""
	// watches puts the old app on ESPN and ends it: no word any more, and its event stream closes with it when linked is false.
	watches := func(h *home, linked bool) *api.Session {
		h.hub.online = []model.Viewer{old, now, elsewhere}
		s := h.play(old, espn)
		h.watch(old, s, 0, 20*time.Second)
		if !linked {
			h.hub.mu.Lock()
			h.hub.online = slices.DeleteFunc(slices.Clone(h.hub.online), func(v model.Viewer) bool { return v.Screen == "old" })
			h.hub.mu.Unlock()
		}
		return s
	}

	inHome(t, func(h *home) {
		watches(h, false)
		time.Sleep(10 * time.Second)
		began := time.Now()
		h.play(now, cnn)
		if d := time.Since(began); d > 3*time.Second {
			t.Errorf("it took %v", d)
		}
	})
	inHome(t, func(h *home) { // pressed at once: it waits for the beat that does not come, and then it is sure
		watches(h, false)
		time.Sleep(time.Second)
		began := time.Now()
		h.play(now, cnn)
		if d := time.Since(began); d < 3*time.Second || d > 9*time.Second {
			t.Errorf("it took %v", d)
		}
	})
	inHome(t, func(h *home) { // the box lost its power: nobody closed the event stream, and two beats did not come
		watches(h, true)
		time.Sleep(13 * time.Second)
		h.play(now, cnn)
	})
	inHome(t, func(h *home) { // it is there after all, behind one address as in a house behind a proxy
		s := watches(h, false)
		time.Sleep(time.Second)
		go func() {
			time.Sleep(2 * time.Second)
			h.beat(old, s, api.Beat{Pos: 22, State: "playing"})
		}()
		expect(t, h.sheet(now, cnn), "Sam is watching ESPN on Probe on the box", "", "join|Watch it too", "ask|Ask to switch", "switch|Switch now|Stops Probe on the box; their place is kept")
	})
	inHome(t, func(h *home) { // linked and heard a moment ago
		watches(h, true)
		began := time.Now()
		h.sheet(now, cnn)
		if d := time.Since(began); d > 3*time.Second {
			t.Errorf("the question took %v", d)
		}
	})
	for _, who := range []model.Viewer{elsewhere, unknown} {
		inHome(t, func(h *home) { // somebody else's screen, and an address that says nothing, ask as ever
			watches(h, false)
			time.Sleep(10 * time.Second)
			h.sheet(who, cnn)
		})
	}
	inHome(t, func(h *home) { // the same channel is joined, and nobody waits
		watches(h, false)
		time.Sleep(time.Second)
		began := time.Now()
		if s := h.play(now, espn); !s.Joined || time.Since(began) > 3*time.Second {
			t.Errorf("joined %v after %v", s.Joined, time.Since(began))
		}
	})
}
