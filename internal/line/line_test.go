package line

import (
	"context"
	"errors"
	"io"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

const (
	espn = model.SourceID("live:1")
	cnn  = model.SourceID("live:2")
	dune = model.SourceID("movie:3")
)

var (
	sam  = model.Viewer{Profile: "p1", Name: "Sam", Screen: "s1", Where: "Desk", Adult: true}
	mila = model.Viewer{Profile: "p2", Name: "Mila", Screen: "s2", Where: "Kitchen iPad"}
)

func person(who model.Viewer, src model.SourceID) model.Claim {
	u := model.UseLive
	if film(src) {
		u = model.UseFilm
	}
	return model.Claim{Use: u, Source: src, Title: string(src), Priority: model.PriPerson, Who: who, Reason: who.Name + " switched."}
}

func take(c model.Claim) model.Claim { c.Take = true; return c }

func at(c model.Claim, p model.Priority) model.Claim {
	c.Priority = p
	switch p {
	case model.PriFetch:
		c.Use = model.UseFetch
	case model.PriRecording:
		c.Use, c.Who = model.UseRecording, model.Viewer{}
	}
	return c
}

// world runs fn with a line in front of a fake house, on a fake clock.
func world(t *testing.T, fn func(t *testing.T, h *house, l *Line)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		h := newHouse(t)
		l := New(h, nil)
		defer l.Close()
		fn(t, h, l)
	})
}

func must(t *testing.T, l *Line, c model.Claim) model.Grant {
	t.Helper()
	g, err := l.Claim(t.Context(), c)
	if err != nil {
		t.Fatalf("claim %s for %s: %v", c.Source, c.Who.Name, err)
	}
	return g
}

func refused(t *testing.T, l *Line, c model.Claim) *model.Busy {
	t.Helper()
	g, err := l.Claim(t.Context(), c)
	var b *model.Busy
	if !errors.As(err, &b) {
		t.Fatalf("claim %s for %s: got %v, %v; want Busy", c.Source, c.Who.Name, g, err)
	}
	return b
}

// hold opens the source and keeps reading until the grant is revoked, like a
// well-behaved ingest.
func hold(t *testing.T, h *house, l *Line, g model.Grant, src model.SourceID) io.ReadCloser {
	t.Helper()
	rc, err := l.Gate(h).OpenLive(t.Context(), src)
	if err != nil {
		t.Fatalf("open %s: %v", src, err)
	}
	if _, err := rc.Read(make([]byte, 188)); err != nil {
		t.Fatal(err)
	}
	go func() {
		select {
		case <-g.Revoked():
		case <-t.Context().Done():
		}
		rc.Close()
		g.Release()
	}()
	return rc
}

func TestWhoGivesWay(t *testing.T) {
	rec := at(person(sam, cnn), model.PriRecording)
	cases := []struct {
		name    string
		holder  model.Claim
		setup   func(*Line)
		claim   model.Claim
		granted bool
		canTake bool
	}{
		{"own change asks nothing", person(sam, espn), nil, person(sam, cnn), true, false},
		{"another person is refused", person(mila, espn), nil, person(sam, cnn), false, true},
		{"an adult who confirmed takes it", person(mila, espn), nil, take(person(sam, cnn)), true, false},
		{"a kid cannot take it", person(sam, espn), nil, take(person(mila, cnn)), false, false},
		{"a kid can move to another screen", person(mila, espn), nil, take(person(model.Viewer{Profile: "p2", Screen: "s9"}, cnn)), true, false},
		{"an own change still counts who joined", person(sam, espn),
			func(l *Line) { l.Watching(espn, []model.Viewer{sam, mila}) }, person(sam, cnn), false, true},
		{"nobody is left watching", person(mila, espn),
			func(l *Line) { l.Watching(espn, nil) }, person(sam, cnn), true, false},
		{"a holder that yields is not asked", person(sam, espn),
			func(l *Line) { l.Yield(espn, true) }, person(mila, cnn), true, false},
		{"a person outranks fetching", at(person(sam, dune), model.PriFetch), nil, person(mila, espn), true, false},
		{"a recording outranks fetching", at(person(sam, dune), model.PriFetch), nil, rec, true, false},
		{"fetching never displaces, even its own viewer", person(sam, espn), nil, at(person(sam, dune), model.PriFetch), false, true},
		{"a recording does not stop a person", person(sam, espn), nil, rec, false, false},
		{"a must-have recording does", person(mila, espn), nil, take(rec), true, false},
		{"but not another recording", at(person(mila, espn), model.PriRecording), nil, take(rec), false, false},
		{"a recording is not stopped by a claim", at(person(sam, espn), model.PriRecording), nil, person(sam, cnn), false, true},
		{"a kid cannot stop a recording", at(person(sam, espn), model.PriRecording), nil, take(person(mila, cnn)), false, false},
		{"an own change does not kill the recording on the channel", person(sam, espn),
			func(l *Line) { l.Recording(espn, &model.LineRecording{Title: "Jeopardy"}) }, person(sam, cnn), false, true},
		{"a late description of the last channel changes nothing", person(sam, espn),
			func(l *Line) { l.Yield(cnn, true) }, person(mila, cnn), false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			world(t, func(t *testing.T, h *house, l *Line) {
				first := must(t, l, c.holder)
				hold(t, h, l, first, c.holder.Source)
				if c.setup != nil {
					c.setup(l)
				}
				if c.granted {
					hold(t, h, l, must(t, l, c.claim), c.claim.Source)
					select {
					case <-first.Revoked():
					default:
						t.Error("the first holder was not told")
					}
					if first.Reason() != c.claim.Reason {
						t.Errorf("reason %q", first.Reason())
					}
					return
				}
				if b := refused(t, l, c.claim); b.CanTake != c.canTake || b.Holder.Title == "" {
					t.Errorf("busy = %+v", b)
				}
				select {
				case <-first.Revoked():
					t.Error("the holder was stopped by a refused claim")
				default:
				}
			})
		})
	}
}

