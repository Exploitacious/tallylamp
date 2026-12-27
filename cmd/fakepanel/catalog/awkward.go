package catalog

import (
	"math"
	"strings"
	"time"
)

// What real providers send now and then, all of it at once: rows listed twice, names that are empty, endless
// or in every script there is, years and times nobody can mean, and guides whose programs lie over each other.
// Everything here is made up. A page that shows a house on such a provider has seen the worst.

// AwkwardNames are for channels, films, shows, programs and people alike. The empty one is among them.
var AwkwardNames = []string{
	"",
	" ",
	"A",
	strings.TrimSpace(strings.Repeat("The Longest Winding Road Through Every Village of the Upper Valley ", 6)),
	"Ohnewortzwischenraumgeschriebenerdampfschifffahrtsgesellschaftskapitänsabendfernsehfilm",
	"הסיפור על המגדלור הישן ושומר הלילה שלו",
	"حكاية البحّار الذي لم يعد إلى الميناء",
	"Последний паром на остров Туманный",
	"Το τελευταίο φως στο λιμάνι",
	"雨の港と灯台守の長い夜",
	"안개 낀 항구의 마지막 등대지기",
	"ประภาคารหลังสุดท้ายริมทะเล",
	"नदी के उस पार का दीपघर",
	"Ẓ̸̡̛͎a̷͓̓l̶̢̛̠̈g̵͇̽o̸͖͑ at the Pier",
	"🎬🎥📺🍿🎞️🌊⚓️",
	"<b>Not bold</b> & \"quoted\" 'twice' \\n %s {0} ${name}",
	"Line one\nLine two\tand a tab",
	"US | ●●● [4K] ((HDR)) || – — ... !!!",
	"0",
	"-1",
	"null",
	"العربية and English מעורבב together 12:30",
}

const awkwardEpisodes = 400

func oddName(i int) string {
	return AwkwardNames[((i%len(AwkwardNames))+len(AwkwardNames))%len(AwkwardNames)]
}

// makeAwkward turns every few rows of a catalog into what nobody expects. The rest stay, so that a house still
// has something ordinary to put beside them.
func (c *Catalog) makeAwkward() {
	n := 0
	for i, ch := range c.Channels {
		switch {
		case ch.Brand == nil || ch.Slot != nil || ch.Brand.Name == NightlyBrand:
		case i%3 == 1:
			ch.Name = oddName(n)
			n++
		case i%17 == 2:
			ch.Num = -ch.Num
		case i%17 == 3:
			ch.Num = 0
		case i%11 == 4:
			ch.NoIcon = true
		}
	}
	c.Channels = append(c.Channels, c.Channels[:min(12, len(c.Channels))]...) // the same number, name and address once more

	for i, f := range c.Films {
		if i%4 != 1 {
			continue
		}
		f.Title = oddName(i / 4)
		f.Year = []int{0, -1, 9999, 1, math.MaxInt32}[i/4%5]
		if i%8 == 1 {
			f.Plot, f.Cast, f.Director = "", nil, ""
		} else {
			f.Plot, f.Cast, f.Director = strings.Repeat(oddName(i)+" ", 30), []string{oddName(i), oddName(i + 1), oddName(i + 1), ""}, oddName(i+2)
		}
	}
	for i, m := range c.Movies {
		if m.Film.Title == "" || i%5 == 2 {
			m.Name = oddName(i)
		} else if strings.Contains(strings.Join(AwkwardNames, "\x00"), m.Film.Title) {
			m.Name = m.Film.Title
		}
		switch i % 9 {
		case 1:
			m.Added = 0
		case 2:
			m.Added = -86400
		case 3:
			m.Rating = "eleven"
		case 4:
			m.Rating = "-7.5"
		case 5:
			m.NoPoster = true
		case 6:
			m.Added = c.Now.AddDate(300, 0, 0).Unix()
		}
	}
	c.Movies = append(c.Movies, c.Movies[:min(40, len(c.Movies))]...)

	for i, sh := range c.Shows {
		switch i % 6 {
		case 0:
			sh.Seasons = []int{awkwardEpisodes}
		case 1:
			sh.Name = oddName(i)
		case 2:
			sh.Seasons, sh.Year = []int{1, 0, 0, 2}, 0
		case 3:
			sh.Plot, sh.Cast = strings.Repeat(sh.Plot+" ", 40), nil
		}
	}
	for i, s := range c.Series {
		if i%6 == 1 {
			s.Name = s.Show.Name
		}
		if i%5 == 0 {
			s.Unnumbered = true
		}
	}
	c.Series = append(c.Series, c.Series[:min(20, len(c.Series))]...)
}

// awkwardDay makes a channel's guide one that cannot be true: a program that lasts for forty hours, others that
// lie over it, that end before they begin, begin at zero, or have no name.
func (c *Catalog) awkwardDay(ch *Channel, all []Programme) []Programme {
	if ch.ID%3 != 0 {
		return all
	}
	now := c.Now
	out := append([]Programme{}, all...)
	for i := range out {
		if i%4 == ch.ID%4 {
			out[i].Title, out[i].Sub, out[i].Desc = oddName(i+ch.ID), oddName(i), strings.Repeat(oddName(i+3)+" ", 12)
		}
		if i%7 == 3 {
			out[i].Start = out[i].Start.Add(-50 * time.Minute)
		}
		if i%9 == 5 {
			out[i].Stop = out[i].Start
		}
		if i%23 == 11 {
			out[i].Start, out[i].Stop = out[i].Stop, out[i].Start
		}
	}
	out = append(out, Programme{Start: now.Add(-20 * time.Hour), Stop: now.Add(20 * time.Hour), Title: "Forty Hours of Fish"},
		Programme{Start: time.Unix(0, 0), Stop: time.Unix(0, 0), Title: "Before Everything"},
		Programme{Start: now.Add(-time.Minute), Stop: now.Add(-time.Minute).Add(time.Second), Title: "Blink"})
	if len(out) > 1 {
		out = append(out, out[0], out[1])
	}
	return out
}
