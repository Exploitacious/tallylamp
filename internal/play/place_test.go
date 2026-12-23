package play

import (
	"context"
	"errors"
	"math"
	"path/filepath"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// realPlaces is the fake store with the places of a real one, because the rule about
// whose place it is lives half in each package.
type realPlaces struct {
	*fakeStore
	st *store.Store
}

func (r realPlaces) Place(ctx context.Context, profile, key string) (Place, bool, error) {
	p, err := r.st.Progress(ctx, profile, key)
	if errors.Is(err, store.ErrNotFound) {
		return Place{}, false, nil
	}
	return Place{Key: p.Key, Pos: p.Pos, Dur: p.Dur, Done: p.Finished, Where: p.Place, Updated: p.Updated, Screen: p.Screen, Acted: p.Acted}, err == nil, err
}

func (r realPlaces) SavePlace(ctx context.Context, profile string, p Place) (bool, error) {
	out := store.Progress{Key: p.Key, Pos: p.Pos, Dur: p.Dur, Finished: p.Done, Updated: p.Updated, Place: p.Where, Screen: p.Screen, Acted: p.Acted, Fresh: p.Fresh, Meant: p.Meant}
	if p.Left != nil {
		out.Left = &store.Spot{Pos: p.Left.Pos, Dur: p.Left.Dur, Place: p.Left.Where, At: p.Left.At}
	}
	got, err := r.st.SaveProgress(ctx, profile, out)
	return got.Later, err
}

func (r realPlaces) Leave(ctx context.Context, profile, key string, at Spot) error {
	return r.st.Leave(ctx, profile, key, store.Spot{Pos: at.Pos, Dur: at.Dur, Place: at.Where, At: at.At})
}

func (r realPlaces) Before(ctx context.Context, profile, key string) (Spot, bool, error) {
	at, err := r.st.Before(ctx, profile, key)
	if errors.Is(err, store.ErrNotFound) {
		return Spot{}, false, nil
	}
	return Spot{Pos: at.Pos, Dur: at.Dur, Where: at.Place, At: at.At}, err == nil, err
}

// withPlaces gives a house a real store for its places.
func (h *home) withPlaces() realPlaces {
	h.t.Helper()
	st := must(store.Open(h.t.Context(), filepath.Join(h.t.TempDir(), "lamp.db")))
	h.t.Cleanup(func() {
		if err := st.Close(); err != nil {
			h.t.Error(err)
		}
	})
	if err := st.Setup(h.t.Context(), "hash", store.Profile{ID: mila.Profile, Name: "Mila", Kind: store.Adult, Color: "news"}, store.Source{URL: "http://engine"}); err != nil {
		h.t.Fatal(err)
	}
	r := realPlaces{h.store, st}
	h.p.d.Store = r
	return r
}

// crash is a server that goes away without a word and is started again.
func (h *home) crash() {
	old := h.p
	old.mu.Lock()
	var all []*session
	for _, s := range old.sessions {
		s.ended = true
		all = append(all, s)
	}
	clear(old.sessions)
	clear(old.tokens)
	old.mu.Unlock()
	for _, s := range all {
		s.cancel()
		old.detach(s)
	}
	h.p = New(old.d, old.o)
	ctx, stop := context.WithCancel(h.t.Context())
	done := make(chan struct{})
	go func() { h.p.Run(ctx); close(done) }()
	h.t.Cleanup(func() { stop(); <-done })
}

// screen is a browser playing one film: it does what the web player does.
type screen struct {
	h      *home
	who    model.Viewer
	key    string
	s      *api.Session
	pos    float64
	state  string
	seq    int
	act    string
	acted  time.Time // when that was
	last   time.Time // when somebody last did something here
	played float64
	off    bool // no network
	gone   bool // its session is over, and it was paused
}

func (c *screen) report() api.Beat {
	c.seq++
	b := api.Beat{Seq: c.seq, Pos: c.pos, State: c.state, Played: c.played, Key: c.key, Act: c.act}
	if c.act != "" {
		b.Ago = time.Since(c.acted).Seconds()
	}
	return b
}

func (c *screen) open(at *float64, again bool) {
	req := api.PlayRequest{Target: api.Target{Key: c.key, At: at}, Again: again}
	if again {
		req.Ago = time.Since(c.last).Seconds()
	} else {
		c.last = time.Now()
	}
	if c.s != nil && !c.gone {
		b := c.report()
		req.Replace, req.Last = c.s.ID, &b
	}
	s, conflict, err := c.h.p.Play(c.h.t.Context(), c.who, false, req)
	if err != nil || conflict != nil {
		c.h.t.Fatalf("%s plays: %+v, %v", c.who.Where, conflict, err)
	}
	c.s, c.seq, c.act, c.played, c.gone = s, 0, "", 0, false
	if !again || at == nil {
		c.pos = s.Start
	}
}
func (c *screen) play() { c.state = "playing"; c.open(nil, false) }
func (c *screen) startOver() {
	zero := 0.0
	c.state = "playing"
	c.open(&zero, false)
}

func (c *screen) beat() {
	if c.off || c.gone || c.s == nil {
		return
	}
	r, err := c.h.p.Beat(c.h.t.Context(), c.who, c.s.ID, c.report())
	if err != nil {
		c.h.t.Fatal(err)
	}
	c.act, c.played = "", 0
	if r.OK {
		return
	}
	if c.state == "paused" {
		c.gone = true // asked for again when somebody presses play
		return
	}
	at := c.pos
	c.s = nil
	c.open(&at, true)
}

// waits lets time pass: a picture that runs moves on, and every 5 s there is a beat.
func (c *screen) waits(d time.Duration) {
	for range int(d / (5 * time.Second)) {
		time.Sleep(5 * time.Second)
		if c.state == "playing" {
			c.pos, c.played = c.pos+5, c.played+5
		}
		c.beat()
	}
}

func (c *screen) does(act string, pos float64) {
	if c.gone && act == "play" { // it comes back where it is, because somebody pressed play
		at := c.pos
		c.state = "playing"
		c.open(&at, false)
		return
	}
	c.act, c.acted, c.last, c.pos = act, time.Now(), time.Now(), pos
	switch act {
	case "pause":
		c.state = "paused"
	case "play":
		c.state = "playing"
	}
	c.beat()
}

func (c *screen) close() {
	if c.off || c.gone || c.s == nil {
		return
	}
	b := c.report()
	if _, err := c.h.p.Beat(c.h.t.Context(), c.who, c.s.ID, b); err != nil {
		c.h.t.Fatal(err)
	}
	c.h.p.Stop(c.who, c.s.ID)
	c.s = nil
}

// T2, across screens. Every row is one evening with two screens of the same person, and
// where the film goes on afterwards.
func TestWhosePlaceItIs(t *testing.T) {
	const s = time.Second
	for name, c := range map[string]struct {
		does func(h *home, a, b *screen)
		want float64
	}{
		"a screen left paused comes back and is closed after a rewind elsewhere": {func(h *home, a, b *screen) {
			a.startAt(20, 60*s)
			a.does("pause", 81)
			a.off = true
			b.play()
			b.waits(5 * s)
			b.does("seek", 43)
			b.does("pause", 43)
			b.close()
			a.off = false
			a.beat()
			a.waits(10 * s)
			a.close()
		}, 43},
		"the same, but its session was over by then": {func(h *home, a, b *screen) {
			a.startAt(20, 60*s)
			a.does("pause", 81)
			a.off = true
			b.play()
			b.waits(40 * s)
			b.does("seek", 43)
			b.close()
			a.off = false
			a.waits(10 * s)
			a.close()
		}, 43},
		"the same, with the server started again in between": {func(h *home, a, b *screen) {
			a.startAt(20, 60*s)
			a.does("pause", 81)
			a.off = true
			b.play()
			b.does("seek", 43)
			b.close()
			h.crash()
			a.off = false
			a.waits(10 * s)
			a.close()
		}, 43},
		"a laptop that was asleep while it played goes on by itself": {func(h *home, a, b *screen) {
			a.startAt(1000, 60*s)
			a.off = true
			b.play()
			b.waits(60 * s)
			b.does("seek", 400)
			b.waits(20 * s)
			b.close()
			a.off = false
			a.waits(5 * time.Minute)
			a.close()
		}, 420},
		"pausing offline before the rewind elsewhere, told afterwards": {func(h *home, a, b *screen) {
			a.startAt(1000, 60*s)
			a.off = true
			a.waits(5 * s)
			a.does("pause", 1070)
			time.Sleep(5 * s)
			b.play()
			b.does("seek", 400)
			b.close()
			a.off = false
			a.beat()
			a.close()
		}, 400},
		"pausing offline after it": {func(h *home, a, b *screen) {
			a.startAt(1000, 60*s)
			b.play()
			b.does("seek", 400)
			b.close()
			a.off = true
			a.waits(5 * s)
			a.does("pause", 1070)
			time.Sleep(5 * s)
			a.off = false
			a.beat()
			a.close()
		}, 1070},
		"pausing offline after it, told when the session and the server are gone": {func(h *home, a, b *screen) {
			a.startAt(1000, 60*s)
			b.play()
			b.does("seek", 400)
			b.close()
			a.off = true
			a.waits(5 * s)
			a.does("pause", 1070)
			time.Sleep(time.Minute)
			h.crash()
			a.off = false
			a.beat()
			a.close()
		}, 1070},
		"pressing play on the old screen is meant": {func(h *home, a, b *screen) {
			a.startAt(1000, 60*s)
			a.does("pause", 1060)
			b.play()
			b.does("seek", 400)
			b.close()
			a.does("play", 1060)
			a.waits(20 * s)
			a.close()
		}, 1080},
		"pressing play there after its session is over": {func(h *home, a, b *screen) {
			a.startAt(1000, 60*s)
			a.does("pause", 1060)
			a.off = true
			b.play()
			b.does("seek", 400)
			b.waits(time.Minute)
			b.close()
			a.off = false
			a.beat()
			a.does("play", 1060)
			a.waits(20 * s)
			a.close()
		}, 1080},
		"two screens at once: the last one somebody touched": {func(h *home, a, b *screen) {
			a.startAt(1000, 60*s)
			b.play()
			b.waits(30 * s)
			a.waits(30 * s)
			b.waits(30 * s)
			a.waits(30 * s)
		}, 1000 + 60 + 60}, // b went on from 1060
		"two screens at once: a pause by hand counts": {func(h *home, a, b *screen) {
			a.startAt(1000, 60*s)
			b.play()
			b.waits(30 * s)
			a.does("pause", 3000)
			b.waits(30 * s)
			b.close()
		}, 3000},
		"a look at it elsewhere takes nothing from who is watching": {func(h *home, a, b *screen) {
			a.startAt(1000, 60*s)
			b.play()
			time.Sleep(3 * s)
			b.pos, b.played = b.pos+3, 3
			b.close()
			a.waits(10 * time.Minute)
			a.close()
		}, 1660},
		"a reload is not an act": {func(h *home, a, b *screen) {
			a.startAt(1000, 60*s)
			b.play()
			b.does("seek", 400)
			b.close()
			at := a.pos
			a.open(&at, true)
			a.waits(20 * s)
			a.close()
		}, 400},
		"a reload of the screen it belongs to goes on": {func(h *home, a, b *screen) {
			a.startAt(1000, 60*s)
			at := a.pos
			a.open(&at, true)
			a.waits(20 * s)
			a.close()
		}, 1080},
		"the same after the server was started again": {func(h *home, a, b *screen) {
			a.startAt(1000, 60*s)
			h.crash()
			a.waits(20 * s)
			a.close()
		}, 1080},
		"a reload right after pressing play, on a film last watched elsewhere": {func(h *home, a, b *screen) {
			b.startAt(1000, 60*s)
			b.close()
			time.Sleep(24 * time.Hour)
			a.play()
			time.Sleep(2 * s)
			at := a.pos
			a.s, a.gone = nil, false
			a.open(&at, true)
			a.waits(60 * s)
			a.close()
		}, 1120},
		"an old pause that arrives after it was watched to the end": {func(h *home, a, b *screen) {
			a.startAt(3000, 60*s)
			a.off = true
			b.play()
			b.waits(10 * time.Minute)
			a.does("pause", 3100)
			b.waits(35 * time.Minute)
			b.close()
			a.off = false
			a.beat()
			a.close()
		}, 3060 + 45*60},
		"an old beat that arrives late changes nothing": {func(h *home, a, b *screen) {
			a.startAt(1000, 60*s)
			old := a.report()
			a.does("seek", 400)
			h.beat(a.who, a.s, old)
			a.close()
		}, 400},
		"a rewind into the first half minute is kept": {func(h *home, a, b *screen) {
			a.startAt(20, 45*s)
			a.close()
			a.play()
			a.waits(5 * s)
			a.does("seek", 19)
			a.does("pause", 19)
			a.close()
		}, 19},
		"starting over is kept": {func(h *home, a, b *screen) {
			a.startAt(1000, 60*s)
			a.close()
			a.startOver()
			a.waits(10 * s)
			a.close()
		}, 10},
		"starting over by mistake is not": {func(h *home, a, b *screen) {
			a.startAt(1000, 60*s)
			a.close()
			a.startOver()
			time.Sleep(2 * s)
			a.pos, a.played = 2, 2
			a.close()
		}, 1060},
		"taken off Continue watching while a screen is still on it": {func(h *home, a, b *screen) {
			a.startAt(1000, 60*s)
			a.does("pause", 1060)
			time.Sleep(10 * s)
			if err := h.p.d.Store.(realPlaces).st.RemoveProgress(h.t.Context(), mila.Profile, a.key); err != nil {
				h.t.Fatal(err)
			}
			a.waits(10 * s)
			a.close()
		}, 0},
	} {
		t.Run(name, func(t *testing.T) {
			inHome(t, func(h *home) {
				h.films.set("movie:2", func(f *model.FilmStatus) { f.Complete = true })
				r := h.withPlaces()
				sofa := mila
				sofa.Screen, sofa.Where = "sofa", "Sofa"
				a, b := &screen{h: h, who: mila, key: dune}, &screen{h: h, who: sofa, key: dune}
				c.does(h, a, b)
				time.Sleep(time.Minute) // whoever went away without a word is out
				got, _, err := r.Place(h.t.Context(), mila.Profile, dune)
				if err != nil || math.Abs(got.Pos-c.want) > 0.5 {
					t.Errorf("it goes on at %v (%s), want %v; %v", got.Pos, got.Where, c.want, err)
				}
			})
		})
	}
}

// startAt plays a film nobody has started from some way in, for a while.
func (c *screen) startAt(at float64, d time.Duration) {
	c.state = "playing"
	c.open(&at, false)
	c.pos = at
	c.waits(d)
}

// The countdown starts the next episode by itself. Somebody who lets it is watching it; a
// screen in an empty room is not.
func TestTheNextEpisodeByItself(t *testing.T) {
	const one, two = lamp + "/1/1", lamp + "/1/2"
	sofa := mila
	sofa.Screen, sofa.Where = "sofa", "Sofa"
	for name, c := range map[string]struct {
		elsewhere time.Duration // when episode two is watched on the other screen, after episode one was started here
		want      float64
	}{
		"begun elsewhere last week":       {-7 * 24 * time.Hour, 60 + 120},
		"somebody went on with it in bed": {30 * time.Minute, 60},
	} {
		t.Run(name, func(t *testing.T) {
			inHome(t, func(h *home) {
				for _, src := range []model.SourceID{"episode:101", "episode:102"} {
					h.films.set(src, func(f *model.FilmStatus) { f.Complete = true })
				}
				r := h.withPlaces()
				a, b := &screen{h: h, who: mila, key: one}, &screen{h: h, who: sofa, key: two}
				inBed := func() {
					b.startAt(0, time.Minute)
					b.close()
				}
				if c.elsewhere < 0 {
					inBed()
					time.Sleep(-c.elsewhere)
				}
				a.startAt(0, 30*time.Minute)
				if c.elsewhere > 0 {
					inBed()
				}
				a.waits(70 * time.Minute)
				a.key = two
				last := a.report()
				s, _, err := h.p.Play(h.t.Context(), mila, false, api.PlayRequest{Target: api.Target{Key: two}, Again: true, Ago: time.Since(a.last).Seconds(), Replace: a.s.ID, Last: &last})
				if err != nil {
					t.Fatal(err)
				}
				a.s, a.seq, a.pos = s, 0, s.Start
				a.waits(2 * time.Minute)
				a.close()
				if got, _, _ := r.Place(h.t.Context(), mila.Profile, two); got.Pos != c.want {
					t.Errorf("episode two goes on at %v (%s), want %v", got.Pos, got.Where, c.want)
				}
				if got, _, _ := r.Place(h.t.Context(), mila.Profile, one); !got.Done {
					t.Errorf("episode one is not done: %+v", got)
				}
			})
		})
	}
}

func TestTheWayBack(t *testing.T) {
	inHome(t, func(h *home) {
		h.films.set("movie:2", func(f *model.FilmStatus) { f.Complete = true })
		r := h.withPlaces()
		before := func() float64 {
			at, _, err := r.Before(h.t.Context(), mila.Profile, dune)
			if err != nil {
				h.t.Fatal(err)
			}
			return at.Pos
		}
		sofa := mila
		sofa.Screen, sofa.Where = "sofa", "Sofa"
		a, b := &screen{h: h, who: mila, key: dune}, &screen{h: h, who: sofa, key: dune}
		a.startAt(1000, time.Minute)
		for i := range 10 { // one long way in ten short steps
			a.does("seek", 1060+30*float64(i+1))
			time.Sleep(300 * time.Millisecond)
		}
		if got := before(); got != 1060 {
			t.Errorf("back to %v, want where they were watching", got)
		}
		a.waits(20 * time.Second)
		a.does("pause", a.pos)
		left := a.pos
		b.play()
		if b.s.Before == nil || b.s.Before.Pos != 1060 || b.s.Before.Where != "Kitchen iPad" {
			t.Errorf("offered %+v", b.s.Before)
		}
		b.does("seek", 100)
		b.close()
		if got := before(); math.Abs(got-left) > 0.5 {
			t.Errorf("back to %v, want %v, where the other screen was", got, left)
		}

		// A screen where somebody went on watching without touching it leaves a note.
		a.does("play", left)
		a.waits(20 * time.Second)
		b.play()
		b.does("seek", 100)
		b.waits(20 * time.Second)
		b.close()
		a.waits(10 * time.Minute)
		end := a.pos
		a.close()
		if got, _, _ := r.Place(h.t.Context(), mila.Profile, dune); got.Pos != 120 {
			t.Errorf("the place is %v", got.Pos)
		}
		if got := before(); got != end {
			t.Errorf("back to %v, want %v", got, end)
		}
	})
}

func TestWhatWasTheNextOneCountsAsWatched(t *testing.T) {
	for _, dur := range []float64{30, 60, 90, 120, 135, 300, 600, 1300, 6000} {
		for _, credits := range []float64{0, dur * 0.3, dur * 0.7, dur * 0.97} {
			offer := credits
			if offer == 0 {
				offer = guessCredits(dur)
			}
			seen := seenFrom(dur, credits)
			if credits != dur*0.3 && seen > offer || seen < dur*0.6 || seen > dur*finishedPart || offer > dur {
				t.Errorf("%v s, credits at %v: watched from %v, the next one from %v", dur, credits, seen, offer)
			}
		}
	}
	inHome(t, func(h *home) {
		// Pressing Play now in the offer, from a page that is a little behind.
		s := h.play(mila, lamp)
		h.watch(mila, s, 5900, 15*time.Second)
		last := api.Beat{Pos: 5400, State: "playing", Act: "next"}
		h.play(mila, lamp+"/1/2", func(r *api.PlayRequest) { r.Replace, r.Last = s.ID, &last })
		if !h.place(mila, lamp+"/1/1").Done {
			t.Error("the first one is not done")
		}
	})
}
