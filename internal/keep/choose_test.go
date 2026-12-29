package keep

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

func zone(t *testing.T, name string) *time.Location {
	t.Helper()
	z, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return z
}

// at reads a moment on a household's clock.
func at(t *testing.T, z *time.Location, s string) time.Time {
	t.Helper()
	when, err := time.ParseInLocation("2006-01-02 15:04", s, z)
	if err != nil {
		t.Fatal(err)
	}
	return when
}

const (
	sunday = 1 << iota
	monday
	tuesday
	wednesday
	thursday
)

// TestNights is about which evening a moment belongs to and what "about eleven" is, on both sides of the
// clock changes and in other zones than the server's.
func TestNights(t *testing.T) {
	eleven := Rule{Nights: monday, At: 23 * 60}
	midnight := Rule{Nights: monday, At: 5} // five past midnight, which is still Monday's
	for _, c := range []struct {
		zone, at string
		r        Rule
		ok       bool
	}{
		{"America/New_York", "2027-01-04 23:00", eleven, true},
		{"America/New_York", "2027-01-04 22:00", eleven, true},
		{"America/New_York", "2027-01-04 21:59", eleven, false},
		{"America/New_York", "2027-01-05 00:30", eleven, true}, // Tuesday by the calendar
		{"America/New_York", "2027-01-05 00:31", eleven, false},
		{"America/New_York", "2027-01-05 23:00", eleven, false},
		{"America/New_York", "2027-01-04 00:30", eleven, false}, // Monday by the calendar, Sunday night
		{"America/New_York", "2027-01-05 00:05", midnight, true},
		{"America/New_York", "2027-01-04 23:10", midnight, true},
		{"America/New_York", "2027-01-04 00:05", midnight, false},
		{"Europe/Berlin", "2027-01-04 23:00", eleven, true},
		{"Asia/Kolkata", "2027-01-04 23:00", eleven, true},
		// The night the clocks go forward, two o'clock does not exist, and in autumn one comes twice.
		{"America/New_York", "2027-03-14 23:00", Rule{Nights: sunday, At: 23 * 60}, true},
		{"America/New_York", "2027-03-15 23:00", eleven, true},
		{"America/New_York", "2027-03-14 03:10", Rule{Nights: 1 << 6, At: 3 * 60}, true},
		{"America/New_York", "2027-11-07 01:30", Rule{Nights: 1 << 6, At: 1 * 60}, true},
		{"America/New_York", "2027-11-07 23:00", Rule{Nights: sunday, At: 23 * 60}, true},
		{"America/New_York", "2027-11-08 23:00", eleven, true},
	} {
		z := zone(t, c.zone)
		when := at(t, z, c.at)
		if got := c.r.hour(when, z) && c.r.night(evening(when, z)); got != c.ok {
			t.Errorf("%s in %s for %q: %v", c.at, c.zone, nightsSaid(c.r.Nights), got)
		}
	}
	// Going by the clock lands on the same hour of the clock on every side of a change.
	z := zone(t, "America/New_York")
	for _, day := range []string{"2027-03-13", "2027-03-14", "2027-11-06", "2027-11-07"} {
		night := at(t, time.UTC, day+" 00:00")
		if got := moment(night, 23*60, z).In(z).Format("2006-01-02 15:04"); got != day+" 23:00" {
			t.Errorf("eleven on %s is %s", day, got)
		}
	}
	if d := moment(at(t, time.UTC, "2027-11-07 00:00"), 23*60, z).Sub(moment(at(t, time.UTC, "2027-11-06 00:00"), 23*60, z)); d != 25*time.Hour {
		t.Errorf("between the two nights in autumn are %v", d)
	}
}

