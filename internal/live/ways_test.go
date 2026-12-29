package live

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/media/ts"
	"github.com/Exploitacious/tallylamp/internal/media/ts/tstest"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// Screens as they are met.
var (
	laptop  = copies.Ask{Quality: "auto", Caps: copies.Screen{MSE: true, Channels: 2, MaxHeight: 1080, Tallest: 2160}}
	theater = copies.Ask{Quality: "auto", Caps: copies.Screen{MSE: true, Channels: 6, MaxHeight: 2160, HEVC: true, HEVC10: true, HDR: true}}
	ipad    = copies.Ask{Quality: "auto", Caps: copies.Screen{NativeHLS: true, HEVC: true, HEVC10: true, HDR: true, AC3: true, EAC3: true, MaxHeight: 2160}}
	edge    = copies.Ask{Quality: "auto", Caps: copies.Screen{MSE: true, HEVC: true, HEVC10: true, MapsHDR: true, AC3: true, EAC3: true, MaxHeight: 2160}}
	// television takes the stream as it came.
	television = copies.Ask{Quality: "auto", Caps: copies.Screen{TS: true, Interlaced: true, Codecs: []string{"mpeg2"}, AVC10: true, MP2: true, DTS: true, HEVC: true, HEVC10: true,
		AC3: true, EAC3: true, HDR: true, Channels: 8, MaxHeight: 2160, Tallest: 2160}}
	mustRoom = func(a copies.Ask) copies.Ask { a.Surround = true; return a }
)

// swap plays one clip and takes the sound of another, with the same times, for the seconds that say so.
type swap struct {
	prog  *ts.Program
	other map[int64][]byte
	when  func(sec float64) bool
	out   []byte
}

func (s *swap) Program(p *ts.Program) { s.prog = p }
func (s *swap) Unit(u *ts.Unit) {
	if s.out == nil {
		s.out = append(s.out, s.prog.Tables(true, true)...)
	}
	raw := u.Raw
	if u.Kind == ts.Audio && s.when(seconds(u.PTS)) {
		if o := s.other[u.PTS]; o != nil {
			raw = o
		}
	}
	s.out = append(s.out, raw...)
}

// commercials is a channel whose sound goes from 5.1 to stereo and back.
func commercials(t testing.TB, codec string, sec float64, stereo func(sec float64) bool) []byte {
	t.Helper()
	apart := []string{"-pes_payload_size", "0"} // each frame in a packet of its own, so that they can be swapped
	big := tstest.Make(t, tstest.Clip{Seconds: sec, FPS: "50", GOP: 50, BFrames: 2, Tones: true, Mux: apart, Audio: []string{"-c:a", codec, "-b:a", "448k", "-af", "aformat=channel_layouts=5.1"}})
	small := tstest.Make(t, tstest.Clip{Seconds: sec, FPS: "50", GOP: 50, BFrames: 2, Tones: true, Mux: apart, Audio: []string{"-c:a", codec, "-b:a", "192k", "-af", "pan=stereo|c0=c0|c1=c1"}})
	s := &swap{other: map[int64][]byte{}, when: stereo}
	d := ts.NewDemuxer(&reading{fn: func(_ *ts.Program, u *ts.Unit) {
		if u.Kind == ts.Audio {
			s.other[u.PTS] = bytes.Clone(u.Raw)
		}
	}})
	d.Write(small)
	d.Flush()
	d = ts.NewDemuxer(s)
	d.Write(big)
	d.Flush()
	ts.Renumber(s.out, map[uint16]uint8{})
	return s.out
}

// channelsOf decodes sound and returns every channel, 48000 samples a second.
func channelsOf(t testing.TB, b []byte, format string) [][]float64 {
	t.Helper()
	cmd := exec.Command("ffmpeg", "-v", "error", "-nostdin", "-f", format, "-i", "pipe:0", "-map", "0:a:0", "-f", "f32le", "-ar", "48000", "pipe:1")
	var out, errs bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(b), &out, &errs
	if err := cmd.Run(); err != nil || errs.Len() > 0 {
		t.Fatalf("decoding the sound: %v %s", err, errs.String())
	}
	n := int(tstest.Probe(t, b, "a")["channels"].(float64))
	raw := out.Bytes()
	all := make([][]float64, n)
	for i := 0; i+4*n <= len(raw); i += 4 * n {
		for c := range all {
			all[c] = append(all[c], float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[i+4*c:]))))
		}
	}
	return all
}

// tone is how loud a frequency is in a second of sound, 1 for a full sine.
func tone(x []float64, hz int) float64 {
	x = x[len(x)/2-24000 : len(x)/2+24000]
	var re, im float64
	for i, v := range x {
		s, c := math.Sincos(2 * math.Pi * float64(hz) * float64(i) / 48000)
		re, im = re+v*c, im+v*s
	}
	return 2 * math.Hypot(re, im) / float64(len(x))
}

