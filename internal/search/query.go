package search

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// Options shape one query.
type Options struct {
	Now       time.Time // for what is on; zero means the clock
	Limit     int       // hits per group; 0 means 8
	All       bool      // also what is held back: other languages and countries, slots, leftovers, raw names
	Languages []string  // the person's; nil means the household's
	Only      *Mask     // what the person may see; nil means everything
	// Has says what the film or show at a place in Catalog.Titles really has, for a question with
	// "4k", "hdr" or "5.1" in it; nil: only what its label says is known.
	Has func(title int32) (uhd, hdr, surround bool)
	// Holds says that a channel, film or show, by its place in the catalog, is in a language this
	// person would not follow, whatever its label says: it is held back like other languages.
	Holds func(kind Kind, at int32) bool
	// Every asks for all hits of one kind, best first, for a page that lists them all: Channel, Film or
	// Show. The other groups are left out. nil: a few of each kind.
	Every *Kind
	// Replay says whether an airing that is over can still be played. With it the answer has a group of
	// those programs ("past"); nil: none.
	Replay func(channel string, start, stop int64) bool
}

// Why tells the reader what matched when it is not plain from the title.
type Why string

const (
	ByName   Why = ""
	ByOther  Why = "other-name" // Match holds the name
	ByNumber Why = "number"
	ByLetter Why = "initials"
	ByGuess  Why = "guess" // a word was off by a letter or two
	ByRaw    Why = "original-name"
)

// Hit is one answer. Key opens it; for a program, Channel and Start say where and
// when, and Key is the channel's.
type Hit struct {
	Kind    Kind
	Key     string
	Title   string // as shown: the name, the program, the person
	Channel string // programs: the channel airing it
	Start   int64  // programs and events, unix seconds
	Stop    int64
	Titles  []string // a person's best known titles
	Score   int
	Why     Why
	Match   string
}

// Group is one shelf of answers, best first. Total counts all of them.
type Group struct {
	ID    string // "channels", "on-now", "past", "upcoming", "events", "films", "shows", "people"
	Hits  []Hit
	Total int
}

// Results answer one query. The group with the best answer comes first.
type Results struct {
	Top    *Hit
	Groups []Group
	Fixed  string // what was searched instead, when nothing matched as typed
	Hidden int    // matches held back by language, country or lineup
}

// term is one typed word.
type term struct {
	text    string
	lo, hi  uint32 // the words it begins
	exact   uint32 // the word it is, or none
	soft    bool   // need not match: articles, "tonight", "movie"
	kinds   uint8  // a soft word that names a kind
	year    int16
	uhd     bool
	single  bool    // one letter is the whole question: a beginning, hardly ever a word
	dropped bool    // left out of a corrected question
	guess   []guess // instead of lo and hi, when correcting
}

const none = ^uint32(0)

// query is a parsed question.
type query struct {
	terms  []term
	folded string
	core   int    // words that must match
	glue   uint32 // hash of those words run together
}

// soft words describe a wish rather than a name.
var softWords = map[string]uint8{
	"tonight": 0, "today": 0, "now": 0, "live": 0, "watch": 0, "game": 1 << Event, "match": 1 << Event, "v": 0,
	"movie": 1 << Film, "movies": 1 << Film, "film": 1 << Film, "films": 1 << Film,
	"show": 1 << Show, "series": 1 << Show, "season": 1 << Show, "episode": 1 << Show,
	"channel": 1 << Channel, "hd": 0, "fhd": 0, "sd": 0, "hevc": 0, "1080p": 0, "720p": 0,
}

