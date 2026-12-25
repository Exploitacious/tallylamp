package origin

import (
	"bytes"
	"cmp"
	"compress/flate"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/bits"
	"slices"
	"strings"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// The file: a line that names the format, the number of rows, the sorted hashes as the steps
// between them (each a quotient in ones and some bits of remainder, which is as small as hashes
// get), and then, deflated, the languages with a space between, a byte of year and a byte of
// language for every row.

const (
	magic    = "tallylamp origins 1\n"
	mostRows = 4_000_000
)

// stepBits is how many bits of a step are written as they are: about those of the usual one.
func stepBits(rows int) int { return max(bits.Len(uint(1<<hashBits)/uint(rows+1))-1, 0) }

var errDamaged = errors.New("origin: the table of languages is damaged")

// Work is a film or a show with every name it goes by and the years it came out in.
type Work struct {
	Kind  model.TitleKind
	Names []string
	Years []int    // none: nobody says when
	Langs []string // two letters, the likeliest first; none: it may be English, which only makes others of its name and year doubtful
}

type row struct {
	hash uint32
	year uint8
}

// Pack makes the file of a table: the same works in the same order give the same bytes. Works that
// share a name and a year are in a language that all of them may be in.
func Pack(works []Work) ([]byte, error) {
	said := map[row][]string{} // what every work of a name and year may be in
	works = slices.Clone(works)
	slices.SortStableFunc(works, func(a, b Work) int { return min(len(b.Langs), 1) - min(len(a.Langs), 1) }) // the doubts last
	for _, w := range works {
		langs := w.Langs
		if slices.Contains(langs, "en") {
			langs = []string{"en"}
		}
		years := []uint8{}
		for _, y := range w.Years {
			if y -= firstYear; y > 0 && y < 255 && !slices.Contains(years, uint8(y)) {
				years = append(years, uint8(y))
			}
		}
		if len(years) == 0 {
			years = []uint8{0}
		}
		seen := map[uint32]bool{}
		for _, n := range w.Names {
			h := key(w.Kind, n)
			if h == key(w.Kind, "") || seen[h] {
				continue
			}
			seen[h] = true
			for _, y := range years {
				r := row{h, y}
				if old, ok := said[r]; ok && len(langs) == 0 {
					if !slices.Contains(old, "en") {
						said[r] = nil
					}
				} else if ok { // what both works may be in
					said[r] = slices.DeleteFunc(slices.Clone(old), func(l string) bool { return !slices.Contains(langs, l) })
				} else if len(langs) > 0 {
					said[r] = langs
				}
			}
		}
	}
	rows := make([]row, 0, len(said))
	names := map[string]int{}
	for r, l := range said {
		rows = append(rows, r)
		if len(l) > 0 {
			names[l[0]]++
		}
	}
	slices.SortFunc(rows, func(a, b row) int { return cmp.Or(cmp.Compare(a.hash, b.hash), cmp.Compare(a.year, b.year)) })
	langs := []string{""}
	for l := range names {
		langs = append(langs, l)
	}
	slices.SortFunc(langs[1:], func(a, b string) int { return cmp.Or(names[b]-names[a], strings.Compare(a, b)) })
	langs = langs[:min(len(langs), 256)] // the rest are in a film or two each: as good as unknown
	if len(rows) > mostRows {
		return nil, fmt.Errorf("origin: %d rows are more than the format holds", len(rows))
	}

	steps := bitWriter{k: stepBits(len(rows))}
	years, spoken := make([]byte, len(rows)), make([]byte, len(rows))
	last := uint32(0)
	for i, r := range rows {
		steps.put(r.hash - last)
		last = r.hash
		years[i] = r.year
		if l := said[r]; len(l) > 0 {
			spoken[i] = uint8(max(slices.Index(langs, l[0]), 0))
		}
	}
	var out bytes.Buffer
	out.WriteString(magic)
	out.Write(binary.AppendUvarint(nil, uint64(len(rows))))
	out.Write(binary.AppendUvarint(nil, uint64(len(steps.b))))
	out.Write(steps.b)
	z, err := flate.NewWriter(&out, flate.BestCompression)
	if err != nil {
		return nil, err
	}
	for _, b := range [][]byte{[]byte(strings.Join(langs, " ") + "\n"), years, spoken} {
		if _, err := z.Write(b); err != nil {
			return nil, err
		}
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// unpack reads what Pack wrote.
func unpack(s string) (*table, error) {
	s, ok := strings.CutPrefix(s, magic)
	if !ok {
		return nil, errDamaged
	}
	count := func() int {
		n, k := binary.Uvarint([]byte(s[:min(len(s), binary.MaxVarintLen64)]))
		if k <= 0 || n > 1<<30 {
			s = ""
			return -1
		}
		s = s[k:]
		return int(n)
	}
	n, size := count(), count()
	if n < 0 || n > mostRows || size < 0 || size > len(s) {
		return nil, errDamaged
	}
	t := &table{hash: make([]uint32, n)}
	steps, last := bitReader{s: s[:size], k: stepBits(n)}, uint32(0)
	for i := range t.hash {
		last += steps.next()
		t.hash[i] = last
	}
	if steps.bad {
		return nil, errDamaged
	}
	raw, err := io.ReadAll(io.LimitReader(flate.NewReader(strings.NewReader(s[size:])), int64(2*n+4096)))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errDamaged, err)
	}
	head, rest, ok := bytes.Cut(raw, []byte{'\n'})
	if !ok || len(rest) != 2*n {
		return nil, errDamaged
	}
	t.langs, t.year, t.lang = strings.Split(string(head), " "), rest[:n:n], rest[n:]
	if n > 0 && int(slices.Max(t.lang)) >= len(t.langs) {
		return nil, errDamaged
	}
	return t, nil
}

// bitWriter writes steps, lowest bit first.
type bitWriter struct {
	b []byte
	k int  // see stepBits
	n uint // bits in all
}

func (w *bitWriter) bit(on bool) {
	if w.n%8 == 0 {
		w.b = append(w.b, 0)
	}
	if on {
		w.b[w.n/8] |= 1 << (w.n % 8)
	}
	w.n++
}

func (w *bitWriter) put(step uint32) {
	for range step >> w.k {
		w.bit(true)
	}
	w.bit(false)
	for i := range w.k {
		w.bit(step>>i&1 != 0)
	}
}

type bitReader struct {
	s    string
	k    int
	have uint64
	n    int
	bad  bool // it ended too early
}

func (r *bitReader) next() uint32 {
	step := uint32(0)
	for {
		r.fill()
		if r.n == 0 {
			r.bad = true
			return 0
		}
		ones := min(bits.TrailingZeros64(^r.have), r.n)
		r.have, r.n = r.have>>ones, r.n-ones
		step += uint32(ones)
		if r.n > 0 {
			r.have, r.n = r.have>>1, r.n-1 // the zero behind them
			break
		}
	}
	if r.fill(); r.n < r.k {
		r.bad = true
		return 0
	}
	step = step<<r.k | uint32(r.have&(1<<r.k-1))
	r.have, r.n = r.have>>r.k, r.n-r.k
	return step
}

func (r *bitReader) fill() {
	for r.n <= 48 && len(r.s) > 0 {
		r.have |= uint64(r.s[0]) << r.n
		r.s, r.n = r.s[1:], r.n+8
	}
}
