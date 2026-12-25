// Package search answers what a person types, over everything there is to watch:
// channels, what is on now and later, events, films, shows and people. The index
// is built once per catalog snapshot, lives in memory and never changes, so any
// number of queries may read it at once.
package search

import (
	"cmp"
	"math"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// Guide lists the programs to search, in any order.
type Guide interface {
	Each(fn func(channel string, start, stop int64, title string))
}

// Catalog is what an index is built from. The slices are kept, not copied.
type Catalog struct {
	Channels  []model.Channel
	Events    []model.Event
	Titles    []model.Title // best known first: the order is the popularity
	Guide     Guide         // nil when there are no listings yet
	Languages []string      // the household's; titles without one of them are held back
	Countries []string      // whose channels make the lineup
	Market    string        // the household's city, "Portland OR"
}

// Kind of a hit, as cards name them.
type Kind uint8

const (
	Channel Kind = iota
	Event
	Film
	Show
	Program
	Person
	kinds
)

func (k Kind) String() string {
	return [...]string{"channel", "event", "film", "show", "program", "person"}[k]
}

// Why a document is held back unless everything is asked for.
const (
	otherLanguage uint8 = 1 << iota
	otherCountry
	slotChannel // reached through its event
	leftover    // an event from the past
)

// doc is one thing that can be found.
type doc struct {
	langs  uint64 // titles: languages with a copy
	ref    int32  // into the slice of its kind
	static int16  // how well known, 0 to 150
	year   int16
	kind   Kind
	held   uint8
	uhd    bool
}

// Which name of a document an entry is.
const (
	ownName uint8 = iota
	otherName
	rawName // as the provider lists it; searched only when everything is asked for
)

// entry is one name of one document. Its tokens stand in order in Index.words:
// first the name, then extra words that find it (a call sign, a league).
type entry struct {
	doc   int32
	at    int32
	glue  uint32 // hash of the name without articles and spaces
	n     uint8  // tokens in all
	name  uint8  // tokens of the name
	front uint8  // then other forms of its first word ("spiderman" for Spider-Man)
	forms uint8  // and of later words
	core  uint8  // tokens of the name that are not articles
	field uint8
}

type airing struct {
	channel     int32
	start, stop int64
}

type program struct {
	title string
	on    []airing // by start
}

type person struct {
	name   string
	titles []int32 // best known first
}

// Index is immutable and safe for concurrent use.
type Index struct {
	channels []model.Channel
	events   []model.Event
	titles   []model.Title
	programs []program
	people   []person

	docs    []doc
	entries []entry
	words   []uint32 // token ids of all entries

	dict    []string // sorted; a token's id is its place, so a prefix is a range of ids
	starts  []uint32 // postings of token i are posts[starts[i]:starts[i+1]]
	posts   []int32  // entries
	numbers map[string]int32
	initial map[string][]int32 // "lotr" to entries
	uhd     []int32            // entries of everything in 4K
	titled  int32              // the first title's document; channels start at 0
	lang    map[string]uint8   // language to bit
	home    uint64             // the household's languages
	short   *short
	scratch sync.Pool
}

// name is an entry before its tokens have ids.
type name struct {
	doc    int32
	field  uint8
	text   string
	extra  string
	own    []string
	front  []string
	forms  []string
	more   []string
	core   int
	glue   uint32
	folded string
}

func (n *name) all() [4][]string { return [4][]string{n.own, n.front, n.forms, n.more} }

func hash(s string) uint32 {
	h := uint32(2166136261)
	for i := range len(s) {
		h = (h ^ uint32(s[i])) * 16777619
	}
	return h
}

// Build indexes a catalog.
func Build(c Catalog) *Index {
	x := &Index{channels: c.Channels, events: c.Events, titles: c.Titles, lang: map[string]uint8{}, numbers: map[string]int32{}, initial: map[string][]int32{}}
	for _, l := range c.Languages {
		x.home |= x.langBit(l)
	}
	var names []name
	add := func(d int32, field uint8, text, extra string) {
		names = append(names, name{doc: d, field: field, text: text, extra: extra})
	}
	countries := map[string]bool{"": true}
	for _, k := range c.Countries {
		countries[k] = true
	}
	market := text.Fold(c.Market)
	held := make([]uint8, len(c.Channels))
	byKey := make(map[string]int32, len(c.Channels))
	for i := range c.Channels {
		ch := &c.Channels[i]
		byKey[ch.Key] = int32(i)
		d := doc{ref: int32(i), kind: Channel, static: int16(ch.Popular)}
		if len(c.Countries) > 0 && !countries[ch.Country] {
			d.held |= otherCountry
		}
		switch ch.Type {
		case model.SlotChan, model.Divider:
			d.held |= slotChannel
		case model.Local:
			if market != "" && text.Fold(ch.Market) == market {
				d.static += 20
			}
		}
		for j := range ch.Variants {
			d.uhd = d.uhd || ch.Variants[j].Claimed.Height >= 2160
		}
		held[i] = d.held
		id := int32(len(x.docs))
		x.docs = append(x.docs, d)
		add(id, ownName, ch.Name, ch.Call+" "+ch.Network+" "+ch.Market)
		for _, a := range ch.Aliases {
			add(id, otherName, a, "")
		}
		if ch.Type == model.SlotChan && strings.Contains(ch.Name, "+") {
			add(id, otherName, strings.ReplaceAll(ch.Name, "+", " "), "") // "espn 136"
		}
		if ch.Type != model.SlotChan {
			for j := range ch.Variants {
				add(id, rawName, ch.Variants[j].RawName, "")
			}
		}
		if ch.Number > 0 {
			x.numbers[itoa(ch.Number)] = id
		}
	}
	for i := range c.Events {
		e := &c.Events[i]
		d := doc{ref: int32(i), kind: Event, static: 40}
		if e.Stale {
			d.held |= leftover
		}
		extra := e.League + " " + e.Sport + " " + e.Note
		for _, s := range [...]*model.Side{e.Home, e.Away} {
			if s != nil {
				extra += " " + s.Name
			}
		}
		add(int32(len(x.docs)), ownName, e.Title, extra)
		x.docs = append(x.docs, d)
	}
	x.titled = int32(len(x.docs))
	cast := map[string]int32{} // name to person
	var place, count [2]int    // films and shows are ranked apart
	for i := range c.Titles {
		count[btoi(c.Titles[i].Kind == model.Show)]++
		for _, l := range c.Titles[i].Langs { // before what they were made in: there is room for 64
			x.langBit(l)
		}
	}
	for i := range c.Titles {
		t := &c.Titles[i]
		k := btoi(t.Kind == model.Show)
		place[k]++
		known := 1 - math.Log(float64(place[k]))/math.Log(float64(count[k]+2))
		d := doc{ref: int32(i), kind: Film + Kind(k), year: int16(t.Year), uhd: t.UHD, static: int16(110 * known)}
		for _, l := range copies.Tongues(t) {
			d.langs |= x.langBit(l)
		}
		if x.home != 0 && d.langs&x.home == 0 {
			d.held |= otherLanguage
		}
		id := int32(len(x.docs))
		x.docs = append(x.docs, d)
		add(id, ownName, t.Name, "")
		for _, a := range t.Aliases {
			add(id, otherName, a, "")
		}
		for _, p := range t.Cast {
			x.credit(cast, p, int32(i))
		}
		if t.Director != "" {
			for p := range strings.SplitSeq(t.Director, ",") {
				x.credit(cast, strings.TrimSpace(p), int32(i))
			}
		}
	}
	for i := range x.people {
		p := &x.people[i]
		best := x.titles[p.titles[0]]
		d := doc{ref: int32(i), kind: Person, static: int16(min(60, 12*len(p.titles)))}
		for _, l := range best.Langs {
			d.langs |= x.langBit(l)
		}
		add(int32(len(x.docs)), ownName, p.name, "")
		x.docs = append(x.docs, d)
	}
	x.addGuide(c.Guide, byKey, held, add)

	x.tokenize(names)
	x.short = x.shorten(nil)
	x.scratch.New = func() any { return newScratch(len(x.entries), len(x.docs)) }
	return x
}

func (x *Index) langBit(l string) uint64 {
	if l == "" {
		return 0
	}
	b, ok := x.lang[l]
	if !ok {
		b = uint8(min(len(x.lang), 63))
		x.lang[l] = b
	}
	return 1 << b
}

func (x *Index) credit(cast map[string]int32, name string, title int32) {
	if len(name) < 3 {
		return
	}
	// Exact spelling is the identity: folding a hundred thousand names twice buys
	// little, since panels copy them from one source.
	i, ok := cast[name]
	if !ok {
		i = int32(len(x.people))
		cast[name] = i
		x.people = append(x.people, person{name: name})
	}
	p := &x.people[i]
	if len(p.titles) < 24 && (len(p.titles) == 0 || p.titles[len(p.titles)-1] != title) {
		p.titles = append(p.titles, title)
	}
}

// addGuide indexes each program title once, with everywhere it airs. Engines fill
// channels without listings with the channel's own name; those are not programs.
func (x *Index) addGuide(g Guide, byKey map[string]int32, held []uint8, add func(int32, uint8, string, string)) {
	if g == nil {
		return
	}
	at := map[string]int32{}
	g.Each(func(channel string, start, stop int64, title string) {
		ch, ok := byKey[channel]
		if !ok || title == "" || stop <= start || held[ch]&slotChannel != 0 {
			return
		}
		c := &x.channels[ch]
		if title == c.Name {
			return
		}
		for i := range c.Variants {
			if strings.TrimSpace(c.Variants[i].RawName) == strings.TrimSpace(title) {
				return
			}
		}
		i, ok := at[title]
		if !ok {
			i = int32(len(x.programs))
			at[title] = i
			x.programs = append(x.programs, program{title: title})
		}
		x.programs[i].on = append(x.programs[i].on, airing{ch, start, stop})
	})
	for i := range x.programs {
		p := &x.programs[i]
		slices.SortFunc(p.on, func(a, b airing) int { return cmp.Compare(a.start, b.start) })
		d := doc{ref: int32(i), kind: Program, held: 0xff}
		for _, a := range p.on {
			d.held &= held[a.channel] // held back only when every channel is
			d.static = max(d.static, int16(x.channels[a.channel].Popular/2))
		}
		add(int32(len(x.docs)), ownName, p.title, "")
		x.docs = append(x.docs, d)
	}
}

// tokenize folds every name, sorts the words and writes the postings.
func (x *Index) tokenize(names []name) {
	chunk(len(names), func(from, to int) {
		for i := from; i < to; i++ {
			n := &names[i]
			n.folded = text.Fold(n.text)
			n.own = strings.Fields(n.folded)
			if len(n.own) > 40 {
				n.own = n.own[:40]
			}
			core := make([]string, 0, len(n.own))
			spelled := !slices.ContainsFunc(n.own, func(w string) bool { return len(w) > 1 }) // "M I A"
			for _, w := range n.own {
				if spelled || !text.Article(w) {
					core = append(core, w)
				}
			}
			n.core = len(core)
			if len(core) == 0 {
				core = n.own
			}
			whole := strings.Join(core, "")
			n.glue = hash(whole)
			forms := append(joined(n.text), split(n.own)...)
			if x.docs[n.doc].kind == Channel {
				forms = append(forms, glued(n.own)...)
			}
			for _, w := range forms {
				if strings.HasPrefix(whole, w) {
					n.front = append(n.front, w)
				} else {
					n.forms = append(n.forms, w)
				}
			}
			if k := x.docs[n.doc].kind; k == Film || k == Show {
				if _, sub, ok := strings.Cut(n.text, ":"); ok { // "law and order svu"
					n.more = append(n.more, initials(text.Fold(sub), "")...)
				}
			}
			if n.extra != "" {
				n.more = append(n.more, strings.Fields(text.Fold(n.extra))...)
			}
			n.front, n.forms, n.more = n.front[:min(len(n.front), 12)], n.forms[:min(len(n.forms), 24)], n.more[:min(len(n.more), 40)]
		}
	})
	ids := make(map[string]uint32, len(names))
	total := 0
	for i := range names {
		for _, l := range names[i].all() {
			total += len(l)
			for _, w := range l {
				if _, ok := ids[w]; !ok {
					ids[w] = 0
				}
			}
		}
	}
	x.dict = make([]string, 0, len(ids))
	for w := range ids {
		x.dict = append(x.dict, w)
	}
	slices.Sort(x.dict)
	for i, w := range x.dict {
		ids[w] = uint32(i)
	}
	// One block of memory in sorted order: neighbors in the dictionary are
	// neighbors in the cache, and no name is kept alive by one of its words.
	block := strings.Join(x.dict, "")
	for i, w := range x.dict {
		x.dict[i], block = block[:len(w)], block[len(w):]
	}
	x.words = make([]uint32, 0, total)
	x.entries = make([]entry, len(names))
	counts := make([]uint32, len(x.dict)+1)
	for i := range names {
		n := &names[i]
		x.entries[i] = entry{doc: n.doc, at: int32(len(x.words)), glue: n.glue, n: uint8(len(n.own) + len(n.front) + len(n.forms) + len(n.more)),
			name: uint8(len(n.own)), front: uint8(len(n.front)), forms: uint8(len(n.forms)), core: uint8(n.core), field: n.field}
		for _, l := range n.all() {
			for _, w := range l {
				id := ids[w]
				x.words = append(x.words, id)
				counts[id+1]++
			}
		}
		d := &x.docs[n.doc]
		if d.uhd && n.field == ownName {
			x.uhd = append(x.uhd, int32(i))
		}
		if (d.kind == Film || d.kind == Show) && n.field == ownName && d.static >= 15 {
			for _, k := range initials(n.folded, n.text) {
				x.initial[k] = append(x.initial[k], int32(i))
			}
		}
	}
	for i := 1; i < len(counts); i++ {
		counts[i] += counts[i-1]
	}
	x.starts = counts
	x.posts = make([]int32, total)
	fill := slices.Clone(counts)
	for i := range x.entries {
		e := &x.entries[i]
		for _, id := range x.words[e.at : e.at+int32(e.n)] {
			x.posts[fill[id]] = int32(i)
			fill[id]++
		}
	}
}

func chunk(n int, fn func(from, to int)) {
	size := max(1024, (n+runtime.GOMAXPROCS(0)-1)/runtime.GOMAXPROCS(0))
	var wg sync.WaitGroup
	for from := 0; from < n; from += size {
		wg.Go(func() { fn(from, min(from+size, n)) })
	}
	wg.Wait()
}

// joined closes up hyphenated words, so "spiderman" finds Spider-Man.
func joined(s string) []string {
	if strings.IndexByte(s, '-') <= 0 {
		return nil
	}
	var out []string
	for w := range strings.FieldsSeq(s) {
		if i := strings.IndexByte(w, '-'); i > 0 && i < len(w)-1 {
			if g := text.Glue(text.Fold(w)); g != "" {
				out = append(out, g)
			}
		}
	}
	return out
}

// split opens words that end in a number: "espn 2" finds ESPN2. Roman numerals
// also answer to their digits.
func split(words []string) []string {
	var out []string
	for i, w := range words {
		k := len(w)
		for k > 0 && w[k-1] >= '0' && w[k-1] <= '9' {
			k--
		}
		if k > 0 && k < len(w) {
			out = append(out, w[:k], w[k:])
		}
		if n, ok := text.Roman(w); ok && i > 0 {
			out = append(out, itoa(n))
		}
	}
	return out
}

// glued closes a word up with the number behind it: "tsn1" finds TSN 1.
func glued(words []string) []string {
	var out []string
	for i := 1; i < len(words); i++ {
		if w := words[i]; w[0] >= '0' && w[0] <= '9' || len(words[i-1]) == 1 && len(w) == 1 {
			out = append(out, words[i-1]+w)
		}
	}
	return out
}

// initials are what people call long names: lotr, himym, got. A name with a colon
// also answers to its first part.
func initials(folded, raw string) []string {
	var out []string
	take := func(f string) {
		w := strings.Fields(f)
		if len(w) < 3 || len(w) > 7 {
			return
		}
		b := make([]byte, 0, len(w))
		for _, x := range w {
			if x[0] >= 0x80 {
				return
			}
			b = append(b, x[0])
		}
		if !slices.Contains(out, string(b)) {
			out = append(out, string(b))
		}
		if w[0] == "the" && len(w) > 3 {
			out = append(out, string(b[1:]))
		}
	}
	take(folded)
	if i := strings.IndexByte(raw, ':'); i > 0 {
		take(text.Fold(raw[:i]))
	}
	return out
}

func itoa(n int) string {
	var b [12]byte
	i := len(b)
	for n > 0 || i == len(b) {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// Size reports what the index holds, for the house page and the log.
func (x *Index) Size() (documents, names, words int) {
	return len(x.docs), len(x.entries), len(x.dict)
}

// Mask is the part of the catalog a person may see. Build one per profile and
// snapshot; a nil mask is everything.
type Mask struct {
	bits  []uint64
	short *short
}

// Mask keeps what allow accepts. Programs follow their channels, and shows, unless it is
// nil, has a word about each of their airings there; people follow their titles.
func (x *Index) Mask(allow func(kind Kind, key string) bool, shows func(channel, title string, start int64) bool) *Mask {
	m := &Mask{bits: make([]uint64, (len(x.docs)+63)/64)}
	channels := make([]bool, len(x.channels))
	titles := make([]bool, len(x.titles))
	for i := range x.docs {
		d := &x.docs[i]
		ok := false
		switch d.kind {
		case Channel:
			ok = allow(Channel, x.channels[d.ref].Key)
			channels[d.ref] = ok
		case Event:
			ok = allow(Event, x.events[d.ref].Key)
		case Film, Show:
			ok = allow(d.kind, x.titles[d.ref].Key)
			titles[d.ref] = ok
		case Program:
			p := &x.programs[d.ref]
			ok = slices.ContainsFunc(p.on, func(a airing) bool {
				return channels[a.channel] && (shows == nil || shows(x.channels[a.channel].Key, p.title, a.start))
			})
		case Person:
			ok = slices.ContainsFunc(x.people[d.ref].titles, func(t int32) bool { return titles[t] })
		}
		if ok {
			m.bits[i/64] |= 1 << (i % 64)
		}
	}
	m.short = x.shorten(m)
	return m
}

func (m *Mask) has(i int32) bool { return m == nil || m.bits[i/64]&(1<<(i%64)) != 0 }