func (x *Index) parse(q string) query {
	out := query{folded: text.Fold(q)}
	words := strings.Fields(out.folded)
	if len(words) > 12 {
		words = words[:12]
	}
	for _, w := range words {
		t := term{text: w, exact: none}
		t.lo, t.hi = x.prefix(w)
		if t.lo < t.hi && x.dict[t.lo] == w {
			t.exact = t.lo
		}
		t.single = len(out.folded) == 1
		if text.Article(w) {
			t.soft = true
		}
		if k, ok := softWords[w]; ok {
			t.soft, t.kinds = true, k
		}
		if (w == "4k" || w == "uhd") && len(words) > 0 {
			t.soft, t.uhd = true, true
		}
		if len(w) == 4 && (w[:2] == "19" || w[:2] == "20") {
			if y, err := strconv.Atoi(w); err == nil {
				t.year = int16(y)
			}
		}
		out.terms = append(out.terms, t)
	}
	hard := 0
	for _, t := range out.terms {
		if !t.soft {
			hard++
		}
	}
	if hard == 0 { // "the", "the now": then they are the name
		for i := range out.terms {
			if !out.terms[i].uhd {
				out.terms[i].soft, out.terms[i].kinds = false, 0
				hard++
			}
		}
	}
	out.core = hard
	var b strings.Builder
	for i := range out.terms {
		if t := &out.terms[i]; !t.soft {
			b.WriteString(t.text)
		}
	}
	out.glue = hash(b.String())
	return out
}

// prefix returns the ids of the words that begin with p.
func (x *Index) prefix(p string) (lo, hi uint32) {
	l, _ := slices.BinarySearch(x.dict, p)
	// The first word past the range: p with its last byte raised.
	h := len(x.dict)
	b := []byte(p)
	for i := len(b) - 1; i >= 0; i-- {
		if b[i] < 0xff {
			b[i]++
			h, _ = slices.BinarySearch(x.dict, string(b[:i+1]))
			break
		}
	}
	return uint32(l), uint32(h)
}

// scratch is reused between queries; marks make clearing it unnecessary.
type scratch struct {
	entry []uint32 // round in which an entry was scored
	doc   []uint32 // round in which a document was counted
	round uint32
	held  []uint32 // question in which a document was counted as held back, once for all its rounds
	asked uint32
	best  [kinds + 2]top // programs keep three: on now, later, over
}

func newScratch(entries, docs int) *scratch {
	return &scratch{entry: make([]uint32, entries), doc: make([]uint32, docs), held: make([]uint32, docs)}
}

func (s *scratch) next() {
	s.round++
	if s.round == 0 { // wrapped after four billion queries
		clear(s.entry)
		clear(s.doc)
		s.round = 1
	}
}

// found is a candidate: a document through one of its names.
type found struct {
	score int32
	doc   int32
	entry int32
	why   Why
}

// top keeps the best few candidates of a group.
type top struct {
	hits  []found
	total int
}

const (
	later = kinds     // index of upcoming programs in scratch.best
	past  = kinds + 1 // and of those that are over
)

func (t *top) offer(f found, limit int) {
	for i := range t.hits {
		if t.hits[i].doc == f.doc {
			if f.score > t.hits[i].score {
				t.hits[i] = f
				t.settle(i)
			}
			return
		}
	}
	if len(t.hits) < limit {
		t.hits = append(t.hits, f)
	} else if last := &t.hits[len(t.hits)-1]; f.score > last.score || f.score == last.score && f.doc < last.doc {
		*last = f
	} else {
		return
	}
	t.settle(len(t.hits) - 1)
}

func (t *top) settle(i int) {
	for ; i > 0 && (t.hits[i].score > t.hits[i-1].score || t.hits[i].score == t.hits[i-1].score && t.hits[i].doc < t.hits[i-1].doc); i-- {
		t.hits[i], t.hits[i-1] = t.hits[i-1], t.hits[i]
	}
}

func (s *scratch) hits() int {
	n := 0
	for i := range s.best {
		n += len(s.best[i].hits)
	}
	return n
}

// run is one query on its way through the index.
type run struct {
	x                  *Index
	s                  *scratch
	o                  Options
	limit              int
	now                int64
	langs              uint64
	hidden             int
	cost               int32           // taken off every score of a corrected query
	uhd, hdr, surround bool            // what it has to have
	every              map[int32]found // all of the kind Options.Every names, the best of each
}

