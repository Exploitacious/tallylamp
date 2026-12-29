package store

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

// Two versions of a film that are of very different lengths have a place each: the one that was watched
// last holds the film's place, and the other one's is kept for when that version plays again.
func TestEachLengthOfAFilmKeepsItsPlace(t *testing.T) {
	s, c := open(t)
	const film, right, long = "m:copper-meridian-2024", 83 * 60.0, 116 * 60.0
	save := func(key string, pos, dur float64, more ...func(*Progress)) {
		t.Helper()
		c.t = c.t.Add(time.Minute)
		p := Progress{Key: key, Pos: pos, Dur: dur, Screen: "tv", Place: "Living room", Acted: c.t, Fresh: true}
		for _, m := range more {
			m(&p)
		}
		_, err := s.SaveProgress(ctx, "sam", p)
		ok(t, err)
	}
	apart := func() string {
		t.Helper()
		got, err := s.KeptApart(ctx, "sam", film)
		ok(t, err)
		out := ""
		for _, a := range got {
			out += fmt.Sprintf("%.0f of %.0f;", a.Pos, a.Dur/60)
		}
		return out
	}
	holds := func(pos, dur float64) {
		t.Helper()
		p, err := s.Progress(ctx, "sam", film)
		ok(t, err)
		must(t, p.Pos == pos && p.Dur == dur, "the place is %v of %v, want %v of %v", p.Pos, p.Dur, pos, dur)
	}

	save(film, 2400, right)
	must(t, apart() == "", "one version: %q", apart())
	save(film, 45, long)
	holds(45, long)
	must(t, apart() == "2400 of 83;", "kept apart %q", apart())
	save(film, 1800, long)
	save(film, 1900, long, func(p *Progress) { p.Fresh = false })
	must(t, apart() == "2400 of 83;", "kept apart %q", apart())

	// It is no former place: not offered as one, not one of the few that are kept, and not dropped with them.
	_, err := s.Before(ctx, "sam", film)
	if err == nil {
		at, _ := s.Before(ctx, "sam", film)
		must(t, at.Dur == long, "the place in the other version is offered: %+v", at)
	} else {
		must(t, errors.Is(err, ErrNotFound), "%v", err)
	}
	for i := range 8 { // from screen to screen: more former places than are kept
		save(film, float64(200+400*i), long, func(p *Progress) { p.Screen = fmt.Sprint("screen ", i) })
	}
	save(film, 2400, long, func(p *Progress) { p.Left = &Spot{Pos: 2400, Dur: long, Place: "Desk", At: c.t} })
	c.t = c.t.AddDate(0, 2, 0)
	ok(t, s.Trim(ctx))
	must(t, apart() == "2400 of 83;", "after moving about and two months: %q", apart())

	// Back in the first one, its place is the newest again, and the other one's is kept instead.
	save(film, 2410, right)
	holds(2410, right)
	must(t, apart() == "2400 of 116;", "kept apart %q", apart())

	// A write that is refused, or of a cut that is only a little longer, sets nothing apart.
	save(film, 60, long, func(p *Progress) { p.Acted = c.t.Add(-time.Hour) })
	holds(2410, right)
	save(film, 2500, right*1.02) // the same length, give or take what a transfer does
	must(t, apart() == "2400 of 116;", "kept apart %q", apart())

	// Watched to the end in one, the other is still where it was.
	save(film, long-10, long, func(p *Progress) { p.Finished = true })
	must(t, apart() == "2500 of 85;", "after the end of the other one: %q", apart())

	// Marked watched it starts over in every version, and so it does when its place is taken away.
	ok(t, s.MarkSeen(ctx, "sam", film, true, Snap{}))
	must(t, apart() == "", "marked watched: %q", apart())
	save(film, 100, right)
	save(film, 200, long)
	must(t, apart() == "100 of 83;", "kept apart %q", apart())
	ok(t, s.RemoveProgress(ctx, "sam", film))
	must(t, apart() == "", "removed: %q", apart())

	// Episodes have one place: shows are left out.
	save("s:harbor-lights-2020/1/1", 600, right)
	save("s:harbor-lights-2020/1/1", 700, long)
	got, err := s.KeptApart(ctx, "sam", "s:harbor-lights-2020/1/1")
	ok(t, err)
	must(t, len(got) == 0, "kept apart for an episode: %+v", got)
}
