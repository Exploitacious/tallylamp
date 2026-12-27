package line

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/rand/v2"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

var (
	runs = flag.Int("runs", 3000, "random interleavings in TestNeverTwoConnections")
	seed = flag.Uint64("seed", 0, "run only this interleaving")
)

// TestNeverTwoConnections is T1 in AGENTS.md. Each run is a small household on a
// fake clock: screens, a recorder and a fetcher that claim, open, seek, stall,
// misbehave and leave at random; a TV that grabs the line whenever it is free; an
// engine that lags, fails and mislabels; and restarts. The fake house fails the
// test the moment a second upstream connection exists, whoever caused it. In most houses one or
// two of the screens come first, one of them on the box of that TV.
func TestNeverTwoConnections(t *testing.T) {
	if *seed != 0 {
		t.Run("one", func(t *testing.T) { household(t, *seed, new(tally)) })
		return
	}
	var sum tally
	t.Run("random", func(t *testing.T) {
		const shards = 8
		for shard := range shards {
			t.Run(fmt.Sprint(shard), func(t *testing.T) {
				t.Parallel()
				for i := shard; i < *runs && !t.Failed(); i += shards {
					household(t, uint64(i+1), &sum)
				}
			})
		}
	})
	t.Logf("second pictures: %d got the line, %d were refused, %d took the place of one", sum.besides.Load(), sum.aside.Load(), sum.instead.Load())
	t.Logf("%d runs: %d grants, %d refusals, %d openings, %d cut off, %d TV stops, %d restarts, %d given up to the TV, %d turned away by our own tail, %d taken by a first screen, %d kept from one",
		*runs, sum.grants.Load(), sum.refusals.Load(), sum.opens.Load(), sum.forced.Load(), sum.stops.Load(), sum.restarts.Load(), sum.cuts.Load(), sum.turned.Load(),
		sum.firsts.Load(), sum.kept.Load())
	// A model that never reaches the interesting states proves nothing.
	for name, n := range map[string]int64{
		"grants": sum.grants.Load(), "refusals": sum.refusals.Load(), "openings": sum.opens.Load(),
		"cut off": sum.forced.Load(), "TV stops": sum.stops.Load(), "restarts": sum.restarts.Load(),
		"given up to the TV": sum.cuts.Load(), "turned away by our own tail": sum.turned.Load(),
		"taken by a first screen": sum.firsts.Load(), "kept from a first screen": sum.kept.Load(),
		"second pictures with the line": sum.besides.Load(), "second pictures refused": sum.aside.Load(), "places taken by a second picture": sum.instead.Load(),
	} {
		if n < int64(*runs)/20 {
			t.Errorf("only %d %s in %d runs", n, name, *runs)
		}
	}
}

type tally struct {
	grants, refusals, opens, forced, stops, restarts, cuts, turned, firsts, kept atomic.Int64
	// Second pictures: how many got the line, how many were turned away, and how many grants one of
	// them ended, which is only ever the one it takes the place of.
	besides, aside, instead atomic.Int64
}

