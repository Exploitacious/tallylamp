package live

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/media/ts"
	"github.com/Exploitacious/tallylamp/internal/media/ts/tstest"
)

// These tests run ffmpeg, which no bubble can hold, so they run in real time and
// send as fast as they can.

// whole sends b once and then keeps the connection open.
func whole(b []byte) func(context.Context, int, io.Writer) error {
	return func(ctx context.Context, _ int, w io.Writer) error {
		if _, err := w.Write(b); err != nil {
			return err
		}
		<-ctx.Done()
		return ctx.Err()
	}
}

// counted is an ffmpeg that writes its process id to a file before it starts.
func counted(t testing.TB, instead string) (bin string, pids func() []int) {
	t.Helper()
	dir := t.TempDir()
	real, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Fatal(err)
	}
	if instead == "" {
		instead = "exec " + real + ` "$@"`
	}
	bin = filepath.Join(dir, "ffmpeg")
	list := filepath.Join(dir, "pids")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho $$ >> "+list+"\n"+instead+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin, func() []int { return readPids(t, list) }
}

func readPids(t testing.TB, path string) []int {
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	var out []int
	for _, f := range strings.Fields(string(b)) {
		n, err := strconv.Atoi(f)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, n)
	}
	return out
}

// alive reports whether a process still runs; one that only waits to be reaped
// does not.
func alive(pid int) bool {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return false
	}
	return !strings.Contains(string(b), ") Z ")
}

func eventually(t testing.TB, what string, d time.Duration, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(d); !ok(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("still waiting: %s", what)
		}
	}
}

func length(l listing) (total float64) {
	for _, d := range l.durs {
		total += d
	}
	return total
}

// unread is a picture in a format we do not take apart, so all of it goes through one ffmpeg before it is cut.
var unread = []string{"-c:v", "mpeg4", "-g", "25", "-bf", "2", "-b:v", "1M"}

