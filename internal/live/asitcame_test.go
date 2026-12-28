package live

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/media/ts"
	"github.com/Exploitacious/tallylamp/internal/media/ts/tstest"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// PIDs of a crowded channel. ffmpeg numbers from 0x100: the picture, then the sound tracks.
const (
	pidPicture, pidStereo, pidDolby, pidDescribed, pidSpanish = 0x100, 0x101, 0x102, 0x103, 0x104
	pidSubtitles, pidTeletext, pidMystery                     = 0x140, 0x141, 0x142
)

// once is a provider that sends b and then nothing more. The clock of the reel stands still from then on, so
// that it does not take the silence for trouble while a test looks at what came.
func once(t testing.TB, b []byte, change func(*Config)) (*Reel, *provider) {
	t.Helper()
	var sent atomic.Int64
	p := &provider{serve: func(ctx context.Context, _ int, w io.Writer) error {
		if _, err := w.Write(b); err != nil {
			return err
		}
		sent.Store(time.Now().Add(3 * time.Second).UnixNano())
		<-ctx.Done()
		return ctx.Err()
	}}
	return newReel(t, p, func(c *Config) {
		c.FFmpeg, _ = exec.LookPath("ffmpeg")
		c.finish = time.Minute
		c.now = func() time.Time {
			if at := sent.Load(); at != 0 && time.Now().UnixNano() > at {
				return time.Unix(0, at)
			}
			return time.Now()
		}
		if change != nil {
			change(c)
		}
	}), p
}

// crowded is a channel with everything a provider may send: four sound tracks, one of them in 5.1, subtitles as
// pictures, teletext, captions that are announced, and something nobody knows. The table takes two packets.
func crowded(t testing.TB, sec float64, video ...string) []byte {
	t.Helper()
	tstest.Need(t)
	if video == nil {
		video = []string{"-c:v", "libx264", "-preset", "ultrafast", "-g", "13", "-keyint_min", "13", "-bf", "2", "-sc_threshold", "0"} // one in the first piece and in every other
	}
	dur := fmt.Sprint(sec)
	args := []string{"-v", "error", "-nostdin", "-f", "lavfi", "-i", "testsrc2=s=720x576:r=25:d=" + dur}
	for _, f := range []string{"0.2*sin(2*PI*300*t)|0.2*sin(2*PI*500*t)|0.2*sin(2*PI*700*t)|0|0|0:c=5.1(side)", "0.2*sin(2*PI*900*t)", "0.2*sin(2*PI*1500*t)", "0.2*sin(2*PI*2100*t)"} {
		args = append(args, "-f", "lavfi", "-i", "aevalsrc=exprs="+f+":s=48000:d="+dur)
	}
	args = append(args, "-map", "0:v", "-map", "2:a", "-map", "1:a", "-map", "3:a", "-map", "4:a", "-vf", "format=yuv420p")
	args = append(args, video...)
	args = append(args, "-c:a", "aac", "-c:a:1", "ac3", "-b:a:1", "384k", "-c:a:3", "mp2", "-ac:a:0", "2", "-ac:a:2", "2", "-ac:a:3", "2",
		"-metadata:s:a:0", "language=eng", "-metadata:s:a:1", "language=eng", "-metadata:s:a:2", "language=eng", "-metadata:s:a:3", "language=spa",
		"-disposition:a:2", "visual_impaired", "-f", "mpegts", "pipe:1")
	b := tstest.Run(t, nil, args...)
	from := tstest.Packets(t, b, "v")[0].PTS
	n := int(sec) * 5
	return tstest.Add(t, b, []tstest.Added{
		{PID: pidSubtitles, Type: 6, Units: tstest.Subtitles(from+second/3, second/5, n),
			Desc: []byte{0x52, 1, 9, 0x59, 16, 'e', 'n', 'g', 0x10, 0, 1, 0, 1, 's', 'p', 'a', 0x20, 0, 2, 0, 2}},
		{PID: pidTeletext, Type: 6, Units: tstest.Pages(from+second/7, second/5, n),
			Desc: []byte{0x56, 15, 'e', 'n', 'g', 1 << 3, 0, 'e', 'n', 'g', 2 << 3, 0x88, 'd', 'e', 'u', 5<<3 | 1, 0x50}},
		{PID: pidMystery, Type: 0x86, Desc: []byte{0x8a, 1, 1}}, // cues for commercials, which are not carried
	}, map[uint16][]byte{pidDolby: {0x6a, 2, 0x80, 0x44}, pidPicture: {0x86, 13, 0xc2, 'e', 'n', 'g', 0xc1, 0x3f, 0xff, 's', 'p', 'a', 0x7f, 0xff, 0xff, 0x09, 4, 0, 0, 0xe1, 0}})
}

// units of one PID, as their bytes.
func unitsOf(b []byte, pid uint16) (out []string) {
	d := ts.NewDemuxer(&reading{fn: func(p *ts.Program, u *ts.Unit) {
		if ts.Packet(u.Raw).PID() == pid && u.Kind != ts.Clock {
			out = append(out, fmt.Sprint(u.PTS, " ", string(ts.Data(nil, u.Raw))))
		}
	}})
	d.Surround = true
	d.Write(b)
	d.Flush()
	return out
}

// A screen that takes the transport stream gets the very files, with every track and what is said about it.
// One that does not gets the picture and the main sound, from the same files.
func TestAsItCame(t *testing.T) {
	t.Parallel()
	b := crowded(t, 14)
	bin, pids := counted(t, "")
	r, p := once(t, b, func(c *Config) { c.FFmpeg = bin })
	defer r.Close()
	tv := openFor(t, r, p, television)
	defer tv.Close()
	eventually(t, "the segments", 20*time.Second, func() bool { return length(playlist(t, tv)) > 9 })
	l := playlist(t, tv)
	var disk, got []byte
	for _, name := range l.names {
		f, err := tv.Segment(t.Context(), name)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := f.(*openSegment); !ok {
			t.Errorf("%s is not the file on the disk", name)
		}
		one, err := io.ReadAll(f)
		if err != nil {
			t.Fatal(err)
		}
		f.Close()
		got = append(got, one...)
	}
	if n := len(pids()); n != 0 || tv.Path() != "as is" || (tv.Gets() != Gets{}) {
		t.Errorf("ffmpeg ran %d times, path %q, gets %+v", n, tv.Path(), tv.Gets())
	}
	for _, s := range tv.sh.segs {
		one, err := os.ReadFile(s.path())
		if err != nil {
			t.Fatal(err)
		}
		disk = append(disk, one...)
	}
	if !bytes.HasPrefix(disk, got) {
		t.Error("what was sent is not what lies on the disk")
	}

	// Nothing of any track is missing, doubled or out of order.
	for _, pid := range []uint16{pidPicture, pidStereo, pidDolby, pidDescribed, pidSpanish, pidSubtitles, pidTeletext} {
		was, is := unitsOf(b, pid), unitsOf(got, pid)
		if pid != pidPicture && len(is) > 0 { // what was due before the first picture is left out
			was = was[slices.Index(was, is[0]):]
		}
		if len(is) < 5*9 || len(is) > len(was) || !slices.Equal(is, was[:len(is)]) {
			t.Errorf("stream %#x: %d units of %d, or not the same", pid, len(is), len(was))
		}
	}
	if len(unitsOf(got, pidMystery)) > 0 {
		t.Error("what nobody knows is in it")
	}

	// ffprobe reads the same out of our tables as out of the sender's.
	about := func(b []byte) (out []string) {
		for _, s := range tstest.Streams(t, b) {
			tags, _ := s["tags"].(map[string]any)
			lang, _ := tags["language"].(string)
			see := s["disposition"].(map[string]any)["visual_impaired"]
			out = append(out, fmt.Sprint(s["id"], " ", s["codec_name"], " ", lang, " ", see))
		}
		slices.Sort(out)
		return out
	}
	want := slices.DeleteFunc(about(b), func(s string) bool { return strings.HasPrefix(s, "0x142") })
	if is := about(got); len(is) != 7 || !slices.Equal(is, want) {
		t.Errorf("our tables say\n%s\nand the sender's\n%s", strings.Join(is, "\n"), strings.Join(want, "\n"))
	}

	tracks := []model.Track{
		{ID: pidDolby, Kind: "audio", Codec: ts.AC3, Lang: "eng", Channels: 6, Default: true},
		{ID: pidStereo, Kind: "audio", Codec: ts.AAC, Lang: "eng", Channels: 2},
		{ID: pidDescribed, Kind: "audio", Codec: ts.AAC, Lang: "eng", Role: ts.Described, Channels: 2},
		{ID: pidSpanish, Kind: "audio", Codec: ts.MP2, Lang: "spa", Channels: 2},
		{ID: pidPicture, Kind: "text", Codec: ts.CEA708, Lang: "eng", Page: 1},
		{ID: pidPicture, Kind: "text", Codec: ts.CEA608, Lang: "spa", Page: 3},
		{ID: pidSubtitles, Kind: "image", Codec: ts.DVBSub, Lang: "eng"},
		{ID: pidSubtitles, Kind: "image", Codec: ts.DVBSub, Lang: "spa", Role: ts.ForHearing},
		{ID: pidTeletext, Kind: "text", Codec: ts.Teletext, Lang: "eng", Page: 888},
		{ID: pidTeletext, Kind: "text", Codec: ts.Teletext, Lang: "deu", Role: ts.ForHearing, Page: 150},
	}
	if is := tv.Tracks(); !slices.Equal(is, tracks) {
		t.Errorf("tracks\n%+v, want\n%+v", is, tracks)
	}

	// A browser on the same files: the picture untouched, and the sound that was always taken for it.
	for name, tc := range map[string]struct {
		ask      copies.Ask
		codec    string
		channels float64
	}{"that plays Dolby": {edge, "ac3", 6}, "that needs stereo": {laptop, "aac", 2}} {
		rd := openFor(t, r, p, tc.ask)
		out := l.read(t, rd)
		list := tstest.Streams(t, out)
		if len(list) != 2 || list[1]["codec_name"] != tc.codec || list[1]["channels"] != tc.channels {
			t.Errorf("a browser %s gets %v", name, about(out))
		}
		sameFrames(t, name, hashes(t, out, "v"), hashes(t, got, "v"))
		if loud := channelsOf(t, out, "mpegts")[0]; tone(loud, 300) < 0.08 || tone(loud, 900) > 0.01 {
			t.Errorf("a browser %s hears another track", name)
		}
		tstest.Decodes(t, out, "a browser "+name)
		if !slices.Equal(rd.Tracks(), tracks) {
			t.Errorf("a browser %s is told of %+v", name, rd.Tracks())
		}
		rd.Close()
	}
}

