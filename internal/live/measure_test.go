package live

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/media/ts/tstest"
)

// TestMeasure is the ruler behind docs/PERFORMANCE.md, "Channels": it plays channels the way a screen
// does, in real time, and prints what that took. It checks nothing, so it runs only when asked:
//
//	TALLYLAMP_MEASURE=5 go test -run TestMeasure -v -timeout 60m ./internal/live
//
// measures everything five times. TALLYLAMP_CLIPS names a directory where the clips are kept for the next
// time; TALLYLAMP_ONLY picks rows by a part of their name. The file also builds against the version
// before it, so both can be measured in turn on a machine that does something else as well.
func TestMeasure(t *testing.T) {
	runs, err := strconv.Atoi(cmp.Or(os.Getenv("TALLYLAMP_MEASURE"), "0"))
	if err != nil {
		t.Fatal(err)
	}
	if runs == 0 {
		t.Skip("set TALLYLAMP_MEASURE to a number of runs")
	}
	const long = 20
	grain := "noise=alls=6:allf=t"
	x264 := func(gop, kbps int, more ...string) []string {
		return append([]string{"-c:v", "libx264", "-preset", "veryfast", "-bf", "2", "-g", strconv.Itoa(gop), "-keyint_min", strconv.Itoa(gop),
			"-sc_threshold", "0", "-b:v", fmt.Sprintf("%dk", kbps), "-maxrate", fmt.Sprintf("%dk", kbps*5/4), "-bufsize", fmt.Sprintf("%dk", kbps)}, more...)
	}
	dolby := []string{"-c:a", "ac3", "-b:a", "384k"}
	clips := []struct {
		name string
		clip tstest.Clip
	}{
		{"720p59.94 H.264, AAC", tstest.Clip{Size: "1280x720", FPS: "60000/1001", Filter: grain, Video: x264(60, 5000)}},
		{"1080i59.94 H.264, AC-3 5.1", tstest.Clip{Size: "1920x1080", FPS: "60000/1001", Filter: grain + ",interlace=lowpass=off",
			Video: x264(30, 9000, "-flags", "+ilme+ildct", "-x264-params", "tff=1"), Tones: true, Audio: dolby}},
		{"1080p50 HEVC, AC-3 5.1", tstest.Clip{Size: "1920x1080", FPS: "50", Filter: grain, Tones: true, Audio: dolby,
			Video: []string{"-c:v", "libx265", "-preset", "ultrafast", "-b:v", "6000k", "-x265-params", "keyint=50:min-keyint=50:scenecut=0:bframes=2:log-level=error"}}},
		{"720p50 H.264, MP2", tstest.Clip{Size: "1280x720", FPS: "50", Filter: grain, Video: x264(50, 5000), Audio: []string{"-c:a", "mp2"}}},
	}
	tv := copies.Screen{HEVC: true, HEVC10: true, AC3: true, EAC3: true, HDR: true, Channels: 8, MaxHeight: 2160, Tallest: 2160}
	for _, word := range []string{"TS", "Interlaced", "AVC10", "MP2"} {
		if f := reflect.ValueOf(&tv).Elem().FieldByName(word); f.IsValid() {
			f.SetBool(true)
		}
	}
	if f := reflect.ValueOf(&tv).Elem().FieldByName("Codecs"); f.IsValid() {
		f.Set(reflect.ValueOf([]string{"mpeg2"}))
	}
	screens := []struct {
		name string
		ask  copies.Ask
	}{{"browser", laptop}, {"TV", copies.Ask{Quality: "auto", Caps: tv}}}
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Fatal(err)
	}
	only := os.Getenv("TALLYLAMP_ONLY")
	for _, c := range clips {
		if !strings.Contains(c.name, strings.Split(only, "/")[0]) {
			continue
		}
		b := kept(t, c.name, func() []byte { c.clip.Seconds = long; return tstest.Make(t, c.clip) })
		for _, screen := range screens {
			if _, want, ok := strings.Cut(only, "/"); ok && want != screen.name {
				continue
			}
			var all []outcome
			for range runs {
				all = append(all, watch(t, stream{b: b, seconds: long, burst: 15}, ffmpeg, screen.ask))
			}
			var first, cpu, low, still []float64
			for _, o := range all {
				first, cpu, low, still = append(first, o.first.Seconds()*1000), append(cpu, o.cpu*100), append(low, o.low), append(still, o.still.Seconds())
			}
			fmt.Printf("%-28s %-8s first segment %s ms, processor %s %%, least in hand %s s, stood still %s s, path %q\n",
				c.name, screen.name, spread(first, 0), spread(cpu, 0), spread(low, 1), spread(still, 1), all[0].path)
		}
		if _, want, _ := strings.Cut(only, "/"); want != "" && want != "joining" {
			continue
		}
		var came, back []float64
		for range runs {
			a, b := arrive(t, stream{b: b, seconds: long, burst: 15}, ffmpeg, screens[1].ask, screens[0].ask)
			came, back = append(came, a.Seconds()*1000), append(back, b.Seconds()*1000)
		}
		fmt.Printf("%-28s a browser joins the TV: first segment %s ms; it goes back: %s ms\n", c.name, spread(came, 0), spread(back, 0))
	}
}

