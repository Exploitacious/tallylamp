package media

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/cmd/fakepanel/art"
)

// Reel is one generated film file. Every film and episode in the catalog plays
// one of a few dozen reels.
type Reel struct {
	ID       int
	Ext      string // "mp4", "mkv", "avi"
	Layout   string // "mp4" (index at the end), "faststart", "mkv", "avi"
	W, H     int
	FPS      int
	Video    string // "h264", "hevc", "mpeg4"
	Audio    string // "aac", "ac3", "mp3"
	Channels int
	Dubs     []string // audio track languages
	Subs     []string // text subtitle languages
	Kbps     int
	Duration time.Duration
	HDR      bool   // HDR10
	Tones    bool   // every channel has a tone of its own
	For      string // only for rows that ask for it by this name
}

// Name is what the picture calls itself.
func (r Reel) Name() string { return fmt.Sprintf("Reel %02d", r.ID) }

// reelVersion changes when the files would come out differently.
const reelVersion = 6

// Reels lists the film files. Fast reels are short and small, for tests.
func Reels(fast bool) []Reel {
	type kind struct {
		n      int
		ext    string
		layout string
		r      Reel
	}
	subs := []string{"eng", "fre", "ger", "spa"}
	dubs := []string{"eng", "fre"}
	kinds := []kind{
		{7, "mp4", "mp4", Reel{W: 854, H: 480, Video: "h264", Audio: "aac", Channels: 2, Kbps: 900}},
		{6, "mp4", "faststart", Reel{W: 1280, H: 720, Video: "h264", Audio: "aac", Channels: 2, Kbps: 1600}},
		{1, "mp4", "faststart", Reel{W: 1920, H: 1080, Video: "h264", Audio: "aac", Channels: 6, Kbps: 2600}},
		{8, "mkv", "mkv", Reel{W: 1280, H: 720, Video: "h264", Audio: "aac", Channels: 2, Kbps: 1500, Dubs: dubs, Subs: subs}},
		{3, "mkv", "mkv", Reel{W: 1280, H: 720, Video: "hevc", Audio: "aac", Channels: 6, Kbps: 1800, Subs: subs}},
		{2, "mkv", "mkv", Reel{W: 1280, H: 720, Video: "h264", Audio: "ac3", Channels: 6, Kbps: 1600, Subs: subs[:2]}},
		{3, "avi", "avi", Reel{W: 720, H: 480, Video: "mpeg4", Audio: "mp3", Channels: 2, Kbps: 1200}},
	}
	minutes := []int{6, 2, 9, 4, 12, 3, 7, 5, 11, 2, 8, 4}
	fastCount := []int{2, 2, 0, 2, 2, 1, 1}
	var out []Reel
	for i, k := range kinds {
		n := k.n
		if fast {
			n = fastCount[i]
		}
		for range n {
			r := k.r
			r.ID, r.Ext, r.Layout, r.FPS = len(out)+1, k.ext, k.layout, 24
			r.Duration = time.Duration(minutes[len(out)%len(minutes)]) * time.Minute
			if r.Video == "hevc" {
				r.Duration = 3 * time.Minute
			}
			if fast {
				r.W, r.H, r.Kbps = 640, 360, 700
				r.Duration = time.Duration(120+15*(len(out)%3)) * time.Second
			}
			out = append(out, r)
		}
	}
	// Made for The Glass Harbor (catalog.showCopies): real 4K and Full HD, few pictures a second and
	// short, so that they are quick to make. The channels hold 300, 500, 700, 60, 1100 and 1300 Hz.
	return append(out,
		Reel{ID: len(out) + 1, For: "hdr", Ext: "mkv", Layout: "mkv", W: 3840, H: 1600, FPS: 8, Video: "hevc", HDR: true, Audio: "ac3", Channels: 6, Tones: true, Dubs: []string{"eng"}, Subs: []string{"eng", "ger", "spa"}, Kbps: 6000, Duration: 64 * time.Second},
		Reel{ID: len(out) + 2, For: "full", Ext: "mkv", Layout: "mkv", W: 1920, H: 1080, FPS: 12, Video: "h264", Audio: "aac", Channels: 6, Tones: true, Dubs: []string{"eng"}, Subs: []string{"ger", "eng", "fre"}, Kbps: 2500, Duration: 64 * time.Second},
		Reel{ID: len(out) + 3, For: "german", Ext: "mkv", Layout: "mkv", W: 1920, H: 1080, FPS: 12, Video: "h264", Audio: "aac", Channels: 2, Dubs: []string{"ger"}, Subs: []string{"ger"}, Kbps: 2500, Duration: 64 * time.Second},
		// And for what is labelled English and is not (catalog.foreign).
		Reel{ID: len(out) + 4, For: "korean", Ext: "mkv", Layout: "mkv", W: 1280, H: 720, FPS: 12, Video: "h264", Audio: "aac", Channels: 2, Dubs: []string{"kor"}, Kbps: 1500, Duration: 64 * time.Second},
		Reel{ID: len(out) + 5, For: "turkish", Ext: "mkv", Layout: "mkv", W: 1280, H: 720, FPS: 12, Video: "h264", Audio: "aac", Channels: 2, Dubs: []string{"tur"}, Subs: []string{"eng", "spa"}, Kbps: 1500, Duration: 64 * time.Second},
		// A film of 2 minutes, and another movie of 8 under its name, with a better picture (catalog.odd).
		// They are long enough to be told apart by length, and short or coarse enough to be quick to make.
		Reel{ID: len(out) + 6, For: "feature", Ext: "mkv", Layout: "mkv", W: 640, H: 360, FPS: 8, Video: "h264", Audio: "aac", Channels: 2, Dubs: []string{"eng"}, Kbps: 700, Duration: 2 * time.Minute},
		Reel{ID: len(out) + 7, For: "stranger", Ext: "mkv", Layout: "mkv", W: 1280, H: 720, FPS: 4, Video: "h264", Audio: "aac", Channels: 2, Dubs: []string{"eng"}, Kbps: 900, Duration: 8 * time.Minute})
}

