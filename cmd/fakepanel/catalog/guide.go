package catalog

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"time"
	"unicode"
)

// Programme is one guide entry.
type Programme struct {
	Start, Stop time.Time
	Title       string
	Sub         string
	Desc        string
	Category    string
	Host        string
	Aired       string // YYYYMMDD
	Episode     string // "S2E4"
	New         bool
	Live        bool
	Repeat      bool
	Premiere    bool
}

// GuideWindow is the span a provider's guide covers around the anchor.
func (c *Catalog) GuideWindow() (from, to time.Time) {
	day := c.Now.Truncate(24 * time.Hour)
	return c.Now.Add(-24 * time.Hour).Truncate(time.Hour), day.Add(3 * 24 * time.Hour)
}

// Programmes calls fn for each of a channel's programs that overlaps the
// window. name is the channel's current row name (a rename changes the guide
// of a channel with no source, as it does at a real provider).
func (c *Catalog) Programmes(ch *Channel, name string, from, to time.Time, fn func(Programme)) {
	switch ch.Guide {
	case GuideDummy:
		c.dummyGuide(name, from, to, fn)
	case GuideReal:
		var all []Programme
		for day := from.Truncate(24 * time.Hour).Add(-24 * time.Hour); day.Before(to); day = day.Add(24 * time.Hour) {
			all = append(all, c.dayOf(ch.Brand, day)...)
		}
		if ch.Brand.Name == NightlyBrand {
			all = Lay(all, c.nightly(from, to))
		}
		if c.Awkward {
			for _, p := range c.awkwardDay(ch, all) {
				fn(p) // also what is outside of the window
			}
			return
		}
		for _, p := range all {
			if p.Stop.After(from) && p.Start.Before(to) {
				fn(p)
			}
		}
	}
}

// Listed is a channel of the second guide.
type Listed struct {
	ID, Name string
	brand    *Brand
}

// Another is what a second guide lists, which is by somebody else than the provider and has numbers and names of its own:
// every channel but event slots, loops of one show and what is for adults.
func (c *Catalog) Another() []Listed {
	var out []Listed
	had := map[string]bool{}
	for _, ch := range c.Channels {
		if ch.Slot != nil || ch.Adult || ch.Brand.Theme == ThemeShow || ch.Brand.Theme == ThemeEvent || strings.HasPrefix(ch.Name, "##") {
			continue
		}
		name := plainName(ch.Name)
		if had[name] || name == "" {
			continue
		}
		had[name] = true
		out = append(out, Listed{ID: fmt.Sprintf("meridian.%d", len(out)+1), Name: name, brand: ch.Brand})
	}
	return out
}

// AnotherDay calls fn for each of its programs on a channel in the window: the ones that are really on.
func (c *Catalog) AnotherDay(of Listed, from, to time.Time, fn func(Programme)) {
	for day := from.Truncate(24 * time.Hour); day.Before(to); day = day.Add(24 * time.Hour) {
		for _, p := range c.dayOf(of.brand, day) {
			if p.Stop.After(from) && p.Start.Before(to) {
				fn(p)
			}
		}
	}
}

// plainName is a row's name without the country before it and the size of the picture behind it.
func plainName(s string) string {
	if _, rest, ok := strings.Cut(s, " - "); ok {
		s = rest
	}
	words := strings.Fields(s)
	for len(words) > 1 && strings.Contains(" HD FHD UHD UHD+ SD 4K HEVC [BK] ◉ ᴿᴬᵂ ", " "+words[len(words)-1]+" ") {
		words = words[:len(words)-1]
	}
	for i, w := range words {
		if r := []rune(strings.ToLower(w)); len(r) > 3 { // "NVC" and "ONE" are names, and stay as they are
			r[0] = unicode.ToUpper(r[0])
			words[i] = string(r)
		}
	}
	return strings.Join(words, " ")
}

var fillers = []string{
	"Morning Zombies - Before coffee viewing on %s",
	"Mid-Morning Meetings - Pretend you are paying attention while watching %s",
	"The Afternoon Slump - Brought to you by %s",
	"Dinner Time - Something on in the background: %s",
	"Prime Time - Settle in with %s",
	"Late Night - Still up? %s is too",
}

func (c *Catalog) dummyGuide(name string, from, to time.Time, fn func(Programme)) {
	start := from.Truncate(4 * time.Hour).Add(time.Hour)
	if start.After(from) {
		start = start.Add(-4 * time.Hour)
	}
	for ; start.Before(to); start = start.Add(4 * time.Hour) {
		slot := ((start.Hour() + 3) / 4) % len(fillers)
		fn(Programme{
			Start: start, Stop: start.Add(4 * time.Hour), Title: name,
			Desc: fmt.Sprintf(fillers[slot], name),
		})
	}
}

// dayOf is a brand's schedule for one UTC day; every row of the brand shares it.
func (c *Catalog) dayOf(b *Brand, day time.Time) []Programme {
	r := c.Seeded("day", b.LogoID, int(day.Unix()/86400))
	var out []Programme
	t := day
	end := day.Add(24 * time.Hour)
	for t.Before(end) {
		p := c.programFor(r, b, t)
		mins := p.minutes(r, b.Theme)
		p.Start = t
		p.Stop = t.Add(time.Duration(mins) * time.Minute)
		if p.Stop.After(end) {
			p.Stop = end
		}
		out = append(out, p)
		t = p.Stop
	}
	return out
}

