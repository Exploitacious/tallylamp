package ts

import (
	"bytes"
	"slices"
)

// Data returns the elementary stream inside whole packets of one PES packet, at the end of dst.
func Data(dst, raw []byte) []byte {
	from := len(dst)
	for ; len(raw) >= PacketSize; raw = raw[PacketSize:] {
		dst = append(dst, Packet(raw[:PacketSize]).Payload()...)
	}
	es := dst[from:]
	if len(es) < 9 || 9+int(es[8]) > len(es) {
		return dst[:from]
	}
	return dst[:from+copy(es, es[9+int(es[8]):])]
}

// AppendPES wraps a piece of sound in a PES packet and that in transport packets, at the end of
// b. The continuity counters are zero; the caller sets them.
func AppendPES(b []byte, pid uint16, pts int64, es []byte) []byte {
	head := make([]byte, 14, 14+len(es))
	size := len(es) + 8
	if size > 0xffff {
		size = 0 // unknown, which only the picture may say; no piece of sound is as long
	}
	copy(head, []byte{0, 0, 1, 0xc0, byte(size >> 8), byte(size), 0x84, 0x80, 5, 0x21, 0, 1, 0, 1})
	putStamp(head[9:14], pts)
	for es, first := append(head, es...), true; len(es) > 0; first = false {
		k := [PacketSize]byte{syncByte, byte(pid>>8) & 0x1f, byte(pid), 0x10}
		if first {
			k[1] |= 0x40
		}
		at, room := 4, PacketSize-4
		if fill := room - len(es); fill > 0 { // the rest is padding, which goes in front
			k[3] |= 0x20
			k[4] = byte(fill - 1)
			if fill > 1 {
				k[5] = 0
				for i := 6; i < 4+fill; i++ {
					k[i] = 0xff
				}
			}
			at += fill
		}
		n := copy(k[at:], es)
		b, es = append(b, k[:]...), es[n:]
	}
	return b
}

// SetPID moves whole packets to another PID.
func SetPID(b []byte, pid uint16) {
	for ; len(b) >= PacketSize; b = b[PacketSize:] {
		b[1], b[2] = b[1]&0xe0|byte(pid>>8), byte(pid)
	}
}

// Renumber gives whole packets of any number of PIDs continuity counters without a hole.
func Renumber(b []byte, last map[uint16]uint8) {
	for ; len(b) >= PacketSize; b = b[PacketSize:] {
		k := Packet(b[:PacketSize])
		pid := k.PID()
		if k.HasPayload() {
			last[pid]++
		}
		k.SetCC(last[pid] & 0xf)
	}
}

// Continuity records the counters just before and at the end of a segment, by PID.
type Continuity map[uint16]struct{ before, end uint8 }

// Note takes the next unit from the original segment. All its packets have one PID.
func (c Continuity) Note(u *Unit) {
	first := Packet(u.Raw)
	pid := first.PID()
	v, ok := c[pid]
	if !ok {
		v.before = first.CC()
		if first.HasPayload() {
			v.before = (v.before - 1) & 15
		}
	}
	v.end = Packet(u.Raw[len(u.Raw)-PacketSize:]).CC()
	c[pid] = v
}

// Join fits a rebuilt segment between its neighbors, which may go out as the original files.
// Split a few packets without changing what they carry so both counters match. A new PID
// starts and ends at zero. The tables at the front of each piece stay whole.
func (c Continuity) Join(b []byte, tables ...uint16) []byte {
	carry := map[uint16][]int{} // where the packets with payload are
	for at := 0; at < len(b); at += PacketSize {
		if p := Packet(b[at : at+PacketSize]); p.HasPayload() && !slices.Contains(tables, p.PID()) {
			carry[p.PID()] = append(carry[p.PID()], at)
		}
	}
	more := map[int]int{} // into how many more a packet is taken apart
	var where []int
	for pid, list := range carry {
		v := c[pid]
		need := (int(v.end) - int(v.before) - len(list)) & 15
		for i := len(list) - 1; i >= 0 && need > 0; i-- {
			if n := min(need, Packet(b[list[i]:list[i]+PacketSize]).spare()); n > 0 {
				more[list[i]], need = n, need-n
				where = append(where, list[i])
			}
		}
	}
	slices.Sort(where)
	out := make([]byte, 0, len(b)+16*len(carry)*PacketSize)
	from := 0
	for _, at := range where {
		out = append(out, b[from:at]...)
		out = Packet(b[at:at+PacketSize]).apart(out, more[at])
		from = at + PacketSize
	}
	out = append(out, b[from:]...)
	last := make(map[uint16]uint8, len(c))
	for pid, v := range c {
		last[pid] = v.before
	}
	Renumber(out, last)
	return out
}

// spare is how many bytes a packet can do without. The head of a PES packet stays together: some readers want
// to see it whole.
func (p Packet) spare() int {
	body := p.Payload()
	if !p.Starts() {
		return len(body) - 1
	}
	if len(body) < 9 {
		return 0
	}
	return len(body) - 9 - int(body[8]) - 1
}

// apart puts the last n bytes of a packet into packets of their own, at the end of out.
func (p Packet) apart(out []byte, n int) []byte {
	extra, body := p.adaptation(), p.Payload()
	put := func(starts byte, extra, part []byte) {
		k := bytes.Repeat([]byte{0xff}, PacketSize)
		copy(k, []byte{syncByte, starts | p[1]&^0x40, p[2], p[3]&0xc0 | 0x30, byte(PacketSize - 5 - len(part)), 0})
		copy(k[5:], extra)
		copy(k[PacketSize-len(part):], part)
		out = append(out, k...)
	}
	put(p[1]&0x40, extra, body[:len(body)-n])
	for i := len(body) - n; i < len(body); i++ {
		put(0, nil, body[i:i+1])
	}
	return out
}

// EachNAL calls fn for every unit between the start codes of an elementary stream. A unit may
// carry trailing zero bytes.
func EachNAL(es []byte, fn func(nal []byte)) { eachNAL(es, fn) }
