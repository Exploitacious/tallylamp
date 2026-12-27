package line

import (
	"context"
	"errors"
	"io"
	"net"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// withDoor is a house where our streams can be opened in the TV app's own name.
func withDoor(t *testing.T, fn func(t *testing.T, h *house, l *Line)) {
	t.Helper()
	world(t, func(t *testing.T, h *house, l *Line) {
		h.door = true
		fn(t, h, l)
	})
}

// stubborn holds a grant like an ingest does: when its stream ends it opens it
// again at once, for as long as the grant lasts.
func stubborn(t *testing.T, h *house, l *Line, g model.Grant, src model.SourceID) {
	t.Helper()
	up := l.Gate(h)
	first := make(chan struct{})
	go func() {
		defer g.Release()
		for n := 0; ; n++ {
			rc, err := up.OpenLive(t.Context(), src)
			if n == 0 {
				close(first)
			}
			for err == nil {
				select {
				case <-g.Revoked():
					err = ErrRevoked
				default:
					_, err = rc.Read(make([]byte, 188))
				}
			}
			if rc != nil {
				rc.Close()
			}
			select {
			case <-g.Revoked():
				return
			case <-t.Context().Done():
				return
			default:
			}
		}
	}()
	<-first
}

// docs/LINE.md rule 5. The fake house fails the test when we take the line back
// while the TV is still coming on, and when an opening of ours ends its stream.
func TestTheTVGetsTheLineWhenItAsks(t *testing.T) {
	for _, settle := range []time.Duration{0, 300 * time.Millisecond, 5 * time.Second} {
		t.Run(settle.String(), func(t *testing.T) {
			withDoor(t, func(t *testing.T, h *house, l *Line) {
				h.settle = settle
				stubborn(t, h, l, must(t, l, person(sam, espn)), espn)
				time.Sleep(10 * time.Second)
				asked := time.Now()
				if !h.watchTV(cnn, "CNN") {
					t.Fatal("the TV was refused")
				}
				if d := time.Since(asked); d > settle {
					t.Errorf("the TV waited %v", d)
				}
				time.Sleep(3 * time.Second)
				s := l.Status()
				if s.Grant != "" || s.Use.External == nil || s.Use.Title != "CNN" {
					t.Errorf("the line is not seen to be the TV's: %+v", s)
				}
				if n := len(s.Ended); n != 1 || s.Ended[0].To == nil || s.Ended[0].To.Source != cnn || s.Ended[0].Forced {
					t.Errorf("nobody is told why: %+v", s.Ended)
				}
				if b := refused(t, l, person(sam, espn)); b.Holder.External == nil {
					t.Errorf("busy = %+v", b)
				}
			})
		})
	}
}

// The TV comes on after the line was granted and before anything was opened.
func TestLooksBeforeOpeningInTheTVsName(t *testing.T) {
	withDoor(t, func(t *testing.T, h *house, l *Line) {
		g := must(t, l, person(sam, espn))
		h.watchTV(cnn, "CNN")
		time.Sleep(time.Second)
		if _, err := l.Gate(h).OpenLive(t.Context(), espn); !errors.Is(err, model.ErrLineBusy) {
			t.Fatalf("err = %v", err)
		}
		select {
		case <-g.Revoked():
		default:
			t.Error("the grant is still good although the TV has the line")
		}
		if h.opens != 0 {
			t.Error("asked the provider although the TV was on")
		}
	})
}

// On the TV's own channel both share, and neither ends the other.
func TestJoiningTheTVInItsName(t *testing.T) {
	withDoor(t, func(t *testing.T, h *house, l *Line) {
		h.watchTV(espn, "ESPN")
		stubborn(t, h, l, must(t, l, person(sam, espn)), espn)
		time.Sleep(20 * time.Second)
		if s := l.Status(); s.Grant == "" || len(s.Use.Viewers) != 2 || h.names[0] != "tv" {
			t.Errorf("not shared: %+v, opened as %v", s.Use, h.names)
		}
		h.stopTV() // it moves on
		h.watchTV(cnn, "CNN")
		time.Sleep(2 * time.Second)
		if s := l.Status(); s.Grant != "" || s.Use.Title != "CNN" {
			t.Errorf("we stayed on the line: %+v", s.Use)
		}
	})
}

func TestABlindEngineOpensInOurOwnName(t *testing.T) {
	withDoor(t, func(t *testing.T, h *house, l *Line) {
		h.blind = true
		if _, err := l.Gate(h).OpenLive(t.Context(), espn); !errors.Is(err, ErrNoGrant) {
			t.Fatal(err)
		}
		hold(t, h, l, must(t, l, person(sam, espn)), espn)
		if !slices.Equal(h.names, []string{"own"}) {
			t.Errorf("opened as %v without knowing who is on", h.names)
		}
	})
}

// What was just taken from the TV is out of its app's reach, and so is what the
// same people watch next, until the app has surely stopped trying to come back.
func TestWhatWasTakenFromTheTVStaysTaken(t *testing.T) {
	withDoor(t, func(t *testing.T, h *house, l *Line) {
		h.watchTV(espn, "ESPN")
		h.mayStop = true
		g := must(t, l, take(person(sam, cnn)))
		hold(t, h, l, g, cnn)
		time.Sleep(time.Minute)
		if h.watchTV(espn, "ESPN") {
			t.Error("the TV app's retry took the line back")
		}
		hold(t, h, l, must(t, l, person(sam, "live:9")), "live:9")
		time.Sleep(firmFor)
		hold(t, h, l, must(t, l, person(sam, cnn)), cnn)
		if !slices.Equal(h.names, []string{"own", "own", "tv"}) {
			t.Errorf("opened as %v", h.names)
		}
	})
}

// A stream can end for other reasons. Then it comes back, but not before the TV
// would have shown up.
func TestAStreamThatEndsForNobodyComesBack(t *testing.T) {
	withDoor(t, func(t *testing.T, h *house, l *Line) {
		g := must(t, l, person(sam, espn))
		stubborn(t, h, l, g, espn)
		time.Sleep(5 * time.Second)
		h.with(func() { h.ofTV.cut() })
		time.Sleep(quietFor - time.Second)
		if h.opened() != 1 {
			t.Error("came back at once, with no idea who ended it")
		}
		time.Sleep(4 * time.Second)
		if s := l.Status(); h.opened() != 2 || s.Grant != g.ID() || s.Step != model.StepBytes {
			t.Errorf("did not come back: %d openings, %+v", h.opened(), s)
		}
	})
}

// A file that was read to its end has not been taken away, and a program that is over
// hardly.
func TestWhatEndsByItselfIsNoCut(t *testing.T) {
	for _, c := range []struct {
		name string
		end  ending
		err  error
		want time.Duration
	}{
		{"channel", channelEnded, io.EOF, quietFor},
		{"program over", programEnded, io.EOF, quietAfterEnd},
		{"program cut", programEnded, io.ErrUnexpectedEOF, quietFor},
	} {
		if got := c.end(100, c.err); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
	withDoor(t, func(t *testing.T, h *house, l *Line) {
		must(t, l, person(sam, dune))
		up := l.Gate(shortFile{h})
		for range 3 { // the index at the end of a film, then the middle: each opening at once
			began := time.Now()
			r, err := up.OpenFilm(t.Context(), dune, "mkv", 0)
			if err != nil {
				t.Fatal(err)
			}
			if d := time.Since(began); d > time.Second {
				t.Errorf("held off for %v after a file that was read to its end", d)
			}
			if _, err := io.Copy(io.Discard, r.Body); err != nil {
				t.Fatal(err)
			}
		}
	})
}

// shortFile is a provider whose films are ten bytes long.
type shortFile struct{ *house }

func (s shortFile) AsTV() model.Opener { return s }
func (s shortFile) OpenFilm(_ context.Context, _ model.SourceID, _ string, from int64) (*model.Range, error) {
	return &model.Range{Body: io.NopCloser(strings.NewReader("0123456789"[from:])), Start: from, Total: 10}, nil
}

func TestBackgroundWorkHasItsHours(t *testing.T) {
	world(t, func(t *testing.T, h *house, l *Line) {
		until := time.Now().Add(time.Hour)
		l.Background(func(now time.Time, _ model.Claim) bool { return now.Before(until) })
		fetch := at(person(model.Viewer{}, dune), model.PriFetch)
		g := must(t, l, fetch)
		hold(t, h, l, g, dune)
		time.Sleep(59 * time.Minute)
		if l.Status().Grant != g.ID() {
			t.Fatal("ended early")
		}
		time.Sleep(2 * time.Minute)
		if l.Status().Grant != "" {
			t.Error("still on the line after its hours")
		}
		refused(t, l, fetch)
		must(t, l, person(sam, espn)) // people have none
	})
}

// ---- a grant owns its connections ----

// deafProvider is an opener that ignores being told to stop.
type deafProvider struct {
	*house
	hands bool          // it hands its connections over
	conns chan net.Conn // the far ends
	awake chan struct{} // closed when it finally returns
}

func (d *deafProvider) OpenLive(ctx context.Context, _ model.SourceID) (io.ReadCloser, error) {
	near, far := net.Pipe()
	d.conns <- far
	if d.hands {
		var err error
		if near, err = model.HoldFrom(ctx)(near); err != nil {
			return nil, err
		}
	}
	<-d.awake
	return near, nil
}

// Release and the end of a stuck holder are facts, not guesses: with its
// connections in hand the line closes them, and without them it waits.
func TestTheLineComesFreeWhenTheConnectionIsGone(t *testing.T) {
	for _, hands := range []bool{true, false} {
		world(t, func(t *testing.T, h *house, l *Line) {
			deaf := &deafProvider{house: h, hands: hands, conns: make(chan net.Conn, 1), awake: make(chan struct{})}
			g := must(t, l, person(sam, espn))
			opened := make(chan error, 1)
			go func() {
				rc, err := l.Gate(deaf).OpenLive(t.Context(), espn)
				if rc != nil {
					rc.Close()
				}
				opened <- err
			}()
			far := <-deaf.conns
			go g.Release()
			time.Sleep(cutWait + time.Millisecond)
			if hands {
				if _, err := far.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
					t.Errorf("the connection is still open: %v", err)
				}
				must(t, l, person(mila, cnn)).Release()
			} else {
				if b := refused(t, l, person(mila, cnn)); b == nil || l.Status().Grant != g.ID() {
					t.Error("the line went to somebody else while the connection could still be open")
				}
			}
			close(deaf.awake)
			if err := <-opened; !errors.Is(err, ErrRevoked) {
				t.Errorf("an opening came through after the end: %v", err)
			}
			synctest.Wait()
			must(t, l, person(mila, cnn))
		})
	}
}

// A connection made after the end is closed before anything is sent on it.
func TestAConnectionThatComesTooLate(t *testing.T) {
	world(t, func(t *testing.T, _ *house, l *Line) {
		g := must(t, l, person(sam, espn)).(*grant)
		g.Release()
		near, far := net.Pipe()
		if _, err := g.hold(near); !errors.Is(err, ErrRevoked) {
			t.Errorf("err = %v", err)
		}
		if _, err := far.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
			t.Errorf("still open: %v", err)
		}
	})
}
