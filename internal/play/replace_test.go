package play

import (
	"errors"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// What a file that replaces the household (replace.go) meets on its way in. None of these sleep while something waits
// for a lock: a bubble's clock stands then.

// holdAt stops the store call of a name, the nth time it is made. there is closed once it is held, release lets it go.
func (h *home) holdAt(call string, nth int) (there chan struct{}, release func()) {
	there, gate := make(chan struct{}), make(chan struct{})
	var n atomic.Int32
	h.under(func() {
		h.store.meet = func(made string) {
			if made == call && n.Add(1) == int32(nth) {
				close(there)
				<-gate
			}
		}
	})
	return there, func() { close(gate) }
}

// writes counts what is written from now on.
func (h *home) writes() func() []string {
	var mu sync.Mutex
	var made []string
	h.under(func() {
		before := h.store.meet
		h.store.meet = func(call string) {
			if before != nil {
				before(call)
			}
			if call == "place" || call == "history" || call == "tracks" {
				mu.Lock()
				defer mu.Unlock()
				made = append(made, call)
			}
		}
	})
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(made)
	}
}

// connections is how often a channel was asked for.
func (h *home) connections() (n int) {
	h.under(func() {
		for _, x := range h.live.opens {
			n += x
		}
	})
	return n
}

// A file goes in only after what was being written, and nothing of the household before is written after it.
func TestNothingIsWrittenOverAFile(t *testing.T) {
	film := func(h *home) *api.Session {
		s := h.play(sam, "m:heat-1995")
		h.watch(sam, s, 0, 2*time.Minute)
		return s
	}
	for name, c := range map[string]struct {
		// start gets as far as something that writes, and returns what is to be run while the file arrives.
		start func(h *home) (act func(), there chan struct{}, release func())
		waits bool // the file comes while it is writing, and has to wait for it
	}{
		"a place, as a session ends": {waits: true, start: func(h *home) (func(), chan struct{}, func()) {
			s := film(h)
			there, release := h.holdAt("place", 1)
			return func() { h.p.Stop(sam, s.ID) }, there, release
		}},
		"the moment behind live, as a session ends": {waits: true, start: func(h *home) (func(), chan struct{}, func()) {
			s := h.play(sam, "c:us:cnn")
			h.watch(sam, s, 0, 3*time.Minute)
			h.beat(sam, s, api.Beat{Pos: float64(time.Now().Add(-3 * time.Minute).Unix()), State: "playing", Played: 1, Act: "seek"})
			there, release := h.holdAt("place", 1)
			return func() { h.p.Stop(sam, s.ID) }, there, release
		}},
		"the sound a beat chose": {waits: true, start: func(h *home) (func(), chan struct{}, func()) {
			s := h.play(sam, "c:us:cnn")
			h.watch(sam, s, 0, 10*time.Second) // open: before that a beat says nothing
			there, release := h.holdAt("tracks", 1)
			return func() { h.beat(sam, s, api.Beat{State: "playing", Chose: &api.TracksChoice{}}) }, there, release
		}},
		"a beat that comes after its session": {waits: true, start: func(h *home) (func(), chan struct{}, func()) {
			s := film(h)
			h.p.Stop(sam, s.ID)
			there, release := h.holdAt("place", 1)
			late := api.Beat{Key: "m:heat-1995", Pos: 900, State: "playing", Act: "seek"}
			return func() { h.beat(sam, s, late) }, there, release
		}},
		"one of those that is still reading": {start: func(h *home) (func(), chan struct{}, func()) {
			s := film(h)
			h.p.Stop(sam, s.ID)
			there, release := h.holdAt("read place", 1)
			late := api.Beat{Key: "m:heat-1995", Pos: 900, State: "playing", Act: "seek"}
			return func() { h.beat(sam, s, late) }, there, release
		}},
		"a session that was ending and had not written yet": {start: func(h *home) (func(), chan struct{}, func()) {
			there, gate := make(chan struct{}), make(chan struct{})
			var once sync.Once
			h.under(func() { h.films.closing = func() { once.Do(func() { close(there); <-gate }) } })
			s := film(h)
			return func() { h.p.Stop(sam, s.ID) }, there, func() { close(gate) }
		}},
	} {
		t.Run(name, func(t *testing.T) {
			inHome(t, func(h *home) {
				act, there, release := c.start(h)
				over := make(chan struct{})
				go func() { act(); close(over) }()
				<-there

				var back atomic.Bool
				arrived := make(chan func(bool))
				go func() {
					done := h.p.Replacing()
					back.Store(true)
					arrived <- done
				}()
				if c.waits {
					for range 10_000 { // every chance to get past what is being written
						runtime.Gosched()
					}
					if back.Load() {
						t.Error("the file went in while something was being written")
					}
					release()
				}
				done := <-arrived
				after := h.writes() // the file is in
				done(true)
				if !c.waits {
					release()
				}
				<-over
				if got := after(); len(got) != 0 {
					t.Errorf("written over the file: %q", got)
				}
			})
		})
	}
}