// seams looks for clicks in a steady tone: a sine is told by its last two samples, and where the next is
// not what they say something was cut. It returns the worst second against the usual one.
func seams(x []float64, hz int) (worst, usual float64) {
	k := 2 * math.Cos(2*math.Pi*float64(hz)/48000)
	const step = 256
	var all []float64
	for i := 9600; i+step < len(x)-9600; i += step {
		m := 0.0
		for j := i; j < i+step; j++ {
			m = max(m, math.Abs(x[j]-k*x[j-1]+x[j-2]))
		}
		all = append(all, m)
	}
	slices.Sort(all)
	return all[len(all)-1], all[len(all)/2]
}

// steadyFrames fails when frames of sound do not follow each other without a hole.
func steadyFrames(t testing.TB, what string, b []byte, step int64) {
	t.Helper()
	list := tstest.Packets(t, b, "a")
	for i := 1; i < len(list); i++ {
		if d := (list[i].PTS - list[i-1].PTS + 1<<33) % (1 << 33); d != step {
			t.Errorf("%s: frame %d of %d comes %d ticks after the last, not %d", what, i, len(list), d, step)
			return
		}
	}
}

func openFor(t testing.TB, r *Reel, p *provider, a copies.Ask) *Reader {
	t.Helper()
	rd := join(t, r, p)
	rd.For(a)
	return rd
}

// Dolby sound goes out as it came to a screen that plays it, and is made into 5.1 or stereo for the others,
// all from one connection and one set of files.
func TestDolbyForEveryScreen(t *testing.T) {
	// A key picture a second, so that no piece is without: those are made anew for a browser that comes later.
	b := tstest.Make(t, tstest.Clip{Seconds: 16, FPS: "50", GOP: 50, BFrames: 2, Offset: 95436, Tones: true, Audio: []string{"-c:a", "ac3", "-b:a", "448k"}})
	p := &provider{serve: whole(b)}
	bin, pids := counted(t, "")
	r := newReel(t, p, func(c *Config) { c.FFmpeg = bin })
	defer r.Close()

	asIs := openFor(t, r, p, edge)
	defer asIs.Close()
	eventually(t, "the segments", 10*time.Second, func() bool { return length(playlist(t, asIs)) > 11 })
	l := playlist(t, asIs)
	if n := len(pids()); n != 0 || asIs.Path() != "as is" || (asIs.Gets() != Gets{}) {
		t.Errorf("untouched: ffmpeg ran %d times, path %q, gets %+v", n, asIs.Path(), asIs.Gets())
	}
	pictures := hashes(t, l.read(t, asIs), "v")
	if q := asIs.Quality(); q.Audio != "ac3" || q.Channels != 6 {
		t.Errorf("quality %+v", q)
	}

	for _, tc := range []struct {
		name     string
		ask      copies.Ask
		channels int
	}{{"stereo", laptop, 2}, {"surround", theater, 6}, {"surround by wish", mustRoom(laptop), 6}} {
		rd := openFor(t, r, p, tc.ask)
		before := len(pids())
		if got := playlist(t, rd); strings.Join(got.names, " ") != strings.Join(l.names, " ") || len(got.breaks) != len(l.breaks) {
			t.Errorf("%s has another playlist:\n%s", tc.name, got.text)
		}
		out := l.read(t, rd)
		ran := len(pids()) - before
		if want := len(l.names); tc.name == "surround by wish" && ran != 0 || tc.name != "surround by wish" && ran != want {
			t.Errorf("%s: ffmpeg ran %d times for %d segments", tc.name, ran, want)
		}
		sameFrames(t, tc.name+" picture", hashes(t, out, "v"), pictures)
		steadyFrames(t, tc.name, out, aacTicks)
		if rd.Path() != "audio converted" || rd.Gets().Channels != tc.channels {
			t.Errorf("%s: path %q, gets %+v", tc.name, rd.Path(), rd.Gets())
		}
		all := channelsOf(t, out, "mpegts")
		if len(all) != tc.channels {
			t.Fatalf("%s has %d channels", tc.name, len(all))
		}
		loud := func(c, hz int) float64 { return tone(all[c], hz) }
		if tc.channels == 6 {
			for c, hz := range tstest.Tones {
				if got := loud(c, hz); math.Abs(got-0.2) > 0.03 {
					t.Errorf("channel %d has %.3f of its %d Hz", c, got, hz)
				}
			}
		} else if side, voices, back := loud(0, 300), loud(0, 700), loud(0, 1100); voices < 0.95*side || back > 0.6*side || back < 0.3*side || side < 0.08 {
			t.Errorf("stereo: side %.3f, voices %.3f, back %.3f", side, voices, back)
		}
		if worst, usual := seams(all[0], 300); tc.channels == 6 && worst > 6*usual {
			t.Errorf("%s: there is a click: %.5f, usually %.5f", tc.name, worst, usual)
		}
		// The sound is where the picture is.
		v, a := tstest.Packets(t, out, "v")[0].PTS, tstest.Packets(t, out, "a")[0].PTS
		if d := a - v; d < -3000 || d > 3000 {
			t.Errorf("%s: the sound begins %d ticks after the picture", tc.name, d)
		}
		rd.Close()
	}
	if p.worst != 1 { // it opens the source again when that has been silent for long, but only then
		t.Errorf("%d connections at once", p.worst)
	}
}

