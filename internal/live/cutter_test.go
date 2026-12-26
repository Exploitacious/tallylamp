package live

import (
	"bytes"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/media/ts"
	"github.com/Exploitacious/tallylamp/internal/media/ts/tstest"
)

// slicer feeds a cutter and keeps what comes out.
type slicer struct {
	d    *ts.Demuxer
	c    *cutter
	cuts []*cut
	at   time.Time
}

// relay lets the demuxer and the cutter know each other.
type relay struct{ c **cutter }

func (r relay) Program(p *ts.Program) { (*r.c).Program(p) }
func (r relay) Unit(u *ts.Unit)       { (*r.c).Unit(u) }

func newSlicer() *slicer {
	s := &slicer{at: time.Unix(1e9, 0)}
	s.d = ts.NewDemuxer(relay{&s.c})
	s.c = newCutter(s.d, func() time.Time { return s.at }, func(k *cut) { s.cuts = append(s.cuts, k) })
	return s
}

func (s *slicer) feed(b []byte) {
	rng := rand.New(rand.NewPCG(2, uint64(len(b))))
	for len(b) > 0 {
		n := min(len(b), 1+rng.IntN(5000))
		s.d.Write(b[:n])
		b = b[n:]
	}
}

func (s *slicer) end() []*cut {
	s.d.Flush()
	s.c.flush()
	return s.cuts
}

func slice(b []byte) []*cut {
	s := newSlicer()
	s.feed(b)
	return s.end()
}

func joined(cuts []*cut) []byte {
	var b []byte
	for _, k := range cuts {
		b = append(b, k.data...)
	}
	return b
}

func hashes(t *testing.T, b []byte, kind string) []string {
	var out []string
	for _, p := range tstest.Packets(t, b, kind) {
		out = append(out, fmt.Sprintf("%d %s", p.PTS&(1<<33-1), p.Hash))
	}
	return out
}

// sameFrames checks that got holds want[skip:] exactly, in order.
func sameFrames(t *testing.T, what string, got, want []string) {
	t.Helper()
	for i := range min(len(got), len(want)) {
		if got[i] != want[i] {
			t.Fatalf("%s: frame %d is %q, want %q", what, i, got[i], want[i])
		}
	}
	if len(got) != len(want) {
		t.Fatalf("%s: %d frames, want %d", what, len(got), len(want))
	}
}

