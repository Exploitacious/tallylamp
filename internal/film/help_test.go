package film

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// ---- generated films ----

var made = struct {
	sync.Mutex
	dir  string
	done map[string]error
}{done: map[string]error{}}

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "tallylamp-film")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	made.dir = dir
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

const (
	pictureIn = "testsrc2=s=192x108:r=%s:d=%d"
	stereo    = "sine=f=440:r=48000:d=%d"
	surround  = "aevalsrc=exprs=0.3*sin(2*PI*440*t)|0.3*sin(2*PI*550*t)|0.3*sin(2*PI*660*t)|0.1*sin(2*PI*60*t)|0.2*sin(2*PI*770*t)|0.2*sin(2*PI*880*t):c=5.1:s=48000:d=%d"
)

// films are the fixtures: what ffmpeg is asked to make.
const hdr10 = "-i {v:25:12} -i {a:12} -map 0 -map 1 -c:v libx265 -preset ultrafast -pix_fmt yuv420p10le -x265-params keyint=50:min-keyint=50:log-level=error:colorprim=bt2020:transfer=smpte2084:colormatrix=bt2020nc:hdr10=1:master-display=G(13250,34500)B(7500,3000)R(34000,16000)WP(15635,16450)L(10000000,1):max-cll=1009,103 -c:a aac"

