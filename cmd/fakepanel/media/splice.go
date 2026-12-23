package media

import (
	"io"
	"time"

	"github.com/Exploitacious/tallylamp/internal/media/ts"
)

// PIDs ffmpeg gives a stream with one picture and two sounds.
const (
	pictureVPID = 0x100
	surroundPID = 0x101
	stereoPID   = 0x102
	tablePID    = 0x1000
)

// splice turns a stream with its sound in 5.1 and once more in stereo into one whose sound goes back and
// forth between the two, as an American station's does between programs and commercials. Every frame of
// sound has to travel in a packet of its own.
type splice struct {
	io.ReadCloser
	every  time.Duration
	tables []byte

	in, out []byte
	keep    map[uint16]bool
	cc      map[uint16]uint8
	err     error
}

func newSplice(r io.ReadCloser, video, audio string, every time.Duration) *splice {
	kind := uint8(0x1b)
	if video == "hevc" {
		kind = 0x24
	}
	p := &ts.Program{Number: 1, PMT: tablePID, PCR: pictureVPID,
		Video: &ts.Stream{PID: pictureVPID, Type: kind, Codec: video}, Audio: (&ts.Stream{PID: surroundPID}).As(audio)}
	return &splice{ReadCloser: r, every: every, tables: p.Tables(true, true), keep: map[uint16]bool{}, cc: map[uint16]uint8{}}
}

func (s *splice) Read(b []byte) (int, error) {
	for len(s.out) == 0 {
		if s.err != nil {
			return 0, s.err
		}
		buf := make([]byte, 64<<10)
		n, err := s.ReadCloser.Read(buf)
		s.in, s.err = append(s.in, buf[:n]...), err
		at := 0
		for ; len(s.in)-at >= ts.PacketSize; at += ts.PacketSize {
			s.packet(s.in[at : at+ts.PacketSize])
		}
		s.in = append(s.in[:0:0], s.in[at:]...)
		ts.Renumber(s.out, s.cc)
	}
	n := copy(b, s.out)
	s.out = s.out[n:]
	return n, nil
}

func (s *splice) packet(p ts.Packet) {
	switch pid := p.PID(); pid {
	case 0:
		s.out = append(s.out, s.tables...)
	case surroundPID, stereoPID:
		if b := p.Payload(); p.Starts() && len(b) >= 14 {
			at := int64(b[9]>>1&7)<<30 | int64(b[10])<<22 | int64(b[11]>>1)<<15 | int64(b[12])<<7 | int64(b[13]>>1)
			commercials := at/int64(s.every.Seconds()*ts.Rate)%2 == 1
			s.keep[pid] = commercials == (pid == stereoPID)
		}
		if s.keep[pid] {
			ts.SetPID(p, surroundPID)
			s.out = append(s.out, p...)
		}
	case pictureVPID:
		s.out = append(s.out, p...)
	}
}
