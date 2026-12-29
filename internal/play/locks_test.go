package play

import (
	"errors"
	"strings"
	"testing"
	"testing/synctest"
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

// What a PIN let in plays on when its time is over, and for as long names itself to whoever watches it, and to nobody else.
func TestWhatPlaysHereMayBeRead(t *testing.T) {
	inHome(t, func(h *home) {
		h.cat.locked["c:us:espn"] = true
		room := model.Viewer{Profile: sam.Profile, Name: "Sam", Screen: "tv", Where: "TV", Adult: true, Shut: true}
		if key := h.p.OpenHere(room); key != "" {
			t.Errorf("nothing is on: %q", key)
		}
		with := room
		with.Opened = "c:us:espn"
		s := h.play(with, "c:us:espn")
		if key := h.p.OpenHere(room); key != "c:us:espn" {
			t.Errorf("it plays: %q", key)
		}
		other, child := room, room
		other.Screen, child.Profile = "bed", mila.Profile
		if a, b := h.p.OpenHere(other), h.p.OpenHere(child); a+b != "" {
			t.Errorf("on another screen %q, for a child who is chosen there %q", a, b)
		}
		h.p.Stop(room, s.ID)
		if key := h.p.OpenHere(room); key != "" {
			t.Errorf("it is over: %q", key)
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

// The PIN of a screen that asks every time is good for two minutes, and what it opened for the whole evening: a jump to what is
// not loaded, and a reconnect by itself, are the same program going on. Anything else asks again.
func TestWhatPlaysGoesOnWhenThePINIsOver(t *testing.T) {
	const espn, game = "c:us:espn", "e:20000101:devils-rangers"
	inHome(t, func(h *home) {
		h.under(func() {
			for _, k := range []string{espn, "c:us:abc", "c:us:espn-plus-136", game} {
				h.cat.locked[k] = true
			}
			h.recs.all = map[int64]api.Recording{7: {ID: 7, Channel: espn, State: "done", Card: api.Card{Key: "r:7"}, Start: 1, Stop: 2000}}
			for _, k := range []string{espn, "c:us:espn-plus-136"} {
				h.live.spans[k] = []model.Stretch{{From: time.Now().Add(-time.Hour), To: time.Now().Add(3 * time.Hour)}}
			}
		})
		room := model.Viewer{Profile: sam.Profile, Name: "Sam", Screen: "tv", Where: "TV", Adult: true, Shut: true}
		opened := func(key string) model.Viewer { v := room; v.Opened = key; return v }
		goOn := func(id string) func(*api.PlayRequest) {
			return func(r *api.PlayRequest) { r.Replace, r.Again = id, true }
		}
		for _, key := range []string{espn, game, "r:7"} {
			s := h.play(opened(key), key)
			h.watch(room, s, 0, 3*time.Minute)
			if key != "r:7" {
				for range 2 { // and from there once more
					n, c, err := h.p.Seek(h.t.Context(), room, s.ID, api.SeekRequest{Start: time.Now().Add(-90 * time.Second).Unix()})
					if err != nil || c != nil {
						t.Fatalf("%s: a jump: %+v %v", key, c, err)
					}
					s = n
					h.watch(room, s, 0, 3*time.Minute)
				}
			}
			s = h.play(room, key, goOn(s.ID))
			h.watch(room, s, 0, 10*time.Second)
			if s.Next != nil && s.Next.Key == "c:us:abc" && s.Next.On != nil || s.Prev != nil && s.Prev.Key == "c:us:abc" && s.Prev.On != nil {
				t.Errorf("%s: it says what is on beside it, which is locked: %+v %+v", key, s.Prev, s.Next)
			}
			if _, _, err := h.press(room, "c:us:abc", goOn(s.ID)); !errors.Is(err, ErrShut) {
				t.Errorf("%s: it opens another channel: %v", key, err)
			}
			other := room
			other.Screen = "elsewhere"
			if _, _, err := h.press(other, key, goOn(s.ID)); !errors.Is(err, ErrShut) {
				t.Errorf("%s: it opens on another screen: %v", key, err)
			}
			h.p.Stop(room, s.ID)
			_, _, err := h.press(room, key, goOn(s.ID))
			if _, body := Explain(err); body.Code != "locked" || body.Key != key {
				t.Errorf("%s: what is over goes on: %+v", key, body)
			}
		}
		// What nobody opened with a PIN has no such right: it was locked while it played.
		h.under(func() { h.cat.locked[espn] = false })
		s := h.play(room, espn)
		h.under(func() { h.cat.locked[espn] = true })
		_, _, err := h.p.Seek(h.t.Context(), room, s.ID, api.SeekRequest{Start: time.Now().Add(-time.Minute).Unix()})
		if _, body := Explain(err); body.Code != "locked" || body.Key != espn {
			t.Errorf("a jump in what was locked just now: %+v", body)
		}
	})
}

// A recording is due on a locked channel while the TV has the line. Every grown-up is asked, also at a screen where nobody
// typed the PIN, and on phones that are away: there it is a recording and nothing more.
func TestTheQuestionAboutARecordingOfALockedChannel(t *testing.T) {
	const espn, abc = "c:us:espn", "c:us:abc"
	due := Due{Title: "The Big Fight", Channel: abc, On: "ABC", Must: true}
	ask := func(h *home) {
		d := due
		d.Start = time.Now().Add(10 * time.Minute)
		d.By = d.Start
		go func() { h.p.AskAboutRecording(h.t.Context(), d) }()
		synctest.Wait()
	}
	const plain, named = "A recording starts at 12:10 AM, but the living room TV is streaming.", "The Big Fight records at 12:10 AM, but the living room TV is streaming."
	inHome(t, func(h *home) {
		room := ada
		room.Shut = true
		late := model.Viewer{Profile: "p4", Name: "Noor", Screen: "kitchen", Where: "Kitchen", Adult: true, Shut: true}
		h.under(func() { h.cat.locked[abc] = true; h.hub.online = []model.Viewer{sam, room} })
		h.tvIsOn("live:espn1", espn, "ESPN")
		ask(h)
		for screen, want := range map[string]string{"desk": named, "sofa": plain} {
			q := got[api.Prompt](h.hub, screen)
			if len(q) != 1 || q[0].Title != want || h.open(screen).Title != want {
				t.Errorf("%s: %+v", screen, q)
			}
		}
		if m := got[string](h.hub, "away"); len(m) != 1 || strings.Contains(m[0], "Fight") || !strings.Contains(m[0], plain) {
			t.Errorf("sent to phones: %q", m)
		}
		if q := h.p.PromptsFor(late); len(q) != 1 || q[0].Title != plain {
			t.Errorf("somebody who comes later: %+v", q)
		}
		if q := h.p.PromptsFor(room); len(q) != 1 || q[0].Title != plain {
			t.Errorf("the same screen once more: %+v", q)
		}
		late.Shut = false // the PIN was typed there
		if q := h.p.PromptsFor(late); len(q) != 1 || q[0].Title != named {
			t.Errorf("after the PIN: %+v", q)
		}
	})
	// It is on nobody's lock: everybody reads it, as before.
	inHome(t, func(h *home) {
		h.tvIsOn("live:espn1", espn, "ESPN")
		ask(h)
		if m := got[string](h.hub, "away"); len(m) != 1 || !strings.Contains(m[0], named) {
			t.Errorf("sent to phones: %q", m)
		}
	})
	// A viewer who is in its way, and whose half hour with the PIN is over since they began.
	inHome(t, func(h *home) {
		h.play(ada, espn)
		room := ada
		room.Shut = true
		h.under(func() { h.cat.locked[abc] = true; h.hub.online = []model.Viewer{sam, room} })
		ask(h)
		if q := h.open("sofa"); q == nil || strings.Contains(q.Title, "Fight") {
			t.Errorf("whoever watches: %+v", q)
		}
	})
	// Nor do they read which game somebody wants instead, or has put on.
	inHome(t, func(h *home) {
		h.watch(ada, h.play(ada, espn), 0, 10*time.Second)
		room := ada
		room.Shut = true
		h.under(func() {
			h.cat.locked["c:us:espn-plus-136"], h.cat.locked["e:20000101:devils-rangers"] = true, true
			h.hub.online = []model.Viewer{sam, room}
		})
		noor := model.Viewer{Profile: "p4", Name: "Noor", Screen: "kitchen", Where: "Kitchen", Adult: true}
		go func() { _, _, _ = h.press(noor, "e:20000101:devils-rangers", choose("ask")) }()
		synctest.Wait()
		if q := h.open("sofa"); q == nil || strings.Contains(q.Title, "Devils") {
			t.Errorf("asked: %+v", q)
		}
		h.sheet(sam, "e:20000101:devils-rangers")
		h.play(sam, "e:20000101:devils-rangers", choose("switch"))
		if s := stopped(t, h, "sofa"); s == nil || s.Title != "Sam switched to something else" {
			t.Errorf("told: %+v", s)
		}
	})
}