// Query answers q.
func (x *Index) Query(q string, o Options) Results {
	if o.Limit <= 0 {
		o.Limit = 8
	}
	if o.Now.IsZero() {
		o.Now = time.Now()
	}
	q, hdr, surround := format(q)
	p := x.parse(q)
	if len(p.terms) == 0 && !hdr && !surround {
		return Results{}
	}
	s := x.scratch.Get().(*scratch)
	defer x.scratch.Put(s)
	if s.asked++; s.asked == 0 { // wrapped
		clear(s.held)
		s.asked = 1
	}
	for i := range s.best {
		s.best[i].hits, s.best[i].total = s.best[i].hits[:0], 0
	}
	r := &run{x: x, s: s, o: o, limit: o.Limit, now: o.Now.Unix(), langs: x.home, hdr: hdr, surround: surround}
	if o.Every != nil {
		r.every = map[int32]found{}
	}
	r.uhd = slices.ContainsFunc(p.terms, func(t term) bool { return t.uhd })
	if o.Languages != nil {
		r.langs = 0
		for _, l := range o.Languages {
			if b, ok := x.lang[l]; ok {
				r.langs |= 1 << b
			}
		}
	}
	s.next()
	fixed := ""
	if (hdr || surround) && !slices.ContainsFunc(p.terms, func(t term) bool { return !t.uhd }) {
		r.all()
		return r.results(fixed)
	}
	r.number(p)
	r.scan(p)
	r.initials(p)
	if s.hits() < 3 {
		fixed = r.closer(p)
	}
	return r.results(fixed)
}

var formatWord = regexp.MustCompile(`(?i)(^|\s)(hdr(?:10\+?)?|5\.1|7\.1)(\s|$)`)

// format takes "hdr" and "5.1" out of a question: they say what is wanted, not what it is called.
func format(q string) (rest string, hdr, surround bool) {
	for {
		m := formatWord.FindStringSubmatchIndex(q)
		if m == nil {
			return q, hdr, surround
		}
		if q[m[4]] == 'h' || q[m[4]] == 'H' {
			hdr = true
		} else {
			surround = true
		}
		q = strings.TrimSpace(q[:m[0]] + " " + q[m[1]:])
	}
}

// all takes all titles, for a question that names none: "hdr".
func (r *run) all() {
	for i := range r.x.entries {
		e := &r.x.entries[i]
		if d := &r.x.docs[e.doc]; e.field == ownName && (d.kind == Film || d.kind == Show) {
			r.take(int32(i), 440+int32(d.static), ByName)
		}
	}
}

// number finds the channel whose number was typed.
func (r *run) number(p query) {
	if len(p.terms) != 1 || len(p.folded) > 4 {
		return
	}
	if d, ok := r.x.numbers[p.folded]; ok && r.o.Only.has(d) {
		s := &r.s.best[Channel]
		s.offer(found{score: 1150, doc: d, entry: -1, why: ByNumber}, r.limit)
		r.collect(Channel, found{score: 1150, doc: d, entry: -1, why: ByNumber})
		if r.s.doc[d] != r.s.round {
			r.s.doc[d] = r.s.round
			s.total++
		}
	}
}

func (r *run) initials(p query) {
	if len(p.terms) != 1 || len(p.folded) < 3 {
		return
	}
	pts := int32(640)
	for i := range r.s.best {
		if h := r.s.best[i].hits; len(h) > 0 && h[0].score >= 1000 {
			pts = 300 // NBC is a channel before it is anyone's initials
		}
	}
	for _, e := range r.x.initial[p.folded] {
		d := &r.x.docs[r.x.entries[e].doc]
		edge := int32(0)
		if d.static >= 35 { // only well-known names go by their initials
			edge = 60
		}
		r.take(e, pts+edge+int32(d.static), ByLetter)
	}
}

// scan scores every name that has all the words.
func (r *run) scan(p query) {
	x := r.x
	// Start from the rarest word and check the rest against each name's few words.
	drive, least := -1, uint32(0)
	for i := range p.terms {
		t := &p.terms[i]
		if t.soft || t.year != 0 && p.core > 1 {
			continue
		}
		n := t.postings(x)
		if drive < 0 || n < least {
			drive, least = i, n
		}
	}
	if drive < 0 {
		if p.terms[0].uhd { // "4k" alone
			for _, e := range x.uhd {
				r.score(e, p)
			}
		}
		return
	}
	t := &p.terms[drive]
	if t.guess != nil {
		for _, g := range t.guess {
			r.walk(g.lo, g.hi, p)
		}
		return
	}
	if least > tooMany && r.o.Every == nil && r.shortcut(t, p) {
		return
	}
	r.walk(t.lo, t.hi, p)
}

