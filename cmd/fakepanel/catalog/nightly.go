package catalog

import (
	"fmt"
	"slices"
	"time"
)

// The nightly talk show, for recording a series against: new from Monday to Thursday at eleven at night, with a
// host who is there on Mondays and others in between, shown again the same night and twice the next day,
// and old ones over the weekend. As at many providers the guide marks nothing as new or repeated, and
// names the host only now and then.
const (
	NightlyShow  = "The Midnight Dispatch"
	NightlyBrand = "Marigold"
	NightlyHost  = "Nora Whitlock" // on Mondays
	nightlyLong  = 45 * time.Minute
)

var nightlyOthers = []string{"Sol Ibarra", "Ada Park", "Theo Brandt"}

// nightlyEpisode is the one first shown on a day.
func (c *Catalog) nightlyEpisode(day time.Time) Programme {
	n := int(day.Unix() / 86400)
	r := c.Seeded("nightly", n)
	host := NightlyHost
	if day.Weekday() != time.Monday {
		host = pick(r, nightlyOthers)
	}
	p := Programme{Title: NightlyShow, Category: "Talk", Desc: "The night's news, taken apart by people who stayed up for it."}
	switch guest := fullName(r); n % 3 {
	case 0:
		p.Desc = fmt.Sprintf("%s hosts. Guest: %s.", host, guest)
	case 1:
		p.Sub, p.Host = guest, host
	}
	return p
}

// nightly lists the show between two moments, on the clock of the house.
func (c *Catalog) nightly(from, to time.Time) []Programme {
	var out []Programme
	y, m, d := from.In(c.Zone).Date()
	for day := time.Date(y, m, d-2, 0, 0, 0, 0, time.UTC); day.Before(to.AddDate(0, 0, 1)); day = day.AddDate(0, 0, 1) {
		first := day
		switch day.Weekday() { // at weekends the ones of Monday to Wednesday again
		case time.Friday, time.Saturday, time.Sunday:
			first = day.AddDate(0, 0, -4)
		}
		at := func(hour, minute, days int) {
			p := c.nightlyEpisode(first)
			p.Start = time.Date(day.Year(), day.Month(), day.Day()+days, hour, minute, 0, 0, c.Zone)
			p.Stop = p.Start.Add(nightlyLong)
			out = append(out, p)
		}
		at(23, 0, 0)
		at(0, 45, 1)
		at(10, 0, 1)
		at(17, 0, 1)
		ears := Programme{Title: NightlyShow + ": Ears Edition", Category: "Talk", Desc: "The show without its pictures."}
		ears.Start = time.Date(day.Year(), day.Month(), day.Day(), 19, 0, 0, 0, c.Zone)
		ears.Stop = ears.Start.Add(30 * time.Minute)
		out = append(out, ears)
	}
	slices.SortFunc(out, func(a, b Programme) int { return a.Start.Compare(b.Start) })
	return out
}

// Lay puts programs over a schedule: what they cover gives way, and what is left of it is cut to fit.
func Lay(under, over []Programme) []Programme {
	const least = 5 * time.Minute
	for _, o := range over {
		var next []Programme
		for _, u := range under {
			if !u.Start.Before(o.Stop) || !o.Start.Before(u.Stop) {
				next = append(next, u)
				continue
			}
			if front := u; o.Start.Sub(u.Start) >= least {
				front.Stop = o.Start
				next = append(next, front)
			}
			if back := u; u.Stop.Sub(o.Stop) >= least {
				back.Start = o.Stop
				next = append(next, back)
			}
		}
		under = append(next, o)
	}
	slices.SortFunc(under, func(a, b Programme) int { return a.Start.Compare(b.Start) })
	return under
}
