package search

// A letter or two match a third of the catalog, and nobody reads past the first
// screen of it. For those the index keeps the best known names of each beginning,
// so the first keystroke costs no more than the tenth.

const (
	letters  = 36
	pairs    = letters + letters*letters // one letter, then two
	keep     = 96                        // names kept per beginning and kind
	tooMany  = 5000                      // postings that make a word worth a shortcut
	notShort = -1
)

type short struct {
	names [pairs][kinds][]int32 // entries, best known first
	docs  [pairs][kinds]int32   // how many documents there are in all
	held  [pairs]int32          // and how many are held back
}

// slotOf turns a beginning of one or two plain letters into its place.
func slotOf(a, b byte, two bool) int {
	x := letterOf(a)
	if x < 0 {
		return notShort
	}
	if !two {
		return x
	}
	y := letterOf(b)
	if y < 0 {
		return notShort
	}
	return letters + x*letters + y
}

func letterOf(c byte) int {
	switch {
	case c >= 'a' && c <= 'z':
		return int(c - 'a')
	case c >= '0' && c <= '9':
		return int(c-'0') + 26
	}
	return notShort
}

// shorten builds the lists for what one person may see.
func (x *Index) shorten(m *Mask) *short {
	s := &short{}
	// Best known first, by counting: static ranks run from 0 to 199.
	var at [201]int32
	rank := func(i int) int32 { return 199 - int32(min(max(x.docs[x.entries[i].doc].static, 0), 199)) }
	for i := range x.entries {
		at[rank(i)+1]++
	}
	for i := 1; i < len(at); i++ {
		at[i] += at[i-1]
	}
	order := make([]int32, len(x.entries))
	for i := range x.entries {
		r := rank(i)
		order[at[r]] = int32(i)
		at[r]++
	}
	for _, i := range order {
		e := &x.entries[i]
		d := &x.docs[e.doc]
		if e.field == rawName || !m.has(e.doc) {
			continue
		}
		var seen [16]int
		n := 0
		for _, id := range x.words[e.at : e.at+int32(e.name+e.front+e.forms)] {
			w := x.dict[id]
			for _, k := range [2]int{slotOf(w[0], 0, false), slotTwo(w)} {
				if k < 0 || within(seen[:n], k) {
					continue
				}
				if n < len(seen) {
					seen[n] = k
					n++
				}
				if d.held != 0 {
					if d.held&^(otherLanguage|otherCountry) == 0 {
						s.held[k]++
					}
					continue
				}
				if e.field == ownName {
					s.docs[k][d.kind]++
				}
				if l := s.names[k][d.kind]; len(l) < keep {
					s.names[k][d.kind] = append(l, i)
				}
			}
		}
	}
	return s
}

func slotTwo(w string) int {
	if len(w) < 2 {
		return notShort
	}
	return slotOf(w[0], w[1], true)
}

func within(l []int, k int) bool {
	for _, x := range l {
		if x == k {
			return true
		}
	}
	return false
}

// shortcut answers a very common beginning from the lists. It reports false when
// the lists cannot: everything is asked for, or other languages than the
// household's, or too little came of it.
func (r *run) shortcut(t *term, p query) bool {
	if r.o.All || t.guess != nil || r.langs != r.x.home {
		return false
	}
	s := r.x.short
	if r.o.Only != nil {
		s = r.o.Only.short
	}
	k := slotTwo(t.text)
	if len(t.text) == 1 {
		k = slotOf(t.text[0], 0, false)
	}
	if k < 0 {
		return false
	}
	if t.exact != none { // the short word itself: "It", "Up", "Us"
		if n := r.x.starts[t.exact+1] - r.x.starts[t.exact]; n <= tooMany {
			r.walk(t.exact, t.exact+1, p)
		}
	}
	for kind := range s.names[k] {
		for _, e := range s.names[k][kind] {
			if r.s.entry[e] != r.s.round {
				r.s.entry[e] = r.s.round
				r.score(e, p)
			}
		}
	}
	if r.s.hits() < r.limit {
		return false
	}
	if len(p.terms) == 1 && len(t.text) <= 2 {
		for kind := range s.docs[k] {
			b := &r.s.best[kind]
			b.total = max(b.total, int(s.docs[k][kind]))
		}
		r.hidden = max(r.hidden, int(s.held[k]))
	}
	return true
}
