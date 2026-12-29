package media

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// What ffmpeg reads out of a stream is what was put into it: its readers of captions, of teletext and of subtitles that are pictures know nothing of ours.
func TestWhatIsSaidCanBeReadAlong(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not installed")
	}
	if testing.Short() {
		t.Skip("encodes video")
	}
	g, err := New("", t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	from := time.Date(2026, 12, 23, 1, 2, 4, 0, time.UTC)
	dir := t.TempDir()
	make := func(name, how string, fps int, interlaced bool) string {
		t.Helper()
		r, err := g.Live(t.Context(), LiveSpec{StreamID: 1001, Name: "Beacon One", W: 1280, H: 720, FPS: fps, GOP: 1, Codec: "h264", Audio: "aac", BFrames: 2, Kbps: 1500, Interlaced: interlaced, Said: how}, KindArchive, from, 14*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		b, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		at := filepath.Join(dir, name+".ts")
		if err := os.WriteFile(at, b, 0o644); err != nil {
			t.Fatal(err)
		}
		return at
	}
	run := func(args ...string) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		out, err := exec.CommandContext(ctx, "ffmpeg", append([]string{"-hide_banner", "-loglevel", "error", "-y"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %v: %s", args, err, out)
		}
		return string(out)
	}
	read := func(name string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	says := func(where, lang, text string) {
		t.Helper()
		one, two := SaidAt(lang, from.Add(5*time.Second))
		for _, line := range []string{one, two} {
			if !strings.Contains(text, line) {
				t.Errorf("%s: %q is not in\n%s", where, line, text)
			}
		}
	}

	for _, how := range []struct {
		name       string
		interlaced bool
	}{{SaidCaptions, false}, {SaidUnnamed, true}} {
		at := make(how.name, how.name, 30, how.interlaced)
		run("-f", "lavfi", "-i", "movie="+at+"[out0+subcc]", "-map", "0:s", filepath.Join(dir, how.name+".srt"))
		says(how.name, "eng", read(how.name+".srt"))
	}

	at := make(SaidBeside, SaidBeside, 25, false)
	for page, lang := range map[string]string{"150": "ger", "888": "eng"} {
		run("-txt_page", page, "-txt_format", "text", "-i", at, "-map", "0:s:1", filepath.Join(dir, page+".srt"))
		says("page "+page, lang, read(page+".srt"))
	}
	// The pictures alone, on black: letters where one stands, and nothing between two of them.
	for second, stands := range map[string]bool{"5": true, "7.6": false} {
		said := run("-i", at, "-filter_complex", "[0:v]drawbox=t=fill:color=black[b];[b][0:s:0]overlay,trim=start="+second+",crop=iw/2:ih/6:iw/4:ih*3/4,signalstats,metadata=print:file=-:key=lavfi.signalstats.YMAX[v]", "-map", "[v]", "-frames:v", "1", "-f", "null", "-")
		if _, light, ok := strings.Cut(said, "YMAX="); !ok || !strings.HasPrefix(light, "16\n") != stands {
			t.Errorf("a picture stands at %s s: %v, and there is %s", second, stands, said)
		}
	}
}
