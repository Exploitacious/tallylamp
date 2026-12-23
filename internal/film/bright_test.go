package film

import (
	"bytes"
	"encoding/binary"
	"math"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/media/mp4"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// loudest decodes a stretch of sound and names, for every channel, the tones in it.
func loudest(t *testing.T, path string, tones []int) (channels [][]int, peak float64) {
	t.Helper()
	n := 2
	if out, err := exec.Command("ffprobe", "-v", "error", "-select_streams", "a:0", "-show_entries", "stream=channels", "-of", "csv=p=0", path).Output(); err != nil {
		t.Fatal(err)
	} else if strings.HasPrefix(string(out), "6") {
		n = 6
	}
	b, err := exec.Command("ffmpeg", "-v", "error", "-ss", "3", "-i", path, "-map", "0:a:0", "-t", "1", "-f", "f32le", "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	s := make([]float64, len(b)/4)
	for i := range s {
		s[i] = float64(math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:])))
		peak = max(peak, math.Abs(s[i]))
	}
	for c := range n {
		var on []int
		for _, f := range tones {
			var re, im float64
			k := 0
			for i := c; i < len(s); i += n {
				a := 2 * math.Pi * float64(f) * float64(k) / 48000
				re, im, k = re+s[i]*math.Cos(a), im+s[i]*math.Sin(a), k+1
			}
			if 2*math.Hypot(re, im)/float64(k) > 0.05 {
				on = append(on, f)
			}
		}
		channels = append(channels, on)
	}
	return channels, peak
}

// A screen with more than two loudspeakers gets the 5.1 of a film with every channel where it
// was. One with two gets the voices from the middle on both sides, and nothing is cut off.
func TestConvertedSoundKeepsItsChannels(t *testing.T) {
	tones := []int{300, 500, 700, 60, 1100, 1300}
	r, _ := openFilm(t, "tones.mkv", "mkv")
	for _, c := range []struct {
		name string
		ask  func(*Ask)
		want [][]int
		says string
	}{
		{"six loudspeakers", func(a *Ask) { a.Caps.Channels = 6 }, [][]int{{300}, {500}, {700}, {60}, {1100}, {1300}}, `CHANNELS="6"`},
		{"six, but stereo is wanted", func(a *Ask) { a.Caps.Channels, a.Stereo = 6, true }, [][]int{{300, 700, 1100}, {500, 700, 1300}}, `CHANNELS="2"`},
		{"two", func(*Ask) {}, [][]int{{300, 700, 1100}, {500, 700, 1300}}, `CHANNELS="2"`},
	} {
		ask := everything
		c.ask(&ask)
		p, err := r.Play(r.Decide(ask))
		if err != nil {
			t.Fatal(err)
		}
		if list := string(get(t, p, "index.m3u8")); !strings.Contains(list, c.says) {
			t.Errorf("%s: the playlist says\n%s", c.name, list)
		}
		for _, v := range p.sound {
			path := save(t, "tones.mp4", whole(t, p, "a"+string(rune('0'+v.id))+".m3u8"))
			got, peak := loudest(t, path, tones)
			if !slices.EqualFunc(got, c.want, slices.Equal) {
				t.Errorf("%s, %s: the channels hold %v", c.name, v.codec, got)
			}
			if peak > 1 {
				t.Errorf("%s, %s: it is cut off at %.2f", c.name, v.codec, peak)
			}
		}
		p.Close()
	}
}

// HDR goes to a screen that shows it bit by bit, and the segments and the playlist say what it
// is. A screen without it gets a picture made for it.
func TestHDRIsSignalled(t *testing.T) {
	for _, name := range []string{"bright.mkv", "bright.mp4"} {
		r, _ := openFilm(t, name, name[7:])
		if q := r.Info().Quality; q.Range != model.RangeHDR10 || !q.HDR || q.Depth != 10 {
			t.Errorf("%s: read as %+v", name, q)
		}
		d := r.Decide(everything)
		d.Mode, d.Path = AsHLS, "repackaged"
		p, err := r.Play(d)
		if err != nil {
			t.Fatal(err)
		}
		if list := string(get(t, p, "index.m3u8")); !strings.Contains(list, "VIDEO-RANGE=PQ") || !strings.Contains(list, "hvc1.2.4.") {
			t.Errorf("%s: the playlist says\n%s", name, list)
		}
		init := get(t, p, "v.mp4")
		x, err := mp4.Parse(bytes.NewReader(init), int64(len(init)))
		if err != nil {
			t.Fatal(err)
		}
		v := x.Tracks[0]
		if v.Color != (mp4.Color{Primaries: 9, Transfer: 16, Matrix: 9}) {
			t.Errorf("%s: colors are %+v", name, v.Color)
		}
		if m := v.Light.Mastering; len(m) != 24 || binary.BigEndian.Uint16(m) != 13250 || binary.BigEndian.Uint32(m[16:]) != 10_000_000 {
			t.Errorf("%s: mastering is %v", name, m)
		}
		if l := v.Light.Level; len(l) != 4 || binary.BigEndian.Uint16(l) != 1009 || binary.BigEndian.Uint16(l[2:]) != 103 {
			t.Errorf("%s: light level is %v", name, l)
		}
		out, err := exec.Command("ffprobe", "-v", "error", "-select_streams", "v", "-show_entries", "stream=color_transfer:stream_side_data=side_data_type", "-of", "csv=p=0", save(t, "hdr.mp4", append(init, get(t, p, "v-0.m4s")...))).Output()
		if err != nil || !strings.Contains(string(out), "smpte2084") || !strings.Contains(string(out), "Mastering display") {
			t.Errorf("%s: ffprobe reads %q, %v", name, out, err)
		}
		p.Close()
		plain := everything
		plain.Caps.HDR = false
		if d := r.Decide(plain); !d.Convert || !d.SDR {
			t.Errorf("%s: without HDR it is %+v", name, d)
		}
		plain.Caps.MapsHDR = true
		if d := r.Decide(plain); d.Convert {
			t.Errorf("%s: a screen that fits it to itself gets %+v", name, d)
		}
	}
}
