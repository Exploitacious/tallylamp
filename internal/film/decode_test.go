package film

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

var everything = Ask{Caps: Caps{MSE: true, HEVC: true, HEVC10: true, AV1: true, HDR: true, MaxHeight: 2160}}

func get(t testing.TB, p *Playback, name string) []byte {
	t.Helper()
	w := httptest.NewRecorder()
	p.Serve(w, httptest.NewRequest(http.MethodGet, "/m/x/"+name, nil), name)
	if w.Code != http.StatusOK {
		t.Fatalf("%s: %d %s", name, w.Code, w.Body.String())
	}
	return w.Body.Bytes()
}

func play(t testing.TB, r *Reader, ask Ask) *Playback {
	t.Helper()
	d := r.Decide(ask)
	p, err := r.Play(d)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

var extinf = regexp.MustCompile(`#EXTINF:([0-9.]+),\n(\S+)`)

type listed struct {
	name  string
	start float64
	dur   float64
}

func segments(t testing.TB, p *Playback, playlist string) (init string, segs []listed, ended bool) {
	t.Helper()
	b := string(get(t, p, playlist))
	if m := regexp.MustCompile(`URI="([^"]+)"`).FindStringSubmatch(b); m != nil {
		init = m[1]
	}
	at := 0.0
	for _, m := range extinf.FindAllStringSubmatch(b, -1) {
		d, _ := strconv.ParseFloat(m[1], 64)
		segs = append(segs, listed{m[2], at, d})
		at += d
	}
	return init, segs, strings.Contains(b, "#EXT-X-ENDLIST")
}

func whole(t testing.TB, p *Playback, playlist string) []byte {
	t.Helper()
	init, segs, ended := segments(t, p, playlist)
	if !ended {
		t.Fatalf("%s does not end", playlist)
	}
	b := slices.Clone(get(t, p, init))
	for _, s := range segs {
		b = append(b, get(t, p, s.name)...)
	}
	return b
}

func run(t testing.TB, name string, args ...string) string {
	t.Helper()
	var out, errs bytes.Buffer
	c := exec.Command(name, args...)
	c.Stdout, c.Stderr = &out, &errs
	if err := c.Run(); err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, errs.String())
	}
	if errs.Len() > 0 {
		t.Errorf("%s complained: %s", name, errs.String())
	}
	return out.String()
}

type shown struct {
	at  float64
	sum string
}

// pictures decodes a file and returns when each frame is shown and its checksum.
func decoded(t testing.TB, path string) []shown {
	t.Helper()
	return checksums(t, run(t, "ffmpeg", "-hide_banner", "-nostdin", "-v", "error", "-copyts", "-i", path, "-map", "0:v:0", "-fps_mode", "passthrough", "-enc_time_base", "1/90000", "-f", "framemd5", "-"))
}

