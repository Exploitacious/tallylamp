package mp4

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"math/rand/v2"
	"testing"
)

func unhex(t testing.TB, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// Decoder configurations written by x264, x265 and SVT-AV1 for known pictures.
func TestVideoConfig(t *testing.T) {
	for _, c := range []struct {
		name  string
		parse func([]byte) (VideoConfig, error)
		hex   string
		want  VideoConfig
	}{
		{"H.264, 1080p at 23.976", ParseAVCC, "014d4028ffe10018674d4028eca03c0113f2e022000007d2000177001e30632c01000468ce0fc8",
			VideoConfig{Codec: "h264", String: "avc1.4D4028", Width: 1920, Height: 1080, Depth: 8, Chroma: 1, FPS: 24000.0 / 1001, SarNum: 1, SarDen: 1, LengthSize: 4, Complete: true}},
		{"H.264, interlaced PAL", ParseAVCC, "014d401effe10018674d401ef405a126c104000003000400000300c87c50aa8001000468de0fc8",
			VideoConfig{Codec: "h264", String: "avc1.4D401E", Width: 720, Height: 576, Depth: 8, Chroma: 1, Interlaced: true, FPS: 25, SarNum: 16, SarDen: 11, LengthSize: 4, Complete: true}},
		{"H.264, 10 bit", ParseAVCC, "016e0020ffe10019676e0020a6cb402802dd80880000030008000003032078c19501000468ce0fc8fdfafa00",
			VideoConfig{Codec: "h264", String: "avc1.6E0020", Width: 1280, Height: 720, Depth: 10, Chroma: 1, FPS: 50, SarNum: 1, SarDen: 1, LengthSize: 4, Complete: true}},
		{"HEVC, wide HDR", ParseHVCC, "01022000000090000000000096f000fcfdfafa00000f03200001001840010c01ffff0220000003009000000300000300969594092100010030420101022000000300900000030000030096a001e0200651f2b6595952930bc05a84880482000003000200000300301022000100064401c073c189",
			VideoConfig{Codec: "hevc", String: "hvc1.2.4.L150.90", Width: 3840, Height: 1608, Depth: 10, Chroma: 1, FPS: 24, SarNum: 1, SarDen: 1, Color: Color{Primaries: 9, Transfer: 16, Matrix: 9}, LengthSize: 4, Complete: true}},
		{"AV1, 10 bit", ParseAV1C, "81054c00",
			VideoConfig{Codec: "av1", String: "av01.0.05M.10", Depth: 10, Chroma: 1, Complete: true}},
	} {
		got, err := c.parse(unhex(t, c.hex))
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s:\n got %+v\nwant %+v", c.name, got, c.want)
		}
	}
}

// A record made from the parameter sets alone is the one the encoder wrote.
func TestConfigFromParameterSets(t *testing.T) {
	avc := unhex(t, "016e0020ffe10019676e0020a6cb402802dd80880000030008000003032078c19501000468ce0fc8fdfafa00")
	got, err := AVCC(avc[8:8+25], avc[36:40])
	if err != nil || !bytes.Equal(got, avc) {
		t.Errorf("H.264: %v\n got %x\nwant %x", err, got, avc)
	}
	hevc := unhex(t, "01022000000090000000000096f000fcfdfafa00000f03200001001840010c01ffff0220000003009000000300000300969594092100010030420101022000000300900000030000030096a001e0200651f2b6595952930bc05a84880482000003000200000300301022000100064401c073c189")
	sets := map[byte][]byte{}
	if err := eachHVCC(hevc, func(typ byte, nal []byte) error { sets[typ] = nal; return nil }); err != nil {
		t.Fatal(err)
	}
	got, err = HVCC(sets[nalVPS], sets[nalSPS], sets[nalPPS])
	if err != nil {
		t.Fatal(err)
	}
	a, _ := ParseHVCC(got)
	if b, _ := ParseHVCC(hevc); a != b || !bytes.Equal(got[:13], hevc[:13]) || got[21] != hevc[21] {
		t.Errorf("HEVC: got %+v from %x, want %+v", a, got[:23], b)
	}
	if _, err := HVCC(sets[nalVPS], sets[nalSPS][:9], sets[nalPPS]); err == nil {
		t.Error("made a record from half a parameter set")
	}
}