func TestTwoClaimsInTheSameInstant(t *testing.T) {
	world(t, func(t *testing.T, _ *house, l *Line) {
		got := make(chan error, 2)
		for _, c := range []model.Claim{person(sam, espn), person(mila, cnn)} {
			go func() { _, err := l.Claim(t.Context(), c); got <- err }()
		}
		a, b := <-got, <-got
		if (a == nil) == (b == nil) {
			t.Errorf("want exactly one grant, got %v and %v", a, b)
		}
	})
}

func TestHolderThatNeverLetsGoIsCutOffAndReported(t *testing.T) {
	world(t, func(t *testing.T, h *house, l *Line) {
		stuck := must(t, l, person(sam, espn))
		rc, err := l.Gate(h).OpenLive(t.Context(), espn)
		if err != nil {
			t.Fatal(err)
		}
		began := time.Now()
		next := must(t, l, person(sam, cnn))
		if d := time.Since(began); d < letGo || d > letGo+cutWait {
			t.Errorf("handed over after %v", d)
		}
		if _, err := rc.Read(make([]byte, 1)); err == nil {
			t.Error("the stuck holder can still read")
		}
		if _, err := l.Gate(h).OpenLive(t.Context(), espn); !errors.Is(err, ErrNoGrant) {
			t.Errorf("the stuck holder opened again: %v", err)
		}
		if e := l.Status().Ended; len(e) != 1 || !e[0].Forced || e[0].Source != espn {
			t.Errorf("not reported: %+v", e)
		}
		stuck.Release() // far too late: must not touch the new holder
		stuck.Release()
		if s := l.Status(); s.Grant != next.ID() {
			t.Errorf("a stale release ended the new grant: %+v", s)
		}
	})
}

func TestClaimWhileTheHolderIsLeaving(t *testing.T) {
	world(t, func(t *testing.T, h *house, l *Line) {
		h.deaf = 500 * time.Millisecond
		g := must(t, l, person(sam, espn))
		go func() { _, _ = l.Gate(h).OpenLive(t.Context(), espn) }()
		time.Sleep(time.Second)
		go g.Release() // takes half a second: the opening ignores its cancellation
		time.Sleep(10 * time.Millisecond)
		hold(t, h, l, must(t, l, person(mila, cnn)), cnn)
	})
}

func TestTheClaimTheHolderStoppedForIsNext(t *testing.T) {
	world(t, func(t *testing.T, _ *house, l *Line) {
		_ = must(t, l, person(mila, espn)) // does not let go
		first := make(chan error, 1)
		go func() { _, err := l.Claim(t.Context(), take(at(person(sam, cnn), model.PriRecording))); first <- err }()
		synctest.Wait()
		if b := refused(t, l, person(sam, "live:9")); b.Holder.Use != model.UseRecording {
			t.Errorf("busy = %+v", b)
		}
		if err := <-first; err != nil {
			t.Errorf("a person slipped in front of it: %v", err)
		}
	})
}