func TestARuleInWords(t *testing.T) {
	r := Rule{Title: "The Daily Show", Nights: monday, At: 23 * 60, New: true, Keep: KeepLast, KeepN: 10}
	for _, c := range []struct {
		mod  func(*Rule)
		want string
	}{
		{func(*Rule) {}, "The Daily Show, Mondays around 11 PM on Comedy Central, new episodes, keeps the latest 10"},
		{func(r *Rule) { r.Span, r.Nights, r.Keep = 30*time.Minute, 0, KeepAll }, "The Daily Show, every day from 11 PM to 11:30 PM on Comedy Central, keeps all episodes"},
		{func(r *Rule) { r.Title, r.Span, r.Keep = "Comedy Central", 30*time.Minute, KeepAll }, "Mondays from 11 PM to 11:30 PM on Comedy Central, keeps all episodes"},
		{func(r *Rule) { r.Title, r.Span, r.Nights, r.Keep = "Comedy Central", 30*time.Minute, 0, KeepAll }, "Every day from 11 PM to 11:30 PM on Comedy Central, keeps all episodes"},
		{func(r *Rule) { r.Names, r.Either = []string{"Jon Stewart"}, true }, "The Daily Show, Mondays or any night with Jon Stewart, around 11 PM on Comedy Central, new episodes, keeps the latest 10"},
		{func(r *Rule) { r.Names = []string{"Jon Stewart"} }, "The Daily Show, Mondays with Jon Stewart around 11 PM on Comedy Central, new episodes, keeps the latest 10"},
		{func(r *Rule) { r.Nights, r.Names = 0, []string{"Jon Stewart", "Desi Lydic"} }, "The Daily Show, any night with Jon Stewart or Desi Lydic around 11 PM on Comedy Central, new episodes, keeps the latest 10"},
		{func(r *Rule) { r.Nights, r.Keep = monday|tuesday|wednesday|thursday, KeepAll }, "The Daily Show, Mondays to Thursdays around 11 PM on Comedy Central, new episodes, keeps all episodes"},
		{func(r *Rule) { r.Nights, r.At, r.New = 0, anytime, false }, "The Daily Show, at any time on Comedy Central, including repeats, keeps the latest 10"},
		{func(r *Rule) { r.Nights, r.At, r.Keep, r.KeepN = 1<<6|sunday, 23*60+35, KeepWatched, 3 }, "The Daily Show, Saturdays and Sundays around 11:35 PM on Comedy Central, new episodes, deletes 3 days after watching"},
		{func(r *Rule) { r.Nights, r.Must, r.Keep, r.KeepN = 0, true, KeepWatched, 0 }, "The Daily Show, every night around 11 PM on Comedy Central, new episodes, deletes after watching, records even if someone is watching"},
	} {
		x := r
		c.mod(&x)
		if got := x.Say("Comedy Central", false); got != c.want {
			t.Errorf("%s\nwant %s", got, c.want)
		}
	}
	r.At = 5
	if got := r.Say("X", true); !strings.Contains(got, "around 00:05 on X") {
		t.Error(got)
	}
}

// listing is one line of a guide in the tests: when, how long, and what is said about it.
type listing struct {
	at    string
	mins  int
	flags uint8
	code  string
	aired string
	sub   string
	desc  string
	title string
	cast  string
}

func (l listing) program(t *testing.T, z *time.Location) model.Program {
	start := at(t, z, l.at)
	if l.mins == 0 {
		l.mins = 45
	}
	if l.title == "" {
		l.title = "The Daily Show"
	}
	return model.Program{Start: start.Unix(), Stop: start.Add(time.Duration(l.mins) * time.Minute).Unix(), Title: l.title, Sub: l.sub, Desc: l.desc, Code: l.code, Aired: l.aired, Flags: l.flags, Cast: l.cast}
}

