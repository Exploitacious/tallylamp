package search

import (
	"cmp"
	"maps"
	"slices"
	"strings"
)

// guess is a range of words close to a typed one.
type guess struct {
	lo, hi uint32
	cost   int32
	full   bool // the whole word is close, not just its beginning
}

const (
	oneOff    = 200  // points for each letter that had to be changed
	maxGuess  = 48   // nearest words tried for one typed word
	maxBegins = 6000 // names behind the beginnings tried
)

// edits is how many letters may be off in a word: none below four, one from four,
// two from eight.
func edits(w string) int {
	switch {
	case len(w) >= 8:
		return 2
	case len(w) >= 4:
		return 1
	}
	return 0
}

// closer answers when hardly anything matched as typed: words run together or
// apart ("spiderman", "spider man"), then letters off. It returns the question it
// answered instead when nothing at all matched the original.
func (r *run) closer(p query) string {
	nothing := r.s.hits() == 0
	r.cost = 30
	if q, ok := r.x.respace(p); ok {
		r.s.next()
		r.keepCounted()
		r.scan(q)
	}
	if r.s.hits() > 0 && !nothing || len(p.terms) > 6 {
		return ""
	}
	if r.s.hits() >= 3 {
		return ""
	}
	r.cost = 0
	fuzzy := p
	fuzzy.terms = slices.Clone(p.terms)
	// Words no name contains are the likely mistakes. When every word exists but
	// never together, each is doubted in turn.
	for _, k := range [...]int{1, 2} {
		doubted := 0
		for i := range fuzzy.terms {
			t := &fuzzy.terms[i]
			if t.soft || t.exact != none || t.lo < t.hi && i < len(fuzzy.terms)-1 && t.hi-t.lo > 3 {
				continue
			}
			if edits(t.text) == 0 { // "teh": too short to correct, too odd to insist on
				if t.lo == t.hi && fuzzy.core > 1 {
					t.soft, t.dropped = true, true
				}
				continue
			}
			if g := r.x.near(t.text, i == len(fuzzy.terms)-1, k); len(g) > 0 {
				t.guess = g
				doubted++
			}
		}
		if doubted > 0 || len(fuzzy.terms) > 1 {
			r.s.next()
			r.keepCounted()
			r.scan(fuzzy)
		}
		if r.s.hits() > 0 {
			break
		}
	}
	if r.s.hits() == 0 {
		for i := range p.terms {
			if p.terms[i].soft {
				continue
			}
			one := p
			one.terms = slices.Clone(p.terms)
			if edits(p.terms[i].text) == 0 { // "dune part tow": do without the short one
				if one.terms[i].soft, one.terms[i].dropped = true, true; p.core < 2 {
					continue
				}
			} else if one.terms[i].guess = r.x.near(p.terms[i].text, i == len(p.terms)-1, 1); one.terms[i].guess == nil {
				continue
			}
			r.s.next()
			r.scan(one)
			fuzzy = one
			if r.s.hits() > 0 {
				break
			}
		}
	}
	if !nothing || r.s.hits() == 0 {
		return ""
	}
	return r.wording(fuzzy)
}

// keepCounted marks what earlier passes found, so that it is not counted again.
func (r *run) keepCounted() {
	for i := range r.s.best {
		for _, h := range r.s.best[i].hits {
			r.s.doc[h.doc] = r.s.round
		}
	}
}