func TestSegmentsHoldEveryFrame(t *testing.T) {
	for name, tc := range map[string]struct {
		clip tstest.Clip
		want []float64 // lengths of the first segments
	}{
		"25 fps, 1 s":             {tstest.Clip{Seconds: 14}, []float64{1, 1, 1, 1, 2, 2, 2, 2, 2}},
		"30 fps, 2 s, b-frames":   {tstest.Clip{Seconds: 20, FPS: "30", GOP: 60, BFrames: 3}, []float64{1.1, 0.9, 2, 2, 2, 2, 2, 2, 4, 2}},
		"50 fps, 0.5 s":           {tstest.Clip{Seconds: 10, FPS: "50", GOP: 25}, []float64{0.5, 0.5, 1, 1, 2, 2, 2, 1}},
		"60 fps, 3 s":             {tstest.Clip{Seconds: 18, FPS: "60", GOP: 180}, []float64{1, 1, 1, 3, 3, 3, 3, 3}},
		"59.94 fps, 1.92 s":       {tstest.Clip{Seconds: 16, FPS: "60000/1001", GOP: 115, BFrames: 2}, nil},
		"30 fps, open GOP":        {tstest.Clip{Seconds: 14, FPS: "30", GOP: 30, BFrames: 2, Open: true}, nil},
		"long GOP":                {tstest.Clip{Seconds: 22, GOP: 250}, []float64{1, 1, 1, 1, 6, 10, 2}},
		"timestamps wrap":         {tstest.Clip{Seconds: 14, Offset: 95436, BFrames: 2}, nil},
		"sound far behind":        {tstest.Clip{Seconds: 10, Mux: []string{"-muxdelay", "0"}, Audio: []string{"-c:a", "aac", "-b:a", "32k"}}, nil},
		"no sound":                {tstest.Clip{Seconds: 6, Audio: []string{}}, []float64{1, 1, 1, 1, 2}},
		"clock on its own":        {tstest.Clip{Seconds: 6, Mux: []string{"-mpegts_flags", "+pat_pmt_at_frames"}}, nil},
		"half a second per frame": {tstest.Clip{Seconds: 12, FPS: "2", GOP: 4}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			src := tstest.Make(t, tc.clip)
			cuts := slice(src)
			all := joined(cuts)
			sameFrames(t, "picture", hashes(t, all, "v"), hashes(t, src, "v"))
			if tc.clip.Audio == nil {
				sameFrames(t, "sound", hashes(t, all, "a"), hashes(t, src, "a"))
			}
			total := 0.0
			firstGroup := false
			for i, k := range cuts {
				total += seconds(k.dur)
				if i < len(tc.want) && abs(k.dur-int64(tc.want[i]*second)) > 1 {
					t.Errorf("segment %d is %.3f s, want %.3f", i, seconds(k.dur), tc.want[i])
				}
				if k.disc != (i == 0) {
					t.Errorf("segment %d: break is %v", i, k.disc)
				}
				if p := ts.Packet(k.data[:ts.PacketSize]); p.PID() != 0 || !p.Starts() {
					t.Errorf("segment %d does not start with the PAT", i)
				}
				switch k.key {
				case ts.ClosedKey:
					firstGroup = i == 0
					tstest.Decodes(t, k.data, fmt.Sprintf("segment %d", i))
				case ts.OpenKey:
					firstGroup = false
					if !tc.clip.Open {
						t.Errorf("segment %d starts with an open key picture", i)
					}
				case ts.NotKey:
					if !firstGroup || i >= len(startLengths)+1 {
						t.Errorf("segment %d starts without a key picture", i)
					}
				}
			}
			n, all0 := tstest.Decoded(t, cuts[0].data), len(tstest.Packets(t, cuts[0].data, "v"))
			if n != all0 || seconds(cuts[0].dur) > 1.5 {
				t.Errorf("the first segment is %.2f s and shows %d of %d pictures", seconds(cuts[0].dur), n, all0)
			}
			if d := total - tc.clip.Seconds; d > 0.06 || d < -0.06 {
				t.Errorf("segments last %.3f s, want %.3f", total, tc.clip.Seconds)
			}
			tstest.Decodes(t, all, "all segments in a row")
		})
	}
}

func TestStillPicture(t *testing.T) {
	src := tstest.Make(t, tstest.Clip{Seconds: 40, FPS: "1/2", GOP: 2})
	cuts := slice(src)
	// The first step looks like a hole. ffmpeg mixes sound and picture as they get ready, so one command
	// writes many different clips (11 in 36 runs), and once in a while one came without that hole.
	if n := breaks(cuts); n != 1 && n != 2 {
		t.Errorf("%d breaks, want 1 or 2", n)
	}
	total := 0.0
	for _, k := range cuts {
		total += seconds(k.dur)
	}
	if total < 36 {
		t.Errorf("%.1f of 40 s are left", total)
	}
	// ffmpeg writes the first sound of such a clip fifteen seconds late.
	if n := len(hashes(t, joined(cuts), "a")); n < 30*46 {
		t.Errorf("%d frames of sound are left", n)
	}
}

func TestStartsInTheMiddle(t *testing.T) {
	src := tstest.Make(t, tstest.Clip{Seconds: 8, GOP: 50, BFrames: 2, Open: true})
	want := hashes(t, src, "v")
	cuts := slice(src[len(src)/5+77:])
	got := hashes(t, joined(cuts), "v")
	at := slices.Index(want, got[0])
	if at <= 0 {
		t.Fatalf("first frame %q is not one of the source", got[0])
	}
	// The pictures shown before the first key picture need what we never got.
	key := tstest.Packets(t, joined(cuts), "v")[0]
	for i, p := range tstest.Packets(t, src, "v")[at:] {
		if p.PTS < key.PTS {
			want = slices.Delete(want, at+1, at+2)
		} else if i > 3 {
			break
		}
	}
	sameFrames(t, "picture", got, want[at:])
	if n := tstest.Decoded(t, joined(cuts)); n != len(got) {
		t.Errorf("%d of %d pictures decode", n, len(got))
	}
}

