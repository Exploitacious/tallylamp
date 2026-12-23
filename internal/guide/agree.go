package guide

import (
	"slices"
	"strings"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// Agreement is how far two channels' listings say the same about the same hours.
type Agreement struct {
	Programs int   // of the first that the second covers too
	Seconds  int64 // their length
	Same     int64 // of that, where the titles agree
	Exact    int64 // and of that, where the descriptions do too: the same episode
}

// Ratio is the share of the compared time with the same titles.
func (a Agreement) Ratio() float64 {
	if a.Seconds == 0 {
		return 0
	}
	return float64(a.Same) / float64(a.Seconds)
}

// ExactRatio is the share with the same episodes.
func (a Agreement) ExactRatio() float64 {
	if a.Seconds == 0 {
		return 0
	}
	return float64(a.Exact) / float64(a.Seconds)
}

// Comparer compares listings. It remembers how titles read, because the same few
// thousand are compared again and again. Not for concurrent use.
type Comparer struct {
	words map[string][]string
}

// NewComparer returns an empty one.
func NewComparer() *Comparer { return &Comparer{words: map[string][]string{}} }

// Titles that every channel uses say nothing about which one it is.
var common = map[string]bool{
	"paid programming": true, "paid program": true, "paid programme": true, "infomercial": true, "teleshopping": true, "local programming": true,
	"news": true, "local news": true, "programming": true, "movie": true, "film": true, "special": true,
}

// Compare holds channel aID of a against bID of b, with shift seconds added to the
// times of b.
func (c *Comparer) Compare(a *Guide, aID string, b *Guide, bID string, shift int64) Agreement {
	var out Agreement
	pa, pb := a.progs(aID), b.progs(bID)
	if len(pa) == 0 || len(pb) == 0 {
		return out
	}
	for i := range pa {
		p := &pa[i]
		length := p.stop - p.start
		if length < 5*60 || common[strings.Join(c.of(p.title), " ")] {
			continue
		}
		mid := p.start + length/2 - shift
		k := from(pb, mid)
		if k >= len(pb) || pb[k].start > mid {
			continue
		}
		q := &pb[k]
		out.Programs++
		out.Seconds += length
		if c.alike(p, q) {
			out.Same += length
			if sameText(p.desc, q.desc) {
				out.Exact += length
			}
		}
	}
	return out
}

func (c *Comparer) of(title string) []string {
	w, ok := c.words[title]
	if !ok {
		w = strings.Fields(text.Fold(title))
		c.words[title] = w
	}
	return w
}

// alike reports whether two titles name one program: "First Coast News" and "First
// Coast News at 11".
func (c *Comparer) alike(p, q *prog) bool {
	a, b := c.of(p.title), c.of(q.title)
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	if slices.Equal(a, b) || strings.Join(a, "") == strings.Join(b, "") {
		return true
	}
	if len(a) > len(b) {
		a, b = b, a
	}
	shared, letters := 0, 0
	for _, w := range a {
		if slices.Contains(b, w) {
			shared++
			letters += len(w)
		}
	}
	if shared == len(a) && letters >= 5 || shared >= 2 && shared*5 >= len(a)*3 && letters >= 8 {
		return true
	}
	// "Dallas Mavericks at Golden State Warriors" is what "NBA Basketball" says further down.
	return (q.flags|p.flags)&model.FlagSport != 0 && (c.told(c.of(p.title), q.desc) || c.told(c.of(q.title), p.desc))
}

func (c *Comparer) told(title []string, desc string) bool {
	if len(title) < 3 || desc == "" {
		return false
	}
	words, n, hit := strings.Fields(text.Fold(desc)), 0, 0
	for _, w := range title {
		if len(w) < 3 {
			continue
		}
		n++
		if slices.Contains(words, w) {
			hit++
		}
	}
	return n >= 2 && hit == n
}

func sameText(a, b string) bool {
	const enough = 40
	a, b = fold(a), fold(b)
	n := min(len(a), len(b), enough)
	return n >= 20 && a[:n] == b[:n]
}

// Twins names the channels that show the very same titles at the same hours as channel id
// of own, for at least the given share of what can be compared. A channel's listings turn
// up under other names more often than one would think.
func (g *Guide) Twins(own *Guide, id string, share float64, least int) []string {
	if g == nil {
		return nil
	}
	g.Prepare()
	type sum struct {
		programs int
		seconds  int64
	}
	found := map[string]sum{}
	var all sum
	for _, p := range own.progs(id) {
		length := p.stop - p.start
		if length < 5*60 || common[text.Fold(p.title)] {
			continue
		}
		all.programs++
		all.seconds += length
		mid := p.start + length/2
		for _, r := range g.airings[fold(p.title)] {
			q := &r.c.progs[r.i]
			if q.start > mid {
				break // the soonest come first
			}
			if q.stop > mid {
				x := found[r.c.id]
				found[r.c.id] = sum{x.programs + 1, x.seconds + length}
			}
		}
	}
	if all.programs < least {
		return nil
	}
	var out []string
	for id, x := range found {
		if float64(x.seconds) >= share*float64(all.seconds) {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

// Titles lists the folded titles a channel shows.
func (g *Guide) Titles(id string) map[string]bool {
	out := map[string]bool{}
	for _, p := range g.progs(id) {
		out[fold(p.title)] = true
	}
	return out
}

// Pick takes channels out of several guides.
type Pick struct {
	ID   string // what it goes by from here on
	From *Guide
	Of   string // and in that guide
}

// Gather makes one guide of channels from several. Programs are shared, not copied, but
// the rest of the guides they come from can be forgotten.
func Gather(picks []Pick) *Guide {
	chans := make([]*channel, 0, len(picks))
	for _, p := range picks {
		chans = append(chans, &channel{id: p.ID, progs: p.From.progs(p.Of)})
	}
	return newGuide(chans, Stats{})
}
