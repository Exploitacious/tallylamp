// Package ts reads MPEG transport streams the way a recorder needs to: it
// keeps the packets exactly as they came and says what is in them.
//
// A demuxer that hands out frames would force us to write a new transport
// stream around them, and every rewritten header is a chance to be wrong about
// somebody else's stream. So the unit here is one whole PES packet with its
// transport packets untouched (Unit), annotated with its times, whether a
// decoder can start on it, and what the parameter sets say. Cutting between
// units therefore never splits a frame of either kind.
//
// The package is written here rather than imported because the libraries that
// exist (go-astits, and mediacommon on top of it) return frames and drop the
// packets, which is the half we need to keep. ffprobe is the referee in the
// tests.
package ts

import "math"

// PacketSize is the length of a transport packet.
const PacketSize = 188

const (
	syncByte = 0x47
	nullPID  = 0x1fff
)

// NoTime marks a timestamp the stream did not give.
const NoTime = math.MinInt64

// Rate is the number of PTS and DTS ticks in a second. PCRRate is the same for
// the program clock.
const (
	Rate    = 90000
	PCRRate = 27000000
)

// Packet is a view of one transport packet, PacketSize bytes long and starting
// with the sync byte.
type Packet []byte

// PID is the stream the packet belongs to.
func (p Packet) PID() uint16 { return uint16(p[1]&0x1f)<<8 | uint16(p[2]) }

// Starts reports whether a PES packet or a section starts in this packet.
func (p Packet) Starts() bool { return p[1]&0x40 != 0 }

// Damaged reports whether an earlier receiver marked the packet as broken.
func (p Packet) Damaged() bool { return p[1]&0x80 != 0 }

// Scrambled reports whether the payload is encrypted.
func (p Packet) Scrambled() bool { return p[3]&0xc0 != 0 }

// CC is the continuity counter.
func (p Packet) CC() uint8 { return p[3] & 0x0f }

// SetCC replaces the continuity counter.
func (p Packet) SetCC(c uint8) { p[3] = p[3]&0xf0 | c&0x0f }

// HasPayload reports whether the packet says it carries payload.
func (p Packet) HasPayload() bool { return p[3]&0x10 != 0 }

// adaptation returns the adaptation field after its length byte, or nil.
func (p Packet) adaptation() []byte {
	if p[3]&0x20 == 0 {
		return nil
	}
	n := int(p[4])
	if n == 0 || 5+n > PacketSize {
		return nil
	}
	return p[5 : 5+n]
}

// Payload returns the bytes after the header and adaptation field, or nil when
// there are none or the header contradicts itself.
func (p Packet) Payload() []byte {
	if !p.HasPayload() {
		return nil
	}
	at := 4
	if p[3]&0x20 != 0 {
		at += 1 + int(p[4])
	}
	if at >= PacketSize {
		return nil
	}
	return p[at:]
}

// RandomAccess reports whether the sender marked a place to start decoding.
func (p Packet) RandomAccess() bool {
	a := p.adaptation()
	return a != nil && a[0]&0x40 != 0
}

// PCR returns the program clock in PCRRate ticks.
func (p Packet) PCR() (int64, bool) {
	a := p.adaptation()
	if len(a) < 7 || a[0]&0x10 == 0 {
		return 0, false
	}
	base := int64(a[1])<<25 | int64(a[2])<<17 | int64(a[3])<<9 | int64(a[4])<<1 | int64(a[5])>>7
	ext := int64(a[5]&1)<<8 | int64(a[6])
	return base*300 + ext, true
}

// Marker builds a packet with no payload that tells a decoder it can start
// here. pcr is in PCRRate ticks, or NoTime to leave the clock out. A packet
// without payload does not advance the continuity counter.
func Marker(pid uint16, pcr int64, discontinuity bool) Packet {
	p := make(Packet, PacketSize)
	p[0] = syncByte
	p[1], p[2] = byte(pid>>8)&0x1f, byte(pid)
	p[3] = 0x20
	p[4] = PacketSize - 5
	for i := 5; i < PacketSize; i++ {
		p[i] = 0xff
	}
	p[5] = 0x40
	if discontinuity {
		p[5] |= 0x80
	}
	if pcr != NoTime {
		p[5] |= 0x10
		putPCR(p[6:12], pcr)
	}
	return p
}

