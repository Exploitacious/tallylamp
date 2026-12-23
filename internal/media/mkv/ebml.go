// Package mkv reads Matroska and WebM files: the header, the cue index, and the
// frames inside any stretch of clusters. It asks its source for exactly the
// bytes it needs, so the source may be a file that is still arriving, and it
// treats every number in a file as untrusted.
package mkv

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
)

// Element ids used here, with their length markers.
const (
	idEBML        = 0x1A45DFA3
	idDocType     = 0x4282
	idVoid        = 0xEC
	idCRC         = 0xBF
	idSegment     = 0x18538067
	idSeekHead    = 0x114D9B74
	idSeek        = 0x4DBB
	idSeekID      = 0x53AB
	idSeekPos     = 0x53AC
	idInfo        = 0x1549A966
	idScale       = 0x2AD7B1
	idDuration    = 0x4489
	idTracks      = 0x1654AE6B
	idTrackEntry  = 0xAE
	idCues        = 0x1C53BB6B
	idCuePoint    = 0xBB
	idCueTime     = 0xB3
	idCuePos      = 0xB7
	idCueTrack    = 0xF7
	idCueCluster  = 0xF1
	idCluster     = 0x1F43B675
	idTimestamp   = 0xE7
	idSimpleBlock = 0xA3
	idBlockGroup  = 0xA0
	idBlock       = 0xA1
	idBlockDur    = 0x9B
	idReference   = 0xFB
	idChapters    = 0x1043A770
	idTags        = 0x1254C367
	idAttachments = 0x1941A469
)

// sizeUnknown marks an element whose length the writer did not know.
const sizeUnknown = -1

var (
	// ErrNotMKV means the bytes are something else.
	ErrNotMKV = errors.New("mkv: not a Matroska file")
	errBad    = errors.New("mkv: damaged file")
)

// Source is where the bytes come from. ReadSome waits until at least min bytes
// at off are there and returns as many of p as it can without waiting longer.
// Past the end of the file it returns io.EOF, with whatever it had.
type Source interface {
	ReadSome(p []byte, min int, off int64) (int, error)
}

// From adapts an io.ReaderAt whose bytes are all there.
func From(r io.ReaderAt) Source { return readerAt{r} }

type readerAt struct{ r io.ReaderAt }

func (s readerAt) ReadSome(p []byte, min int, off int64) (int, error) {
	n, err := s.r.ReadAt(p, off)
	if n >= min {
		err = nil
	}
	return n, err
}

// cursor reads forward through a source with a small window, so that small
// elements cost no call each and large payloads are not copied twice.
type cursor struct {
	src Source
	pos int64
	win []byte // bytes held, starting at at
	at  int64
	buf []byte
}

const window = 64 << 10

// peek returns n bytes at the position without moving. n must be at most window.
func (c *cursor) peek(n int) ([]byte, error) {
	if c.pos >= c.at && c.pos+int64(n) <= c.at+int64(len(c.win)) {
		i := int(c.pos - c.at)
		return c.win[i : i+n], nil
	}
	if c.buf == nil {
		c.buf = make([]byte, window)
	}
	got, err := c.src.ReadSome(c.buf, n, c.pos)
	c.win, c.at = c.buf[:got], c.pos
	if got >= n {
		return c.win[:n], nil
	}
	if err == nil || err == io.EOF {
		err = io.ErrUnexpectedEOF
		if got == 0 {
			err = io.EOF
		}
	}
	return nil, err
}

// take reads n bytes into a new slice and moves past them.
func (c *cursor) take(n int64) ([]byte, error) {
	p := make([]byte, n)
	return p, c.fill(p)
}

