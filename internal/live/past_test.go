package live

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Exploitacious/tallylamp/internal/media/ts"
	"github.com/Exploitacious/tallylamp/internal/media/ts/tstest"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// archive is a provider's catch-up: whole minutes, times that begin at nothing for
// every request, twenty times as fast as the program, and nothing that has not been
// on yet. Its connections are counted like the provider's.
type archive struct {
	*provider
	clip stream

	mu   sync.Mutex
	asks []span
	drop time.Duration // the first connection breaks off after this much of the program
	pace time.Duration // between two seconds of the program; 0: twenty times its speed
	late time.Duration // before it sends anything
}

type span struct {
	from time.Time
	dur  time.Duration
}

func (a *archive) OpenCatchup(ctx context.Context, src model.SourceID, from time.Time, dur time.Duration) (io.ReadCloser, error) {
	a.mu.Lock()
	a.asks = append(a.asks, span{from, dur})
	have := min(dur, time.Since(from))
	broken := a.drop > 0 && len(a.asks) == 1
	if broken {
		have = a.drop
	}
	a.mu.Unlock()
	a.serve = func(ctx context.Context, _ int, w io.Writer) error {
		time.Sleep(a.late)
		pause := 50 * time.Millisecond
		if a.pace > 0 {
			pause = a.pace
		}
		if err := a.clip.fast(ctx, w, have.Seconds(), pause); err != nil {
			return err
		}
		if broken {
			return io.ErrUnexpectedEOF
		}
		return nil
	}
	return a.OpenLive(ctx, src)
}