// decodeAlone is decoded for a piece whose first frames may lean on what is not
// there, which ffmpeg complains about.
func decodeAlone(t testing.TB, path string) []shown {
	t.Helper()
	out, err := exec.Command("ffmpeg", "-hide_banner", "-nostdin", "-v", "quiet", "-i", path, "-map", "0:v:0", "-fps_mode", "passthrough", "-f", "framemd5", "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	return checksums(t, string(out))
}

func checksums(t testing.TB, out string) []shown {
	t.Helper()
	var list []shown
	scale := 0.0
	for _, l := range strings.Split(out, "\n") {
		if tb, ok := strings.CutPrefix(l, "#tb 0: "); ok {
			a, b, _ := fraction(tb, "/")
			scale = float64(a) / float64(b)
		}
		if l == "" || l[0] == '#' {
			continue
		}
		f := strings.Split(l, ",")
		pts, err := strconv.ParseInt(strings.TrimSpace(f[2]), 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		list = append(list, shown{float64(pts) * scale, strings.TrimSpace(f[5])})
	}
	return list
}

type packet struct {
	at, dur float64
	sum     string
}

func packets(t testing.TB, path, stream string) []packet {
	t.Helper()
	out := run(t, "ffprobe", "-v", "error", "-select_streams", stream, "-show_packets", "-show_data_hash", "md5", "-show_entries", "packet=pts_time,duration_time,data_hash", "-of", "csv=p=0", path)
	var list []packet
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		f := strings.Split(strings.TrimRight(l, ","), ",")
		var p packet
		p.at, _ = strconv.ParseFloat(f[0], 64)
		p.dur, _ = strconv.ParseFloat(f[1], 64)
		p.sum = f[len(f)-1]
		list = append(list, p)
	}
	if len(list) > 1 && list[0].dur == 0 { // ffprobe 7 doesn't say how long the first one is
		list[0].dur = list[1].dur
	}
	return list
}

func save(t testing.TB, name string, b []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// samePictures compares frames and the time between them. ffmpeg moves pictures
// with negative composition offsets as a whole; TestTimeline checks their place.
func samePictures(t testing.TB, got, want []shown, slack float64) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("%d frames, want %d", len(got), len(want))
	}
	for i := range min(len(got), len(want)) {
		off := (got[i].at - got[0].at) - (want[i].at - want[0].at)
		if got[i].sum != want[i].sum || off > slack || off < -slack {
			t.Logf("around it: %s", order(got, want, i))
			t.Fatalf("frame %d: got %v, want %v", i, got[i], want[i])
		}
	}
}

// order says which of the wanted frames were got around number i: "864 867 865 866" is another order, "864 867 868" is two too few.
func order(got, want []shown, i int) string {
	var b strings.Builder
	for k := max(i-4, 0); k < min(i+12, len(got)); k++ {
		n := slices.IndexFunc(want, func(w shown) bool { return w.sum == got[k].sum })
		fmt.Fprintf(&b, "%d (%.3f s) ", n, got[k].at)
	}
	return fmt.Sprintf("%sof %d, wanted %d", b.String(), len(got), len(want))
}

func sameSound(t testing.TB, got, want []packet, slack float64) {
	t.Helper()
	for len(want) > 0 && want[0].at+want[0].dur <= 0.0011 { // encoder delay before zero is not heard
		want = want[1:]
	}
	if len(got) != len(want) {
		t.Errorf("%d frames of sound, want %d", len(got), len(want))
	}
	for i := range min(len(got), len(want)) {
		if got[i].sum != want[i].sum || got[i].at-want[i].at > slack || want[i].at-got[i].at > slack {
			t.Fatalf("sound frame %d: got %v, want %v", i, got[i], want[i])
		}
		if i > 0 {
			if gap := got[i].at - got[i-1].at - got[i-1].dur; gap > 0.0001 || gap < -0.0001 {
				t.Fatalf("sound frame %d: %.6f s between it and the one before", i, gap)
			}
		}
	}
}

// Joined together, the segments decode to the very frames of the source, with
// the same times and the same sound.
func TestSegmentsAreTheFilm(t *testing.T) {
	for _, name := range []string{"plain.mkv", "open.mkv", "long.mkv", "front.mkv", "hevc.mkv", "tail.mp4", "fast.mp4", "hev1.mp4"} {
		t.Run(name, func(t *testing.T) {
			r, _ := openFilm(t, name, filepath.Ext(name)[1:])
			d := Decision{Mode: AsHLS, Caps: everything.Caps}
			p, err := r.Play(d)
			if err != nil {
				t.Fatal(err)
			}
			path := save(t, "all.mp4", whole(t, p, "v.m3u8"))
			samePictures(t, decoded(t, path), decoded(t, film(t, name)), 0.0011)
			if p.mixed {
				sameSound(t, packets(t, path, "a:0"), packets(t, film(t, name), "a:0"), 0.0016)
				return
			}
			for i, v := range p.sound {
				path := save(t, "sound.mp4", whole(t, p, fmt.Sprintf("a%d.m3u8", v.id)))
				sameSound(t, packets(t, path, "a:0"), packets(t, film(t, name), fmt.Sprintf("a:%d", i)), 0.0016)
			}
		})
	}
}
