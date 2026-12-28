package catalog

import (
	"cmp"
	"fmt"
	"math"
	"math/bits"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/curate"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// Titles is the half made from the film and show lists. It changes a few times a
// day at most.
type Titles struct {
	All         []model.Title // films, then shows; best known first within each
	Films       Wall
	Shows       Wall
	Collections []curate.Collection
	Partial     bool // only some categories have been read: a first run in progress

	byKey map[string]int32
	reach []Reach
	adult bool
}

// Wall is one kind of title, laid out so that any filter and sort is one pass over
// a few megabytes.
type Wall struct {
	Titles []model.Title // a part of Titles.All
	First  int           // where it begins there

	facts  []fact
	folded []string
	orders [sorts][]int32
	langs  names
	genres names
	shelfs names
	Fame   []float32      // 0 to 1: how likely somebody has heard of it
	Good   []float32      // 0 to 10: the rating, trusted as far as its votes can be
	rare   [2][64]float32 // how much sharing a genre or a shelf says

	mu    sync.Mutex
	asked map[string]*found
}

// fact is what filters ask about a title.
type fact struct {
	langs  uint64
	genres uint64
	shelfs uint64
	year   int16
	decade int16
	rating uint8 // tenths
	flags  uint8
	letter uint8 // into letters
}

const (
	isUHD uint8 = 1 << iota
	isAdult
	forKids
)

// names numbers the values of one property.
type names struct {
	list []string
	slug []string
	bit  map[string]uint8 // by slug
}

func (n *names) of(v string) uint64 {
	if n.bit == nil {
		n.bit = map[string]uint8{}
	}
	s := text.Slug(text.Fold(v))
	b, ok := n.bit[s]
	if !ok {
		if len(n.list) == 64 {
			return 0 // no provider has that many languages or shelves worth a filter
		}
		b = uint8(len(n.list))
		n.list, n.slug = append(n.list, v), append(n.slug, s)
		n.bit[s] = b
	}
	return 1 << b
}

// GenreName is what the wall's filters call a genre, "" when no title here is of it.
func (w *Wall) GenreName(slug string) string {
	if b, ok := w.genres.bit[slug]; ok {
		return w.genres.list[b]
	}
	return ""
}

// Sort is an order of a wall.
type Sort uint8

// Orders of a wall.
const (
	ByNew Sort = iota
	ByRating
	ByYear
	ByName
	ByFame
	sorts
)

func newTitles(out *curate.Output, now time.Time) *Titles {
	t := &Titles{All: out.Titles, Collections: out.Collections, byKey: make(map[string]int32, len(out.Titles)), reach: make([]Reach, len(out.Titles))}
	films := len(t.All)
	for i := range t.All {
		x := &t.All[i]
		if x.Kind == model.Show && i < films {
			films = i
		}
		t.byKey[x.Key] = int32(i)
		t.reach[i] = titleReach(x)
		t.adult = t.adult || x.Adult
	}
	var wg sync.WaitGroup
	wg.Go(func() { t.Films.build(t.All[:films], 0, t.reach, now) })
	wg.Go(func() { t.Shows.build(t.All[films:], films, t.reach[films:], now) })
	wg.Wait()
	return t
}

func (w *Wall) build(titles []model.Title, first int, reach []Reach, now time.Time) {
	n := len(titles)
	w.Titles, w.First = titles, first
	w.facts, w.folded = make([]fact, n), make([]string, n)
	w.Fame, w.Good = make([]float32, n), make([]float32, n)
	sortName := make([]string, n)
	fresh := arrivals(titles)
	spread := 0
	for i := range titles {
		if len(titles[i].Langs) >= 3 {
			spread++
		}
	}
	telling := curate.Telling(spread, n)
	parallel(n, func(i int) {
		own := text.Fold(titles[i].Name)
		w.folded[i], sortName[i] = own, nameKey(own)
		if a := titles[i].Aliases; len(a) > 0 {
			w.folded[i] = own + "\n" + text.Fold(strings.Join(a, "\n"))
		}
	})
	for i := range titles { // the labels first: there is room for 64
		for _, l := range titles[i].Langs {
			w.langs.of(l)
		}
	}
	news := make([]float64, n)
	for i := range titles {
		t := &titles[i]
		f := &w.facts[i]
		for _, l := range copies.Tongues(t) { // who looks for Korean means also what is only labelled English
			f.langs |= w.langs.of(l)
		}
		for _, g := range t.Genres {
			f.genres |= w.genres.of(g)
		}
		for _, c := range t.Collections {
			f.shelfs |= w.shelfs.of(c)
		}
		f.year, f.decade, f.rating = int16(t.Year), int16(min(max(t.Year, 0), 2990)/10*10), uint8(math.Round(float64(t.Rating)*10))
		if t.UHD {
			f.flags |= isUHD
		}
		if t.Adult {
			f.flags |= isAdult
		}
		if reach[i] == Kids {
			f.flags |= forKids
		}
		f.letter = letter(sortName[i])
		w.Fame[i] = float32(1 - math.Log(float64(i+1))/math.Log(float64(n+2))) // the curator's order is by renown
		w.Good[i] = float32(curate.Trust(t, telling))
		if t.PosterRef == "" {
			w.Good[i] = max(w.Good[i]-1.5, 0)
		}
		news[i] = newness(t, fresh, w.Good[i], w.Fame[i], now)
	}
	w.weigh()
	order := func(by func(a, b int32) int) []int32 {
		o := make([]int32, n)
		for i := range o {
			o[i] = int32(i)
		}
		slices.SortFunc(o, func(a, b int32) int { return cmp.Or(by(a, b), cmp.Compare(a, b)) })
		return o
	}
	var wg sync.WaitGroup
	for s, by := range [sorts]func(a, b int32) int{
		ByNew:    func(a, b int32) int { return cmp.Compare(news[b], news[a]) },
		ByRating: func(a, b int32) int { return cmp.Compare(w.Good[b], w.Good[a]) },
		ByYear:   func(a, b int32) int { return cmp.Compare(w.facts[b].year, w.facts[a].year) },
		ByName:   func(a, b int32) int { return strings.Compare(sortName[a], sortName[b]) },
		ByFame:   func(a, b int32) int { return 0 },
	} {
		wg.Go(func() { w.orders[s] = order(by) })
	}
	wg.Wait()
}

// nameKey is what A to Z goes by: without the opening article, digits and signs
// first, letters of other scripts last.
func nameKey(folded string) string {
	for _, a := range [...]string{"the ", "a ", "an "} {
		if rest, ok := strings.CutPrefix(folded, a); ok && rest != "" {
			folded = rest
			break
		}
	}
	return folded
}

// letters are the stops of A to Z: "#" for what comes before the letters, "…" for
// the scripts after them.
var letters = strings.Split("# A B C D E F G H I J K L M N O P Q R S T U V W X Y Z …", " ")

// letter is the stop a sorted name belongs to, by its place in letters.
func letter(key string) uint8 {
	switch {
	case key == "" || key[0] < 'a':
		return 0
	case key[0] <= 'z':
		return key[0] - 'a' + 1
	}
	return uint8(len(letters) - 1)
}

// arrivals finds the moment the lists were first brought in. An engine stamps
// every row with the time it imported it, so on the day a household sets up its
// engine a hundred thousand films are "new". Times up to the end of that import
// say nothing; later ones are real arrivals. Zero when no import stands out.
func arrivals(titles []model.Title) time.Time {
	const window = 6 * 3600
	per := map[int64]int{}
	n := 0
	for i := range titles {
		if a := titles[i].Added; !a.IsZero() {
			per[a.Unix()/window]++
			n++
		}
	}
	last := int64(-1)
	for k, c := range per {
		if c*10 > n && n > 200 { // a tenth of everything in one afternoon
			last = max(last, k)
		}
	}
	if last < 0 {
		return time.Time{}
	}
	return time.Unix((last+1)*window, 0)
}

// newness is when a title was new, in days, with a push for what people are likely
// to want and a pull on what nobody can judge. Release and arrival both count: an
// old film that arrives today is not a new film, and a film from last spring that
// arrived today is.
func newness(t *model.Title, imported time.Time, good, fame float32, now time.Time) float64 {
	const day = 24 * 3600
	at := t.Added
	if at.IsZero() || !imported.IsZero() && !at.After(imported) {
		at = time.Time{}
	}
	unix := func(at time.Time) float64 { return float64(at.Unix()) / day }
	var days float64
	switch {
	case t.Year == 0 && at.IsZero():
		return -1e6 + float64(fame)
	case t.Year == 0:
		days = unix(at) - 200 // no year and no other sign of what it is
	case at.IsZero():
		// It was there when the lists were brought in: as new as its year allows.
		days = unix(time.Date(t.Year, 11, 1, 0, 0, 0, 0, time.UTC))
		last := now
		if !imported.IsZero() {
			last = imported
		}
		days = min(days, unix(last)-30)
	default:
		days = min(unix(at), unix(time.Date(t.Year+1, 7, 1, 0, 0, 0, 0, time.UTC))) // new until half a year past its own
	}
	days += 60*float64(fame) + 8*float64(max(good-6, 0))
	if t.PosterRef == "" {
		days -= 120
	}
	if t.Rating == 0 {
		days -= 60
	}
	return days
}

// ---- asking ----

// Filter narrows a wall. The zero value is everything a person with that reach may
// see, newest first.
type Filter struct {
	Genre      string // slug; "adult" is the only way to titles for adults
	Collection string // slug
	Decade     int
	Rating     float64
	Langs      []string // any of these; nil is every language
	UHD        bool
	HDR        bool // these need Formats
	Surround   bool
	Subs       bool
	Formats    *Formats // what is known about the copies; nil: the labels
	Words      string
	Sort       Sort
	Reach      Reach
	Seen       Bits // titles to leave out, by place in the wall; nil leaves none out
	Only       Bits // nil is no limit
	Others     bool // count in Page.Held what is in none of Langs
	Hold       Bits // titles to leave out and to count: Page.Held
	Keep       Bits // but not these
	Offset     int
	Limit      int
}

// Count is one choice of a filter and what choosing it would give.
type Count struct {
	ID   string
	Name string
	N    int
}

// Jump is where a letter or a year starts in the sorted list.
type Jump struct {
	Name string
	At   int
}

// Page is an answer. The counts come with the first page only.
type Page struct {
	Total   int
	Items   []int32 // places in the wall
	Genres  []Count
	Decades []Count
	Langs   []Count
	Jumps   []Jump
	Of      int // titles the other filters leave when one of 4K, HDR, surround sound and subtitles is set
	Held    int // titles that only Filter.Hold leaves out, and with Filter.Others only their language
	Known   int // and how many of them have a copy that something is known about
}

// Bits is a set of places.
type Bits []uint64

// NewBits makes a set for n places.
func NewBits(n int) Bits { return make(Bits, (n+63)/64) }

// Set adds a place.
func (b Bits) Set(i int) { b[i/64] |= 1 << (i % 64) }

// Has reports membership; an empty set has nothing.
func (b Bits) Has(i int) bool { return i/64 < len(b) && b[i/64]&(1<<(i%64)) != 0 }

// Which filter a title fails. One that fails only its genre still counts as a
// choice of genre.
const (
	failGenre uint8 = 1 << iota
	failDecade
	failLang
)

// found is what a filter leaves of a wall. Turning pages asks for the same one
// again and again.
type found struct {
	items   []int32
	page    Page     // the counts
	seen    Bits     // kept, so that its address stays its name
	formats *Formats // the same
	keep    Bits     // the same
	hold    Bits     // the same
}

const foundKept = 24

// Ask answers a filter.
func (w *Wall) Ask(f Filter) Page {
	key := ""
	if f.Only == nil {
		at := func(b Bits) uintptr { // a set never changes, so it is known by where it is
			if len(b) == 0 {
				return 0
			}
			return uintptr(unsafe.Pointer(&b[0]))
		}
		key = fmt.Sprint(at(f.Seen), "|", at(f.Hold), "|", at(f.Keep), "|", f.Genre, "|", f.Collection, "|", f.Decade, "|", f.Rating, "|", f.Langs == nil, f.Langs, f.Others, "|", f.UHD, "|", f.Words, "|", f.Sort, "|", f.Reach, "|", f.HDR, f.Surround, f.Subs, uintptr(unsafe.Pointer(f.Formats)))
	}
	w.mu.Lock()
	got := w.asked[key]
	w.mu.Unlock()
	if got == nil || key == "" {
		got = w.find(f)
		got.seen, got.formats, got.keep, got.hold = f.Seen, f.Formats, f.Keep, f.Hold
		if key != "" {
			w.mu.Lock()
			if len(w.asked) >= foundKept || w.asked == nil {
				w.asked = map[string]*found{}
			}
			w.asked[key] = got
			w.mu.Unlock()
		}
	}
	p := Page{Total: len(got.items)}
	from := min(max(f.Offset, 0), len(got.items))
	p.Items = got.items[from:min(from+max(f.Limit, 0), len(got.items))]
	if f.Offset == 0 {
		p.Genres, p.Decades, p.Langs, p.Jumps = got.page.Genres, got.page.Decades, got.page.Langs, got.page.Jumps
		p.Of, p.Known, p.Held = got.page.Of, got.page.Known, got.page.Held
	}
	return p
}

// saying finds the titles whose names hold all these words, on every core.
func (w *Wall) saying(words []string) Bits {
	out := NewBits(len(w.Titles))
	parallel(len(out), func(b int) {
		for i := b * 64; i < min(b*64+64, len(w.folded)); i++ {
			if !slices.ContainsFunc(words, func(word string) bool { return !strings.Contains(w.folded[i], word) }) {
				out[b] |= 1 << (i % 64)
			}
		}
	})
	return out
}

func (w *Wall) find(f Filter) *found {
	langs := uint64(0)
	for _, l := range f.Langs {
		if b, ok := w.langs.bit[text.Slug(text.Fold(l))]; ok {
			langs |= 1 << b
		}
	}
	genre, shelf := uint64(0), uint64(0)
	adult := f.Genre == "adult" && f.Reach == Everyone
	if b, ok := w.genres.bit[f.Genre]; ok {
		genre = 1 << b
	}
	if b, ok := w.shelfs.bit[f.Collection]; ok {
		shelf = 1 << b
	}
	rating := uint8(math.Round(min(max(f.Rating, 0), 10) * 10))
	var said Bits
	if words := strings.Fields(text.Fold(f.Words)); len(words) > 0 {
		said = w.saying(words)
	}
	out := &found{items: make([]int32, 0, 256)}
	var genres, spoken [64]int
	var decades [300]int // by decade since year 0
	jumps := f.Sort == ByName || f.Sort == ByYear
	last := -1
	special := f.Formats != nil && (f.UHD || f.HDR || f.Surround || f.Subs)
	for _, i := range w.orders[f.Sort] {
		x := &w.facts[i]
		if x.flags&isAdult != 0 != adult || f.Reach == Kids && x.flags&forKids == 0 || f.Formats == nil && f.UHD && x.flags&isUHD == 0 || x.rating < rating ||
			f.Collection != "" && x.shelfs&shelf == 0 || said != nil && !said.Has(int(i)) || f.Seen != nil && f.Seen.Has(int(i)) || f.Only != nil && !f.Only.Has(int(i)) {
			continue
		}
		// A title that fails only its genre still counts as a choice of genre.
		bad := uint8(0)
		if f.Genre != "" && !adult && x.genres&genre == 0 {
			bad |= failGenre
		}
		if f.Decade != 0 && int(x.decade) != f.Decade {
			bad |= failDecade
		}
		if f.Langs != nil && x.langs&langs == 0 {
			bad |= failLang
		}
		held := f.Hold.Has(int(i)) && !f.Keep.Has(int(i))
		if special {
			if bad == 0 && !held {
				out.page.Of++
				if f.Formats.Known.Has(int(i)) {
					out.page.Known++
				}
			}
			if k := int(i); f.UHD && !f.Formats.UHD.Has(k) || f.HDR && !f.Formats.HDR.Has(k) || f.Surround && !f.Formats.Surround.Has(k) || f.Subs && !f.Formats.Subs.Has(k) {
				continue
			}
		}
		if bad&^failLang == 0 { // also what is held: a language by its name has it
			tally(&spoken, x.langs)
		}
		if bad == 0 && held || bad == failLang && f.Others {
			out.page.Held++
		}
		if held {
			continue
		}
		if bad == 0 {
			if jumps {
				at := int(x.year)
				if f.Sort == ByName {
					at = int(x.letter)
				}
				if at != last {
					name := "No year"
					if f.Sort == ByName {
						name = letters[at]
					} else if at != 0 {
						name = strconv.Itoa(at)
					}
					out.page.Jumps = append(out.page.Jumps, Jump{name, len(out.items)})
					last = at
				}
			}
			out.items = append(out.items, i)
		}
		if bad&^failGenre == 0 {
			tally(&genres, x.genres)
		}
		if bad&^failDecade == 0 {
			decades[x.decade/10]++
		}
	}
	out.items = slices.Clip(out.items)
	out.page.Genres, out.page.Langs = w.genres.counts(&genres), w.langs.counts(&spoken)
	for d := len(decades) - 1; d > 0; d-- {
		if n := decades[d]; n > 0 {
			out.page.Decades = append(out.page.Decades, Count{ID: strconv.Itoa(d * 10), Name: strconv.Itoa(d*10) + "s", N: n})
		}
	}
	return out
}

func tally(n *[64]int, set uint64) {
	for ; set != 0; set &= set - 1 {
		n[bits.TrailingZeros64(set)]++
	}
}

// counts lists the values that occur, most common first.
func (n *names) counts(of *[64]int) []Count {
	var out []Count
	for b, name := range n.list {
		if of[b] > 0 {
			out = append(out, Count{ID: n.slug[b], Name: name, N: of[b]})
		}
	}
	slices.SortFunc(out, func(a, b Count) int { return cmp.Or(cmp.Compare(b.N, a.N), strings.Compare(a.Name, b.Name)) })
	return out
}

// ---- likeness ----

// weigh finds out how much it says that two titles share a genre or a shelf: a
// Western next to a Western more than a drama next to a drama.
func (w *Wall) weigh() {
	var n [2][64]int
	for i := range w.facts {
		tally(&n[0], w.facts[i].genres)
		tally(&n[1], w.facts[i].shelfs)
	}
	for k := range n {
		for b, c := range n[k] {
			if c > 0 {
				w.rare[k][b] = float32(math.Log(float64(len(w.facts)+1) / float64(c)))
			}
		}
	}
}

func (w *Wall) weight(k int, set uint64) float32 {
	sum := float32(0)
	for ; set != 0; set &= set - 1 {
		sum += w.rare[k][bits.TrailingZeros64(set)]
	}
	return sum
}

// likeLooked is how far down in renown a likeness is looked for. Nobody wants the
// thirty thousandth film for being like the first.
const likeLooked = 25_000

// Like lists the titles most like one, best first, among those want accepts: the
// same kinds of story and shelf, from about the same years, and worth the time.
func (w *Wall) Like(t *model.Title, want func(i int32) bool, limit int) []int32 {
	var f fact
	for _, g := range t.Genres {
		if b, ok := w.genres.bit[text.Slug(text.Fold(g))]; ok {
			f.genres |= 1 << b
		}
	}
	for _, c := range t.Collections {
		if b, ok := w.shelfs.bit[text.Slug(text.Fold(c))]; ok {
			f.shelfs |= 1 << b
		}
	}
	if f.genres|f.shelfs == 0 {
		return nil
	}
	type hit struct {
		i     int32
		score float32
	}
	best := make([]hit, 0, limit+1)
	for i := range w.facts[:min(len(w.facts), likeLooked)] {
		x := &w.facts[i]
		if x.genres&f.genres|x.shelfs&f.shelfs == 0 || x.flags&isAdult != 0 {
			continue
		}
		score := w.weight(0, x.genres&f.genres) + 0.6*w.weight(1, x.shelfs&f.shelfs) - 0.4*w.weight(0, x.genres^f.genres) + 2.5*w.Fame[i] + 0.3*w.Good[i]
		if t.Year != 0 && x.year != 0 {
			score -= min(float32(max(t.Year-int(x.year), int(x.year)-t.Year))/15, 1.6)
		}
		if len(best) == limit && score <= best[limit-1].score || !want(int32(i)) {
			continue
		}
		at, _ := slices.BinarySearchFunc(best, score, func(h hit, s float32) int { return cmp.Compare(s, h.score) })
		best = slices.Insert(best, at, hit{int32(i), score})
		best = best[:min(len(best), limit)]
	}
	out := make([]int32, len(best))
	for k := range best {
		out[k] = best[k].i
	}
	return out
}

// Named lists the titles that go by a name, best known first.
func (w *Wall) Named(name string) []int32 {
	key := nameKey(text.Fold(name))
	if key == "" {
		return nil
	}
	own := func(i int32) string {
		s, _, _ := strings.Cut(w.folded[i], "\n")
		return nameKey(s)
	}
	at, _ := slices.BinarySearchFunc(w.orders[ByName], key, func(i int32, k string) int { return strings.Compare(own(i), k) })
	var out []int32
	for _, i := range w.orders[ByName][at:] {
		if own(i) != key {
			break
		}
		out = append(out, i)
	}
	slices.Sort(out) // places are by renown
	return out
}

// Beginning lists the titles whose folded name starts with a word or words, in the
// order of A to Z.
func (w *Wall) Beginning(folded string) []int32 {
	key := nameKey(folded)
	order := w.orders[ByName]
	at, _ := slices.BinarySearchFunc(order, key, func(i int32, k string) int { return strings.Compare(nameKey(w.folded[i]), k) })
	n := at
	for n < len(order) && strings.HasPrefix(nameKey(w.folded[order[n]]), key) {
		n++
	}
	return order[at:n]
}

// Order is a sorting of the whole wall.
func (w *Wall) Order(s Sort) []int32 { return w.orders[s] }

// Has reports whether a title has a genre, by slug.
func (w *Wall) Has(i int32, genre string) bool {
	b, ok := w.genres.bit[genre]
	return ok && w.facts[i].genres&(1<<b) != 0
}
