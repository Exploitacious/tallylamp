package mkv

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"io"
	"runtime"
	"slices"
	"testing"
	"time"
)

// Matroska's own rules for lacing, from the format's specification.
func TestLacing(t *testing.T) {
	frames := [][]byte{bytes.Repeat([]byte{1}, 800), bytes.Repeat([]byte{2}, 500), bytes.Repeat([]byte{3}, 1000)}
	all := slices.Concat(frames...)
	for name, c := range map[string]struct {
		kind byte
		head []byte
	}{
		// 800 = 255*3+35, 500 = 255+245
		"Xiph": {1, []byte{2, 255, 255, 255, 35, 255, 245}},
		// 800 in two bytes, then -300 with the bias of a two-byte number
		"EBML": {3, []byte{2, 0x43, 0x20, 0x5E, 0xD3}},
	} {
		got, err := unlace(append(slices.Clone(c.head), all...), c.kind)
		if err != nil || len(got) != 3 {
			t.Fatalf("%s: %d frames, %v", name, len(got), err)
		}
		for i := range got {
			if !bytes.Equal(got[i], frames[i]) {
				t.Errorf("%s: frame %d has %d bytes", name, i, len(got[i]))
			}
		}
	}
	got, err := unlace(append([]byte{1}, "aabb"...), 2)
	if err != nil || len(got) != 2 || string(got[1]) != "bb" {
		t.Errorf("fixed: %q %v", got, err)
	}
	for _, bad := range [][]byte{nil, {5}, {1, 255}, {2, 0x43}, {2, 0xFF, 0xFF, 1}, {1, 9, 1}} {
		for kind := byte(1); kind <= 3; kind++ {
			if fs, err := unlace(bad, kind); err == nil && len(slices.Concat(fs...)) > len(bad) {
				t.Errorf("lacing %d of %v: %v", kind, bad, fs)
			}
		}
	}
}

func track(number uint64, kind uint64, codec string, more ...func([]byte) []byte) func([]byte) []byte {
	return func(b []byte) []byte {
		return put(b, idTrackEntry, func(b []byte) []byte {
			b = putUint(b, 0xD7, number)
			b = putUint(b, 0x83, kind)
			b = putBytes(b, 0x86, []byte(codec))
			for _, m := range more {
				b = m(b)
			}
			return b
		})
	}
}

func compression(algo uint64, settings []byte) func([]byte) []byte {
	return func(b []byte) []byte {
		return put(b, 0x6D80, func(b []byte) []byte {
			return put(b, 0x6240, func(b []byte) []byte {
				return put(b, 0x5034, func(b []byte) []byte {
					return putBytes(putUint(b, 0x4254, algo), 0x4255, settings)
				})
			})
		})
	}
}

func simple(track, rel int, flags byte, data string) func([]byte) []byte {
	return func(b []byte) []byte {
		return putBytes(b, idSimpleBlock, append([]byte{0x80 | byte(track), byte(rel >> 8), byte(rel), flags}, data...))
	}
}

// open appends an element of unknown length.
func open(b []byte, id uint32) []byte {
	return append(putID(b, id), 0x01, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF)
}