// What a screen that takes the stream lacks is made for it, and everything else comes along all the same.
func TestWhatATelevisionLacks(t *testing.T) {
	t.Parallel()
	b := crowded(t, 10, "-c:v", "mpeg2video", "-g", "12", "-bf", "2", "-b:v", "2M", "-flags", "+ilme+ildct")
	r, p := once(t, b, nil)
	defer r.Close()
	all := openFor(t, r, p, television)
	defer all.Close()
	eventually(t, "the segments", 20*time.Second, func() bool { return length(playlist(t, all)) > 7 })
	l := playlist(t, all)
	whole := l.read(t, all)
	if all.Path() != "as is" || all.Rate() != 50 {
		t.Errorf("path %q, %v pictures a second", all.Path(), all.Rate())
	}
	for name, tc := range map[string]struct {
		lack  func(*copies.Screen)
		codec string
		sound string
		path  string
	}{
		"MPEG-2":     {func(c *copies.Screen) { c.Codecs = nil }, "h264", "ac3", "converted"},
		"interlaced": {func(c *copies.Screen) { c.Interlaced = false }, "h264", "ac3", "converted"},
		"Dolby":      {func(c *copies.Screen) { c.AC3 = false }, "mpeg2video", "aac", "sound converted"},
	} {
		ask := television
		tc.lack(&ask.Caps)
		rd := openFor(t, r, p, ask)
		out := l.read(t, rd)
		list := tstest.Streams(t, out)
		if len(list) != 7 || list[0]["codec_name"] != tc.codec || list[1]["codec_name"] != tc.sound || rd.Path() != tc.path || rd.Rate() != 50 {
			t.Errorf("without %s: %d streams, %v and %v, path %q, %v pictures a second", name, len(list), list[0]["codec_name"], list[1]["codec_name"], rd.Path(), rd.Rate())
		}
		for _, pid := range []uint16{pidStereo, pidDescribed, pidSpanish, pidSubtitles, pidTeletext} {
			if !slices.Equal(unitsOf(out, pid), unitsOf(whole, pid)) {
				t.Errorf("without %s: stream %#x has changed", name, pid)
			}
		}
		tstest.Decodes(t, out, "without "+name)
		rd.Close()
	}
	// A player that cannot choose within the stream asks for one of them, and gets the others when it asks again.
	for only, codec := range map[int]string{pidSpanish: "mp2", pidDolby: "ac3", 0x1abc: "ac3"} {
		for name, rd := range map[string]*Reader{"as it came": all, "converted": func() *Reader {
			ask := television
			ask.Caps.Codecs = nil
			return openFor(t, r, p, ask)
		}()} {
			var b bytes.Buffer
			if err := rd.PlaylistWith(t.Context(), &b, only, -1, false); err != nil {
				t.Fatal(err)
			}
			one := parse(t, b.String())
			if len(one.names) != len(l.names) || one.names[0] != fmt.Sprintf("%d-%d.ts", l.seq, only) {
				t.Fatalf("%s, sound %#x:\n%s", name, only, one.text)
			}
			out := one.read(t, rd)
			list := tstest.Streams(t, out)
			if len(list) != 4 || list[1]["codec_name"] != codec || list[2]["codec_type"] != "subtitle" || list[3]["codec_type"] != "subtitle" {
				t.Errorf("%s, sound %#x: %d streams, the second %v", name, only, len(list), list[1]["codec_name"])
			}
			if only == pidSpanish && !slices.Equal(unitsOf(out, pidSpanish), unitsOf(whole, pidSpanish)) {
				t.Errorf("%s: the sound has changed", name)
			}
			tstest.Decodes(t, out, name)
			if rd != all {
				rd.Close()
			}
		}
	}

	// A smaller picture is asked for to save room, so there is one sound track.
	ask := television
	ask.Quality = "480"
	rd := openFor(t, r, p, ask)
	defer rd.Close()
	if list := tstest.Streams(t, l.read(t, rd)); len(list) != 2 || list[0]["height"] != 480.0 || rd.Rate() != 25 {
		t.Errorf("480: %d streams, %v lines, %v pictures a second", len(list), list[0]["height"], rd.Rate())
	}
}

// fieldsOf are the moments at which the pictures of a stream are due, each field being one, in the time of the file.
func fieldsOf(t testing.TB, b []byte, step float64) (out []float64) {
	for _, at := range shown(t, b) {
		out = append(out, float64(at))
		if step > 0 {
			out = append(out, float64(at)+step)
		}
	}
	return out
}

// likeness is how close each picture of a stream is to one that was made in one go, as ffmpeg's PSNR; b and all have
// to begin with the same picture.
func likeness(t testing.TB, b, all []byte) (out []float64) {
	t.Helper()
	dir, err := os.MkdirTemp("", "likeness") // the name of a test may hold what a filter takes for its own
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	for name, data := range map[string][]byte{"a.ts": b, "b.ts": all} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	graph := "[0:v]setpts=N,settb=1/50[a];[1:v]setpts=N,settb=1/50[b];[a][b]psnr=stats_file=" + filepath.Join(dir, "stats") + ":shortest=1"
	tstest.Run(t, nil, "-v", "error", "-i", filepath.Join(dir, "a.ts"), "-i", filepath.Join(dir, "b.ts"), "-lavfi", graph, "-f", "null", "-")
	stats, err := os.ReadFile(filepath.Join(dir, "stats"))
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(stats)) {
		_, rest, _ := strings.Cut(line, "psnr_avg:")
		v, _, _ := strings.Cut(rest, " ")
		if v == "inf" {
			v = "100"
		}
		f, err := strconv.ParseFloat(v, 64)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, f)
	}
	return out
}

