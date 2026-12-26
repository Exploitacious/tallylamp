// Package taste guesses what somebody would like from what they watched, saved and said. It is
// arithmetic over the lists: nothing is sent anywhere, and nothing is learned about one person
// from another. Films and shows share what they teach, so a crime film says something about
// crime shows.
package taste

import (
	"cmp"
	"math"
	"math/bits"
	"slices"
	"sync"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// Seed is a title somebody showed how they feel about: above zero they like it.
type Seed struct {
	Title  *model.Title
	Weight float64
	Quiet  bool // counts, but is no reason to name: a mark, or something said long ago
}

// Weights of what people do, for one title however often it was watched. One evening in front of a
// film says as much as anything; ten seasons of a show say little more than two episodes, so that a
// binge does not take over.
const (
	Finished  = 1.0
	Halfway   = 0.6
	Begun     = 0.3
	Bounced   = -0.25 // left within minutes, and not taken up again
	Listed    = 0.8
	Marked    = 0.4 // "watched", often only to be rid of it
	SaidMore  = 1.5
	SaidLess  = -2.0
	most      = 2.0
	showStart = 0.6
	showEach  = 0.2
	showMost  = 1.2
	halfLife  = 90.0 // days
	floor     = 0.25 // what somebody loved years ago still says something
)

// Watched is what time spent on a title says. sat counts the films or episodes they stayed
// with, share is how much of a film they saw, secs all the time they gave it, days how long
// ago that was.
func Watched(kind model.TitleKind, sat int, share, secs, days float64) float64 {
	w := 0.0
	switch {
	case kind == model.Show && sat > 0:
		w = min(showStart+showEach*math.Sqrt(float64(sat)), showMost)
	case kind == model.Film && share >= 0.7:
		w = Finished
	case kind == model.Film && share >= 0.3:
		w = Halfway
	case secs >= 12*60:
		w = Begun
	case secs >= 2*60 && days >= 2:
		w = Bounced
	}
	return w * max(math.Exp2(-max(days, 0)/halfLife), floor)
}

// Index is the titles that may be recommended, laid out for counting.
type Index struct {
	things []thing
	genres numbers
	shelfs numbers
	rare   [2][64]float64
	apart  uint64 // genres, see apart
}

type thing struct {
	t      *model.Title
	genres uint64
	shelfs uint64
	first  uint8 // its main genre; none is 64
	good   float64
	fame   float64
}

// numbers gives every genre and shelf a place of its own. It only learns new ones while the
// index is made: later many read it at once.
type numbers struct {
	bit  map[string]uint8
	slug []string
	full bool
}

func (n *numbers) of(name string) (uint8, bool) {
	b, ok := n.bit[name] // by the name as it is written: folding every one again takes most of the time
	if ok {
		return b, b < 64
	}
	slug := text.Slug(text.Fold(name))
	at := slices.Index(n.slug, slug)
	if at < 0 && len(n.slug) < 64 && !n.full {
		at = len(n.slug)
		n.slug = append(n.slug, slug)
	}
	if at < 0 {
		at = 64
	}
	if !n.full {
		n.bit[name] = uint8(at)
	}
	return uint8(at), at < 64
}

// New makes an index. good is 0 to 10, fame 0 to 1 (catalog.Wall).
func New(n int, at func(i int) (t *model.Title, good, fame float32)) *Index {
	x := &Index{things: make([]thing, n), genres: numbers{bit: map[string]uint8{}}, shelfs: numbers{bit: map[string]uint8{}}}
	var count [2][64]int
	for i := range x.things {
		t, good, fame := at(i)
		h := x.read(t)
		h.good, h.fame = float64(good), float64(fame)
		x.things[i] = h
		for k, set := range [2]uint64{h.genres, h.shelfs} {
			for ; set != 0; set &= set - 1 {
				count[k][bits.TrailingZeros64(set)]++
			}
		}
	}
	x.genres.full, x.shelfs.full = true, true
	for b, slug := range x.genres.slug {
		if slices.Contains(apart, slug) {
			x.apart |= 1 << b
		}
	}
	for k := range count {
		for b := range count[k] {
			x.rare[k][b] = math.Log(float64(n+2) / float64(count[k][b]+1))
		}
	}
	return x
}

func (x *Index) read(t *model.Title) thing {
	h := thing{t: t, first: 64}
	for k, g := range t.Genres {
		if b, ok := x.genres.of(g); ok {
			h.genres |= 1 << b
			if k == 0 {
				h.first = b
			}
		}
	}
	for _, c := range t.Collections {
		if b, ok := x.shelfs.of(c); ok {
			h.shelfs |= 1 << b
		}
	}
	return h
}

func (x *Index) weigh(k int, set uint64) float64 {
	sum := 0.0
	for ; set != 0; set &= set - 1 {
		sum += x.rare[k][bits.TrailingZeros64(set)]
	}
	return sum
}

// like is how much two titles have in common, 0 to 1: kinds of story first, then the shelves
// they stand on, a little less for every decade between them.
func (x *Index) like(a, b *thing) float64 {
	all := x.weigh(0, a.genres|b.genres) + 0.4*x.weigh(1, a.shelfs|b.shelfs)
	if all == 0 {
		return 0
	}
	s := (x.weigh(0, a.genres&b.genres) + 0.4*x.weigh(1, a.shelfs&b.shelfs)) / all
	if a.t.Year > 0 && b.t.Year > 0 {
		s *= 1 - min(math.Abs(float64(a.t.Year-b.t.Year))/100, 0.4)
	}
	return s
}

// Profile is what an index makes of somebody's seeds.
type Profile struct {
	x      *Index
	genre  [64]float64 // -1 to 1
	backed [64]int     // by how many titles they like
	likes  []seed      // heaviest first
	less   []seed
	from   int
	scores func() []score // of every title of the index, worked out once
	abroad float64        // the share of what they like that was made in other languages
}

type score struct {
	fits float64
	near int32
}

type seed struct {
	thing
	weight float64
	quiet  bool
}

const seedsUsed = 40

// Profile reads seeds. Several about one title count together, as far as one title can count.
// ours tells the languages they understand.
func (x *Index) Profile(seeds []Seed, ours func(lang string) bool) *Profile {
	p := &Profile{x: x}
	p.scores = sync.OnceValue(func() []score {
		out := make([]score, len(x.things))
		for i := range x.things {
			s, near := p.score(&x.things[i])
			out[i] = score{s, int32(near)}
		}
		return out
	})
	at := map[string]int{}
	var all []seed
	for _, s := range seeds {
		if s.Title == nil || s.Weight == 0 {
			continue
		}
		i, ok := at[s.Title.Key]
		if !ok {
			i = len(all)
			at[s.Title.Key] = i
			all = append(all, seed{thing: x.read(s.Title), quiet: true})
		}
		all[i].weight += s.Weight
		all[i].quiet = all[i].quiet && s.Quiet
	}
	p.from = len(all)
	liked, abroad := 0.0, 0.0
	for i := range all {
		s := &all[i]
		s.weight = min(max(s.weight, -most), most)
		if s.weight > 0 {
			liked += s.weight
			if s.t.Orig != "" && !ours(s.t.Orig) {
				abroad += s.weight
			}
			p.likes = append(p.likes, *s)
		} else if s.weight < 0 {
			p.less = append(p.less, *s)
		}
		for k, g := range s.t.Genres {
			if b, ok := x.genres.of(g); ok {
				p.genre[b] += s.weight / (1 + 0.5*float64(k))
				if s.weight > 0 {
					p.backed[b]++
				}
			}
		}
	}
	if liked > 0 {
		// Two films out of three prove little; twenty out of thirty do.
		p.abroad = abroad / (liked + 2)
	}
	top := 0.0
	for b := range p.genre { // the tenth crime film adds less than the second
		p.genre[b] = math.Copysign(math.Log1p(math.Abs(p.genre[b])), p.genre[b])
		top = max(top, math.Abs(p.genre[b]))
	}
	for b := range p.genre {
		if top > 0 {
			p.genre[b] /= max(top, 1)
		}
	}
	heavier := func(a, b seed) int { return cmp.Compare(math.Abs(b.weight), math.Abs(a.weight)) }
	slices.SortStableFunc(p.likes, heavier)
	slices.SortStableFunc(p.less, heavier)
	p.likes, p.less = p.likes[:min(len(p.likes), seedsUsed)], p.less[:min(len(p.less), seedsUsed)]
	return p
}

// From is how many titles the profile rests on.
func (p *Profile) From() int { return p.from }

// Enough is how much there has to be before anything is picked for somebody.
const Enough = 3

// Knows says whether it is worth asking.
func (p *Profile) Knows() bool { return p != nil && len(p.likes) >= Enough }

// Abroad is how much of a shelf may be made in languages they do not speak: a tenth for
// somebody who never watched any, up to six tenths.
func (p *Profile) Abroad() float64 {
	if p == nil {
		return 0.1
	}
	return min(0.1+1.1*p.abroad, 0.6)
}

// Genres are the slugs of what they like, best first. Half of everything is a drama, so a rarer
// kind says more. One title does not make a kind they like.
func (p *Profile) Genres() []string {
	type liked struct {
		slug string
		w    float64
	}
	var all []liked
	for b, w := range p.genre {
		if w > 0.05 && p.backed[b] > 1 && b < len(p.x.genres.slug) && p.x.genres.slug[b] != "classic" { // a classic is no kind of story
			all = append(all, liked{p.x.genres.slug[b], w * math.Sqrt(p.x.rare[0][b])})
		}
	}
	slices.SortStableFunc(all, func(a, b liked) int { return cmp.Compare(b.w, a.w) })
	out := make([]string, len(all))
	for i := range all {
		out[i] = all[i].slug
	}
	return out
}

// apart are kinds that are another thing to watch, whatever the story: who likes science fiction
// may not want it drawn. They count against a title until somebody shows that they watch them.
var apart = []string{"animation", "anime", "kids", "family", "documentary", "reality", "talk", "music"}

const strange = 0.15

const nameable = 0.55 // as like as this, and people see it themselves

// score is how well a title fits, about -1 to 1, and the title they liked that it is most like:
// -1 when nothing is near enough to say so.
func (p *Profile) score(h *thing) (fits float64, near int) {
	near = -1
	match, all := 0.0, 0.0
	for set := h.genres; set != 0; set &= set - 1 {
		b := bits.TrailingZeros64(set)
		match += p.genre[b] * p.x.rare[0][b]
		all += p.x.rare[0][b]
	}
	if all > 0 {
		match /= all
	}
	best, named := 0.0, 0.0
	for k := range p.likes {
		s := &p.likes[k]
		is := p.x.like(&s.thing, h)
		best = max(best, is*min(s.weight, 1))
		if is >= nameable && !s.quiet && is*min(s.weight, 1) > named {
			named, near = is*min(s.weight, 1), k
		}
	}
	worst := 0.0
	for k := range p.less {
		worst = max(worst, p.x.like(&p.less[k].thing, h)*min(-p.less[k].weight/2, 1))
	}
	other := 0.0
	for set := h.genres & p.x.apart; set != 0; set &= set - 1 {
		if p.genre[bits.TrailingZeros64(set)] < 0.05 {
			other = strange
		}
	}
	quality := min(max((h.good-5.5)/3, -1), 1)
	return 0.4*match + 0.3*best + 0.2*quality + 0.1*h.fame - 0.45*worst - other, near
}

// Rank is Score for a title that need not be in the index.
func (p *Profile) Rank(t *model.Title, good, fame float32) float64 {
	s, _ := p.Fit(t, good, fame)
	return s
}

// Fit is Rank with a reason: the title they liked that this one is most like, nil when none is near
// enough to say so.
func (p *Profile) Fit(t *model.Title, good, fame float32) (float64, *model.Title) {
	h := p.x.read(t)
	h.good, h.fame = float64(good), float64(fame)
	s, near := p.score(&h)
	if near < 0 {
		return s, nil
	}
	return s, p.likes[near].t
}

// Pick is one recommendation.
type Pick struct {
	At   int          // in the index
	Like *model.Title // what they liked that it is like; nil when it is only a good guess
}

// Ask says what a shelf of picks may hold.
type Ask struct {
	N      int
	Want   func(i int) bool          // leaves out what they know, and what is on the page
	Abroad func(t *model.Title) bool // made in a language that is not theirs
	Jitter func(i int) float64       // 0 to 1, the same all day: tomorrow others come first
}

const (
	perSeed  = 4 // of twenty, so that one show does not fill the shelf
	perGenre = 6
	surprise = 5 // every fifth is good, and of a kind they have not tried
	calm     = 5 // the first ones are what they are sure to understand
)

// Picks deals a shelf: what fits best, but not twenty times the same.
func (p *Profile) Picks(a Ask) []Pick {
	if !p.Knows() || a.N <= 0 {
		return nil
	}
	type card struct {
		at, near int
		score    float64
		new      bool // a kind of story they have not tried
	}
	var deck []card
	kinds := [2]float64{}
	for k := range p.likes {
		kinds[kindOf(p.likes[k].t)] += p.likes[k].weight
	}
	for i, is := range p.scores() {
		h, s, near := &p.x.things[i], is.fits, int(is.near)
		untried := h.first < 64 && math.Abs(p.genre[h.first]) < 0.05
		if s < 0.25 && !(untried && h.good >= 7) || !a.Want(i) {
			continue
		}
		deck = append(deck, card{i, near, s + 0.12*a.Jitter(i), untried})
	}
	slices.SortFunc(deck, func(a, b card) int { return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(a.at, b.at)) })
	// Both kinds have a place, by what they watch: three in ten at least.
	share := 0.5
	if t := kinds[0] + kinds[1]; t > 0 {
		share = min(max(kinds[1]/t, 0.3), 0.7)
	}
	var out []Pick
	used := make([]bool, len(deck))
	seeds, genres, tried, abroad, shows := map[int]int{}, map[uint8]int{}, map[uint8]bool{}, 0, 0
	scale := func(n int) int { return max(n*a.N/20, 1) }
	for len(out) < a.N {
		took := false
		for loose := 0; loose < 3 && !took; loose++ { // a small list may not have what the rules ask for
			odd := len(out)%surprise == surprise-1 && loose == 0
			wantShow := float64(shows) < share*float64(len(out)+1)
			for k := range deck {
				c := &deck[k]
				h := &p.x.things[c.at]
				if used[k] || a.Abroad(h.t) && (len(out) < calm || float64(abroad+1) > p.Abroad()*float64(a.N)) {
					continue
				}
				if loose < 2 && (odd != c.new || c.new && tried[h.first] || c.near >= 0 && seeds[c.near] >= scale(perSeed) || genres[h.first] >= scale(perGenre)) {
					continue
				}
				if loose == 0 && !odd && (h.t.Kind == model.Show) != wantShow {
					continue
				}
				used[k], took = true, true
				pick := Pick{At: c.at}
				if c.near >= 0 {
					pick.Like = p.likes[c.near].t
					seeds[c.near]++
				}
				genres[h.first]++
				tried[h.first] = tried[h.first] || c.new
				if a.Abroad(h.t) {
					abroad++
				}
				if h.t.Kind == model.Show {
					shows++
				}
				out = append(out, pick)
				break
			}
		}
		if !took {
			break
		}
	}
	return out
}

func kindOf(t *model.Title) int {
	if t.Kind == model.Show {
		return 1
	}
	return 0
}
