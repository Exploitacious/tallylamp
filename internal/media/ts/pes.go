package ts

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

// EachNAL calls fn for every unit between the start codes of an elementary stream. A unit may
// carry trailing zero bytes.
func EachNAL(es []byte, fn func(nal []byte)) { eachNAL(es, fn) }
