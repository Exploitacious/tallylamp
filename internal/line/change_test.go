package line

import (
	"errors"
	"fmt"
	"io"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// The engine notices that we hung up when it next writes to us, and turns everybody away
// until then. Whatever is opened after a stream of ours gets in all the same, and nobody else
// is ever blamed for our own tail.
func TestChangingOver(t *testing.T) {
	later := at(person(model.Viewer{}, dune), model.PriFetch)
	program := at(person(sam, cnn), model.PriRecording)
	for _, c := range []struct {
		name        string
		from, to    model.Claim
		same        bool // under the same grant: a seek, or picking a stream up again
		stopsForIt  bool // the second claim is what ends the first
		stoppedByUs bool // somebody pressed stop, and then play
	}{
		{name: "next episode", from: person(sam, dune), to: person(sam, "movie:4"), stopsForIt: true},
		{name: "film to channel", from: person(sam, dune), to: person(sam, espn), stopsForIt: true},
		{name: "channel to film", from: person(sam, espn), to: person(sam, dune), stopsForIt: true},
		{name: "channel to channel", from: person(sam, espn), to: person(sam, cnn), stopsForIt: true},
		{name: "a seek in a film", from: person(sam, dune), same: true},
		{name: "a channel is picked up again", from: person(sam, espn), same: true},
		{name: "stop, then play", from: person(sam, dune), to: person(sam, dune), stoppedByUs: true},
		{name: "a recording is over, and somebody watches", from: program, to: person(mila, dune)},
		{name: "fetching gives way to a person", from: later, to: person(sam, "movie:4"), stopsForIt: true},
	} {
		for _, notice := range []time.Duration{0, 300 * time.Millisecond, time.Second, 2 * time.Second, 3 * time.Second} {
			for _, mute := range []bool{true, false} {
				t.Run(fmt.Sprintf("%s, %v, mute %v", c.name, notice, mute), func(t *testing.T) {
					world(t, func(t *testing.T, h *house, l *Line) {
						h.mute = mute
						h.notice, h.latency, h.patience = notice, 500*time.Millisecond, 2500*time.Millisecond
						g := must(t, l, c.from)
						rc := hold(t, h, l, g, c.from.Source)
						time.Sleep(20 * time.Second)

						src := c.from.Source
						switch {
						case c.same:
						case c.stopsForIt:
							src = c.to.Source
							g = must(t, l, c.to)
						case c.stoppedByUs:
							if err := l.Stop(t.Context(), sam, "off"); err != nil {
								t.Fatal(err)
							}
							fallthrough
						default:
							rc.Close()
							g.Release()
							src = c.to.Source
							g = must(t, l, c.to)
						}
						done := make(chan struct{})
						go func() { // what the lamp says in the meantime
							for {
								s := l.Status()
								if len(s.Others) > 0 || s.State == model.LineUnknown {
									t.Errorf("our own tail is somebody else: %+v", s)
								}
								select {
								case <-l.Changed():
								case <-done:
									return
								}
							}
						}()
						began := time.Now()
						next, err := l.Gate(h).OpenLive(t.Context(), src)
						close(done)
						if err != nil {
							t.Fatalf("after %v: %v", time.Since(began), err)
						}
						limit := notice + tailSteps[len(tailSteps)-1] + h.latency
						if !mute && !film(c.from.Source) {
							limit = h.latency + 100*time.Millisecond // it was told
						}
						if d := time.Since(began); d > limit {
							t.Errorf("let in after %v", d)
						}
						if _, err := next.Read(make([]byte, 188)); err != nil {
							t.Error(err)
						}
						next.Close()
						g.Release()
					})
				})
			}
		}
	}
}

// After our own stream, the lamp says what is true: the line is free, or ours again. The
// engine goes on listing the channel for a moment, first with us on it, then with nobody.
func TestTheLampAfterOurOwnStream(t *testing.T) {
	for _, seen := range []bool{true, false} { // whether anybody looked while it ran
		world(t, func(t *testing.T, h *house, l *Line) {
			h.notice = 3 * time.Second
			if seen {
				defer l.Care()()
			}
			g := must(t, l, person(sam, espn))
			rc, err := l.Gate(h).OpenLive(t.Context(), espn)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := io.ReadFull(rc, make([]byte, 188)); err != nil {
				t.Fatal(err)
			}
			if seen {
				time.Sleep(time.Minute)
			}
			rc.Close()
			g.Release()
			for range 40 {
				time.Sleep(100 * time.Millisecond)
				l.Look(t.Context())
				if s := l.Status(); s.State != model.LineFree || len(s.Others) > 0 {
					t.Fatalf("seen=%v: %s, %+v", seen, s.State, s.Others)
				}
			}
		})
	}
}

// A channel is listed with nobody on it while somebody is just coming on to it, and after
// everybody has left it. It is nobody the lamp could name. Nothing is opened over it in the TV
// app's name before it is clear which of the two it is.
func TestAChannelWithNobodyOnIt(t *testing.T) {
	for _, comes := range []bool{true, false} {
		withDoor(t, func(t *testing.T, h *house, l *Line) {
			h.with(func() {
				h.listed = []model.ExternalUse{{ID: "live|x|", Source: espn, Title: "ESPN", Client: "Another app", Started: time.Now(), Sharable: true, Empty: true}}
			})
			l.Look(t.Context())
			if s := l.Status(); s.State != model.LineFree || len(s.Others) > 0 {
				t.Errorf("%s, named: %+v", s.State, s.Others)
			}
			refused(t, l, at(person(model.Viewer{}, dune), model.PriFetch)) // which can wait and see
			g := must(t, l, person(sam, cnn))
			if comes {
				time.AfterFunc(time.Second, func() {
					h.with(func() { h.listed = nil })
					h.watchTV(espn, "ESPN")
				})
			}
			began := time.Now()
			_, err := l.Gate(h).OpenLive(t.Context(), cnn)
			if comes {
				g.Release()
				if s := l.Status(); !errors.Is(err, model.ErrLineBusy) || h.opens != 0 || s.Use.Title != "ESPN" || s.Ended[0].To == nil {
					t.Errorf("err = %v, %d openings, %+v", err, h.opens, s)
				}
				return
			}
			time.Sleep(headStart)
			if d := time.Since(began); err != nil || d > comingFor+3*time.Second || len(h.stops) != 1 || h.stops[0] != "live|x|" {
				t.Errorf("nobody came: err = %v after %v, stopped %v", err, d, h.stops)
			}
			g.Release()
		})
	}
}

// Somebody we cannot see is still found out, a little later than when nothing of ours has
// just ended.
func TestOurTailDoesNotHideOthersForever(t *testing.T) {
	world(t, func(t *testing.T, h *house, l *Line) {
		hold(t, h, l, must(t, l, person(sam, dune)), dune)
		time.Sleep(time.Minute)
		g := must(t, l, person(sam, "movie:4"))
		h.refuse, h.patience = true, 0
		began := time.Now()
		if _, err := l.Gate(h).OpenLive(t.Context(), "movie:4"); !errors.Is(err, model.ErrLineBusy) {
			t.Fatalf("err = %v", err)
		}
		if d := time.Since(began); d < 6*time.Second || d > tailFor+2*retryAfter {
			t.Errorf("told after %v", d)
		}
		// The holder asks again, as a film does: there is no second round of this.
		began = time.Now()
		if _, err := l.Gate(h).OpenLive(t.Context(), "movie:4"); err == nil || time.Since(began) > 0 {
			t.Errorf("err = %v after %v", err, time.Since(began))
		}
		g.Release()
	})
}
