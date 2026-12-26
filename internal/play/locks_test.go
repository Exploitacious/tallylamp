package play

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
)

func TestALockedChannelNeedsThePIN(t *testing.T) {
	inHome(t, func(h *home) {
		h.cat.locked["c:us:espn"] = true
		h.cat.locked["c:us:espn-plus-136"], h.cat.locked["e:20000101:devils-rangers"] = true, true
		h.recs.all = map[int64]api.Recording{7: {ID: 7, Channel: "c:us:espn", State: "done", Card: api.Card{Key: "r:7"}, Start: 1, Stop: 2}}
		room := model.Viewer{Profile: sam.Profile, Name: "Sam", Screen: "tv", Where: "TV", Adult: true, Shut: true}
		for _, key := range []string{"c:us:espn", "e:20000101:devils-rangers", "r:7"} {
			if s, c, err := h.press(room, key); !errors.Is(err, ErrShut) {
				t.Errorf("%s: %+v %+v %v", key, s, c, err)
			}
			with := room
			with.Opened = key
			if _, _, err := h.press(with, key); errors.Is(err, ErrShut) {
				t.Errorf("%s with the PIN for it: %v", key, err)
			}
		}
		h.cat.locked["c:us:abc"] = true
		s, _, err := h.press(room, "c:us:cnn")
		if err != nil {
			t.Fatalf("another channel: %v", err)
		}
		if s.Prev == nil || s.Prev.Lock != api.LockShut || s.Prev.On != nil || s.Next.Lock != "" {
			t.Errorf("its neighbors: %+v %+v", s.Prev, s.Next)
		}
	})
}

// Whoever may not see a locked channel hears that something is on, and not what.
func TestTheLineSaysNothingAboutALockedChannel(t *testing.T) {
	inHome(t, func(h *home) {
		h.cat.programs["c:us:espn"] = []model.Program{{Start: time.Now().Unix() - 60, Stop: time.Now().Unix() + 3600, Title: "The Big Fight"}}
		h.play(sam, "c:us:espn")
		h.cat.locked["c:us:espn"] = true
		room := ada
		room.Shut = true
		l := h.p.LineFor(room)
		if l.Card != nil || l.Join != nil || strings.Contains(l.Say, "ESPN") || l.State != "busy" {
			t.Errorf("the lamp: %+v", l)
		}
		c := h.sheet(room, "c:us:cnn")
		if text := c.Title + c.Body; strings.Contains(text, "ESPN") || strings.Contains(text, "Fight") {
			t.Errorf("the sheet: %q", text)
		}
		for _, o := range c.Options {
			if o.ID == "join" {
				t.Error("it offers to watch along")
			}
		}
		if l := h.p.LineFor(sam); l.Card == nil || !strings.Contains(l.Say, "ESPN") {
			t.Errorf("on a grown-up's own screen: %+v", l)
		}
	})
}

// A channel that is locked while a shared screen shows it stops there. One that was opened with a
// PIN plays on when the time of the PIN is over.
func TestLockingWhatIsOn(t *testing.T) {
	inHome(t, func(h *home) {
		room := ada
		room.Shut = true
		s := h.play(room, "c:us:espn")
		h.watch(room, s, 0, 10*time.Second)
		h.cat.mu.Lock()
		h.cat.locked["c:us:espn"] = true
		h.cat.mu.Unlock()
		if h.beat(room, s, api.Beat{Pos: float64(time.Now().Unix()), State: "playing"}).OK {
			t.Error("it plays on")
		}
		with := room
		with.Shut = false // for half an hour
		s = h.play(with, "c:us:espn")
		if h.watch(room, s, 0, 10*time.Second); t.Failed() {
			t.Error("it stopped with the time of the PIN")
		}
	})
}