func (t *term) postings(x *Index) uint32 {
	if t.guess == nil {
		return x.starts[t.hi] - x.starts[t.lo]
	}
	n := uint32(0)
	for _, g := range t.guess {
		n += x.starts[g.hi] - x.starts[g.lo]
	}
	return n
}

func (r *run) walk(lo, hi uint32, p query) {
	for _, e := range r.x.posts[r.x.starts[lo]:r.x.starts[hi]] {
		if r.s.entry[e] != r.s.round {
			r.s.entry[e] = r.s.round
			r.score(e, p)
		}
	}
}

// How well one typed word meets one word of a name.
const (
	begins = 2
	equals = 3
)

func (t *term) meets(id uint32) (grade int32, cost int32) {
	if t.guess != nil {
		for i := range t.guess {
			if g := &t.guess[i]; id >= g.lo && id < g.hi {
				return equals, g.cost
			}
		}
		return 0, 0
	}
	if id == t.exact && !t.single {
		return equals, 0
	}
	if id >= t.lo && id < t.hi {
		return begins, 0
	}
	return 0, 0
}

// score rates one name against the whole question.
func (r *run) score(i int32, p query) {
	x := r.x
	e := &x.entries[i]
	if e.field == rawName && !r.o.All {
		return
	}
	d := &x.docs[e.doc]
	words := x.words[e.at : e.at+int32(e.n)]
	var (
		pts      int32
		matched  int32 // words of the name that were typed in full
		begun    int32 // and only begun
		outside  int32 // found in the extra words
		inOrder  = true
		opened   = false
		last     = int32(-1)
		cost     int32
		articles int32
	)
	for k := range p.terms {
		t := &p.terms[k]
		grade, at, c := int32(0), int32(-1), int32(0)
		for j, id := range words {
			g, gc := t.meets(id)
			// The next word in order beats an earlier twin: "New York, New York".
			if g > grade || g == grade && g > 0 && at <= last && int32(j) > last && j < int(e.name) {
				grade, at, c = g, int32(j), gc
				if g == equals && int32(j) == last+1 {
					break
				}
			}
		}
		if grade == 0 {
			switch {
			case t.year != 0 && d.year == t.year:
				pts += 60
				continue
			case t.uhd:
				if !d.uhd {
					return
				}
				continue
			case t.soft:
				if t.kinds != 0 {
					if t.kinds&(1<<d.kind) == 0 {
						pts -= 60
					} else {
						pts += 30
					}
				} else if !text.Article(t.text) {
					pts -= 40 // "Harbor Tonight" beats "Harbor" for "harbor tonight"
				}
				continue
			}
			return
		}
		cost += c
		if inside := int32(e.name + e.front + e.forms); at >= inside {
			outside++
			if grade == begins {
				begun++
			}
			continue
		} else if at >= int32(e.name) { // another form of a word of the name
			if at < int32(e.name+e.front) && last < 0 {
				opened = true
			}
			if grade == equals {
				matched++
			} else {
				begun++
			}
			continue
		}
		if t.soft && text.Article(t.text) {
			articles++
		} else if grade == equals {
			matched++
		} else {
			begun++
		}
		if at <= last {
			inOrder = false
		}
		last = at
	}
	core := int32(e.core)
	switch {
	case e.glue == p.glue && outside == 0 && cost == 0 || outside == 0 && begun == 0 && matched >= max(core, 1) && (core > 0 || matched == int32(e.name)):
		pts += 1000 // the whole name, however it is spaced
		if p.terms[0].single {
			pts -= 350 // "m" is on its way to a longer word
		}
	case p.core == 0 && matched+begun+outside == 0:
		pts += 440 // "4k" alone asks for a kind of picture, not a name
	case outside == 0 && core == 0 && articles > 0:
		pts += 700
	case matched+begun == 0 && outside == 0:
		return // articles alone matched
	default:
		pts += 440
		if begun == 0 {
			pts += 110
		}
		if inOrder && outside == 0 && (opened || r.opens(e, words, p)) {
			pts += 170 // the name begins as typed
		} else if inOrder {
			pts += 20
		}
		if outside > 0 {
			pts -= 60
		}
		if left := core - matched - begun; left > 0 {
			pts -= min(left*9, 63)
		}
	}
	why := ByName
	switch e.field {
	case otherName:
		pts -= 50
		why = ByOther
	case rawName:
		pts -= 220
		why = ByRaw
	}
	if cost > 0 || r.cost > 0 {
		pts -= cost + r.cost
		why = ByGuess
	}
	pts += int32(d.static)
	r.take(i, pts, why)
}

