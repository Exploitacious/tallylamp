package app

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/cmd/fakepanel/panel"
	"github.com/Exploitacious/tallylamp/internal/api"
)

// A screen that gives a play request up (somebody pressed Stop while it was tuning) has no session to end. The
// server lets go of the provider by itself, at once: not after the time a silent screen gets.
func TestARequestThatIsGivenUpHoldsNothing(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		fault string // what the provider does with the source; "" for a film it is slow to answer for
		film  bool
	}{
		"a channel the provider has not answered for": {fault: "stall"},
		"a channel that is only trickling in":         {fault: "slow"},
		"a film the provider has not answered for":    {film: true},
		"a film whose head is only trickling in":      {fault: "slow", film: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newHouse(t, func(s *setting) {
				if c.film && c.fault == "" {
					s.panel.Timing = panel.FastTiming()
					s.panel.Timing.MovieFirstByte = 20 * time.Second
				}
			})
			sam := h.signIn("Desk", h.sam)
			var key string
			if c.film {
				film := h.cat.films(t, 1, "mkv")[0]
				key = film.Key
				for _, x := range film.Copies {
					if c.fault == "" {
						break
					}
					if err := h.panel.SetFault(string(x.Source), panel.Fault{Mode: c.fault}); err != nil {
						t.Fatal(err)
					}
				}
			} else {
				ch := h.cat.plain(t, 1, nil)[0]
				key = ch.Key
				for _, v := range ch.Variants {
					if err := h.panel.SetFault(string(v.Source), panel.Fault{Mode: c.fault}); err != nil {
						t.Fatal(err)
					}
				}
			}
			body, err := json.Marshal(api.PlayRequest{Target: api.Target{Key: key}, Quality: "auto", Caps: api.Caps{MSE: true, MaxHeight: 1080}})
			if err != nil {
				t.Fatal(err)
			}
			ctx, giveUp := context.WithCancel(t.Context())
			defer giveUp()
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.web.URL+"/api/play", bytes.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			answered := make(chan error, 1)
			go func() {
				res, err := sam.client.Do(req)
				if err == nil {
					res.Body.Close()
				}
				answered <- err
			}()
			h.until(10*time.Second, "the provider to be asked", func() bool { return len(h.panel.Active()) > 0 })
			giveUp()
			if err := <-answered; err == nil {
				t.Fatal("it was answered before it was given up, so this says nothing")
			}
			// Far less than the 30 s a silent screen gets, and than the 10 s a channel is kept for somebody who comes back.
			h.until(3*time.Second, "the provider to be let go", func() bool { return len(h.panel.Active()) == 0 && !h.p.play.Watching() })
			h.noTwo()
		})
	}
}
