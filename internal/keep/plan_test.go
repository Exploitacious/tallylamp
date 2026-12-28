package keep

import (
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

func clock(h, m int) time.Time { return time.Date(2026, 1, 2, h, m, 0, 0, time.UTC) }

func TestPlan(t *testing.T) {
	rec := func(id int64, ch string, from, to time.Time, pad int, mod ...func(*Rec)) Rec {
		r := Rec{ID: id, Channel: ch, Title: ch, Start: from, Stop: to, PadStart: time.Duration(pad) * time.Minute,
			PadStop: time.Duration(pad) * time.Minute, State: Scheduled, Created: clock(1, int(id))}
		for _, m := range mod {
			m(&r)
		}
		return r
	}
	must := func(r *Rec) { r.Must = true }
	running := func(r *Rec) { r.State = Recording }
	for name, c := range map[string]struct {
		recs     []Rec
		slots    map[int64][2]time.Time
		clash    map[int64]int64
		archived map[int64]bool
	}{
		"padding": {[]Rec{rec(1, "a", clock(19, 0), clock(20, 0), 5)},
			map[int64][2]time.Time{1: {clock(18, 55), clock(20, 5)}}, nil, nil},
		"back to back: padding gives way": {[]Rec{rec(1, "a", clock(19, 0), clock(20, 0), 5), rec(2, "b", clock(20, 0), clock(21, 0), 5)},
			map[int64][2]time.Time{1: {clock(18, 55), clock(20, 0)}, 2: {clock(20, 0), clock(21, 5)}}, nil, nil},
		"a gap smaller than the padding": {[]Rec{rec(1, "a", clock(19, 0), clock(20, 0), 10), rec(2, "b", clock(20, 12), clock(21, 0), 10)},
			map[int64][2]time.Time{1: {clock(18, 50), clock(20, 2)}, 2: {clock(20, 2), clock(21, 10)}}, nil, nil},
		"the same channel shares": {[]Rec{rec(1, "a", clock(19, 0), clock(20, 0), 5), rec(2, "a", clock(19, 30), clock(21, 0), 5)},
			map[int64][2]time.Time{1: {clock(18, 55), clock(20, 5)}, 2: {clock(19, 25), clock(21, 5)}}, nil, nil},
		"a real overlap: first come": {[]Rec{rec(1, "a", clock(19, 0), clock(20, 0), 0), rec(2, "b", clock(19, 30), clock(21, 0), 0)},
			nil, map[int64]int64{2: 1}, nil},
		"must-have comes first": {[]Rec{rec(1, "a", clock(19, 0), clock(20, 0), 0), rec(2, "b", clock(19, 30), clock(21, 0), 0, must)},
			nil, map[int64]int64{1: 2}, nil},
		"what runs comes before what does not": {[]Rec{rec(1, "a", clock(19, 0), clock(20, 0), 0), rec(2, "b", clock(18, 30), clock(21, 0), 0, running)},
			nil, map[int64]int64{1: 2}, nil},
		"from the archive needs no slot": {[]Rec{rec(1, "a", clock(19, 0), clock(20, 0), 0, func(r *Rec) { r.State, r.Archive = Waiting, true }), rec(2, "b", clock(19, 0), clock(20, 0), 0)},
			map[int64][2]time.Time{2: {clock(19, 0), clock(20, 0)}}, map[int64]int64{}, nil},
		"one that the archive has gives way, asked for first or not": {[]Rec{rec(1, "a", clock(19, 0), clock(20, 0), 5), rec(2, "b", clock(19, 30), clock(21, 0), 5)},
			map[int64][2]time.Time{1: {clock(18, 55), clock(20, 5)}, 2: {clock(19, 25), clock(21, 5)}}, map[int64]int64{1: 2}, map[int64]bool{1: true}},
		"and takes no time from a third": {[]Rec{rec(1, "a", clock(19, 0), clock(20, 0), 5), rec(2, "b", clock(19, 30), clock(21, 0), 5), rec(3, "c", clock(18, 0), clock(19, 10), 5)},
			map[int64][2]time.Time{3: {clock(17, 55), clock(19, 15)}, 2: {clock(19, 25), clock(21, 5)}}, map[int64]int64{1: 2}, map[int64]bool{1: true}},
	} {
		got := plan(c.recs, c.archived)
		for id, want := range c.slots {
			if s := got[id]; !s.from.Equal(want[0]) || !s.to.Equal(want[1]) {
				t.Errorf("%s: %d runs %v to %v, want %v", name, id, s.from, s.to, want)
			}
		}
		if c.clash == nil {
			continue
		}
		for id, s := range got {
			if (s.clash == nil) != (c.clash[id] == 0) || (s.clash != nil && s.clash.ID != c.clash[id]) {
				t.Errorf("%s: %d clashes with %+v, want %d", name, id, s.clash, c.clash[id])
			}
		}
	}
}

func TestJudge(t *testing.T) {
	r := Rec{Start: clock(19, 0), Stop: clock(20, 0)}
	k := func(times ...int) (out Kept) { // minutes after 19:00, in pairs
		for i := 0; i < len(times); i += 2 {
			out.Stretches = append(out.Stretches, model.Stretch{From: clock(19, 0).Add(time.Duration(times[i]) * time.Minute), To: clock(19, 0).Add(time.Duration(times[i+1]) * time.Minute)})
		}
		return out
	}
	for name, c := range map[string]struct {
		kept  Kept
		why   string
		state State
		note  string
	}{
		"all of it, and the padding":    {k(-5, 65), "", Done, ""},
		"two halves":                    {k(30, 60, -5, 30), "", Done, ""},
		"overlapping stretches":         {k(-5, 40, 20, 65), "", Done, ""},
		"nothing":                       {k(), "", Missed, "No video was received."},
		"nothing, and why":              {k(), "Skipped.", Missed, "Skipped."},
		"only padding":                  {k(-5, 0), "", Missed, "No video was received."},
		"late":                          {k(12, 65), "Mila was streaming.", Partial, "Starts 12 minutes late. Mila was streaming."},
		"early":                         {k(-5, 20), "Stopped at 7:20 AM.", Partial, "Ends 40 minutes early. Stopped at 7:20 AM."},
		"a hole":                        {k(-5, 10, 13, 65), "", Partial, "Misses 3 minutes after 10 minutes."},
		"late, with a hole, and early":  {k(5, 10, 12, 50), "", Partial, "Starts 5 minutes late. Misses 2 minutes after 10 minutes. Ends 10 minutes early."},
		"a reconnect is nobody's loss":  {Kept{Stretches: []model.Stretch{{From: clock(18, 55), To: clock(19, 10)}, {From: clock(19, 10).Add(20 * time.Second), To: clock(20, 5)}}}, "", Done, ""},
		"a stretch of something before": {k(-60, -30), "", Missed, "No video was received."},
	} {
		if s, n := judge(r, c.kept, c.why); s != c.state || n != c.note {
			t.Errorf("%s: %s %q, want %s %q", name, s, n, c.state, c.note)
		}
	}
	for name, c := range map[string]struct {
		kept     Kept
		from, to int
		some     bool
	}{
		"nothing yet":   {k(), 0, 60, true},
		"the rest":      {k(0, 20), 20, 60, true},
		"the beginning": {k(10, 60), 0, 10, true},
		"a hole first":  {k(0, 10, 20, 30), 10, 20, true},
		"nothing left":  {k(-5, 30, 30, 61), 0, 0, false},
	} {
		from, to, some := missing(r, c.kept)
		if some != c.some || (some && (!from.Equal(clock(19, c.from)) || !to.Equal(r.Start.Add(time.Duration(c.to)*time.Minute)))) {
			t.Errorf("%s: %v to %v %v", name, from, to, some)
		}
	}
}

// A stretch of a channel that was booked by hand takes nothing from the whole program around it, nor the other way: one
// connection brings both, whichever was asked for first, and whatever the padding.
func TestPlanAPartBesideTheWhole(t *testing.T) {
	part := Rec{ID: 1, Channel: "a", Start: clock(20, 45), Stop: clock(21, 0), PadStart: time.Minute, PadStop: time.Minute, State: Scheduled, Created: clock(1, 1)}
	whole := Rec{ID: 2, Channel: "a", Start: clock(19, 30), Stop: clock(21, 0), PadStart: 2 * time.Minute, PadStop: 5 * time.Minute, State: Scheduled, Created: clock(1, 2)}
	other := Rec{ID: 3, Channel: "b", Start: clock(21, 0), Stop: clock(22, 0), PadStart: 5 * time.Minute, State: Scheduled, Created: clock(1, 3)}
	for name, recs := range map[string][]Rec{
		"the part first":   {part, whole, other},
		"the part running": {func() Rec { r := part; r.State = Recording; return r }(), whole, other},
		"the whole must":   {part, func() Rec { r := whole; r.Must = true; return r }(), other},
	} {
		got := plan(recs, nil)
		for id, want := range map[int64][2]time.Time{1: {clock(20, 44), clock(21, 0)}, 2: {clock(19, 28), clock(21, 0)}, 3: {clock(21, 0), clock(22, 0)}} {
			if s := got[id]; s.clash != nil || s.later || !s.from.Equal(want[0]) || !s.to.Equal(want[1]) {
				t.Errorf("%s: %d runs %v to %v (%+v), want %v", name, id, s.from, s.to, s.clash, want)
			}
		}
	}
}