func TestAbandonedClaimLeavesNothingBehind(t *testing.T) {
	world(t, func(t *testing.T, h *house, l *Line) {
		_ = must(t, l, person(sam, espn)) // never lets go
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if _, err := l.Claim(ctx, person(sam, cnn)); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("err = %v", err)
		}
		time.Sleep(letGo + cutWait)
		if s := l.Status(); s.Grant != "" || s.Next != nil {
			t.Errorf("status = %+v", s)
		}
		must(t, l, person(mila, cnn))
	})
}

func TestNewerRequestFromTheSameScreenWins(t *testing.T) {
	world(t, func(t *testing.T, _ *house, l *Line) {
		_ = must(t, l, person(sam, espn)) // never lets go, so the next two queue up
		first := make(chan error, 1)
		go func() { _, err := l.Claim(t.Context(), person(sam, cnn)); first <- err }()
		synctest.Wait()
		must(t, l, person(sam, "live:9"))
		if err := <-first; !errors.Is(err, ErrSuperseded) {
			t.Errorf("err = %v", err)
		}
	})
}

func TestAnotherAppHasIt(t *testing.T) {
	world(t, func(t *testing.T, h *house, l *Line) {
		h.watchTV(espn, "espn")
		b := refused(t, l, person(sam, cnn))
		if b.Holder.External == nil || b.Holder.Viewers[0].Name != "Living room TV" || !b.CanTake {
			t.Fatalf("busy = %+v", b)
		}
		if b := refused(t, l, take(person(mila, cnn))); b.CanTake {
			t.Error("a kid was offered the TV's stream")
		}
		if b := refused(t, l, at(person(sam, dune), model.PriFetch)); b.Unknown {
			t.Error("the holder is known")
		}
		refused(t, l, take(at(person(sam, cnn), model.PriRecording))) // must-have or not
		// The same channel is shared, not taken.
		g := must(t, l, person(sam, espn))
		hold(t, h, l, g, espn)
		l.Look(t.Context())
		if s := l.Status(); len(s.Others) != 1 || len(s.Use.Viewers) != 2 {
			t.Errorf("sharing: %+v", s)
		}
		// Leaving a shared channel would leave it with the TV, so it needs an answer
		// first, and Sam keeps watching meanwhile.
		if b := refused(t, l, person(sam, cnn)); b.Holder.External == nil {
			t.Errorf("busy = %+v", b)
		}
		select {
		case <-g.Revoked():
			t.Error("lost the shared channel to a refused claim")
		default:
		}
	})
}

func TestTakingItFromAnotherApp(t *testing.T) {
	world(t, func(t *testing.T, h *house, l *Line) {
		h.watchTV(espn, "espn")
		h.with(func() { h.mayStop, h.stopErrs = true, 1 })
		g := must(t, l, take(person(sam, cnn)))
		if len(h.stops) != 0 {
			t.Fatal("stopped the TV before asking for our own stream")
		}
		hold(t, h, l, g, cnn) // the fake fails the test when the order is wrong
		if len(h.stops) != 2 {
			t.Errorf("stops = %v, want one retry", h.stops)
		}
	})
}

// docs/LINE.md rule 12: a film somebody left paused on the TV is in nobody's way, and it is
// ended only when something else really comes in.
func TestAFilmLeftOnIsInNobodysWay(t *testing.T) {
	left := func(h *house) {
		h.watchTV(dune, "Dune")
		h.with(func() { h.tv.Idle, h.tv.Sharable, h.mayStop = true, false, true })
	}
	for name, claim := range map[string]model.Claim{"adult": person(sam, espn), "kid": person(mila, espn), "recording": at(person(sam, espn), model.PriRecording)} {
		t.Run(name, func(t *testing.T) {
			world(t, func(t *testing.T, h *house, l *Line) {
				left(h)
				l.Look(t.Context())
				if s := l.Status(); s.State != model.LineFree || len(s.Others) != 0 {
					t.Errorf("status %+v", s)
				}
				g := must(t, l, claim)
				h.with(func() {
					if h.tv == nil {
						t.Error("ended before anything else came in")
					}
				})
				rc, err := l.Gate(h).OpenLive(t.Context(), espn)
				if err != nil {
					t.Fatal(err)
				}
				rc.Close()
				g.Release()
				h.with(func() {
					if len(h.stops) != 1 {
						t.Errorf("stops %v", h.stops)
					}
				})
			})
		})
	}
	t.Run("background work waits", func(t *testing.T) {
		world(t, func(t *testing.T, h *house, l *Line) {
			left(h)
			l.Look(t.Context())
			refused(t, l, at(person(sam, dune), model.PriFetch))
		})
	})
}

