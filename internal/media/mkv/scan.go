package mkv

import (
	"encoding/binary"
	"errors"
	"io"
	"time"
)

// Limits on one element inside a cluster.
const (
	maxBlock  = 64 << 20
	maxResync = 32 << 20 // how far to look for the next cluster after damage
)

// Block is one block: usually one frame, several when laced.
type Block struct {
	Track   *Track
	Time    time.Duration // presentation time, codec delay taken off
	Dur     time.Duration // zero when the block does not say
	Key     bool
	Pos     int64 // of the block (or its group) in the file
	Cluster int64 // position of its cluster
	Frames  [][]byte
}

// Scanner reads blocks in file order.
type Scanner struct {
	h       *Header
	c       cursor
	tracks  map[uint64]*Track
	cluster int64 // position of the current cluster, -1 before the first
	stop    int64 // end of the current cluster's payload, or sizeUnknown
	time    int64 // cluster timestamp in units
	damaged bool
}

// Scan starts at a cluster.
func (h *Header) Scan(src Source, at int64) *Scanner {
	s := &Scanner{h: h, c: cursor{src: src, pos: at}, tracks: map[uint64]*Track{}, cluster: -1}
	for _, t := range h.Tracks {
		s.tracks[t.Number] = t
	}
	return s
}

// Pos is how far the scan has come.
func (s *Scanner) Pos() int64 { return s.c.pos }

// Damaged says whether bytes had to be skipped.
func (s *Scanner) Damaged() bool { return s.damaged }

// ErrStop is returned by Next when want ended the scan.
var ErrStop = errors.New("mkv: scan stopped")

// ErrDamaged is returned when nothing readable follows a damaged stretch.
var ErrDamaged = errors.New("mkv: too much damage to follow")

// Want says what to do with a block whose header has been read.
type Want int

const (
	Skip Want = iota // do not read the frames; Next goes on
	Take             // read the frames and return the block
	Bare             // return the block without its frames
	Stop             // end the scan without waiting for the frames
)

// Next returns the next block want asks for. It returns io.EOF at the end of
// the last cluster.
func (s *Scanner) Next(want func(*Block) Want) (*Block, error) {
	for {
		b, err := s.next(want)
		if errors.Is(err, errBad) {
			if err = s.resync(); err == nil {
				continue
			}
		}
		if err != nil {
			return nil, err
		}
		if b != nil {
			return b, nil
		}
	}
}

// next reads one element. It returns nil without an error when there was
// nothing to hand out.
func (s *Scanner) next(want func(*Block) Want) (*Block, error) {
	if s.h.end != sizeUnknown && s.c.pos >= s.h.end {
		return nil, io.EOF
	}
	if s.cluster >= 0 && s.stop != sizeUnknown && s.c.pos >= s.stop {
		s.cluster = -1
	}
	start := s.c.pos
	id, size, err := s.c.element()
	if err != nil {
		return nil, err
	}
	switch id {
	case idCluster:
		s.cluster, s.stop, s.time = start, sizeUnknown, 0
		if size != sizeUnknown {
			s.stop = s.c.pos + size
		}
		return nil, nil
	case idCues, idTags, idChapters, idAttachments, idSeekHead, idInfo, idTracks:
		s.cluster = -1
		if size < 0 {
			return nil, errBad
		}
		s.c.pos += size
		return nil, nil
	case idSegment, idEBML: // files glued together: the timestamps start again, which nothing here can follow
		return nil, io.EOF
	}
	if size < 0 || s.cluster < 0 && id != idVoid && id != idCRC {
		return nil, errBad
	}
	if s.stop != sizeUnknown && s.cluster >= 0 && s.c.pos+size > s.stop {
		return nil, errBad
	}
	switch id {
	case idTimestamp:
		if size > 8 {
			return nil, errBad
		}
		b, err := s.c.peek(int(size))
		if err != nil {
			return nil, truncated(err)
		}
		s.time = int64(min(uintOf(b), 1<<50))
	case idSimpleBlock, idBlockGroup:
		if size > maxBlock {
			return nil, errBad
		}
		end := s.c.pos + size
		b, err := s.block(id, start, end, want)
		if err != nil {
			return nil, err
		}
		s.c.pos = end
		return b, nil
	}
	s.c.pos += size
	return nil, nil
}