func TestNewTimelineIsABreak(t *testing.T) {
	one := tstest.Make(t, tstest.Clip{Seconds: 6, Offset: 5000})
	two := tstest.Make(t, tstest.Clip{Seconds: 6})
	big := tstest.Make(t, tstest.Clip{Seconds: 6, Offset: 6.1, Size: "640x360"})
	cuts := slice(bytes.Join([][]byte{one, two, big}, nil))
	want := append(append(hashes(t, one, "v"), hashes(t, two, "v")...), hashes(t, big, "v")...)
	sameFrames(t, "picture", hashes(t, joined(cuts), "v"), want)
	var breaks []float64
	at := 0.0
	for _, k := range cuts {
		if k.disc {
			breaks = append(breaks, at)
		}
		at += seconds(k.dur)
	}
	if fmt.Sprintf("%.1f", breaks) != "[0.0 6.0 12.1]" {
		t.Errorf("breaks at %.1f, want 0, 6 and 12.1 s", breaks)
	}
	if w := tstest.Probe(t, cuts[len(cuts)-1].data, "v")["width"]; w != 640.0 {
		t.Errorf("the last segment is %v wide", w)
	}
	for i, k := range cuts {
		tstest.Decodes(t, k.data, fmt.Sprintf("segment %d", i))
	}
}

// A source that starts over and sends again what we have must not be seen to.
func TestRepeatsAreStitched(t *testing.T) {
	src := tstest.Make(t, tstest.Clip{Seconds: 20, GOP: 50, BFrames: 2, Offset: 95430})
	video, sound := hashes(t, src, "v"), hashes(t, src, "a")
	packet := func(share float64) int { return int(float64(len(src))*share) / ts.PacketSize * ts.PacketSize }
	inSound := packet(0.4) // right after a packet that begins a unit of sound
	for soundPID := uint16(0x101); ; inSound += ts.PacketSize {
		if p := ts.Packet(src[inSound:]); p.PID() == soundPID && p.Starts() && ts.Packet(src[inSound+ts.PacketSize:]).PID() == soundPID && !ts.Packet(src[inSound+ts.PacketSize:]).Starts() {
			inSound += ts.PacketSize
			break
		}
	}
	for name, tc := range map[string]struct{ stop, back float64 }{
		"in the middle of some sound": {(float64(inSound) + 1) / float64(len(src)), 0.03},
		"a little":                    {0.52, 0.48},
		"a lot":                       {0.71, 0.33},
		"from a random place":         {0.6213, 0.5111},
		"nearly from the start":       {0.4, 0.03},
	} {
		for _, reconnect := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, reconnect %v", name, reconnect), func(t *testing.T) {
				s := newSlicer()
				s.feed(src[:packet(tc.stop)])
				if reconnect {
					s.d.Interrupt()
					s.c.interrupted()
				}
				s.feed(src[packet(tc.back):])
				cuts := s.end()
				sameFrames(t, "picture", hashes(t, joined(cuts), "v"), video)
				sameFrames(t, "sound", hashes(t, joined(cuts), "a"), sound)
				for i, k := range cuts {
					if i > 0 && k.disc {
						t.Errorf("segment %d claims a break", i)
					}
				}
			})
		}
	}
	t.Run("too slowly", func(t *testing.T) {
		s := newSlicer()
		s.feed(src[:packet(0.7)])
		s.d.Interrupt()
		s.c.interrupted()
		s.feed(src[packet(0.1):packet(0.2)])
		s.at = s.at.Add(repeatWait + time.Second)
		s.c.tick()
		s.feed(src[packet(0.2):])
		cuts := s.end()
		if n := breaks(cuts); n != 2 {
			t.Errorf("%d breaks, want one at the start and one where it gave up", n)
		}
		tstest.Decodes(t, cuts[len(cuts)-1].data, "the last segment")
	})
}