func TestConversion(t *testing.T) {
	x264 := []string{"-c:v", "libx264", "-preset", "ultrafast", "-g", "25"}
	for name, tc := range map[string]struct {
		clip   tstest.Clip
		fps    float64
		height float64
		same   bool    // the picture is not touched
		from   float64 // where in the clip to start, as a share of it
		tail   float64 // seconds that are lost
		sound  string  // aac when not stated
		door   bool    // it is converted once, for everybody, before it is cut
	}{
		"h264 with mp2":            {clip: tstest.Clip{Seconds: 12, BFrames: 2, Audio: []string{"-c:a", "mp2", "-ac", "2"}}, fps: 25, height: 180, same: true},
		"interlaced with ac3":      {clip: tstest.Clip{Seconds: 12, Size: "720x576", Video: append([]string{"-flags", "+ilme+ildct", "-x264-params", "tff=1"}, x264...), Audio: []string{"-c:a", "ac3", "-ac", "6"}}, fps: 50, height: 576, sound: "ac3"},
		"h264 that looks back":     {clip: tstest.Clip{Seconds: 12, Video: []string{"-c:v", "libx264", "-preset", "veryfast", "-bf", "2", "-g", "25", "-x264-params", "open-gop=1:scenecut=0"}}, fps: 25, height: 180, from: 0.05, tail: 1},
		"mpeg2 interlaced and mp2": {clip: tstest.Clip{Seconds: 12, Size: "720x576", Video: []string{"-c:v", "mpeg2video", "-flags", "+ilme+ildct", "-g", "12"}, Audio: []string{"-c:a", "mp2"}}, fps: 50, height: 576},
		"h264 interlaced":          {clip: tstest.Clip{Seconds: 12, Size: "720x576", Video: append([]string{"-flags", "+ilme+ildct", "-x264-params", "tff=1"}, x264...)}, fps: 50, height: 576},
		"no keyframes":             {clip: tstest.Clip{Seconds: 24, Video: []string{"-c:v", "libx264", "-preset", "ultrafast", "-g", "9999", "-x264-params", "scenecut=0:intra-refresh=1"}}, fps: 25, height: 180, tail: 12, door: true},
		"a format we don't read":   {clip: tstest.Clip{Seconds: 12, Video: unread, Audio: []string{"-c:a", "mp2"}}, fps: 25, height: 180, door: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			in := tstest.Make(t, tc.clip)
			p := &provider{serve: whole(in[int(tc.from*float64(len(in))):])}
			bin, pids := counted(t, "")
			r := newReel(t, p, func(c *Config) { c.FFmpeg, c.stuck, c.finish = bin, time.Minute, time.Minute })
			defer r.Close()
			player := laptop
			player.Caps.AC3, player.Caps.EAC3, player.Caps.Channels = true, true, 6
			rd := openFor(t, r, p, player)
			// What ffmpeg still holds comes out when the ingest ends.
			for had, since := 0.0, time.Now(); had == 0 || time.Since(since) < 3*time.Second; time.Sleep(100 * time.Millisecond) {
				if now := length(playlist(t, rd)); now != had {
					had, since = now, time.Now()
				}
			}
			if path := rd.Path(); path != map[bool]string{true: "audio converted", false: "converted"}[tc.same] {
				t.Errorf("path %q", path)
			}
			q := rd.Quality()
			r.mu.Lock()
			r.halt(rd.in, errIdle)
			r.mu.Unlock()
			eventually(t, "the end of the ingest", 20*time.Second, func() bool { return playlist(t, rd).ended })
			l := playlist(t, rd)
			if d := length(l) - (tc.clip.Seconds - tc.tail); math.Abs(d) > 0.6 {
				t.Errorf("%.2f s came out of %.2f", length(l), tc.clip.Seconds)
			}
			out := l.read(t, rd)
			v, a := tstest.Probe(t, out, "v"), tstest.Probe(t, out, "a")
			var num, den float64
			fmt.Sscanf(v["r_frame_rate"].(string), "%f/%f", &num, &den)
			if v["codec_name"] != "h264" || v["pix_fmt"] != "yuv420p" || v["field_order"] != "progressive" || num/den != tc.fps || v["height"] != tc.height {
				t.Errorf("the picture is %v %v %v at %v, %v lines", v["codec_name"], v["pix_fmt"], v["field_order"], v["r_frame_rate"], v["height"])
			}
			if want := map[string]float64{"": 2, "ac3": 6}[tc.sound]; a["codec_name"] != cmp.Or(tc.sound, "aac") || tc.clip.Audio != nil && a["channels"] != want {
				t.Errorf("the sound is %v with %v channels", a["codec_name"], a["channels"])
			}
			if tc.same {
				strip := func(list []string) (out []string) {
					for _, h := range list {
						out = append(out, h[strings.Index(h, " "):])
					}
					return out
				}
				// The last picture may have been cut off for all we know, so it is left out.
				want := strip(hashes(t, in, "v"))
				sameFrames(t, "picture", strip(hashes(t, out, "v")), want[:len(want)-1])
			}
			tstest.Decodes(t, out, "all of it")
			tstest.Decodes(t, listing{names: l.names[:1]}.read(t, rd), "the first segment")
			if !q.Measured || q.Kbps == 0 || tc.clip.Size == "720x576" && !q.Interlace {
				t.Errorf("quality %+v", q)
			}
			rd.Close()
			want := len(l.names) // one for each picture, or for each piece of sound
			switch {
			case tc.door:
				want = 1
			case !tc.same && tc.clip.Audio != nil && tc.sound == "":
				want *= 2
			}
			n := len(pids())
			if slices.Contains(tc.clip.Audio, "mp2") && !tc.door { // some make it as it comes in, as far as they keep up with the test
				want = min(n, want+4)
			}
			if n != want || n == 0 {
				t.Errorf("ffmpeg ran %d times, not %d", n, want)
			}
			for _, pid := range pids() {
				if alive(pid) {
					t.Errorf("ffmpeg %d is still there", pid)
				}
			}
		})
	}
}