// T6 for what is made per segment: the pictures of all segments together are those of the channel, each once and at
// its time, whatever the source is like; fields become pictures at their own rate; and at a join it looks as if all of
// it had been made in one go. Segments are made in any order, as when somebody jumps about.
func TestPicturesMeet(t *testing.T) {
	x264 := func(more ...string) []string {
		return append([]string{"-c:v", "libx264", "-preset", "veryfast", "-bf", "2", "-g", "25", "-keyint_min", "25", "-sc_threshold", "0", "-b:v", "4M"}, more...)
	}
	fields := []string{"-flags", "+ilme+ildct", "-x264-params", "tff=1"}
	mpeg2 := func(more ...string) []string {
		return append([]string{"-c:v", "mpeg2video", "-g", "12", "-bf", "2", "-b:v", "6M", "-maxrate", "8M", "-bufsize", "2M"}, more...)
	}
	for name, tc := range map[string]struct {
		clip  tstest.Clip
		field float64 // ticks from one field of a picture to the other, 0 for whole pictures
		leans bool
		deep  bool
	}{
		"1080i50":                {clip: tstest.Clip{Size: "1920x1080", FPS: "50", Filter: "interlace=lowpass=off", Video: x264(fields...)}, field: 1800},
		"1080i59.94":             {clip: tstest.Clip{Size: "1920x1080", FPS: "60000/1001", Filter: "interlace=lowpass=off", Video: x264(fields...)}, field: 1501.5},
		"576i, open groups":      {clip: tstest.Clip{Size: "720x576", FPS: "50", Filter: "interlace=lowpass=off", Video: x264("-flags", "+ilme+ildct", "-x264-params", "tff=1:open-gop=1")}, field: 1800},
		"576i in MPEG-2":         {clip: tstest.Clip{Size: "720x576", FPS: "50", Filter: "interlace=lowpass=off", Video: mpeg2("-flags", "+ilme+ildct")}, field: 1800},
		"480i in MPEG-2, wrap":   {clip: tstest.Clip{Size: "720x480", FPS: "60000/1001", Filter: "interlace=lowpass=off", Video: mpeg2("-flags", "+ilme+ildct"), Offset: 95438}, field: 1501.5},
		"MPEG-2 in whole frames": {clip: tstest.Clip{Size: "720x480", FPS: "30000/1001", Video: mpeg2()}},
		"open groups":            {clip: tstest.Clip{Size: "640x360", FPS: "50", Video: x264("-preset", "medium", "-bf", "3", "-x264-params", "open-gop=1:b-pyramid=normal")}, leans: true},
		"10 bits":                {clip: tstest.Clip{Size: "640x360", FPS: "50", Filter: "format=yuv420p10le", Video: x264("-profile:v", "high10")}, deep: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tc.clip.Seconds = 11
			b := tstest.Make(t, tc.clip)
			r, p := once(t, b, nil)
			defer r.Close()
			tv := openFor(t, r, p, television)
			defer tv.Close()
			eventually(t, "the segments", 60*time.Second, func() bool { return length(playlist(t, tv)) > 7.5 })
			l := playlist(t, tv)
			whole := l.read(t, tv)
			sameFrames(t, "as it came", hashes(t, whole, "v"), hashes(t, b, "v")[:len(hashes(t, whole, "v"))])
			r.mu.Lock()
			in := *tv.sh.segs[len(tv.sh.segs)-1].in
			r.mu.Unlock()
			if in.Interlaced != (tc.field > 0) || !in.Interlaced && in.Leans != tc.leans || (in.Depth == 10) != tc.deep || in.Video != map[bool]string{true: "mpeg2", false: "h264"}[strings.Contains(name, "MPEG-2")] {
				t.Errorf("a segment is said to hold %+v", in)
			}

			rd := openFor(t, r, p, laptop)
			defer rd.Close()
			parts := make([][]byte, len(l.names))
			for i := range l.names { // the last first, then the middle, and so on
				at := (len(l.names) - 1 + i*(len(l.names)/2+1)) % len(l.names)
				for parts[at] != nil {
					at = (at + 1) % len(l.names)
				}
				parts[at] = listing{names: l.names[at : at+1]}.read(t, rd)
				tstest.Decodes(t, parts[at], l.names[at])
			}
			out := bytes.Join(parts, nil)
			first := 0
			for _, name := range l.names { // until the first of them leans, they go out as the files they are
				if first++; !bytes.Equal(parts[first-1], (listing{names: []string{name}}).read(t, tv)) {
					first--
					break
				}
			}
			if first > 0 && !tc.leans {
				t.Errorf("%d segments go out as they are", first)
			}
			tstest.Decodes(t, bytes.Join(parts[first:], nil), "all of it")

			want, got := fieldsOf(t, whole, tc.field), fieldsOf(t, out, 0)
			if len(got) != len(want) {
				for i := range got {
					if math.Abs(got[i]-want[i]) > 1 {
						t.Fatalf("%d pictures are shown, not %d, and %d is the first that is missing: %.1f and not %.1f", len(got), len(want), i, got[i], want[i])
					}
				}
				t.Fatalf("%d pictures are shown, not %d", len(got), len(want))
			}
			for i := range got {
				if math.Abs(got[i]-want[i]) > 1 {
					t.Fatalf("picture %d of %d is due %.1f ticks after where it should be", i, len(got), got[i]-want[i])
				}
			}
			v := tstest.Probe(t, out, "v")
			if v["codec_name"] != "h264" || v["pix_fmt"] != "yuv420p" || v["field_order"] != "progressive" {
				t.Errorf("a browser gets %v %v %v", v["codec_name"], v["pix_fmt"], v["field_order"])
			}
			if rate := rd.Rate(); math.Abs(rate-second/(want[1]-want[0])) > 0.05 {
				t.Errorf("said to be %v pictures a second", rate)
			}

			// The same in one go, without the loss of a second encoder.
			deint := "null"
			if tc.field > 0 {
				deint = weave
			}
			once := tstest.Run(t, whole, "-v", "error", "-f", "mpegts", "-i", "pipe:0", "-map", "0:v:0", "-vf", deint+",format=yuv420p", "-fps_mode", "passthrough",
				"-c:v", "libx264", "-preset", "ultrafast", "-qp", "1", "-f", "mpegts", "pipe:1")
			like := likeness(t, out, once)
			if len(like) != len(want) {
				t.Fatalf("%d pictures compared of %d", len(like), len(want))
			}
			all := slices.Clone(like)
			slices.Sort(all)
			usual := all[len(all)/2]
			for i, one := range like {
				if one < usual-9 {
					t.Errorf("picture %d looks unlike itself: %.1f dB, usually %.1f", i, one, usual)
				}
			}
			t.Logf("likeness %.1f dB at worst, %.1f usually", all[0], usual)
		})
	}
}

// A channel that turns into something else under way: every screen gets what it can show, before the change and
// after it, under one playlist with a break where a decoder begins anew.
func TestAnotherFormatUnderWay(t *testing.T) {
	t.Parallel()
	dolby := []string{"-c:a", "eac3", "-b:a", "192k"}
	x264 := []string{"-c:v", "libx264", "-preset", "ultrafast", "-g", "25"}
	var b []byte
	for i, c := range []tstest.Clip{
		{Size: "1280x720", FPS: "25", Video: []string{"-c:v", "libx265", "-preset", "ultrafast", "-x265-params", "keyint=25:min-keyint=25:scenecut=0:log-level=error"}},
		{Size: "720x576", FPS: "50", Filter: "interlace=lowpass=off", Video: append([]string{"-flags", "+ilme+ildct", "-x264-params", "tff=1"}, x264...)},
		{Size: "1280x720", FPS: "50", Video: x264},
		{Size: "720x576", FPS: "25", Video: []string{"-c:v", "mpeg2video", "-g", "12"}},
	} {
		c.Seconds, c.Audio, c.Offset = 5, dolby, float64(10+5*i)
		b = append(b, tstest.Make(t, c)...)
	}
	r, p := once(t, b, nil)
	defer r.Close()
	plain := edge
	plain.Caps.HEVC, plain.Caps.HEVC10 = false, false
	for name, tc := range map[string]struct {
		ask   copies.Ask
		video []string
		mp4   bool
	}{
		"TV":                         {television, []string{"hevc", "h264", "h264", "mpeg2video"}, false},
		"a browser with fragments":   {edge, []string{"hevc", "h264", "h264", "h264"}, true},
		"a browser without HEVC":     {plain, []string{"h264", "h264", "h264", "h264"}, true},
		"a browser with one of each": {laptop, []string{"h264", "h264", "h264", "h264"}, false},
	} {
		rd := openFor(t, r, p, tc.ask)
		eventually(t, "the segments", 30*time.Second, func() bool { return length(playlist(t, rd)) > 18 })
		l := playlist(t, rd)
		if len(l.breaks) != 3 || strings.HasSuffix(l.names[0], ".m4s") != tc.mp4 {
			t.Fatalf("%s: breaks at %v\n%s", name, l.breaks, l.text)
		}
		for i, from := range append([]int{0}, l.breaks...) {
			to := append(slices.Clone(l.breaks), len(l.names))[i]
			names, format := l.names[from:to], "mpegts"
			if tc.mp4 {
				names, format = append([]string{fmt.Sprintf("i%d.mp4", l.disc+i)}, names...), "mp4"
			}
			out := listing{names: names}.read(t, rd)
			cmd := exec.Command("ffprobe", "-v", "error", "-f", format, "-count_frames", "-show_entries", "stream=codec_name,field_order,nb_read_frames", "-select_streams", "v", "-of", "json", "pipe:0")
			cmd.Stdin = bytes.NewReader(out)
			said, err := cmd.Output()
			var is struct {
				Streams []struct {
					Codec  string `json:"codec_name"`
					Order  string `json:"field_order"`
					Frames string `json:"nb_read_frames"`
				}
			}
			if err := cmp.Or(err, json.Unmarshal(said, &is)); err != nil || len(is.Streams) != 1 {
				t.Fatalf("%s, stretch %d: %v %s", name, i, err, said)
			}
			s := is.Streams[0]
			dur := 0.0
			for _, d := range l.durs[from:to] {
				dur += d
			}
			rate := []float64{25, 50, 50, 25}[i]
			if name == "TV" && i == 1 {
				rate = 25 // of two fields each
			}
			if n, err := strconv.Atoi(s.Frames); err != nil || math.Abs(float64(n)-dur*rate) > 1 || s.Codec != tc.video[i] || name != "TV" && s.Order != "progressive" && s.Order != "unknown" && s.Order != "" {
				t.Errorf("%s, stretch %d: %+v in %.2f s, want %s", name, i, s, dur, tc.video[i])
			}
		}
		rd.Close()
	}
}

// Whoever joins in the middle, also by a second browser on what a TV watches, begins with a whole picture.
func TestJoiningWhatATelevisionWatches(t *testing.T) {
	t.Parallel()
	b := tstest.Make(t, tstest.Clip{Seconds: 36, Size: "720x576", FPS: "50", Filter: "interlace=lowpass=off",
		Video: []string{"-c:v", "libx264", "-preset", "ultrafast", "-g", "25", "-bf", "2", "-flags", "+ilme+ildct", "-x264-params", "tff=1"}})
	p := &provider{serve: steady(stream{b: b, seconds: 36, burst: 29})}
	bin, pids := counted(t, "")
	r := newReel(t, p, func(c *Config) { c.FFmpeg = bin })
	defer r.Close()
	tv := openFor(t, r, p, television)
	defer tv.Close()
	// So long that nothing got ready near the edge is within reach of the beginning, where they go below.
	eventually(t, "the segments", 40*time.Second, func() bool { return length(playlist(t, tv)) > 28 })
	if n := len(pids()); n != 0 {
		t.Errorf("ffmpeg ran %d times for a TV", n)
	}
	rd := openFor(t, r, p, laptop)
	l := playlist(t, rd)
	ran := len(pids())
	if ran == 0 || ran > 1+int(ahead/(2*second))+1 {
		t.Errorf("ffmpeg ran %d times before anything was asked for", ran)
	}
	at, left := len(l.names)-1, -l.start
	for ; at > 0 && left > l.durs[at]; at-- {
		left -= l.durs[at]
	}
	if l.breaks != nil || at == 0 || at+2 > len(l.names) {
		t.Fatalf("begins with segment %d, %v\n%s", at, l.start, l.text)
	}
	out := listing{names: l.names[at : at+2]}.read(t, rd)
	tstest.Decodes(t, out, "what it begins with")
	if n := len(shown(t, out)); math.Abs(float64(n)-50*(l.durs[at]+l.durs[at+1])) > 1 {
		t.Errorf("%d pictures in %.2f s", n, l.durs[at]+l.durs[at+1])
	}
	// It goes from the edge to the beginning, and what was got ready for where it was stops when nobody else is there.
	other := openFor(t, r, p, laptop)
	playlist(t, other)
	r.mu.Lock()
	unfinished := func(from, to int) (n int) {
		for _, s := range rd.sh.segs[from:to] {
			for _, q := range s.small {
				if !q.finished() {
					n++
				}
			}
		}
		return n
	}
	was := rd.sh.segs[len(rd.sh.segs)-4]
	rd.went(was)
	for s := rd.sh.find(was.n + 1); s != nil; s = rd.sh.find(s.n + 1) {
		delete(s.small, full.name)
	}
	rd.prepareAfter(was)
	all := len(rd.sh.segs)
	busy := unfinished(0, all)
	rd.went(rd.sh.segs[0])
	still := unfinished(0, all)
	other.went(rd.sh.segs[0])
	none := unfinished(0, all)
	r.mu.Unlock()
	other.Close()
	if busy == 0 || still == 0 || none != 0 {
		t.Errorf("%d being made, %d with another browser there, %d with the TV alone", busy, still, none)
	}

	// It leaves, and what was being made for it stops.
	rd.Close()
	tv.Close()
	r.mu.Lock()
	for _, s := range tv.sh.segs {
		for name, q := range s.small {
			if !q.finished() {
				t.Errorf("segment %d is still made into %s", s.n, name)
			}
		}
	}
	r.mu.Unlock()
	eventually(t, "ffmpeg to be gone", 5*time.Second, func() bool {
		return !slices.ContainsFunc(pids(), alive)
	})
}