func breaks(cuts []*cut) (n int) {
	for _, k := range cuts {
		if k.disc {
			n++
		}
	}
	return n
}

// When a source breaks off, sound and pictures of what is left have to end
// together, or a player waits in front of the break for ever.
func TestSoundAndPictureEndTogether(t *testing.T) {
	for name, clip := range map[string]tstest.Clip{
		"b-frames":  {Seconds: 12, BFrames: 3, GOP: 50},
		"open GOP":  {Seconds: 12, BFrames: 2, FPS: "30", GOP: 60, Open: true},
		"long GOP":  {Seconds: 12, GOP: 250},
		"few bytes": {Seconds: 12, Audio: []string{"-c:a", "aac", "-b:a", "24k"}},
	} {
		t.Run(name, func(t *testing.T) {
			src := tstest.Make(t, clip)
			clip.Offset = 5000
			other := tstest.Make(t, clip) // what the source comes back with
			for share := 0.3; share < 0.95; share += 0.07 {
				s := newSlicer()
				s.feed(src[:int(share*float64(len(src)))])
				s.d.Interrupt()
				s.c.interrupted()
				s.feed(other)
				for i, k := range s.cuts {
					if i > 0 && k.disc {
						s.cuts = s.cuts[:i]
						break
					}
				}
				all := joined(s.cuts)
				last := func(kind string) (at int64) {
					for _, p := range tstest.Packets(t, all, kind) {
						at = max(at, p.PTS)
					}
					return at
				}
				v, a := last("v")+s.c.step, last("a")+1920
				if d := seconds(v - a); d > 0.1 || d < -0.4 {
					t.Errorf("cut off at %.2f: the picture ends %.3f s after the sound", share, d)
				}
				start := tstest.Packets(t, all, "v")[0].PTS
				total := int64(0)
				for _, k := range s.cuts {
					total += k.dur
				}
				if d := start + total - v; abs(d) > 2 {
					t.Errorf("cut off at %.2f: the segments claim %.3f s more than there is", share, seconds(d))
				}
				if n, got := len(tstest.Packets(t, all, "v")), int(total/s.c.step); n != got {
					t.Errorf("cut off at %.2f: %d pictures for a time of %d", share, n, got)
				}
			}
		})
	}
}

func TestLostStretchIsABreak(t *testing.T) {
	src := tstest.Make(t, tstest.Clip{Seconds: 16})
	n := len(src) / ts.PacketSize
	cuts := slice(append(bytes.Clone(src[:n*4/10*ts.PacketSize]), src[n*6/10*ts.PacketSize:]...))
	if breaks(cuts) != 2 {
		t.Fatalf("%d breaks, want 2", breaks(cuts))
	}
	for i, k := range cuts {
		if i+1 < len(cuts) && !cuts[i+1].disc {
			tstest.Decodes(t, k.data, fmt.Sprintf("segment %d", i))
		}
		if seconds(k.dur) > 5 {
			t.Errorf("segment %d claims %.1f s, which includes the hole", i, seconds(k.dur))
		}
	}
}

func TestJunkInTheStream(t *testing.T) {
	src := tstest.Make(t, tstest.Clip{Seconds: 10})
	at := len(src) / 2 / ts.PacketSize * ts.PacketSize
	junk := bytes.Repeat([]byte("<html>502 Bad Gateway</html>"), 40)
	cuts := slice(bytes.Join([][]byte{junk, src[:at], junk, src[at:]}, nil))
	sameFrames(t, "picture", hashes(t, joined(cuts), "v"), hashes(t, src, "v"))
}