func (c *cursor) fill(p []byte) error {
	done := 0
	if c.pos >= c.at && c.pos < c.at+int64(len(c.win)) {
		done = copy(p, c.win[c.pos-c.at:])
	}
	for done < len(p) {
		if len(p)-done < window/2 {
			b, err := c.peekAt(c.pos+int64(done), len(p)-done)
			if err != nil {
				return err
			}
			done += copy(p[done:], b)
			break
		}
		n, err := c.src.ReadSome(p[done:], len(p)-done, c.pos+int64(done))
		done += n
		if done < len(p) {
			if err == nil || err == io.EOF {
				err = io.ErrUnexpectedEOF
			}
			return err
		}
	}
	c.pos += int64(len(p))
	return nil
}

func (c *cursor) peekAt(pos int64, n int) ([]byte, error) {
	was := c.pos
	c.pos = pos
	b, err := c.peek(n)
	c.pos = was
	return b, err
}

// element reads an element header. It returns the id, the payload size
// (sizeUnknown when unknown) and leaves the position at the payload.
func (c *cursor) element() (id uint32, size int64, err error) {
	b, err := c.peek(1)
	if err != nil {
		return 0, 0, err
	}
	n := idLength(b[0])
	if n == 0 {
		return 0, 0, errBad
	}
	if b, err = c.peek(n + 1); err != nil {
		return 0, 0, truncated(err)
	}
	for _, v := range b[:n] {
		id = id<<8 | uint32(v)
	}
	m := sizeLength(b[n])
	if m == 0 {
		return 0, 0, errBad
	}
	if b, err = c.peek(n + m); err != nil {
		return 0, 0, truncated(err)
	}
	size = vintValue(b[n : n+m])
	c.pos += int64(n + m)
	return id, size, nil
}

// truncated turns an end in the middle of something into an error that is not
// mistaken for a clean end.
func truncated(err error) error {
	if err == io.EOF {
		return io.ErrUnexpectedEOF
	}
	return err
}

func idLength(b byte) int {
	for n := 1; n <= 4; n++ {
		if b&(0x80>>(n-1)) != 0 {
			return n
		}
	}
	return 0
}

func sizeLength(b byte) int {
	for n := 1; n <= 8; n++ {
		if b&(0x80>>(n-1)) != 0 {
			return n
		}
	}
	return 0
}

// vintValue reads a variable-length integer whose length is len(b).
func vintValue(b []byte) int64 {
	v := uint64(b[0]) & (0xFF >> len(b))
	ones := v == 0xFF>>len(b)
	for _, c := range b[1:] {
		v = v<<8 | uint64(c)
		ones = ones && c == 0xFF
	}
	if ones {
		return sizeUnknown
	}
	return int64(v)
}

// each walks the elements inside b.
func each(b []byte, fn func(id uint32, b []byte) error) error {
	for len(b) > 0 {
		n := idLength(b[0])
		if n == 0 || len(b) < n+1 {
			return errBad
		}
		var id uint32
		for _, v := range b[:n] {
			id = id<<8 | uint32(v)
		}
		m := sizeLength(b[n])
		if m == 0 || len(b) < n+m {
			return errBad
		}
		size := vintValue(b[n : n+m])
		b = b[n+m:]
		if size == sizeUnknown || size > int64(len(b)) {
			return errBad
		}
		if err := fn(id, b[:size]); err != nil {
			return err
		}
		b = b[size:]
	}
	return nil
}

func uintOf(b []byte) uint64 {
	var v uint64
	for _, c := range b {
		v = v<<8 | uint64(c)
	}
	return v
}

func floatOf(b []byte) float64 {
	switch len(b) {
	case 4:
		return float64(math.Float32frombits(binary.BigEndian.Uint32(b)))
	case 8:
		return math.Float64frombits(binary.BigEndian.Uint64(b))
	}
	return 0
}

func textOf(b []byte) string {
	for i, c := range b {
		if c == 0 {
			b = b[:i]
			break
		}
	}
	return string(b)
}

func tooLarge(what string, n int64) error {
	return fmt.Errorf("mkv: %s of %d bytes is too large", what, n)
}
