package model

import "testing"

// A program of ninety minutes, from second 0 of its evening: what bookings of it, around it and inside it keep.
func TestCovers(t *testing.T) {
	const m = 60
	for name, c := range map[string]struct {
		from, to int64 // minutes after the program begins
		made     bool  // asked for as this program
		named    bool  // goes by its name, however it was asked for
		want     Cover
		keeps    bool // of one that is over
	}{
		"its own":                             {0, 90, true, true, CoversOwn, true},
		"the same hour under another name":    {0, 90, false, false, CoversAll, true},
		"the same hour by its name":           {0, 90, false, true, CoversOwn, true},
		"off by what a guide is off by":       {2, 93, true, true, CoversOwn, true},
		"that by hand, under another name":    {-1, 92, false, false, CoversAll, true},
		"that by hand, by its name":           {-1, 92, false, true, CoversOwn, true},
		"begun an hour late, of this program": {60, 90, true, true, CoversOwn, true},
		"the last fifteen minutes by hand":    {75, 90, false, false, CoversPart, false},
		"three minutes in the middle":         {40, 43, false, false, CoversPart, false},
		"all but six minutes":                 {6, 90, false, false, CoversPart, false},
		"all but five minutes":                {5, 90, false, false, CoversAll, true},
		"a whole evening around it":           {-30, 150, false, false, CoversAll, true},
		"the one before, shifted a little":    {-60, 3, false, false, CoversNothing, false},
		"the one before":                      {-60, 0, false, false, CoversNothing, false},
		"the one after":                       {90, 120, false, false, CoversNothing, false},
		"into it from before":                 {-60, 30, false, false, CoversPart, false},
		"of this program, stopped early":      {0, 60, true, true, CoversPart, true},
		"of another, its first hour":          {0, 60, false, false, CoversPart, false},
		"of this program, stopped at once":    {0, 20, true, true, CoversPart, false},
		// Hours somebody chose and called by the program's name.
		"fifteen minutes by hand, named after it": {75, 90, false, true, CoversPart, false},
		"all but the first hour, named after it":  {60, 90, false, true, CoversPart, false},
		"most of it, named after it":              {0, 60, false, true, CoversPart, true},
	} {
		if got := Covers(c.from*m, c.to*m, 0, 90*m, c.made, c.named); got != c.want {
			t.Errorf("%s: covers %d, want %d", name, got, c.want)
		}
		if got := Keeps(c.from*m, c.to*m, 0, 90*m, c.made, c.named); got != c.keeps {
			t.Errorf("%s: keeps %v, want %v", name, got, c.keeps)
		}
	}
	// A tenth of a short one is less than five minutes.
	if got := Covers(4*m, 30*m, 0, 30*m, false, true); got != CoversPart {
		t.Errorf("four minutes of thirty missing: %d", got)
	}
	if got := Covers(3*m, 30*m, 0, 30*m, false, true); got != CoversOwn {
		t.Errorf("three minutes of thirty missing: %d", got)
	}
}