// Another number of channels does not break the pictures; the segment in which it happens says so.
func TestChannelsMayChange(t *testing.T) {
	one := tstest.Make(t, tstest.Clip{Seconds: 6})
	two := tstest.Make(t, tstest.Clip{Seconds: 6, Offset: 6, Audio: []string{"-c:a", "aac", "-ac", "6"}})
	cuts := slice(append(one, two...))
	if breaks(cuts) != 1 {
		t.Errorf("%d breaks, want 1", breaks(cuts))
	}
	mixed := 0
	for i, k := range cuts {
		if k.mixed {
			mixed++
		}
		if want := 2 + 4*min(max(i-(len(cuts)-1)/2, 0), 1); !k.mixed && seconds(k.start) > 7.4 && k.sound.Channels != want {
			t.Errorf("segment %d at %.1f s is said to have %d channels", i, seconds(k.start), k.sound.Channels)
		}
	}
	if mixed > 1 {
		t.Errorf("%d segments with both", mixed)
	}
	if n := tstest.Probe(t, cuts[len(cuts)-1].data, "a")["channels"]; n != 6.0 {
		t.Errorf("the last segment has %v channels", n)
	}
}

func TestRadio(t *testing.T) {
	tstest.Need(t)
	src := tstest.Run(t, nil, "-v", "error", "-f", "lavfi", "-i", "sine=d=20", "-c:a", "aac", "-f", "mpegts", "pipe:1")
	cuts := slice(src)
	sameFrames(t, "sound", hashes(t, joined(cuts), "a"), hashes(t, src, "a"))
	if n := len(cuts); n < 10 || n > 12 {
		t.Errorf("%d segments, want about 11", n)
	}
}

func TestStreamWithoutKeysIsNoticed(t *testing.T) {
	src := tstest.Make(t, tstest.Clip{Seconds: 25, Video: []string{"-c:v", "libx264", "-preset", "ultrafast", "-g", "1000", "-x264-params", "scenecut=0"}})
	s := newSlicer()
	s.feed(src[:len(src)/3])
	if s.c.stuck {
		t.Error("gave up after a third of it")
	}
	s.feed(src[len(src)/3:])
	if !s.c.stuck {
		t.Error("did not notice")
	}
}

// Where whoever waits can begin with any piece, the first ones are half as long, whatever the key pictures do.
func TestShorterForAScreenThatTakesIt(t *testing.T) {
	src := tstest.Make(t, tstest.Clip{Seconds: 6, BFrames: 2, FPS: "50", GOP: 50})
	s := newSlicer()
	s.c.brisk = func(v ts.VideoInfo) bool { return v.Codec == ts.H264 }
	s.feed(src)
	cuts := s.end()
	for i, want := range []float64{0.54, 0.46, 1, 1, 2} {
		if d := seconds(cuts[i].dur); d < want-0.05 || d > want+0.05 {
			t.Errorf("segment %d is %.2f s, want %.2f", i, d, want)
		}
	}
	if cuts[1].key != ts.NotKey || cuts[2].key != ts.ClosedKey {
		t.Errorf("begin with %v and %v", cuts[1].key, cuts[2].key)
	}
	sameFrames(t, "picture", hashes(t, joined(cuts), "v"), hashes(t, src, "v"))
}

// holds is how many bytes of a stream a cutter has in its hands.
func holds(c *cutter) (n int) {
	for _, list := range waits(c) {
		for _, h := range list {
			n += len(h.raw)
		}
	}
	for _, h := range c.lastMore {
		n += len(h.raw)
	}
	for _, p := range append(slices.Clone(c.closing), c.open) {
		if p != nil {
			for _, h := range p.units {
				n += len(h.raw)
			}
		}
	}
	return n
}

