package mkv

import (
	"encoding/binary"
	"math"
	"time"
)

// Sound is a sound track to wrap.
type Sound struct {
	CodecID  string
	Private  []byte
	Rate     float64
	Channels int
}

// Packet is one frame of sound and when it is heard.
type Packet struct {
	At   time.Duration // not negative
	Data []byte
}

// WriteSound wraps frames in a small Matroska file, so that a decoder gets any
// codec with its configuration and exact times.
func WriteSound(s Sound, packets []Packet) []byte {
	size := 512 + len(s.Private)
	for _, p := range packets {
		size += len(p.Data) + 48
	}
	b := SoundHead(make([]byte, 0, size), s)
	for _, p := range packets {
		b = SoundPacket(b, p)
	}
	return b
}

// SoundHead begins such a file at the end of b, for frames that are still to come.
func SoundHead(b []byte, s Sound) []byte {
	b = put(b, idEBML, func(b []byte) []byte {
		b = putBytes(b, idDocType, []byte("matroska"))
		b = putUint(b, 0x4287, 4)
		return putUint(b, 0x4285, 2)
	})
	b = append(b, 0x18, 0x53, 0x80, 0x67, 0x01, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF) // Segment, open-ended
	b = put(b, idInfo, func(b []byte) []byte { return putUint(b, idScale, uint64(time.Microsecond)) })
	return put(b, idTracks, func(b []byte) []byte {
		return put(b, idTrackEntry, func(b []byte) []byte {
			b = putUint(b, 0xD7, 1)
			b = putUint(b, 0x73C5, 1)
			b = putUint(b, 0x83, 2)
			b = putBytes(b, 0x86, []byte(s.CodecID))
			if len(s.Private) > 0 {
				b = putBytes(b, 0x63A2, s.Private)
			}
			return put(b, 0xE1, func(b []byte) []byte {
				b = putBytes(b, 0xB5, binary.BigEndian.AppendUint64(nil, math.Float64bits(s.Rate)))
				return putUint(b, 0x9F, uint64(max(s.Channels, 1)))
			})
		})
	})
}

// SoundPacket adds the next frame.
func SoundPacket(b []byte, p Packet) []byte {
	return put(b, idCluster, func(b []byte) []byte {
		b = putUint(b, idTimestamp, uint64(p.At.Microseconds()))
		return put(b, idSimpleBlock, func(b []byte) []byte {
			return append(append(b, 0x81, 0, 0, 0x80), p.Data...)
		})
	})
}

// put appends an element whose body fn writes.
func put(b []byte, id uint32, fn func([]byte) []byte) []byte {
	b = putID(b, id)
	at := len(b)
	b = fn(append(b, 0x08, 0, 0, 0, 0)) // a five-byte length, filled in below
	binary.BigEndian.PutUint32(b[at+1:], uint32(len(b)-at-5))
	return b
}

func putID(b []byte, id uint32) []byte {
	for shift := 24; shift >= 0; shift -= 8 {
		if id>>shift != 0 {
			b = append(b, byte(id>>shift))
		}
	}
	return b
}

func putBytes(b []byte, id uint32, v []byte) []byte {
	return put(b, id, func(b []byte) []byte { return append(b, v...) })
}

func putUint(b []byte, id uint32, v uint64) []byte {
	return putBytes(b, id, binary.BigEndian.AppendUint64(nil, v))
}
