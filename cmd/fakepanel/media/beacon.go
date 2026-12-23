// Package media generates the panel's pictures and sound with ffmpeg: live
// streams made as they are watched and cached film files. Every frame carries a
// beacon, a strip of black and white cells along the bottom edge, so a test can
// read what is on screen and where in it the player is.
package media

import (
	"fmt"
	"image"
	"io"
	"strconv"
)

// Beacon layout: 48 cells across the frame, 1/24 of its height.
//
//	cell 0, 1   sync: white, black
//	cell 2..5   kind, most significant bit first
//	cell 6..17  id
//	cell 18..45 value, in tenths of a second
//	cell 46     parity: cells 2..46 hold an even number of ones
//	cell 47     end: white
//
// web/e2e/lib/picture.ts reads the same layout.
const (
	beaconCells = 48
	beaconRows  = 24
	kindBits    = 4
	idBits      = 12
	valueBits   = 28
)

// Kind says what a beacon's value measures.
type Kind uint8

const (
	// KindLive values are unix time; the id is the stream id.
	KindLive Kind = 1
	// KindFile values are the position in a film or episode; the id is the reel.
	KindFile Kind = 2
	// KindArchive values are unix time replayed from catch-up.
	KindArchive Kind = 3
)

// Beacon is what a frame says about itself.
type Beacon struct {
	Kind  Kind
	ID    int    // modulo 4096
	Value uint32 // tenths of a second, modulo 2^28
}

// Seconds is the value in seconds. For live pictures it is unix time modulo
// about 310 days.
func (b Beacon) Seconds() float64 { return float64(b.Value) / 10 }

// Stamp is the beacon value of a wall-clock time.
func Stamp(unixSeconds float64) uint32 {
	return uint32(uint64(unixSeconds*10) % (1 << valueBits))
}

// row draws a beacon as 48 gray pixels, which ffmpeg scales over the bottom of
// the frame. It is far cheaper than drawing 48 boxes per frame in ffmpeg.
func row(dst []byte, kind Kind, id int, value uint32) {
	clear(dst[:beaconCells])
	cell, ones := 2, 0
	write := func(v uint32, bits int) {
		for i := bits - 1; i >= 0; i-- {
			if v>>i&1 == 1 {
				dst[cell] = 0xff
				ones++
			}
			cell++
		}
	}
	write(uint32(kind), kindBits)
	write(uint32(id%(1<<idBits)), idBits)
	write(value%(1<<valueBits), valueBits)
	if ones%2 == 1 {
		dst[cell] = 0xff
	}
	dst[0], dst[beaconCells-1] = 0xff, 0xff
}

// strip is the raw video of a beacon: one row per frame, the value advancing
// with the frame's time. A negative frames runs without end.
type strip struct {
	kind   Kind
	id     int
	offset float64 // value of the first frame, in tenths
	fps    int
	frames int
	n      int
	rest   []byte
	buf    [beaconCells]byte
}

func (s *strip) Read(p []byte) (int, error) {
	total := 0
	for total < len(p) {
		if len(s.rest) == 0 {
			if s.frames >= 0 && s.n >= s.frames {
				if total > 0 {
					return total, nil
				}
				return 0, io.EOF
			}
			tenths := s.offset + float64(s.n)*10/float64(s.fps)
			row(s.buf[:], s.kind, s.id, uint32(uint64(tenths+0.01)%(1<<valueBits)))
			s.rest, s.n = s.buf[:], s.n+1
		}
		c := copy(p[total:], s.rest)
		s.rest, total = s.rest[c:], total+c
	}
	return total, nil
}

// stripInput is the ffmpeg input arguments that read a beacon strip.
func stripInput(fps int, path string) []string {
	return []string{"-f", "rawvideo", "-pix_fmt", "gray", "-s", strconv.Itoa(beaconCells) + "x1", "-framerate", strconv.Itoa(fps), "-i", path}
}

// overlayStrip lays input n over the bottom of the graph's [under] pad.
func overlayStrip(under string, n, w, h int) string {
	return fmt.Sprintf("[%d:v]scale=%d:%d:flags=neighbor,format=yuv420p[strip];[%s][strip]overlay=x=0:y=%d", n, w, h/beaconRows, under, h-h/beaconRows)
}

// Decode reads the beacon out of a frame. ok is false when the frame carries
// none or the strip is damaged.
func Decode(img image.Image) (b Beacon, ok bool) {
	r := img.Bounds()
	cw := float64(r.Dx()) / beaconCells
	y := r.Max.Y - r.Dy()/beaconRows/2 - 1
	var bits [beaconCells]uint32
	for i := range bits {
		x := r.Min.X + int((float64(i)+0.5)*cw)
		cr, cg, cb, _ := img.At(x, y).RGBA()
		if (cr+cg+cb)/3 > 0x8000 {
			bits[i] = 1
		}
	}
	if bits[0] != 1 || bits[1] != 0 || bits[beaconCells-1] != 1 {
		return b, false
	}
	ones := uint32(0)
	for _, v := range bits[2 : beaconCells-1] {
		ones += v
	}
	if ones%2 != 0 {
		return b, false
	}
	read := func(from, n int) (v uint32) {
		for _, bit := range bits[from : from+n] {
			v = v<<1 | bit
		}
		return v
	}
	return Beacon{
		Kind:  Kind(read(2, kindBits)),
		ID:    int(read(2+kindBits, idBits)),
		Value: read(2+kindBits+idBits, valueBits),
	}, true
}