// fast sends the first seconds of an endless clip, one at a time with a pause between.
func (s stream) fast(ctx context.Context, w io.Writer, seconds float64, pause time.Duration) error {
	for loop := 0.0; loop*s.seconds < seconds; loop++ {
		b := bytes.Clone(s.b)
		ts.Shift(b, int64(loop*s.seconds*second))
		if left := seconds - loop*s.seconds; left < s.seconds {
			b = b[:int(left/s.seconds*float64(len(b)))/ts.PacketSize*ts.PacketSize]
		}
		for len(b) > 0 {
			n := min(len(b), len(s.b)/20/ts.PacketSize*ts.PacketSize+ts.PacketSize)
			if _, err := w.Write(b[:n]); err != nil {
				return err
			}
			b = b[n:]
			select {
			case <-time.After(pause):
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
	return nil
}

func inArchive(t *testing.T, fn func(t *testing.T, a *archive, r *Reel)) {
	t.Helper()
	c := clip(t)
	synctest.Test(t, func(t *testing.T) {
		a := &archive{provider: &provider{}, clip: c}
		r := newReel(t, a.provider, func(cfg *Config) { cfg.Open = a })
		defer r.Close()
		time.Sleep(3*time.Hour + 20*time.Second) // so that there is a past, and minutes do not begin with us
		fn(t, a, r)
	})
}

func (l listing) total() (sum float64) {
	for _, d := range l.durs {
		sum += d
	}
	return sum
}

func watchPast(t *testing.T, r *Reel, from, to time.Time, g func() (model.Grant, error)) *Reader {
	t.Helper()
	rd, err := r.Catchup(t.Context(), src, channel, from, to, g)
	if err != nil {
		t.Fatal(err)
	}
	return rd
}

func TestProgramFromTheArchive(t *testing.T) {
	inArchive(t, func(t *testing.T, a *archive, r *Reel) {
		from := time.Now().Add(-time.Hour).Truncate(time.Minute).Add(25 * time.Second)
		to := from.Add(5 * time.Minute)
		g, _ := a.grant()
		rd := watchPast(t, r, from, to, func() (model.Grant, error) { return g, nil })
		defer rd.Close()

		if _, _, on := r.OnAir(); on {
			t.Error("the archive passes for the channel")
		}
		first := playlist(t, rd)
		if first.ended || first.walls[0].After(from) || from.Sub(first.walls[0]) > 5*time.Second {
			t.Errorf("begins at %v for %v:\n%s", first.walls[0], from, first.text)
		}
		if at := first.walls[0].Add(time.Duration(first.start * float64(time.Second))); at.Sub(from).Abs() > 50*time.Millisecond {
			t.Errorf("the player starts at %v, asked for %v", at, from)
		}
		// Five minutes at twenty times the speed: then the line is free, while it plays on.
		select {
		case <-g.(*grant).released:
		case <-time.After(30 * time.Second):
			t.Fatal("the line is still held although all of it is here")
		}
		synctest.Wait() // the line goes back first, then the rest is put away
		l := playlist(t, rd)
		if !l.ended || l.total() < 299 || l.total() > 310 || len(l.breaks) != 0 {
			t.Errorf("%.1f s, breaks %v, ended %v", l.total(), l.breaks, l.ended)
		}
		l.names = l.names[:3] // the clip repeats after 20 s, and its sound does not join cleanly
		tstest.Decodes(t, l.read(t, rd), "a program from the archive")
		if _, n := a.connections(); n != 1 || !a.asks[0].from.Equal(from.Truncate(time.Minute)) {
			t.Errorf("%d openings: %v", n, a.asks)
		}
		// It is part of what the reel has now, so going back in it costs nothing.
		if s := r.Span(channel); len(s) != 1 || s[0].To.Before(to.Add(-time.Second)) {
			t.Errorf("span %v", s)
		}
	})
}

// The archive starts on a minute. When it takes long to get from there to the moment
// that was asked for, the viewer begins a little early instead of waiting.
func TestSlowArchiveStartsEarly(t *testing.T) {
	inArchive(t, func(t *testing.T, a *archive, r *Reel) {
		a.pace = time.Second / 2
		from := time.Now().Add(-time.Hour).Truncate(time.Minute).Add(50 * time.Second)
		rd := watchPast(t, r, from, from.Add(5*time.Minute), a.grant)
		defer rd.Close()
		began := time.Now()
		l := playlist(t, rd)
		if d := time.Since(began); d > exactLook+3*time.Second {
			t.Errorf("the picture took %v", d)
		}
		if early := from.Sub(l.walls[0]); early <= 0 || early > time.Minute {
			t.Errorf("begins %v before the moment", early)
		}
		time.Sleep(4 * time.Minute)
		if l := playlist(t, rd); !l.ended || len(l.breaks) != 0 || l.total() < 300 {
			t.Errorf("ended %v, %.0f s, breaks %v", l.ended, l.total(), l.breaks)
		}
	})
}

// An archive that is quick enough is waited for: what comes before the moment that was asked
// for is not shown.
func TestTheMomentThatWasAskedFor(t *testing.T) {
	for _, pace := range []time.Duration{time.Second / 20, time.Second / 6} {
		inArchive(t, func(t *testing.T, a *archive, r *Reel) {
			a.pace = pace
			from := time.Now().Add(-time.Hour).Truncate(time.Minute).Add(55 * time.Second)
			rd := watchPast(t, r, from, from.Add(5*time.Minute), a.grant)
			defer rd.Close()
			began := time.Now()
			l := playlist(t, rd)
			if d := time.Since(began); d > exactWait+3*time.Second {
				t.Errorf("the picture took %v", d)
			}
			if at := l.walls[0].Add(time.Duration(l.start * float64(time.Second))); at.Sub(from).Abs() > 50*time.Millisecond {
				t.Errorf("a second of the program every %v: starts %v from the moment", pace, at.Sub(from))
			}
		})
	}
}

// One that took nearly all the patience there is to answer does not get the rest of it to be exact.
func TestALateArchiveIsNotAlsoExact(t *testing.T) {
	inArchive(t, func(t *testing.T, a *archive, r *Reel) {
		a.pace, a.late = time.Second/6, 17*time.Second
		from := time.Now().Add(-time.Hour).Truncate(time.Minute).Add(55 * time.Second)
		rd := watchPast(t, r, from, from.Add(5*time.Minute), a.grant)
		defer rd.Close()
		began := time.Now()
		playlist(t, rd)
		if d := time.Since(began); d > 23*time.Second {
			t.Errorf("the picture took %v", d)
		}
	})
}

func TestArchiveThatBreaksOff(t *testing.T) {
	inArchive(t, func(t *testing.T, a *archive, r *Reel) {
		a.drop = 200 * time.Second
		from := time.Now().Add(-time.Hour).Truncate(time.Minute)
		rd := watchPast(t, r, from, from.Add(8*time.Minute), a.grant)
		defer rd.Close()
		time.Sleep(time.Minute)
		l := playlist(t, rd)
		if !l.ended || len(l.breaks) != 1 || len(a.asks) != 2 {
			t.Fatalf("ended %v, breaks %v, asked %v", l.ended, l.breaks, a.asks)
		}
		// Nothing is missing and hardly anything comes twice.
		if d := l.total() - 480; d < -0.5 || d > 5 {
			t.Errorf("%.1f s of 480", l.total())
		}
		if s := r.Span(channel); len(s) != 1 {
			t.Errorf("span %v", s)
		}
	})
}

// From the start of something that is still on: what is there is fetched and the line
// let go; the rest follows when there is enough of it, or when the viewer gets close.
func TestProgramThatIsStillOn(t *testing.T) {
	inArchive(t, func(t *testing.T, a *archive, r *Reel) {
		from := time.Now().Add(-30 * time.Minute).Truncate(time.Minute)
		to := from.Add(time.Hour)
		grants := 0
		rd := watchPast(t, r, from, to, func() (model.Grant, error) { grants++; return a.grant() })
		defer rd.Close()
		began := time.Now()
		playlist(t, rd)
		time.Sleep(2 * time.Minute)
		if now, _ := a.connections(); now != 0 {
			t.Error("the line is held for a program that has not happened yet")
		}
		for time.Since(began) < 65*time.Minute {
			// The viewer plays along from the beginning.
			at := from.Add(time.Since(began))
			l := playlist(t, rd)
			for i, name := range l.names {
				if w := l.walls[i]; !w.IsZero() && w.Before(at) && w.Add(20*time.Second).After(at) {
					f, err := rd.Segment(t.Context(), name)
					if err != nil {
						t.Fatal(err)
					}
					f.Close()
				}
			}
			if !l.ended && l.walls[0].Add(time.Duration(l.total()*float64(time.Second))).Before(at.Add(time.Minute)) {
				t.Fatalf("%v in, only %.0f s are here", time.Since(began), l.total())
			}
			time.Sleep(20 * time.Second)
		}
		if l := playlist(t, rd); !l.ended || l.total() < 3590 || l.total() > 3640 {
			t.Errorf("ended %v with %.0f s", l.ended, l.total())
		}
		if grants < 2 || grants > 8 {
			t.Errorf("asked for the line %d times", grants)
		}
	})
}

func TestComingBackToTheArchive(t *testing.T) {
	inArchive(t, func(t *testing.T, a *archive, r *Reel) {
		from := time.Now().Add(-2 * time.Hour).Truncate(time.Minute)
		to := from.Add(40 * time.Minute)
		rd := watchPast(t, r, from, to, a.grant)
		time.Sleep(time.Minute) // half of it
		rd.Close()
		time.Sleep(20 * time.Second)
		if now, _ := a.connections(); now != 0 {
			t.Fatal("goes on although nobody watches")
		}
		have := r.Span(channel)[0].To.Sub(from)
		if have < 15*time.Minute || have > 35*time.Minute {
			t.Fatalf("%v are here", have)
		}
		// Somebody else has the line now, and what is here still plays.
		var busy atomic.Bool
		busy.Store(true)
		rd = watchPast(t, r, from.Add(5*time.Minute), to, func() (model.Grant, error) {
			if busy.Load() {
				return nil, &model.Busy{}
			}
			return a.grant()
		})
		defer rd.Close()
		if l := playlist(t, rd); l.ended || !l.walls[0].Add(5*time.Second).After(from.Add(5*time.Minute)) {
			t.Errorf("ended %v, begins at %v", l.ended, l.walls[0])
		}
		time.Sleep(time.Minute)
		busy.Store(false)
		time.Sleep(2 * time.Minute)
		if l := playlist(t, rd); !l.ended || l.total() < 35*60-1 || l.total() > 35*60+15 {
			t.Errorf("ended %v with %.0f s", l.ended, l.total())
		}
		if n := len(a.asks); n != 2 || a.asks[1].from.Before(from.Add(have-time.Minute)) {
			t.Errorf("fetched again what was here: %v", a.asks)
		}
	})
}

func TestArchiveSaysNo(t *testing.T) {
	inArchive(t, func(t *testing.T, a *archive, r *Reel) {
		a.fail = func(int) error { return model.ErrGone }
		from := time.Now().Add(-time.Hour)
		rd := watchPast(t, r, from, from.Add(time.Hour), a.grant)
		defer rd.Close()
		if err := rd.Playlist(t.Context(), io.Discard); !errors.Is(err, model.ErrGone) {
			t.Errorf("err = %v", err)
		}
	})
}

// What came from the archive is old by its own time from the first moment. It goes
// when nobody has wanted it for a while, not at once.
func TestTheArchiveIsKeptAWhile(t *testing.T) {
	inArchive(t, func(t *testing.T, a *archive, r *Reel) {
		r.SetLimits(time.Hour, 0)
		from := time.Now().Add(-150 * time.Minute)
		rd := watchPast(t, r, from, from.Add(10*time.Minute), a.grant)
		time.Sleep(90 * time.Minute) // paused
		if l := playlist(t, rd); !l.ended || l.total() < 599 {
			t.Errorf("only %.0f s are left while somebody watches", l.total())
		}
		rd.Close()
		time.Sleep(50 * time.Minute)
		if len(r.Span(channel)) != 1 {
			t.Error("thrown away too soon")
		}
		time.Sleep(20 * time.Minute)
		if len(r.Span(channel)) != 0 || r.Usage() != 0 {
			t.Error("never thrown away")
		}
	})
}

// A recording that begins on the reel and ends in the archive is one recording.
func TestRecordingFromBoth(t *testing.T) {
	inArchive(t, func(t *testing.T, a *archive, r *Reel) {
		a.serve = steady(a.clip)
		live, err := r.Join(t.Context(), src, channel, a.grant)
		if err != nil {
			t.Fatal(err)
		}
		from := time.Now()
		time.Sleep(2 * time.Minute)
		live.Close()
		time.Sleep(20 * time.Minute)
		to := from.Add(10 * time.Minute)
		pin := r.Pin(channel, from, to)
		defer pin.Release()
		have, _ := pin.Have()
		rd := watchPast(t, r, have[0].To, to, a.grant)
		defer rd.Close()
		time.Sleep(time.Minute)
		have, size := pin.Have()
		if len(have) != 1 || have[0].To.Before(to.Add(-time.Second)) || size == 0 {
			t.Fatalf("the pin holds %v", have)
		}
		dir := t.TempDir() + "/kept"
		if err := pin.Export(t.Context(), dir); err != nil {
			t.Fatal(err)
		}
		kept, err := r.OpenKept(dir)
		if err != nil {
			t.Fatal(err)
		}
		defer kept.Close()
		l := playlist(t, kept)
		if l.total() < 598 || l.total() > 620 || len(l.breaks) != 1 {
			t.Errorf("%.0f s, breaks %v", l.total(), l.breaks)
		}
		l.names = l.names[l.breaks[0]:][:2] // where the archive takes over; the clip begins anew soon after, and its sound does not fit there
		tstest.Decodes(t, l.read(t, kept), "a recording from both")
	})
}