var films = map[string]string{
	// Every channel has a tone of its own: 300, 500, 700, 60, 1100 and 1300 Hz in the order FL FR FC LFE SL SR.
	"tones.mkv": "-i {v:25:12} -f lavfi -i aevalsrc=exprs=0.4*sin(2*PI*300*t)|0.4*sin(2*PI*500*t)|0.4*sin(2*PI*700*t)|0.4*sin(2*PI*60*t)|0.4*sin(2*PI*1100*t)|0.4*sin(2*PI*1300*t):c=5.1(side):s=48000:d=12 -map 0:v -map 1:a -map 1:a -c:v libx264 -preset ultrafast -g 50 -c:a:0 ac3 -b:a:0 448k -c:a:1 dca -strict -2 -b:a:1 1411k -metadata:s:a:0 language=eng -metadata:s:a:1 language=ger",
	// HDR10, with what it was mastered on in its first keyframe, as encoders write it.
	"bright.mkv": hdr10,
	"bright.mp4": hdr10 + " -tag:v hvc1",

	// 23.976 fps, B-frames, closed groups of 2 s, index at the end, three subtitle tracks.
	"plain.mkv": "-i {v:24000/1001:40} -i {a:40} -i {srt} -i {ass} -map 0 -map 1 -map 2 -map 3 -map 2 -c:v libx264 -bf 3 -g 48 -keyint_min 48 -sc_threshold 0 -c:a aac -b:a 96k -c:s:0 srt -c:s:1 ass -c:s:2 webvtt -metadata:s:s:0 language=eng -metadata:s:s:1 language=spa -metadata:s:s:1 title=Signs",
	// 25 fps, open groups of pictures, two 5.1 tracks.
	"open.mkv": "-i {v:25:40} -i {b:40} -i {b:40} -map 0 -map 1 -map 2 -c:v libx264 -bf 3 -g 50 -keyint_min 50 -sc_threshold 0 -x264-params open-gop=1:b-adapt=0 -c:a aac -b:a 192k -metadata:s:a:0 language=eng -metadata:s:a:1 language=fra",
	// One keyframe in ten seconds.
	"long.mkv": "-i {v:24:50} -i {a:50} -map 0 -map 1 -c:v libx264 -bf 3 -g 240 -keyint_min 240 -sc_threshold 0 -c:a aac -b:a 96k",
	// The index in front.
	"front.mkv": "-i {v:25:40} -i {a:40} -map 0 -map 1 -c:v libx264 -bf 2 -g 50 -c:a aac -cues_to_front 1",
	// HEVC Main 10 with x265's usual open groups.
	"hevc.mkv": "-i {v:24000/1001:30} -i {b:30} -map 0 -map 1 -pix_fmt yuv420p10le -c:v libx265 -preset ultrafast -x265-params log-level=error:keyint=48:min-keyint=24:open-gop=1:bframes=4 -c:a aac -b:a 192k",
	"hdr.mkv":  "-i {v:24:12} -i {a:12} -map 0 -map 1 -pix_fmt yuv420p10le -c:v libx265 -preset ultrafast -x265-params log-level=error:keyint=48:colorprim=bt2020:transfer=smpte2084:colormatrix=bt2020nc -c:a aac",
	"ac3.mkv":  "-i {v:25:40} -i {b:40} -i {b:40} -map 0 -map 1 -map 2 -c:v libx264 -bf 2 -g 50 -keyint_min 50 -sc_threshold 0 -c:a:0 ac3 -b:a:0 384k -c:a:1 dca -strict -2 -metadata:s:a:0 language=eng",
	"tail.mp4": "-i {v:30000/1001:40} -i {a:40} -map 0 -map 1 -c:v libx264 -bf 3 -g 60 -keyint_min 60 -sc_threshold 0 -c:a aac -b:a 96k",
	"fast.mp4": "-i {v:25:40} -i {a:40} -i {srt} -map 0 -map 1 -map 2 -c:v libx264 -bf 3 -g 50 -c:a aac -c:s mov_text -movflags +faststart",
	"hev1.mp4": "-i {v:24:20} -i {a:20} -map 0 -map 1 -c:v libx265 -preset ultrafast -x265-params log-level=error:keyint=48:repeat-headers=1 -tag:v hev1 -c:a aac",
	// As heavy as a real film: about 6 Mbit/s.
	"heavy.mkv": "-i {v:24:20} -i {a:20} -map 0 -map 1 -vf scale=1280:720,noise=alls=12:allf=t -c:v libx264 -preset ultrafast -b:v 6M -maxrate 7M -bufsize 6M -bf 2 -g 96 -c:a aac",
	"heavy.mp4": "-i {v:24:20} -i {a:20} -map 0 -map 1 -vf scale=1280:720,noise=alls=12:allf=t -c:v libx264 -preset ultrafast -b:v 6M -maxrate 7M -bufsize 6M -bf 2 -g 96 -c:a aac",
	"old.avi":   "-i {v:25:20} -i {a:20} -map 0 -map 1 -c:v mpeg4 -vtag XVID -bf 0 -b:v 600k -c:a libmp3lame -b:a 128k",
	// What a Blu-ray's copy holds: DTS, AC-3 in another language, a commentary, TrueHD, text and
	// picture subtitles, chapters.
	"disc.mkv": "-i {v:25:30} -i {b:30} -i {srt} -i {sup} -i {meta} -map_metadata 4 -map_chapters 4 -map 0 -map 1 -map 1 -map 1 -map 1 -map 2 -map 2 -map 3" +
		" -c:v libx264 -preset ultrafast -g 50 -c:a:0 dca -strict -2 -c:a:1 ac3 -c:a:2 ac3 -c:a:3 truehd -c:s:0 srt -c:s:1 srt -c:s:2 copy" +
		" -metadata:s:a:0 language=eng -metadata:s:a:1 language=ger -metadata:s:a:2 language=eng -metadata:s:a:3 language=fre" +
		" -metadata:s:s:0 language=eng -metadata:s:s:1 language=eng -metadata:s:s:2 language=ger" +
		" -disposition:a:0 default -disposition:a:1 0 -disposition:a:2 comment -disposition:a:3 0 -disposition:s:0 0 -disposition:s:1 hearing_impaired -disposition:s:2 forced",
	// The same in an MP4 and a transport stream, with what they can carry.
	"disc.mp4": "-i {v:25:20} -i {b:20} -i {srt} -map 0 -map 1 -map 1 -map 2 -c:v libx264 -preset ultrafast -g 50 -c:a:0 ac3 -c:a:1 aac -c:s mov_text -metadata:s:a:0 language=eng -metadata:s:a:1 language=ger -metadata:s:s:0 language=spa",
	"disc.ts":  "-i {v:25:20} -i {b:20} -map 0 -map 1 -map 1 -c:v mpeg2video -g 25 -c:a:0 ac3 -c:a:1 mp2 -ac:a:1 2 -metadata:s:a:0 language=eng -metadata:s:a:1 language=ger",
	// Picture subtitles and nothing between the track list and the tags, to be written anew by a test.
	"packed.mkv": "-i {v:25:10} -i {a:10} -i {sup} -map 0 -map 1 -map 2 -c:v libx264 -preset ultrafast -g 50 -c:a aac -c:s copy",
	// What the TV's reader of AVI and of transport streams does not take: a name, and kinds of sound.
	"mpeg2.mp4": "-i {v:25:10} -i {a:10} -map 0 -map 1 -c:v mpeg2video -g 25 -c:a aac",
	"mp4v.avi":  "-i {v:25:10} -i {a:10} -map 0 -map 1 -c:v mpeg4 -vtag MP4V -c:a libmp3lame",
	"eac3.avi":  "-i {v:25:10} -i {a:10} -map 0 -map 1 -c:v mpeg4 -vtag XVID -c:a eac3",
	"dts.ts":    "-i {v:25:10} -i {b:10} -map 0 -map 1 -c:v libx264 -preset ultrafast -c:a dca -strict -2",
	"dtsac3.ts": "-i {v:25:10} -i {b:10} -map 0 -map 1 -map 1 -c:v libx264 -preset ultrafast -c:a:0 dca -strict -2 -c:a:1 ac3",
	"truehd.ts": "-i {v:25:10} -i {b:10} -map 0 -map 1 -c:v libx264 -preset ultrafast -c:a truehd -strict -2",
	"disc.m2ts": "-i {v:25:10} -i {b:10} -map 0 -map 1 -c:v libx264 -preset ultrafast -c:a ac3",
}