// A file with what muxers of the last twenty years do: clusters without a
// length, voids and checksums, stripped headers, compressed subtitles, groups
// with durations, and damage in the middle.
func TestOddFile(t *testing.T) {
	var z bytes.Buffer
	w := zlib.NewWriter(&z)
	w.Write([]byte("hello"))
	w.Close()

	b := put(nil, idEBML, func(b []byte) []byte { return putBytes(b, idDocType, []byte("matroska")) })
	b = open(b, idSegment)
	b = putBytes(b, idVoid, make([]byte, 90))
	b = put(b, idInfo, func(b []byte) []byte {
		b = putBytes(b, idCRC, []byte{1, 2, 3, 4})
		b = putUint(b, idScale, 1_000_000)
		return putBytes(b, idDuration, binary.BigEndian.AppendUint32(nil, 0x461C4000)) // 10000.0
	})
	b = put(b, idTracks, func(b []byte) []byte {
		b = track(1, 1, "V_MPEG4/ISO/AVC", compression(3, []byte{0, 0, 1}))(b)
		b = track(2, 2, "A_AAC", func(b []byte) []byte { return putUint(b, 0x56AA, 20_000_000) })(b)
		return track(3, 17, "S_TEXT/UTF8", compression(0, nil))(b)
	})
	b = open(b, idCluster)
	b = putUint(b, idTimestamp, 1000)
	b = simple(1, 0, 0x80, "key")(b)
	b = simple(2, 20, 0x80, "snd")(b)
	b = simple(9, 0, 0x80, "a track nobody declared")(b)
	b = put(b, idBlockGroup, func(b []byte) []byte {
		b = putUint(b, idBlockDur, 1500)
		return putBytes(b, idBlock, append([]byte{0x83, 0, 40, 0}, z.Bytes()...))
	})
	b = put(b, idBlockGroup, func(b []byte) []byte {
		b = putBytes(b, idBlock, []byte{0x81, 0, 80, 0, 'p'})
		return putBytes(b, idReference, []byte{0xD8})
	})
	b = append(b, 0, 0, 0, 0xFF, 0x1F, 0x43, 7, 7) // damage
	b = open(b, idCluster)
	b = putUint(b, idTimestamp, 3000)
	b = simple(1, -5, 0x80, "next")(b)
	b = putBytes(b, idTags, make([]byte, 10))

	h, err := ReadHeader(From(bytes.NewReader(b)))
	if err != nil {
		t.Fatal(err)
	}
	if h.Duration != 10*time.Second || len(h.Tracks) != 3 || h.HasCues() {
		t.Errorf("header: %+v", h)
	}
	type seen struct {
		track uint64
		at    time.Duration
		dur   time.Duration
		key   bool
		data  string
	}
	var got []seen
	s := h.Scan(From(bytes.NewReader(b)), h.FirstCluster)
	for {
		k, err := s.Next(func(*Block) Want { return Take })
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, seen{k.Track.Number, k.Time, k.Dur, k.Key, string(k.Frames[0])})
	}
	want := []seen{
		{1, time.Second, 0, true, "\x00\x00\x01key"},
		{2, time.Second, 0, true, "snd"}, // 20 ms later, less 20 ms of codec delay
		{3, 1040 * time.Millisecond, 1500 * time.Millisecond, true, "hello"},
		{1, 1080 * time.Millisecond, 0, false, "\x00\x00\x01p"},
		{1, 2995 * time.Millisecond, 0, true, "\x00\x00\x01next"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
	if !s.Damaged() {
		t.Error("the damage went unnoticed")
	}
}

// What a file unpacks to is bounded for a block, not for each of the 256 frames in it, and what
// its header takes for all the elements of it together.
func TestALittleDoesNotBecomeALot(t *testing.T) {
	var z bytes.Buffer
	w := zlib.NewWriter(&z)
	w.Write(make([]byte, 8<<20))
	w.Close()
	head := func(more func([]byte) []byte) []byte {
		b := put(nil, idEBML, func(b []byte) []byte { return putBytes(b, idDocType, []byte("matroska")) })
		b = more(open(b, idSegment))
		b = open(b, idCluster)
		return putUint(b, idTimestamp, 0)
	}
	tracks := func(b []byte) []byte { return put(b, idTracks, track(1, 1, "V_MPEG4/ISO/AVC", compression(0, nil))) }

	b := simple(1, 0, 0x84, "\xff"+string(bytes.Repeat(z.Bytes(), 256)))(head(tracks)) // laced, all of one size
	h, err := ReadHeader(From(bytes.NewReader(b)))
	if err != nil {
		t.Fatal(err)
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err = h.Scan(From(bytes.NewReader(b)), h.FirstCluster).Next(func(*Block) Want { return Take })
	runtime.ReadMemStats(&after)
	if got := (after.TotalAlloc - before.TotalAlloc) >> 20; err == nil || got > 600 {
		t.Errorf("a block of %d KB: %v, and %d MB for it", len(b)>>10, err, got)
	}

	const part = maxHeader/2 + 1
	b = head(func(b []byte) []byte {
		b = putBytes(tracks(b), idSeekHead, putBytes(nil, idVoid, make([]byte, part)))
		return putBytes(b, idSeekHead, putBytes(nil, idVoid, make([]byte, part)))
	})
	if _, err := ReadHeader(From(bytes.NewReader(b))); err == nil {
		t.Error("a header of twice the limit in two parts")
	}
}

// What WriteSound writes, the reader reads.
func TestWriteSound(t *testing.T) {
	in := []Packet{{0, []byte("one")}, {21333 * time.Microsecond, []byte("two")}, {3 * time.Hour, bytes.Repeat([]byte{9}, 70000)}}
	b := WriteSound(Sound{CodecID: "A_DTS", Private: []byte{1, 2}, Rate: 48000, Channels: 6}, in)
	h, err := ReadHeader(From(bytes.NewReader(b)))
	if err != nil {
		t.Fatal(err)
	}
	if x := h.Tracks[0]; x.CodecID != "A_DTS" || x.Rate != 48000 || x.Channels != 6 || !bytes.Equal(x.Private, []byte{1, 2}) {
		t.Errorf("track %+v", x)
	}
	s := h.Scan(From(bytes.NewReader(b)), h.FirstCluster)
	for _, p := range in {
		k, err := s.Next(func(*Block) Want { return Take })
		if err != nil || k.Time != p.At || !bytes.Equal(k.Frames[0], p.Data) {
			t.Fatalf("got %+v %v, want %v", k, err, p.At)
		}
	}
}

// Nothing a stranger sends may crash, hang or eat the memory.
func FuzzRead(f *testing.F) {
	f.Add(WriteSound(Sound{CodecID: "A_AC3", Rate: 48000, Channels: 2}, []Packet{{0, []byte("x")}, {time.Second, []byte("y")}}))
	f.Add([]byte{0x1A, 0x45, 0xDF, 0xA3, 0x84, 0x42, 0x82, 0x81, 'x'})
	f.Fuzz(func(t *testing.T, b []byte) {
		src := From(bytes.NewReader(b))
		h, err := ReadHeader(src)
		if err != nil {
			return
		}
		_ = h.ReadCues(src)
		s := h.Scan(src, h.FirstCluster)
		for i := 0; ; i++ {
			k, err := s.Next(func(k *Block) Want { return Want(k.Pos%2) + Take })
			if err != nil {
				if !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) && err.Error() == "" {
					t.Error("an error without words")
				}
				break
			}
			if k == nil || i > len(b) {
				t.Fatal("the scan does not advance")
			}
		}
	})
}

// Strict readers take a track as it is or with the first bytes of its frames left off, and refuse
// the whole file for anything else, also in a track that is switched off.
func TestPacked(t *testing.T) {
	encoding := func(more ...func([]byte) []byte) func([]byte) []byte {
		return func(b []byte) []byte {
			return put(b, 0x6D80, func(b []byte) []byte {
				return put(b, 0x6240, func(b []byte) []byte {
					for _, m := range more {
						b = m(b)
					}
					return b
				})
			})
		}
	}
	number := func(id uint32, v uint64) func([]byte) []byte {
		return func(b []byte) []byte { return putUint(b, id, v) }
	}
	off := func(b []byte) []byte { return putUint(b, 0xB9, 0) }
	stripping := func(b []byte) []byte {
		return put(b, 0x5034, func(b []byte) []byte { return putUint(b, 0x4254, 3) })
	}
	for name, c := range map[string]struct {
		more   []func([]byte) []byte
		packed bool
	}{
		"nothing":                      {nil, false},
		"stripped":                     {[]func([]byte) []byte{compression(3, []byte{1})}, false},
		"zlib":                         {[]func([]byte) []byte{compression(0, nil)}, true},
		"zlib without saying so":       {[]func([]byte) []byte{encoding()}, true},
		"bzip2":                        {[]func([]byte) []byte{compression(1, nil)}, true},
		"encrypted":                    {[]func([]byte) []byte{encoding(number(0x5033, 1))}, true},
		"stripped, out of turn":        {[]func([]byte) []byte{encoding(number(0x5031, 1), stripping)}, true},
		"stripped, private data too":   {[]func([]byte) []byte{encoding(number(0x5032, 3))}, true},
		"zlib in a switched-off track": {[]func([]byte) []byte{compression(0, nil), off}, true},
	} {
		b := put(nil, idEBML, func(b []byte) []byte { return putBytes(b, idDocType, []byte("matroska")) })
		b = open(b, idSegment)
		b = put(b, idTracks, func(b []byte) []byte {
			b = track(1, 1, "V_MPEG4/ISO/AVC")(b)
			return track(2, 17, "S_HDMV/PGS", c.more...)(b)
		})
		b = open(b, idCluster)
		h, err := ReadHeader(From(bytes.NewReader(b)))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if h.Packed != c.packed {
			t.Errorf("%s: packed %v", name, h.Packed)
		}
	}
}
