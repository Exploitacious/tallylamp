package film

import "testing"

func TestShares(t *testing.T) {
	var e extents
	if got := e.shares(100); got != nil {
		t.Errorf("nothing is here, but shares are %v", got)
	}
	e.add(0, 250)
	e.add(500, 750)
	got := e.shares(1000)
	if len(got) != 2 || got[0] != [2]float64{0, 0.25} || got[1] != [2]float64{0.5, 0.75} {
		t.Errorf("shares are %v", got)
	}

	// A film that was jumped around in: still short, in order and covering its ends.
	e = nil
	const total = 100_000
	for i := int64(0); i < 1000; i++ {
		e.add(i*100, i*100+40)
	}
	got = e.shares(total)
	if len(got) == 0 || len(got) > mostShares {
		t.Fatalf("%d stretches", len(got))
	}
	last := -1.0
	for _, r := range got {
		if r[0] <= last || r[1] < r[0] {
			t.Fatalf("out of order: %v", got)
		}
		last = r[1]
	}
	if got[0][0] != 0 || last < 0.999 {
		t.Errorf("ends at %v and %v", got[0][0], last)
	}
}