// TestChoose is the heart of it: a guide, what is known from before, and what is recorded or left out
// and why. January 4, 2027 is a Monday.
func TestChoose(t *testing.T) {
	const vague = "The news team looks at the day."
	z := zone(t, "America/New_York")
	mondays := Rule{ID: 1, Channel: "c:cc", Title: "The Daily Show", Nights: monday, At: 23 * 60, New: true}
	with := func(mod func(*Rule)) Rule { r := mondays; mod(&r); return r }
	nightly := with(func(r *Rule) { r.Nights = monday | tuesday | wednesday | thursday })
	seen := func(ls ...listing) (out []Showing) {
		for _, l := range ls {
			out = append(out, showingOf(l.program(t, z)))
		}
		return out
	}
	kept := func(l listing, state State) Rec {
		p := l.program(t, z)
		r := Rec{ID: 100 + p.Start%1000, Series: 1, Channel: "c:cc", Title: p.Title, Start: time.Unix(p.Start, 0), Stop: time.Unix(p.Stop, 0), State: state}
		r.tell(p)
		return r
	}
	for _, c := range []struct {
		name  string
		rule  Rule
		guide []listing
		seen  []Showing
		recs  []Rec
		now   string // "2027-01-04 12:00" when empty
		want  []string
		out   []string
	}{
		{name: "nothing is marked: the first one about eleven, and not the repeats", rule: mondays,
			guide: []listing{{at: "2027-01-04 23:00"}, {at: "2027-01-05 00:15"}, {at: "2027-01-05 10:00"}, {at: "2027-01-05 23:00"}},
			want:  []string{"04 23:00"}, out: []string{"05 00:15 The same episode again"}},
		{name: "a rerun right before the new one", rule: mondays,
			guide: []listing{{at: "2027-01-04 22:15"}, {at: "2027-01-04 23:00"}},
			want:  []string{"04 23:00"}, out: []string{"04 22:15 The same episode again"}},
		{name: "a rerun of Thursday right before it, known by its guest", rule: mondays, seen: seen(listing{at: "2026-12-31 23:00", sub: "Ada Park"}),
			guide: []listing{{at: "2027-01-04 22:15", sub: "Ada Park"}, {at: "2027-01-04 23:00", sub: "Sol Ibarra"}},
			want:  []string{"04 23:00"}, out: []string{"04 22:15 A repeat from December 31"}},
		{name: "it starts late", rule: mondays, guide: []listing{{at: "2027-01-04 23:40"}, {at: "2027-01-05 00:25"}}, want: []string{"04 23:40"}, out: []string{"05 00:25 The same episode again"}},
		{name: "it comes early", rule: mondays, guide: []listing{{at: "2027-01-04 22:00", mins: 60}}, want: []string{"04 22:00"}},
		{name: "another night, and another hour", rule: mondays, guide: []listing{{at: "2027-01-05 23:00"}, {at: "2027-01-04 18:00"}}},
		{name: "another show that begins the same", rule: mondays, guide: []listing{{at: "2027-01-04 23:00", title: "The Daily Show: Ears Edition"}, {at: "2027-01-04 23:45", title: "The Daily Show With Jon Stewart"}},
			want: []string{"04 23:45"}},
		{name: "marked as new later that night", rule: mondays, guide: []listing{{at: "2027-01-04 22:30"}, {at: "2027-01-04 23:15", flags: model.FlagNew}},
			want: []string{"04 23:15"}, out: []string{"04 22:30 The guide doesn't mark it as new"}},
		{name: "marked as a repeat, with its date", rule: mondays, guide: []listing{{at: "2027-01-04 23:00", flags: model.FlagRepeat, aired: "2026-12-07"}},
			out: []string{"04 23:00 A repeat from December 7"}},
		{name: "marked as a repeat, without a word more", rule: mondays, guide: []listing{{at: "2027-01-04 23:00", flags: model.FlagRepeat}}, out: []string{"04 23:00 A repeat"}},
		{name: "a week of reruns has old dates and no marks", rule: nightly,
			guide: []listing{{at: "2027-01-04 23:00", aired: "2026-12-07"}, {at: "2027-01-05 23:00", aired: "2026-12-08"}},
			out:   []string{"04 23:00 A repeat from December 7", "05 23:00 A repeat from December 8"}},
		{name: "today's date, also when the guide counts days in UTC", rule: nightly,
			guide: []listing{{at: "2027-01-04 23:00", aired: "2027-01-04"}, {at: "2027-01-05 23:00", aired: "2027-01-06"}}, want: []string{"04 23:00", "05 23:00"}},
		{name: "a date that is the show's and not the episode's", rule: nightly,
			guide: []listing{{at: "2027-01-04 23:00", aired: "1996-07-22"}, {at: "2027-01-05 23:00", aired: "1996-07-22"}}, want: []string{"04 23:00", "05 23:00"}},
		{name: "new, whatever its date", rule: mondays, guide: []listing{{at: "2027-01-04 23:00", flags: model.FlagNew, code: "S32 E1"}}, seen: seen(listing{at: "2026-12-17 23:00", code: "S31 E99"}), want: []string{"04 23:00"}},
		{name: "a rerun week without marks or dates, known by its number", rule: nightly, seen: seen(listing{at: "2026-12-07 23:00", code: "S31 E80"}, listing{at: "2026-12-08 23:00", code: "S31 E81"}),
			guide: []listing{{at: "2027-01-04 23:00", code: "S31 E80"}, {at: "2027-01-05 23:00", code: "S32 E1"}}, want: []string{"05 23:00"}, out: []string{"04 23:00 A repeat from December 7"}},
		{name: "known by its description", rule: nightly, seen: seen(listing{at: "2026-12-07 23:00", desc: "A senator visits."}, listing{at: "2026-12-08 23:00", desc: "A farmer visits."}),
			guide: []listing{{at: "2027-01-04 23:00", desc: "a senator visits"}, {at: "2027-01-05 23:00", desc: "A diver visits."}}, want: []string{"05 23:00"}, out: []string{"04 23:00 A repeat from December 7"}},
		{name: "the same description every night says nothing", rule: nightly, seen: seen(listing{at: "2026-12-30 23:00", desc: "A farmer visits."}, listing{at: "2026-12-31 23:00", desc: vague}),
			guide: []listing{{at: "2027-01-04 23:00", desc: vague}, {at: "2027-01-05 23:00", desc: vague}, {at: "2027-01-06 23:00", desc: vague}}, want: []string{"04 23:00", "05 23:00", "06 23:00"}},
		{name: "nor does one that is there for the second time in two nights", rule: nightly, seen: seen(listing{at: "2026-12-30 23:00", desc: "A farmer visits."}, listing{at: "2027-01-04 23:00", desc: vague}), now: "2027-01-05 12:00",
			guide: []listing{{at: "2027-01-05 23:00", desc: vague}}, want: []string{"05 23:00"}},
		{name: "recorded already, by whatever tells it", rule: nightly, recs: []Rec{kept(listing{at: "2026-12-07 23:00", code: "S31 E80"}, Done), kept(listing{at: "2026-12-08 23:01", sub: "Ada Park"}, Partial), kept(listing{at: "2026-12-09 23:02", aired: "2026-12-09"}, Done)},
			guide: []listing{{at: "2027-01-04 23:00", code: "S31 E80"}, {at: "2027-01-05 23:00", sub: "Ada Park"}, {at: "2027-01-06 23:00", aired: "2026-12-09"}},
			out:   []string{"04 23:00 Already recorded on December 7", "05 23:00 Already recorded on December 8", "06 23:00 Already recorded on December 9"}},
		{name: "with repeats: only what is here already is left out", rule: with(func(r *Rule) { r.New, r.Nights, r.At = false, 0, anytime }), recs: []Rec{kept(listing{at: "2026-12-07 23:00", code: "S31 E80"}, Done)},
			guide: []listing{{at: "2027-01-04 20:00", code: "S31 E80"}, {at: "2027-01-04 21:00", code: "S31 E70", flags: model.FlagRepeat}, {at: "2027-01-04 23:00", code: "S32 E1"}, {at: "2027-01-05 10:00", code: "S32 E1"}},
			want:  []string{"04 21:00", "04 23:00"}, out: []string{"04 20:00 Already recorded on December 7", "05 10:00 A repeat from January 4"}},
		{name: "two new ones in a row", rule: mondays, guide: []listing{{at: "2027-01-04 23:00", mins: 30, sub: "One"}, {at: "2027-01-04 23:30", mins: 30, sub: "Two"}}, want: []string{"04 23:00", "04 23:30"}},
		{name: "Mondays, or whenever the guide names him", rule: with(func(r *Rule) { r.Names, r.Either = []string{"John Stewart"}, true }),
			guide: []listing{{at: "2027-01-04 23:00"}, {at: "2027-01-05 23:00", desc: "Desi Lydic hosts."}, {at: "2027-01-06 23:00", cast: "Jon Stewart, Ada Park"}, {at: "2027-01-07 23:00"}},
			want:  []string{"04 23:00", "06 23:00"}},
		{name: "only when it names him", rule: with(func(r *Rule) { r.Names = []string{"Jon Stewart"} }), guide: []listing{{at: "2027-01-04 23:00", desc: vague}, {at: "2027-01-11 23:00", desc: "Jon Stewart hosts."}},
			want: []string{"11 23:00"}, out: []string{"04 23:00 The guide doesn't name Jon Stewart"}},
		{name: "taken off, and moved by the guide after that", rule: mondays, recs: []Rec{kept(listing{at: "2027-01-04 23:00"}, Skipped)}, guide: []listing{{at: "2027-01-04 23:30"}}, out: []string{"04 23:30 Removed from the schedule"}},
		{name: "a person wants the repeat", rule: mondays, recs: []Rec{func() Rec { r := kept(listing{at: "2027-01-04 23:00"}, Scheduled); r.Asked = true; return r }()},
			guide: []listing{{at: "2027-01-04 23:00", flags: model.FlagRepeat}}, want: []string{"04 23:00"}},
		{name: "it came to nothing, and is on again at night", rule: mondays, now: "2027-01-04 23:50", recs: []Rec{func() Rec {
			r := kept(listing{at: "2027-01-04 23:00"}, Missed)
			r.Note = "Mila was streaming."
			return r
		}()},
			guide: []listing{{at: "2027-01-04 23:00"}, {at: "2027-01-05 00:15"}}, want: []string{"05 00:15"}},
		{name: "or the next day, when it can be told by its number", rule: mondays, now: "2027-01-05 08:00", recs: []Rec{kept(listing{at: "2027-01-04 23:00", code: "S32 E1"}, Missed)},
			guide: []listing{{at: "2027-01-05 10:00", code: "S31 E99"}, {at: "2027-01-05 17:00", code: "S32 E1"}, {at: "2027-01-05 23:00", code: "S32 E2"}}, want: []string{"05 17:00"}},
		{name: "but not when somebody said to skip it", rule: mondays, now: "2027-01-04 23:50", recs: []Rec{func() Rec { r := kept(listing{at: "2027-01-04 23:00"}, Missed); r.Note = noteSkipped; return r }()},
			guide: []listing{{at: "2027-01-04 23:00"}, {at: "2027-01-05 00:15"}}, out: []string{"05 00:15 The same episode again"}},
		{name: "no guide at all, and the hour is near", rule: mondays, now: "2027-01-04 20:30", want: []string{"04 23:00 by the clock"}},
		{name: "no guide, but there is time", rule: mondays, now: "2027-01-04 12:00"},
		{name: "a hole in the guide at that hour", rule: mondays, now: "2027-01-04 21:00", guide: []listing{{at: "2027-01-04 21:00", mins: 60, title: "Quiz"}, {at: "2027-01-05 02:00", title: "Quiz"}}, want: []string{"04 23:00 by the clock"}},
		{name: "the guide says something else is on", rule: mondays, now: "2027-01-04 21:00", guide: []listing{{at: "2027-01-04 22:30", mins: 120, title: "A Film"}}},
		{name: "no guide, and the wish is about a person", rule: with(func(r *Rule) { r.Names = []string{"Jon Stewart"} }), now: "2027-01-04 21:00"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var ps []model.Program
			for _, l := range c.guide {
				ps = append(ps, l.program(t, z))
			}
			if c.now == "" {
				c.now = "2027-01-04 12:00"
			}
			now := at(t, z, c.now)
			c.rule.Seen = c.seen
			var want, out []string
			for _, x := range c.rule.choose(ps, c.recs, now, now, z) {
				when := time.Unix(x.p.Start, 0).In(z).Format("02 15:04")
				switch {
				case x.why != "":
					out = append(out, when+" "+x.why)
				case x.clock:
					want = append(want, when+" by the clock")
				default:
					want = append(want, when)
				}
			}
			if !slices.Equal(want, c.want) || !slices.Equal(out, c.out) {
				t.Errorf("records %q, want %q\nleaves out %q, want %q", want, c.want, out, c.out)
			}
		})
	}
}

