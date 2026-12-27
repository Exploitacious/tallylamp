package media

import (
	"fmt"
	"io"
	"math"
	"time"

	"github.com/Exploitacious/tallylamp/internal/media/ts"
)

// What is said in a channel can be read along, in three ways that ffmpeg makes none of: captions inside the picture, as
// American stations have them, and subtitles as pictures and teletext beside it, as European ones do.
const (
	// SaidCaptions are captions of both kinds, English in CC1 and service 1, Spanish in service 2, and the table names them.
	SaidCaptions = "captions"
	// SaidUnnamed are the same, and nothing says that they are there: that is what most senders on the internet leave of them.
	SaidUnnamed = "unnamed"
	// SaidBeside are DVB subtitles in German and teletext: page 150 in German, page 888 in English for people who don't hear it.
	SaidBeside = "beside"
)

// PIDs of what is put beside the picture.
const (
	dvbPID  = 0x200
	textPID = 0x201
)

// A line stands for saidStands out of every saidEvery, and says what time it is: a picture of the screen shows whether it fits.
const (
	saidEvery  = 4 * time.Second
	saidStands = 3400 * time.Millisecond
)

var saidWords = map[string][]string{
	"eng": {"The tide turns at nine tonight.", "Two boats are still at sea.", "The keeper of the light waves.", "Nobody has seen the ferry yet.", "There is coffee at the pier."},
	"spa": {"La marea cambia a las nueve.", "Dos barcos siguen en el mar.", "El farero saluda con la mano.", "Nadie ha visto el barco.", "Hay caf\u00e9 en el muelle."},
	"ger": {"Um neun kommt die Flut.", "Zwei Boote sind noch drau\u00dfen.", "Der W\u00e4rter gr\u00fc\u00dft vom Turm.", "Wo bleibt nur die F\u00e4hre?", "Am Pier gibt es Kaffee."},
}

// SaidAt are the two lines that stand at a moment.
func SaidAt(lang string, at time.Time) (string, string) {
	slot := at.UnixMilli() / saidEvery.Milliseconds()
	words := saidWords[lang]
	when := map[string]string{"eng": "It is ", "spa": "Son las ", "ger": "Es ist "}[lang]
	return words[slot%int64(len(words))], when + time.Unix(slot*int64(saidEvery/time.Second), 0).Format("15:04:05") + "."
}

// said adds words to a stream with one picture in H.264 as it goes by.
type said struct {
	io.ReadCloser
	spec LiveSpec
	from time.Time

	in, out []byte
	cc      map[uint16]uint8
	err     error
	next    time.Time // when the next thing beside the picture is due; zero before the first
}

func newSaid(r io.ReadCloser, s LiveSpec, from time.Time) *said {
	return &said{ReadCloser: r, spec: s, from: from, cc: map[uint16]uint8{}}
}

func (s *said) Read(b []byte) (int, error) {
	for len(s.out) == 0 {
		if s.err != nil {
			return 0, s.err
		}
		buf := make([]byte, 64<<10)
		n, err := s.ReadCloser.Read(buf)
		s.in, s.err = append(s.in, buf[:n]...), err
		at := 0
		for ; len(s.in)-at >= ts.PacketSize; at += ts.PacketSize {
			if err := s.packet(s.in[at : at+ts.PacketSize]); err != nil {
				s.err = err
				break
			}
		}
		s.in = append(s.in[:0:0], s.in[at:]...)
		ts.Renumber(s.out, s.cc)
	}
	n := copy(b, s.out)
	s.out = s.out[n:]
	return n, nil
}

func (s *said) packet(p ts.Packet) error {
	switch p.PID() {
	case tablePID:
		out, err := s.table(p)
		s.out = append(s.out, out...)
		return err
	case pictureVPID:
		pts, ok := PicturePTS(p)
		if !ok {
			break
		}
		at := s.moment(pts)
		if s.spec.Said == SaidBeside {
			s.beside(at)
			break
		}
		s.out = append(s.out, s.picture(p, at)...)
		return nil
	}
	s.out = append(s.out, p...)
	return nil
}

// moment is the time of day a timestamp stands for. They follow the wall clock and wrap once a day.
func (s *said) moment(pts int64) time.Time {
	first := math.Mod(float64(s.from.UnixMilli())/1000, ptsWrap)
	ahead := float64(pts)/90000 - first
	if ahead < -ptsWrap/2 {
		ahead += ptsWrap
	}
	return s.from.Add(time.Duration(ahead * float64(time.Second)))
}

func stampOf(at time.Time) int64 { return at.UnixMilli() * 90 & (1<<33 - 1) }

