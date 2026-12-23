package ts

import (
	"bytes"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/media/ts/tstest"
)

// record keeps everything a Demuxer reports.
type record struct {
	programs []*Program
	units    []Unit
}

func (r *record) Program(p *Program) { r.programs = append(r.programs, p) }
func (r *record) Unit(u *Unit) {
	c := *u
	c.Raw = bytes.Clone(u.Raw)
	r.units = append(r.units, c)
}

func (r *record) kind(k Kind) []Unit {
	var out []Unit
	for _, u := range r.units {
		if u.Kind == k {
			out = append(out, u)
		}
	}
	return out
}

// demux feeds b in pieces of random size.
func demux(b []byte) (*record, *Demuxer) {
	r := &record{}
	d := NewDemuxer(r)
	rng := rand.New(rand.NewPCG(1, uint64(len(b))))
	for len(b) > 0 {
		n := min(len(b), 1+rng.IntN(3000))
		d.Write(b[:n])
		b = b[n:]
	}
	d.Flush()
	return r, d
}

func TestUnitsMatchFFprobe(t *testing.T) {
	x264 := func(args ...string) []string {
		return append([]string{"-c:v", "libx264", "-preset", "ultrafast"}, args...)
	}
	for name, c := range map[string]tstest.Clip{
		"plain":          {Seconds: 4},
		"b-frames":       {Seconds: 4, BFrames: 3, FPS: "50", GOP: 50},
		"open gop":       {Seconds: 4, BFrames: 2, Open: true, FPS: "30", GOP: 30},
		"open gop, wrap": {Seconds: 8, FPS: "30000/1001", GOP: 30, BFrames: 3, Open: true, Offset: 95437},
		"ntsc":           {Seconds: 4, FPS: "60000/1001", GOP: 60, Size: "1280x720"},
		"wrap":           {Seconds: 6, Offset: 95440, BFrames: 2},
		"cropped 1080":   {Seconds: 1, Size: "1920x1080"},
		"hevc":           {Seconds: 3, Video: []string{"-c:v", "libx265", "-preset", "ultrafast", "-g", "25", "-x265-params", "log-level=error:bframes=2"}},
		"hevc hdr": {Seconds: 1, Filter: "format=yuv420p10le", Size: "640x360",
			Video: []string{"-c:v", "libx265", "-preset", "ultrafast", "-x265-params", "log-level=error:colorprim=bt2020:transfer=smpte2084:colormatrix=bt2020nc"}},
		"mpeg2":      {Seconds: 3, Video: []string{"-c:v", "mpeg2video", "-g", "12", "-bf", "2"}, Audio: []string{"-c:a", "mp2"}},
		"interlaced": {Seconds: 3, Size: "720x576", Video: x264("-flags", "+ilme+ildct", "-g", "25", "-x264-params", "tff=1")},
		"allows fields but has none": {Seconds: 2, Size: "720x576",
			Video: x264("-g", "25", "-x264-params", "fake-interlaced=1:pic-struct=1")},
		"mpeg2 interlaced":    {Seconds: 3, Size: "720x576", Video: []string{"-c:v", "mpeg2video", "-flags", "+ilme+ildct", "-g", "12"}},
		"ac3 5.1":             {Seconds: 3, Audio: []string{"-c:a", "ac3", "-ac", "6"}},
		"eac3":                {Seconds: 3, Audio: []string{"-c:a", "eac3", "-ac", "2"}},
		"aac 5.1":             {Seconds: 3, Audio: []string{"-c:a", "aac", "-ac", "6"}},
		"open gop, pyramid":   {Seconds: 4, FPS: "30", Video: x264("-preset", "medium", "-bf", "3", "-g", "30", "-x264-params", "open-gop=1:scenecut=0:b-pyramid=normal:weightb=1:weightp=2")},
		"closed gop, pyramid": {Seconds: 4, FPS: "30", Video: x264("-preset", "medium", "-bf", "3", "-g", "30", "-x264-params", "scenecut=0:b-pyramid=normal")},
		"high 10":             {Seconds: 1, Filter: "format=yuv420p10le", Video: x264("-profile:v", "high10")},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			src := tstest.Make(t, c)
			r, d := demux(src)
			if len(r.programs) != 1 {
				t.Fatalf("got %d programs, want 1", len(r.programs))
			}
			want := tstest.Packets(t, src, "v")
			got := r.kind(Video)
			if len(got) != len(want) {
				t.Fatalf("got %d pictures, ffprobe sees %d", len(got), len(want))
			}
			last := int64(math.MinInt64)
			for i, u := range got {
				if u.PTS&(1<<33-1) != want[i].PTS&(1<<33-1) || u.DTS&(1<<33-1) != want[i].DTS&(1<<33-1) {
					t.Fatalf("picture %d: PTS %d DTS %d, ffprobe says %d and %d", i, u.PTS, u.DTS, want[i].PTS, want[i].DTS)
				}
				if u.DTS <= last {
					t.Fatalf("picture %d: DTS went from %d to %d", i, last, u.DTS)
				}
				last = u.DTS
				if key := want[i].Flags[0] == 'K'; key != (u.Key != NotKey) {
					t.Errorf("picture %d: key %d, ffprobe says %v", i, u.Key, key)
				}
				if u.Key != NotKey && !u.Params {
					t.Errorf("picture %d: key without parameter sets", i)
				}
				if u.Fields != 2 {
					t.Errorf("picture %d: counted %d fields", i, u.Fields)
				}
				if u.Lost {
					t.Errorf("picture %d: marked as incomplete", i)
				}
			}
			if open := slices.ContainsFunc(got, func(u Unit) bool { return u.Key == OpenKey }); open != c.Open {
				if c.Video == nil {
					t.Errorf("found open key pictures: %v, want %v", open, c.Open)
				}
			}

			p := tstest.Probe(t, src, "v")
			vi := d.VideoInfo()
			if vi.Width != int(p["width"].(float64)) || vi.Height != int(p["height"].(float64)) {
				t.Errorf("size %dx%d, ffprobe says %vx%v", vi.Width, vi.Height, p["width"], p["height"])
			}
			var num, den float64
			fmt.Sscanf(p["r_frame_rate"].(string), "%f/%f", &num, &den)
			if rate := num / den; math.Abs(vi.FPS-rate) > 0.01 {
				t.Errorf("rate %.3f, ffprobe says %.3f", vi.FPS, rate)
			}
			wantField := name == "interlaced" || name == "mpeg2 interlaced"
			if vi.Interlaced != wantField {
				t.Errorf("interlaced %v, want %v (ffprobe: %v)", vi.Interlaced, wantField, p["field_order"])
			}
			if wantHDR := name == "hevc hdr"; vi.HDR != wantHDR {
				t.Errorf("HDR %v, want %v", vi.HDR, wantHDR)
			}
			if deep := p["pix_fmt"] == "yuv420p10le"; deep != (vi.Depth == 10) {
				t.Errorf("depth %d, ffprobe says %v", vi.Depth, p["pix_fmt"])
			}

			// Decode every group on its own. What we call looking back, the decoder
			// calls an "unref short failure", when it notices.
			start, looksBack := 0, false
			for i := 1; i <= len(got); i++ {
				if i < len(got) && got[i].Key == NotKey {
					continue
				}
				group := r.programs[0].Tables(true, true)
				for _, u := range got[start:i] {
					group = append(group, u.Raw...)
				}
				start = i
				looksBack = looksBack || strings.Contains(tstest.Complaints(t, group), "unref short failure")
			}
			if want := strings.HasPrefix(name, "open gop"); vi.LooksBack != want || looksBack && !want {
				t.Errorf("looks back: %v, want %v, the decoder says %v", vi.LooksBack, want, looksBack)
			}

			a := tstest.Probe(t, src, "a")
			ai := d.AudioInfo()
			if ai.Channels != int(a["channels"].(float64)) || fmt.Sprint(ai.Rate) != a["sample_rate"] {
				t.Errorf("sound %d Hz %d channels, ffprobe says %v and %v", ai.Rate, ai.Channels, a["sample_rate"], a["channels"])
			}
		})
	}
}