// A sender that is broken sends whatever it likes for as long as it likes. None of it may pile up here: what waits for
// a picture that does not come is let go of, the oldest first, and counted.
func TestNoFloodFillsTheMemory(t *testing.T) {
	const unit = 200 << 10
	video, audio := &ts.Stream{PID: 0x100, Type: 0x1b, Codec: ts.H264}, &ts.Stream{PID: 0x101, Type: 0x0f, Codec: ts.AAC}
	other, page := &ts.Stream{PID: 0x102, Type: 0x0f, Codec: ts.AAC}, &ts.Stream{PID: 0x103, Type: 6, Codec: ts.Teletext}
	raw := func(s *ts.Stream, size int) []byte { return ts.AppendPES(nil, s.PID, 0, make([]byte, size)) }
	const from = 100 * second
	picture := func(at int64, size int) *ts.Unit {
		return &ts.Unit{Kind: ts.Video, Raw: raw(video, size), PTS: at, DTS: at, PCR: ts.NoTime, Key: ts.ClosedKey, Params: true, Fields: 2}
	}
	sound := func(kind ts.Kind, s *ts.Stream, at int64) *ts.Unit {
		return &ts.Unit{Kind: kind, Track: s, Raw: raw(s, unit), PTS: at, DTS: at, PCR: ts.NoTime}
	}
	clock := &ts.Unit{Kind: ts.Clock, Raw: ts.Marker(0x100, 0, false), PTS: ts.NoTime, DTS: ts.NoTime}
	for name, tc := range map[string]struct {
		send  func(i int64) *ts.Unit
		n     int64
		most  int  // megabytes
		drops bool // some of it is nowhere in the end
	}{
		"another track far ahead":          {func(i int64) *ts.Unit { return sound(ts.Extra, other, from+5*second+i) }, 700, 17, true},
		"another track from another time":  {func(i int64) *ts.Unit { return sound(ts.Extra, other, 5000*second+i) }, 700, 17, true},
		"teletext far ahead":               {func(i int64) *ts.Unit { return sound(ts.Extra, page, from+5*second+i) }, 700, 17, true},
		"the main sound far ahead":         {func(i int64) *ts.Unit { return sound(ts.Audio, audio, from+5*second+i) }, 700, 17, true},
		"the main sound from another time": {func(i int64) *ts.Unit { return sound(ts.Audio, audio, 5000*second+i) }, 700, 17, true},
		"teletext that says no time":       {func(int64) *ts.Unit { return sound(ts.Extra, page, ts.NoTime) }, 1200, 66, false},
		"sound within a moment":            {func(i int64) *ts.Unit { return sound(ts.Audio, audio, from-3*second/25+i) }, 1200, 82, true},
		"other sound of one moment":        {func(i int64) *ts.Unit { return sound(ts.Extra, other, from+i) }, 1200, 82, true},
		"nothing but the clock":            {func(int64) *ts.Unit { return clock }, 600_000, 66, false},
		"pictures of another time each":    {func(i int64) *ts.Unit { return picture(from-(i+1)*100*second-i*second, 2<<20) }, 100, 70, false},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSlicer()
			s.c.Program(&ts.Program{Number: 1, PMT: 0x1000, PCR: 0x100, Video: video, Audio: audio, More: []*ts.Stream{other, page}})
			for i := range int64(4) {
				s.c.Unit(picture(from+(i-3)*second/25, 1000))
			}
			worst, sent := 0, int64(0)
			for i := range tc.n {
				u := tc.send(i)
				sent += int64(len(u.Raw))
				s.c.Unit(u)
				if i%(tc.n/40) == 0 || i == tc.n-1 {
					worst = max(worst, holds(s.c))
					if s.cuts = nil; worst > 4*tc.most<<20 {
						break
					}
				}
			}
			if worst > tc.most<<20 {
				t.Errorf("%d MB of %d MB are held", worst>>20, sent>>20)
			}
			if s.c.spilled.units > 0 != tc.drops || s.c.spilled.bytes < int64(s.c.spilled.units) {
				t.Errorf("%+v is said to be left out", s.c.spilled)
			}
		})
	}
}

// waits are the lists of a cutter in which units wait for their picture.
func waits(c *cutter) map[string][]held {
	return map[string][]held{"sound": c.queue.units, "sound of another time": c.stray.units, "other tracks": c.more.units}
}

