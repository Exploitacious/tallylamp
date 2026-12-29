package origin

import (
	"bytes"
	"cmp"
	"compress/flate"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"slices"
	"strings"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// The file of the lengths: its own first line, the number of rows and the sorted hashes as in the
// file of the languages, then, deflated, a column of years and two of two bytes each, low bytes
// first: the shortest cut in minutes and how much longer the longest is. A checksum of all that
// ends it, because a flipped bit in deflated numbers would pass for another length.

const lengthsMagic = "tallylamp lengths 1\n"

var errDamagedLengths = errors.New("origin: the table of lengths is damaged")

// Timed is a film with every name it goes by, the years it came out in, and its shortest and longest cut in minutes,
// both 0 when nobody has said how long it runs.
type Timed struct {
	Names       []string
	Years       []int // none: nobody says when
	Least, Most int
}

// PackLengths makes the file of a table: the same films, in any order, give the same bytes.
func PackLengths(films []Timed) ([]byte, error) {
	said := map[row]*ends{}
	untimed := map[row]bool{}
	for _, f := range films {
		if f.Least < 0 || f.Most < f.Least || f.Most > 1<<15 || f.Least == 0 && f.Most > 0 {
			continue
		}
		years := []uint8{}
		for _, y := range f.Years {
			if y -= firstYear; y > 0 && y < 255 && !slices.Contains(years, uint8(y)) {
				years = append(years, uint8(y))
			}
		}
		if len(years) == 0 {
			years = []uint8{0}
		}
		seen := map[uint32]bool{}
		for _, n := range f.Names {
			h := key(model.Film, n)
			if h == key(model.Film, "") || seen[h] {
				continue
			}
			seen[h] = true
			for _, y := range years {
				r := row{h, y}
				if f.Most == 0 {
					untimed[r] = true
					continue
				}
				if said[r] == nil {
					said[r] = &ends{}
				}
				said[r].add(f.Least, f.Most)
			}
		}
	}
	// A film that nobody has timed is not to be given the length of a namesake of the year before or after,
	// which is another film: a row of zeros for its own year says so. Anywhere else such a row would change nothing.
	var doubts []row
	for r := range untimed {
		if r.year > 0 && said[r] == nil && (said[row{r.hash, r.year - 1}] != nil || said[row{r.hash, r.year + 1}] != nil) {
			doubts = append(doubts, r)
		}
	}
	for _, r := range doubts {
		said[r] = &ends{differ: true}
	}
	rows := make([]row, 0, len(said))
	for r := range said {
		rows = append(rows, r)
	}
	if len(rows) > mostRows {
		return nil, fmt.Errorf("origin: %d rows are more than the format holds", len(rows))
	}
	slices.SortFunc(rows, func(a, b row) int { return cmp.Or(cmp.Compare(a.hash, b.hash), cmp.Compare(a.year, b.year)) })

	n := len(rows)
	steps := bitWriter{k: stepBits(n)}
	columns := make([]byte, 5*n)
	last := uint32(0)
	for i, r := range rows {
		steps.put(r.hash - last)
		last = r.hash
		least, most := said[r].minutes()
		columns[i] = r.year
		columns[n+i], columns[2*n+i] = byte(least), byte(least>>8)
		columns[3*n+i], columns[4*n+i] = byte(most-least), byte((most-least)>>8)
	}
	var out bytes.Buffer
	out.WriteString(lengthsMagic)
	out.Write(binary.AppendUvarint(nil, uint64(n)))
	out.Write(binary.AppendUvarint(nil, uint64(len(steps.b))))
	out.Write(steps.b)
	z, err := flate.NewWriter(&out, flate.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := z.Write(columns); err != nil {
		return nil, err
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return binary.LittleEndian.AppendUint32(out.Bytes(), crc32.ChecksumIEEE(out.Bytes())), nil
}

// unpackLengths reads what PackLengths wrote.
func unpackLengths(s string) (*timetable, error) {
	if len(s) < len(lengthsMagic)+4 || !strings.HasPrefix(s, lengthsMagic) {
		return nil, errDamagedLengths
	}
	s, sum := s[:len(s)-4], s[len(s)-4:]
	if crc32.ChecksumIEEE([]byte(s)) != binary.LittleEndian.Uint32([]byte(sum)) {
		return nil, errDamagedLengths
	}
	s = s[len(lengthsMagic):]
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
		return nil, errDamagedLengths
	}
	t := &timetable{hash: make([]uint32, n), least: make([]uint16, n), most: make([]uint16, n)}
	steps, last := bitReader{s: s[:size], k: stepBits(n)}, uint32(0)
	for i := range t.hash {
		last += steps.next()
		t.hash[i] = last
	}
	if steps.bad {
		return nil, errDamagedLengths
	}
	c, err := io.ReadAll(io.LimitReader(flate.NewReader(strings.NewReader(s[size:])), int64(5*n+1)))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errDamagedLengths, err)
	}
	if len(c) != 5*n {
		return nil, errDamagedLengths
	}
	t.year = slices.Clone(c[:n])
	for i := range n {
		t.least[i] = uint16(c[n+i]) | uint16(c[2*n+i])<<8
		t.most[i] = t.least[i] + (uint16(c[3*n+i]) | uint16(c[4*n+i])<<8)
	}
	return t, nil
}