// Everything the demuxer takes in for the followed streams must come out,
// byte for byte and in order.
func TestUnitsKeepThePackets(t *testing.T) {
	src := tstest.Make(t, tstest.Clip{Seconds: 3})
	r, _ := demux(src)
	perPID := func(b []byte) map[uint16][]byte {
		m := map[uint16][]byte{}
		for ; len(b) > 0; b = b[PacketSize:] {
			p := Packet(b[:PacketSize])
			m[p.PID()] = append(m[p.PID()], p...)
		}
		return m
	}
	var out []byte
	for _, u := range r.units {
		out = append(out, u.Raw...)
	}
	want, got := perPID(src), perPID(out)
	for _, s := range []*Stream{r.programs[0].Video, r.programs[0].Audio} {
		if !bytes.Equal(want[s.PID], got[s.PID]) {
			t.Errorf("stream %d: %d bytes in, %d bytes out", s.PID, len(want[s.PID]), len(got[s.PID]))
		}
	}
}

func TestJunkCostsOnlyWhatItTouches(t *testing.T) {
	src := tstest.Make(t, tstest.Clip{Seconds: 4})
	clean, _ := demux(src)
	pictures := len(clean.kind(Video))
	junk := make([]byte, 1000)
	for i := range junk {
		junk[i] = byte(i * 7)
	}
	junk[10], junk[10+PacketSize] = syncByte, syncByte // tempting, but not three in a row
	at := PacketSize * 400

	t.Run("between packets", func(t *testing.T) {
		r, d := demux(bytes.Join([][]byte{junk, src[:at], junk, src[at:]}, nil))
		if n := len(r.kind(Video)); n != pictures {
			t.Errorf("got %d pictures, want all %d", n, pictures)
		}
		if j, lost := d.Damage(); j != 2000 || lost != 0 {
			t.Errorf("counted %d junk bytes and %d losses, want 2000 and 0", j, lost)
		}
	})
	t.Run("inside a packet", func(t *testing.T) {
		r, d := demux(bytes.Join([][]byte{src[:at+50], junk, src[at+50:]}, nil))
		if n := len(r.kind(Video)); n < pictures-1 {
			t.Errorf("got %d pictures, want at least %d", n, pictures-1)
		}
		if _, lost := d.Damage(); lost > 1 {
			t.Errorf("counted %d losses, want at most 1", lost)
		}
	})
	t.Run("bytes missing", func(t *testing.T) {
		r, d := demux(append(bytes.Clone(src[:at+50]), src[at+120:]...))
		if n := len(r.kind(Video)); n < pictures-1 {
			t.Errorf("got %d pictures, want at least %d", n, pictures-1)
		}
		if _, lost := d.Damage(); lost > 1 {
			t.Errorf("counted %d losses, want at most 1", lost)
		}
	})
	t.Run("packets sent twice", func(t *testing.T) {
		var twice []byte
		for b := src; len(b) > 0; b = b[PacketSize:] {
			twice = append(append(twice, b[:PacketSize]...), b[:PacketSize]...)
		}
		r, d := demux(twice)
		if n := len(r.kind(Video)); n != pictures {
			t.Errorf("got %d pictures, want %d", n, pictures)
		}
		if _, lost := d.Damage(); lost != 0 {
			t.Errorf("counted %d losses, want 0", lost)
		}
	})
}