const srt = `1
00:00:01,000 --> 00:00:03,500
<i>First</i> line & more

2
00:00:03,800 --> 00:00:04,900
<font color="#ff0000">Red</font> <script>alert(1)</script>

3
00:00:06,500 --> 00:00:09,200
A line across a cut

4
00:00:21,000 --> 00:00:22,000
{\an8}At the top
`

// sup is a PGS stream that shows nothing: at two seconds the screen is cleared.
var sup = "PG\x00\x02\xbf\x20\x00\x00\x00\x00\x16\x00\x0b\x07\x80\x04\x38\x10\x00\x00\x80\x00\x00\x00" +
	"PG\x00\x02\xbf\x20\x00\x00\x00\x00\x80\x00\x00"

const chapters = `;FFMETADATA1
[CHAPTER]
TIMEBASE=1/1000
START=0
END=20000
title=The film
[CHAPTER]
TIMEBASE=1/1000
START=20000
END=30000
title=End Credits
`

const ass = `[Script Info]
ScriptType: v4.00+

[V4+ Styles]
Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding
Style: Default,Arial,16,&Hffffff,&Hffffff,&H0,&H0,0,0,0,0,100,100,0,0,1,1,0,2,10,10,10,0

[Events]
Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text
Dialogue: 0,0:00:02.00,0:00:04.00,Default,,0,0,0,,{\i1}Styled{\i0}, with a comma\Nand a second line
Dialogue: 0,0:00:10.00,0:00:12.00,Default,,0,0,0,,{\p1}m 0 0 l 10 10{\p0}
`

// film returns the path of a fixture, making it on first use.
func film(t testing.TB, name string) string {
	t.Helper()
	made.Lock()
	defer made.Unlock()
	if err := fixture(name); err != nil {
		t.Fatalf("making %s: %v", name, err)
	}
	return filepath.Join(made.dir, name)
}

func fixture(name string) error {
	err, ok := made.done[name]
	if !ok {
		path := filepath.Join(made.dir, name)
		if seen, blind := strings.CutPrefix(name, "blind-"); !blind {
			err = generate(name, path)
		} else if err = fixture(seen); err == nil {
			err = unindexed(filepath.Join(made.dir, seen), path)
		}
		made.done[name] = err
	}
	return err
}

