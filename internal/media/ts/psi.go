package ts

import (
	"bytes"
	"slices"
)

// Stream is one elementary stream of a program.
type Stream struct {
	PID   uint16
	Type  uint8  // stream_type from the PMT
	Codec string // one of the codec names, or "" for something we do not carry
	Lang  string // ISO 639, when stated
	desc  []byte // the descriptors that matter to whoever reads our copy
	extra bool   // a commentary or other track that is not the main one
	many  bool   // Dolby sound that is said to have more than two channels
}

// Program is the one program we follow: its picture, its main sound and its clock.
type Program struct {
	Number uint16
	PMT    uint16
	PCR    uint16
	Video  *Stream // nil for radio
	Audio  *Stream // nil when there is no sound
	// Texts are the languages of its subtitles, "" for one that is not stated. DVB sends them as
	// pictures. They are named and not carried.
	Texts []string
}

// WithSound is the same program with other sound, or none.
func (p *Program) WithSound(s *Stream) *Program {
	q := *p
	q.Audio = s
	return &q
}

// As is the stream in another codec, on the same PID.
func (s *Stream) As(codec string) *Stream {
	if codec == s.Codec {
		return s
	}
	out := Stream{PID: s.PID, Codec: codec, Lang: s.Lang, Type: map[string]uint8{AAC: 0x0f, AC3: 0x81, EAC3: 0x87}[codec]}
	for d := s.desc; len(d) >= 2 && 2+int(d[1]) <= len(d); d = d[2+int(d[1]):] {
		if d[0] == 0x0a { // the language is still true, the rest was about the codec
			out.desc = append(out.desc, d[:2+int(d[1])]...)
		}
	}
	return &out
}

func (p *Program) same(q *Program) bool {
	eq := func(a, b *Stream) bool {
		if a == nil || b == nil {
			return a == b
		}
		return a.PID == b.PID && a.Type == b.Type && a.Codec == b.Codec
	}
	return p.Number == q.Number && p.PCR == q.PCR && eq(p.Video, q.Video) && eq(p.Audio, q.Audio)
}

// Tables builds the PAT and PMT that describe this program to a reader, holding
// only the streams asked for. Continuity counters are zero; the caller sets them.
func (p *Program) Tables(video, audio bool) []byte {
	pat := []byte{0, 1, 0xc1, 0, 0,
		byte(p.Number >> 8), byte(p.Number), 0xe0 | byte(p.PMT>>8), byte(p.PMT)}

	pcr := p.PCR
	if !video && p.Audio != nil {
		pcr = p.Audio.PID
	}
	pmt := []byte{byte(p.Number >> 8), byte(p.Number), 0xc1, 0, 0,
		0xe0 | byte(pcr>>8), byte(pcr), 0xf0, 0}
	add := func(s *Stream) {
		pmt = append(pmt, s.Type, 0xe0|byte(s.PID>>8), byte(s.PID), 0xf0, byte(len(s.desc)))
		pmt = append(pmt, s.desc...)
	}
	if video && p.Video != nil {
		add(p.Video)
	}
	if audio && p.Audio != nil {
		add(p.Audio)
	}
	return append(table(0, 0, pat), table(p.PMT, 2, pmt)...)
}

// table wraps the body of a section in its header, checksum and one packet. Our
// sections always fit: two streams with at most maxDesc bytes of descriptors.
func table(pid uint16, id byte, body []byte) []byte {
	n := len(body) + 4
	sec := append([]byte{id, 0xb0 | byte(n>>8), byte(n)}, body...)
	sum := crc(sec)
	sec = append(sec, byte(sum>>24), byte(sum>>16), byte(sum>>8), byte(sum))
	out := bytes.Repeat([]byte{0xff}, PacketSize)
	copy(out, []byte{syncByte, 0x40 | byte(pid>>8), byte(pid), 0x10, 0})
	copy(out[5:], sec)
	return out
}

const maxDesc = 48

func crc(b []byte) uint32 {
	c := uint32(0xffffffff)
	for _, x := range b {
		c ^= uint32(x) << 24
		for range 8 {
			if c&0x80000000 != 0 {
				c = c<<1 ^ 0x04c11db7
			} else {
				c <<= 1
			}
		}
	}
	return c
}

// sections puts PSI sections back together from packets of one PID.
type sections struct {
	buf []byte
	cc  uint8
	on  bool
}

func (s *sections) push(p Packet, fn func(sec []byte)) {
	b := p.Payload()
	if len(b) == 0 {
		return
	}
	if s.on && p.CC() != (s.cc+1)&0xf {
		if p.CC() == s.cc {
			return // sent twice
		}
		s.on, s.buf = false, s.buf[:0]
	}
	s.cc = p.CC()
	if p.Starts() {
		at := 1 + int(b[0])
		if at > len(b) {
			s.on, s.buf = false, s.buf[:0]
			return
		}
		if s.on {
			s.buf = append(s.buf, b[1:at]...)
			s.drain(fn)
		}
		s.on, s.buf = true, append(s.buf[:0], b[at:]...)
	} else if s.on {
		s.buf = append(s.buf, b...)
	}
	s.drain(fn)
}

func (s *sections) drain(fn func(sec []byte)) {
	for len(s.buf) >= 3 && s.buf[0] != 0xff {
		n := 3 + int(s.buf[1]&0x0f)<<8 + int(s.buf[2])
		if len(s.buf) < n {
			return
		}
		// Bit 0 of byte 5 says the table applies now rather than next.
		if n >= 12 && s.buf[1]&0x80 != 0 && s.buf[5]&1 == 1 && crc(s.buf[:n]) == 0 {
			fn(s.buf[:n])
		}
		s.buf = s.buf[n:]
	}
	s.buf = s.buf[:0]
}

