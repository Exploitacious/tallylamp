package curate

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// moment is a clock time found in a name, with its date when one is written.
type moment struct {
	from, to   int // where it stands in the name
	year       int // 0 when not written
	month, day int // 0 when there is no date
	a, b       int // a slash date as written, when its order is open
	hour, min  int
	zone       string // "ET"; empty when not written
}

func (m moment) dated() bool { return m.month != 0 || m.a != 0 }

const monthPat = `(JAN|FEB|MAR|APR|MAY|JUN|JUL|AUG|SEP|OCT|NOV|DEC)[A-Z]*\.?`

var (
	momentRE = regexp.MustCompile(`(?i)` +
		`(?:(?:\b` + monthPat + `\s+(\d{1,2})(?:ST|ND|RD|TH)?(?:,?\s+(20\d\d))?` +
		`|\b(\d{1,2})(?:ST|ND|RD|TH)?\s+` + monthPat + `(?:,?\s+(20\d\d))?` +
		`|\b(20\d\d)-(\d\d)-(\d\d)` +
		`|\b(\d{1,2})[/.](\d{1,2})(?:[/.](20\d\d|\d\d))?)` +
		`\s*[-–—,@|]?\s*(?:AT\s+)?)?` +
		`\b(?:(\d{1,2}):(\d\d)(?::\d\d)?\s*([AP]M)?|(\d{1,2})\.(\d\d)\s*([AP]M)|(\d{1,2})\s*([AP]M))\b` +
		`(?:\s*\(?(ET|EST|EDT|CT|CST|CDT|MT|MST|MDT|PT|PST|PDT|UK|GMT|UTC|BST|IST|CET|CEST|AEST|AEDT)\b\)?)?`)
	bareDateRE = regexp.MustCompile(`(?i)^(?:` + monthPat + `\s+\d{1,2}(?:ST|ND|RD|TH)?(?:,?\s+20\d\d)?|\d{1,2}\s+` + monthPat + `|\d{1,2}/\d{1,2}(?:/\d{2,4})?)$`)
)

func month(s string) int {
	return strings.Index("JANFEBMARAPRMAYJUNJULAUGSEPOCTNOVDEC", strings.ToUpper(s[:3]))/3 + 1
}

// moments finds the clock times in a name and returns what is left without them.
func moments(s string) (rest string, out []moment) {
	for _, x := range momentRE.FindAllStringSubmatchIndex(s, 4) {
		g := func(i int) string {
			if x[2*i] < 0 {
				return ""
			}
			return s[x[2*i]:x[2*i+1]]
		}
		n := func(i int) int { v, _ := strconv.Atoi(g(i)); return v }
		m := moment{from: x[0], to: x[1], zone: strings.ToUpper(g(21))}
		switch {
		case g(1) != "":
			m.month, m.day, m.year = month(g(1)), n(2), n(3)
		case g(5) != "":
			m.month, m.day, m.year = month(g(5)), n(4), n(6)
		case g(7) != "":
			m.year, m.month, m.day = n(7), n(8), n(9)
		case g(10) != "":
			m.a, m.b, m.year = n(10), n(11), n(12)
			if m.year > 0 && m.year < 100 {
				m.year += 2000
			}
		}
		half := ""
		switch {
		case g(13) != "":
			m.hour, m.min, half = n(13), n(14), g(15)
		case g(16) != "":
			m.hour, m.min, half = n(16), n(17), g(18)
		default:
			m.hour, half = n(19), g(20)
		}
		if half != "" {
			if m.hour < 1 || m.hour > 12 {
				continue
			}
			m.hour %= 12
			if half[0]|0x20 == 'p' {
				m.hour += 12
			}
		}
		if m.hour > 23 || m.min > 59 {
			continue
		}
		// A lone "12:30" in the middle of a name is not a start time.
		if half == "" && m.zone == "" && !m.dated() && strings.TrimSpace(s[:m.from]) != "" && strings.TrimSpace(s[m.to:]) != "" {
			continue
		}
		out = append(out, m)
	}
	if len(out) == 0 {
		return s, nil
	}
	var b strings.Builder
	at := 0
	for _, m := range out {
		b.WriteString(s[at:m.from])
		b.WriteByte(' ')
		at = m.to
	}
	b.WriteString(s[at:])
	return strings.Join(strings.Fields(b.String()), " "), out
}

// clock turns written times into instants.
type clock struct {
	zones    map[string]*time.Location
	now      time.Time
	home     *time.Location // for times without a zone
	dayFirst bool           // 12/11 is 12 November: what this provider means
}

// start reads the moments of one name. A name often states the same instant
// twice ("7:00 PM ET / DEC 23 – 12:00 AM UK"); the first one with a date wins and
// the other settles a slash date. ok is false when no date is written.
func (c clock) start(ms []moment) (t time.Time, ok bool) {
	for i, m := range ms {
		if !m.dated() {
			continue
		}
		if m.a == 0 {
			t, ok = c.at(m, m.month, m.day)
			return t, ok
		}
		day, dayOK := c.at(m, m.b, m.a)
		mon, monOK := c.at(m, m.a, m.b)
		for _, o := range ms[i+1:] {
			if o.a == 0 {
				continue
			}
			od, odOK := c.at(o, o.b, o.a)
			om, omOK := c.at(o, o.a, o.b)
			dayOK = dayOK && odOK && od.Equal(day)
			monOK = monOK && omOK && om.Equal(mon)
			break
		}
		switch {
		case dayOK && monOK:
			if c.dayFirst || m.a == m.b {
				return day, true
			}
			return mon, true
		case dayOK:
			return day, true
		case monOK:
			return mon, true
		}
	}
	return time.Time{}, false
}

// slashOrder says how a name's slash dates must be read: +1 day first, -1 month
// first, 0 either way.
func (c clock) slashOrder(ms []moment) int {
	for i, m := range ms {
		if m.a == 0 || m.a == m.b {
			continue
		}
		c.dayFirst = true
		day, _ := c.start(ms[i:])
		c.dayFirst = false
		mon, _ := c.start(ms[i:])
		if !day.Equal(mon) {
			return 0
		}
		if y, ok := c.at(m, m.b, m.a); ok && y.Equal(day) {
			return 1
		}
		return -1
	}
	return 0
}

func (c clock) zone(m moment) *time.Location {
	if z := c.zones[m.zone]; z != nil {
		return z
	}
	return c.home
}

// at places a moment on a date. Without a year it takes the one that brings the
// date closest to now, so DEC 31 read in January is last week.
func (c clock) at(m moment, month, day int) (time.Time, bool) {
	if month < 1 || month > 12 || day < 1 || day > 31 {
		return time.Time{}, false
	}
	z := c.zone(m)
	make := func(y int) (time.Time, bool) {
		t := time.Date(y, time.Month(month), day, m.hour, m.min, 0, 0, z)
		return t.UTC(), t.Day() == day
	}
	if m.year != 0 {
		return make(m.year)
	}
	var best time.Time
	found := false
	for y := c.now.Year() - 1; y <= c.now.Year()+1; y++ {
		t, ok := make(y)
		if ok && (!found || t.Sub(c.now).Abs() < best.Sub(c.now).Abs()) {
			best, found = t, true
		}
	}
	return best, found
}

// onDay places a time without a date on the given day, as counted in its own zone.
func (c clock) onDay(m moment, day time.Time) time.Time {
	y, mo, d := day.In(c.zone(m)).Date()
	return time.Date(y, mo, d, m.hour, m.min, 0, 0, c.zone(m)).UTC()
}