// splitter finds packets in a byte stream that may start anywhere, be cut
// anywhere, and have junk in it.
type splitter struct {
	buf    []byte
	synced bool
	junk   int64 // bytes thrown away
}

// push adds b and calls fn for every whole packet. The packet is only valid
// during the call.
func (s *splitter) push(b []byte, fn func(Packet)) {
	s.buf = append(s.buf, b...)
	i := 0
	for {
		rest := s.buf[i:]
		if !s.synced {
			// Three sync bytes in a row, a packet apart, are a packet boundary.
			// Picture data holds 0x47 often enough that one or two are not.
			if len(rest) <= 2*PacketSize {
				break
			}
			j := findSync(rest)
			s.junk += int64(j)
			i += j
			if j+2*PacketSize >= len(rest) {
				break // looked at everything there is; wait for more
			}
			s.synced = true
			continue
		}
		if len(rest) < PacketSize {
			break
		}
		if rest[0] != syncByte {
			s.synced = false
			continue
		}
		if len(rest) > PacketSize && rest[PacketSize] != syncByte {
			// The next packet is not where it should be. Either junk follows this
			// packet, or bytes are missing inside it, and then the next packet
			// starts early and this one is worthless.
			if len(rest) <= 3*PacketSize {
				break // not enough to tell yet
			}
			if j := 1 + findSync(rest[1:3*PacketSize]); j < PacketSize {
				s.junk += int64(j)
				i += j
				continue
			}
			s.synced = false
		}
		fn(Packet(rest[:PacketSize:PacketSize]))
		i += PacketSize
	}
	s.buf = append(s.buf[:0], s.buf[i:]...)
}

// flush hands out what is left at the end of the stream, where there is nothing
// more to compare with.
func (s *splitter) flush(fn func(Packet)) {
	rest := s.buf
	for s.synced && len(rest) >= PacketSize && rest[0] == syncByte {
		fn(Packet(rest[:PacketSize:PacketSize]))
		rest = rest[PacketSize:]
	}
	s.junk += int64(len(rest))
	s.buf = s.buf[:0]
	s.synced = false
}

// findSync returns the first offset with three sync bytes a packet apart, or
// the first offset that could not be checked for want of bytes.
func findSync(b []byte) int {
	j := 0
	for ; j+2*PacketSize < len(b); j++ {
		if b[j] == syncByte && b[j+PacketSize] == syncByte && b[j+2*PacketSize] == syncByte {
			break
		}
	}
	return j
}

// Shift moves every time in b, which must be whole packets, by delta ticks of
// Rate: the program clock and the PTS and DTS of each PES packet. Times wrap at
// 33 bits as the format wants. Packets of tables hold no times and stay as they are.
func Shift(b []byte, delta int64) {
	for ; len(b) >= PacketSize; b = b[PacketSize:] {
		p := Packet(b[:PacketSize])
		if v, ok := p.PCR(); ok {
			const wrap = 1 << 33 * 300
			v = ((v+delta*300)%wrap + wrap) % wrap
			putPCR(p[6:12], v)
		}
		es := p.Payload()
		if !p.Starts() || !pesStart(es, Clock) {
			continue
		}
		if es[7]&0x80 != 0 && len(es) >= 14 {
			putStamp(es[9:14], stamp(es[9:])+delta)
			if es[7]&0x40 != 0 && len(es) >= 19 {
				putStamp(es[14:19], stamp(es[14:])+delta)
			}
		}
	}
}

func putPCR(b []byte, pcr int64) {
	base, ext := (pcr/300)&(1<<33-1), pcr%300
	b[0], b[1], b[2], b[3] = byte(base>>25), byte(base>>17), byte(base>>9), byte(base>>1)
	b[4] = byte(base<<7) | 0x7e | byte(ext>>8)
	b[5] = byte(ext)
}

func putStamp(b []byte, t int64) {
	b[0] = b[0]&0xf1 | byte(t>>29)&0x0e
	b[1] = byte(t >> 22)
	b[2] = byte(t>>14)&0xfe | 1
	b[3] = byte(t >> 7)
	b[4] = byte(t<<1) | 1
}
