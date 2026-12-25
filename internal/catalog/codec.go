package catalog

import (
	"encoding/binary"
	"math"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// Titles are by far the most of what a restart reads back, so they have a format
// of their own: fields one after another, strings with their length in front. It is
// read several times faster than gob, and all strings of a piece share one block of
// memory. A field added to model.Title needs a line here in both directions and a
// new version of partTitles; TestRestartAnswersFromTheStore notices when it has none.

type writer struct{ b []byte }

func (w *writer) num(n int64)   { w.b = binary.AppendVarint(w.b, n) }
func (w *writer) text(s string) { w.b = append(binary.AppendUvarint(w.b, uint64(len(s))), s...) }
func (w *writer) time(t time.Time) {
	if t.IsZero() {
		w.num(0)
		return
	}
	w.num(t.Unix())
}

func (w *writer) list(l []string) {
	w.num(int64(len(l)))
	for _, s := range l {
		w.text(s)
	}
}

func (w *writer) title(t *model.Title) {
	flags := int64(0)
	for i, on := range []bool{t.Kind == model.Show, t.Adult, t.UHD} {
		if on {
			flags |= 1 << i
		}
	}
	w.num(flags)
	for _, s := range []string{t.Key, t.Name, t.PosterRef, t.BackdropRef, t.PosterID, t.BackdropID, t.Plot, t.Director, t.Orig} {
		w.text(s)
	}
	w.num(int64(t.Year))
	w.num(int64(math.Float32bits(t.Rating)))
	w.num(int64(t.RuntimeMin))
	w.time(t.Added)
	w.time(t.Updated)
	for _, l := range [][]string{t.Genres, t.Langs, t.Collections, t.Cast, t.Aliases} {
		w.list(l)
	}
	w.num(int64(len(t.Copies)))
	for i := range t.Copies {
		c := &t.Copies[i]
		w.text(string(c.Source))
		w.text(c.RawName)
		w.text(c.Lang)
		w.text(c.Ext)
		w.num(int64(c.Rank))
		w.num(int64(c.Year))
		w.list(c.Tags)
	}
}

// reader reads what writer wrote. Damage shows in bad, never as a panic.
type reader struct {
	s   string
	bad bool
}

func (r *reader) uvarint() uint64 {
	n := uint64(0)
	for i := 0; i < len(r.s) && i < binary.MaxVarintLen64; i++ {
		c := r.s[i]
		n |= uint64(c&0x7f) << (7 * i)
		if c < 0x80 {
			r.s = r.s[i+1:]
			return n
		}
	}
	r.bad, r.s = true, ""
	return 0
}

func (r *reader) num() int64 {
	u := r.uvarint()
	return int64(u>>1) ^ -int64(u&1)
}

func (r *reader) text() string {
	n := r.uvarint()
	if n > uint64(len(r.s)) {
		r.bad, r.s = true, ""
		return ""
	}
	s := r.s[:n]
	r.s = r.s[n:]
	return s
}

func (r *reader) time() time.Time {
	if n := r.num(); n != 0 {
		return time.Unix(n, 0)
	}
	return time.Time{}
}

// count reads the length of a list, which can't be longer than what is left.
func (r *reader) count() int {
	n := r.num()
	if n < 0 || n > int64(len(r.s)) {
		r.bad, r.s = true, ""
		return 0
	}
	return int(n)
}

func (r *reader) list() []string {
	n := r.count()
	if n == 0 {
		return nil
	}
	out := make([]string, n)
	for i := range out {
		out[i] = r.text()
	}
	return out
}

func (r *reader) title(t *model.Title) {
	flags := r.num()
	t.Kind = model.Film
	if flags&1 != 0 {
		t.Kind = model.Show
	}
	t.Adult, t.UHD = flags&2 != 0, flags&4 != 0
	for _, s := range []*string{&t.Key, &t.Name, &t.PosterRef, &t.BackdropRef, &t.PosterID, &t.BackdropID, &t.Plot, &t.Director, &t.Orig} {
		*s = r.text()
	}
	t.Year = int(r.num())
	t.Rating = math.Float32frombits(uint32(r.num()))
	t.RuntimeMin = int(r.num())
	t.Added, t.Updated = r.time(), r.time()
	for _, l := range []*[]string{&t.Genres, &t.Langs, &t.Collections, &t.Cast, &t.Aliases} {
		*l = r.list()
	}
	if n := r.count(); n > 0 {
		t.Copies = make([]model.Copy, n)
		for i := range t.Copies {
			c := &t.Copies[i]
			c.Source, c.RawName, c.Lang, c.Ext, c.Rank, c.Year = model.SourceID(r.text()), r.text(), r.text(), r.text(), int(r.num()), int(r.num())
			c.Tags = r.list()
		}
	}
}

func packTitles(list []model.Title) ([]byte, error) {
	w := writer{b: make([]byte, 0, 512*len(list))}
	w.num(int64(len(list)))
	for i := range list {
		w.title(&list[i])
	}
	return deflate(w.b)
}

func unpackTitles(body []byte) ([]model.Title, error) {
	raw, err := inflate(body)
	if err != nil {
		return nil, err
	}
	r := reader{s: string(raw)}
	out := make([]model.Title, r.count())
	for i := range out {
		r.title(&out[i])
	}
	if r.bad || r.s != "" {
		return nil, errDamaged
	}
	return out, nil
}