func TestTakingItIsCalledOffWhenWeNeverOpen(t *testing.T) {
	world(t, func(t *testing.T, h *house, l *Line) {
		h.watchTV(espn, "espn")
		g := must(t, l, take(person(sam, cnn)))
		time.Sleep(10 * time.Second)
		g.Release()
		time.Sleep(10 * time.Second)
		if len(h.stops) != 0 {
			t.Error("the TV was stopped for nothing")
		}
	})
}

func TestUnknownIsNeverFree(t *testing.T) {
	notFree := func(t *testing.T, l *Line, when string) {
		t.Helper()
		if l.Free() || l.Status().State == model.LineFree || l.State().Use == "" {
			t.Errorf("%s: reads as free", when)
		}
	}
	t.Run("engine cannot answer", func(t *testing.T) {
		world(t, func(t *testing.T, h *house, l *Line) {
			notFree(t, l, "before the first look")
			l.Look(t.Context())
			if !l.Free() {
				t.Error("an empty answer means free")
			}
			h.with(func() { h.blind = true })
			l.Look(t.Context())
			notFree(t, l, "after a failed look")
			if b := refused(t, l, at(person(sam, dune), model.PriFetch)); !b.Unknown {
				t.Error("fetching has to be told it is unknown")
			}
			must(t, l, person(sam, cnn)).Release() // a person may try
			notFree(t, l, "after our own stream")
		})
	})
	t.Run("an old answer", func(t *testing.T) {
		world(t, func(t *testing.T, h *house, l *Line) {
			l.Look(t.Context())
			time.Sleep(staleAfter + time.Second)
			notFree(t, l, "nobody has looked for a while")
		})
	})
	t.Run("no engine extras", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			l := New(nil, nil)
			defer l.Close()
			notFree(t, l, "without extras")
			must(t, l, at(person(sam, dune), model.PriFetch)).Release()
		})
	})
	t.Run("the engine hangs", func(t *testing.T) {
		world(t, func(t *testing.T, h *house, l *Line) {
			h.with(func() { h.lookTime = time.Hour })
			began := time.Now()
			must(t, l, person(sam, cnn))
			if d := time.Since(began); d > lookFor {
				t.Errorf("a person waited %v for the engine", d)
			}
		})
	})
}

func TestProviderRefusesThoughItLookedFree(t *testing.T) {
	t.Run("somebody grabbed it between our look and our opening", func(t *testing.T) {
		world(t, func(t *testing.T, h *house, l *Line) {
			g := must(t, l, person(sam, cnn))
			h.watchTV(espn, "espn")
			if _, err := l.Gate(h).OpenLive(t.Context(), cnn); !errors.Is(err, model.ErrLineBusy) {
				t.Fatalf("err = %v", err)
			}
			if h.opens != 2 {
				t.Errorf("%d openings, want one retry", h.opens)
			}
			g.Release()
			l.Look(t.Context())
			if s := l.Status(); s.State != model.LineBusy || len(s.Others) != 1 {
				t.Errorf("status = %+v", s)
			}
		})
	})
	t.Run("nobody can be seen", func(t *testing.T) {
		world(t, func(t *testing.T, h *house, l *Line) {
			h.refuse = true
			g := must(t, l, person(sam, cnn))
			_, err := l.Gate(h).OpenLive(t.Context(), cnn)
			g.Release()
			l.Look(t.Context())
			if !errors.Is(err, model.ErrLineBusy) || l.Free() {
				t.Errorf("err = %v, free = %v", err, l.Free())
			}
			time.Sleep(refusedFor)
			l.Look(t.Context())
			if !l.Free() {
				t.Error("a refusal is not forgotten")
			}
		})
	})
}

func TestOurOwnStreamIsNotAnotherApp(t *testing.T) {
	for _, flags := range []bool{true, false} {
		world(t, func(t *testing.T, h *house, l *Line) {
			h.flags, h.linger = flags, 4*time.Second
			g := must(t, l, person(sam, espn))
			hold(t, h, l, g, espn)
			l.Look(t.Context())
			if s := l.Status(); len(s.Others) != 0 {
				t.Fatalf("flags=%v: our stream counts as another app: %+v", flags, s.Others)
			}
			g.Release()
			l.Look(t.Context()) // the engine still lists it
			if s := l.Status(); s.State != model.LineFree {
				t.Errorf("flags=%v: the end of our stream reads as %s", flags, s.State)
			}
			must(t, l, person(mila, cnn))
		})
	}
}

