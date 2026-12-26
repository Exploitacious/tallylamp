package live

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"slices"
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
