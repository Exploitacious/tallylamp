package mp4

import "errors"

var errShort = errors.New("mp4: data ends early")

// bitReader reads a NAL unit's payload bit by bit. Reading past the end gives zeros
// and sets short, so a parser checks once at the end instead of at every field.
type bitReader struct {
	b     []byte
	pos   int // in bits
	short bool
}

// unescape removes the emulation prevention bytes (00 00 03) of a NAL unit.
func unescape(nal []byte) []byte {
	out := make([]byte, 0, len(nal))
	zeros := 0
	for _, c := range nal {
		if zeros >= 2 && c == 3 {
			zeros = 0
			continue
		}
		if c == 0 {
			zeros++
		} else {
			zeros = 0
		}
		out = append(out, c)
	}
	return out
}

func (r *bitReader) u1() uint32 {
	i := r.pos >> 3
	if i >= len(r.b) {
		r.short = true
		return 0
	}
	v := r.b[i] >> (7 - r.pos&7) & 1
	r.pos++
	return uint32(v)
}

func (r *bitReader) flag() bool { return r.u1() == 1 }

// u reads up to 32 bits.
func (r *bitReader) u(n int) uint32 {
	var v uint32
	for range n {
		v = v<<1 | r.u1()
	}
	return v
}

func (r *bitReader) skip(n int) {
	r.pos += n
	if r.pos > len(r.b)*8 {
		r.pos = len(r.b) * 8
		r.short = true
	}
}

// ue reads an unsigned Exp-Golomb value.
func (r *bitReader) ue() uint32 {
	n := 0
	for !r.flag() {
		n++
		if n > 32 || r.short {
			r.short = true
			return 0
		}
	}
	if n == 0 {
		return 0
	}
	if n == 32 {
		r.short = true
		return 0
	}
	return 1<<n - 1 + r.u(n)
}

// se reads a signed Exp-Golomb value.
func (r *bitReader) se() int32 {
	k := r.ue()
	if k&1 == 1 {
		return int32(k/2 + 1)
	}
	return -int32(k / 2)
}

type bitWriter struct {
	b []byte
	n int
}

func (w *bitWriter) put(v uint32, n int) {
	for i := n - 1; i >= 0; i-- {
		if w.n&7 == 0 {
			w.b = append(w.b, 0)
		}
		w.b[w.n>>3] |= byte(v>>i&1) << (7 - w.n&7)
		w.n++
	}
}