// unindexed is the same film written to a pipe: no index, no length. The very same pictures, copied: encoded once more they
// are not the same to the last pixel on every processor.
func unindexed(from, to string) error {
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	defer out.Close()
	var stderr strings.Builder
	c := exec.Command("ffmpeg", "-v", "error", "-nostdin", "-i", from, "-map", "0", "-c", "copy", "-f", "matroska", "pipe:1")
	c.Stdout, c.Stderr = struct{ io.Writer }{out}, &stderr // hide that it is a file
	if err := c.Run(); err != nil {
		return fmt.Errorf("%w: %s", err, stderr.String())
	}
	return nil
}

func generate(name, path string) error {
	for n, s := range map[string]string{"s.srt": srt, "s.ass": ass, "s.sup": sup, "chapters.txt": chapters} {
		if err := os.WriteFile(filepath.Join(made.dir, n), []byte(s), 0o600); err != nil {
			return err
		}
	}
	recipe := films[name]
	args := []string{"-hide_banner", "-loglevel", "error", "-y", "-nostdin"}
	for _, a := range strings.Fields(recipe) {
		var rate string
		var secs int
		switch {
		case strings.HasPrefix(a, "{v:"):
			x := strings.Split(strings.Trim(a, "{}"), ":")
			rate = x[1]
			fmt.Sscan(x[2], &secs)
			args = append(args[:len(args)-1], "-f", "lavfi", "-i", fmt.Sprintf(pictureIn, rate, secs))
		case strings.HasPrefix(a, "{a:"), strings.HasPrefix(a, "{b:"):
			fmt.Sscan(strings.Trim(a[3:], "}"), &secs)
			src := stereo
			if a[1] == 'b' {
				src = surround
			}
			args = append(args[:len(args)-1], "-f", "lavfi", "-i", fmt.Sprintf(src, secs))
		case a == "{srt}":
			args = append(args, filepath.Join(made.dir, "s.srt"))
		case a == "{ass}":
			args = append(args, filepath.Join(made.dir, "s.ass"))
		case a == "{sup}":
			args = append(args, filepath.Join(made.dir, "s.sup"))
		case a == "{meta}":
			args = append(args, filepath.Join(made.dir, "chapters.txt"))
		default:
			args = append(args, a)
		}
	}
	if !strings.Contains(recipe, "pix_fmt") {
		args = append(args, "-pix_fmt", "yuv420p")
	}
	var stderr strings.Builder
	c := exec.Command("ffmpeg", append(args, path)...)
	c.Stderr = &stderr
	if err := c.Run(); err != nil {
		return fmt.Errorf("%w: %s", err, stderr.String())
	}
	if strings.HasPrefix(name, "heavy") { // twenty seconds, six times over
		once := filepath.Join(filepath.Dir(path), "once-"+name)
		if err := os.Rename(path, once); err != nil {
			return err
		}
		return exec.Command("ffmpeg", "-v", "error", "-stream_loop", "5", "-i", once, "-map", "0", "-c", "copy", path).Run()
	}
	return nil
}

// ---- a provider ----

// provider serves local files the way the real one does: a wait before the
// first byte, a steady rate, and one connection at a time.
type provider struct {
	path    string
	latency time.Duration
	rate    int // bytes per second, 0 for no limit

	mu     sync.Mutex
	open   int
	opens  []int64
	over   int // times a second connection was open
	fail   func(n int, from int64) error
	grow   int64 // pretend the file is this much longer
	broken int64 // cut connections after this many bytes
	of     int   // which file it says it hands out (model.Range.File)

	served atomic.Int64 // bytes handed out
}

func (p *provider) OpenLive(context.Context, model.SourceID) (io.ReadCloser, error) {
	return nil, errors.New("not here")
}

func (p *provider) OpenCatchup(context.Context, model.SourceID, time.Time, time.Duration) (io.ReadCloser, error) {
	return nil, errors.New("not here")
}

