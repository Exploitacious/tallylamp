package media

import (
	"context"
	"errors"
	"io"
	"time"
)

const tsPacket = 188

// Trickle is how much slower than it plays a live stream comes in while it is new, in hundredths.
const Trickle = 55

// Pace is how a stream goes out.
type Pace struct {
	Burst   time.Duration // media sent at once
	Trickle time.Duration // for so long after that it comes slower than it plays (Trickle), and what is late by then at twice the speed
	Radio   bool          // there is no picture, so the clock is the sound's
}

// PacedTS hands on an MPEG-TS stream at the speed its timestamps play, after a
// first burst of media: the way a provider answers a new viewer.
func PacedTS(ctx context.Context, dst io.Writer, src io.Reader, pace Pace) error {
	var (
		buf           = make([]byte, 0, 64*tsPacket)
		chunk         = make([]byte, 32*tsPacket)
		first   int64 = -1
		started time.Time
	)
	flush := func() error {
		if len(buf) == 0 {
			return nil
		}
		_, err := dst.Write(buf)
		buf = buf[:0]
		return err
	}
	for {
		// A generator slower than the clock never waits below, so the caller's
		// cancel is checked here too.
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := io.ReadFull(src, chunk)
		for off := 0; off+tsPacket <= n; off += tsPacket {
			p := chunk[off : off+tsPacket]
			if pts, ok := clockPTS(p, pace.Radio); ok {
				if first < 0 {
					first, started = pts, time.Now()
				}
				// 33-bit timestamps wrap.
				ahead := time.Duration((pts-first)&(1<<33-1)) * time.Second / 90000
				if ahead > 12*time.Hour {
					ahead = 0 // a reordered frame just before the first one
				}
				if wait := due(ahead-pace.Burst, pace.Trickle) - time.Since(started); wait > 0 {
					if err := flush(); err != nil {
						return err
					}
					select {
					case <-ctx.Done():
						return ctx.Err()
					case <-time.After(wait):
					}
				}
			}
			buf = append(buf, p...)
			if len(buf) == cap(buf) {
				if err := flush(); err != nil {
					return err
				}
			}
		}
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return flush()
		}
		if err != nil {
			return errors.Join(flush(), err)
		}
		if err := flush(); err != nil {
			return err
		}
	}
}

// due is when media goes out that plays so long after what went out at once.
func due(after, trickles time.Duration) time.Duration {
	slow := trickles * Trickle / 100
	switch {
	case trickles <= 0 || after <= 0:
		return after
	case after <= slow:
		return after * 100 / Trickle
	}
	return max(after, trickles+(after-slow)/2)
}

// clockPTS is the presentation time of a packet that starts a video frame, or with
// radio a piece of sound.
func clockPTS(p []byte, radio bool) (int64, bool) {
	if p[0] != 0x47 || p[1]&0x40 == 0 { // not the start of a PES packet
		return 0, false
	}
	i := 4
	if p[3]&0x20 != 0 { // adaptation field
		i += 1 + int(p[4])
	}
	if p[3]&0x10 == 0 || i+14 > len(p) {
		return 0, false
	}
	h := p[i:]
	if h[0] != 0 || h[1] != 0 || h[2] != 1 || !radio && h[3]&0xF0 != 0xE0 || radio && h[3]&0xE0 != 0xC0 || h[7]&0x80 == 0 {
		return 0, false
	}
	t := h[9:14]
	return int64(t[0]&0x0E)<<29 | int64(t[1])<<22 | int64(t[2]&0xFE)<<14 | int64(t[3])<<7 | int64(t[4])>>1, true
}

// PicturePTS is the presentation time of a packet that starts a video frame.
func PicturePTS(p []byte) (int64, bool) { return clockPTS(p, false) }