func TestConversionStitchesRepeats(t *testing.T) {
	in := tstest.Make(t, tstest.Clip{Seconds: 16, Video: unread, Offset: 95436, Audio: []string{"-c:a", "mp2"}})
	at := func(share float64) int { return int(share*float64(len(in))) / ts.PacketSize * ts.PacketSize }
	p := &provider{serve: func(ctx context.Context, n int, w io.Writer) error {
		if n == 1 {
			w.Write(in[:at(0.6)+50])
			return io.ErrUnexpectedEOF
		}
		return whole(in[at(0.35):])(ctx, n, w)
	}}
	r := newReel(t, p, func(c *Config) { c.FFmpeg, _ = exec.LookPath("ffmpeg"); c.finish = time.Minute })
	defer r.Close()
	rd := join(t, r, p)
	defer rd.Close()
	eventually(t, "both connections", 10*time.Second, func() bool { _, ever := p.connections(); return ever == 2 })
	time.Sleep(time.Second)
	r.mu.Lock()
	r.halt(rd.in, errIdle)
	r.mu.Unlock()
	eventually(t, "the end of the ingest", 30*time.Second, func() bool { return playlist(t, rd).ended })
	l := playlist(t, rd)
	if n := len(tstest.Packets(t, l.read(t, rd), "v")); n != 16*25-1 || len(l.breaks) != 0 {
		t.Errorf("%d pictures, breaks at %v", n, l.breaks)
	}
	tstest.Decodes(t, l.read(t, rd), "all of it")
}

func TestConverterThatDies(t *testing.T) {
	s := stream{b: tstest.Make(t, tstest.Clip{Seconds: 20, Video: unread}), seconds: 20, burst: 1e9}
	p := &provider{serve: steady(s)}
	bin, pids := counted(t, "")
	r := newReel(t, p, func(c *Config) { c.FFmpeg = bin })
	defer r.Close()
	rd := join(t, r, p)
	defer rd.Close()
	first := playlist(t, rd)
	syscall.Kill(pids()[0], syscall.SIGKILL)
	eventually(t, "a second ffmpeg and its segments", 30*time.Second, func() bool {
		l := playlist(t, rd)
		return len(l.breaks) == 1 && len(l.names) > l.breaks[0]+3
	})
	if l := playlist(t, rd); l.seq != first.seq || l.ended {
		t.Errorf("the window did not carry on:\n%s", l.text)
	}
	if n := len(pids()); n != 2 {
		t.Errorf("ffmpeg ran %d times", n)
	}
	if _, ever := p.connections(); ever != 1 {
		t.Errorf("%d upstream connections", ever)
	}
}

func TestGPUThatFails(t *testing.T) {
	in := tstest.Make(t, tstest.Clip{Seconds: 9, GOP: 25, Size: "1280x720", Audio: []string{"-c:a", "aac"},
		Video: unread})
	p := &provider{serve: steady(stream{b: in, seconds: 9, burst: 1e9})}
	bin, pids := counted(t, "")
	r := newReel(t, p, func(c *Config) { c.FFmpeg, c.GPU = bin, "/nonexistent" })
	defer r.Close()
	rd := join(t, r, p)
	defer rd.Close()
	l := playlist(t, rd)
	if n := len(pids()); n != 2 || rd.Path() != "converted" {
		t.Errorf("ffmpeg ran %d times, path %q", n, rd.Path())
	}
	small := join(t, r, p)
	defer small.Close()
	small.For(copies.Ask{Quality: "480"})
	for _, name := range l.names {
		tstest.Decodes(t, listing{names: []string{name}}.read(t, small), "small "+name)
	}
}