// opens reports whether the first word that counts in the name is the first typed.
func (r *run) opens(e *entry, words []uint32, p query) bool {
	k := 0
	for k < len(p.terms)-1 && p.terms[k].soft {
		k++
	}
	for j := range int(e.name) {
		if g, _ := p.terms[k].meets(words[j]); g > 0 {
			return true
		}
		if !text.Article(r.x.dict[words[j]]) {
			return false
		}
	}
	return false
}

// kindEdge settles near ties between kinds: a channel is one press from playing.
var kindEdge = [kinds]int32{Channel: 45, Event: 20, Film: 0, Show: 5, Program: -95, Person: -140}

const (
	onNowEdge    = 50  // a program that can be watched this minute
	overEdge     = -30 // one that has been on and can still be played
	upcomingEdge = -90 // one that is only a reminder away
	loopEdge     = -60 // a channel that plays The Harbor all day is not The Harbor
)

// take files a scored name under its document, unless the person may not see it or
// it is held back.
func (r *run) take(i, pts int32, why Why) {
	x, s := r.x, r.s
	e := &x.entries[i]
	d := &x.docs[e.doc]
	if !r.o.Only.has(e.doc) {
		return
	}
	if r.hdr || r.surround || r.uhd && r.o.Has != nil {
		if d.kind != Film && d.kind != Show {
			if r.hdr || r.surround {
				return
			}
		} else if r.o.Has == nil {
			return
		} else if uhd, hdr, surround := r.o.Has(d.ref); r.uhd && !uhd || r.hdr && !hdr || r.surround && !surround {
			return
		}
	}
	pts += kindEdge[d.kind]
	held := d.held &^ otherLanguage
	if (d.kind == Film || d.kind == Show || d.kind == Person) && r.langs != 0 && d.langs&r.langs == 0 {
		held |= otherLanguage
	}
	if r.o.Holds != nil && (d.kind == Channel || d.kind == Film || d.kind == Show) && r.o.Holds(d.kind, d.ref) {
		held |= otherLanguage
	}
	if held&slotChannel != 0 && pts >= 950 {
		held &^= slotChannel // "ESPN+ 136" in full means that very slot
	}
	first := s.doc[e.doc] != s.round
	if held != 0 {
		if !r.o.All {
			if s.held[e.doc] != s.asked && held&(slotChannel|leftover) == 0 && d.kind != Person && d.kind != Program {
				s.held[e.doc] = s.asked
				r.hidden++
			}
			return
		}
		pts -= 150
	}
	kind := d.kind
	switch kind {
	case Channel:
		if x.channels[d.ref].Type == model.Loop {
			pts += loopEdge
		}
	case Event:
		pts += r.eventEdge(d.ref)
	case Program:
		on, next, foreign := r.airs(d.ref)
		if foreign && !on && !next && s.held[e.doc] != s.asked { // only on channels in another language: there is a way to it
			s.held[e.doc] = s.asked
			r.hidden++
		}
		if on {
			f := found{score: pts + onNowEdge, doc: e.doc, entry: i, why: why}
			s.best[Program].offer(f, r.limit)
			if first {
				s.best[Program].total++
			}
		}
		if next {
			s.best[later].offer(found{score: pts + upcomingEdge, doc: e.doc, entry: i, why: why}, r.limit)
			if first {
				s.best[later].total++
			}
		}
		if r.was(d.ref) {
			s.best[past].offer(found{score: pts + overEdge, doc: e.doc, entry: i, why: why}, r.limit)
			if first {
				s.best[past].total++
			}
		}
		s.doc[e.doc] = s.round
		return
	}
	s.best[kind].offer(found{score: pts, doc: e.doc, entry: i, why: why}, r.limit)
	r.collect(kind, found{score: pts, doc: e.doc, entry: i, why: why})
	if first {
		s.doc[e.doc] = s.round
		s.best[kind].total++
	}
}

