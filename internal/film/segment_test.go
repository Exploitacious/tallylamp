package film

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"math/rand/v2"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/media/mp4"
)

// frag is one track of a fragment, read back from its bytes.
type frag struct {
	base    int64
	total   int64 // of the durations
	first   int64 // when the first sample is shown
	lowest  int64 // when the earliest is
	samples int
	keys    int
}

// readBack takes a segment apart without any code under test.
func readBack(t testing.TB, b []byte) map[uint32]frag {
	t.Helper()
	out := map[uint32]frag{}
	size := binary.BigEndian.Uint32(b)
	if string(b[4:8]) != "moof" || string(b[size+4:size+8]) != "mdat" || int(size+binary.BigEndian.Uint32(b[size:])) != len(b) {
		t.Fatal("not a moof and an mdat")
	}
	for p := 8; p < int(size); {
		n := int(binary.BigEndian.Uint32(b[p:]))
		if string(b[p+4:p+8]) == "traf" {
			traf := b[p+8 : p+n]
			id := binary.BigEndian.Uint32(traf[12:])
			at := bytes.Index(traf, []byte("tfdt"))
			f := frag{base: int64(binary.BigEndian.Uint64(traf[at+8:])), lowest: math.MaxInt64}
			trun := traf[bytes.Index(traf, []byte("trun"))+4:]
			flags := binary.BigEndian.Uint32(trun) & 0xFFFFFF
			f.samples = int(binary.BigEndian.Uint32(trun[4:]))
			trun = trun[12:]
			for i := range f.samples {
				d := int64(binary.BigEndian.Uint32(trun))
				trun = trun[8:]
				shown := f.base + f.total
				if flags&0x800 != 0 {
					if binary.BigEndian.Uint32(trun) == flagKey {
						f.keys++
					}
					shown += int64(int32(binary.BigEndian.Uint32(trun[4:])))
					trun = trun[8:]
				}
				if i == 0 {
					f.first = shown
				}
				f.lowest = min(f.lowest, shown)
				f.total += d
			}
			out[id] = f
		}
		p += n
	}
	return out
}

const flagKey = 0x02000000

// Every segment starts with a keyframe shown exactly when the playlist says, and
// ends exactly where the next one starts, for picture and sound.
func TestTimeline(t *testing.T) {
	for _, name := range []string{"plain.mkv", "open.mkv", "hevc.mkv", "tail.mp4", "blind-plain.mkv"} {
		t.Run(name, func(t *testing.T) {
			r, _ := openFilm(t, name, filepath.Ext(name)[1:])
			p, err := r.Play(Decision{Mode: AsHLS, Caps: everything.Caps})
			if err != nil {
				t.Fatal(err)
			}
			until(t, "the index is complete", func() bool { _, _, ended := segments(t, p, "v.m3u8"); return ended })
			_, segs, _ := segments(t, p, "v.m3u8")
			if len(segs) < 5 {
				t.Fatalf("only %d segments", len(segs))
			}
			lists := map[string]uint32{"v.m3u8": p.m.first(mp4.Video).out.Timescale}
			if !p.mixed {
				lists[fmt.Sprintf("a%d.m3u8", p.sound[1].id)] = p.sound[1].track.out.Timescale
			}
			for list, scale := range lists {
				_, segs, _ := segments(t, p, list)
				next := map[uint32]int64{}
				for i, s := range segs {
					for id, f := range readBack(t, get(t, p, s.name)) {
						if want, ok := next[id]; ok && f.base != want {
							t.Errorf("%s track %d starts at %d, the one before ends at %d", s.name, id, f.base, want)
						}
						next[id] = f.base + f.total
						if id == 1 && list == "v.m3u8" && i > 0 {
							if at := float64(f.first) / float64(scale); math.Abs(at-s.start) > 0.0001 {
								t.Errorf("%s: the keyframe is shown at %.4f, the playlist says %.4f", s.name, at, s.start)
							}
							if f.keys < 1 {
								t.Errorf("%s has no keyframe", s.name)
							}
						}
					}
				}
			}
		})
	}
}

// A segment is a function of the file alone: whatever was asked before, in
// whatever order, by whichever reader, the bytes are the same.
func TestSegmentsDoNotDependOnOrder(t *testing.T) {
	for _, name := range []string{"plain.mkv", "open.mkv", "hevc.mkv", "tail.mp4"} {
		t.Run(name, func(t *testing.T) {
			r, _ := openFilm(t, name, filepath.Ext(name)[1:])
			p := play(t, r, Ask{Caps: everything.Caps, Quality: "original"})
			if p.d.Mode == AsFile {
				p, _ = r.Play(Decision{Mode: AsHLS, Caps: everything.Caps})
			}
			lists := []string{"v.m3u8"}
			for _, v := range p.sound {
				if !p.mixed {
					lists = append(lists, fmt.Sprintf("a%d.m3u8", v.id))
				}
			}
			first := map[string][]byte{}
			var names []string
			for _, l := range lists {
				_, segs, _ := segments(t, p, l)
				for _, s := range segs {
					names = append(names, s.name)
					first[s.name] = slices.Clone(get(t, p, s.name))
				}
			}
			again, _ := openFilm(t, name, filepath.Ext(name)[1:])
			q, err := again.Play(p.d)
			if err != nil {
				t.Fatal(err)
			}
			rnd := rand.New(rand.NewPCG(1, 2))
			for _, i := range rnd.Perm(len(names)) {
				if !bytes.Equal(get(t, q, names[i]), first[names[i]]) {
					t.Errorf("%s differs when asked in another order", names[i])
				}
			}
		})
	}
}