func TestConverterThatHangs(t *testing.T) {
	s := stream{b: tstest.Make(t, tstest.Clip{Seconds: 20, Video: unread}), seconds: 20, burst: 1e9}
	p := &provider{serve: steady(s)}
	bin, pids := counted(t, "exec sleep 1000")
	r := newReel(t, p, func(c *Config) { c.FFmpeg, c.stuck = bin, 300*time.Millisecond })
	defer r.Close()
	rd := join(t, r, p)
	defer rd.Close()
	if err := rd.Playlist(t.Context(), io.Discard); !errors.Is(err, ErrNoConverter) {
		t.Errorf("got %v", err)
	}
	if n := len(pids()); n != 4 {
		t.Errorf("ffmpeg ran %d times", n)
	}
	for _, pid := range pids() {
		if alive(pid) {
			t.Errorf("%d is still there", pid)
		}
	}
}

func TestNoConverter(t *testing.T) {
	p := &provider{serve: whole(tstest.Make(t, tstest.Clip{Seconds: 3, Video: unread}))}
	r := newReel(t, p, nil)
	defer r.Close()
	rd := join(t, r, p)
	defer rd.Close()
	if err := rd.Playlist(t.Context(), io.Discard); !errors.Is(err, ErrNoConverter) {
		t.Errorf("got %v", err)
	}
	// What one screen cannot play is that screen's trouble.
	for name, clip := range map[string]tstest.Clip{
		"MP2 audio":     {Seconds: 3, Audio: []string{"-c:a", "mp2"}},
		"MPEG-2, which": {Seconds: 3, Video: []string{"-c:v", "mpeg2video", "-g", "12"}},
		"H.264, which":  {Seconds: 3, Size: "720x576", Video: []string{"-c:v", "libx264", "-preset", "ultrafast", "-g", "25", "-flags", "+ilme+ildct", "-x264-params", "tff=1"}},
	} {
		p := &provider{serve: whole(tstest.Make(t, clip))}
		r := newReel(t, p, nil)
		defer r.Close()
		tv, browser := openFor(t, r, p, television), openFor(t, r, p, laptop)
		defer tv.Close()
		defer browser.Close()
		if err := tv.Playlist(t.Context(), io.Discard); err != nil || tv.Path() != "as is" {
			t.Errorf("%s on the TV: %v, path %q", name, err, tv.Path())
		}
		var no *CannotShow
		if err := browser.Playlist(t.Context(), io.Discard); !errors.Is(err, ErrNoConverter) || !errors.As(err, &no) || !strings.Contains(no.Say, name) {
			t.Errorf("%s in a browser: %v", name, err)
		}
	}
}

// TestNoOrphans kills a whole server the hard way while it converts. The program
// it had started ignores the end of its input, so nothing but the kernel can have
// ended it.
func TestNoOrphans(t *testing.T) {
	const env = "LIVE_TEST_SERVER"
	if dir := os.Getenv(env); dir != "" {
		b, err := os.ReadFile(filepath.Join(dir, "clip"))
		if err != nil {
			t.Fatal(err)
		}
		p := &provider{serve: whole(b)}
		r := newReel(t, p, func(c *Config) { c.FFmpeg = filepath.Join(dir, "ffmpeg") })
		join(t, r, p)
		select {}
	}
	bin, pids := counted(t, `trap "" TERM HUP PIPE; while :; do sleep 0.1; done`)
	dir := filepath.Dir(bin)
	if err := os.WriteFile(filepath.Join(dir, "clip"), tstest.Make(t, tstest.Clip{Seconds: 3, Video: unread}), 0o644); err != nil {
		t.Fatal(err)
	}
	server := exec.Command(os.Args[0], "-test.run=^TestNoOrphans$")
	server.Env = append(os.Environ(), env+"="+dir)
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the converter to start", 10*time.Second, func() bool { return len(pids()) == 1 })
	pid := pids()[0]
	if !alive(pid) {
		t.Fatal("the converter is not running")
	}
	if err := server.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	server.Wait()
	eventually(t, "the converter to be gone", 2*time.Second, func() bool { return !alive(pid) })
}