// respace tries two typed words as one, or one as two.
func (x *Index) respace(p query) (query, bool) {
	for i := 1; i < len(p.terms); i++ {
		a, b := &p.terms[i-1], &p.terms[i]
		if text := a.text + b.text; len(text) >= 4 {
			if lo, hi := x.prefix(text); lo < hi && (i == len(p.terms)-1 || x.dict[lo] == text) {
				q := p
				q.terms = slices.Clone(p.terms[:i-1])
				q.terms = append(q.terms, x.term(text))
				q.terms = append(q.terms, p.terms[i+1:]...)
				return q, true
			}
		}
	}
	for i := range p.terms {
		w := p.terms[i].text
		if len(w) < 5 || p.terms[i].soft {
			continue
		}
		best, weight := 0, uint32(0)
		for k := 2; k <= len(w)-2; k++ {
			lo, hi := x.prefix(w[:k])
			lo2, hi2 := x.prefix(w[k:])
			if lo >= hi || x.dict[lo] != w[:k] || lo2 >= hi2 || x.dict[lo2] != w[k:] && i < len(p.terms)-1 {
				continue
			}
			// The likelier split is the one of two common words.
			if n := min(x.starts[lo+1]-x.starts[lo], x.starts[hi2]-x.starts[lo2]); n > weight {
				best, weight = k, n
			}
		}
		if best > 0 {
			q := p
			q.terms = slices.Clone(p.terms[:i])
			q.terms = append(q.terms, x.term(w[:best]), x.term(w[best:]))
			q.terms = append(q.terms, p.terms[i+1:]...)
			q.core++
			return q, true
		}
	}
	return p, false
}

func (x *Index) term(w string) term {
	t := term{text: w, exact: none}
	t.lo, t.hi = x.prefix(w)
	if t.lo < t.hi && x.dict[t.lo] == w {
		t.exact = t.lo
	}
	return t
}

