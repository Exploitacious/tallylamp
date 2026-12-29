package play

import (
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// lean plays on without a touch, saying so every 25 s: often enough to stay, for hours.
func lean(h *home, s *api.Session, d time.Duration) {
	h.t.Helper()
	for range int(d / (25 * time.Second)) {
		time.Sleep(25 * time.Second)
		if !h.beat(mila, s, api.Beat{Pos: float64(time.Now().Unix()), State: "playing", Played: 25}).OK {
			h.t.Fatal("the session ended while somebody was watching")
		}
	}
}

// "Still watching?" comes after the time the person chose, or the screen it plays on, or never.
func TestStillWatchingAfterTheChosenTime(t *testing.T) {
	hours := func(n int) func(*api.PlayRequest) {
		return func(r *api.PlayRequest) { r.Still = &n }
	}
	for _, c := range []struct {
		name   string
		person int
		screen []func(*api.PlayRequest)
		after  time.Duration // 0: never
	}{
		{"the person's", 2, nil, 2 * time.Hour},
		{"never", 0, nil, 0},
		{"the screen's over the person's", 4, []func(*api.PlayRequest){hours(1)}, time.Hour},
		{"a screen that never asks", 1, []func(*api.PlayRequest){hours(0)}, 0},
		{"a screen that asks a person who never is", 0, []func(*api.PlayRequest){hours(3)}, 3 * time.Hour},
	} {
		t.Run(c.name, func(t *testing.T) {
			inHome(t, func(h *home) {
				h.under(func() { h.store.prefs.StillHours = c.person })
				s := h.play(mila, espn, c.screen...)
				time.Sleep(time.Second) // for the first picture
				quiet := c.after - time.Minute
				if c.after == 0 {
					quiet = api.MaxStillHours*time.Hour + 30*time.Minute
				}
				lean(h, s, quiet)
				if q := h.open("ipad"); q != nil {
					t.Fatalf("asked too soon: %+v", q)
				}
				if c.after == 0 {
					return
				}
				lean(h, s, time.Minute+30*time.Second)
				if q := h.open("ipad"); q == nil || q.Title != sayStill {
					t.Fatalf("not asked after %v: %+v", c.after, q)
				}
			})
		})
	}
	// Going to another moment keeps the screen's choice.
	t.Run("after a seek", func(t *testing.T) {
		inHome(t, func(h *home) {
			s := h.play(mila, espn, hours(1))
			time.Sleep(time.Second)
			h.watch(mila, s, 0, 2*time.Minute)
			h.under(func() { h.live.spans[espn] = []model.Stretch{{From: time.Now().Add(-2 * time.Minute), To: time.Now()}} })
			next, _, err := h.p.Seek(h.t.Context(), mila, s.ID, api.SeekRequest{Start: time.Now().Unix() - 60})
			if err != nil || next == nil {
				t.Fatalf("seek: %+v %v", next, err)
			}
			time.Sleep(time.Second)
			lean(h, next, time.Hour+30*time.Second)
			if q := h.open("ipad"); q == nil || q.Title != sayStill {
				t.Errorf("after the seek: %+v", q)
			}
		})
	})
}

// The next episode and a reconnect start by themselves: the time since somebody was there goes
// on. Pressing play starts it anew.
func TestStillWatchingCountsOverWhatStartsByItself(t *testing.T) {
	for _, again := range []bool{true, false} {
		inHome(t, func(h *home) {
			one := 1
			s := h.play(mila, espn, func(r *api.PlayRequest) { r.Still = &one })
			time.Sleep(time.Second)
			lean(h, s, 40*time.Minute)
			next := h.play(mila, espn, func(r *api.PlayRequest) { r.Still, r.Again, r.Replace = &one, again, s.ID })
			time.Sleep(time.Second)
			lean(h, next, 21*time.Minute)
			if asked := h.open("ipad") != nil; asked != again {
				t.Errorf("by itself %v: asked %v after 61 minutes without a touch", again, asked)
			}
		})
	}
}
