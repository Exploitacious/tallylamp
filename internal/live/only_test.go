package live

import (
	"errors"
	"io/fs"
	"testing"
	"testing/synctest"
	"time"
)

// A reader that is kept to a stretch of time lists nothing outside it, and hands nothing from outside it to somebody
// who guesses a segment's number.
func TestAReaderKeptToAStretch(t *testing.T) {
	s := clip(t)
	synctest.Test(t, func(t *testing.T) {
		p := &provider{serve: steady(s)}
		r := newReel(t, p, nil)
		defer r.Close()
		rd := join(t, r, p)
		defer rd.Close()
		playlist(t, rd)
		time.Sleep(3 * time.Minute)
		all := playlist(t, rd)
		from := time.Now().Add(-time.Minute)
		rd.Within(from, time.Time{})
		l := playlist(t, rd)
		if len(l.names) == 0 || len(l.names) >= len(all.names) || l.walls[0].Before(from.Truncate(time.Second)) || l.total() > 62 {
			t.Fatalf("%d of %d listed, the first at %v, bound %v", len(l.names), len(all.names), l.walls[0], from)
		}
		if _, err := rd.Segment(t.Context(), all.names[0]); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("an earlier one by its name: %v", err)
		}
		l.read(t, rd)
		rd.Within(from, from.Add(30*time.Second))
		if short := playlist(t, rd); len(short.names) >= len(l.names) || short.total() > 37 {
			t.Errorf("%.0f seconds listed with an end", short.total())
		}
		if _, err := rd.Segment(t.Context(), l.names[len(l.names)-1]); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("a later one by its name: %v", err)
		}
	})
}
