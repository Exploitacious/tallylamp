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
	Role  string // whom a sound track is for, one of the roles; "" for everybody
	Texts []Text // the subtitles and captions the table names in it
	desc  []byte // the descriptors, for whoever reads our copy
	extra bool   // a commentary or other track that is not the main one
	many  bool   // Dolby sound that is said to have more than two channels
}

// Text is one kind of subtitles inside a stream.
type Text struct {
	Codec string // DVBSub, Teletext, CEA608 or CEA708
	Lang  string // "" when it is not stated
	Role  string // ForHearing for people who hear badly, "" for everybody
	Page  int    // of teletext, or the number of a caption service: 1 is CC1 or service 1
}

// Program is the one program we follow: its picture, its sound, its subtitles and its clock.
type Program struct {
	Number uint16
	PMT    uint16
	PCR    uint16
	Video  *Stream // nil for radio
	Audio  *Stream // the main sound, for whoever plays one track; nil when there is none
	// More is what else belongs to it, in the order of the sender's table: the other sound tracks,
	// subtitles as pictures, teletext.
	More []*Stream
}

// Texts are the subtitles and captions of the program as its table names them.
func (p *Program) Texts() (out []Text) {
	for _, s := range append([]*Stream{p.Video}, p.More...) {
		if s != nil {
			out = append(out, s.Texts...)
		}
	}
	return out
}

// Sound says whether the stream is a sound track.
func (s *Stream) Sound() bool { return s.Codec != DVBSub && s.Codec != Teletext }

// WithSound is the same program with other main sound, or none.
func (p *Program) WithSound(s *Stream) *Program {
	q := *p
	q.Audio = s
	return &q
}

// WithVideo is the same program with another picture, which brings the clock.
func (p *Program) WithVideo(s *Stream) *Program {
	q := *p
	q.Video, q.PCR = s, s.PID
	return &q
}

// As is the stream in another codec, on the same PID.
func (s *Stream) As(codec string) *Stream {
	if codec == s.Codec {
		return s
	}
	out := Stream{PID: s.PID, Codec: codec, Lang: s.Lang, Role: s.Role, Texts: s.Texts,
		Type: map[string]uint8{AAC: 0x0f, LATM: 0x11, MP2: 0x03, AC3: 0x81, EAC3: 0x87, H264: 0x1b}[codec]}
	for d := s.desc; len(d) >= 2 && 2+int(d[1]) <= len(d); d = d[2+int(d[1]):] {
		if d[0] == 0x0a || d[0] == 0x86 { // the language and the captions are still true, the rest was about the codec
			out.desc = append(out.desc, d[:2+int(d[1])]...)
		}
	}
	return &out
}

// SameMain says whether q goes on where p was: the same picture and main sound. The other tracks and
// what is said about any of them may have changed, as at the beginning of another program.
func (p *Program) SameMain(q *Program) bool {
	eq := func(a, b *Stream) bool {
		if a == nil || b == nil {
			return a == b
		}
		return a.PID == b.PID && a.Type == b.Type && a.Codec == b.Codec
	}
	return p.Number == q.Number && p.PCR == q.PCR && eq(p.Video, q.Video) && eq(p.Audio, q.Audio)
}

// same says whether nothing at all has changed.
func (p *Program) same(q *Program) bool {
	return p.SameMain(q) && len(p.More) == len(q.More) && bytes.Equal(p.Whole(), q.Whole())
}

// Tables builds the PAT and PMT that describe this program to a reader, holding only its picture and its
// main sound, as far as they are asked for. Continuity counters begin at zero; the caller sets them.
func (p *Program) Tables(video, audio bool) []byte {
	var list []*Stream
	pcr := p.PCR
	if !video && p.Audio != nil {
		pcr = p.Audio.PID
	}
	if video && p.Video != nil {
		list = append(list, p.Video)
	}
	if audio && p.Audio != nil {
		list = append(list, p.Audio)
	}
	return p.tables(pcr, list)
}

// Whole builds the tables with everything in them. The main sound is the first that is listed, which is
// how a reader of our own files knows it (Demuxer.Ours).
func (p *Program) Whole() []byte {
	var list []*Stream
	for _, s := range append([]*Stream{p.Video, p.Audio}, p.More...) {
		if s != nil {
			list = append(list, s)
		}
	}
	return p.tables(p.PCR, list)
}