// While a channel is on, one ffmpeg makes the sound as it comes in; what it makes is what would have been
// made from the disk, frame for frame in time.
func TestSoundIsReadyAtTheEdge(t *testing.T) {
	b := tstest.Make(t, tstest.Clip{Seconds: 20, GOP: 25, Tones: true, Audio: []string{"-c:a", "ac3", "-b:a", "448k"}})
	p := &provider{serve: steady(stream{b: b, seconds: 20, burst: 12})}
	bin, pids := counted(t, "")
	r := newReel(t, p, func(c *Config) { c.FFmpeg = bin })
	defer r.Close()
	rd := openFor(t, r, p, theater)
	defer rd.Close()
	eventually(t, "the segments", 20*time.Second, func() bool { return length(playlist(t, rd)) > 10 })
	l := playlist(t, rd)
	out := l.read(t, rd)
	if n := len(pids()); n > 2 {
		t.Errorf("ffmpeg ran %d times", n)
	}
	steadyFrames(t, "at the edge", out, aacTicks)
	r.mu.Lock()
	for _, s := range rd.sh.segs {
		s.small = nil // as if they had been forgotten
	}
	rd.sh.live = nil
	r.mu.Unlock()
	again := l.read(t, rd)
	a, z := tstest.Packets(t, out, "a"), tstest.Packets(t, again, "a")
	if len(a) != len(z) || a[0].PTS != z[0].PTS {
		t.Errorf("%d frames from %d on at the edge, %d from %d on later", len(a), a[0].PTS, len(z), z[0].PTS)
	}
	if n := len(pids()); n < len(l.names) {
		t.Errorf("ffmpeg ran %d times in all", n)
	}
}

// American stations go from 5.1 to stereo and back all evening. No screen is told: with Dolby sound
// everything is made into one kind, so the playlist has no break either.
func TestCommercialsInStereo(t *testing.T) {
	stereo := func(sec float64) bool { return sec > 5 && sec < 9.3 || sec > 14 }
	b := commercials(t, "ac3", 18, stereo)
	p := &provider{serve: whole(b)}
	r := newReel(t, p, func(c *Config) { c.FFmpeg, _ = exec.LookPath("ffmpeg") })
	defer r.Close()
	for name, ask := range map[string]copies.Ask{"surround": theater, "stereo": laptop} {
		rd := openFor(t, r, p, ask)
		eventually(t, "the segments", 10*time.Second, func() bool { return length(playlist(t, rd)) > 14 })
		l := playlist(t, rd)
		if len(l.breaks) != 0 {
			t.Errorf("%s: breaks at %v", name, l.breaks)
		}
		out := l.read(t, rd)
		steadyFrames(t, name, out, aacTicks)
		all := channelsOf(t, out, "mpegts")
		if name == "surround" {
			at := func(c int, sec float64) float64 {
				i := int((sec - 1.4) * 48000)
				return tone(all[c][i-24000:i+24000], tstest.Tones[c])
			}
			if at(0, 3.5) < 0.17 || at(2, 3.5) < 0.17 || at(0, 7.5) < 0.17 || at(2, 7.5) > 0.01 || at(2, 11.5) < 0.17 {
				t.Errorf("left %.2f center %.2f, then left %.2f center %.2f, then center %.2f", at(0, 3.5), at(2, 3.5), at(0, 7.5), at(2, 7.5), at(2, 11.5))
			}
		}
		rd.Close()
	}
}

// AAC plays everywhere and is not touched, so there a change of channels is a break, and no segment has both.
func TestCommercialsInAAC(t *testing.T) {
	b := commercials(t, "aac", 18, func(sec float64) bool { return sec > 5 && sec < 9.3 })
	p := &provider{serve: whole(b)}
	r := newReel(t, p, func(c *Config) { c.FFmpeg, _ = exec.LookPath("ffmpeg") })
	defer r.Close()
	rd := openFor(t, r, p, laptop)
	defer rd.Close()
	eventually(t, "the segments", 10*time.Second, func() bool { return length(playlist(t, rd)) > 14 })
	l := playlist(t, rd)
	if len(l.breaks) != 2 {
		t.Errorf("breaks at %v", l.breaks)
	}
	had := 0.0
	for i, name := range l.names {
		out := listing{names: []string{name}}.read(t, rd)
		steadyFrames(t, name, out, aacTicks)
		var infos []ts.AudioInfo
		d := ts.NewDemuxer(&reading{fn: func(_ *ts.Program, u *ts.Unit) {
			if u.Kind == ts.Audio && (len(infos) == 0 || infos[len(infos)-1] != u.Sound || u.Mixed) {
				infos = append(infos, u.Sound)
			}
		}})
		d.Write(out)
		d.Flush()
		n := float64(infos[0].Channels)
		if len(infos) != 1 || i > 0 && (n != had) != slices.Contains(l.breaks, i) {
			t.Errorf("%s has %v after %v channels, breaks at %v", name, infos, had, l.breaks)
		}
		had = n
	}
	if rd.Path() != "as is" {
		t.Errorf("path %q", rd.Path())
	}
}