// Path is where a reel is cached, generating it first if need be. Generation is
// shared: two callers wait for one ffmpeg.
func (g *Generator) Path(ctx context.Context, r Reel) (string, error) {
	path := filepath.Join(g.Dir, "film", fmt.Sprintf("v%d-%02d-%dx%d-%ds.%s", reelVersion, r.ID, r.W, r.H, int(r.Duration.Seconds()), r.Ext))
	defer g.once(path)()
	if _, err := os.Stat(path); err == nil {
		return path, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("check cached reel: %w", err)
	}
	select {
	case encoders <- struct{}{}:
		defer func() { <-encoders }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	work, err := os.MkdirTemp(filepath.Join(g.Dir, "film"), "work-*")
	if err != nil {
		return "", fmt.Errorf("make reel work directory: %w", err)
	}
	defer os.RemoveAll(work)

	out := filepath.Join(work, "reel."+r.Ext)
	args, err := g.reelArgs(r, work, out)
	if err != nil {
		return "", err
	}
	beacon := &strip{kind: KindFile, id: r.ID, fps: r.FPS, frames: int(r.Duration.Seconds())*r.FPS + r.FPS}
	p, err := g.start(ctx, args, beacon)
	if err != nil {
		return "", err
	}
	defer p.Close()
	if _, err := io.Copy(io.Discard, p); err != nil {
		return "", fmt.Errorf("generate %s: %w", r.Name(), err)
	}
	if err := os.Rename(out, path); err != nil {
		return "", fmt.Errorf("cache %s: %w", r.Name(), err)
	}
	return path, nil
}

const (
	sceneSeconds = 15
	sceneCount   = 6
)

func (g *Generator) reelArgs(r Reel, work, out string) ([]string, error) {
	var scenes []string
	for i := range sceneCount {
		p, err := g.still(fmt.Sprintf("reel/%d/%d/%dx%d", r.ID, i, r.W, r.H), func() image.Image {
			return art.ReelScene(r.Name(), i, r.W, r.H)
		})
		if err != nil {
			return nil, err
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			return nil, err
		}
		scenes = append(scenes, abs)
	}
	seconds := int(r.Duration.Seconds())
	var list strings.Builder
	list.WriteString("ffconcat version 1.0\n")
	last := ""
	for i := 0; i*sceneSeconds < seconds; i++ {
		last = strings.ReplaceAll(scenes[i%len(scenes)], "'", `'\''`)
		fmt.Fprintf(&list, "file '%s'\nduration %d\n", last, sceneSeconds)
	}
	fmt.Fprintf(&list, "file '%s'\n", last) // the concat demuxer needs the end frame
	listPath := filepath.Join(work, "scenes.txt")
	if err := os.WriteFile(listPath, []byte(list.String()), 0o644); err != nil {
		return nil, fmt.Errorf("write scene list: %w", err)
	}
	sprite, err := g.sprite(max(r.H/9, 32))
	if err != nil {
		return nil, err
	}

	args := []string{
		"-hide_banner", "-loglevel", "error", "-y",
		"-f", "concat", "-safe", "0", "-i", listPath,
		"-i", sprite,
	}
	dubs := r.Dubs
	if len(dubs) == 0 {
		dubs = []string{"eng"}
	}
	for i := range dubs {
		if r.Tones {
			args = append(args, "-f", "lavfi", "-i", fmt.Sprintf("aevalsrc=exprs=%s:c=5.1:s=48000:d=%d", tones(), seconds))
			continue
		}
		args = append(args, "-f", "lavfi", "-i",
			fmt.Sprintf("sine=frequency=%d:beep_factor=4:sample_rate=48000:duration=%d", 260+110*i+8*r.ID, seconds))
	}
	for _, lang := range r.Subs {
		p := filepath.Join(work, lang+".srt")
		if err := os.WriteFile(p, []byte(srt(lang, seconds)), 0o644); err != nil {
			return nil, fmt.Errorf("write subtitles: %w", err)
		}
		args = append(args, "-i", p)
	}

	// The beacon strip is the last input.
	beaconInput := 2 + len(dubs) + len(r.Subs)
	args = append(args, stripInput(r.FPS, "pipe:0")...)

	bar := r.H * 11 / 100
	graph := []string{
		fmt.Sprintf(`[0:v]fps=%d,format=yuv420p[bg];%s[dot];[bg][dot]overlay=x='(W-w)*(0.5+0.4*sin(t*0.5+%d))':y='H*0.35+H*0.2*cos(t*0.9)':eval=frame`,
			r.FPS, held(1, "yuva420p", r.FPS), r.ID),
		"noise=c0s=4:c0f=t[under];" + overlayStrip("under", beaconInput, r.W, r.H),
		fmt.Sprintf(`drawtext=fontfile=%s:fontsize=%d:fontcolor=white:x=w-tw-w/20:y=%d:text='%%{pts\:hms}'`, g.font("mono.ttf"), r.H/16, r.H-bar-r.H/10),
		fmt.Sprintf(`drawtext=fontfile=%s:fontsize=%d:fontcolor=white@0.85:x=w/20:y=%d:text='%s   frame %%{eif\:n\:d}'`, g.font("bold.ttf"), r.H/24, bar/3, r.Name()),
	}
	args = append(args, "-filter_complex_threads", "2", "-filter_complex", strings.Join(graph, ",")+"[v]", "-map", "[v]")
	for i := range dubs {
		args = append(args, "-map", fmt.Sprintf("%d:a", 2+i))
	}
	for i := range r.Subs {
		args = append(args, "-map", fmt.Sprintf("%d:s", 2+len(dubs)+i))
	}

	k := strconv.Itoa(r.Kbps) + "k"
	switch r.Video {
	case "hevc":
		args = append(args, "-c:v", "libx265", "-preset", "ultrafast", "-pix_fmt", "yuv420p10le", "-profile:v", "main10",
			"-x265-params", hevcParams(r), "-crf", "24", "-maxrate", k, "-bufsize", k, "-tag:v", "hvc1")
	case "mpeg4":
		args = append(args, "-c:v", "mpeg4", "-pix_fmt", "yuv420p", "-g", "48", "-bf", "2", "-b:v", k, "-vtag", "xvid")
	default:
		args = append(args, "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-threads", "6",
			"-g", strconv.Itoa(2*r.FPS), "-keyint_min", strconv.Itoa(2*r.FPS), "-sc_threshold", "0", "-bf", "2",
			"-crf", "22", "-maxrate", k, "-bufsize", k)
	}
	switch r.Audio {
	case "ac3":
		args = append(args, "-c:a", "ac3", "-b:a", "256k")
	case "mp3":
		args = append(args, "-c:a", "libmp3lame", "-b:a", "128k")
	default:
		args = append(args, "-c:a", "aac", "-b:a", "128k")
	}
	args = append(args, "-ac", strconv.Itoa(r.Channels))
	for i, lang := range dubs {
		args = append(args, fmt.Sprintf("-metadata:s:a:%d", i), "language="+lang)
	}
	if len(r.Subs) > 0 {
		args = append(args, "-c:s", "srt")
		for i, lang := range r.Subs {
			args = append(args, fmt.Sprintf("-metadata:s:s:%d", i), "language="+lang)
		}
	}
	if r.Layout == "faststart" {
		args = append(args, "-movflags", "+faststart")
	}
	return append(args, "-t", strconv.Itoa(seconds), out), nil
}

// tones gives front left and right, center, deep effects and the two behind 300, 500, 700, 60, 1100 and
// 1300 Hz.
func tones() string {
	var each []string
	for _, hz := range []int{300, 500, 700, 60, 1100, 1300} {
		each = append(each, fmt.Sprintf("0.25*sin(2*PI*%d*t)", hz))
	}
	return "'" + strings.Join(each, "|") + "'"
}

func hevcParams(r Reel) string {
	key := strconv.Itoa(2 * r.FPS)
	p := "keyint=" + key + ":min-keyint=" + key + ":log-level=error"
	if r.HDR {
		p += ":colorprim=bt2020:transfer=smpte2084:colormatrix=bt2020nc:hdr10=1:master-display=G(13250,34500)B(7500,3000)R(34000,16000)WP(15635,16450)L(10000000,1):max-cll=1000,100"
	}
	return p
}

// srt writes a cue every four seconds that says when it is, so a test can check
// that text and picture agree.
func srt(lang string, seconds int) string {
	words := map[string]string{"eng": "English line", "fre": "Ligne française", "ger": "Deutsche Zeile", "spa": "Línea en español"}
	stamp := func(s int) string { return fmt.Sprintf("%02d:%02d:%02d,000", s/3600, s/60%60, s%60) }
	var b strings.Builder
	for i, at := 1, 1; at+3 <= seconds; i, at = i+1, at+4 {
		fmt.Fprintf(&b, "%d\n%s --> %s\n%s at %02d:%02d\n\n", i, stamp(at), stamp(at+3), words[lang], at/60, at%60)
	}
	return b.String()
}