// Any one segment, with the initialization segment, decodes without the others.
func TestSegmentAlone(t *testing.T) {
	for _, name := range []string{"plain.mkv", "open.mkv", "long.mkv", "hevc.mkv", "tail.mp4"} {
		t.Run(name, func(t *testing.T) {
			r, _ := openFilm(t, name, filepath.Ext(name)[1:])
			p, err := r.Play(Decision{Mode: AsHLS, Caps: everything.Caps})
			if err != nil {
				t.Fatal(err)
			}
			want := map[string]bool{}
			for _, f := range decoded(t, film(t, name)) {
				want[f.sum] = true
			}
			init, segs, _ := segments(t, p, "v.m3u8")
			k := len(segs) / 2
			b := append(slices.Clone(get(t, p, init)), get(t, p, segs[k].name)...)
			got := decodeAlone(t, save(t, "one.mp4", b))
			// Frames that lean on the group before cannot be shown; the rest must be right.
			right := 0
			for _, f := range got {
				if want[f.sum] {
					right++
				}
			}
			frames := readBack(t, get(t, p, segs[k].name))[1].samples
			if right < frames-4 {
				t.Errorf("%d of %d frames are right on their own", right, frames)
			}
		})
	}
}

func TestSubtitles(t *testing.T) {
	r, _ := openFilm(t, "plain.mkv", "mkv")
	p := play(t, r, everything)
	if len(p.text) != 3 {
		t.Fatalf("%d subtitle tracks", len(p.text))
	}
	for i, want := range [][]string{
		{"<i>First</i> line &amp; more", "Red alert(1)", "A line across a cut", "line:5%\nAt the top", "00:00:01.000 --> 00:00:03.500", "00:00:21.000 --> 00:00:22.000"},
		{"<i>Styled</i>, with a comma\nand a second line", "00:00:02.000 --> 00:00:04.000"},
		{"A line across a cut"},
	} {
		init, segs, ended := segments(t, p, fmt.Sprintf("t%d.m3u8", p.text[i].id))
		if init != "" || !ended {
			t.Fatal("a subtitle playlist has no map and ends")
		}
		var all strings.Builder
		for _, s := range segs {
			b := string(get(t, p, s.name))
			if !strings.HasPrefix(b, "WEBVTT\nX-TIMESTAMP-MAP=MPEGTS:0,LOCAL:00:00:00.000\n") {
				t.Fatalf("%s starts with %q", s.name, b)
			}
			// The line from 6.5 to 9.2 s is in every segment it is on screen for.
			if on := s.start < 9.2 && s.start+s.dur > 6.5; i == 0 && on != strings.Contains(b, "across a cut") {
				t.Errorf("%s from %.1f s: the line across the cut is there: %v", s.name, s.start, !on)
			}
			all.WriteString(b)
		}
		for _, w := range want {
			if !strings.Contains(all.String(), w) {
				t.Errorf("track %d lacks %q", i, w)
			}
		}
		if strings.Contains(all.String(), "<script") || strings.Contains(all.String(), "0 0 l 10") {
			t.Errorf("track %d lets something through that is not text", i)
		}
	}
	fast, _ := openFilm(t, "fast.mp4", "mp4")
	q := play(t, fast, everything)
	if q.d.Mode != AsHLS || len(q.text) != 1 {
		t.Fatalf("an MP4 with subtitles: %+v, %d tracks", q.d, len(q.text))
	}
	_, segs, _ := segments(t, q, fmt.Sprintf("t%d.m3u8", q.text[0].id))
	if b := string(get(t, q, segs[0].name)); !strings.Contains(b, "First line &amp; more") {
		t.Errorf("MP4 subtitles: %q", b)
	}
}

// A file without an index plays from what has arrived and becomes seekable as
// it grows.
func TestNoIndex(t *testing.T) {
	p := &provider{path: film(t, "blind-plain.mkv"), latency: 20 * time.Millisecond, rate: 400 << 10}
	s := newStore(t, Options{Upstream: p})
	r, err := s.OpenAt(t.Context(), src, "mkv", 0, (&line{}).claim)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	b := play(t, r, everything)
	_, few, ended := segments(t, b, "v.m3u8")
	if ended || len(few) == 0 {
		t.Fatalf("at once: %d segments, ended %v", len(few), ended)
	}
	get(t, b, few[len(few)-1].name)
	until(t, "the playlist ends", func() bool { _, _, ended := segments(t, b, "v.m3u8"); return ended })
	_, all, _ := segments(t, b, "v.m3u8")
	if !slices.Equal(all[:len(few)], few) {
		t.Error("segments already listed changed")
	}
	if end := all[len(all)-1].start + all[len(all)-1].dur; math.Abs(end-40) > 0.1 {
		t.Errorf("the film ends at %.2f s", end)
	}
	made := whole(t, b, "v.m3u8")
	file := save(t, "all.mp4", made)
	got := decoded(t, file)
	defer func() { // it has failed twice on GitHub and never here: this says whose doing it is
		if t.Failed() {
			t.Logf("made again it is the same: %v; decoded again it is the same: %v; segments: %v", bytes.Equal(made, whole(t, b, "v.m3u8")), slices.Equal(got, decoded(t, file)), all)
		}
	}()
	samePictures(t, got, decoded(t, film(t, "plain.mkv")), 0.0011)
}