func TestSmallCopies(t *testing.T) {
	for name, clip := range map[string]tstest.Clip{
		"closed":              {Seconds: 14, FPS: "50", GOP: 50, BFrames: 2, Size: "1280x720"},
		"long groups":         {Seconds: 16, FPS: "50", GOP: 250, BFrames: 2, Size: "1280x720"},
		"open, over the wrap": {Seconds: 14, FPS: "30000/1001", GOP: 30, BFrames: 3, Open: true, Size: "1280x720", Offset: 95437},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := &provider{serve: whole(tstest.Make(t, clip))}
			bin, pids := counted(t, "")
			r := newReel(t, p, func(c *Config) { c.FFmpeg = bin })
			defer r.Close()
			open := func() *Reader { return join(t, r, p) }
			if clip.Open {
				// With ffmpeg at hand this stream would be converted on its way in. Take
				// it from a recording made without.
				dir := record(t, p, 11)
				open = func() *Reader {
					rd, err := r.OpenKept(dir)
					if err != nil {
						t.Error(err)
					}
					return rd
				}
			}
			rd := open()
			defer rd.Close()
			eventually(t, "the segments", 5*time.Second, func() bool { return length(playlist(t, rd)) > 10.9 })
			full := playlist(t, rd)
			original := full.read(t, rd)

			for _, rung := range []string{"720", "480", "audio"} {
				before := len(pids())
				var out [2][]byte
				var wg sync.WaitGroup
				for i := range out {
					wg.Go(func() {
						small := open()
						defer small.Close()
						small.For(copies.Ask{Quality: rung})
						l := playlist(t, small)
						if strings.Join(l.names, " ") != strings.Join(full.names, " ") || length(l) != length(full) {
							t.Errorf("%s has another playlist:\n%s", rung, l.text)
						}
						out[i] = l.read(t, small)
						if rung == "480" {
							for _, name := range l.names {
								tstest.Decodes(t, listing{names: []string{name}}.read(t, small), "small "+name)
							}
						}
					})
				}
				wg.Wait()
				if !bytes.Equal(out[0], out[1]) {
					t.Errorf("%s: two viewers got different copies", rung)
				}
				ran := len(pids()) - before
				sameFrames(t, rung+" sound", hashes(t, out[0], "a"), hashes(t, original, "a"))
				if rung == "audio" {
					if ran != 0 || len(out[0]) > len(original)/8 {
						t.Errorf("sound alone: ffmpeg ran %d times, %d of %d bytes", ran, len(out[0]), len(original))
					}
					continue
				}
				if ran != len(full.names) {
					t.Errorf("%s: ffmpeg ran %d times for %d segments", rung, ran, len(full.names))
				}
				was, is := shown(t, original), shown(t, out[0])
				if rung == "480" && clip.FPS == "50" {
					for i, p := range is {
						if i > 0 && p-is[i-1] != second/25 {
							t.Fatalf("480: picture %d comes %d ticks after the last", i, p-is[i-1])
						}
					}
					if n := len(was) - 2*len(is); n < -1 || n > 1 || is[0]-was[0] > second/50 {
						t.Errorf("480 shows %d of %d pictures from %d on, not %d", len(is), len(was), is[0], was[0])
					}
				} else if fmt.Sprint(is) != fmt.Sprint(was) {
					t.Errorf("%s shows %d pictures, the original %d, or at other times", rung, len(is), len(was))
				}
				if v := tstest.Probe(t, out[0], "v"); fmt.Sprint(v["height"]) != rung {
					t.Errorf("%s is %v lines high", rung, v["height"])
				}
			}
		})
	}
}

