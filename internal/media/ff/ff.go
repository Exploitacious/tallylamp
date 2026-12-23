// Package ff holds what films and channels ask of ffmpeg in the same words: how sound with
// other channels becomes 5.1 or stereo, and how a bright picture fits a screen without HDR. One
// place, so that a film and a channel sound and look alike.
package ff

import (
	"errors"
	"fmt"
	"strconv"
)

// AAC as we make it.
const (
	Rate  = 48000 // samples a second
	Frame = 1024  // samples in one frame
)

// stereo mixes sound with more channels down. The center, which carries the voices, stays as loud as the
// sides and the back goes behind them; the deep effects have no place in small loudspeakers. The sum
// is held at 1.4, or loud scenes would be cut off. ffmpeg's own mixer is not asked: it follows what the
// sender proposes, which is the voices at half their loudness. Channels a sound does not have count for nothing.
const stereo = "pan=stereo|FL=0.56*FL+0.56*FC+0.28*SL+0.28*BL+0.28*BC|FR=0.56*FR+0.56*FC+0.28*SR+0.28*BR+0.28*BC"

// Resample is the audio filter that turns sound with some number of channels into another, for a
// stretch whose first sample is due at sample first. Surround sound keeps its channels in their places.
// Holes are filled and what comes twice is left out, so the times that go in come out.
func Resample(rate, from, to int, first int64) string {
	f := fmt.Sprintf("aresample=%d:async=1", rate)
	if first > 0 {
		f += ":first_pts=" + strconv.FormatInt(first, 10)
	}
	if to == 2 && from > 2 {
		return f + "," + stereo
	}
	return f + ":rematrix_maxval=1.4"
}

// Kbps is what AAC with so many channels takes.
func Kbps(channels int) int {
	switch {
	case channels > 2:
		return 448
	case channels == 1:
		return 96
	}
	return 192
}

// Silent is one frame of AAC with nothing in it, nil for channels nobody asked for yet.
func Silent(channels int) []byte {
	switch channels {
	case 1:
		return []byte{0x00, 0xC8, 0x00, 0x80, 0x23, 0x80}
	case 2:
		return []byte{0x21, 0x10, 0x04, 0x60, 0x8C, 0x1C}
	case 6:
		return []byte{0x01, 0x18, 0x20, 0x01, 0x08, 0x80, 0x23, 0x04, 0x60, 0x23, 0x10, 0x04, 0x60, 0x8C, 0x0C, 0x23, 0x00, 0x00, 0xE0}
	}
	return nil
}

var errAAC = errors.New("ff: this is not AAC")

// Next takes the first whole ADTS frame off b: its header and its body. more is true when the
// rest of it has not arrived.
func Next(b []byte) (head, body, rest []byte, more bool, err error) {
	if len(b) < 7 {
		return nil, nil, b, true, nil
	}
	if b[0] != 0xFF || b[1]&0xF6 != 0xF0 {
		return nil, nil, b, false, errAAC
	}
	at := 7
	if b[1]&1 == 0 {
		at = 9
	}
	n := int(b[3]&3)<<11 | int(b[4])<<3 | int(b[5]>>5)
	switch {
	case n < at:
		return nil, nil, b, false, errAAC
	case n > len(b):
		return nil, nil, b, true, nil
	}
	return b[:at], b[at:n], b[n:], false, nil
}

// Split takes a whole ADTS stream apart into the bodies of its frames.
func Split(b []byte) ([][]byte, error) {
	var out [][]byte
	for len(b) > 0 {
		_, body, rest, more, err := Next(b)
		switch {
		case err != nil:
			return nil, err
		case more:
			return nil, errors.New("ff: the sound ends early")
		}
		out, b = append(out, body), rest
	}
	return out, nil
}

// ToSDR is the video filter from PQ (transfer 16) or HLG (18) to the colors and the brightness of
// an ordinary screen. It counts in floating point, which costs more than decoding the picture: put
// it behind whatever makes the picture smaller.
func ToSDR(transfer int) string {
	in := "smpte2084"
	if transfer == 18 {
		in = "arib-std-b67"
	}
	return "zscale=tin=" + in + ":min=bt2020nc:pin=bt2020:t=linear:npl=100,format=gbrpf32le,zscale=p=bt709" +
		",tonemap=tonemap=hable:desat=0,zscale=t=bt709:m=bt709:r=tv"
}