func (p *Program) tables(pcr uint16, list []*Stream) []byte {
	pat := []byte{0, 1, 0xc1, 0, 0,
		byte(p.Number >> 8), byte(p.Number), 0xe0 | byte(p.PMT>>8), byte(p.PMT)}
	pmt := []byte{byte(p.Number >> 8), byte(p.Number), 0xc1, 0, 0,
		0xe0 | byte(pcr>>8), byte(pcr), 0xf0, 0}
	for _, s := range list {
		n := len(s.desc)
		pmt = append(pmt, s.Type, 0xe0|byte(s.PID>>8), byte(s.PID), 0xf0|byte(n>>8), byte(n))
		pmt = append(pmt, s.desc...)
	}
	return append(table(0, 0, pat), table(p.PMT, 2, pmt)...)
}

// table wraps the body of a section in its header and checksum and puts it into as many packets as it
// takes. A section always fits the format: what is in ours is a part of what was in the sender's.
func table(pid uint16, id byte, body []byte) []byte {
	n := len(body) + 4
	sec := append([]byte{0, id, 0xb0 | byte(n>>8), byte(n)}, body...) // it starts right behind the first byte
	sum := crc(sec[1:])
	sec = append(sec, byte(sum>>24), byte(sum>>16), byte(sum>>8), byte(sum))
	var out []byte
	for n, start := byte(0), byte(0x40); len(sec) > 0; n, start = n+1, 0 {
		k := bytes.Repeat([]byte{0xff}, PacketSize)
		copy(k, []byte{syncByte, start | byte(pid>>8), byte(pid), 0x10 | n&15})
		sec = sec[copy(k[4:], sec):]
		out = append(out, k...)
	}
	return out
}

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
// the best of its sound tracks as the main one.
func parsePMT(sec []byte, pid uint16, surround bool) *Program {
	p := listPMT(sec, pid)
	var best *Stream
	for _, s := range p.More {
		if s.Sound() && (best == nil || s.better(best, surround)) {
			best = s
		}
	}
	p.take(best)
	return p
}

// ownPMT is parsePMT for a file we have written (see Whole).
func ownPMT(sec []byte, pid uint16) *Program {
	p := listPMT(sec, pid)
	if i := slices.IndexFunc(p.More, (*Stream).Sound); i >= 0 {
		p.take(p.More[i])
	}
	return p
}

// take makes one of the tracks the main sound.
func (p *Program) take(s *Stream) {
	if p.Audio = s; s != nil {
		p.More = slices.DeleteFunc(p.More, func(m *Stream) bool { return m == s })
	}
}

// maxTracks is how many streams beside the picture are carried. The most a station sends is about a dozen; a table has
// room for two hundred.
const maxTracks = 48

// listPMT reads a PMT section: the picture, and everything else we carry.
func listPMT(sec []byte, pid uint16) *Program {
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
		b = b[5+n:]
		switch s.Codec {
		case "":
		case H264, HEVC, MPEG2, "mpeg4", "vc1", "vvc", "av1", "avs":
			if p.Video == nil {
				p.Video = s
			}
		default:
			if len(p.More) < maxTracks && !slices.ContainsFunc(p.More, func(m *Stream) bool { return m.PID == s.PID }) {
				p.More = append(p.More, s)
			}
		}
	}
	return p
}