func TestSoundConfig(t *testing.T) {
	for _, c := range []struct {
		hex  string
		want AACConfig
	}{
		{"1190", AACConfig{Object: 2, Rate: 48000, Channels: 2, Frame: 1024}},
		{"11b0", AACConfig{Object: 2, Rate: 48000, Channels: 6, Frame: 1024}},
		{"2b118800", AACConfig{Object: 5, Rate: 24000, Channels: 2, Frame: 1024}}, // HE-AAC, 48 kHz out
		{"1210", AACConfig{Object: 2, Rate: 44100, Channels: 2, Frame: 1024}},
	} {
		if got, err := ParseASC(unhex(t, c.hex)); err != nil || got != c.want {
			t.Errorf("%s: %+v %v", c.hex, got, err)
		}
	}
	if b, err := ASC(48000, 6); err != nil || !bytes.Equal(b, []byte{0x11, 0xB0}) {
		t.Errorf("made %x %v", b, err)
	}
	if _, err := ASC(47999, 2); err == nil {
		t.Error("a rate AAC does not have")
	}
	// A 384 kbit/s 5.1 frame at 48 kHz: fscod 0, frmsizecod 28, bsid 8, acmod 7, lfe.
	frame := append([]byte{0x0B, 0x77, 0, 0, 0x1C, 0x40, 0xE1, 0x00}, make([]byte, 1528)...)
	codec, conf, n, err := AC3Config(frame)
	if err != nil || codec != "ac3" || n != 1536 || !bytes.Equal(conf, []byte{0x10, 0x3D, 0xC0}) {
		t.Errorf("AC-3: %s %x %d %v", codec, conf, n, err)
	}
}

// A damaged index is an error, never a crash or a huge allocation.
func TestDamagedIndex(t *testing.T) {
	good := movie()
	if f, err := Parse(bytes.NewReader(good), int64(len(good))); err != nil || len(f.Tracks) != 1 {
		t.Fatalf("the undamaged file: %v", err)
	} else if s, err := f.Tracks[0].Samples(); err != nil || len(s) != 3 || s[2].Offset != 40+10+20 || s[1].PTS != 100+50 || !s[0].Key || s[1].Key {
		t.Fatalf("its samples: %+v %v", s, err)
	} else if leans, err := f.Tracks[0].Leans(); leans || err != nil {
		t.Fatalf("leans: %v %v", leans, err)
	}
	rnd := rand.New(rand.NewPCG(3, 4))
	for range 20000 {
		b := bytes.Clone(good)
		for range 1 + rnd.IntN(4) {
			i := rnd.IntN(len(b))
			b[i] = byte(rnd.Uint32())
			if rnd.IntN(3) == 0 && i+4 < len(b) {
				binary.BigEndian.PutUint32(b[i:], rnd.Uint32())
			}
		}
		f, err := Parse(bytes.NewReader(b), int64(len(b)))
		if err != nil {
			continue
		}
		for _, t := range f.Tracks {
			_, _ = t.Samples()
			_, _ = t.Leans()
		}
	}
}

// movie is a small file with one track of three samples in one chunk.
func movie() []byte {
	n := func(v ...uint32) func([]byte) []byte {
		return func(b []byte) []byte {
			for _, x := range v {
				b = be32(b, x)
			}
			return b
		}
	}
	b := box(nil, "ftyp", func(b []byte) []byte { return append(b, "isom\x00\x00\x00\x00isom"...) })
	b = box(b, "mdat", func(b []byte) []byte { return zero(b, 100) })
	return box(b, "moov", func(b []byte) []byte {
		b = fullBox(b, "mvhd", 0, 0, func(b []byte) []byte { return zero(n(0, 0, 1000, 300)(b), 80) })
		return box(b, "trak", func(b []byte) []byte {
			b = fullBox(b, "tkhd", 0, 3, func(b []byte) []byte { return zero(n(0, 0, 1)(b), 68) })
			return box(b, "mdia", func(b []byte) []byte {
				b = fullBox(b, "mdhd", 0, 0, n(0, 0, 1000, 300, 0x55C40000))
				b = fullBox(b, "hdlr", 0, 0, func(b []byte) []byte { return zero(append(be32(b, 0), "vide"...), 13) })
				return box(b, "minf", func(b []byte) []byte {
					return box(b, "stbl", func(b []byte) []byte {
						b = fullBox(b, "stsd", 0, 0, func(b []byte) []byte {
							return box(be32(b, 1), "avc1", func(b []byte) []byte { return zero(b, 78) })
						})
						b = fullBox(b, "stts", 0, 0, n(1, 3, 100))
						b = fullBox(b, "ctts", 0, 0, n(2, 1, 0, 2, 50))
						b = fullBox(b, "stsc", 0, 0, n(1, 1, 3, 1))
						b = fullBox(b, "stsz", 0, 0, n(0, 3, 10, 20, 30))
						b = fullBox(b, "stco", 0, 0, n(1, 40))
						return fullBox(b, "stss", 0, 0, n(1, 1))
					})
				})
			})
		})
	})
}