func TestFollowsTheProgramWithAPicture(t *testing.T) {
	tstest.Need(t)
	src := tstest.Run(t, nil, "-v", "error",
		"-f", "lavfi", "-i", "sine=d=3", "-f", "lavfi", "-i", "testsrc2=s=320x180:r=25:d=3", "-f", "lavfi", "-i", "sine=f=880:d=3",
		"-map", "0:a", "-map", "1:v", "-map", "2:a", "-c:v", "libx264", "-preset", "ultrafast", "-c:a", "aac",
		"-program", "program_num=1:st=0", "-program", "program_num=2:st=1:st=2", "-f", "mpegts", "pipe:1")
	r, _ := demux(src)
	if len(r.programs) != 1 || r.programs[0].Number != 2 {
		t.Fatalf("followed %+v, want program 2 once", r.programs)
	}
	if n := len(r.kind(Video)); n != 75 {
		t.Errorf("got %d pictures, want 75", n)
	}
	if len(r.kind(Audio)) == 0 {
		t.Error("got no sound")
	}
}

func TestStreamsChange(t *testing.T) {
	one := tstest.Make(t, tstest.Clip{Seconds: 2})
	two := tstest.Make(t, tstest.Clip{Seconds: 2, Mux: []string{"-mpegts_start_pid", "0x300", "-mpegts_pmt_start_pid", "0x1200"}})
	r, _ := demux(append(bytes.Clone(one), two...))
	if len(r.programs) != 2 {
		t.Fatalf("got %d programs, want 2", len(r.programs))
	}
	if n := len(r.kind(Video)); n != 100 {
		t.Errorf("got %d pictures, want 100", n)
	}
}

