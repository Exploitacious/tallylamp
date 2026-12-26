package line

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// Two screens that come first. The living room's stands on the box the TV app of the fake house runs on.
var (
	living  = model.Viewer{Profile: "p1", Name: "Sam", Screen: "tv1", Where: "Living room TV", Adult: true, First: true, Addr: "192.0.2.9"}
	bedroom = model.Viewer{Profile: "p2", Name: "Mila", Screen: "tv2", Where: "Bedroom TV", First: true, Addr: "192.0.2.10"}
)

// pressed is somebody in front of a screen that comes first asking for something now.
func pressed(who model.Viewer, src model.SourceID) model.Claim {
	c := person(who, src)
	c.First, c.Pressed = true, time.Now()
	return c
}

// rest is a film on such a screen that needs more of itself.
func rest(who model.Viewer, src model.SourceID) model.Claim {
	c := pressed(who, src)
	c.Pressed = time.Time{}
	return c
}

func recording(must bool) model.Claim {
	c := at(person(sam, cnn), model.PriRecording)
	c.Recording = &model.LineRecording{Title: "Jeopardy", Must: must}
	return c
}

// docs/LINE.md, "A screen that comes first": who gives way to it, and to whom it gives way.
func TestWhoGivesWayToTheFirst(t *testing.T) {
	now := func(who model.Viewer, src model.SourceID) func() model.Claim {
		return func() model.Claim { return pressed(who, src) }
	}
	is := func(c model.Claim) func() model.Claim { return func() model.Claim { return c } }
	for _, c := range []struct {
		name    string
		holder  func() model.Claim
		setup   func(*Line)
		claim   func() model.Claim
		granted bool
		canTake bool
	}{
		{"somebody here", is(person(sam, espn)), nil, now(living, cnn), true, false},
		{"whoever's profile is on it", is(person(sam, espn)), nil, now(bedroom, cnn), true, false},
		{"somebody's film", is(person(mila, dune)), nil, now(living, cnn), true, false},
		{"an ordinary recording", is(recording(false)), nil, now(living, espn), true, false},
		{"an ordinary recording on what somebody watches", is(person(mila, espn)),
			func(l *Line) { l.Recording(espn, &model.LineRecording{Title: "Jeopardy"}) }, now(living, cnn), true, false},
		{"not a must-have one", is(recording(true)), nil, now(living, espn), false, true},
		{"not a must-have one, for a kid", is(recording(true)), nil, now(bedroom, espn), false, false},
		{"another such screen: the newer wish wins", now(bedroom, espn), nil, now(living, cnn), true, false},
		{"a film that needs its rest, to a phone", is(person(sam, espn)), nil, func() model.Claim { return rest(living, dune) }, true, false},
		{"but not to another such screen", now(bedroom, espn), nil, func() model.Claim { return rest(living, dune) }, false, true},
		{"nor to another film there", func() model.Claim { return rest(bedroom, "movie:4") }, nil, func() model.Claim { return rest(living, dune) }, false, true},
		{"nobody pressed: like any other screen", is(person(sam, espn)), nil, is(person(bedroom, cnn)), false, true},
		{"nobody pressed, and nobody minds", is(person(sam, espn)), func(l *Line) { l.Yield(espn, true) }, is(person(bedroom, cnn)), true, false},

		{"a phone does not get it from there", now(living, espn), nil, is(person(sam, cnn)), false, true},
		{"nor by a kid's press", now(living, espn), nil, is(take(person(mila, cnn))), false, false},
		{"not even where the kid's own profile is on", now(bedroom, espn), nil, is(take(person(mila, cnn))), false, false},
		{"a grown-up who confirmed does", now(living, espn), nil, is(take(person(sam, cnn))), true, false},
		{"what was agreed to goes", now(living, espn), func(l *Line) { l.Yield(espn, true) }, is(person(mila, cnn)), true, false},
		{"an ordinary recording waits", now(living, espn), nil, is(recording(false)), false, false},
		{"a must-have one does not", now(living, espn), nil, is(take(recording(true))), true, false},
		{"fetching never displaces it", now(living, espn), nil, is(at(person(sam, dune), model.PriFetch)), false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			world(t, func(t *testing.T, h *house, l *Line) {
				held := c.holder()
				first := must(t, l, held)
				hold(t, h, l, first, held.Source)
				if c.setup != nil {
					c.setup(l)
				}
				time.Sleep(time.Second)
				claim := c.claim()
				if c.granted {
					hold(t, h, l, must(t, l, claim), claim.Source)
					if first.Reason() != claim.Reason {
						t.Errorf("reason %q", first.Reason())
					}
					return
				}
				if b := refused(t, l, claim); b.CanTake != c.canTake || b.Holder.Title == "" || b.Kept {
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

// Two TVs that try one source after another do not take the line from each other until both have
// nothing: whoever pressed later has it.
func TestTheNewestWishAmongTheFirstStays(t *testing.T) {
	world(t, func(t *testing.T, h *house, l *Line) {
		older := pressed(living, espn)
		must(t, l, older)
		time.Sleep(time.Second)
		newer := pressed(bedroom, cnn)
		g := must(t, l, newer)
		older.Source = "live:9" // its next variant, for the same press
		if b := refused(t, l, older); b.Holder.Viewers[0].Screen != bedroom.Screen {
			t.Errorf("busy = %+v", b)
		}
		if s := l.Status(); s.Grant != g.ID() || s.Taken != nil {
			t.Errorf("%+v", s)
		}
		time.Sleep(time.Second)
		must(t, l, pressed(living, "live:9")) // pressed again
	})
}

// Everybody presses at once: the line changes hands once, not twice.
func TestTheFirstIsAnsweredFirst(t *testing.T) {
	world(t, func(t *testing.T, h *house, l *Line) {
		h.lookTime = 300 * time.Millisecond // they wait for the engine together
		got := make(chan error, 2)
		go func() { _, err := l.Claim(t.Context(), person(sam, espn)); got <- err }()
		synctest.Wait()
		go func() { _, err := l.Claim(t.Context(), pressed(living, cnn)); got <- err }()
		synctest.Wait()
		a, b := <-got, <-got
		if (a == nil) == (b == nil) {
			t.Fatalf("%v and %v", a, b)
		}
		if s := l.Status(); s.Use.Viewers[0].Screen != living.Screen || len(s.Ended) != 0 {
			t.Errorf("%+v", s)
		}
	})
}

// A grown-up takes the line from a TV that runs our app. It holds like one taken from its TV app: the
// TV has to ask, everybody sees that it waits, and its other app is turned away as well.
func TestTakenFromAFirstScreen(t *testing.T) {
	withDoor(t, func(t *testing.T, h *house, l *Line) {
		w := &watched{house: h}
		l.SetEngine(w)
		stubborn(t, h, l, must(t, l, pressed(living, espn)), espn)
		time.Sleep(10 * time.Second)
		if l.Status().Taken != nil {
			t.Fatal("taken from nobody")
		}
		g := must(t, l, take(person(sam, cnn)))
		stubborn(t, h, l, g, cnn)
		time.Sleep(10 * time.Second)
		s := l.Status()
		if s.Taken == nil || s.Taken.Screen != living.Screen || s.Taken.From.Client != "Living room TV" || s.Taken.From.Title != string(espn) ||
			!s.Taken.Told || !s.Taken.Yields || s.Taken.By.Name != "Sam" || s.Taken.Waiting(time.Now()) {
			t.Fatalf("taken = %+v", s.Taken)
		}
		for range 3 {
			time.Sleep(4 * time.Minute) // for as long as it is watched, not for a moment
			b := refused(t, l, pressed(living, dune))
			if !b.Kept || !b.CanTake {
				t.Errorf("busy = %+v", b)
			}
			if s := l.Status(); s.Grant != g.ID() || !s.Taken.Waiting(time.Now()) || !s.Taken.Sure || s.Taken.Wants != dune {
				t.Errorf("nobody sees that the TV waits: %+v", s.Taken)
			}
		}
		if h.watchTV(cnn, "CNN"); h.tv != nil && h.tv.Source != cnn {
			t.Error("its other app got the line")
		}
		h.stopTV()
		if h.watchTV("live:9", "Nine") {
			t.Error("the TV app was not turned away")
		}
		// Nobody pressed there: nobody waits, and it is told why it gets nothing.
		time.Sleep(time.Minute)
		if b := refused(t, l, person(living, dune)); !b.Kept || l.Status().Taken.Waiting(time.Now()) {
			t.Errorf("busy = %+v, taken = %+v", b, l.Status().Taken)
		}

		l.LetIn(cnn)
		time.Sleep(12 * time.Second)
		if s := l.Status(); s.Grant != g.ID() || s.Taken != nil || h.names[len(h.names)-1] != "tv" {
			t.Fatalf("let in, and %+v, opened as %v", s, h.names)
		}
		must(t, l, pressed(living, dune))
	})
}

// Without a TV app's name to open in, a screen of ours is let in all the same, and what plays goes on.
func TestLettingAFirstScreenInAgain(t *testing.T) {
	world(t, func(t *testing.T, h *house, l *Line) {
		must(t, l, pressed(living, espn)).Release()
		hold(t, h, l, must(t, l, pressed(living, espn)), espn)
		g := must(t, l, take(person(sam, cnn)))
		hold(t, h, l, g, cnn)
		time.Sleep(10 * time.Minute)
		opens := h.opens
		l.LetIn(cnn)
		time.Sleep(10 * time.Second)
		if s := l.Status(); s.Grant != g.ID() || s.Taken != nil || h.opens != opens {
			t.Errorf("%+v, %d openings", s, h.opens-opens)
		}
		must(t, l, pressed(living, dune))
	})
}

// A confirmed press holds also when the TV would not have minded, as with a movie that has minutes in the house: its rest is
// wanted soon.
func TestTakenFromAFirstScreenThatYields(t *testing.T) {
	world(t, func(t *testing.T, h *house, l *Line) {
		must(t, l, pressed(living, dune))
		l.Yield(dune, true)
		hold(t, h, l, must(t, l, take(person(sam, cnn))), cnn)
		if b := refused(t, l, rest(living, dune)); !b.Kept {
			t.Errorf("busy = %+v", b)
		}
		s := l.Status().Taken
		if !s.Waiting(time.Now()) || s.Sure {
			t.Errorf("a movie that asks for its rest is nobody pressing: %+v", s)
		}
	})
}

// It was taken from one TV. The other one has nothing to do with that; and once a TV has the
// line again, whoever comes next finds nothing that is kept from anybody.
func TestTakenFromOneTVIsNotKeptFromAnother(t *testing.T) {
	world(t, func(t *testing.T, h *house, l *Line) {
		must(t, l, pressed(living, espn))
		hold(t, h, l, must(t, l, take(person(sam, cnn))), cnn)
		time.Sleep(10 * time.Second)
		hold(t, h, l, must(t, l, pressed(bedroom, "live:9")), "live:9")
		if s := l.Status(); s.Taken != nil {
			t.Errorf("taken = %+v", s.Taken)
		}
		must(t, l, pressed(living, espn))
	})
}

// The same for what was taken from an app: who turns from the TV's app to ours in front of the same
// TV does not get around it. Where nobody knows on which box it is, it counts as the same.
func TestTakenFromTheAppOfTheSameTV(t *testing.T) {
	nowhere := living
	nowhere.Addr = ""
	for _, c := range []struct {
		who  model.Viewer
		kept bool
	}{{living, true}, {nowhere, true}, {bedroom, false}} {
		withDoor(t, func(t *testing.T, h *house, l *Line) {
			taking(t, h, l)
			time.Sleep(time.Minute)
			if !c.kept {
				must(t, l, pressed(c.who, dune))
				return
			}
			if b := refused(t, l, pressed(c.who, dune)); !b.Kept {
				t.Errorf("busy = %+v", b)
			}
			if s := l.Status().Taken; !s.Waiting(time.Now()) || !s.Sure || s.Screen != "" {
				t.Errorf("taken = %+v", s)
			}
			// A grown-up there who confirms has it, and nothing is kept from the TV any more.
			g := must(t, l, take(pressed(c.who, dune)))
			if s := l.Status(); s.Grant != g.ID() || s.Taken != nil {
				t.Errorf("%+v", s)
			}
			if c.who.Addr == "" {
				return
			}
			// Its other app was turned away all that time and goes on trying, behind the one in front of it.
			stubborn(t, h, l, g, dune)
			if h.watchTV("live:9", "Nine") {
				t.Error("the app behind ours took the line from it")
			}
		})
	}
}

// Our app and another one on the same box. Whoever is in front of it has just gone from one to the
// other: nobody is asked, and nothing is said to be taken from anybody.
func TestTheOtherAppOnTheSameBox(t *testing.T) {
	withDoor(t, func(t *testing.T, h *house, l *Line) {
		h.mayStop = true
		h.watchTV(espn, "ESPN")
		id := h.tv.ID
		refused(t, l, person(living, cnn)) // it woke up by itself
		stubborn(t, h, l, must(t, l, pressed(living, cnn)), cnn)
		time.Sleep(3 * time.Second)
		if s := l.Status(); !slices.Equal(h.stops, []string{id}) || s.Grant == "" || s.Taken != nil {
			t.Fatalf("stops %v, %+v", h.stops, s)
		}
		// The app has not noticed that nobody looks at it any more, and goes on trying.
		if h.watchTV(espn, "ESPN") {
			t.Error("it got its stream back from the app in front of it")
		}
		stubborn(t, h, l, must(t, l, pressed(living, "live:9")), "live:9")
		if h.watchTV(espn, "ESPN") || h.names[len(h.names)-1] != "own" {
			t.Errorf("it gets the next one, opened as %v", h.names)
		}
	})
	withDoor(t, func(t *testing.T, h *house, l *Line) {
		h.mayStop = true
		h.watchTV(espn, "ESPN")
		stubborn(t, h, l, must(t, l, pressed(living, cnn)), cnn)
		time.Sleep(firmFor + 5*time.Second)
		if !h.watchTV(espn, "ESPN") { // from this box, or another TV on the same login
			t.Errorf("still kept from every TV app, opened as %v", h.names)
		}
	})
	withDoor(t, func(t *testing.T, h *house, l *Line) {
		h.mayStop = true
		h.watchTV(espn, "ESPN")
		stubborn(t, h, l, must(t, l, pressed(living, cnn)), cnn)
		time.Sleep(3 * time.Second)
		l.LetIn(cnn) // our app is not heard of any more
		time.Sleep(time.Second)
		if !h.watchTV(espn, "ESPN") {
			t.Fatal("the TV hangs: our app has gone and its other one gets nothing")
		}
		time.Sleep(3 * time.Second)
		if s := l.Status(); s.Grant != "" || s.Use.External == nil {
			t.Errorf("%+v", s)
		}
	})
	withDoor(t, func(t *testing.T, h *house, l *Line) {
		h.mayStop = true
		h.watchTV(espn, "ESPN")
		g := must(t, l, pressed(living, cnn))
		time.Sleep(time.Second)
		g.Release()
		// Somebody else after that has no more right than ever.
		h.stopTV()
		stubborn(t, h, l, must(t, l, person(sam, espn)), espn)
		time.Sleep(3 * time.Second)
		if !h.watchTV(cnn, "CNN") {
			t.Error("the TV was turned away for a stream nobody took from it")
		}
	})
}

// An app on another box is somebody who cannot be asked: one confirmation, and only of a grown-up.
func TestAnAppOnAnotherBox(t *testing.T) {
	world(t, func(t *testing.T, h *house, l *Line) {
		h.watchTV(espn, "ESPN") // in the living room
		up := bedroom
		up.Adult = true
		if b := refused(t, l, pressed(up, cnn)); b.Holder.External == nil || !b.CanTake {
			t.Errorf("busy = %+v", b)
		}
		if b := refused(t, l, take(pressed(bedroom, cnn))); b.CanTake {
			t.Error("a kid was offered the living room's stream")
		}
		h.with(func() { h.mayStop = true })
		hold(t, h, l, must(t, l, take(pressed(up, cnn))), cnn)
		if s := l.Status(); s.Taken == nil || s.Taken.Screen != "" || s.Taken.From.Client != "Living room TV" {
			t.Errorf("taken = %+v", s.Taken)
		}
	})
}

// Somebody here shares the channel of an app: who comes first is told about both, and does not cost them
// what they watch before it is confirmed.
func TestAFirstScreenAndASharedChannel(t *testing.T) {
	world(t, func(t *testing.T, h *house, l *Line) {
		h.watchTV(espn, "ESPN")
		g := must(t, l, person(mila, espn))
		hold(t, h, l, g, espn)
		l.Look(t.Context())
		up := bedroom
		up.Adult = true
		b := refused(t, l, pressed(up, cnn))
		if len(b.Holder.Viewers) != 2 || b.Holder.External == nil {
			t.Errorf("busy = %+v", b)
		}
		select {
		case <-g.Revoked():
			t.Error("Mila lost the channel to a refused claim")
		default:
		}
		// On the TV's own box only Mila is in the way.
		h.with(func() { h.mayStop = true })
		hold(t, h, l, must(t, l, pressed(living, cnn)), cnn)
	})
}

// The rule for TV apps is as it was: they get the line from a screen that comes first too, and that
// one gets it back when somebody presses there.
func TestAnAppStillTakesItFromAFirstScreen(t *testing.T) {
	withDoor(t, func(t *testing.T, h *house, l *Line) {
		stubborn(t, h, l, must(t, l, pressed(living, espn)), espn)
		time.Sleep(10 * time.Second)
		if !slices.Equal(h.names, []string{"tv"}) {
			t.Fatalf("opened as %v", h.names)
		}
		if !h.watchTV(cnn, "CNN") {
			t.Fatal("the TV app was refused")
		}
		time.Sleep(3 * time.Second)
		s := l.Status()
		if s.Grant != "" || len(s.Ended) != 1 || s.Ended[0].To == nil {
			t.Errorf("%+v", s)
		}
	})
}

// A film retries for missing bytes after two seconds, before a screen that left without a word
// is known to be away. That retry is not a press to switch back from the other app.
func TestFilmRetryLeavesTheOtherAppOnTheSameBoxAlone(t *testing.T) {
	withDoor(t, func(t *testing.T, h *house, l *Line) {
		stubborn(t, h, l, must(t, l, pressed(living, dune)), dune)
		if !h.watchTV(cnn, "CNN") {
			t.Fatal("the app was refused")
		}
		time.Sleep(3 * time.Second)
		if b := refused(t, l, rest(living, dune)); b.Holder.External == nil || b.Holder.Source != cnn {
			t.Errorf("the app lost its picture: %+v", b)
		}
	})
}

// A recording that a grown-up let have the line from another screen holds like what they take for themselves.
func TestARecordingAGrownUpAgreedTo(t *testing.T) {
	world(t, func(t *testing.T, h *house, l *Line) {
		must(t, l, pressed(living, espn))
		c := take(recording(false))
		c.Who = model.Viewer{Adult: true}
		hold(t, h, l, must(t, l, c), cnn)
		time.Sleep(time.Minute)
		if b := refused(t, l, pressed(living, espn)); !b.Kept {
			t.Errorf("busy = %+v", b)
		}
		must(t, l, pressed(bedroom, espn))
	})
}

// Whatever is asked of a line that is closed, it answers.
func TestAFirstScreenAndAClosedLine(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := New(newHouse(t), nil)
		must(t, l, person(sam, espn)) // does not let go
		got := make(chan error, 1)
		go func() { _, err := l.Claim(context.Background(), pressed(living, cnn)); got <- err }()
		synctest.Wait()
		l.Close()
		if err := <-got; !errors.Is(err, ErrClosed) {
			t.Errorf("err = %v", err)
		}
	})
}

// Two TVs watch one channel, and a grown-up takes the line from both. Neither gets it back by itself.
func TestTakenFromTwoFirstScreens(t *testing.T) {
	withDoor(t, func(t *testing.T, h *house, l *Line) {
		up := bedroom
		up.First = true
		g := must(t, l, pressed(living, espn))
		hold(t, h, l, g, espn)
		l.Watching(espn, []model.Viewer{living, up})
		time.Sleep(10 * time.Second)
		stubborn(t, h, l, must(t, l, take(person(sam, cnn))), cnn)
		time.Sleep(10 * time.Second)
		for _, tv := range []model.Viewer{living, up} {
			if b := refused(t, l, pressed(tv, dune)); !b.Kept {
				t.Errorf("%s: %+v", tv.Where, b)
			}
		}
	})
}