func TestStreamFromBeforeARestart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHouse(t)
		h.linger = time.Hour // the engine never noticed that we died
		old := New(h, nil)
		g := must(t, old, person(sam, espn))
		if _, err := old.Gate(h).OpenLive(t.Context(), espn); err != nil {
			t.Fatal(err)
		}
		old.Close()
		if _, err := old.Claim(t.Context(), person(sam, cnn)); !errors.Is(err, ErrClosed) {
			t.Errorf("err = %v", err)
		}
		l := New(h, nil)
		defer l.Close()
		next := must(t, l, person(mila, cnn)) // not refused by our own ghost
		g.Release()                           // the stale grant
		if s := l.Status(); s.Grant != next.ID() {
			t.Error("a grant from before the restart ended the new one")
		}
		next.Release()
		time.Sleep(echoFor + time.Second)
		l.Look(t.Context())
		if l.Free() {
			t.Error("a stream that never ends is on the line, whoever started it")
		}
		if len(h.stops) != 0 {
			t.Error("stopped a stream nobody asked us to stop")
		}
	})
}

func TestSeekClosesTheLastRangeFirst(t *testing.T) {
	world(t, func(t *testing.T, h *house, l *Line) {
		must(t, l, person(sam, dune))
		up := l.Gate(h)
		for from := range int64(3) { // the fake fails the test on a second open
			if _, err := up.OpenFilm(t.Context(), dune, "mkv", from); err != nil {
				t.Fatal(err)
			}
		}
		// Seeking again before the last seek has opened.
		go func() { _, _ = up.OpenFilm(t.Context(), dune, "mkv", 8) }()
		synctest.Wait()
		if _, err := up.OpenFilm(t.Context(), dune, "mkv", 9); err != nil {
			t.Fatal(err)
		}
		if _, err := up.OpenLive(t.Context(), espn); !errors.Is(err, ErrNoGrant) {
			t.Errorf("opened a source nobody was granted: %v", err)
		}
	})
}

func TestLooksOnlyWhenSomeoneCares(t *testing.T) {
	world(t, func(t *testing.T, h *house, l *Line) {
		looks := func() (n int) { h.with(func() { n, h.looks = h.looks, 0 }); return }
		time.Sleep(time.Hour)
		if n := looks(); n != 0 {
			t.Fatalf("%d looks although nobody cares", n)
		}
		done := l.Care()
		time.Sleep(time.Minute)
		if n := looks(); n < 11 || n > 14 {
			t.Errorf("%d looks in a minute", n)
		}
		h.watchTV(espn, "espn")
		changed := l.Changed()
		time.Sleep(careIdle + time.Second)
		select {
		case <-changed:
		default:
			t.Error("nobody was told that the TV came on")
		}
		done()
		done()
		synctest.Wait()
		looks()
		time.Sleep(time.Hour)
		if n := looks(); n != 0 {
			t.Errorf("%d looks after everyone left", n)
		}
	})
}

func TestRevokedTwice(t *testing.T) {
	world(t, func(t *testing.T, h *house, l *Line) {
		g := must(t, l, person(sam, espn)) // does not let go
		for range 3 {
			if err := l.Stop(t.Context(), mila, "Mila turned it off."); err != nil {
				t.Fatal(err)
			}
		}
		next := must(t, l, person(mila, cnn))
		if s := l.Status(); g.Reason() != "Mila turned it off." || len(s.Ended) != 1 || s.Grant != next.ID() {
			t.Errorf("reason %q, status %+v", g.Reason(), s)
		}
	})
}

func TestStopEndsWhateverHasTheLine(t *testing.T) {
	world(t, func(t *testing.T, h *house, l *Line) {
		h.watchTV(espn, "espn")
		g := must(t, l, person(mila, espn))
		hold(t, h, l, g, espn)
		l.Look(t.Context())
		h.with(func() { h.mayStop, h.asked = true, true }) // turning it off needs no request of ours
		if err := l.Stop(t.Context(), sam, "Sam turned it off."); err != nil {
			t.Fatal(err)
		}
		<-g.Revoked()
		time.Sleep(time.Second)
		l.Look(t.Context())
		if g.Reason() != "Sam turned it off." || !l.Free() {
			t.Errorf("reason %q, status %+v", g.Reason(), l.Status())
		}
	})
}
