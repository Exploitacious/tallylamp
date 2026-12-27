package film

import (
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// children lists the processes this test started that are still alive.
func children(t testing.TB) []string {
	t.Helper()
	var out []string
	list, err := os.ReadDir("/proc")
	if err != nil {
		t.Skip("no /proc")
	}
	for _, e := range list {
		b, err := os.ReadFile("/proc/" + e.Name() + "/stat")
		if err != nil {
			continue
		}
		_, rest, _ := strings.Cut(string(b), ") ")
		f := strings.Fields(rest)
		if len(f) > 1 && f[1] == strconv.Itoa(os.Getpid()) && f[0] != "Z" {
			out = append(out, string(b[:min(len(b), 40)]))
		}
	}
	return out
}

// likeness compares two films picture by picture and returns the worst PSNR in dB.
func likeness(t testing.TB, got, want string) float64 {
	t.Helper()
	size := "scale=192:108,format=yuv420p,settb=1/25,setpts=N"
	out := run(t, "ffmpeg", "-hide_banner", "-nostdin", "-v", "error", "-i", got, "-i", want,
		"-filter_complex", "[0:v]"+size+"[a];[1:v]"+size+"[b];[a][b]psnr=stats_file=-", "-fps_mode", "passthrough", "-enc_time_base", "1/25", "-an", "-f", "null", "-")
	low := math.Inf(1)
	for _, f := range strings.Fields(out) {
		if v, ok := strings.CutPrefix(f, "psnr_avg:"); ok && v != "inf" {
			x, err := strconv.ParseFloat(v, 64)
			if err != nil {
				t.Fatal(err)
			}
			low = min(low, x)
		}
	}
	return low
}

// A converted film has its whole list at once, every segment starts with a
// keyframe on the grid, work started anywhere joins the rest, and the pictures
// are the film's.
func TestConversion(t *testing.T) {
	for _, c := range []struct {
		name string
		ask  Ask
		secs int
		fps  float64
	}{
		{"old.avi", everything, 20, 25},
		{"hevc.mkv", Ask{Caps: Caps{MSE: true}}, 30, 24000.0 / 1001},
		{"tail.mp4", Ask{Caps: everything.Caps, Quality: "480", Away: true, AwayKbps: 100}, 40, 30000.0 / 1001},
	} {
		t.Run(c.name, func(t *testing.T) {
			r, _ := openFilm(t, c.name, c.name[len(c.name)-3:])
			p := play(t, r, c.ask)
			if !p.d.Convert || p.d.Path != "converted" {
				t.Fatalf("decision %+v", p.d)
			}
			init, segs, ended := segments(t, p, "v.m3u8")
			if want := (c.secs + 2) / 3; len(segs) != want || !ended {
				t.Fatalf("%d segments, want %d", len(segs), want)
			}
			// Near the end first, then the start, then the middle: three runs of ffmpeg.
			for _, k := range []int{len(segs) - 2, 0, len(segs) / 2} {
				get(t, p, segs[k].name)
			}
			b := slices.Clone(get(t, p, init))
			next := int64(-1)
			total := 0
			for i, s := range segs {
				seg := get(t, p, s.name)
				b = append(b, seg...)
				f := readBack(t, seg)[1]
				total += f.samples
				if f.samples == 0 {
					t.Errorf("%s is empty", s.name)
				}
				if next >= 0 && math.Abs(float64(f.base-next)) > 180 { // 2 ms
					t.Errorf("%s starts at %d, the one before ends at %d", s.name, f.base, next)
				}
				next = f.base + f.total
				if at := float64(f.first) / videoScale; at < float64(i*3)-0.002 || at > float64(i*3)+1.5/c.fps {
					t.Errorf("%s: the first picture is shown at %.3f", s.name, at)
				}
			}
			if want := len(decoded(t, film(t, c.name))); total != want {
				t.Errorf("%d pictures, want %d", total, want)
			}
			path := save(t, "all.mp4", b)
			if low := likeness(t, path, film(t, c.name)); low < 30 { // the frame before or after would make about 22
				t.Errorf("a picture is not the film's: %.1f dB", low)
			}
			if p.mixed {
				pk := packets(t, path, "a:0")
				for j := 1; j < len(pk); j++ {
					if gap := pk[j].at - pk[j-1].at - pk[j-1].dur; math.Abs(gap) > 0.0002 {
						t.Errorf("a gap of %.4f s in the sound at %.3f s", gap, pk[j].at)
					}
				}
				if end := pk[len(pk)-1].at; math.Abs(end-float64(c.secs)) > 0.2 {
					t.Errorf("the sound ends at %.2f s", end)
				}
			}
			r.Close()
			until(t, "ffmpeg is gone", func() bool { return len(children(t)) == 0 })
			if _, err := os.Stat(p.conv.dir); err == nil {
				t.Error("converted segments were left on disk")
			}
		})
	}
}

// An HDR film for a screen without HDR comes out as plain SDR.
func TestToneMap(t *testing.T) {
	r, _ := openFilm(t, "hdr.mkv", "mkv")
	if !r.Info().Quality.HDR {
		t.Fatalf("not seen as HDR: %+v", r.Info().Quality)
	}
	ask := everything
	ask.Caps.HDR = false
	p := play(t, r, ask)
	if !p.d.Convert || !p.d.SDR {
		t.Fatalf("decision %+v", p.d)
	}
	b := append(slices.Clone(get(t, p, "v.mp4")), get(t, p, "v-1.m4s")...)
	out := run(t, "ffprobe", "-v", "error", "-select_streams", "v", "-show_entries", "stream=codec_name,pix_fmt,color_transfer,color_primaries", "-of", "csv=p=0", save(t, "sdr.mp4", b))
	if strings.TrimSpace(out) != "h264,yuv420p,bt709,bt709" {
		t.Errorf("came out as %s", out)
	}
}

// ffmpeg that dies or hangs is noticed, and leaves nothing behind.
func TestConverterFailures(t *testing.T) {
	fake := func(t *testing.T, script string) string {
		path := t.TempDir() + "/ffmpeg"
		// The encoder test must pass; real work meets the script.
		if err := os.WriteFile(path, []byte("#!/bin/sh\ncase \"$*\" in *lavfi*) exit 0;; esac\n"+script), 0o700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	open := func(t *testing.T, script string) (*Reader, *Playback) {
		s := newStore(t, Options{Upstream: &provider{path: film(t, "hevc.mkv")}, FFmpeg: fake(t, script)})
		r, err := s.OpenAt(t.Context(), src, "mkv", 0, (&line{}).claim)
		if err != nil {
			t.Fatal(err)
		}
		return r, play(t, r, Ask{})
	}
	t.Run("dies", func(t *testing.T) {
		_, p := open(t, "echo \"cannot open $*\" >&2; exit 3\n")
		w := httptest.NewRecorder()
		p.Serve(w, httptest.NewRequest(http.MethodGet, "/v-0.m4s", nil), "v-0.m4s")
		if w.Code != http.StatusBadGateway || strings.Contains(w.Body.String(), "127.0.0.1") {
			t.Errorf("%d %s", w.Code, w.Body)
		}
		if p.conv.err == nil || strings.Contains(p.conv.err.Error(), "127.0.0.1") || !strings.Contains(p.conv.err.Error(), "the server's file") {
			t.Errorf("the reason: %v", p.conv.err)
		}
	})
	t.Run("the graphics card fails", func(t *testing.T) {
		card := t.TempDir() + "/card"
		if err := os.WriteFile(card, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		s := newStore(t, Options{Upstream: &provider{path: film(t, "hevc.mkv")}, Render: card,
			FFmpeg: fake(t, `case "$*" in *h264_vaapi*) echo "Failed to create processing pipeline" >&2; exit 1;; esac
exec ffmpeg "$@"
`)})
		if !s.GPU() {
			t.Fatal("the card was not found")
		}
		p, err := s.Play(t.Context(), src, "mkv", 0, Ask{}, (&line{}).claim)
		if err != nil {
			t.Fatal(err)
		}
		if p.Path() != "converted (GPU)" {
			t.Errorf("before: %s", p.Path())
		}
		if n := readBack(t, get(t, p, "v-0.m4s"))[1].samples; n < 70 {
			t.Errorf("%d pictures from the processor", n)
		}
		if p.Path() != "converted" || !s.GPU() {
			t.Errorf("after one failure: %s, card in use %v", p.Path(), s.GPU())
		}
		p.Close()
	})
	t.Run("hangs with a child", func(t *testing.T) {
		r, p := open(t, "sleep 600 & sleep 600\n")
		done := make(chan int, 1)
		go func() {
			w := httptest.NewRecorder()
			p.Serve(w, httptest.NewRequest(http.MethodGet, "/v-0.m4s", nil), "v-0.m4s")
			done <- w.Code
		}()
		until(t, "it runs", func() bool { return len(children(t)) > 0 })
		r.Close()
		select {
		case code := <-done:
			if code != http.StatusGone {
				t.Errorf("answered %d", code)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("the request outlived the playback")
		}
		until(t, "it is gone", func() bool { return len(children(t)) == 0 })
	})
}
