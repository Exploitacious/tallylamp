package play

import (
	"context"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// Where the second picture, watching privately and the house's services meet.

// outsiders stands for the two services: what is told of watching, and what is looked for by itself.
type outsiders struct {
	said []string // "watched m:x", "playing m:x", "paused m:x"
}

func (o *outsiders) Watched(_ context.Context, _ model.Viewer, key string) {
	o.said = append(o.said, "watched "+key)
}
func (o *outsiders) Playing(_ model.Viewer, key, state string, _ float64) {
	o.said = append(o.said, state+" "+key)
}
func (o *outsiders) Kept(context.Context, string) ([]HouseText, error)   { return nil, nil }
func (o *outsiders) Text(context.Context, string, int64) ([]byte, error) { return nil, ErrNotFound }
func (o *outsiders) Began(_ model.Viewer, key, _ string, _ []api.TextTrack, _ api.Caps) {
	o.said = append(o.said, "looked "+key)
}

func (h *home) outsiders() *outsiders {
	o := &outsiders{}
	h.p.d.Watcher, h.p.d.Subtitles = o, o
	return o
}

// ran says that a film or an episode ran to its end.
func (h *home) ran(who model.Viewer, s *api.Session) {
	h.t.Helper()
	h.beat(who, s, api.Beat{Seq: 1000, Pos: s.Duration, State: "ended", Played: 1, Act: "seek"})
	h.p.Stop(who, s.ID)
	synctest.Wait()
}

// Nothing of a private session is told to anybody outside, and nothing is looked for by itself.
func TestAPrivateSessionIsToldToNobody(t *testing.T) {
	inHome(t, func(h *home) {
		o := h.outsiders()
		s := h.play(sam, "m:heat-1995", private)
		h.watch(sam, s, 600, time.Minute)
		h.beat(sam, s, api.Beat{Pos: 700, State: "paused", Act: "seek"})
		h.ran(sam, s)
		if len(o.said) != 0 {
			t.Errorf("told of a private film: %v", o.said)
		}
	})
	// The switch while a film plays: "playing" is taken back, and nothing follows.
	inHome(t, func(h *home) {
		o := h.outsiders()
		s := h.play(sam, "m:heat-1995")
		h.watch(sam, s, 600, time.Minute)
		h.p.Private(sam.Screen, true)
		h.watch(sam, s, 700, time.Minute)
		h.ran(sam, s)
		want := []string{"looked m:heat-1995", "playing m:heat-1995", "paused m:heat-1995"}
		if !slices.Equal(o.said, want) {
			t.Errorf("told %v, want %v", o.said, want)
		}
	})
}

// A beat that was held up writes nothing when the screen it comes from is private by then, also after a
// restart, which forgets which sessions were.
func TestALateBeatOfAScreenThatIsPrivateWritesNothing(t *testing.T) {
	inHome(t, func(h *home) {
		o := h.outsiders()
		s := h.play(sam, "m:heat-1995")
		h.watch(sam, s, 600, time.Minute)
		h.p.Stop(sam, s.ID)
		synctest.Wait()
		var before Place
		h.under(func() { before = h.store.places[sam.Profile+"m:heat-1995"] })
		o.said = nil
		now := sam
		now.Private = true
		if _, err := h.p.Beat(t.Context(), now, "gone-with-the-restart", api.Beat{Pos: s.Duration, State: "ended", Act: "seek", Key: "m:heat-1995"}); err != nil {
			t.Fatal(err)
		}
		h.under(func() {
			if after := h.store.places[sam.Profile+"m:heat-1995"]; after != before {
				t.Errorf("written: %+v", after)
			}
		})
		if len(o.said) != 0 {
			t.Errorf("told: %v", o.said)
		}
	})
}

// A second picture counts like a first: its place, its history and what is told of it. It is not what the
// screen is on, so it does not become the screen's last channel.
func TestASecondPictureCountsLikeAFirst(t *testing.T) {
	inHome(t, func(h *home) {
		o := h.outsiders()
		h.here("movie:9")
		main := h.play(sam, "m:dune-2021")
		small := h.play(sam, "m:heat-1995", with(main))
		h.watch(sam, small, 600, time.Minute)
		h.ran(sam, small)
		h.under(func() {
			if p := h.store.places[sam.Profile+"m:heat-1995"]; !p.Done {
				t.Errorf("no place for the second picture: %+v", p)
			}
			if _, ok := h.store.sittings[small.ID]; !ok {
				t.Errorf("the second picture is not in the history: %v", h.store.sittings)
			}
		})
		if !slices.Contains(o.said, "watched m:heat-1995") {
			t.Errorf("not told: %v", o.said)
		}
	})
	inHome(t, func(h *home) {
		h.here("movie:9")
		main := h.play(sam, "m:heat-1995")
		small := h.play(sam, "c:us:espn", with(main))
		h.alive(sam, 3*time.Minute, small) // a channel is history after two
		h.under(func() {
			if len(h.store.screens) != 0 {
				t.Errorf("the corner picture became the screen's channel: %v", h.store.screens)
			}
			if _, ok := h.store.sittings[small.ID]; !ok {
				t.Errorf("no history of the second channel: %v", h.store.sittings)
			}
		})
	})
}
