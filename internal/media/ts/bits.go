package ts

import "bytes"

// bits reads a bit stream. Reading past the end sets short and yields zeros, so
// a parser checks once at the end instead of after every field.
type bits struct {
	b     []byte
	pos   int
	short bool
}

func (r *bits) u(n int) uint32 {
	var v uint32
	for ; n > 0; n-- {
		if r.pos>>3 >= len(r.b) {
			r.short = true
			return 0
		}
		v = v<<1 | uint32(r.b[r.pos>>3]>>(7-r.pos&7)&1)
		r.pos++
	}
	return v
}

func (r *bits) flag() bool { return r.u(1) == 1 }

func (r *bits) skip(n int) {
	r.pos += n
	if r.pos > len(r.b)*8 {
		r.short = true
	}
}

// ue reads an unsigned Exp-Golomb code.
func (r *bits) ue() uint32 {
	zeros := 0
	for !r.flag() {
		zeros++
		if r.short || zeros > 31 {
			r.short = true
			return 0
		}
	}
	return 1<<zeros - 1 + r.u(zeros)
}

// se reads a signed Exp-Golomb code.
func (r *bits) se() int32 {
	v := r.ue()
	if v&1 == 1 {
		return int32(v/2 + 1)
	}
	return -int32(v / 2)
}

var startCode = []byte{0, 0, 1}

// eachNAL calls fn for every unit between start codes. Units may carry trailing
// zero bytes; nothing here minds.
func eachNAL(es []byte, fn func(nal []byte)) {
	i := bytes.Index(es, startCode)
	for i >= 0 {
		es = es[i+3:]
		i = bytes.Index(es, startCode)
		nal := es
		if i >= 0 {
			nal = es[:i]
		}
		if len(nal) > 0 {
			fn(nal)
		}
	}
}

// unescape removes the emulation prevention bytes from at most max bytes.
func unescape(b []byte, max int) []byte {
	if len(b) > max {
		b = b[:max]
	}
	if !bytes.Contains(b, []byte{0, 0, 3}) {
		return b
	}
	out := make([]byte, 0, len(b))
	zeros := 0
	for _, c := range b {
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
