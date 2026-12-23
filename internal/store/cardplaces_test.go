package store

import (
	"testing"
	"time"
)

// What is kept between two writes must never outlive the second one (T2: a place that
// moved is shown where it is now).
func TestCardPlacesFollowEveryWrite(t *testing.T) {
	s, c := open(t)
	const sam = "sam"
	keys := []string{"m:one-2001", "m:two-2002"}
	at := c.now()
	save := func(key string, pos float64, end bool) {
		t.Helper()
		at = at.Add(time.Second)
		_, err := s.SaveProgress(ctx, sam, Progress{Key: key, Pos: pos, Dur: 5400, Finished: end, Meant: true, Updated: at})
		ok(t, err)
	}
	look := func(key string) float64 {
		t.Helper()
		got, err := s.CardPlaces(ctx, sam, keys)
		ok(t, err)
		return got[key].Pos
	}
	if got := look(keys[0]); got != 0 {
		t.Fatalf("a place nobody left: %v", got)
	}
	save(keys[0], 600, false)
	if got := look(keys[0]); got != 600 {
		t.Fatalf("after the first place: %v", got)
	}
	save(keys[0], 1200, false)
	save(keys[1], 300, false)
	if a, b := look(keys[0]), look(keys[1]); a != 1200 || b != 300 {
		t.Fatalf("after moving on: %v and %v", a, b)
	}
	save(keys[1], 9, false) // back to the beginning on purpose: that is a place too
	if got := look(keys[1]); got != 9 {
		t.Fatalf("after going back to the first half minute: %v", got)
	}
	save(keys[0], 5390, true) // the end: watched, and no place any more
	if got := look(keys[0]); got != 0 {
		t.Fatalf("a finished film has a place: %v", got)
	}
}
