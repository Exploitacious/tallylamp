package tstest

import (
	"bytes"
	"testing"
)

// Added is a stream that Add puts into a transport stream: subtitles and teletext, which ffmpeg does not make.
type Added struct {
	PID   uint16
	Type  byte
	Desc  []byte
	Units []PES
}

// PES is one packet of such a stream.
type PES struct {
	PTS  int64 // negative for none, and then it goes behind the one before
	Data []byte
}

// Subtitles are units of DVB subtitles that show nothing, one every step ticks, each with a number inside.
func Subtitles(from, step int64, n int) (out []PES) {
	for i := range n {
		out = append(out, PES{from + int64(i)*step, []byte{0x20, 0, 0x0f, 0xff, 0, 1, 0, 2, byte(i >> 8), byte(i), 0x0f, 0x80, 0, 1, 0, 0, 0xff}})
	}
	return out
}

// Pages are units of teletext with a number inside. Every other one does not say when it is due.
func Pages(from, step int64, n int) (out []PES) {
	for i := range n {
		data := append([]byte{0x10, 0x02, 0x2c}, make([]byte, 44)...)
		data[3], data[4] = byte(i>>8), byte(i)
		at := from + int64(i)*step
		if i%2 == 1 {
			at = -1
		}
		out = append(out, PES{at, data})
	}
	return out
}

// Add puts streams into b, which ffmpeg has written, and further descriptors to streams that are in it (by PID).
// Units are sent just before the picture that is due with them.
func Add(t testing.TB, b []byte, streams []Added, more map[uint16][]byte) []byte {
	t.Helper()
	var out []byte
	cc := map[uint16]byte{}
	next := make([]int, len(streams))
	put := func(pid uint16, unit PES) {
		head := []byte{0, 0, 1, 0xbd, 0, 0, 0x84, 0x80, 5, 0, 0, 0, 0, 0}
		if unit.PTS < 0 {
			head = []byte{0, 0, 1, 0xbd, 0, 0, 0x84, 0, 0}
		} else {
			v := unit.PTS & (1<<33 - 1)
			copy(head[9:], []byte{0x21 | byte(v>>29)&0x0e, byte(v >> 22), byte(v>>14) | 1, byte(v >> 7), byte(v<<1) | 1})
		}
		es := append(head, unit.Data...)
		es[4], es[5] = byte((len(es)-6)>>8), byte(len(es)-6)
		k := bytes.Repeat([]byte{0xff}, 188)
		copy(k, []byte{0x47, 0x40 | byte(pid>>8), byte(pid), 0x30 | cc[pid], byte(183 - len(es)), 0})
		copy(k[188-len(es):], es)
		cc[pid] = (cc[pid] + 1) & 15
		out = append(out, k...)
	}
	const table = 0x1000
	for ; len(b) >= 188; b = b[188:] {
		p := b[:188]
		pid := uint16(p[1]&0x1f)<<8 | uint16(p[2])
		if pid == table {
			out = append(out, retable(t, p, cc, streams, more)...)
			continue
		}
		if at, ok := pictureTime(p); ok {
			for i, s := range streams {
				for next[i] < len(s.Units) && s.Units[next[i]].PTS <= at {
					put(s.PID, s.Units[next[i]])
					next[i]++
				}
			}
		}
		out = append(out, p...)
	}
	return out
}

func pictureTime(p []byte) (int64, bool) {
	at := 4
	if p[3]&0x20 != 0 {
		at += 1 + int(p[4])
	}
	if p[1]&0x40 == 0 || at+14 > 188 {
		return 0, false
	}
	h := p[at:]
	if h[0] != 0 || h[1] != 0 || h[2] != 1 || h[3]&0xf0 != 0xe0 || h[7]&0x80 == 0 {
		return 0, false
	}
	return int64(h[9]&0x0e)<<29 | int64(h[10])<<22 | int64(h[11]&0xfe)<<14 | int64(h[12])<<7 | int64(h[13])>>1, true
}

// retable writes a PMT anew, in as many packets as it takes.
func retable(t testing.TB, p []byte, cc map[uint16]byte, streams []Added, more map[uint16][]byte) (out []byte) {
	sec := p[5:]
	n := 3 + int(sec[1]&15)<<8 + int(sec[2])
	if p[1]&0x40 == 0 || n > len(sec) {
		t.Fatal("tstest: a table that does not fit one packet")
	}
	body := bytes.Clone(sec[:12+int(sec[10]&15)<<8+int(sec[11])])
	entry := func(kind byte, pid uint16, desc []byte) {
		body = append(append(body, kind, 0xe0|byte(pid>>8), byte(pid), 0xf0|byte(len(desc)>>8), byte(len(desc))), desc...)
	}
	for b := sec[len(body) : n-4]; len(b) >= 5; {
		pid, size := uint16(b[1]&0x1f)<<8|uint16(b[2]), int(b[3]&15)<<8+int(b[4])
		entry(b[0], pid, append(bytes.Clone(b[5:5+size]), more[pid]...))
		b = b[5+size:]
	}
	for _, s := range streams {
		entry(s.Type, s.PID, s.Desc)
	}
	size := len(body) - 3 + 4
	body[1], body[2] = 0xb0|byte(size>>8), byte(size)
	c := uint32(0xffffffff)
	for _, x := range body {
		for i := 7; i >= 0; i-- {
			top := c>>31 ^ uint32(x>>i&1)
			if c <<= 1; top == 1 {
				c ^= 0x04c11db7
			}
		}
	}
	body = append([]byte{0}, append(body, byte(c>>24), byte(c>>16), byte(c>>8), byte(c))...)
	const table = 0x1000
	for start := byte(0x40); len(body) > 0; start = 0 {
		k := bytes.Repeat([]byte{0xff}, 188)
		copy(k, []byte{0x47, start | table>>8, 0, 0x10 | cc[table]})
		body = body[copy(k[4:], body):]
		cc[table] = (cc[table] + 1) & 15
		out = append(out, k...)
	}
	return out
}

// Streams lists what ffprobe finds in a transport stream.
func Streams(t testing.TB, ts []byte) []map[string]any {
	t.Helper()
	return probe(t, ts, "-show_streams")
}
