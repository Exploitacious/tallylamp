package keep

import (
	"cmp"
	"fmt"
	"math/bits"
	"slices"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// Rule is a standing wish: a show on a channel, on some nights, about some hour.
type Rule struct {
	ID      int64
	Channel string
	Title   string
	Nights  uint8         // a bit for each day of the week, Sunday first; 0 is every night
	At      int           // minutes after midnight, in the household's time; anytime for no matter when
	New     bool          // no repeats
	Span    time.Duration // not 0: by the clock, from At on for this long, whatever the guide has there
	Names   []string
	Either  bool // the nights or the names; otherwise both have to be right

	PadStart time.Duration
	PadStop  time.Duration
	Must     bool
	Profile  string
	Created  time.Time

	Keep  Keeping
	KeepN int // how many, or how many days

	Length time.Duration // how long it was last time
	Seen   []Showing     // what the guide has said about it, oldest first
}

// Keeping is how long the episodes of a series stay.
type Keeping string

const (
	KeepAll     Keeping = ""        // until somebody deletes them
	KeepLast    Keeping = "last"    // the newest KeepN
	KeepWatched Keeping = "watched" // KeepN days after everybody who follows it has seen one
)

const (
	anytime = -1 // Rule.At of a show that may come at any hour

	// A day of television ends at five in the morning: half past midnight on Tuesday is
	// still Monday night.
	nightEnds = 5
	// "About 11" is from an hour before to an hour and a half after. Shows start late more
	// often than early.
	early = time.Hour
	late  = 90 * time.Minute
	// onTime is how much before its hour a show may begin and still be called on time.
	onTime = 15 * time.Minute
	// From this hour on programs run over, because what came before them did.
	lateNight = 22 * 60
	latePad   = 10 * time.Minute
	fullDay   = 24 * 60
)

// evening is the day a moment of television belongs to, as midnight UTC of its date.
func evening(t time.Time, z *time.Location) time.Time {
	l := t.In(z)
	y, m, d := l.Date()
	if l.Hour() < nightEnds {
		d--
	}
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// minute is a moment as minutes into its evening, 1470 for half past midnight.
func minute(t time.Time, z *time.Location) int { l := t.In(z); return late5(l.Hour()*60 + l.Minute()) }

func late5(min int) int {
	if min < nightEnds*60 {
		return min + fullDay
	}
	return min
}

// moment is an hour of an evening on the clock, on whichever side of a clock change.
func moment(night time.Time, min int, z *time.Location) time.Time {
	y, m, d := night.Date()
	return time.Date(y, m, d, 0, late5(min), 0, 0, z)
}

// hour reports whether something that starts then starts about when the rule says.
func (r *Rule) hour(t time.Time, z *time.Location) bool {
	if r.At == anytime {
		return true
	}
	off := time.Duration(minute(t, z)-late5(r.At)) * time.Minute
	return off >= -early && off <= late
}

func (r *Rule) night(day time.Time) bool { return r.Nights == 0 || r.Nights&(1<<day.Weekday()) != 0 }

// asks reports whether a program at the right hour is one this rule is about, going by the night
// and by whom the guide names. unnamed: only the name is missing.
func (r *Rule) asks(p model.Program, day time.Time) (yes, unnamed bool) {
	night := r.night(day)
	if len(r.Names) == 0 {
		return night, false
	}
	named := names(p, r.Names)
	if r.Either && r.Nights != 0 {
		return night || named, false
	}
	return night && named, night && !named
}

// lateStop is how long to go on after the end of something that starts at this hour.
func lateStop(start time.Time, z *time.Location, pad time.Duration) time.Duration {
	if minute(start, z) >= lateNight {
		return max(pad, latePad)
	}
	return pad
}

// ---- a rule in words ----

var dayNames = [7]string{"Sundays", "Mondays", "Tuesdays", "Wednesdays", "Thursdays", "Fridays", "Saturdays"}

// nightsSaid is "Mondays", "Mondays and Wednesdays", "Mondays to Thursdays".
func nightsSaid(n uint8) string {
	switch bits.OnesCount8(n) {
	case 0, 7:
		return ""
	case 1:
		return dayNames[bits.TrailingZeros8(n)]
	}
	var days []int
	for i := range 7 { // a week that is read from Monday to Sunday
		if d := (i + 1) % 7; n&(1<<d) != 0 {
			days = append(days, i)
		}
	}
	name := func(i int) string { return dayNames[(i+1)%7] }
	if last := len(days) - 1; last >= 2 && days[last]-days[0] == last {
		return name(days[0]) + " to " + name(days[last])
	}
	var out []string
	for _, i := range days {
		out = append(out, name(i))
	}
	return listed(out, "and")
}

func listed(of []string, last string) string {
	n := len(of)
	if n < 2 {
		return strings.Join(of, "")
	}
	return strings.Join(of[:n-1], ", ") + " " + last + " " + of[n-1]
}

// oclock is "11 PM", "11:35 PM" or "23:00".
func oclock(t time.Time, h24 bool) string {
	switch {
	case h24:
		return t.Format("15:04")
	case t.Minute() == 0:
		return t.Format("3 PM")
	}
	return t.Format("3:04 PM")
}

// Say is the whole rule in one sentence without its period: "The Daily Show, Mondays about 11 PM on
// Comedy Central, new episodes, keeps the last 10".
func (r *Rule) Say(channel string, h24 bool) string {
	if r.Span > 0 {
		from := time.Date(2000, 1, 1, 0, r.At, 0, 0, time.UTC)
		when := cmp.Or(nightsSaid(r.Nights), "every day") + " from " + oclock(from, h24) + " to " + oclock(from.Add(r.Span), h24) + " on " + channel
		if r.Title == channel { // called after its channel: once is enough
			return r.kept(strings.ToUpper(when[:1]) + when[1:])
		}
		return r.kept(r.Title + ", " + when)
	}
	who := listed(r.Names, "or")
	when := nightsSaid(r.Nights)
	switch {
	case who == "":
	case when == "":
		when = "any night with " + who
	case r.Either:
		when += " or any night with " + who + ","
	default:
		when += " with " + who
	}
	if r.At != anytime {
		if when == "" {
			when = "every night"
		}
		when += " around " + oclock(time.Date(2000, 1, 1, 0, r.At, 0, 0, time.UTC), h24)
	} else if when == "" {
		when = "at any time"
	}
	s := r.Title + ", " + strings.TrimSuffix(when, ",") + " on " + channel
	if r.New {
		s += ", new episodes"
	} else {
		s += ", including repeats"
	}
	return r.kept(s)
}

// kept ends the sentence with how long the episodes stay, and with who gives way.
func (r *Rule) kept(s string) string {
	switch {
	case r.Keep == KeepLast && r.KeepN == 1:
		s += ", keeps only the latest episode"
	case r.Keep == KeepLast:
		s += fmt.Sprintf(", keeps the latest %d", r.KeepN)
	case r.Keep == KeepWatched && r.KeepN == 0:
		s += ", deletes after watching"
	case r.Keep == KeepWatched:
		s += ", deletes " + many(r.KeepN, "day") + " after watching"
	default:
		s += ", keeps all episodes"
	}
	if r.Must {
		s += ", records even if someone is watching"
	}
	return s
}

func many(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}

// dated is a day in the middle of a sentence: "December 7", with its year when that is another one.
func dated(day, now time.Time) string {
	if day.Year() != now.Year() && now.Sub(day).Abs() > 90*24*time.Hour {
		return day.Format("January 2, 2006")
	}
	return day.Format("January 2")
}

// Habit is about when a show has its new episodes, going by a few days of listings: when the guide marks
// them, else at the hour where episodes are on for the first time, else in the evening. In minutes after
// midnight, for a person to look at.
//
// A guide that does not tell one episode from another says nothing about which is the first, and at the
// beginning of the listings it is often not there any more: late at night only the repeats are left. So
// what is on a day into them counts before that.
func Habit(ps []model.Program, z *time.Location) (at int, ok bool) {
	type hour struct{ at, marked, sure, first, evening, times int }
	m := (&Rule{}).remember(nil, ps, z)
	var hours []hour
	for i, p := range ps {
		min := minute(time.Unix(p.Start, 0), z)
		k := slices.IndexFunc(hours, func(h hour) bool { return h.at == min })
		if k < 0 {
			k = len(hours)
			hours = append(hours, hour{at: min})
		}
		h := &hours[k]
		h.times++
		if p.Flags&marksNew != 0 {
			h.marked++
		}
		if m.tells(showingOf(p)) && !slices.ContainsFunc(ps[:i], func(o model.Program) bool { same, _ := m.alike(showingOf(o), showingOf(p)); return same }) {
			h.first++
			if p.Start-ps[0].Start >= 23*60*60 {
				h.sure++
			}
		}
		if min >= 19*60 && min < fullDay {
			h.evening = 1
		}
	}
	if len(hours) == 0 {
		return 0, false
	}
	best := slices.MaxFunc(hours, func(a, b hour) int {
		return cmp.Or(a.marked-b.marked, a.sure-b.sure, a.first-b.first, a.evening-b.evening, a.times-b.times, b.at-a.at)
	})
	return best.at % fullDay, true
}