func household(t *testing.T, seed uint64, sum *tally) {
	synctest.Test(t, func(t *testing.T) {
		defer func() {
			if t.Failed() {
				t.Logf("rerun with: go test ./internal/line -run NeverTwo -seed %d", seed)
			}
		}()
		rng := rand.New(rand.NewPCG(seed, 7))
		h := newHouse(t)
		h.mayStop = true // every claim that takes is a confirmed one; the order is still checked
		h.counted = true
		h.flags = rng.IntN(4) > 0
		h.linger = pick(rng, 0, time.Second, 4*time.Second)
		h.latency = pick(rng, 0, 50*time.Millisecond, 2*time.Second)
		h.deaf = pick(rng, 0, 0, 300*time.Millisecond, 900*time.Millisecond)
		h.patience = pick(rng, 0, time.Second, 3*time.Second)
		h.lookTime = pick(rng, 0, 20*time.Millisecond, 700*time.Millisecond, 5*time.Second)
		h.notice = pick(rng, 0, 0, 300*time.Millisecond, 1500*time.Millisecond, 3*time.Second)
		h.mute = rng.IntN(2) == 0
		if h.door = rng.IntN(2) == 0; h.door { // which only an engine that knows our streams offers
			h.flags, h.settle = true, pick(rng, 0, 300*time.Millisecond, 4*time.Second)
		}

		var now atomic.Pointer[Line]
		now.Store(New(h, nil))
		evening := 40 * time.Second
		if rng.IntN(10) == 0 { // long enough for what is only kept for a while
			evening = firmFor + time.Minute
		}
		ctx, cancel := context.WithTimeout(t.Context(), evening)
		defer cancel()

		people := []model.Viewer{sam, mila, {Profile: "p3", Screen: "s3", Name: "Ada", Adult: true}, {Profile: "p1", Screen: "s4", Name: "Sam"}}
		if rng.IntN(3) > 0 {
			people[2] = living
		}
		if rng.IntN(3) == 0 {
			people[3] = bedroom
		}
		var wg sync.WaitGroup
		var emptied sync.Map // sources somebody was told nobody watches
		for i, who := range people {
			r := rand.New(rand.NewPCG(seed, uint64(100+i)))
			wg.Go(func() {
				for ctx.Err() == nil {
					act(ctx, t, r, who, h, now.Load(), sum, &emptied)
					nap(ctx, r, 3*time.Second)
				}
			})
		}
		wg.Go(func() { // a program is over, or somebody has mercy
			r := rand.New(rand.NewPCG(seed, 500))
			for ctx.Err() == nil {
				nap(ctx, r, 20*time.Second)
				if s := now.Load().Status(); r.IntN(2) == 0 {
					now.Load().LetIn(s.Use.Source)
				} else {
					now.Load().GiveBack(s.Grant, sam, "Sam gave the line back.")
				}
			}
		})
		wg.Go(func() { // the living room
			r := rand.New(rand.NewPCG(seed, 200))
			for ctx.Err() == nil {
				nap(ctx, r, 15*time.Second)
				if h.watchTV(source(r), "tv") {
					nap(ctx, r, 10*time.Second)
					h.stopTV()
				}
			}
		})
		wg.Go(func() { // the engine and the provider have their moods
			r := rand.New(rand.NewPCG(seed, 300))
			for ctx.Err() == nil {
				nap(ctx, r, 8*time.Second)
				h.with(func() {
					h.blind, h.refuse, h.stopErrs = r.IntN(4) == 0, r.IntN(8) == 0, r.IntN(3)
				})
			}
		})
		wg.Go(func() { // somebody is looking at the lamp, and it must not lie
			done := now.Load().Care()
			defer done()
			for ctx.Err() == nil {
				l := now.Load()
				if s := l.Status(); s.State == model.LineFree && (s.Grant != "" || len(s.Others) > 0 || s.Checked.IsZero()) {
					t.Errorf("free, but %+v", s)
				} else if s.Taken != nil && (s.Grant == "" || s.Taken.Keeps(owner(l, s.Grant))) {
					t.Errorf("kept from whoever has it: %+v", s)
				}
				select {
				case <-l.Changed():
				case <-l.done:
					time.Sleep(100 * time.Millisecond) // until the next one is up
				case <-ctx.Done():
				}
			}
		})
		if rng.IntN(3) == 0 {
			wg.Go(func() {
				nap(ctx, rand.New(rand.NewPCG(seed, 400)), 40*time.Second)
				old := now.Load()
				old.Close()
				time.Sleep(quietFor) // a new process knows nothing of the last seconds of the old one
				now.Store(New(h, nil))
				sum.restarts.Add(1)
			})
		}
		wg.Wait()

		// Whatever happened, the line comes to rest and works.
		h.stopTV()
		h.with(func() { h.blind, h.refuse = false, false })
		l := now.Load()
		time.Sleep(letGo + cutWait + time.Second)
		l.Look(t.Context())
		if s := l.Status(); s.Grant != "" || s.Next != nil {
			t.Errorf("not at rest: %+v", s)
		}
		h.with(func() {
			if h.ours != 0 {
				t.Errorf("%d connections left open", h.ours)
			}
			sum.opens.Add(int64(h.opens))
			sum.stops.Add(int64(len(h.stops)))
			sum.cuts.Add(int64(h.cuts))
			sum.turned.Add(int64(h.turned))
		})
		l.Close()
	})
}

