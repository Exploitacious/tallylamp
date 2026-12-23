package film

import (
	"context"
	"encoding/binary"
	"errors"
	"runtime"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/media/mp4"
)

// ---- MP4 files made of nothing but an index ----

func box(typ string, body ...[]byte) []byte {
	n := 8
	for _, b := range body {
		n += len(b)
	}
	out := append(u32s(uint32(n)), typ...)
	for _, b := range body {
		out = append(out, b...)
	}
	return out
}

func u32s(v ...uint32) []byte {
	b := make([]byte, 0, 4*len(v))
	for _, x := range v {
		b = binary.BigEndian.AppendUint32(b, x)
	}
	return b
}

// tables are the sample tables of a track.
type tables struct {
	picture     bool
	scale, step uint32 // of the clock, and what a sample lasts
	n           uint32 // samples
	alike       uint32 // the size of all of them; 0: sizes has one for each
	sizes       []uint32
	per         uint32 // samples in a chunk
	chunks      []uint32
	keys        []uint32 // nil: all
}

func (x tables) trak(id uint32) []byte {
	kind, entry := "soun", box("mp4a", make([]byte, 28))
	if x.picture {
		v := make([]byte, 78)
		binary.BigEndian.PutUint16(v[24:], 1920)
		binary.BigEndian.PutUint16(v[26:], 1080)
		kind, entry = "vide", box("hev1", v, box("hvcC", []byte{1, 2, 3})) // its parameter sets are among the pictures
	}
	dur := x.n * x.step
	stbl := [][]byte{
		box("stsd", u32s(0, 1), entry), box("stts", u32s(0, 1, x.n, x.step)), box("stsc", u32s(0, 1, 1, x.per, 1)),
		box("stsz", u32s(0, x.alike, x.n), u32s(x.sizes...)), box("stco", u32s(0, uint32(len(x.chunks))), u32s(x.chunks...)),
	}
	if x.keys != nil {
		stbl = append(stbl, box("stss", u32s(0, uint32(len(x.keys))), u32s(x.keys...)))
	}
	return box("trak", box("tkhd", u32s(1, 0, 0, id), make([]byte, 68)), box("mdia",
		box("mdhd", u32s(0, 0, 0, x.scale, dur, 0)), box("hdlr", u32s(0, 0), []byte(kind), make([]byte, 13)), box("minf", box("stbl", stbl...))))
}

// indexed is a file of these tracks whose frames are all zeros.
func indexed(ts ...tables) nothing { return lasting(0, ts...) }

func lasting(seconds uint32, ts ...tables) nothing {
	moov := [][]byte{box("mvhd", u32s(0, 0, 0, 1, seconds), make([]byte, 80))}
	for i, x := range ts {
		moov = append(moov, x.trak(uint32(i+1)))
	}
	return nothing{append(box("ftyp", []byte("isom\x00\x00\x02\x00isom")), box("moov", moov...)...)}
}

// nothing is a source with an index in front of zeros without end.
type nothing struct{ head []byte }

func (s nothing) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 {
		return 0, errors.New("before the start")
	}
	clear(p)
	if off < int64(len(s.head)) {
		copy(p, s.head[off:])
	}
	return len(p), nil
}
func (s nothing) ReadSome(p []byte, _ int, off int64) (int, error) { return s.ReadAt(p, off) }
func (s nothing) still() source                                    { return s }

// heap is what the program holds and what it has ever asked for, in MB.
func heap() (held, asked int64) {
	var m runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&m)
	return int64(m.HeapAlloc >> 20), int64(m.TotalAlloc >> 20)
}

// A few hundred bytes a track can claim any number of samples when they are all of one
// size. What they claim is not made, whoever presses play.
func TestASmallIndexClaimsLittle(t *testing.T) {
	lie := tables{scale: 1000, step: 1, n: 8_000_000, alike: 16, per: 8_000_000, chunks: []uint32{0}}
	picture := lie
	picture.picture = true
	for name, ts := range map[string][]tables{
		"every track":       {picture, lie, lie, lie},
		"none by much":      {{picture: true, scale: 1000, step: 1, n: 900_000, alike: 16, per: 900_000, chunks: []uint32{0}}},
		"more than its map": {{picture: true, scale: 1000, step: 1, n: 900_000, alike: 16, per: 1, chunks: []uint32{0}}},
	} {
		if name == "none by much" {
			for range 60 {
				ts = append(ts, tables{scale: 1000, step: 1, n: 900_000, alike: 16, per: 900_000, chunks: []uint32{0}})
			}
		}
		src := indexed(ts...)
		held, asked := heap()
		m, err := openMP4(src, 1<<40)
		if err == nil {
			err = m.demux.ready()
		}
		now, all := heap()
		t.Logf("%s: a file of %d bytes, %d tracks: %d MB held, %d MB asked for: %v", name, len(src.head), len(ts), now-held, all-asked, err)
		if err == nil || all-asked > 8 {
			t.Errorf("%s: %v, and %d MB for it", name, err, all-asked)
		}
		runtime.KeepAlive(m)
	}
}