func TestHabit(t *testing.T) {
	z := zone(t, "America/New_York")
	for name, c := range map[string]struct {
		guide []listing
		at    int
	}{
		"marked":           {[]listing{{at: "2027-01-04 20:00"}, {at: "2027-01-04 23:00", flags: model.FlagNew}, {at: "2027-01-05 20:00"}}, 23 * 60},
		"where they begin": {[]listing{{at: "2027-01-04 23:00", sub: "A"}, {at: "2027-01-05 10:00", sub: "A"}, {at: "2027-01-05 17:00", sub: "A"}, {at: "2027-01-05 23:00", sub: "B"}, {at: "2027-01-06 17:00", sub: "B"}}, 23 * 60},
		"after midnight":   {[]listing{{at: "2027-01-05 00:35"}}, 35},
	} {
		var ps []model.Program
		for _, l := range c.guide {
			ps = append(ps, l.program(t, z))
		}
		if at, ok := Habit(ps, z); !ok || at != c.at {
			t.Errorf("%s: %d", name, at)
		}
	}
	if _, ok := Habit(nil, z); ok {
		t.Error("a habit of nothing")
	}
}

// Whenever somebody asks, the answer is when new episodes are on: not when the repeat is of the one that
// was on an hour ago, which is all that is left of it.
func TestHabitAtAnyHour(t *testing.T) {
	const general = "The night's news, taken apart by people who stayed up for it."
	z := zone(t, "America/New_York")
	monday := time.Date(2027, 1, 4, 0, 0, 0, 0, z)
	about := map[string]func(day int, p *model.Program){
		"every episode named": func(day int, p *model.Program) { p.Sub = fmt.Sprint("Guest ", day) },
		"told by the text":    func(day int, p *model.Program) { p.Desc = fmt.Sprint("Tonight: guest ", day) },
		"now and then": func(day int, p *model.Program) {
			switch p.Desc = general; day % 3 {
			case 0:
				p.Desc = fmt.Sprint("Tonight: guest ", day)
			case 1:
				p.Sub = fmt.Sprint("Guest ", day)
			}
		},
		"never": func(_ int, p *model.Program) { p.Desc = general },
	}
	for name, tell := range about {
		var all []model.Program
		for day := -7; day < 21; day++ {
			first := day // from Friday to Sunday those of Monday to Wednesday again
			if d := (day + 7) % 7; d > 3 {
				first -= 4
			}
			for _, on := range [][3]int{{0, 23, 0}, {1, 0, 45}, {1, 10, 0}, {1, 17, 0}} {
				start := monday.AddDate(0, 0, day+on[0]).Add(time.Duration(on[1])*time.Hour + time.Duration(on[2])*time.Minute)
				p := model.Program{Title: "The Daily Show", Start: start.Unix(), Stop: start.Add(45 * time.Minute).Unix()}
				tell(first, &p)
				all = append(all, p)
			}
		}
		slices.SortFunc(all, func(a, b model.Program) int { return cmp.Compare(a.Start, b.Start) })
		for _, back := range []time.Duration{0, 12 * time.Hour, 26 * time.Hour} { // how much of the past the guide still has
			for _, ahead := range []time.Duration{48 * time.Hour, 7 * 24 * time.Hour} {
				for h := range 7 * 24 {
					now := monday.Add(time.Duration(h)*time.Hour + 57*time.Minute)
					var ps []model.Program
					for _, p := range all {
						if p.Stop > now.Add(-back).Unix() && p.Start < now.Add(ahead).Unix() {
							ps = append(ps, p)
						}
					}
					if at, ok := Habit(ps, z); !ok || at != 23*60 {
						t.Errorf("%s, asked on %s with %v before and %v ahead: %02d:%02d", name, now.Format("Mon 15:04"), back, ahead, at/60, at%60)
					}
				}
			}
		}
	}
}