// Whichever way a unit gets into one of the lists that wait for a picture, it counts there. A source that starts over again and
// again takes all of them: what came in the meantime joins the rest, and what a piece had goes back.
func TestEveryWayInCounts(t *testing.T) {
	const from, step = 100 * second, second / 25
	video, audio := &ts.Stream{PID: 0x100, Type: 0x1b, Codec: ts.H264}, &ts.Stream{PID: 0x101, Type: 0x81, Codec: ts.AC3}
	other := &ts.Stream{PID: 0x102, Type: 0x81, Codec: ts.AC3}
	raw := ts.AppendPES(nil, audio.PID, 0, make([]byte, 60<<10))
	picture := func(at int64, key ts.Key) *ts.Unit {
		return &ts.Unit{Kind: ts.Video, Raw: raw[:ts.PacketSize], PTS: at, DTS: at, PCR: ts.NoTime, Key: key, Params: key == ts.ClosedKey, Fields: 2}
	}
	nth := int64(0)
	sounds := func(n int64, at int64) (out []*ts.Unit) { // of both tracks, each a little later than the last
		for range n {
			nth++
			out = append(out, &ts.Unit{Kind: ts.Audio, Raw: raw, PTS: at + nth, DTS: at + nth, PCR: ts.NoTime},
				&ts.Unit{Kind: ts.Extra, Track: other, Raw: raw, PTS: at + nth, DTS: at + nth, PCR: ts.NoTime})
		}
		return out
	}
	nine := func(from int64) (out []*ts.Unit) {
		for i := range int64(9) {
			out = append(out, picture(from+i*step, map[bool]ts.Key{true: ts.ClosedKey, false: ts.NotKey}[i == 0]))
		}
		return out
	}
	back := picture(from-step, ts.NotKey) // the source starts over, a little before what it had sent
	for name, tc := range map[string]struct {
		send func(i int64) []*ts.Unit
		n    int64
	}{
		"as it comes, ahead of its picture": {func(int64) []*ts.Unit { return sounds(1, from+5*second) }, 600},
		"as it comes, from another time":    {func(int64) []*ts.Unit { return sounds(1, 5000*second) }, 600},
		"while the source starts over": {func(int64) []*ts.Unit {
			return append(append([]*ts.Unit{back}, sounds(2, from+5*second)...), nine(from)...)
		}, 240},
		"where the time breaks": {func(int64) []*ts.Unit { // what belongs to the new time may be in either list
			return slices.Concat(sounds(200, from+5*second), sounds(200, from+12*second), nine(from+4*second))
		}, 1},
		"back from a piece that begins again": {func(int64) []*ts.Unit {
			return slices.Concat(sounds(500, from+step), []*ts.Unit{back}, nine(from)[:1])
		}, 1},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSlicer()
			s.c.Program(&ts.Program{Number: 1, PMT: 0x1000, PCR: 0x100, Video: video, Audio: audio, More: []*ts.Stream{other}})
			for _, u := range nine(from) {
				s.c.Unit(u)
			}
			for i := range tc.n {
				for _, u := range tc.send(i) {
					s.c.Unit(u)
					for list, units := range waits(s.c) {
						size := 0
						for _, h := range units {
							size += len(h.raw)
						}
						if size > maxWaiting || len(units) > maxWaitingUnits {
							t.Fatalf("round %d: %d MB of %s wait", i, size>>20, list)
						}
					}
				}
			}
			if s.c.spilled.units == 0 {
				t.Error("nothing was left out")
			}
		})
	}
}

