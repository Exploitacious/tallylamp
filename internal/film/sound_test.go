package film

import (
	"encoding/binary"
	"fmt"
	"math"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/media/ff"
)

// samples decodes sound to mono 48 kHz.
func samples(t testing.TB, path, stream string) []float64 {
	t.Helper()
	n, err := exec.Command("ffprobe", "-v", "error", "-select_streams", strings.TrimPrefix(stream, "0:"), "-show_entries", "stream=channels", "-of", "csv=p=0", path).Output()
	if err != nil {
		t.Fatal(err)
	}
	from, err := strconv.Atoi(strings.TrimSpace(string(n)))
	if err != nil {
		t.Fatal(err)
	}
	b, err := exec.Command("ffmpeg", "-hide_banner", "-nostdin", "-v", "error", "-i", path, "-map", stream, "-af", ff.Resample(48000, from, 2, 0)+",aformat=channel_layouts=stereo,aformat=channel_layouts=mono", "-ar", "48000", "-f", "s16le", "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	out := make([]float64, len(b)/2)
	for i := range out {
		out[i] = float64(int16(binary.LittleEndian.Uint16(b[2*i:]))) / 32768
	}
	return out
}

// Sound converted one segment at a time joins without a seam: it differs from
// the source no more at the cuts than between them, and stays in step.
func TestConvertedSoundHasNoSeams(t *testing.T) {
	r, _ := openFilm(t, "ac3.mkv", "mkv")
	p := play(t, r, everything)
	if p.d.Path != "sound converted" || len(p.sound) != 2 || p.mixed {
		t.Fatalf("decision %+v with %d sound tracks", p.d, len(p.sound))
	}
	for i, v := range p.sound {
		list := fmt.Sprintf("a%d.m3u8", v.id)
		_, segs, _ := segments(t, p, list)
		for k := len(segs) - 1; k >= 0; k-- { // the order must not matter
			get(t, p, segs[k].name)
		}
		path := save(t, "sound.mp4", whole(t, p, list))
		pk := packets(t, path, "a:0")
		for j := 1; j < len(pk); j++ {
			if gap := pk[j].at - pk[j-1].at - pk[j-1].dur; math.Abs(gap) > 1e-4 {
				t.Fatalf("%s: a gap of %.5f s at %.3f s", v.codec, gap, pk[j].at)
			}
		}
		got, want := samples(t, path, "0:a:0"), samples(t, film(t, "ac3.mkv"), fmt.Sprintf("0:a:%d", i))
		if d := len(got) - len(want); d < -4096 || d > 4096 {
			t.Errorf("%s: %d samples, want %d", v.codec, len(got), len(want))
		}
		// The source starts a few milliseconds early, with its encoder's delay.
		lag, best := 0, math.Inf(1)
		for d := range 480 { // the test tones repeat only every 4800 samples
			sum := 0.0
			for x := range 4096 {
				e := got[240000+x] - want[240000+x+d]
				sum += e * e
			}
			if sum < best {
				lag, best = d, sum
			}
		}
		want = want[lag:]
		// How far apart are they in each stretch of 1024 samples?
		n := min(len(got), len(want))/1024 - 2
		off := make([]float64, n)
		for j := range off {
			for x := range 1024 {
				d := got[j*1024+x] - want[j*1024+x]
				off[j] += d * d
			}
			off[j] = math.Sqrt(off[j] / 1024)
		}
		usual := slices.Sorted(slices.Values(off))[n/2]
		for _, s := range segs[1:] {
			at := int(s.start * 48000 / 1024)
			for j := at - 2; j <= at+2 && j < n; j++ {
				if off[j] > usual*3+0.005 { // slipping by a single sample would make 0.02
					t.Errorf("%s: at the cut at %.2f s the error is %.5f, usually %.5f", v.codec, s.start, off[j], usual)
				}
			}
		}
		if usual > 0.02 {
			t.Errorf("%s: the sound is not the source's: median error %.5f", v.codec, usual)
		}
		t.Logf("%s: median error %.5f, %d samples early", v.codec, usual, lag)
	}
}