// A screen that could not decode a channel has it converted. Nobody else does, then or later.
func TestTroubleOfOneScreen(t *testing.T) {
	t.Parallel()
	r, p := once(t, tstest.Make(t, tstest.Clip{Seconds: 6}), nil)
	defer r.Close()
	troubled := laptop
	troubled.Safe = true
	one, other := openFor(t, r, p, troubled), openFor(t, r, p, laptop)
	defer one.Close()
	defer other.Close()
	eventually(t, "the segments", 20*time.Second, func() bool { return len(playlist(t, other).names) > 3 })
	a, b := playlist(t, one), playlist(t, other)
	if one.Path() != "converted" || other.Path() != "as is" {
		t.Errorf("paths %q and %q", one.Path(), other.Path())
	}
	was := hashes(t, b.read(t, other), "v")
	if is := hashes(t, a.read(t, one), "v"); slices.Equal(is, was) {
		t.Error("the picture was not made anew for the screen that needs it")
	}
	if on := p.worst; on != 1 {
		t.Errorf("%d connections", on)
	}
}

// A screen says that a channel failed, and not whether the picture or the sound did. So both are made anew for it, also
// the plainest sound: in stereo throughout, whatever the station changes to, and without a seam in between.
func TestSoundThatFailed(t *testing.T) {
	t.Parallel()
	b := commercials(t, "aac", 12, func(sec float64) bool { return sec > 5 && sec < 8 })
	r, p := once(t, b, nil)
	defer r.Close()
	for name, ask := range map[string]copies.Ask{"a browser": laptop, "a TV": television} {
		plain := openFor(t, r, p, ask)
		eventually(t, "the segments", 20*time.Second, func() bool { return length(playlist(t, plain)) > 9 })
		l := playlist(t, plain)
		if ask.Safe = true; plain.Gets().Channels != 0 {
			t.Errorf("%s: %+v without any trouble", name, plain.Gets())
		}
		rd := openFor(t, r, p, ask)
		out := l.read(t, rd)
		if len(l.breaks) != 2 {
			t.Fatalf("%s: breaks at %v", name, l.breaks)
		}
		for i, from := range append([]int{0}, l.breaks...) {
			to := append(slices.Clone(l.breaks), len(l.names))[i]
			steadyFrames(t, fmt.Sprintf("%s, stretch %d", name, i), listing{names: l.names[from:to]}.read(t, rd), aacTicks)
		}
		if a := tstest.Probe(t, out, "a"); a["channels"] != 2.0 || a["profile"] != "LC" || rd.Gets().Channels != 2 {
			t.Errorf("%s: %v channels, %v, gets %+v", name, a["channels"], a["profile"], rd.Gets())
		}
		if got := hashes(t, out, "a"); slices.Equal(got, hashes(t, l.read(t, plain), "a")) {
			t.Errorf("%s: the sound was not made anew", name)
		}
		if level := tone(channelsOf(t, out, "mpegts")[0], tstest.Tones[0]); level < 0.02 {
			t.Errorf("%s hears nothing: %.5f", name, level)
		}
		d := ts.NewDemuxer(&reading{fn: func(*ts.Program, *ts.Unit) {}})
		d.Write(out)
		d.Flush()
		if _, lost := d.Damage(); lost != 0 {
			t.Errorf("%s: %d holes in continuity counters", name, lost)
		}
		tstest.Decodes(t, out, name)
		rd.Close()
		plain.Close()
	}
}

// Sound that no browser plays is made into what it does play, without a seam, and stays as it came for a TV.
func TestOldSound(t *testing.T) {
	for name, codec := range map[string][]string{
		"mp2":      {"-c:a", "mp2", "-b:a", "192k"},
		"aac_latm": {"-c:a", "aac", "-b:a", "128k", "-mpegts_flags", "+latm"},
		"dts":      {"-c:a", "dca", "-strict", "-2", "-b:a", "768k"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := tstest.Make(t, tstest.Clip{Seconds: 12, FPS: "50", GOP: 50, BFrames: 2, Offset: 95439, Audio: append(codec, "-af", "aformat=channel_layouts=stereo")})
			if name == "dts" { // ffmpeg gives it the number of a Blu-ray, broadcasters say what it is
				b = tstest.Add(t, b, nil, map[uint16][]byte{0x101: {0x7b, 5, 0, 0, 0, 0, 0}})
			}
			r, p := once(t, b, nil)
			defer r.Close()
			tv, rd := openFor(t, r, p, television), openFor(t, r, p, laptop)
			defer tv.Close()
			defer rd.Close()
			eventually(t, "the segments", 20*time.Second, func() bool { return length(playlist(t, tv)) > 9 })
			l := playlist(t, tv)
			sameFrames(t, "on the TV", hashes(t, l.read(t, tv), "a"), hashes(t, b, "a")[:len(hashes(t, l.read(t, tv), "a"))])
			if list := tv.Tracks(); len(list) != 1 || list[0].Codec != name || list[0].Channels != 2 {
				t.Errorf("tracks %+v", list)
			}
			out := l.read(t, rd)
			steadyFrames(t, name, out, aacTicks)
			if tv.Path() != "as is" || rd.Path() != "sound converted" || rd.Gets().Channels != 2 {
				t.Errorf("paths %q and %q, gets %+v", tv.Path(), rd.Path(), rd.Gets())
			}
			sound := channelsOf(t, out, "mpegts")[0]
			if level := tone(sound, 440); level < 0.04 {
				t.Errorf("the 440 Hz tone is missing: level %.5f", level)
			}
			if worst, usual := seams(sound, 440); worst > 6*usual {
				t.Errorf("there is a click: %.5f, usually %.5f", worst, usual)
			}
			if d := tstest.Packets(t, out, "a")[0].PTS - tstest.Packets(t, out, "v")[0].PTS; d < -4000 || d > 4000 {
				t.Errorf("the sound begins %d ticks after the picture", d)
			}
			sameFrames(t, "picture", hashes(t, out, "v"), hashes(t, l.read(t, tv), "v"))
		})
	}
}

