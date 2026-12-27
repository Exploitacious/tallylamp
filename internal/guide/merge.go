package guide

// Row says what the listings of one channel are made of.
type Row struct {
	ID    string // what the channel goes by in the merged guide
	Own   string // its id in the provider's guide; "" when that has nothing for it
	Extra string // its id in the extra guide; "" keeps the provider's as they are
	Shift int64  // seconds to add to the extra guide's times: another coast's feed
	Move  int64  // and seconds to add to all of it, because somebody said so
}

const (
	gapLeast  = 5 * 60 // shorter holes stay holes
	pieceSize = 5 * 60 // and shorter leftovers of a program are not worth a line
)

// Merge puts two sets of listings together. A channel with an extra guide follows it over
// everything it covers, and the provider's own listings fill what it leaves open, before,
// after and in between; no two programs of a channel overlap. Most channels need no
// filling, and share their programs with the guide they came from.
func Merge(own, extra *Guide, rows []Row) *Guide {
	chans := make([]*channel, 0, len(rows))
	for _, r := range rows {
		c := &channel{id: r.ID}
		base := own.progs(r.Own)
		if c.progs = shifted(extra.progs(r.Extra), r.Shift); len(c.progs) == 0 {
			c.progs = base
		} else if len(base) > 0 {
			c.progs = fill(c.progs, base)
		}
		c.progs = shifted(c.progs, r.Move)
		chans = append(chans, c)
	}
	return newGuide(chans, Stats{})
}

func shifted(p []prog, by int64) []prog {
	if by == 0 || len(p) == 0 {
		return p
	}
	out := make([]prog, len(p))
	for i := range p {
		out[i] = p[i]
		out[i].start += by
		out[i].stop += by
	}
	return out
}

// fill puts programs of base into the holes of main. It returns main itself when there
// is nothing to put in.
func fill(main, base []prog) []prog {
	var out []prog
	used := 0 // of main, copied to out
	hole := func(at int, from, to int64) {
		if to-from < gapLeast {
			return
		}
		for _, p := range overlap(base, from, to) {
			whole := p.stop - p.start
			// A program the other guide has too, with slightly different times.
			if (p.start < from && at > 0 && same(&main[at-1], &p)) || (p.stop > to && at < len(main) && same(&main[at], &p)) {
				continue
			}
			p.start, p.stop = max(p.start, from), min(p.stop, to)
			if n := p.stop - p.start; n < pieceSize || n*2 < whole {
				continue
			}
			out = append(append(out, main[used:at]...), p)
			used = at
		}
	}
	const always = 1 << 60
	hole(0, -always, main[0].start)
	for i := 1; i < len(main); i++ {
		hole(i, main[i-1].stop, main[i].start)
	}
	hole(len(main), main[len(main)-1].stop, always)
	if out == nil {
		return main
	}
	return append(out, main[used:]...)
}

func same(a, b *prog) bool { return a.title == b.title || fold(a.title) == fold(b.title) }