// A file that is refused changes nothing: what plays is written down as before.
func TestARefusedFileLeavesTheWriting(t *testing.T) {
	inHome(t, func(h *home) {
		s := h.play(sam, "m:heat-1995")
		at := h.watch(sam, s, 0, 2*time.Minute)
		h.p.Replacing()(false)
		h.watch(sam, s, at, 2*time.Minute)
		if got := h.place(sam, "m:heat-1995").Pos; got <= at {
			t.Errorf("the place is %v, and was %v when the file was refused", got, at)
		}
	})
}

// A request that is still under way when a file replaces the household starts nothing and promises nothing.
func TestARequestOfTheHouseholdBeforeGetsNothing(t *testing.T) {
	// run plays what is asked for and holds it at a store call, for a file to arrive there.
	held := func(call string, nth int, opt ...func(*api.PlayRequest)) func(h *home) (func() error, func()) {
		return func(h *home) (func() error, func()) {
			there, release := h.holdAt(call, nth)
			out := make(chan error, 1)
			go func() {
				s, c, err := h.press(sam, "c:us:cnn", opt...)
				if s != nil || c != nil {
					err = errors.Join(errors.New("it was answered"), err)
				}
				out <- err
			}()
			<-there
			return func() error { return <-out }, release
		}
	}
	for name, start := range map[string]func(h *home) (result func() error, release func()){
		"one that is still being looked up": held("prefs", 1),
		"one that asks to be told":          held("prefs", 1, choose("notify")),
		"one that is about to start":        held("prefs", 2), // the second read is of how long it may go untouched
		// It is all in the house, so nothing about it looks whether its session is still on.
		"a film that is being opened": func(h *home) (func() error, func()) {
			there, gate := make(chan struct{}), make(chan struct{})
			h.under(func() {
				h.films.status["movie:9"] = model.FilmStatus{Complete: true}
				h.films.opening = func() { close(there); <-gate }
			})
			out := make(chan error, 1)
			go func() {
				s, c, err := h.press(sam, "m:heat-1995")
				if s != nil || c != nil {
					err = errors.Join(errors.New("it was answered"), err)
				}
				out <- err
			}()
			<-there
			return func() error { return <-out }, func() { close(gate) }
		},
		"one that waits for the other person's answer": func(h *home) (func() error, func()) {
			h.play(mila, "c:us:espn")
			h.sheet(sam, "c:us:cnn")
			out := make(chan error, 1)
			go func() {
				s, c, err := h.press(sam, "c:us:cnn", choose("ask"))
				if s != nil || c != nil {
					err = errors.Join(errors.New("it was answered"), err)
				}
				out <- err
			}()
			synctest.Wait()
			if h.open("ipad") == nil {
				h.t.Fatal("nobody was asked")
			}
			return func() error { return <-out }, func() {}
		},
	} {
		t.Run(name, func(t *testing.T) {
			inHome(t, func(h *home) {
				result, release := start(h)
				h.p.Replacing()(true)
				asked := h.connections()
				release()
				if err := result(); !errors.Is(err, ErrSuperseded) || err.Error() != ErrSuperseded.Error() {
					t.Errorf("the request ends with %v", err)
				}
				synctest.Wait()
				if n := h.connections() - asked; n != 0 {
					t.Errorf("the provider was asked %d times after the file", n)
				}
				h.p.mu.Lock()
				defer h.p.mu.Unlock()
				if len(h.p.sessions) != 0 || len(h.p.waits) != 0 || len(h.p.agreed) != 0 || len(h.p.nos) != 0 {
					t.Errorf("after the file: %d sessions, %d promises, %d yeses, %d noes", len(h.p.sessions), len(h.p.waits), len(h.p.agreed), len(h.p.nos))
				}
			})
		})
	}
}

// The questions a file closes were not left unanswered by anybody: nothing is done as if they had been.
func TestAQuestionThatAFileClosesStopsNothing(t *testing.T) {
	inHome(t, func(h *home) {
		s := h.play(sam, "c:us:cnn")
		h.paused(sam, s, float64(time.Now().Unix()), askPaused+time.Minute)
		if q := h.open("desk"); q == nil {
			h.t.Fatal("nobody was asked whether they are still there")
		}
		// A promise whose end takes a while: whoever asked has the time to look at what has become of their question.
		h.p.mu.Lock()
		h.p.waits["sofa"] = &waiter{done: func() { time.Sleep(time.Second) }}
		h.p.mu.Unlock()
		h.p.Replacing()(true)
		synctest.Wait()
		if st := stopped(t, h, "desk"); st != nil {
			t.Errorf("the screen was told %q", st.Title)
		}
	})
}