// block reads one SimpleBlock or BlockGroup that ends at end.
func (s *Scanner) block(id uint32, start, end int64, want func(*Block) Want) (*Block, error) {
	b := &Block{Pos: start, Cluster: s.cluster}
	at, size := s.c.pos, end-s.c.pos
	if id == idBlockGroup {
		at, size = 0, 0
		b.Key = true
		for s.c.pos < end {
			id, n, err := s.c.element()
			if err != nil {
				return nil, truncated(err)
			}
			if n < 0 || s.c.pos+n > end {
				return nil, errBad
			}
			switch id {
			case idBlock:
				at, size = s.c.pos, n
			case idReference:
				b.Key = false
			case idBlockDur:
				if n > 8 {
					return nil, errBad
				}
				v, err := s.c.peek(int(n))
				if err != nil {
					return nil, truncated(err)
				}
				b.Dur = s.h.nanos(int64(min(uintOf(v), 1<<50)))
			}
			s.c.pos += n
		}
		if size == 0 {
			return nil, nil
		}
		s.c.pos = at
	}
	head := int(min(size, 12))
	if head < 4 {
		return nil, errBad
	}
	p, err := s.c.peek(head)
	if err != nil {
		return nil, truncated(err)
	}
	n := sizeLength(p[0])
	if n == 0 || n+3 > head {
		return nil, errBad
	}
	b.Track = s.tracks[uint64(vintValue(p[:n]))]
	if b.Track == nil {
		return nil, nil
	}
	rel := int64(int16(binary.BigEndian.Uint16(p[n:])))
	flags := p[n+2]
	if id == idSimpleBlock {
		b.Key = flags&0x80 != 0
	}
	b.Time = s.h.nanos(s.time+rel) - b.Track.Delay
	switch want(b) {
	case Skip:
		return nil, nil
	case Bare:
		return b, nil
	case Stop:
		s.c.pos = start
		return nil, ErrStop
	}
	s.c.pos = at + int64(n+3)
	body, err := s.c.take(size - int64(n+3))
	if err != nil {
		return nil, truncated(err)
	}
	if b.Frames, err = unlace(body, flags>>1&3); err != nil {
		return nil, err
	}
	whole := 0
	for i, f := range b.Frames {
		if b.Frames[i], err = b.Track.plain(f); err != nil {
			return nil, err
		}
		if whole += len(b.Frames[i]); whole > maxBlock { // a little packs into a lot
			return nil, errBad
		}
	}
	return b, nil
}

// unlace splits a block body into its frames.
func unlace(b []byte, lacing byte) ([][]byte, error) {
	if lacing == 0 {
		return [][]byte{b}, nil
	}
	if len(b) == 0 {
		return nil, errBad
	}
	n := int(b[0]) + 1
	b = b[1:]
	sizes := make([]int, n)
	sum := 0
	switch lacing {
	case 1: // Xiph
		for i := range n - 1 {
			for {
				if len(b) == 0 {
					return nil, errBad
				}
				v := b[0]
				b = b[1:]
				sizes[i] += int(v)
				if v != 255 {
					break
				}
			}
			sum += sizes[i]
		}
	case 2: // fixed
		if len(b)%n != 0 {
			return nil, errBad
		}
		for i := range n - 1 {
			sizes[i] = len(b) / n
			sum += sizes[i]
		}
	case 3: // EBML: the first size, then differences
		for i := range n - 1 {
			if len(b) == 0 {
				return nil, errBad
			}
			m := sizeLength(b[0])
			if m == 0 || len(b) < m {
				return nil, errBad
			}
			v := int(vintValue(b[:m]))
			if i > 0 {
				v = sizes[i-1] + v - (1<<(7*m-1) - 1)
			}
			b = b[m:]
			if v < 0 || v > maxBlock {
				return nil, errBad
			}
			sizes[i] = v
			sum += v
		}
	}
	if sum > len(b) {
		return nil, errBad
	}
	sizes[n-1] = len(b) - sum
	out := make([][]byte, n)
	for i, v := range sizes {
		out[i] = b[:v:v]
		b = b[v:]
	}
	return out, nil
}

// resync looks for the next cluster after damage.
func (s *Scanner) resync() error {
	s.damaged = true
	s.cluster = -1
	from := s.c.pos + 1
	for s.c.pos = from; s.c.pos-from < maxResync; {
		b, err := s.c.peek(4)
		if err != nil {
			return err
		}
		if binary.BigEndian.Uint32(b) == idCluster {
			return nil
		}
		// Look through the rest of the window without a call per byte.
		i := int(s.c.pos-s.c.at) + 1
		w := s.c.win
		for i+4 <= len(w) && !(w[i] == 0x1F && binary.BigEndian.Uint32(w[i:]) == idCluster) {
			i++
		}
		s.c.pos = s.c.at + int64(i)
	}
	return ErrDamaged
}
