package play

import (
	"slices"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
)

// A channel becomes a screen's last one once it was watched for a while, not when it was
// zapped through, and not when it is for adults.
func TestAScreensLastChannel(t *testing.T) {
	kept := func(h *home) []string {
		h.store.mu.Lock()
		defer h.store.mu.Unlock()
		return slices.Clone(h.store.screens)
	}
	inHome(t, func(h *home) {
		s := h.play(mila, espn)
		time.Sleep(time.Second)
		h.watch(mila, s, 0, 5*time.Second)
		if got := kept(h); len(got) != 0 {
			t.Fatalf("after five seconds: %v", got)
		}
		h.watch(mila, s, 0, 5*time.Second)
		if got := kept(h); !slices.Equal(got, []string{"ipad " + espn}) {
			t.Fatalf("after ten: %v", got)
		}
		h.watch(mila, s, 0, time.Minute)
		s = h.play(mila, cnn, func(r *api.PlayRequest) { r.Replace = s.ID })
		time.Sleep(time.Second)
		h.watch(mila, s, 0, 5*time.Second)
		h.p.Stop(mila, s.ID) // zapped through
		if got := kept(h); !slices.Equal(got, []string{"ipad " + espn}) {
			t.Errorf("once a session, and not for a look: %v", got)
		}
	})
	inHome(t, func(h *home) {
		h.under(func() {
			c := h.cat.channels[espn]
			c.Adult = true
			h.cat.channels[espn] = c
		})
		s := h.play(sam, espn)
		time.Sleep(time.Second)
		h.watch(sam, s, 0, time.Minute)
		if got := kept(h); len(got) != 0 {
			t.Errorf("a channel for adults: %v", got)
		}
	})
}