// near finds the words within reach of a typed one: missing, extra, wrong or
// swapped letters. The dictionary is sorted, so words with a common beginning
// share the work; a beginning already too far off rules out all of them. With
// open set the typed word may be unfinished.
func (x *Index) near(w string, open bool, k int) []guess {
	if k = min(k, edits(w)); k == 0 || len(w) > 30 {
		return nil
	}
	for i := range len(w) {
		if w[i] >= 0x80 {
			return nil // letters of other scripts are several bytes each
		}
	}
	f := &finder{x: x, w: w, k: k, open: open && len(w) >= 5}
	f.rows[0] = make([]int8, len(w)+1)
	for i := range f.rows[0] {
		f.rows[0][i] = int8(i)
	}
	f.down(0, uint32(len(x.dict)), 0)
	for i := range f.out { // people rarely miss the first letter
		if x.dict[f.out[i].lo][0] != w[0] {
			f.out[i].cost += 45
		}
	}
	slices.SortFunc(f.out, func(a, b guess) int {
		return cmp.Or(cmp.Compare(a.cost, b.cost), -cmp.Compare(btoi(a.full), btoi(b.full)), -cmp.Compare(x.starts[a.hi]-x.starts[a.lo], x.starts[b.hi]-x.starts[b.lo]))
	})
	var out []guess
	names := uint32(0)
	for _, g := range f.out {
		n := x.starts[g.hi] - x.starts[g.lo]
		if len(out) == maxGuess {
			break
		}
		if names += n; !g.full && names > maxBegins {
			continue
		}
		out = append(out, g)
	}
	return out
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

type finder struct {
	x    *Index
	w    string
	k    int
	open bool
	rows [40][]int8 // rows[d][i]: edits between the first d letters of a word and i of w
	best [40]int8   // the least in each row
	path [40]byte
	out  []guess
}

// down explores the words of [lo, hi), which share their first d letters.
func (f *finder) down(lo, hi uint32, d int) {
	n := len(f.w)
	dict := f.x.dict
	// Words that end here.
	for lo < hi && len(dict[lo]) == d {
		if e := int(f.rows[d][n]); e <= f.k {
			f.out = append(f.out, guess{lo: lo, hi: lo + 1, cost: int32(e) * oneOff, full: true})
		}
		lo++
	}
	if d+1 >= len(f.rows) || d >= n+f.k {
		return
	}
	for lo < hi {
		c := dict[lo][d]
		// The end of the words with c in this place, by doubling steps.
		step, end := uint32(1), lo+1
		for end < hi && dict[end][d] == c {
			lo2 := end
			end = min(end+step, hi)
			step *= 2
			if end == hi || dict[end][d] != c {
				a, b := lo2, end
				for a < b {
					m := (a + b) / 2
					if dict[m][d] == c {
						a = m + 1
					} else {
						b = m
					}
				}
				end = a
				break
			}
		}
		f.step(lo, end, d, c)
		lo = end
	}
}

func (f *finder) step(lo, hi uint32, d int, c byte) {
	n := len(f.w)
	if f.rows[d+1] == nil {
		f.rows[d+1] = make([]int8, n+1)
	}
	prev, row := f.rows[d], f.rows[d+1]
	f.path[d] = c
	row[0] = int8(d + 1)
	least := row[0]
	for i := 1; i <= n; i++ {
		v := prev[i-1]
		if f.w[i-1] != c {
			v = min(v, prev[i], row[i-1]) + 1
			if d > 0 && i > 1 && f.w[i-1] == f.path[d-1] && f.w[i-2] == c { // swapped
				v = min(v, f.rows[d-1][i-2]+1)
			}
		} else {
			v = min(v, prev[i]+1, row[i-1]+1)
		}
		row[i] = v
		least = min(least, v)
	}
	f.best[d+1] = least
	// Too far off already; only a swap reaches back past this row.
	if int(least) > f.k && int(f.best[d])+1 > f.k {
		return
	}
	if e := int(row[n]); f.open && e <= f.k && e > 0 && hi-lo > 1 {
		f.out = append(f.out, guess{lo: lo, hi: hi, cost: int32(e)*oneOff + 60})
	}
	f.down(lo, hi, d+1)
}

// wording says what was searched instead: each corrected word as the best answer
// spells it.
func (r *run) wording(p query) string {
	var best *found
	for i := range r.s.best {
		if h := r.s.best[i].hits; len(h) > 0 && h[0].entry >= 0 && (best == nil || h[0].score > best.score) {
			best = &h[0]
		}
	}
	if best == nil {
		return ""
	}
	e := &r.x.entries[best.entry]
	words := make([]string, 0, len(p.terms))
	for i := range p.terms {
		t := &p.terms[i]
		if t.dropped {
			continue
		}
		w := t.text
		if t.guess != nil {
			least := int32(1 << 30)
			for _, id := range r.x.words[e.at : e.at+int32(e.n)] {
				if g, c := t.meets(id); g > 0 && c < least {
					least, w = c, r.x.dict[id]
				}
			}
		}
		words = append(words, w)
	}
	if s := strings.Join(words, " "); s != p.folded {
		return s
	}
	return ""
}

// results turns the best candidates into answers.
func (r *run) results(fixed string) Results {
	out := Results{Fixed: fixed, Hidden: r.hidden}
	ids := [kinds + 2]string{Channel: "channels", Event: "events", Film: "films", Show: "shows", Program: "on-now", Person: "people", later: "upcoming", past: "past"}
	for i := range r.s.best {
		b := &r.s.best[i]
		best, whole := b.hits, r.o.Every != nil && Kind(i) == *r.o.Every
		if r.o.Every != nil && !whole {
			continue
		}
		if whole {
			best = slices.SortedFunc(maps.Values(r.every), func(a, b found) int { return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(a.doc, b.doc)) })
		}
		if len(best) == 0 {
			continue
		}
		g := Group{ID: ids[i], Total: b.total, Hits: make([]Hit, 0, len(best))}
		for _, f := range best {
			g.Hits = r.hit(g.Hits, f, Kind(i))
		}
		if !whole && len(g.Hits) > r.limit {
			g.Hits = g.Hits[:r.limit]
		}
		if len(g.Hits) == 0 {
			continue
		}
		g.Total = max(g.Total, len(g.Hits))
		out.Groups = append(out.Groups, g)
	}
	slices.SortStableFunc(out.Groups, func(a, b Group) int { return cmp.Compare(b.Hits[0].Score, a.Hits[0].Score) })
	if len(out.Groups) > 0 {
		out.Top = &out.Groups[0].Hits[0]
	}
	return out
}