// better prefers a main track over a commentary, then with surround one in the same language that
// is said to have more than two channels, then one every browser can play; otherwise the first one
// listed stays, and with surround always one in its language.
func (s *Stream) better(than *Stream, surround bool) bool {
	if s.extra != than.extra {
		return !s.extra
	}
	if surround {
		if same := s.Lang == than.Lang || s.Lang == "" || than.Lang == ""; !same {
			return false // the first is what the station speaks, and whatever it is can be converted
		} else if s.many != than.many {
			return s.many
		}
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
		if tag != 0x09 { // who may decrypt it, which has been done
			s.desc = append(s.desc, whole...)
		}
		switch tag {
		case 0x05: // registration
			if len(body) >= 4 && s.Codec == "" {
				s.Codec = map[string]string{
					"AC-3": AC3, "EAC3": EAC3, "HEVC": HEVC, "AV01": "av1", "VC-1": "vc1",
					"Opus": "opus", "DTS1": DTS, "DTS2": DTS, "DTS3": DTS,
				}[string(body[:4])]
			}
		case 0x0a: // language
			if len(body) >= 4 {
				if l := lang(body); l != "" {
					s.Lang = l
				}
				s.is([...]string{"", Effects, ForHearing, Described}[min(body[3], 4)&3])
			}
		case 0x46, 0x56, 0x59, 0x86:
			s.Texts = append(s.Texts, texts(whole)...)
			if s.Codec == "" && tag != 0x86 {
				s.Codec = map[byte]string{0x46: Teletext, 0x56: Teletext, 0x59: DVBSub}[tag]
			}
		case 0x6a, 0x7a:
			s.Codec = AC3
			if tag == 0x7a {
				s.Codec = EAC3
			}
			if len(body) >= 2 && body[0]&0x80 != 0 { // the component type
				s.many = body[1]&7 >= 4
				s.is(services[body[1]>>3&7])
			}
		case 0x7f: // one of many kinds; 6 says for whom sound beside the main track is
			if len(body) >= 2 && body[0] == 6 {
				s.is([...]string{"", Described, ForHearing, Described}[min(body[1]>>2&31, 4)&3])
				if l := body[2:]; body[1]&1 != 0 && len(l) >= 3 && lang(l) != "" {
					s.Lang = lang(l)
				}
			}
		case 0x81: // the same from American stations
			if n := byte(0); len(body) >= 3 {
				n = body[2] >> 1 & 15
				s.many = n >= 3 && n <= 7 || n >= 10
				s.is(services[body[2]>>5])
			}
		case 0x7b:
			s.Codec = DTS
		}
	}
}

// Whom a track is for, when that is not everybody.
const (
	Described  = "described"  // it says what is to be seen, for people who see badly
	ForHearing = "hearing"    // for people who hear badly
	Commentary = "commentary" // somebody talks about the program
	Effects    = "effects"    // without the voices
	Dialogue   = "dialogue"   // the voices alone
	Emergency  = "emergency"
	VoiceOver  = "voiceover"
)

// services are the kinds of Dolby sound by their number in a table.
var services = [8]string{"", Effects, Described, ForHearing, Dialogue, Commentary, Emergency, VoiceOver}

// is notes whom the sound is for. One that is only music and effects stays a candidate for the main track,
// because stations are known to label their only one so.
func (s *Stream) is(role string) {
	if role != "" {
		s.Role, s.extra = role, s.extra || role != Effects
	}
}

// texts reads the subtitles and captions a descriptor names: DVB's pictures, teletext pages, and the
// services of American captions, which travel inside the picture.
func texts(d []byte) (out []Text) {
	for ; len(d) >= 2 && 2+int(d[1]) <= len(d); d = d[2+int(d[1]):] {
		body := d[2 : 2+int(d[1])]
		switch d[0] {
		case 0x59:
			for ; len(body) >= 8; body = body[8:] {
				t := Text{Codec: DVBSub, Lang: lang(body)}
				if body[3]>>4 == 2 {
					t.Role = ForHearing
				}
				out = append(out, t)
			}
		case 0x46, 0x56:
			for ; len(body) >= 5; body = body[5:] {
				kind := body[3] >> 3
				if kind != 2 && kind != 5 {
					continue // the first page, a program guide: nothing to read along
				}
				book := int(body[3] & 7)
				if book == 0 {
					book = 8
				}
				t := Text{Codec: Teletext, Lang: lang(body), Page: 100*book + 10*int(body[4]>>4) + int(body[4]&15)}
				if kind == 5 {
					t.Role = ForHearing
				}
				out = append(out, t)
			}
		case 0x86:
			if len(body) == 0 {
				continue
			}
			for n, b := body[0]&31, body[1:]; n > 0 && len(b) >= 6; n, b = n-1, b[6:] {
				t := Text{Codec: CEA608, Lang: lang(b), Page: 1 + 2*int(b[3]&1)} // the two fields of line 21 carry CC1 and CC3
				if b[3]&0x80 != 0 {
					t.Codec, t.Page = CEA708, int(b[3]&63)
				}
				out = append(out, t)
			}
		}
	}
	return out
}

// lang is the language at the front of b, "" when that is none.
func lang(b []byte) string {
	if len(b) < 3 || !isAlpha(b[:3]) {
		return ""
	}
	return string(bytes.ToLower(b[:3]))
}

func isAlpha(b []byte) bool {
	for _, c := range b {
		if c|0x20 < 'a' || c|0x20 > 'z' {
			return false
		}
	}
	return true
}