func hlg(sec float64, size, fps string) tstest.Clip {
	return tstest.Clip{Seconds: sec, Size: size, FPS: fps, Tones: true, Audio: []string{"-c:a", "ac3", "-b:a", "448k"}, Video: []string{"-c:v", "libx265", "-preset", "ultrafast", "-pix_fmt", "yuv420p10le",
		"-x265-params", "keyint=50:min-keyint=50:scenecut=0:bframes=2:log-level=error:colorprim=bt2020:transfer=arib-std-b67:colormatrix=bt2020nc"}}
}

// An HDR channel goes untouched to a screen that shows it, in fragments that say what it is, and is fitted
// to one that does not.
func TestHDRChannel(t *testing.T) {
	b := tstest.Make(t, hlg(9, "1280x720", "25"))
	p := &provider{serve: whole(b)}
	r := newReel(t, p, func(c *Config) { c.FFmpeg, _ = exec.LookPath("ffmpeg"); c.finish = time.Minute })
	defer r.Close()
	for name, ask := range map[string]copies.Ask{"as it is, 5.1 converted": theater, "all as it is": ipad, "mapped by the browser": edge} {
		rd := openFor(t, r, p, ask)
		eventually(t, "the segments", 10*time.Second, func() bool { return length(playlist(t, rd)) > 5 })
		l := playlist(t, rd)
		first := strings.Index(l.text, `#EXT-X-MAP:URI="i0.mp4"`)
		if first < 0 || strings.Count(l.text, "#EXT-X-MAP") != 1 || !strings.HasSuffix(l.names[0], ".m4s") || rd.Path() != "audio converted" && rd.Path() != "repackaged" {
			t.Fatalf("%s: path %q\n%s", name, rd.Path(), l.text)
		}
		out := listing{names: append([]string{"i0.mp4"}, l.names...)}.read(t, rd)
		sameFrames(t, name, pictureHashes(t, out, "mp4"), pictureHashes(t, b, "mpegts")[:len(pictureHashes(t, out, "mp4"))])
		info := probeAs(t, out, "mp4")
		if !strings.Contains(info, "arib-std-b67") || !strings.Contains(info, "bt2020") {
			t.Errorf("%s says it is %s", name, info)
		}
		if want := map[bool]string{true: "ac3", false: "aac"}[ask.Caps.AC3]; !strings.Contains(info, want) || !strings.Contains(info, "channels=6") {
			t.Errorf("%s has the sound %s", name, info)
		}
		if main := string(rd.Main()); (main != "") != ask.Caps.NativeHLS || main != "" && !strings.Contains(main, `CODECS="hvc1.2.4.L`) || main != "" && !strings.Contains(main, `,ac-3"`) || main != "" && !strings.Contains(main, "VIDEO-RANGE=HLG") {
			t.Errorf("%s begins with\n%s", name, main)
		}
		rd.Close()
	}

	rd := openFor(t, r, p, laptop)
	defer rd.Close()
	l := playlist(t, rd)
	out := l.read(t, rd)
	v := tstest.Probe(t, out, "v")
	if v["codec_name"] != "h264" || v["pix_fmt"] != "yuv420p" || v["color_transfer"] != "bt709" || rd.Path() != "converted" {
		t.Errorf("without HDR it is %v %v %v, path %q", v["codec_name"], v["pix_fmt"], v["color_transfer"], rd.Path())
	}
	if g := rd.Gets(); !g.Convert || !g.SDR || g.Height != 720 || g.Channels != 2 {
		t.Errorf("gets %+v", g)
	}
	plain := join(t, r, p)
	defer plain.Close()
	if is, was := shown(t, out), shown(t, listing{names: l.names}.read(t, plain)); fmt.Sprint(is) != fmt.Sprint(was) {
		t.Errorf("shows %d pictures, not %d, or at other times", len(is), len(was))
	}
	if q := rd.Quality(); !q.HDR || q.Range != model.RangeHLG || q.Depth != 10 {
		t.Errorf("quality %+v", q)
	}
}

func pictureHashes(t testing.TB, b []byte, format string) (out []string) {
	t.Helper()
	cmd := exec.Command("ffmpeg", "-v", "error", "-nostdin", "-f", format, "-i", "pipe:0", "-map", "0:v:0", "-f", "framemd5", "pipe:1")
	var errs bytes.Buffer
	cmd.Stdin, cmd.Stderr = bytes.NewReader(b), &errs
	o, err := cmd.Output()
	if err != nil || errs.Len() > 0 {
		t.Fatalf("decoding %s: %v %s", format, err, errs.String())
	}
	for _, line := range strings.Split(string(o), "\n") {
		if f := strings.Split(line, ","); len(f) == 6 {
			out = append(out, f[5])
		}
	}
	return out
}