// What an earlier version left on the disk plays on, beside what this one adds to it, and so does a recording.
func TestReelOfAnEarlierVersion(t *testing.T) {
	t.Parallel()
	b := tstest.Make(t, tstest.Clip{Seconds: 9, Size: "720x576", FPS: "50"})
	cuts := slice(b)
	root := filepath.Join(t.TempDir(), "reel")
	dir := filepath.Join(root, shelfName(channel))
	kept := filepath.Join(t.TempDir(), "kept")
	began := time.Now().Add(-10 * time.Minute)
	for _, dir := range []string{dir, kept} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		// Word for word what 0.1.0 wrote for an interlaced channel with MP2: it had converted both.
		index := `{"t":"channel","channel":"` + channel + `"}` + "\n" +
			`{"t":"quality","quality":{"width":720,"height":576,"fps":25,"kbps":3000,"video":"h264","audio":"mp2","channels":2,"interlace":true,"measured":true}}` + "\n" +
			`{"t":"inside","inside":{"v":"h264","w":720,"h":576,"f":50,"d":8,"s":"aac","c":2,"r":48000}}` + "\n"
		at := began
		for i, k := range cuts {
			index += fmt.Sprintf(`{"t":"segment","n":%d,"w":%d,"l":%d,"b":%d,"k":%d,"s":%d,"a":[%d,%d]}`+"\n", i, at.UnixMicro(), k.dur, len(k.data), k.key, k.start, k.heard[0], k.heard[1])
			at = at.Add(ticks(k.dur))
			if err := os.WriteFile(filepath.Join(dir, strconv.Itoa(i)+".ts"), k.data, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(dir, "index"), []byte(index), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	fresh := tstest.Make(t, tstest.Clip{Seconds: 8, Size: "720x576", FPS: "50", Filter: "interlace=lowpass=off", Audio: []string{"-c:a", "mp2"},
		Video: []string{"-c:v", "libx264", "-preset", "ultrafast", "-g", "25", "-flags", "+ilme+ildct", "-x264-params", "tff=1"}})
	r, p := once(t, fresh, func(c *Config) { c.Root = root })
	defer r.Close()

	for name, ask := range map[string]copies.Ask{"a TV": television, "a browser": laptop} {
		rd := openFor(t, r, p, ask)
		eventually(t, "both", 20*time.Second, func() bool { return length(playlist(t, rd)) > 14 })
		l := playlist(t, rd)
		if len(l.breaks) != 1 || l.breaks[0] != len(cuts) {
			t.Fatalf("%s: breaks at %v\n%s", name, l.breaks, l.text)
		}
		old := listing{names: l.names[:len(cuts)]}.read(t, rd)
		if !bytes.Equal(old, joined(cuts)) {
			t.Errorf("%s does not get the old files as they are", name)
		}
		now := listing{names: l.names[len(cuts):]}.read(t, rd)
		v, a := tstest.Probe(t, now, "v"), tstest.Probe(t, now, "a")
		if is := fmt.Sprint(v["field_order"], " ", a["codec_name"]); is != map[string]string{"a TV": "tt mp2", "a browser": "progressive aac"}[name] {
			t.Errorf("%s gets %s of what is new", name, is)
		}
		if rd.Rate() != 50 {
			t.Errorf("%s: %v pictures a second", name, rd.Rate())
		}
		rd.Close()

		rec, err := r.OpenKept(kept)
		if err != nil {
			t.Fatal(err)
		}
		rec.For(ask)
		if l := playlist(t, rec); !l.ended || !bytes.Equal(l.read(t, rec), joined(cuts)) || rec.Path() != "as is" || rec.Rate() != 50 {
			t.Errorf("%s: the recording, path %q, %v pictures a second:\n%s", name, rec.Path(), rec.Rate(), l.text)
		}
		if list := rec.Tracks(); len(list) != 1 || list[0].Codec != "aac" || list[0].Channels != 2 {
			t.Errorf("%s: tracks %+v", name, list)
		}
		rec.Close()
	}
}

// A recording and a reel that is read back after a restart say what is in them as the first time.
func TestTracksOutliveARestart(t *testing.T) {
	t.Parallel()
	b := crowded(t, 6)
	dir := record(t, &provider{serve: whole(b)}, 3)
	r, p := once(t, b, nil)
	defer r.Close()
	rec, err := r.OpenKept(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer rec.Close()
	rec.For(television)
	l := playlist(t, rec)
	if list := rec.Tracks(); len(list) != 10 || list[3].Lang != "spa" || len(tstest.Streams(t, l.read(t, rec))) != 7 {
		t.Errorf("tracks %+v", list)
	}
	rd := openFor(t, r, p, laptop)
	defer rd.Close()
	playlist(t, rd)
	r.mu.Lock()
	was := rd.sh.segs[0].in
	r.mu.Unlock()
	again, err := loadShelf(rd.sh.dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if is := again.segs[0].in; !is.same(was) || is.Beside != 5 {
		t.Errorf("read back as\n%+v, was\n%+v", is, was)
	}
}

// Tracks that come and go, as with another program, do not break the picture. What is sent late or twice is there once.
func TestTracksComeAndGo(t *testing.T) {
	b := tstest.Make(t, tstest.Clip{Seconds: 12, BFrames: 2})
	from := tstest.Packets(t, b, "v")[0].PTS
	half := len(b) / 2 / ts.PacketSize * ts.PacketSize
	subs := func(n int) tstest.Added {
		return tstest.Added{PID: pidSubtitles, Type: 6, Desc: []byte{0x59, 8, 'e', 'n', 'g', 0x10, 0, 1, 0, 1}, Units: tstest.Subtitles(from, second/5, n)}
	}
	all := tstest.Add(t, b, []tstest.Added{subs(60)}, nil)
	split := 0 // where the second half begins in the crowded one: the packet of the picture with the same bytes
	if split = bytes.Index(all, b[half:half+ts.PacketSize]); split < 0 {
		t.Fatal("cannot find the middle")
	}
	src := append(bytes.Clone(b[:half]), all[split:]...)
	cuts := slice(src)
	for i, k := range cuts {
		if k.disc != (i == 0) {
			t.Errorf("segment %d: break is %v", i, k.disc)
		}
	}
	first, last := cuts[0], cuts[len(cuts)-1]
	if first.beside != 0 || len(first.list) != 1 || last.beside != 1 || len(last.list) != 2 || last.list[1].Lang != "eng" {
		t.Errorf("%d streams beside at first, %+v, then %d, %+v", first.beside, first.list, last.beside, last.list)
	}
	sameFrames(t, "picture", hashes(t, joined(cuts), "v"), hashes(t, b, "v"))
	want := unitsOf(all[split:], pidSubtitles)
	if got := unitsOf(joined(cuts), pidSubtitles); len(want) < 25 || !slices.Equal(got, want[max(0, len(want)-len(got)):]) || len(got) < len(want)-6 {
		t.Errorf("%d subtitles of %d, or others", len(got), len(want))
	}

	// The source is interrupted and begins again some seconds earlier.
	s := newSlicer()
	at := func(share float64) int { return int(share*float64(len(all))) / ts.PacketSize * ts.PacketSize }
	s.feed(all[:at(0.6)+90])
	s.d.Interrupt()
	s.c.interrupted()
	s.feed(all[at(0.35):])
	if got := unitsOf(joined(s.end()), pidSubtitles); !slices.Equal(got, unitsOf(all, pidSubtitles)) {
		t.Errorf("%d subtitles after an interruption, not %d", len(got), len(unitsOf(all, pidSubtitles)))
	}
}

// A player without HEVC on an E-AC-3 channel that is made for it keeps the sound as it came.
func TestDolbyBesideAConvertedPicture(t *testing.T) {
	t.Parallel()
	b := tstest.Make(t, tstest.Clip{Seconds: 6, Size: "720x576", FPS: "50", Filter: "interlace=lowpass=off", Tones: true, Audio: []string{"-c:a", "eac3", "-b:a", "384k"},
		Video: []string{"-c:v", "libx264", "-preset", "ultrafast", "-g", "25", "-flags", "+ilme+ildct", "-x264-params", "tff=1"}})
	r, p := once(t, b, nil)
	defer r.Close()
	rd := openFor(t, r, p, edge)
	defer rd.Close()
	eventually(t, "the segments", 20*time.Second, func() bool { return length(playlist(t, rd)) > 3 })
	l := playlist(t, rd)
	out := listing{names: append([]string{"i0.mp4"}, l.names...)}.read(t, rd)
	if info := probeAs(t, out, "mp4"); !strings.Contains(info, "h264") || !strings.Contains(info, "eac3") || !strings.Contains(info, "channels=6") || rd.Path() != "converted" {
		t.Errorf("path %q: %s", rd.Path(), info)
	}
	cmd := exec.CommandContext(context.Background(), "ffmpeg", "-v", "error", "-xerror", "-nostdin", "-f", "mp4", "-i", "pipe:0", "-f", "null", "-")
	cmd.Stdin = bytes.NewReader(out)
	if said, err := cmd.CombinedOutput(); err != nil || len(said) > 0 {
		t.Errorf("it does not decode: %v %s", err, said)
	}
	if n := len(pictureHashes(t, out, "mp4")); math.Abs(float64(n)-50*length(l)) > 1 {
		t.Errorf("%d pictures in %.2f s", n, length(l))
	}
}

// captioned is a channel at 29.97 with the captions of an American station in it: beside each picture two pieces
// for old sets, one for each field, and eighteen for new ones, all numbered.
func captioned(t testing.TB, sec float64) []byte {
	t.Helper()
	es := tstest.Run(t, nil, "-v", "error", "-f", "lavfi", "-i", fmt.Sprintf("testsrc2=s=720x480:r=60000/1001:d=%g", sec), "-vf", "interlace=lowpass=off,format=yuv420p",
		"-c:v", "libx264", "-preset", "ultrafast", "-bf", "0", "-g", "30", "-flags", "+ilme+ildct", "-x264-params", "tff=1:slices=1", "-f", "h264", "pipe:1")
	var out []byte
	n := 0
	ts.EachNAL(es, func(nal []byte) {
		if kind := nal[0] & 31; kind == 1 || kind == 5 {
			msg := []byte{6, 4, 11 + 3*20, 0xb5, 0, 0x31, 'G', 'A', '9', '4', 3, 0x40 | 20, 0xff}
			for i := range 20 {
				msg = append(msg, 0xfc|byte(min(i, 2)), 0x80|byte(n>>6), 0x80|byte(n&63))
			}
			out = append(out, append([]byte{0, 0, 0, 1}, append(msg, 0xff, 0x80)...)...)
			n++
		}
		out = append(append(out, 0, 0, 0, 1), bytes.TrimRight(nal, "\x00")...)
	})
	return tstest.Run(t, out, "-v", "error", "-fflags", "+genpts", "-r", "30000/1001", "-f", "h264", "-i", "pipe:0", "-f", "lavfi", "-t", fmt.Sprint(sec), "-i", "sine", "-map", "0:v", "-map", "1:a",
		"-c:v", "copy", "-c:a", "aac", "-f", "mpegts", "pipe:1")
}

// captionsIn are the numbers of the pieces for the first field, in the order in which they are shown.
func captionsIn(b []byte) (out []int) {
	type piece struct {
		at int64
		n  int
	}
	var all []piece
	d := ts.NewDemuxer(&reading{fn: func(_ *ts.Program, u *ts.Unit) {
		if u.Kind != ts.Video {
			return
		}
		ts.EachNAL(ts.Data(nil, u.Raw), func(nal []byte) {
			i := bytes.Index(nal, []byte("GA94\x03"))
			if nal[0]&31 != 6 || i < 0 {
				return
			}
			for b, n := nal[i+7:], int(nal[i+5]&31); n > 0 && len(b) >= 3; b, n = b[3:], n-1 {
				if b[0] == 0xfc && b[1]&0x7f|b[2]&0x7f != 0 {
					all = append(all, piece{u.PTS, int(b[1]&0x7f)<<6 | int(b[2]&63)})
				}
			}
		})
	}})
	d.Write(b)
	d.Flush()
	slices.SortStableFunc(all, func(a, b piece) int { return cmp.Compare(a.at, b.at) })
	for _, p := range all {
		out = append(out, p.n)
	}
	return out
}

// Captions are in the picture. They are still there, each once, when it is made anew, though there are twice as
// many pictures then and it is made in pieces.
func TestCaptionsOfAConvertedPicture(t *testing.T) {
	t.Parallel()
	b := captioned(t, 8)
	r, p := once(t, b, nil)
	defer r.Close()
	tv, rd := openFor(t, r, p, television), openFor(t, r, p, laptop)
	defer tv.Close()
	defer rd.Close()
	eventually(t, "the segments", 20*time.Second, func() bool { return length(playlist(t, tv)) > 5 })
	l := playlist(t, tv)
	was, is := captionsIn(l.read(t, tv)), captionsIn(l.read(t, rd))
	if len(was) < 120 || !slices.Equal(was, is) || rd.Path() != "converted" {
		t.Errorf("path %q, %d captions of %d\n%v\n%v", rd.Path(), len(is), len(was), is, was)
	}
}

// When the first picture of a channel does not come in time, it is tried once more, smaller, before a screen is told that it
// cannot be had: the machine may have been busy for a moment.
func TestTooSlowForTheFirstPicture(t *testing.T) {
	t.Parallel()
	b := tstest.Make(t, tstest.Clip{Seconds: 6, Size: "1920x1080", FPS: "50", Filter: "interlace=lowpass=off",
		Video: []string{"-c:v", "libx264", "-preset", "ultrafast", "-g", "25", "-flags", "+ilme+ildct", "-x264-params", "tff=1"}})
	real, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Fatal(err)
	}
	bin, _ := counted(t, `case "$*" in *min\(1080*) exec sleep 60;; esac; exec `+real+` "$@"`)
	r, p := once(t, b, func(c *Config) { c.FFmpeg = bin })
	defer r.Close()
	rd := openFor(t, r, p, laptop)
	defer rd.Close()
	at := time.Now()
	l := playlist(t, rd)
	v := tstest.Probe(t, listing{names: l.names[:1]}.read(t, rd), "v")
	if took := time.Since(at); v["height"] != 720.0 || rd.Rate() != 25 || rd.Gets().Height != 720 || took < smallWait || took > smallWait+15*time.Second {
		t.Errorf("after %v it gets %v lines, %v pictures a second, %+v", took, v["height"], rd.Rate(), rd.Gets())
	}
}

// What was stopped may take a moment to end. By then it may have been asked for again, and must leave that alone.
func TestStoppedAndAskedForAgain(t *testing.T) {
	r := newReel(t, &provider{}, nil)
	defer r.Close()
	s := &segment{}
	path := filepath.Join(t.TempDir(), "second")
	end, finish := make(chan struct{}), make(chan struct{})
	r.mu.Lock()
	one := r.make(s, "full", nil, func(ctx context.Context, q *rendition) (int64, error) {
		<-ctx.Done()
		<-end
		return 5, nil // it was done just then
	})
	one.halt()
	two := r.make(s, "full", nil, func(_ context.Context, q *rendition) (int64, error) {
		q.path = path
		<-finish
		return 5, os.WriteFile(path, []byte("fine"), 0o644)
	})
	r.mu.Unlock()
	close(end)
	if <-one.ready; one.err == nil {
		t.Error("what was stopped passes for finished")
	}
	close(finish)
	if <-two.ready; two.err != nil {
		t.Error(two.err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, err := os.Stat(path); err != nil || s.small["full"] != two {
		t.Errorf("the second one is gone: %v", err)
	}
}

// A TV has its first picture after half a second of the channel, so the next piece has no key picture. A browser
// that comes later, or plays the recording, can still begin with any of them: hls.js gives up on such a piece.
func TestBeginningWithAnyPiece(t *testing.T) {
	t.Parallel()
	b := tstest.Make(t, tstest.Clip{Seconds: 8, FPS: "50", GOP: 50, BFrames: 2})
	r, p := once(t, b, nil)
	defer r.Close()
	tv := openFor(t, r, p, television)
	defer tv.Close()
	eventually(t, "the segments", 20*time.Second, func() bool { return length(playlist(t, tv)) > 4 })
	l := playlist(t, tv)
	pin := r.Pin(channel, time.Now().Add(-time.Hour), time.Now().Add(time.Hour))
	defer pin.Release()
	dir := filepath.Join(t.TempDir(), "kept")
	if err := pin.Export(t.Context(), dir); err != nil {
		t.Fatal(err)
	}
	kept, err := r.OpenKept(dir)
	if err != nil {
		t.Fatal(err)
	}
	kept.For(laptop)
	defer kept.Close()
	later := openFor(t, r, p, laptop)
	defer later.Close()
	if tv.sh.segs[1].key != ts.NotKey || l.durs[0] > 0.6 {
		t.Fatalf("pieces of %v", l.durs)
	}
	for name, rd := range map[string]*Reader{"later": later, "a recording": kept} {
		one := playlist(t, rd)
		if !strings.Contains(one.text, "#EXT-X-INDEPENDENT-SEGMENTS") {
			t.Errorf("%s:\n%s", name, one.text)
		}
		for _, n := range one.names {
			tstest.Decodes(t, listing{names: []string{n}}.read(t, rd), name+" "+n)
		}
		out := one.read(t, rd)
		tstest.Decodes(t, out, name+" across original and converted pieces")
		d := ts.NewDemuxer(&reading{fn: func(*ts.Program, *ts.Unit) {}})
		d.Write(out)
		d.Flush()
		if _, lost := d.Damage(); lost != 0 {
			t.Errorf("%s: %d holes in continuity counters", name, lost)
		}
		// The clip may still have been coming in when the TV was asked: as many pieces of both.
		all := playlist(t, tv)
		n := min(len(one.names), len(all.names))
		if n < 5 || !slices.Equal(shown(t, listing{names: one.names[:n]}.read(t, rd)), shown(t, listing{names: all.names[:n]}.read(t, tv))) {
			t.Errorf("%s shows other pictures in %d pieces", name, n)
		}
		if rd.Path() != "as is" {
			t.Errorf("%s: path %q", name, rd.Path())
		}
	}
	if tv.Path() != "as is" || len(l.names) < 5 {
		t.Errorf("path %q, %d segments", tv.Path(), len(l.names))
	}
}

// With a browser waiting for a picture that it gets as it comes, a piece without a key picture is a last resort.
func TestABrowserBeginsWithAKeyPicture(t *testing.T) {
	t.Parallel()
	r, p := once(t, tstest.Make(t, tstest.Clip{Seconds: 5, FPS: "50", GOP: 50}), nil)
	defer r.Close()
	tv, rd := openFor(t, r, p, television), openFor(t, r, p, laptop)
	defer tv.Close()
	defer rd.Close()
	eventually(t, "the segments", 20*time.Second, func() bool { return len(playlist(t, rd).names) > 2 })
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, s := range rd.sh.segs {
		if s.key != ts.ClosedKey {
			t.Errorf("segment %d has no key picture", s.n)
		}
	}
}

// Old sound is made ready while it comes in too, so that nobody waits for a program to start with each segment.
func TestOldSoundIsReadyAtTheEdge(t *testing.T) {
	t.Parallel()
	b := tstest.Make(t, tstest.Clip{Seconds: 20, GOP: 25, Audio: []string{"-c:a", "mp2", "-b:a", "192k"}})
	p := &provider{serve: steady(stream{b: b, seconds: 20, burst: 12})}
	bin, pids := counted(t, "")
	r := newReel(t, p, func(c *Config) { c.FFmpeg = bin })
	defer r.Close()
	rd := openFor(t, r, p, edge) // it plays Dolby, which says nothing about this
	defer rd.Close()
	eventually(t, "the segments", 20*time.Second, func() bool { return length(playlist(t, rd)) > 10 })
	out := playlist(t, rd).read(t, rd)
	if n := len(pids()); n > 2 {
		t.Errorf("ffmpeg ran %d times", n)
	}
	steadyFrames(t, "at the edge", out, aacTicks)
	if worst, usual := seams(channelsOf(t, out, "mpegts")[0], 440); worst > 6*usual {
		t.Errorf("there is a click: %.5f, usually %.5f", worst, usual)
	}
}

// twoVoices is a channel that names a second sound track in Spanish.
type twoVoices struct {
	sec     float64
	lasts   float64                // about how much of it is cut into segments: until the last key picture
	video   []string               // how ffmpeg makes the picture; none for radio
	main    string                 // the codec of the main sound
	other   []string               // how ffmpeg makes the other
	late    float64                // by so much more than the main sound is the other sent behind the picture
	sent    func(sec float64) bool // when it is sent at all
	unnamed bool                   // and when it is not, the table does not name it
}

func (v twoVoices) make(t testing.TB) []byte {
	t.Helper()
	tstest.Need(t)
	dur := fmt.Sprint(v.sec)
	args := []string{"-v", "error", "-nostdin", "-f", "lavfi", "-i", "sine=f=440:r=48000:d=" + dur, "-f", "lavfi", "-i", "sine=f=1500:r=48000:d=" + dur}
	if v.video != nil {
		args = append(args, "-f", "lavfi", "-i", "testsrc2=s=320x180:r=25:d="+dur, "-map", "2:v", "-vf", "format=yuv420p")
	} else {
		args = append(args, "-mpegts_start_pid", "257") // the same numbers for the sound
	}
	args = append(append(args, "-map", "0:a", "-map", "1:a"), v.video...)
	args = append(append(args, "-c:a", v.main, "-ac", "2"), v.other...)
	b := tstest.Run(t, nil, append(args, "-metadata:s:a:0", "language=eng", "-metadata:s:a:1", "language=spa", "-f", "mpegts", "pipe:1")...)
	type sound struct {
		at  int64
		raw []byte
	}
	var out []byte
	var other []sound
	from, named := int64(ts.NoTime), true
	d := ts.NewDemuxer(&reading{fn: func(p *ts.Program, u *ts.Unit) {
		if from == ts.NoTime && (u.Kind == ts.Video || p.Video == nil && u.Kind == ts.Audio) {
			from = u.PTS
			if v.unnamed && p.More[0].Codec == ts.MP2 {
				p.More[0].Type = 4 // MPEG audio goes by two numbers, and stations use either
			}
			out = p.Whole()
		}
		if v.unnamed && from != ts.NoTime && u.Kind == ts.Audio && v.sent(seconds(u.PTS-from)) != named {
			q := *p
			if named = !named; !named {
				q.More = nil
			}
			out = append(out, q.Whole()...)
		}
		switch {
		case from == ts.NoTime:
			return
		case u.Kind == ts.Extra:
			if v.sent(seconds(u.PTS - from)) {
				other = append(other, sound{u.PTS, bytes.Clone(u.Raw)})
			}
			return
		case u.Kind == ts.Audio: // the two are in step but for what is asked for
			for len(other) > 0 && seconds(u.PTS-other[0].at) >= v.late {
				out, other = append(out, other[0].raw...), other[1:]
			}
		}
		out = append(out, u.Raw...)
	}})
	d.Surround = true // the first is the main one, as for the reel
	d.Write(b)
	d.Flush()
	ts.Renumber(out, map[uint16]uint8{})
	return out
}

// keys are pictures in H.264 with so many from one key picture to the next.
func keys(n int) []string {
	gop := strconv.Itoa(n)
	return []string{"-c:v", "libx264", "-preset", "ultrafast", "-g", gop, "-keyint_min", gop, "-bf", "2", "-sc_threshold", "0"}
}

func soundList(t testing.TB, rd *Reader, pid int, skip bool) listing {
	t.Helper()
	var b bytes.Buffer
	if err := rd.PlaylistWith(t.Context(), &b, pid, -1, skip); err != nil {
		t.Fatal(err)
	}
	return parse(t, b.String())
}

// soundIn is the first sound track of our own segments, alone.
func soundIn(b []byte) (out []byte) {
	d := ts.NewDemuxer(&reading{fn: func(p *ts.Program, u *ts.Unit) {
		if out == nil {
			out = p.Tables(false, true)
		}
		if u.Kind == ts.Audio {
			out = append(out, u.Raw...)
		}
	}})
	d.Ours = true
	d.Write(b)
	d.Flush()
	return out
}

// loudest is the channel in which there is most to hear.
func loudest(all [][]float64) []float64 {
	power := func(x []float64) (sum float64) {
		for _, v := range x {
			sum += v * v
		}
		return sum
	}
	return slices.MaxFunc(all, func(a, b []float64) int { return cmp.Compare(power(a), power(b)) })
}

// phase is where a tone is in its period at the time the stream counts from, in periods.
func phase(t testing.TB, b []byte, x []float64, hz float64) float64 {
	at := seconds(tstest.Packets(t, b, "a")[0].PTS)
	var re, im float64
	for i := 9600; i < 9600+24000; i++ {
		s, c := math.Sincos(2 * math.Pi * hz * (at + float64(i)/48000))
		re, im = re+x[i]*c, im+x[i]*s
	}
	return math.Atan2(re, im) / (2 * math.Pi)
}

// A table may name a sound track that the station does not send, or stops sending for a while. Whoever chose it hears
// the main one instead and is told so, from the next segment on, whatever the pictures are like, and has the choice
// honored again as soon as the track is back. The player notices nothing: one PID, one format, no break in the
// list, and no hole that somebody would hear.
func TestATrackThatIsNotSent(t *testing.T) {
	const main, spanish = 0x100 + 1, 0x100 + 2
	safe := television
	safe.Safe = true
	away := func(s float64) bool { return s < 9.3 || s > 16.4 }
	within := func(s float64) bool { return s < 1.9 || s > 12.4 } // gone and back between two key pictures
	mp2 := []string{"-c:a:1", "mp2"}
	mpeg2 := []string{"-c:v", "mpeg2video", "-g", "150", "-bf", "2", "-b:v", "1M", "-sc_threshold", "1000000000"}
	hevc := []string{"-c:v", "libx265", "-preset", "ultrafast", "-x265-params", "keyint=150:min-keyint=150:scenecut=0:log-level=error"}
	for name, tc := range map[string]struct {
		tracks []int  // what is heard, stretch by stretch
		format string // of the Spanish track, all the time
		twoVoices
	}{
		"always":                   {[]int{spanish}, "mp2 2 48000", twoVoices{24, 20, keys(25), "aac", mp2, 0, func(float64) bool { return true }, false}},
		"always, a little late":    {[]int{spanish}, "mp2 2 48000", twoVoices{24, 20, keys(25), "aac", mp2, 0.4, func(float64) bool { return true }, false}},
		"never":                    {[]int{main}, "mp2 2 48000", twoVoices{24, 20, keys(25), "aac", mp2, 0, func(float64) bool { return false }, false}},
		"not for a while":          {[]int{spanish, main, spanish}, "mp2 2 48000", twoVoices{24, 20, keys(25), "aac", mp2, 0, away, false}},
		"not for a while, late":    {[]int{main, spanish, main, spanish}, "mp2 2 48000", twoVoices{24, 20, keys(25), "aac", mp2, 0.8, away, false}}, // the first piece is over before any of it is there
		"later":                    {[]int{main, spanish}, "mp2 2 48000", twoVoices{24, 20, keys(25), "aac", mp2, 0, func(s float64) bool { return s > 7.5 }, false}},
		"before the next key":      {[]int{main, spanish}, "mp2 2 48000", twoVoices{24, 17, keys(150), "aac", mp2, 0, func(s float64) bool { return s > 1.1 }, false}},
		"gone before the next key": {[]int{spanish, main}, "mp2 2 48000", twoVoices{24, 17, keys(150), "aac", mp2, 0, func(s float64) bool { return s < 1.9 }, false}},
		"no more":                  {[]int{spanish, main}, "mp2 2 48000", twoVoices{24, 20, keys(25), "aac", mp2, 0, func(s float64) bool { return s < 12.2 }, false}},
		"MPEG-2":                   {[]int{spanish, main, spanish}, "mp2 2 48000", twoVoices{24, 17, mpeg2, "aac", mp2, 0, within, false}},
		"HEVC":                     {[]int{spanish, main, spanish}, "mp2 2 48000", twoVoices{24, 17, hevc, "aac", mp2, 0, within, false}},
		"AC-3 beside AAC":          {[]int{spanish, main, spanish}, "ac3 2 48000", twoVoices{24, 20, keys(25), "aac", []string{"-c:a:1", "ac3"}, 0, away, false}},
		"5.1 beside AAC":           {[]int{spanish, main, spanish}, "eac3 6 48000", twoVoices{24, 20, keys(25), "aac", []string{"-c:a:1", "eac3", "-ac:a:1", "6"}, 0, away, false}},
		"AAC in mono beside Dolby": {[]int{spanish, main, spanish}, "aac 1 44100", twoVoices{24, 20, keys(25), "ac3", []string{"-c:a:1", "aac", "-ac:a:1", "1", "-ar:a:1", "44100"}, 0, away, false}},
		"LATM beside Dolby":        {[]int{spanish, main, spanish}, "aac_latm 2 48000", twoVoices{24, 20, keys(25), "ac3", []string{"-c:a:1", "aac", "-mpegts_flags", "latm"}, 0, away, false}},
		"not in the table either":  {[]int{spanish, main, spanish}, "mp2 2 24000", twoVoices{24, 20, keys(25), "aac", []string{"-c:a:1", "mp2", "-ar:a:1", "24000", "-b:a:1", "64k"}, 0, away, true}},
		"radio":                    {[]int{spanish, main, spanish}, "mp2 2 48000", twoVoices{24, 20, nil, "aac", mp2, 0, away, false}},
		"radio, never":             {[]int{main}, "ac3 2 48000", twoVoices{24, 20, nil, "aac", []string{"-c:a:1", "ac3"}, 0, func(float64) bool { return false }, false}},
		"MP2 at half the rate":     {[]int{spanish, main, spanish}, "mp2 2 24000", twoVoices{24, 20, keys(25), "aac", []string{"-c:a:1", "mp2", "-ar:a:1", "24000", "-b:a:1", "64k"}, 0, away, false}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r, p := once(t, tc.make(t), nil)
			defer r.Close()
			tv := openFor(t, r, p, television)
			defer tv.Close()
			eventually(t, "the segments", 20*time.Second, func() bool { return length(playlist(t, tv)) > tc.lasts })
			pin := r.Pin(channel, time.Now().Add(-time.Hour), time.Now().Add(time.Hour))
			defer pin.Release()
			dir := filepath.Join(t.TempDir(), "kept")
			if err := pin.Export(t.Context(), dir); err != nil {
				t.Fatal(err)
			}
			kept, err := r.OpenKept(dir)
			if err != nil {
				t.Fatal(err)
			}
			kept.For(television)
			defer kept.Close()
			fragile := openFor(t, r, p, safe)
			defer fragile.Close()
			plain := playlist(t, kept)
			for who, rd := range map[string]*Reader{"as it came": tv, "a recording": kept, "converted": fragile} {
				l := soundList(t, rd, spanish, false)
				if len(l.names) < len(plain.names) || l.breaks != nil {
					t.Fatalf("%s: breaks at %v\n%s", who, l.breaks, l.text)
				}
				l.names, l.durs = l.names[:len(plain.names)], l.durs[:len(plain.names)] // it may have grown
				out := l.read(t, rd)
				list := tstest.Streams(t, out)
				sound := list[len(list)-1]
				if len(list) != 1+min(len(tc.video), 1) || sound["id"] != "0x102" || fmt.Sprint(sound["codec_name"], " ", sound["channels"], " ", sound["sample_rate"]) != tc.format {
					t.Fatalf("%s: %d streams, the last %v", who, len(list), sound)
				}
				tstest.Decodes(t, out, who)
				named := map[string]bool{} // in the tables of each segment
				look := func(b []byte) (lost int64) {
					clock := int64(ts.NoTime)
					d := ts.NewDemuxer(&reading{fn: func(p *ts.Program, u *ts.Unit) {
						named[fmt.Sprint(p.Audio.PID, p.Audio.Type, p.Audio.Codec)] = true
						if u.PCR != ts.NoTime {
							clock = u.PCR / 300
						}
						if u.Kind == ts.Audio && clock != ts.NoTime && abs(u.PTS-clock) > 2*second {
							t.Fatalf("%s: sound comes %.1f s away from its time", who, seconds(u.PTS-clock))
						}
					}})
					d.Write(b)
					d.Flush()
					_, lost = d.Damage()
					return lost
				}
				for i := range l.names {
					look(listing{names: l.names[i : i+1]}.read(t, rd))
				}
				if lost := look(out); lost != 0 || len(named) != 1 {
					t.Errorf("%s: %d holes in continuity counters, and the tables name %v", who, lost, slices.Collect(maps.Keys(named)))
				}
				// Of LATM the first frames may not say how to read them, and ffprobe finds no time for those.
				packets, worst := slices.DeleteFunc(tstest.Packets(t, out, "a"), func(p tstest.Packet) bool { return p.PTS == 0 }), 0.0
				for k := 1; k < len(packets); k++ {
					d := seconds(packets[k].PTS - packets[k-1].PTS)
					if worst = max(worst, d); d <= 0 {
						t.Errorf("%s: at %.2f s it steps back by %.3f s", who, seconds(packets[k].PTS-packets[0].PTS), -d)
					}
				}
				if worst > 1.05+tc.late { // so much may be missing before the main sound stands in
					t.Errorf("%s: a hole of %.2f s", who, worst)
				}
				t.Logf("%s: no hole longer than %.3f s", who, worst)

				// Stretch by stretch: what is heard, and that the screen is told, wherever it is.
				var tracks, begin []int
				at := 0.0
				for i, d := range l.durs {
					got := rd.Sound(l.walls[0].Add(time.Duration((at + d/2) * float64(time.Second))))
					if rd == kept && rd.RecordingSound(time.Duration((at+d/2)*float64(time.Second))) != got {
						t.Errorf("%.1f s into the recording it is not %#x", at+d/2, got)
					}
					if len(tracks) == 0 || tracks[len(tracks)-1] != got {
						tracks, begin = append(tracks, got), append(begin, i)
					}
					at += d
				}
				if !slices.Equal(tracks, tc.tracks) {
					t.Fatalf("%s: it is said to hear %#x from segments %v on, want %#x", who, tracks, begin, tc.tracks)
				}
				for i, from := range begin {
					to := append(slices.Clone(begin), len(l.names))[i+1]
					b := listing{names: l.names[from:to]}.read(t, rd)
					b = soundIn(b) // the pictures may begin anywhere
					heard := loudest(channelsOf(t, b, "mpegts"))
					hz, other := 1500, 440
					if tracks[i] == main {
						hz, other = 440, 1500
					}
					if len(heard) > 48000 && (tone(heard, hz) < 0.04 || tone(heard, other) > 0.01) {
						t.Errorf("%s, stretch %d: %.4f of what should be heard and %.4f of the other", who, i, tone(heard, hz), tone(heard, other))
					}
					if tracks[i] != main || len(heard) < 3*48000 {
						continue
					}
					// What stands in is as steady as the sound it is made from, and in its place. Where the number of samples a
					// second changes too, that is true to one sample.
					if worst, usual := seams(heard, hz); worst > 6*usual+0.006 {
						t.Errorf("%s, stretch %d: there is a click: %.5f, usually %.5f", who, i, worst, usual)
					}
					was := soundIn(listing{names: plain.names[from:to]}.read(t, tv))
					if d := phase(t, b, heard, 440) - phase(t, was, channelsOf(t, was, "mpegts")[0], 440); math.Abs(d-math.Round(d)) > 0.1 {
						t.Errorf("%s, stretch %d: it is %.2f periods off", who, i, d-math.Round(d))
					}
				}
			}

			// Who asked for a small picture has the main sound alone.
			less := television
			less.Quality = "audio"
			radio := openFor(t, r, p, less)
			defer radio.Close()
			if l := soundList(t, radio, spanish, false); l.breaks != nil || radio.Sound(l.walls[0]) != main {
				t.Errorf("sound only: hears %#x, breaks at %v", radio.Sound(l.walls[0]), l.breaks)
			}
			// The list loses its beginning, and nothing changes in what is left.
			was := soundList(t, tv, spanish, false)
			last := listing{names: was.names[len(was.names)-1:]}
			end := last.read(t, tv)
			for range len(was.names) - 2 {
				r.mu.Lock()
				tv.sh.remove(0)
				r.mu.Unlock()
				if is := soundList(t, tv, spanish, false); is.breaks != nil || is.disc != was.disc || !slices.Equal(is.names, was.names[len(was.names)-len(is.names):]) {
					t.Fatalf("the list was\n%s and is\n%s", was.text, is.text)
				}
			}
			if !bytes.Equal(last.read(t, tv), end) {
				t.Error("the last segment has changed")
			}
			// Whoever did not choose hears the main one.
			if got := kept.Sound(time.Time{}); got != tc.tracks[len(tc.tracks)-1] {
				t.Errorf("at the end it hears %#x", got)
			}
			playlist(t, kept)
			if got := kept.Sound(time.Time{}); got != main {
				t.Errorf("without a choice it hears %#x", got)
			}
		})
	}
}

// Without ffmpeg nothing can stand in for the track. The picture goes on in silence, and nobody is told otherwise.
func TestATrackThatIsNotSentWithoutFFmpeg(t *testing.T) {
	t.Parallel()
	const spanish = 0x100 + 2
	b := twoVoices{12, 9, keys(25), "aac", []string{"-c:a:1", "mp2"}, 0, func(s float64) bool { return s < 4.2 }, false}.make(t)
	r, p := once(t, b, func(c *Config) { c.FFmpeg = "" })
	defer r.Close()
	tv := openFor(t, r, p, television)
	defer tv.Close()
	eventually(t, "the segments", 20*time.Second, func() bool { return length(playlist(t, tv)) > 9 })
	l := soundList(t, tv, spanish, false)
	out := l.read(t, tv)
	tstest.Decodes(t, out, "without ffmpeg")
	sameFrames(t, "picture", hashes(t, out, "v"), hashes(t, listing{names: playlist(t, tv).names[:len(l.names)]}.read(t, tv), "v"))
	soundList(t, tv, spanish, false)
	if got := tv.Sound(time.Time{}); got != spanish || l.breaks != nil || tv.Path() != "as is" {
		t.Errorf("hears %#x, breaks at %v, path %q", got, l.breaks, tv.Path())
	}
}

// What a screen gets under the PID of the track it chose is settled once for a stretch, by what is known best of that track,
// and stays when that is gone. A PID of another source may be anything there.
func TestWhatIsKnownOfATrack(t *testing.T) {
	sounds := func(list ...track) *inside { return &inside{Video: ts.H264, Tracks: list} }
	english, spanish := track{PID: 0x101, Codec: ts.AAC, Channels: 2, Rate: 48000}, track{PID: 0x102, Codec: ts.MP2, Channels: 1, Rate: 44100}
	unheard, ac3 := track{PID: 0x102, Codec: ts.MP2}, track{PID: 0x102, Codec: ts.AC3}
	likely := track{PID: 0x102, Codec: ts.AC3, Rate: 48000}
	other := track{PID: 0x105, Codec: ts.AC3, Channels: 6, Rate: 48000} // whose picture may well be 0x102
	sh := &shelf{segs: []*segment{
		{n: 0, disc: 0, in: sounds(english)}, {n: 1, disc: 0, in: sounds(english, unheard)}, {n: 2, disc: 0, in: sounds(english, spanish)}, {n: 3, disc: 0, in: sounds(english)},
		{n: 4, disc: 1, in: sounds(english)},
		{n: 5, disc: 2, in: sounds(other)},
		{n: 6, disc: 3, in: sounds(english, unheard)},
		{n: 7, disc: 4, in: sounds(english, ac3)},
		{n: 8, disc: 5}, // from a version that did not say
	}}
	rd, all := &Reader{sh: sh, only: spanish.PID}, sh.segs
	for range 2 {
		for i, want := range []track{spanish, spanish, spanish, spanish, likely /* the newest there is */, other, spanish, likely, {}} {
			if got := rd.chosen(all[i], true); got != want {
				t.Errorf("segment %d: %+v, want %+v", i, got, want)
			}
		}
		sh.segs = nil
	}
	if got := (&Reader{sh: sh, only: spanish.PID}).chosen(&segment{in: sounds(english, spanish)}, false); got != english {
		t.Errorf("who gets the main sound alone has %+v", got)
	}
}