// owner is whose claim a grant answered, while it is the one that counts.
func owner(l *Line, id string) model.Viewer {
	if g := l.current.Load(); g != nil && g.id == id {
		return g.claim.Who
	}
	return model.Viewer{}
}

const mustSee = "Must see"

// secondPicture is the same screen asking for something beside what it holds: what takes a first
// picture's place, or one that must not get the line at all. It takes and comes first as it likes; the
// line has to ignore both, or the house sees the TV stopped with nobody's leave.
func secondPicture(ctx context.Context, t *testing.T, r *rand.Rand, c model.Claim, held model.Grant, h *house, l *Line, sum *tally) {
	c.Source = source(r)
	c.Beside, c.Instead = true, pick(r, "", held.ID(), held.ID(), "gone")
	c.Take, c.First = r.IntN(2) == 0, r.IntN(2) == 0
	c.Pressed = time.Now()
	g, err := l.Claim(ctx, c)
	if err != nil {
		if errors.As(err, new(*model.Busy)) {
			sum.aside.Add(1)
		}
		return
	}
	sum.besides.Add(1)
	up := l.Gate(h)
	if rc, err := up.OpenLive(ctx, c.Source); err == nil {
		go func() {
			for err := error(nil); err == nil; {
				_, err = rc.Read(make([]byte, 188))
			}
		}()
		defer rc.Close()
	}
	select {
	case <-g.Revoked():
		ended(t, l, g, c, nil, sum)
	case <-time.After(within(r, 4*time.Second)):
	case <-ctx.Done():
	}
	g.Release()
}

// ended holds the rule of second pictures against the end of a grant: one of them ends a grant of
// its own screen that it takes the place of, what is brought in for later, or a stream nobody is on.
func ended(t *testing.T, l *Line, g model.Grant, holder model.Claim, emptied *sync.Map, sum *tally) {
	for _, e := range l.Status().Ended {
		if e.Grant != g.ID() || !e.For.Beside {
			continue
		}
		nobody := false
		if emptied != nil {
			_, nobody = emptied.Load(holder.Source)
		}
		switch {
		case holder.Priority == model.PriFetch || nobody:
		case e.For.Who.Screen != holder.Who.Screen:
			t.Errorf("a second picture of %s took the line from %s", e.For.Who.Screen, holder.Who.Screen)
		case e.For.Instead != g.ID():
			t.Errorf("a second picture took the line from a first one that stays")
		case e.For.Take || e.For.First:
			t.Errorf("a second picture took or came first: %+v", e.For)
		default:
			sum.instead.Add(1)
		}
	}
}

