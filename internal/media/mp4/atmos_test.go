package mp4

import (
	"bytes"
	"math/rand/v2"
	"testing"
)

// syncFrame is an E-AC-3 frame as ETSI TS 102 366 lays its header out. The audio behind it is
// left empty: nothing here reads it.
type syncFrame struct {
	kind   uint32 // 0 independent, 1 dependent, 2 converted from AC-3
	fscod  uint32
	blocks uint32 // numblkscod: 3 means six blocks
	acmod  uint32
	lfe    uint32
	full   bool   // every optional field of the header is there
	extra  []byte // the additional bitstream information
	size   int    // bytes
}

func (f syncFrame) bytes() []byte {
	w := &bitWriter{}
	// some puts a field behind its flag when the header is to be full of them.
	some := func(bits int) {
		if !f.full {
			w.put(0, 1)
			return
		}
		w.put(1, 1)
		for ; bits > 16; bits -= 16 {
			w.put(0xFFFF, 16)
		}
		w.put(1<<bits-1, bits)
	}
	programs, blocks := 1, [...]int{1, 2, 3, 6}[f.blocks]
	if f.acmod == 0 {
		programs = 2
	}
	w.put(0x0B77, 16)
	w.put(f.kind, 2)
	w.put(0, 3)
	w.put(uint32(f.size/2-1), 11)
	w.put(f.fscod, 2)
	w.put(f.blocks, 2) // or the lower rate when fscod is 3, and then six blocks
	if f.fscod == 3 {
		blocks = 6
	}
	w.put(f.acmod, 3)
	w.put(f.lfe, 1)
	w.put(16, 5) // bsid of E-AC-3
	for range programs {
		w.put(27, 5)
		some(8)
	}
	if f.kind == 1 {
		some(16)
	}
	if !f.full {
		w.put(0, 1) // mixmdate
		w.put(0, 1) // infomdate
	} else {
		w.put(1, 1) // mixmdate
		if f.acmod > 2 {
			w.put(1, 2)
		}
		if f.acmod&1 != 0 && f.acmod > 2 {
			w.put(0x3F, 6)
		}
		if f.acmod&4 != 0 {
			w.put(0x3F, 6)
		}
		if f.lfe == 1 {
			some(5)
		}
		if f.kind == 0 {
			for range programs {
				some(6)
			}
			some(6)
			w.put(3, 2) // mixdef 3: as much mixing data as its own length says
			w.put(2, 5)
			w.put(0xFFFF, 16)
			w.put(0xFFFF, 16)
			if f.acmod < 2 {
				for range programs {
					some(14)
				}
			}
			w.put(1, 1) // frmmixcfginfoe
			for range blocks {
				if blocks == 1 {
					w.put(31, 5)
				} else {
					some(5)
				}
			}
		}
		w.put(1, 1) // infomdate
		w.put(0x1F, 5)
		if f.acmod == 2 {
			w.put(0xF, 4)
		}
		if f.acmod >= 6 {
			w.put(3, 2)
		}
		for range programs {
			some(8)
		}
		if f.fscod < 3 {
			w.put(1, 1)
		}
	}
	if f.kind == 0 && blocks != 6 {
		w.put(1, 1) // convsync
	}
	if f.kind == 2 {
		if blocks != 6 {
			w.put(1, 1)
		}
		w.put(0x3F, 6)
	}
	if f.extra == nil {
		w.put(0, 1)
	} else {
		w.put(1, 1)
		w.put(uint32(len(f.extra)-1), 6)
		for _, c := range f.extra {
			w.put(uint32(c), 8)
		}
	}
	return append(w.b, make([]byte, f.size-len(w.b))...)
}

// Dolby Atmos is told in the dec3 box, after the fields every E-AC-3 track has, and nothing else
// about the box changes.
func TestAtmosIsLabelled(t *testing.T) {
	joc := []byte{0x01, 16} // the flag, and sixteen objects
	plain := syncFrame{blocks: 3, acmod: 7, lfe: 1, size: 1792}
	// 1792 bytes for 1536 samples at 48 kHz are 448 kbit/s; acmod 7 and the low channel.
	record := []byte{0x0E, 0x00, 0x20, 0x0F, 0x00}
	label := []byte{0x01, 0x10}
	with := func(change func(*syncFrame)) syncFrame {
		f := plain
		change(&f)
		return f
	}
	for _, c := range []struct {
		name   string
		frames []syncFrame
		want   []byte // nil: whatever the record is without the mark, with the label behind it
	}{
		{"no mark", []syncFrame{plain}, record},
		{"Atmos", []syncFrame{with(func(f *syncFrame) { f.extra = joc })}, append(bytes.Clone(record), label...)},
		{"other additional information", []syncFrame{with(func(f *syncFrame) { f.extra = []byte{0x00, 16} })}, record},
		{"too little of it to say", []syncFrame{with(func(f *syncFrame) { f.extra = []byte{0x01} })}, record},
		{"behind every optional field", []syncFrame{with(func(f *syncFrame) { f.full, f.extra = true, joc })}, nil},
		{"two programs of one channel, one block", []syncFrame{{acmod: 0, full: true, extra: joc, size: 1792}}, nil},
		{"stereo, three blocks, 32 kHz", []syncFrame{{fscod: 2, blocks: 2, acmod: 2, full: true, extra: joc, size: 768}}, nil},
		{"a lower rate", []syncFrame{{fscod: 3, blocks: 1, acmod: 7, lfe: 1, full: true, extra: joc, size: 1792}}, nil},
		{"converted from AC-3", []syncFrame{{kind: 2, blocks: 3, acmod: 7, lfe: 1, full: true, extra: joc, size: 1792}}, nil},
		{"on the dependent substream", []syncFrame{plain, {kind: 1, blocks: 3, acmod: 6, full: true, extra: joc, size: 768}}, nil},
	} {
		var sample, unmarked []byte
		for _, f := range c.frames {
			sample = append(sample, f.bytes()...)
			f.extra = nil
			unmarked = append(unmarked, f.bytes()...)
		}
		want := c.want
		if want == nil {
			_, plainRecord, _, err := AC3Config(unmarked)
			if err != nil {
				t.Fatalf("%s: %v", c.name, err)
			}
			want = append(bytes.Clone(plainRecord), label...)
		}
		codec, conf, n, err := AC3Config(sample)
		if err != nil || codec != "eac3" || n == 0 || !bytes.Equal(conf, want) {
			t.Errorf("%s: %s % x, want % x (%v)", c.name, codec, conf, want, err)
		}
	}

	// A frame cut off anywhere, or one of noise, is never a crash, and a cut one is never Atmos.
	whole := with(func(f *syncFrame) { f.full, f.extra = true, joc }).bytes()
	for n := 8; n < 24; n++ {
		if _, conf, _, err := AC3Config(whole[:n]); err == nil && len(conf) > 6 {
			t.Errorf("%d bytes of a frame: % x", n, conf)
		}
	}
	rnd := rand.New(rand.NewPCG(5, 6))
	for range 20000 {
		b := bytes.Clone(whole[:64])
		for i := 2; i < len(b); i++ {
			if rnd.IntN(4) == 0 {
				b[i] = byte(rnd.Uint32())
			}
		}
		_, _, _, _ = AC3Config(b)
	}
}