// What is left out of a channel is said in the log, with how much it was, and not over and over.
func TestWhatIsLeftOutIsSaid(t *testing.T) {
	var said bytes.Buffer
	now := time.Now()
	r := newReel(t, &provider{}, func(c *Config) { c.Log = slog.New(slog.NewTextHandler(&said, nil)) })
	defer r.Close()
	r.cfg.now = func() time.Time { return now }
	f := newFeed(&ingest{r: r, src: src})
	f.prog = &ts.Program{Number: 1, PMT: 0x1000, PCR: 0x100, Video: &ts.Stream{PID: 0x100, Codec: ts.H264}, More: []*ts.Stream{{PID: 0x102, Codec: ts.AAC}}}
	f.cut = newCutter(f.src, f.now, func(*cut) {})
	f.cut.Program(f.prog)
	flood := func(n int) {
		for i := range n {
			f.cut.Unit(&ts.Unit{Kind: ts.Extra, Track: f.prog.More[0], Raw: make([]byte, 100*ts.PacketSize), PTS: int64(i), DTS: int64(i), PCR: ts.NoTime})
		}
	}
	lines := func() int { return strings.Count(said.String(), "left out") }
	if f.tick(); lines() != 0 {
		t.Errorf("said without a reason: %s", said.String())
	}
	flood(1000)
	f.tick()
	first := said.String()
	flood(1000)
	f.tick()
	if lines() != 1 || !strings.Contains(first, "source="+string(src)) || !strings.Contains(first, fmt.Sprintf("packets=%d bytes=%d", 447, 447*100*ts.PacketSize)) {
		t.Errorf("said %d times: %s", lines(), said.String())
	}
	now = now.Add(2 * time.Minute)
	if f.tick(); lines() != 2 {
		t.Errorf("said %d times after a while: %s", lines(), said.String())
	}
	if f.tick(); lines() != 2 {
		t.Errorf("said again without anything new")
	}
	flood(1000)
	if f.close(); lines() != 3 {
		t.Errorf("not said in the end: %s", said.String())
	}
}

// The same for what is kept from one unit to the next: tracks that come under another number each time, the beginning of a
// channel that waits for its sound to be converted, and the notes of a voice whose ffmpeg is gone.
func TestNothingIsKeptForGood(t *testing.T) {
	r := newReel(t, &provider{}, nil)
	defer r.Close()
	video, audio := &ts.Stream{PID: 0x100, Codec: ts.H264}, &ts.Stream{PID: 0x101, Codec: ts.AAC}
	program := func(more ...*ts.Stream) *ts.Program {
		return &ts.Program{Number: 1, PMT: 0x1000, PCR: 0x100, Video: video, Audio: audio, More: more}
	}
	big := make([]byte, 1000*ts.PacketSize)

	s := newSlicer()
	s.c.Program(program())
	s.c.Unit(&ts.Unit{Kind: ts.Video, Raw: big[:ts.PacketSize], PTS: 0, DTS: 0, PCR: ts.NoTime, Key: ts.ClosedKey, Params: true, Fields: 2})
	for i := range 100 {
		page := &ts.Stream{PID: uint16(0x200 + i), Codec: ts.Teletext}
		s.c.Program(program(page))
		s.c.Unit(&ts.Unit{Kind: ts.Extra, Track: page, Raw: big, PTS: 0, DTS: 0, PCR: ts.NoTime})
	}
	if n := len(s.c.lastMore); n > 1 {
		t.Errorf("the last unit of %d tracks is kept", n)
	}

	f := newFeed(&ingest{r: r, src: src})
	f.prog = program()
	c := &converter{f: f, in: make(chan []byte, 8192), skip: true, picture: ts.NoTime, sound: ts.NoTime}
	for range 1000 {
		c.send(&ts.Unit{Kind: ts.Video, Raw: big, PTS: second, DTS: second, PCR: ts.NoTime}, true)
	}
	n := int(c.size.Load())
	for _, h := range c.held {
		n += len(h.raw)
	}
	if n > queueLimit+len(big) {
		t.Errorf("%d MB wait to be converted", n>>20)
	}

	v := newTap(r, stereo)
	v.run = &tapRun{in: make(chan []byte, 2000), frames: map[int64]spoke{}, ended: true}
	frame := ts.SoundFrame{AudioInfo: ts.AudioInfo{Codec: ts.AC3, Rate: 48000, Channels: 2}, Data: big[:100]}
	v.last = note{at: -2880, dur: 2880, SoundFrame: frame}
	for i := range 1000 {
		v.hear(note{at: int64(i) * 2880, dur: 2880, SoundFrame: frame})
	}
	if n := len(v.run.fed); n > 0 {
		t.Errorf("%d notes for an ffmpeg that is gone", n)
	}
}
