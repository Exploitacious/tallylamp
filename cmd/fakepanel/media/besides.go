package media

import (
	"encoding/binary"
	"image"
	"math/bits"
	"time"

	"github.com/Exploitacious/tallylamp/cmd/fakepanel/art"
)

// ---- subtitles as pictures (ETSI EN 300 743) ----

// dvb is one screen of them: the lines that stand from at on, or nothing.
func (s *said) dvb(at time.Time, stands bool) []byte {
	var m *image.Alpha
	version := byte(at.UnixMilli() / saidEvery.Milliseconds() * 2 & 15) // a screen of the number that was on is passed over
	if stands {
		one, two := SaidAt("ger", at)
		m = art.Lines([]string{one, two}, float64(s.spec.H)/20)
	} else {
		version |= 1
	}
	return dvbScreen(s.spec.W, s.spec.H, version, m)
}

func dvbScreen(w, h int, version byte, m *image.Alpha) []byte {
	out := []byte{0x20, 0}
	segment := func(kind byte, body []byte) {
		out = append(out, 0x0f, kind, 0, 1, byte(len(body)>>8), byte(len(body)))
		out = append(out, body...)
	}
	u16 := func(b []byte, v int) []byte { return binary.BigEndian.AppendUint16(b, uint16(v)) }
	segment(0x14, u16(u16([]byte{version << 4}, w-1), h-1))
	if m == nil {
		segment(0x10, []byte{8, version<<4 | 2<<2})
		segment(0x80, nil)
		return append(out, 0xff)
	}
	mw, mh := m.Rect.Dx(), m.Rect.Dy()
	segment(0x10, u16(u16([]byte{8, version<<4 | 2<<2, 0, 0xff}, (w-mw)/2), h-h/12-mh))
	region := u16(u16([]byte{0, version<<4 | 8}, mw), mh)
	region = append(region, 2<<5|2<<2, 0, 0, 0)
	segment(0x11, append(region, 0, 1, 0, 0, 0, 0))
	// Four colors out of sixteen: nothing, the shade behind the letters, their edge and themselves.
	segment(0x12, []byte{0, version << 4, 0, 0x5f, 0, 0x80, 0x80, 0xff, 1, 0x5f, 16, 0x80, 0x80, 0x60, 2, 0x5f, 126, 0x80, 0x80, 0x30, 3, 0x5f, 235, 0x80, 0x80, 0})
	var field [2][]byte
	for y := range mh {
		row := m.Pix[y*m.Stride : y*m.Stride+mw]
		b := append(field[y%2], 0x11)
		b = append(b, runs(row)...)
		field[y%2] = append(b, 0xf0)
	}
	object := u16(u16([]byte{0, 1, version << 4}, len(field[0])), len(field[1]))
	object = append(append(object, field[0]...), field[1]...)
	if len(object)%2 == 0 { // seven bytes of head, and what follows is to be even
		object = append(object, 0)
	}
	segment(0x13, object)
	segment(0x80, nil)
	return append(out, 0xff)
}

// runs writes a row in four bits a dot, the same ones in a row counted.
func runs(row []byte) []byte {
	var n []byte // in halves of a byte
	color := func(a byte) byte {
		switch {
		case a > 170:
			return 3
		case a > 60:
			return 2
		}
		return 1
	}
	for i := 0; i < len(row); {
		c, j := color(row[i]), i+1
		for j < len(row) && color(row[j]) == c && j-i < 280 {
			j++
		}
		if j-i == 8 { // there is a code for seven and one for nine
			j--
		}
		k := j - i
		switch {
		case k >= 25:
			n = append(n, 0, 0xf, byte(k-25)>>4, byte(k-25)&15, c)
		case k >= 9:
			n = append(n, 0, 0xe, byte(k-9), c)
		case k >= 4:
			n = append(n, 0, 8|byte(k-4), c)
		default:
			for range k {
				n = append(n, c)
			}
		}
		i = j
	}
	n = append(n, 0, 0)
	if len(n)%2 == 1 {
		n = append(n, 0)
	}
	out := make([]byte, len(n)/2)
	for i := range out {
		out[i] = n[2*i]<<4 | n[2*i+1]
	}
	return out
}

// ---- teletext (ETSI EN 300 472, ETS 300 706) ----

// ham are four bits with four that can tell when one of them is wrong.
var ham = [16]byte{0x15, 0x02, 0x49, 0x5e, 0x64, 0x73, 0x38, 0x2f, 0xd0, 0xc7, 0x8c, 0x9b, 0xa1, 0xb6, 0xfd, 0xea}

// germanLetters stand in the places of some signs on a page that says it is in German.
var germanLetters = map[rune]byte{'\u00e4': '{', '\u00f6': '|', '\u00fc': '}', '\u00df': '~', '\u00c4': '[', '\u00d6': '\\', '\u00dc': ']'}

func teletextPages(at time.Time, stands bool) []byte {
	out := []byte{0x10}
	line := func(magazine, row int, data []byte) {
		b := append([]byte{ham[magazine&7|row&1<<3], ham[row>>1]}, data...)
		out = append(out, 0x03, 0x2c, 0xe0|byte(7+len(out)/46%15), 0xe4)
		for _, x := range b {
			out = append(out, bits.Reverse8(x)) // they travel the other way round
		}
	}
	page := func(magazine int, number byte, country byte, one, two string) {
		head := func(number byte) {
			b := []byte{ham[number&15], ham[number>>4], ham[0], ham[8], ham[0], ham[8], ham[3], ham[country<<3&15]}
			for range 32 {
				b = append(b, odd(' '))
			}
			line(magazine, 0, b)
		}
		head(number)
		for i, words := range []string{one, two} {
			if words == "" {
				continue
			}
			b := []byte{0x0d, 0x0b, 0x0b}
			for _, r := range words {
				if c, ok := germanLetters[r]; ok {
					r = rune(c)
				}
				b = append(b, byte(r))
			}
			b = append(b, 0x0a, 0x0a)
			for len(b) < 40 {
				b = append(b, ' ')
			}
			for k := range b {
				b[k] = odd(b[k])
			}
			line(magazine, 20+2*i, b)
		}
		head(0xff) // another page begins, which is none: this one is whole
	}
	var ger, eng [2]string
	if stands {
		ger[0], ger[1] = SaidAt("ger", at)
		eng[0], eng[1] = SaidAt("eng", at)
	}
	page(1, 0x50, 1, ger[0], ger[1])
	page(0, 0x88, 0, eng[0], eng[1])
	for (len(out)+45)%184 != 0 { // lines that say nothing fill the last packet
		out = append(out, 0xff, 0x2c)
		for range 44 {
			out = append(out, 0xff)
		}
	}
	return out
}