// arrive is a second screen that comes to a channel somebody has been watching for a while, and then goes back
// to where nobody has asked for what it needs.
func arrive(t *testing.T, s stream, ffmpeg string, one, two copies.Ask) (came, back time.Duration) {
	t.Helper()
	p := &provider{serve: steady(s)}
	r := newReel(t, p, func(c *Config) { c.FFmpeg, c.GPU = ffmpeg, os.Getenv("TALLYLAMP_GPU") })
	defer r.Close()
	first := openFor(t, r, p, one)
	defer first.Close()
	playlist(t, first)
	time.Sleep(20 * time.Second)
	fetch := func(rd *Reader, name string) {
		f, err := rd.Segment(t.Context(), name)
		for errors.Is(err, context.DeadlineExceeded) {
			f, err = rd.Segment(t.Context(), name)
		}
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := io.Copy(io.Discard, f); err != nil {
			t.Fatal(err)
		}
	}
	at := time.Now()
	rd := openFor(t, r, p, two)
	defer rd.Close()
	l := playlist(t, rd)
	i, left := len(l.names)-1, -l.start
	for ; i > 0 && left > l.durs[i]; i-- {
		left -= l.durs[i]
	}
	fetch(rd, l.names[i])
	came = time.Since(at)
	at = time.Now()
	fetch(rd, l.names[i/2])
	return came, time.Since(at)
}

// spread is the best, the middle and the worst of some runs.
func spread(x []float64, digits int) string {
	slices.Sort(x)
	return fmt.Sprintf("%.*f / %.*f / %.*f", digits, x[0], digits, x[len(x)/2], digits, x[len(x)-1])
}

func kept(t *testing.T, name string, make func() []byte) []byte {
	dir := os.Getenv("TALLYLAMP_CLIPS")
	if dir == "" {
		return make()
	}
	path := filepath.Join(dir, strings.NewReplacer(" ", "-", ",", "", "/", "").Replace(name)+".ts")
	if b, err := os.ReadFile(path); err == nil {
		return b
	}
	b := make()
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return b
}

// outcome is how one screen fared.
type outcome struct {
	first time.Duration // from the press, which is the provider's first byte, to the first segment in hand
	cpu   float64       // processor time in units of the time that went by
	low   float64       // the least it had left to play once it had begun, seconds
	still time.Duration // how long it stood still in all
	path  string
}

// watch is a player: it takes the playlist and one segment after another, and plays from the first on.
func watch(t *testing.T, s stream, ffmpeg string, ask copies.Ask) (o outcome) {
	t.Helper()
	const watched = 40 * time.Second
	p := &provider{serve: steady(s)}
	r := newReel(t, p, func(c *Config) { c.FFmpeg, c.GPU = ffmpeg, os.Getenv("TALLYLAMP_GPU") })
	was, began := used(t), time.Now()
	rd := openFor(t, r, p, ask)
	have, played, last := 0.0, 0.0, time.Time{}
	play := func() { // up to now
		now := time.Now()
		d := now.Sub(last).Seconds()
		if left := have - played; d > left {
			o.still += time.Duration((d - left) * float64(time.Second))
			t.Logf("stood still for %.1f s until %.1f s after the press", d-left, now.Sub(began).Seconds())
			d = left
		}
		played, last = played+d, now
		o.low = min(o.low, have-played)
	}
	o.low = 1e9
	next := int64(-1)
	got := map[string]bool{}
	for time.Since(began) < watched {
		var b bytes.Buffer
		if err := rd.PlaylistFor(t.Context(), &b, next, false); err != nil {
			t.Fatal(err)
		}
		l := parse(t, b.String())
		for i, name := range l.names {
			if got[name] {
				continue
			}
			f, err := rd.Segment(t.Context(), name)
			for errors.Is(err, context.DeadlineExceeded) {
				f, err = rd.Segment(t.Context(), name)
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err := io.Copy(io.Discard, f); err != nil {
				t.Fatal(err)
			}
			f.Close()
			if got[name] = true; last.IsZero() {
				o.first, last = time.Since(began), time.Now()
			} else {
				play()
			}
			have += l.durs[i]
		}
		next = int64(l.seq + len(l.names))
	}
	play()
	o.path = rd.Path()
	rd.Close()
	r.Close()
	o.cpu = (used(t) - was) / time.Since(began).Seconds()
	return o
}

// used is the processor time of this process and of every program it has waited for.
func used(t *testing.T) (sec float64) {
	for _, who := range []int{syscall.RUSAGE_SELF, syscall.RUSAGE_CHILDREN} {
		var u syscall.Rusage
		if err := syscall.Getrusage(who, &u); err != nil {
			t.Fatal(err)
		}
		sec += time.Duration(u.Utime.Nano() + u.Stime.Nano()).Seconds()
	}
	return sec
}