// With Data saver on, and in a size that was chosen to spare the connection, no converted segment of a channel is larger
// than the one that came.
func TestAConversionThatSparesIsNeverLarger(t *testing.T) {
	hevc := []string{"-c:v", "libx265", "-preset", "ultrafast", "-x265-params", "keyint=50:min-keyint=50:scenecut=0:bframes=2:log-level=error"}
	thin := []string{"-c:v", "libx264", "-preset", "veryfast", "-b:v", "300k", "-maxrate", "300k", "-bufsize", "300k", "-g", "50", "-x264-params", "scenecut=0"}
	saver, hd, sd := laptop, laptop, laptop
	saver.Save, hd.Quality, sd.Quality = true, "720", "480"
	for name, c := range map[string]struct {
		video []string
		ask   copies.Ask
	}{
		"data saver, a format the screen lacks": {hevc, saver},
		"720 of a channel that sends little":    {thin, hd},
		"480 of it":                             {thin, sd},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := &provider{serve: whole(tstest.Make(t, tstest.Clip{Seconds: 14, Size: "1280x720", Video: c.video}))}
			r := newReel(t, p, func(c *Config) { c.FFmpeg, _ = exec.LookPath("ffmpeg") })
			defer r.Close()
			rd := join(t, r, p)
			defer rd.Close()
			eventually(t, "the segments", 10*time.Second, func() bool { return length(playlist(t, rd)) > 10.9 })
			l := playlist(t, rd)
			small := openFor(t, r, p, c.ask)
			defer small.Close()
			for _, name := range l.names {
				one := listing{names: []string{name}}
				came, sent := one.read(t, rd), one.read(t, small)
				if bytes.Equal(came, sent) {
					t.Fatalf("%s was not converted", name)
				}
				if len(sent) > len(came) {
					t.Errorf("%s: %d bytes were sent of %d", name, len(sent), len(came))
				}
				tstest.Decodes(t, sent, name)
			}
		})
	}
}

// record keeps what p sends, unconverted, once there are so many seconds of it.
func record(t testing.TB, p *provider, seconds float64) (dir string) {
	t.Helper()
	r := newReel(t, p, nil)
	defer r.Close()
	rd := join(t, r, p)
	defer rd.Close()
	eventually(t, "the segments", 5*time.Second, func() bool { return length(playlist(t, rd)) > seconds })
	pin := r.Pin(channel, time.Now().Add(-time.Hour), time.Now().Add(time.Hour))
	defer pin.Release()
	dir = filepath.Join(t.TempDir(), "kept")
	if err := pin.Export(t.Context(), dir); err != nil {
		t.Fatal(err)
	}
	return dir
}

// shown lists when pictures are shown, in that order.
func shown(t testing.TB, b []byte) []int64 {
	var out []int64
	first := int64(ts.NoTime)
	for _, p := range tstest.Packets(t, b, "v") {
		pts := p.PTS
		if first == ts.NoTime {
			first = pts
		}
		if pts < first-1<<32 {
			pts += 1 << 33
		}
		out = append(out, pts)
	}
	for i := range out {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

func TestSmallCopyOfARecording(t *testing.T) {
	p := &provider{serve: whole(tstest.Make(t, tstest.Clip{Seconds: 9}))}
	dir := record(t, p, 6)
	bin, _ := counted(t, "")
	r := newReel(t, p, func(c *Config) { c.FFmpeg = bin })
	defer r.Close()
	used := r.Usage()
	kept, err := r.OpenKept(dir)
	if err != nil {
		t.Fatal(err)
	}
	kept.For(copies.Ask{Quality: "480"})
	l := playlist(t, kept)
	if got := tstest.Decoded(t, l.read(t, kept)); got != int(math.Round(length(l)*25)) {
		t.Errorf("%d pictures in %.2f s", got, length(l))
	}
	if kept.Path() != "converted" || kept.Quality().Video != "h264" {
		t.Errorf("path %q, quality %+v", kept.Path(), kept.Quality())
	}
	kept.Close()
	eventually(t, "the small copy to be deleted", 5*time.Second, func() bool {
		list, _ := filepath.Glob(filepath.Join(r.smallRoot(), "*"))
		return len(list) == 0 && r.Usage() == used
	})
}