// table names what was added. ffmpeg's own fits one packet, and so does ours with it.
func (s *said) table(p ts.Packet) ([]byte, error) {
	sec := p.Payload()
	if !p.Starts() || len(sec) < 13 || sec[0] != 0 {
		return nil, fmt.Errorf("a table that is not as ffmpeg writes them")
	}
	sec = sec[1:]
	size := 3 + int(sec[1]&15)<<8 + int(sec[2])
	if size > len(sec) {
		return nil, fmt.Errorf("a table of %d bytes", size)
	}
	body := append([]byte{}, sec[:size-4]...)
	switch s.spec.Said {
	case SaidCaptions:
		// Behind the picture's own descriptors. It is the first that is listed, right behind the twelve bytes of the head and what is said of the program.
		at := 12 + int(sec[10]&15)<<8 + int(sec[11])
		had := int(body[at+3]&15)<<8 + int(body[at+4])
		names := []byte{0x86, 1 + 3*6, 0xc0 | 3}
		names = append(names, 'e', 'n', 'g', 0x40, 0x7f, 0xff)   // CC1
		names = append(names, 'e', 'n', 'g', 0xc0|1, 0x7f, 0xff) // service 1
		names = append(names, 's', 'p', 'a', 0xc0|2, 0x7f, 0xff)
		body[at+3], body[at+4] = 0xf0|byte((had+len(names))>>8), byte(had+len(names))
		end := at + 5 + had
		body = append(body[:end:end], append(names, body[end:]...)...)
	case SaidBeside:
		body = append(body, 6, 0xe0|dvbPID>>8, dvbPID&0xff, 0xf0, 10, 0x59, 8, 'g', 'e', 'r', 0x10, 0, 1, 0, 1)
		body = append(body, 6, 0xe0|textPID>>8, textPID&0xff, 0xf0, 12, 0x56, 10, 'g', 'e', 'r', 2<<3|1, 0x50, 'e', 'n', 'g', 5<<3, 0x88)
	}
	n := len(body) - 3 + 4
	body[1], body[2] = 0xb0|byte(n>>8), byte(n)
	sum := uint32(0xffffffff)
	for _, x := range body {
		sum ^= uint32(x) << 24
		for range 8 {
			if sum>>31 == 1 {
				sum = sum<<1 ^ 0x04c11db7
			} else {
				sum <<= 1
			}
		}
	}
	body = append(append([]byte{0}, body...), byte(sum>>24), byte(sum>>16), byte(sum>>8), byte(sum))
	for len(body) < ts.PacketSize-4 {
		body = append(body, 0xff)
	}
	if len(body) > ts.PacketSize-4 {
		return nil, fmt.Errorf("a table of %d bytes does not fit one packet", len(body))
	}
	return packets(tablePID, body, nil), nil
}

// packets puts a payload into as many packets as it takes. What is left of the last one is filled in front of its payload; extra is what
// the first one has to say there, such as the clock.
func packets(pid uint16, payload, extra []byte) (out []byte) {
	for first := true; first || len(payload) > 0; first = false {
		k := make([]byte, 0, ts.PacketSize)
		k = append(k, 0x47, byte(pid>>8), byte(pid), 0x10)
		if first {
			k[1] |= 0x40
		}
		has := []byte(nil)
		if first {
			has = extra
		}
		room := ts.PacketSize - 4
		if len(has) > 0 {
			room -= 1 + len(has)
		}
		if n := min(room, len(payload)); len(has) > 0 || n < room {
			k[3] |= 0x20
			size := ts.PacketSize - 4 - 1 - n
			k = append(k, byte(size))
			if size > 0 && len(has) == 0 {
				has = []byte{0}
			}
			k = append(k, has...)
			for len(k) < ts.PacketSize-n {
				k = append(k, 0xff)
			}
		}
		n := ts.PacketSize - len(k)
		k = append(k, payload[:n]...)
		payload = payload[n:]
		out = append(out, k...)
	}
	return out
}

// beside sends what is due next to the picture that is due at a moment, a little ahead of it.
func (s *said) beside(at time.Time) {
	for at = at.Add(300 * time.Millisecond); !s.next.After(at); {
		due := s.next
		if due.IsZero() {
			due = at.Add(-300 * time.Millisecond) // somebody comes in the middle of a line, and nothing is due before the first picture
		}
		slot := due.Truncate(saidEvery)
		stands := due.Sub(slot) < saidStands
		s.out = append(s.out, packets(dvbPID, pesOf(due, 0, s.dvb(due, stands)), nil)...)
		s.out = append(s.out, packets(textPID, pesOf(due, 0x24, teletextPages(due, stands)), nil)...)
		s.next = slot.Add(saidEvery)
		if stands {
			s.next = slot.Add(saidStands)
		}
	}
}

// pesOf wraps data that is due at a moment. Teletext wants a head of a size of its own.
func pesOf(at time.Time, head int, data []byte) []byte {
	t := stampOf(at)
	out := []byte{0, 0, 1, 0xbd, 0, 0, 0x84, 0x80, byte(max(head, 5)), 0x21 | byte(t>>29&0x0e), byte(t >> 22), byte(t>>14) | 1, byte(t >> 7), byte(t<<1) | 1}
	for len(out) < 9+head {
		out = append(out, 0xff)
	}
	out = append(out, data...)
	out[4], out[5] = byte((len(out)-6)>>8), byte(len(out)-6)
	return out
}