func (r *run) hit(list []Hit, f found, group Kind) []Hit {
	x := r.x
	d := &x.docs[f.doc]
	h := Hit{Kind: d.kind, Score: int(f.score), Why: f.why}
	switch d.kind {
	case Channel:
		c := &x.channels[d.ref]
		h.Key, h.Title = c.Key, c.Name
		if f.why == ByOther && f.entry >= 0 {
			for _, a := range c.Aliases {
				if r.same(f.entry, a) {
					h.Match = a
					break
				}
			}
		}
	case Event:
		e := &x.events[d.ref]
		h.Key, h.Title = e.Key, e.Title
		if !e.Start.IsZero() {
			h.Start, h.Stop = e.Start.Unix(), e.Stop.Unix()
		}
	case Film, Show:
		t := &x.titles[d.ref]
		h.Key, h.Title = t.Key, t.Name
		if f.why == ByOther {
			for _, a := range t.Aliases {
				if r.same(f.entry, a) {
					h.Match = a
					break
				}
			}
		}
	case Person:
		p := &x.people[d.ref]
		h.Title = p.name
		h.Key = "p:" + slug(p.name)
		for _, t := range p.titles {
			if len(h.Titles) == 8 {
				break
			}
			if td := x.titled + t; r.o.Only.has(td) && (r.o.All || r.langs == 0 || x.docs[td].langs&r.langs != 0) {
				h.Titles = append(h.Titles, x.titles[t].Key)
			}
		}
	case Program:
		if group == past {
			return r.aired(list, h, &x.programs[d.ref])
		}
		return r.airings(list, h, &x.programs[d.ref], group == later)
	}
	return append(list, h)
}

// airings lists where a program is on, or on next: the best known channels first,
// at most three so that one rerun does not fill the shelf.
func (r *run) airings(list []Hit, h Hit, p *program, upcoming bool) []Hit {
	var pick []airing
	for _, a := range p.on {
		if on := a.start <= r.now && a.stop > r.now; on == upcoming || a.stop <= r.now || !r.follows(a.channel) {
			continue
		}
		if slices.ContainsFunc(pick, func(b airing) bool { return b.channel == a.channel }) {
			continue
		}
		if pick = append(pick, a); len(pick) == 40 {
			break
		}
	}
	h.Title = p.title
	slices.SortStableFunc(pick, func(a, b airing) int {
		if upcoming && max(a.start, b.start)-min(a.start, b.start) > 12*3600 {
			return cmp.Compare(a.start, b.start)
		}
		return cmp.Compare(r.x.channels[b.channel].Popular, r.x.channels[a.channel].Popular)
	})
	for i, a := range pick {
		if i == 3 || len(list) == r.limit {
			break
		}
		c := h
		c.Channel = r.x.channels[a.channel].Key
		c.Key, c.Start, c.Stop = c.Channel, a.start, a.stop
		c.Score -= i * 25
		list = append(list, c)
	}
	return list
}

// aired lists where a program was on that can still be played: the last time first, once a channel, three
// at most.
func (r *run) aired(list []Hit, h Hit, p *program) []Hit {
	h.Title = p.title
	var on []int32
	for i := len(p.on) - 1; i >= 0 && len(on) < 3 && len(list) < r.limit; i-- {
		a := p.on[i]
		if a.start <= r.now-oldest {
			break
		}
		if a.stop > r.now || slices.Contains(on, a.channel) || !r.follows(a.channel) || !r.o.Replay(r.x.channels[a.channel].Key, a.start, a.stop) {
			continue
		}
		c := h
		c.Channel = r.x.channels[a.channel].Key
		c.Key, c.Start, c.Stop = c.Channel, a.start, a.stop
		c.Score -= len(on) * 25
		on, list = append(on, a.channel), append(list, c)
	}
	return list
}