func TestTablesDescribeTheProgram(t *testing.T) {
	src := tstest.Make(t, tstest.Clip{Seconds: 1, Audio: []string{"-c:a", "eac3", "-metadata:s:a:0", "language=fra"}})
	r, _ := demux(src)
	var out []byte
	out = append(out, r.programs[0].Tables(true, true)...)
	for _, u := range r.units {
		out = append(out, u.Raw...)
	}
	if got := tstest.Probe(t, out, "a"); got["codec_name"] != "eac3" || got["tags"].(map[string]any)["language"] != "fra" {
		t.Errorf("ffprobe reads our tables as %v", got)
	}
	if n := len(tstest.Packets(t, out, "v")); n != 25 {
		t.Errorf("ffprobe finds %d pictures, want 25", n)
	}
	q, _ := demux(out)
	if len(q.programs) != 1 || !q.programs[0].same(r.programs[0]) {
		t.Errorf("our own tables read back as %+v", q.programs)
	}
}

func TestMarkerCarriesTheClock(t *testing.T) {
	for _, pcr := range []int64{0, 1, 299, 300, 27000000*3600 + 7, (1<<33 - 1) * 300} {
		m := Marker(0x1abc, pcr, true)
		got, ok := m.PCR()
		if !ok || got != pcr || m.PID() != 0x1abc || !m.RandomAccess() || m.HasPayload() {
			t.Errorf("clock %d came back as %d (%v), PID %#x", pcr, got, ok, m.PID())
		}
	}
	if _, ok := Marker(5, NoTime, false).PCR(); ok {
		t.Error("a marker without a clock claims one")
	}
}

func TestShiftMovesEveryTime(t *testing.T) {
	src := tstest.Make(t, tstest.Clip{Seconds: 3, BFrames: 2, Offset: 95442})
	const delta = -7123456789
	moved := bytes.Clone(src)
	Shift(moved, delta)
	was, is := tstest.Packets(t, src, "v"), tstest.Packets(t, moved, "v")
	for i := range was {
		if is[i].PTS != (was[i].PTS+delta)&(1<<33-1) || is[i].DTS != (was[i].DTS+delta)&(1<<33-1) || is[i].Hash != was[i].Hash {
			t.Fatalf("picture %d went from %+v to %+v", i, was[i], is[i])
		}
	}
	a, _ := demux(src)
	b, _ := demux(moved)
	for i, u := range a.units {
		if u.PCR != NoTime && b.units[i].PCR != ((u.PCR+delta*300)%(1<<33*300)+1<<33*300)%(1<<33*300) {
			t.Fatalf("clock %d went to %d", u.PCR, b.units[i].PCR)
		}
	}
	Shift(moved, -delta)
	if !bytes.Equal(moved, src) {
		t.Error("shifting back does not restore the stream")
	}
}

func FuzzDemuxer(f *testing.F) {
	pic := []byte{0, 0, 1, 0xe0, 0, 0, 0x80, 0xc0, 10, 0x31, 0, 1, 0, 1, 0x11, 0, 1, 0, 1, 0, 0, 1, 0x67, 0x64, 0, 0x1f}
	prog := &Program{Number: 1, PMT: 0x100, PCR: 0x101,
		Video: &Stream{PID: 0x101, Type: 0x1b, Codec: H264}, Audio: &Stream{PID: 0x102, Type: 0x0f, Codec: AAC}}
	seed := prog.Tables(true, true)
	for i := range 6 {
		p := bytes.Repeat([]byte{0xff}, PacketSize)
		copy(p, []byte{syncByte, 0x41, byte(1 + i%2), 0x10 | byte(i/2)})
		copy(p[4:], pic)
		seed = append(seed, p...)
	}
	f.Add(seed)
	f.Add(bytes.Replace(seed, []byte{0x1b}, []byte{0x24}, 1))
	f.Fuzz(func(t *testing.T, b []byte) {
		d := NewDemuxer(&record{})
		d.Write(b)
		d.Flush()
		// The parsers behind it, reached directly: a checksum keeps the fuzzer
		// from getting this far on its own.
		if len(b) > 16 {
			parsePMT(b, 1, true)
			parsePAT(b)
			parseHEVCSPS(b)
			parseAVCSPS(b)
			for _, c := range []string{H264, HEVC, MPEG2} {
				newVideoScanner(c).scan(append([]byte{0, 0, 1}, b...))
			}
			for _, c := range []string{AAC, AC3, EAC3, MP2} {
				parseAudio(c, b)
			}
		}
	})
}