// ---- captions ----

// picture is the first packet of one, with its captions behind the mark that begins it. What it says goes by the moment it is shown at, so
// it is right whatever order the pictures come in.
func (s *said) picture(p ts.Packet, at time.Time) []byte {
	b := p.Payload()
	head := 9 + int(b[8])
	if len(b) < head+6 || b[head] != 0 || b[head+3] != 1 || b[head+4]&31 != 9 {
		return p // it does not begin as ffmpeg has them begin
	}
	frame := int(math.Round(float64(at.UnixMilli()%saidEvery.Milliseconds()) * float64(s.spec.FPS) / 1000))
	all := s.spec.FPS * int(saidEvery/time.Second)
	slot := at.Truncate(saidEvery)
	var cc [][3]byte
	// Of the old kind two letters go with every picture. They are written out of sight, and shown as the next line is due.
	pair := [2]byte{}
	if old := oldCaption(SaidAt("eng", slot.Add(saidEvery))); frame >= all-len(old) && frame < all {
		pair = old[frame-(all-len(old))]
	}
	cc = append(cc, [3]byte{0xfc, odd(pair[0]), odd(pair[1])}, [3]byte{0xfd, 0x80, 0x80})
	n := int(slot.Unix() / int64(saidEvery/time.Second))
	newer := append(newerCaption(2*n, 1, "eng", slot), newerCaption(2*n+1, 2, "spa", slot)...)
	for i := frame * 8; i < min(frame*8+8, len(newer)); i++ {
		cc = append(cc, newer[i])
	}
	var extra []byte
	if p[3]&0x20 != 0 && p[4] > 0 {
		extra = p[5 : 5+int(p[4])]
	}
	mark := b[:head+6]
	rest := append(captionMessage(cc), b[head+6:]...)
	out := packets(pictureVPID, mark, extra)
	return append(out, notFirst(packets(pictureVPID, rest, nil))...)
}

func notFirst(b []byte) []byte {
	b[1] &^= 0x40
	return b
}

// odd is a letter with its parity bit.
func odd(b byte) byte {
	n := byte(0)
	for x := b; x > 0; x >>= 1 {
		n ^= x & 1
	}
	if n == 0 {
		return b | 0x80
	}
	return b
}

// oldCaption is CEA-608: letters in pairs, written out of sight in the last two rows and then shown.
func oldCaption(one, two string) (out [][2]byte) {
	twice := func(a, b byte) { out = append(out, [2]byte{a, b}, [2]byte{a, b}) }
	row := func(s string) {
		if len(s)%2 == 1 {
			s += " "
		}
		for i := 0; i < len(s); i += 2 {
			out = append(out, [2]byte{s[i], s[i+1]})
		}
	}
	twice(0x14, 0x20)
	twice(0x14, 0x2e)
	twice(0x14, 0x50)
	row(one)
	twice(0x14, 0x70)
	row(two)
	twice(0x14, 0x2f)
	return out
}

// newerCaption is CEA-708: a window of two rows at the lower middle, for one service. Its letters are those of Latin 1.
func newerCaption(number, service int, lang string, at time.Time) (out [][3]byte) {
	one, two := SaidAt(lang, at)
	body := []byte{0x88, 1, 0x98, 0x38, 0x80 | 88, 50, 0x71, 31, 0x11}
	for _, r := range one + "\r" + two {
		body = append(body, byte(r))
	}
	body = append(body, 3)
	var blocks []byte
	for len(body) > 0 {
		n := min(len(body), 31)
		blocks, body = append(append(blocks, byte(service<<5|n)), body[:n]...), body[n:]
	}
	size := (len(blocks) + 2) / 2
	b := append([]byte{byte(number&3)<<6 | byte(size)}, blocks...)
	for len(b) < 2*size {
		b = append(b, 0)
	}
	for i := 0; i < len(b); i += 2 {
		kind := byte(0xfe)
		if i == 0 {
			kind = 0xff
		}
		out = append(out, [3]byte{kind, b[i], b[i+1]})
	}
	return out
}

// captionMessage is the note inside an H.264 picture that carries them.
func captionMessage(cc [][3]byte) []byte {
	data := append([]byte{0xb5, 0, 0x31}, "GA94"...)
	data = append(data, 3, 0x40|byte(len(cc)), 0xff)
	for _, c := range cc {
		data = append(data, c[:]...)
	}
	data = append(data, 0xff)
	raw := append([]byte{4, byte(len(data))}, data...)
	out, zeros := []byte{0, 0, 0, 1, 6}, 0
	for _, b := range append(raw, 0x80) {
		if zeros >= 2 && b <= 3 { // what would look like the beginning of something gets a byte between
			out, zeros = append(out, 3), 0
		}
		out = append(out, b)
		if zeros++; b != 0 {
			zeros = 0
		}
	}
	return out
}