func probeAs(t testing.TB, b []byte, format string) string {
	t.Helper()
	cmd := exec.Command("ffprobe", "-v", "error", "-f", format, "-show_entries", "stream=codec_name,channels,color_transfer,color_primaries", "-of", "compact", "pipe:0")
	cmd.Stdin = bytes.NewReader(b)
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// A machine that is too slow for a picture says so in a sentence, and one without ffmpeg too; both still give
// it to a screen that needs nothing made.
func TestCannotShow(t *testing.T) {
	p := &provider{serve: whole(tstest.Make(t, hlg(4, "1280x720", "25")))}
	r := newReel(t, p, func(c *Config) { c.FFmpeg, _ = exec.LookPath("ffmpeg") })
	defer r.Close()
	in := &inside{Video: ts.HEVC, Height: 720, Transfer: 18, FPS: 25}
	r.strains[r.kindOf(in)] = &strain{at: len(ladder), over: time.Now().Add(time.Hour)}
	rd := openFor(t, r, p, laptop)
	defer rd.Close()
	var no *CannotShow
	if err := rd.Playlist(t.Context(), io.Discard); !errors.As(err, &no) || !strings.Contains(no.Say, "720p HDR HEVC") {
		t.Errorf("got %v", err)
	}
	fine := openFor(t, r, p, edge)
	defer fine.Close()
	if err := fine.Playlist(t.Context(), io.Discard); err != nil {
		t.Error(err)
	}
	other := &provider{serve: p.serve}
	bare := newReel(t, other, nil)
	defer bare.Close()
	rd2 := openFor(t, bare, other, laptop)
	defer rd2.Close()
	if err := rd2.Playlist(t.Context(), io.Discard); !errors.Is(err, ErrNoConverter) || !errors.As(err, &no) {
		t.Errorf("without ffmpeg: %v", err)
	}
}

// What is too slow is made smaller, and in the end left alone.
func TestTooSlowGetsSmaller(t *testing.T) {
	r := newReel(t, &provider{}, func(c *Config) { c.FFmpeg = "ffmpeg" })
	defer r.Close()
	in := &inside{Video: ts.HEVC, Height: 2160, Transfer: 18, FPS: 50}
	r.strains[r.kindOf(in)] = &strain{}
	want := []step{{1080, false}, {720, false}, {720, true}}
	for i, s := range want {
		if got, ok := r.steps(full, in); !ok || got != s {
			t.Errorf("step %d is %+v %v", i, got, ok)
		}
		r.took(in, 4*time.Second, 5*time.Second, 1)
		r.took(in, 4*time.Second, 3*time.Second, 1) // once is chance
		r.took(in, 4*time.Second, 7*time.Second, 2) // two at a time
		r.took(in, 4*time.Second, 5*time.Second, 1)
		if got, _ := r.steps(full, in); got != s {
			t.Errorf("gave step %d up too early", i)
		}
		r.took(in, 4*time.Second, 9*time.Second, 2)
	}
	if _, ok := r.steps(full, in); ok {
		t.Error("still tries")
	}
	// What turns out to be easy is made larger, but never as large as what was too slow.
	r.strains[r.kindOf(in)] = &strain{at: 2, best: 1}
	for range 9 {
		r.took(in, 4*time.Second, 900*time.Millisecond, 1)
	}
	if got, _ := r.steps(full, in); got != want[1] {
		t.Errorf("easy: %+v", got)
	}
	for _, c := range []struct {
		k     load
		cores int
		at    int
	}{{load{tall: true, hdr: true, fast: true}, 8, 2}, {load{tall: true, hdr: true}, 4, 3}, {load{tall: true, hdr: true, gpu: true}, 4, 0}, {load{tall: true, hdr: true, fast: true, gpu: true}, 8, 1}, {load{hdr: true}, 6, 1}, {load{}, 4, 0}} {
		if got := firstStep(c.k, c.cores); got != c.at {
			t.Errorf("%+v on %d cores begins at step %d, want %d", c.k, c.cores, got, c.at)
		}
	}
}

func TestWays(t *testing.T) {
	r := newReel(t, &provider{}, func(c *Config) { c.FFmpeg = "ffmpeg" })
	defer r.Close()
	avc := inside{Video: ts.H264, Height: 1080, Depth: 8, Sound: ts.AAC, Channels: 2, Rate: 48000}
	five := avc
	five.Sound, five.Channels, five.Roomy = ts.AC3, 6, true
	plus := five
	plus.Sound = ts.EAC3
	two := avc
	two.Sound = ts.AC3
	uhd := plus
	uhd.Video, uhd.Depth, uhd.Height, uhd.Transfer = ts.HEVC, 10, 2160, 18
	quiet := theater
	quiet.Stereo = true
	safe, roomSafe, tvSafe := edge, theater, television
	safe.Safe, roomSafe.Safe, tvSafe.Safe = true, true, true
	loud := avc
	loud.Channels = 6
	away := laptop
	away.Away, away.AwayKbps = true, 4000
	small := edge
	small.Quality = "720"
	saver := func(a copies.Ask) copies.Ask { a.Save = true; return a }
	radio := inside{Sound: ts.EAC3, Channels: 6, Rate: 48000, Roomy: true}
	fields := five
	fields.Interlaced, fields.FPS, fields.Beside = true, 29.97, 3
	fieldsPlus, leans, old := fields, avc, five
	fieldsPlus.Sound, leans.Leans = ts.EAC3, true
	old.Video, old.Sound = ts.MPEG2, ts.MP2
	dts, mute := five, television // its screen says dts; the other one has no receiver behind it
	dts.Sound, mute.Caps.DTS = ts.DTS, false
	asked := func(a copies.Ask, q string) copies.Ask { a.Quality = q; return a }
	bare := copies.Ask{Quality: "auto", Caps: copies.Screen{TS: true}}
	for _, in := range []*inside{&uhd, &fields, &leans, &old} { // whatever this machine can do
		r.strains[r.kindOf(in)] = &strain{}
	}
	for name, c := range map[string]struct {
		ask  copies.Ask
		in   inside
		want way
	}{
		"plain":                           {laptop, avc, way{}},
		"AC-3 for a laptop":               {laptop, five, way{voice: &stereo}},
		"AC-3 for a theater":              {theater, five, way{voice: &surround}},
		"AC-3 in stereo for a theater":    {theater, two, way{voice: &stereo}},
		"AC-3 for somebody who wants two": {quiet, five, way{voice: &stereo}},
		"AC-3 where it plays":             {edge, five, way{}},
		"E-AC-3 through hls.js":           {edge, plus, way{mp4: true}},
		"E-AC-3 on Apple":                 {ipad, plus, way{}},
		"Dolby that failed before":        {safe, five, way{rung: full, voice: &stereo}},
		"AAC that failed before":          {safe, avc, way{rung: full, voice: &stereo}},
		"AAC in 5.1 that failed before":   {roomSafe, loud, way{rung: full, voice: &stereo}},
		"AAC that failed on the TV":       {tvSafe, avc, way{rung: full, voice: &stereo, all: true}},
		"HDR where it shows":              {ipad, uhd, way{mp4: true}},
		"HDR for a laptop":                {laptop, uhd, way{rung: full, voice: &stereo}},
		"away":                            {away, five, way{rung: rungs["720"], voice: &stereo}},
		"720 by choice, E-AC-3":           {small, plus, way{rung: rungs["720"], voice: &stereo}},
		"HDR for somebody who saves data": {saver(ipad), uhd, way{rung: rungs["720"]}},
		"the same with H.264":             {saver(laptop), avc, way{rung: rungs["720"]}},
		"radio in E-AC-3":                 {edge, radio, way{voice: &stereo}},
		"radio in E-AC-3 on Apple":        {ipad, radio, way{}},
		"1080i for a laptop":              {laptop, fields, way{rung: full, voice: &stereo}},
		"1080i as it comes for a laptop":  {asked(laptop, "original"), fields, way{rung: full, voice: &stereo}},
		"1080i with E-AC-3 in fragments":  {edge, fieldsPlus, way{rung: full, mp4: true}},
		"open groups on Apple":            {ipad, leans, way{rung: full}},
		"open groups on the TV":           {television, leans, way{all: true}},
		"1080i on the TV":                 {television, fieldsPlus, way{all: true}},
		"HDR on the TV":                   {television, uhd, way{all: true}},
		"MPEG-2 and MP2 on the TV":        {television, old, way{all: true}},
		"DTS on the TV":                   {television, dts, way{all: true}},
		"DTS on a TV that has none":       {mute, dts, way{voice: &surround, all: true}},
		"720 on the TV":                   {asked(television, "720"), fieldsPlus, way{rung: rungs["720"]}},
		"a TV that can do nothing":        {bare, old, way{rung: full, voice: &stereo, all: true}},
	} {
		got, err := r.decide(c.ask, &c.in, 9000, true, false)
		if err != nil || fmt.Sprint(got) != fmt.Sprint(c.want) {
			t.Errorf("%s: %+v %v, want %+v", name, got, err, c.want)
		}
	}
	// A channel that turns into something else under way stays in the wrapping it began in.
	if got, err := r.decide(edge, &plus, 9000, false, false); err != nil || got.mp4 || got.voice == nil {
		t.Errorf("E-AC-3 after a stream: %+v %v", got, err)
	}
	if got, err := r.decide(edge, &avc, 9000, false, true); err != nil || !got.mp4 {
		t.Errorf("H.264 after fragments: %+v %v", got, err)
	}
	// What is small enough already is left alone.
	if got, err := r.decide(saver(laptop), &avc, 3000, true, false); err != nil || !got.plain() {
		t.Errorf("little data for somebody who saves it: %+v %v", got, err)
	}
	// On a machine that is too slow to make it smaller, a screen that shows all of it gets all of it,
	// unless that would not get through to it.
	r.strains[r.kindOf(&uhd)] = &strain{at: len(ladder), over: time.Now().Add(time.Hour)}
	mine := ipad
	mine.Quality = "720"
	for name, ask := range map[string]copies.Ask{"720 by choice": mine, "saving data": saver(ipad)} {
		if got, err := r.decide(ask, &uhd, 9000, true, false); err != nil || got.rung != nil || !got.mp4 {
			t.Errorf("%s on a slow machine: %+v %v", name, got, err)
		}
	}
	mine.Away, mine.AwayKbps = true, 6000
	for want, ask := range map[string]copies.Ask{"too much for your connection away from home": mine, "which this device can't play": laptop} {
		var no *CannotShow
		if _, err := r.decide(ask, &uhd, 9000, true, false); !errors.As(err, &no) || !strings.Contains(no.Say, want) {
			t.Errorf("wanted %q, got %v", want, err)
		}
	}
}

// ahead sends every packet of sound that much before the picture it belongs to, as heard by somebody
// who tunes in: what was sent before the first picture is gone.
func soundAhead(b []byte, by int64) []byte {
	type unit struct {
		at  int64
		raw []byte
	}
	var pictures, sound []unit
	var prog *ts.Program
	d := ts.NewDemuxer(&reading{fn: func(p *ts.Program, u *ts.Unit) {
		prog = p
		switch u.Kind {
		case ts.Audio:
			sound = append(sound, unit{u.PTS - by, bytes.Clone(u.Raw)})
		case ts.Video:
			pictures = append(pictures, unit{u.DTS, bytes.Clone(u.Raw)})
		}
	}})
	d.Write(b)
	d.Flush()
	out := prog.Tables(true, true)
	for len(sound) > 0 && sound[0].at < pictures[0].at {
		sound = sound[1:]
	}
	for _, x := range pictures {
		for len(sound) > 0 && sound[0].at <= x.at {
			out, sound = append(out, sound[0].raw...), sound[1:]
		}
		out = append(out, x.raw...)
	}
	ts.Renumber(out, map[uint16]uint8{})
	return out
}

// When a sender is so far ahead with its sound that the first piece has none, a player is still told
// that there is some: it hears that only once, and gives up when it finds what it was not told.
func TestSilentBeginning(t *testing.T) {
	p := &provider{serve: whole(soundAhead(tstest.Make(t, hlg(9, "1280x720", "25")), 2*second))}
	r := newReel(t, p, func(c *Config) { c.FFmpeg, _ = exec.LookPath("ffmpeg") })
	defer r.Close()
	for name, ask := range map[string]copies.Ask{"ac3": ipad, "ac-3 too": edge, "aac": theater} {
		rd := openFor(t, r, p, ask)
		eventually(t, "the segments", 10*time.Second, func() bool { return length(playlist(t, rd)) > 5 })
		if s := rd.sh.segs[0]; s.heard[1] != 0 {
			t.Fatalf("the first piece has sound: %v", s.heard)
		}
		l := playlist(t, rd)
		out := listing{names: append([]string{"i0.mp4"}, l.names...)}.read(t, rd)
		if info, want := probeAs(t, out, "mp4"), map[bool]string{true: "ac3", false: "aac"}[ask.Caps.AC3]; !strings.Contains(info, want) || !strings.Contains(info, "channels=6") || !strings.Contains(info, "hevc") {
			t.Errorf("%s: %s", name, info)
		}
		cmd := exec.Command("ffmpeg", "-v", "error", "-xerror", "-nostdin", "-f", "mp4", "-i", "pipe:0", "-f", "null", "-")
		cmd.Stdin = bytes.NewReader(out)
		if said, err := cmd.CombinedOutput(); err != nil || len(said) > 0 {
			t.Errorf("%s does not decode: %v %s", name, err, said)
		}
		if main := string(rd.Main()); ask.Caps.NativeHLS && !strings.Contains(main, `,ac-3"`) {
			t.Errorf("%s begins with\n%s", name, main)
		}
		rd.Close()
	}
}

// A screen that is stopped while it waits for the next segment gets the end of the list.
func TestStoppedWhileWaiting(t *testing.T) {
	p := &provider{serve: whole(tstest.Make(t, tstest.Clip{Seconds: 6}))}
	r := newReel(t, p, nil)
	defer r.Close()
	rd := join(t, r, p)
	eventually(t, "the segments", 5*time.Second, func() bool { return len(playlist(t, rd).names) > 3 })
	last := playlist(t, rd)
	var b bytes.Buffer
	done := make(chan error, 1)
	go func() { done <- rd.PlaylistFor(context.Background(), &b, int64(last.seq+len(last.names)), false) }()
	time.Sleep(100 * time.Millisecond)
	rd.Close()
	if err := <-done; err != nil || !parse(t, b.String()).ended {
		t.Errorf("%v\n%s", err, b.String())
	}
	if err := rd.PlaylistFor(context.Background(), io.Discard, -1, false); !errors.Is(err, ErrClosed) {
		t.Errorf("after that: %v", err)
	}
}

// A graphics card that decodes no HEVC, or that is none, costs a moment and not the picture.
func TestHDRWithoutTheCard(t *testing.T) {
	p := &provider{serve: whole(tstest.Make(t, hlg(4, "1280x720", "25")))}
	bin, pids := counted(t, "")
	r := newReel(t, p, func(c *Config) { c.FFmpeg, c.GPU = bin, "/nonexistent" })
	defer r.Close()
	rd := openFor(t, r, p, laptop)
	defer rd.Close()
	l := playlist(t, rd)
	if v := tstest.Probe(t, listing{names: l.names[:1]}.read(t, rd), "v"); v["codec_name"] != "h264" || v["color_transfer"] != "bt709" {
		t.Errorf("%v %v", v["codec_name"], v["color_transfer"])
	}
	if r.gpuBlind.Load() == 0 || r.gpuFails.Load() == 0 || len(pids()) < 3 {
		t.Errorf("%d and %d failures, ffmpeg ran %d times", r.gpuBlind.Load(), r.gpuFails.Load(), len(pids()))
	}
	in := &inside{Video: ts.HEVC, Width: 3840, Height: 2160, Transfer: 18, FPS: 50}
	got := strings.Join(picturing{rung: full, step: step{1080, false}, in: in, first: zero, fps: 50, gpu: "/dev/dri/renderD128", decode: true}.args(), " ")
	for _, want := range []string{"-hwaccel vaapi -hwaccel_device va -hwaccel_output_format vaapi -copyts", "scale_vaapi=w=1920:h=1080:format=p010,hwdownload,format=p010le,zscale=tin=arib-std-b67", ",format=nv12,hwupload -c:v h264_vaapi"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
}

// Two programs whose clocks show the same times are told apart by their sound: one has a tone.
func toneThenHush(t *testing.T) (tones, hush []byte) {
	loud := []string{"-c:a", "ac3", "-b:a", "448k"}
	tones = tstest.Make(t, tstest.Clip{Seconds: 24, GOP: 25, Tones: true, Audio: loud})
	hush = tstest.Make(t, tstest.Clip{Seconds: 24, GOP: 25, Tones: true, Audio: append(loud, "-af", "volume=0.001")})
	return tones, hush
}

// has says which of the two the sound of a segment is from; ok is false when it is too short to tell.
func hasTone(t *testing.T, rd *Reader, name string) (yes, ok bool) {
	t.Helper()
	if n, _, _ := parseName(name); rd.sh.find(n).dur < 9*second/10 { // also those that begin without a key picture
		return false, false
	}
	x := channelsOf(t, listing{names: []string{name}}.read(t, rd), "mpegts")[0]
	return len(x) >= 48000 && tone(x, 300) > 0.05, len(x) >= 48000
}

// A channel that starts over may count from the same time again. Nobody hears the sound from before the
// interruption with the pictures from after it.
func TestSoundOfAChannelThatStartsOver(t *testing.T) {
	t.Parallel()
	tones, hush := toneThenHush(t)
	p := &provider{serve: func(ctx context.Context, n int, w io.Writer) error {
		if n > 1 {
			return stream{b: hush, seconds: 24, burst: 2}.send(ctx, w, 0) // too slow to pass for a repeat
		}
		one, stop := context.WithTimeout(ctx, 3500*time.Millisecond) // 14 seconds of it
		defer stop()
		_ = stream{b: tones, seconds: 24, burst: 24}.send(one, w, 0) // it is cut off
		return io.EOF
	}}
	bin, pids := counted(t, "")
	r := newReel(t, p, func(c *Config) { c.FFmpeg = bin })
	defer r.Close()
	rd := openFor(t, r, p, laptop)
	defer rd.Close()
	seen, before, after := map[string]bool{}, 0, 0
	eventually(t, "the channel to go on after the break", 60*time.Second, func() bool {
		l := playlist(t, rd)
		for i, name := range l.names {
			if seen[name] {
				continue
			}
			seen[name] = true
			late := len(l.breaks) > 0 && i >= l.breaks[0]
			yes, ok := hasTone(t, rd, name)
			switch {
			case !ok:
			case yes == late:
				t.Errorf("%s, after the break %v, has the tone: %v", name, late, yes)
			case late:
				after++
			default:
				before++
			}
		}
		return after >= 3
	})
	if n := len(pids()); before == 0 || n > len(seen) {
		t.Errorf("%d segments before the break and %d after it; ffmpeg ran %d times for %d", before, after, n, len(seen))
	}
}

// Somebody comes back to a channel that counts from the same time with every connection, and rewinds.
func TestSoundOfAnEarlierVisit(t *testing.T) {
	t.Parallel()
	tones, hush := toneThenHush(t)
	p := &provider{serve: func(ctx context.Context, n int, w io.Writer) error {
		if n == 1 {
			return stream{b: tones, seconds: 24, burst: 24}.send(ctx, w, 0)
		}
		return stream{b: hush, seconds: 24, burst: 24}.send(ctx, w, 0)
	}}
	r := newReel(t, p, func(c *Config) { c.FFmpeg, _ = exec.LookPath("ffmpeg"); c.Grace = 100 * time.Millisecond })
	defer r.Close()
	rd := openFor(t, r, p, edge)
	eventually(t, "the first visit", 20*time.Second, func() bool { return length(playlist(t, rd)) > 12 })
	old := playlist(t, rd).names
	rd.Close()
	eventually(t, "the channel to be let go", 10*time.Second, func() bool { n, _ := p.connections(); return n == 0 })
	rd = openFor(t, r, p, laptop)
	defer rd.Close()
	eventually(t, "the second visit", 20*time.Second, func() bool { return len(playlist(t, rd).names) > len(old)+5 })
	told := 0
	for _, name := range old {
		if yes, ok := hasTone(t, rd, name); ok {
			if told++; !yes {
				t.Errorf("%s has the sound of the later visit", name)
			}
		}
	}
	if told == 0 {
		t.Error("nothing was long enough to tell")
	}
}