// collect keeps every hit of the kind that is asked for in full.
func (r *run) collect(kind Kind, f found) {
	if r.o.Every == nil || *r.o.Every != kind {
		return
	}
	if had, ok := r.every[f.doc]; !ok || f.score > had.score {
		r.every[f.doc] = f
	}
}

// was reports whether a program has been on, on a channel they follow, in a way that can still be played.
func (r *run) was(i int32) bool {
	if r.o.Replay == nil {
		return false
	}
	list := r.x.programs[i].on
	k, _ := slices.BinarySearchFunc(list, r.now+1, func(a airing, t int64) int { return cmp.Compare(a.start, t) })
	for j := k - 1; j >= 0 && list[j].start > r.now-oldest; j-- {
		if a := list[j]; a.stop <= r.now && r.follows(a.channel) && r.o.Replay(r.x.channels[a.channel].Key, a.start, a.stop) {
			return true
		}
	}
	return false
}

// oldest is as far back as anything can be played again: the longest a guide is carried.
const oldest = 8 * 24 * 3600

// eventEdge lifts what is on or about to start, and lets the far future sink.
func (r *run) eventEdge(i int32) int32 {
	e := &r.x.events[i]
	if e.Start.IsZero() {
		return -20
	}
	in := e.Start.Unix() - r.now
	switch {
	case in <= 0 && e.Stop.Unix() > r.now:
		return 130
	case in <= 0:
		return -60
	case in < 6*3600:
		return 110
	case in < 24*3600:
		return 80
	case in < 72*3600:
		return 40
	}
	return 0
}

// longest is the longest a program is expected to run.
const longest = 8 * 3600

// airs reports whether a program is on now and whether it comes later, and whether it does so on a
// channel that is held back for its language.
func (r *run) airs(i int32) (on, next, foreign bool) {
	open := func(channel int32) bool {
		ok := r.follows(channel)
		foreign = foreign || !ok && r.open(channel)
		return ok
	}
	list := r.x.programs[i].on
	k, _ := slices.BinarySearchFunc(list, r.now+1, func(a airing, t int64) int { return cmp.Compare(a.start, t) })
	for j := k - 1; j >= 0 && list[j].start > r.now-longest; j-- {
		if list[j].stop > r.now && open(list[j].channel) {
			on = true
			break
		}
	}
	for j := k; j < len(list); j++ {
		if open(list[j].channel) {
			return on, true, foreign
		}
	}
	return on, false, foreign
}

// follows reports whether a channel they may tune to is also in a language they follow.
func (r *run) follows(channel int32) bool {
	return r.open(channel) && (r.o.All || r.o.Holds == nil || !r.o.Holds(Channel, channel))
}

// open reports whether the person may tune to a channel.
func (r *run) open(channel int32) bool {
	return r.o.Only.has(channel) && (r.o.All || r.x.docs[channel].held == 0)
}

// same reports whether an entry is the folded form of a name.
func (r *run) same(i int32, name string) bool {
	e := &r.x.entries[i]
	words := strings.Fields(text.Fold(name))
	if len(words) != int(e.name) {
		return false
	}
	for j, w := range words {
		if r.x.dict[r.x.words[int(e.at)+j]] != w {
			return false
		}
	}
	return true
}

func slug(name string) string { return text.Slug(text.Fold(name)) }