func (p *provider) OpenFilm(ctx context.Context, _ model.SourceID, _ string, from int64) (*model.Range, error) {
	p.mu.Lock()
	p.open++
	if p.open > 1 {
		p.over++
	}
	p.opens = append(p.opens, from)
	n, fail, grow, broken, of := len(p.opens), p.fail, p.grow, p.broken, p.of
	p.mu.Unlock()
	release := sync.OnceFunc(func() { p.mu.Lock(); p.open--; p.mu.Unlock() })
	select {
	case <-time.After(p.latency):
	case <-ctx.Done():
		release()
		return nil, ctx.Err()
	}
	if fail != nil {
		if err := fail(n, from); err != nil {
			release()
			return nil, err
		}
	}
	f, err := os.Open(p.path)
	if err != nil {
		release()
		return nil, err
	}
	st, err := f.Stat()
	if err != nil {
		release()
		return nil, err
	}
	if _, err := f.Seek(from, io.SeekStart); err != nil {
		release()
		return nil, err
	}
	return &model.Range{Start: from, Total: st.Size() + grow, Type: "video/x-matroska", File: of,
		Body: &slow{ctx: ctx, f: f, rate: p.rate, start: time.Now(), done: release, cut: broken, served: &p.served}}, nil
}

func (p *provider) seen() (opens []int64, over int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]int64{}, p.opens...), p.over
}

type slow struct {
	ctx   context.Context
	f     *os.File
	rate  int
	start time.Time
	sent  int64
	done  func()
	cut   int64

	served *atomic.Int64
}

func (s *slow) Read(p []byte) (int, error) {
	if s.ctx.Err() != nil {
		return 0, s.ctx.Err()
	}
	if s.cut > 0 && s.sent >= s.cut {
		return 0, errors.New("connection reset")
	}
	if s.rate > 0 {
		p = p[:min(len(p), 32<<10)]
		due := s.start.Add(time.Duration(float64(s.sent+int64(len(p))) / float64(s.rate) * float64(time.Second)))
		select {
		case <-time.After(time.Until(due)):
		case <-s.ctx.Done():
			return 0, s.ctx.Err()
		}
	}
	n, err := s.f.Read(p)
	s.sent += int64(n)
	s.served.Add(int64(n))
	return n, err
}

func (s *slow) Close() error { s.done(); return s.f.Close() }

// ---- a line ----

// line grants and revokes like internal/line does, and counts.
type line struct {
	mu      sync.Mutex
	busy    error
	current *grant
	asked   []model.Priority
	live    atomic.Int32
	most    atomic.Int32
}

type grant struct {
	l    *line
	gone chan struct{}
	once sync.Once
	back sync.Once
}

func (g *grant) ID() string               { return "g" }
func (g *grant) Revoked() <-chan struct{} { return g.gone }
func (g *grant) Reason() string           { return "someone else needs it" }
func (g *grant) Release()                 { g.back.Do(func() { g.l.live.Add(-1) }) }
func (g *grant) revoke()                  { g.once.Do(func() { close(g.gone) }) }
func (l *line) claim(p model.Priority) (model.Grant, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.asked = append(l.asked, p)
	if l.busy != nil {
		return nil, l.busy
	}
	n := l.live.Add(1)
	l.most.Store(max(l.most.Load(), n))
	g := &grant{l: l, gone: make(chan struct{})}
	l.current = g
	return g, nil
}

// times is how often the line was asked for.
func (l *line) times() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.asked)
}

func (l *line) take(busy error) {
	l.mu.Lock()
	l.busy = busy
	g := l.current
	l.mu.Unlock()
	if g != nil && busy != nil {
		g.revoke()
	}
}

// ---- small helpers ----

const src = model.SourceID("movie:7")

func newStore(t testing.TB, opt Options) *Store {
	t.Helper()
	if opt.Dir == "" {
		opt.Dir = t.TempDir()
	}
	s, err := New(opt)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}

// until waits for a condition that other goroutines bring about.
func until(t testing.TB, what string, ok func() bool) {
	t.Helper()
	end := time.Now().Add(20 * time.Second)
	for !ok() {
		if time.Now().After(end) {
			t.Fatalf("never happened: %s", what)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func openFilm(t testing.TB, name string, ext string) (*Reader, *provider) {
	t.Helper()
	p := &provider{path: film(t, name)}
	s := newStore(t, Options{Upstream: p})
	l := &line{}
	r, err := s.Open(t.Context(), src, ext, l.claim)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	return r.(*Reader), p
}