func (p *Programme) minutes(r *rand.Rand, theme Theme) int {
	switch theme {
	case ThemeFilm:
		return pick(r, []int{90, 105, 120, 135})
	case ThemeSport:
		return pick(r, []int{60, 120, 150, 180})
	case ThemeKids:
		return pick(r, []int{15, 30, 30})
	case ThemeNews:
		return pick(r, []int{30, 60, 60, 90})
	}
	return pick(r, []int{30, 30, 60, 60, 60, 90})
}

var newsShows = [][]string{
	{"Overnight Desk", "World at Night"},
	{"Daybreak Report", "The Morning Brief", "Rise and Report"},
	{"Midday Dispatch", "The Noon Ledger", "Markets Open"},
	{"Afternoon Edition", "Closing Bell Report"},
	{"Evening Desk", "The Six", "Tonight in Focus"},
	{"Late Report", "Night Signal"},
}

var newsDesc = []string{
	"The stories that matter, with reporters across the region.",
	"Live coverage, weather and traffic, with a look at what is ahead.",
	"Analysis of the day's events and the people behind them.",
	"Business, markets and the economy in plain words.",
}

var docShows = []string{
	"Rivers of the North", "The Deep Field", "Lost Cities of the Delta", "Engines That Built the World",
	"Beneath the Ice", "The Salt Roads", "Secrets of the Old Map", "Wild Coast", "Night Skies",
	"The Forger's Trail", "How It Holds Together", "Kitchens of the Harbor",
}

var kidsShows = []string{
	"Pip and the Paper Boat", "Acorn Squad", "Moonbeam Bakery", "The Tumble Twins", "Captain Kettle",
	"Zigzag Zoo", "Puddle Detectives", "Little Orbit", "Sproutling Garden", "The Kazoo Club",
}

var musicShows = []string{
	"The Countdown", "Acoustic Hour", "Front Porch Sessions", "Night Jazz Live", "Wake Up Hits",
	"Deep Cuts", "Concert Replay", "Requests",
}

func (c *Catalog) programFor(r *rand.Rand, b *Brand, at time.Time) Programme {
	var p Programme
	switch b.Theme {
	case ThemeNews:
		list := newsShows[(at.Hour()/4)%len(newsShows)]
		p.Title, p.Desc, p.Category = pick(r, list), pick(r, newsDesc), "News"
		p.Live = chance(r, 0.5)
	case ThemeSport:
		league := pick(r, []string{"hba", "nhx", "gfa", "mbx", "apl"})
		teams := Teams(league)
		a := r.IntN(len(teams))
		away, home := titleCase(teams[a]), titleCase(teams[(a+1+r.IntN(len(teams)-1))%len(teams)])
		if chance(r, 0.3) {
			p.Title, p.Desc = pick(r, []string{"Sports Desk", "Matchday Review", "The Locker Room", "Top Ten Plays"}), "Highlights and talk from across the leagues."
		} else {
			p.Title = fmt.Sprintf("%s at %s - %s", away, home, strings.ToUpper(league))
			p.Desc = fmt.Sprintf("%s visit %s.", away, home)
			p.Live = chance(r, 0.5)
		}
		p.Category = "Sports"
	case ThemeFilm:
		f := c.Films[r.IntN(len(c.Films))]
		p.Title, p.Desc, p.Category = f.Title, f.Plot, "Movie"
		if f.Year > 0 {
			p.Sub = fmt.Sprintf("%d", f.Year)
		}
		p.Premiere = chance(r, 0.05)
	case ThemeDocs:
		p.Title, p.Category = pick(r, docShows), "Documentary"
		p.Desc = "A closer look at " + strings.ToLower(pick(r, []string{"the places", "the people", "the machines", "the animals"})) + " behind the story."
		p.Sub = pick(r, episodeNames)
	case ThemeKids:
		p.Title, p.Desc, p.Category = pick(r, kidsShows), "A new little adventure.", "Kids"
		p.Sub = pick(r, episodeNames)
	case ThemeMusic:
		p.Title, p.Desc, p.Category = pick(r, musicShows), "Music, and the stories behind it.", "Music"
	case ThemeShow:
		sh := b.Show
		p.Title, p.Desc, p.Category = sh.Name, sh.Plot, "Series"
		p.Sub = pick(r, episodeNames)
		p.Repeat = true
	default:
		sh := c.Shows[r.IntN(min(len(c.Shows), 400))]
		season, ep := 1+r.IntN(max(len(sh.Seasons), 1)), 1+r.IntN(10)
		p.Title, p.Desc, p.Category = sh.Name, sh.Plot, "Series"
		p.Sub, p.Episode = pick(r, episodeNames), fmt.Sprintf("S%dE%d", season, ep)
		p.New = chance(r, 0.15)
		p.Repeat = !p.New && chance(r, 0.3)
	}
	return p
}

func titleCase(s string) string {
	words := strings.Fields(strings.ToLower(s))
	for i, w := range words {
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}