// Four hours at 60 pictures a second with eight languages, which is as large as films get:
// it opens, every language plays, and only what is asked for is in memory.
func TestALongFilmWithEightSounds(t *testing.T) {
	const secs = 4 * 3600
	chunks := make([]uint32, 2*secs) // one every half second, where they lie matters to nobody
	for i := range chunks {
		chunks[i] = 1<<30 + uint32(i)*1000
	}
	make4 := func(n uint32, size uint32) []uint32 {
		s := make([]uint32, n)
		for i := range s {
			s[i] = size + uint32(i%7)
		}
		return s
	}
	picture := tables{picture: true, scale: 60000, step: 1000, n: 60 * secs, sizes: make4(60*secs, 40), per: 30, chunks: chunks}
	for i := uint32(1); i <= picture.n; i += 120 {
		picture.keys = append(picture.keys, i)
	}
	ts := []tables{picture}
	for range 7 {
		ts = append(ts, tables{scale: 48000, step: 1024, n: 675_000, sizes: make4(675_000, 4), per: 24, chunks: chunks})
	}
	ts = append(ts, tables{scale: 48000, step: 1536, n: 450_000, alike: 1792, per: 16, chunks: chunks}) // AC-3, all of one size
	src := indexed(ts...)
	held, asked := heap()
	m, err := openMP4(src, 1<<40)
	if err == nil {
		err = m.demux.ready()
	}
	if err != nil {
		t.Fatal(err)
	}
	now, all := heap()
	t.Logf("an index of %d MB: %d MB held once it can play, %d MB asked for", len(src.head)>>20, now-held, all-asked)
	if now-held > 90 {
		t.Errorf("%d MB held for the picture alone", now-held)
	}
	for _, s := range m.of(mp4.Audio) {
		video, sound, err := m.demux.frames(context.Background(), src, 3000, want{video: true, sound: s})
		if err != nil || len(video) != 240 || len(sound) < 124 || len(sound) > 189 {
			t.Fatalf("sound %d: %d pictures, %d frames, %v", s.id, len(video), len(sound), err)
		}
	}
	now, _ = heap()
	t.Logf("%d MB held when each of eight languages has been heard", now-held)
	if now-held > 180 {
		t.Errorf("%d MB held", now-held)
	}
	runtime.KeepAlive(m)
}

// A converted film has a list of its pieces from the start, as long as the file says it is.
func TestAFilmIsNotAsLongAsItSays(t *testing.T) {
	x := tables{picture: true, scale: 1000, step: 40, n: 100, alike: 10, per: 100, chunks: []uint32{100}}
	if _, err := openMP4(lasting(5*3600, x), 1<<40); err != nil {
		t.Errorf("five hours: %v", err)
	}
	if m, err := openMP4(lasting(1<<32-2, x), 1<<40); err == nil {
		t.Errorf("%v", m.info.Duration)
	}
}

// A segment is made in memory, so what goes into one has an end: a picture of gigabytes, the
// same bytes a thousand times, and a film with a single keyframe are errors.
func TestASegmentHasAnEnd(t *testing.T) {
	same := make([]uint32, 4000)
	for name, x := range map[string]tables{
		"a picture of gigabytes":   {n: 1, sizes: []uint32{4<<30 - 1}, per: 1, chunks: []uint32{100}},
		"the same bytes again":     {n: 4000, alike: 4 << 20, per: 1, chunks: same, keys: []uint32{1}},
		"one keyframe for it all":  {n: 900_000, alike: 5000, per: 900_000, chunks: []uint32{100}, keys: []uint32{1}},
		"pictures of nothing":      {n: 900_000, alike: 1, per: 900_000, chunks: []uint32{100}, keys: []uint32{1}},
		"further than a film goes": {n: 100, alike: 1, per: 100, chunks: []uint32{100}, step: 1 << 30},
	} {
		x.picture, x.scale, x.step = true, 1000, max(x.step, 40)
		src := indexed(x)
		_, asked := heap()
		m, err := openMP4(src, 1<<40)
		if err == nil {
			err = m.demux.ready()
		}
		if err == nil {
			_, _, err = m.demux.frames(context.Background(), src, 0, want{video: true})
		}
		_, all := heap()
		t.Logf("%s: %d MB asked for: %v", name, all-asked, err)
		if err == nil || all-asked > 80 {
			t.Errorf("%s: %v, and %d MB for it", name, err, all-asked)
		}
	}
}