type patEntry struct{ number, pid uint16 }

// parsePAT returns the programs of one PAT section.
func parsePAT(sec []byte) []patEntry {
	var out []patEntry
	for b := sec[8 : len(sec)-4]; len(b) >= 4; b = b[4:] {
		e := patEntry{uint16(b[0])<<8 | uint16(b[1]), uint16(b[2]&0x1f)<<8 | uint16(b[3])}
		if e.number != 0 && e.pid > 1 && e.pid < nullPID && !slices.Contains(out, e) {
			out = append(out, e)
		}
	}
	return out
}

// parsePMT returns the program a PMT section describes, with its picture and
// the best of its sound tracks.
func parsePMT(sec []byte, pid uint16, surround bool) *Program {
	p := &Program{
		Number: uint16(sec[3])<<8 | uint16(sec[4]),
		PMT:    pid,
		PCR:    uint16(sec[8]&0x1f)<<8 | uint16(sec[9]),
	}
	b := sec[10 : len(sec)-4]
	if len(b) < 2 {
		return p
	}
	skip := 2 + int(b[0]&0x0f)<<8 + int(b[1])
	if skip > len(b) {
		return p
	}
	for b = b[skip:]; len(b) >= 5; {
		n := int(b[3]&0x0f)<<8 + int(b[4])
		if 5+n > len(b) {
			break
		}
		s := &Stream{Type: b[0], PID: uint16(b[1]&0x1f)<<8 | uint16(b[2])}
		s.describe(b[5 : 5+n])
		p.Texts = append(p.Texts, texts(b[5:5+n])...)
		b = b[5+n:]
		switch s.Codec {
		case "":
		case H264, HEVC, MPEG2, "mpeg4", "vc1", "vvc", "av1", "avs":
			if p.Video == nil {
				p.Video = s
			}
		default:
			if p.Audio == nil || s.better(p.Audio, surround) {
				p.Audio = s
			}
		}
	}
	return p
}

// better prefers a main track over a commentary, then with surround one in the same language that
// is said to have more than two channels, then one every browser can play; otherwise the first one
// listed stays.
func (s *Stream) better(than *Stream, surround bool) bool {
	if s.extra != than.extra {
		return !s.extra
	}
	if same := s.Lang == than.Lang || s.Lang == "" || than.Lang == ""; surround && same && s.many != than.many {
		return s.many
	}
	return s.Codec == AAC && than.Codec != AAC
}

func (s *Stream) describe(d []byte) {
	switch s.Type {
	case 0x01, 0x02:
		s.Codec = MPEG2
	case 0x10:
		s.Codec = "mpeg4"
	case 0x1b:
		s.Codec = H264
	case 0x24:
		s.Codec = HEVC
	case 0x33:
		s.Codec = "vvc"
	case 0x42, 0xd2, 0xd4:
		s.Codec = "avs"
	case 0xea:
		s.Codec = "vc1"
	case 0x03, 0x04:
		s.Codec = MP2
	case 0x0f:
		s.Codec = AAC
	case 0x11:
		s.Codec = LATM
	case 0x81:
		s.Codec = AC3
	case 0x84, 0x87:
		s.Codec = EAC3
	}
	for len(d) >= 2 && 2+int(d[1]) <= len(d) {
		tag, body, whole := d[0], d[2:2+int(d[1])], d[:2+int(d[1])]
		d = d[len(whole):]
		keep := true
		switch tag {
		case 0x05: // registration
			if len(body) >= 4 && s.Codec == "" {
				s.Codec = map[string]string{
					"AC-3": AC3, "EAC3": EAC3, "HEVC": HEVC, "AV01": "av1", "VC-1": "vc1",
					"Opus": "opus", "DTS1": "dts", "DTS2": "dts", "DTS3": "dts",
				}[string(body[:4])]
			}
		case 0x0a: // language
			if len(body) >= 4 {
				if l := body[:3]; isAlpha(l) {
					s.Lang = string(bytes.ToLower(l))
				}
				s.extra = s.extra || body[3] == 2 || body[3] == 3
			}
		case 0x6a, 0x7a:
			s.Codec = AC3
			if tag == 0x7a {
				s.Codec = EAC3
			}
			if len(body) >= 2 && body[0]&0x80 != 0 { // the component type
				s.many = body[1]&7 >= 4
				s.extra = s.extra || body[1]>>3&7 >= 2 // for people who see or hear badly, comments, and so on
			}
		case 0x81: // the same from American stations
			if n := byte(0); len(body) >= 3 {
				n = body[2] >> 1 & 15
				s.many = n >= 3 && n <= 7 || n >= 10
				s.extra = s.extra || body[2]>>5 >= 2
			}
		case 0x7b:
			s.Codec = "dts"
		default:
			keep = false
		}
		if keep && len(s.desc)+len(whole) <= maxDesc {
			s.desc = append(s.desc, whole...)
		}
	}
}

// texts reads the languages of the DVB subtitles a stream announces.
func texts(d []byte) (out []string) {
	for ; len(d) >= 2 && 2+int(d[1]) <= len(d); d = d[2+int(d[1]):] {
		if d[0] != 0x59 {
			continue
		}
		for body := d[2 : 2+int(d[1])]; len(body) >= 8; body = body[8:] {
			lang := ""
			if isAlpha(body[:3]) {
				lang = string(bytes.ToLower(body[:3]))
			}
			if !slices.Contains(out, lang) {
				out = append(out, lang)
			}
		}
	}
	return out
}

func isAlpha(b []byte) bool {
	for _, c := range b {
		if c|0x20 < 'a' || c|0x20 > 'z' {
			return false
		}
	}
	return true
}
