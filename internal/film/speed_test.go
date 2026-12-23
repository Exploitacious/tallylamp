package film

import (
	"fmt"
	"testing"
	"time"
)

// How long a film takes to its first picture, a far seek and a place to resume,
// with a provider that answers in 0.7 s and sends 4 MB/s. The number of opens is
// what decides it, and is checked; the times are printed.
func TestTimeToPicture(t *testing.T) {
	for _, c := range []struct {
		name  string
		at    time.Duration
		opens int // to the first segment
	}{
		{"heavy.mkv", 0, 2},                // the index can wait: at most, its open has begun by now
		{"heavy.mkv", 80 * time.Second, 3}, // head, index, the place
		{"heavy.mp4", 0, 3},
	} {
		p := &provider{path: film(t, c.name), latency: 700 * time.Millisecond, rate: 4 << 20}
		s := newStore(t, Options{Upstream: p})
		began := time.Now()
		lap := func() float64 {
			d := time.Since(began).Seconds()
			began = time.Now()
			return d
		}
		r, err := s.OpenAt(t.Context(), src, c.name[6:], c.at, (&line{}).claim)
		if err != nil {
			t.Fatal(err)
		}
		index := lap()
		b, err := r.Play(Decision{Mode: AsHLS, Caps: everything.Caps})
		if err != nil {
			t.Fatal(err)
		}
		_, segs, ended := segments(t, b, "v.m3u8")
		near := func(at float64) string {
			for _, s := range segs {
				if s.start+s.dur > at {
					return s.name
				}
			}
			return segs[len(segs)-1].name
		}
		get(t, b, near(c.at.Seconds()))
		first := lap()
		opens, _ := p.seen()
		if len(opens) > c.opens {
			t.Errorf("%s from %v: %d opens before the first segment: %v", c.name, c.at, len(opens), opens)
		}
		if !ended {
			until(t, "the list is whole", func() bool { _, segs, ended = segments(t, b, "v.m3u8"); return ended })
			t.Logf("the whole list %.2f s after the first segment", lap())
			opens, _ = p.seen()
		}
		get(t, b, near(110))
		far := lap()
		get(t, b, near(40))
		back := lap()
		after, over := p.seen()
		if len(after) > len(opens)+2 || over > 0 {
			t.Errorf("%s: two seeks took %d opens, %d overlapped", c.name, len(after)-len(opens), over)
		}
		t.Logf("%s from %v: index %.2f s, first segment %.2f s later, far seek %.2f s, back %.2f s", c.name, c.at, index, first, far, back)
		r.Close()
	}
}

// A segment of a film that is in the house, 720p at 6 Mbit/s and 4 s long.
func BenchmarkSegmentInTheHouse(b *testing.B) {
	r, _ := openFilm(b, "heavy.mkv", "mkv")
	p, err := r.Play(Decision{Mode: AsHLS, Caps: everything.Caps})
	if err != nil {
		b.Fatal(err)
	}
	until(b, "the film is in the house", func() bool { return r.Status().Complete })
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		get(b, p, fmt.Sprintf("v-%d.m4s", i%20))
	}
}