// act is one thing somebody does with the line, well behaved or not.
func act(ctx context.Context, t *testing.T, r *rand.Rand, who model.Viewer, h *house, l *Line, sum *tally, emptied *sync.Map) {
	src := source(r)
	c := person(who, src)
	if who.First && r.IntN(5) > 0 { // else it woke up by itself
		if c.First = true; r.IntN(4) > 0 { // else a film needs its rest
			c.Pressed = time.Now()
		}
	}
	switch r.IntN(6) {
	case 0:
		c = at(c, model.PriFetch)
	case 1:
		if c = at(c, model.PriRecording); r.IntN(4) == 0 {
			c.Recording = &model.LineRecording{Title: mustSee, Must: true}
		}
	}
	c.Take = r.IntN(3) == 0
	if c.Take && c.Who.Adult || (c.Take || c.First && !c.Pressed.IsZero()) && c.Who.SameBox(model.ExternalUse{Addr: "192.0.2.9"}) {
		h.with(func() { h.mayTake++ })
		defer h.with(func() { h.mayTake, h.mightAt = h.mayTake-1, time.Now() })
	}

	cctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if r.IntN(8) == 0 { // changed their mind
		time.AfterFunc(within(r, 4*time.Second), cancel)
	}
	began := time.Now()
	g, err := l.Claim(cctx, c)
	if d := time.Since(began); d > claimLimit {
		t.Errorf("a claim took %v", d)
	}
	if err != nil {
		var b *model.Busy
		if errors.As(err, &b) {
			sum.refusals.Add(1)
			if u := b.Holder.External; b.CanTake && !b.Unknown && !c.Who.Adult && u != nil && !c.Who.SameBox(*u) {
				t.Error("a kid may not take another app's stream")
			}
			if b.Kept {
				sum.kept.Add(1)
			}
			if u := b.Holder; c.First && c.Priority == model.PriPerson && !b.Kept && !b.Unknown && time.Since(began) < claimLimit &&
				(u.External == nil || !c.Pressed.IsZero() && c.Who.SameBox(*u.External)) && u.Title != mustSee &&
				!slices.ContainsFunc(u.Viewers, func(v model.Viewer) bool { return v.First && v.Screen != c.Who.Screen }) {
				t.Errorf("a screen that comes first was refused for %+v", u)
			}
		} else if g != nil {
			t.Error("a grant and an error")
		}
		return
	}
	sum.grants.Add(1)
	if e := l.Status().Ended; c.First && len(e) > 0 && e[len(e)-1].For.First {
		sum.firsts.Add(1)
	}

	up := l.Gate(h)
	var bodies []io.Closer
	open := func() {
		if rc, err := up.OpenLive(ctx, src); err == nil {
			bodies = append(bodies, rc)
			go func() { // everybody reads all the time, and so learns when it ends
				for err := error(nil); err == nil; {
					_, err = rc.Read(make([]byte, 188))
				}
			}()
		}
	}
	if r.IntN(10) > 0 {
		open()
	}
	switch r.IntN(4) {
	case 0:
		l.Yield(src, true)
	case 1:
		l.Recording(src, pick(r, &model.LineRecording{Title: "Jeopardy"}, &model.LineRecording{Title: mustSee, Must: true}))
	case 2:
		emptied.Store(src, true)
		l.Watching(src, nil)
	}
	var seconds sync.WaitGroup
	defer seconds.Wait()
	if r.IntN(2) == 0 {
		cc, rr := c, rand.New(rand.NewPCG(r.Uint64(), 3))
		cc.Who = who
		seconds.Go(func() {
			nap(ctx, rr, 3*time.Second)
			secondPicture(ctx, t, rr, cc, g, h, l, sum)
		})
	}
	stay := time.NewTimer(within(r, 12*time.Second))
	defer stay.Stop()
	for more := true; more; {
		select {
		case <-g.Revoked():
			ended(t, l, g, c, emptied, sum)
			more = false
		case <-stay.C:
			more = false
		case <-ctx.Done():
			more = false
		case <-time.After(within(r, 6*time.Second)):
			if r.IntN(2) == 0 {
				open() // a seek, without closing the last one
			}
		}
	}
	switch r.IntN(8) {
	case 0: // never lets go: the line has to do it
		select {
		case <-g.Revoked():
			time.Sleep(letGo + within(r, 3*time.Second))
			if e := l.Status().Ended; len(e) > 0 && e[len(e)-1].Forced {
				sum.forced.Add(1)
			}
		default:
		}
		g.Release()
	case 1: // forgets to close
		g.Release()
		g.Release()
	case 2: // slow, and tries to open again first
		nap(ctx, r, 2*time.Second)
		open()
		fallthrough
	default:
		for _, b := range bodies {
			b.Close()
		}
		g.Release()
	}
	open() // no grant any more: must open nothing
}

func source(r *rand.Rand) model.SourceID { return pick(r, espn, cnn, dune, "live:4") }

func pick[T any](r *rand.Rand, of ...T) T { return of[r.IntN(len(of))] }

func within(r *rand.Rand, d time.Duration) time.Duration { return time.Duration(r.Int64N(int64(d))) }

func nap(ctx context.Context, r *rand.Rand, d time.Duration) {
	select {
	case <-time.After(within(r, d)):
	case <-ctx.Done():
	}
}
