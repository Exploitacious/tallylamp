package media

import (
	"context"
	"fmt"
	"image"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/cmd/fakepanel/art"
)

// LiveSpec is one live picture.
type LiveSpec struct {
	StreamID   int
	Name       string // drawn large on the picture
	Detail     string // a small line under the name
	W, H, FPS  int
	GOP        float64 // seconds
	Codec      string  // "h264", "hevc" or "mpeg2"
	Audio      string  // "aac", "ac3" or "mp2"
	Interlaced bool
	BFrames    int
	Kbps       int
	HLG        bool // HDR as broadcasters send it; HEVC only
	// Breaks makes the sound 5.1, each channel with a tone of its own, and every second stretch of this
	// length stereo.
	Breaks time.Duration
	// Langs are the languages of its sound tracks. Those after the first are stereo AAC; without any there is one
	// track that says nothing about its language.
	Langs []string
	Said  string // words to read along (SaidCaptions and so on), of a picture in H.264
	Radio bool   // sound only
	Twin  bool   // the same picture once more, small, as a second one in the stream
}

// ptsWrap is where a 33-bit 90 kHz clock wraps, in seconds.
const ptsWrap = float64(1<<33) / 90000

// Live generates a channel as MPEG-TS whose first frame shows the moment from.
// It runs as fast as it is read: the caller paces it. A positive length ends
// the stream there (catch-up); zero runs until closed. Timestamps follow the
// wall clock, so two openings of a channel carry continuous timestamps, as a
// provider's do.
func (g *Generator) Live(ctx context.Context, s LiveSpec, kind Kind, from time.Time, length time.Duration) (io.ReadCloser, error) {
	bg, err := g.still(fmt.Sprintf("live/%s/%s/%dx%d", s.Name, s.Detail, s.W, s.H), func() image.Image {
		return art.LiveBackground(s.Name, s.Detail, s.W, s.H)
	})
	if err != nil {
		return nil, err
	}
	sprite, err := g.sprite(max(s.H/8, 32))
	if err != nil {
		return nil, err
	}
	inFPS := s.FPS
	if s.Interlaced {
		inFPS *= 2 // two fields make a frame
	}
	beacon := &strip{kind: kind, id: s.StreamID, offset: float64(from.UnixMilli()) / 100, fps: inFPS, frames: -1}
	p, err := g.start(ctx, g.liveArgs(s, inFPS, from, length, bg, sprite), beacon)
	if err != nil {
		return nil, err
	}
	if s.Breaks > 0 {
		return newSplice(p, s.Codec, s.Audio, s.Breaks), nil
	}
	if s.Said != "" {
		return newSaid(p, s, from), nil
	}
	return p, nil
}

func (g *Generator) liveArgs(s LiveSpec, inFPS int, from time.Time, length time.Duration, bg, sprite string) []string {
	unix := float64(from.UnixMilli()) / 1000
	gop := max(int(math.Round(s.GOP*float64(s.FPS))), 1)

	graph := []string{
		fmt.Sprintf(`%s[bg];%s[dot];[bg][dot]overlay=x='(W-w)*(0.5+0.42*sin(t*0.7+%d))':y='H*0.2+H*0.1*sin(t*1.3)':eval=frame`,
			held(0, "yuv420p", inFPS), held(1, "yuva420p", inFPS), s.StreamID%7),
		"noise=c0s=4:c0f=t[under]",
	}
	top := []string{
		overlayStrip("under", 3, s.W, s.H),
		g.clock(from.Unix(), s.H),
		g.counter(int(math.Mod(unix, 86400)*float64(inFPS)), rateLabel(s), s.H),
	}
	if s.Interlaced {
		top = append(top, "interlace=lowpass=off")
	}
	filter := strings.Join(graph, ",") + ";" + strings.Join(top, ",") + "[v]"

	if s.Twin {
		filter = strings.TrimSuffix(filter, "[v]") + ",split[v][whole];[whole]scale=320:180[w]"
	}

	sound := fmt.Sprintf("sine=frequency=%d:beep_factor=4:sample_rate=48000", 220+20*(s.StreamID%24))
	if s.Breaks > 0 {
		sound = "aevalsrc=exprs=" + tones() + ":c=5.1:s=48000"
	}
	args := []string{
		"-hide_banner", "-loglevel", "error",
		"-i", bg, "-i", sprite,
		"-f", "lavfi", "-i", sound,
	}
	args = append(args, stripInput(inFPS, "pipe:0")...)
	args = append(args, "-filter_complex_threads", "2", "-filter_complex", filter, "-map", "[v]")
	if s.Twin {
		args = append(args, "-map", "[w]")
	}
	args = append(args, "-map", "2:a")
	rate := []string{
		"-crf", "23", "-maxrate", strconv.Itoa(s.Kbps) + "k", "-bufsize", strconv.Itoa(2*s.Kbps) + "k",
		"-pix_fmt", "yuv420p",
	}
	switch s.Codec {
	case "mpeg2":
		args = append(args, "-c:v", "mpeg2video", "-g", strconv.Itoa(gop), "-bf", strconv.Itoa(s.BFrames), "-pix_fmt", "yuv420p",
			"-b:v", strconv.Itoa(s.Kbps)+"k", "-maxrate", strconv.Itoa(2*s.Kbps)+"k", "-bufsize", strconv.Itoa(s.Kbps/2)+"k")
		if s.Interlaced {
			args = append(args, "-flags", "+ildct+ilme")
		}
	case "hevc":
		params := fmt.Sprintf("keyint=%d:min-keyint=%d:scenecut=0:bframes=%d:log-level=error", gop, gop, s.BFrames)
		if s.HLG {
			params += ":colorprim=bt2020:transfer=arib-std-b67:colormatrix=bt2020nc"
			rate[len(rate)-1] = "yuv420p10le"
		}
		args = append(args, "-c:v", "libx265", "-preset", "ultrafast", "-x265-params", params)
		args = append(args, rate...)
	default:
		args = append(args, "-c:v", "libx264", "-preset", "ultrafast", "-threads", "4",
			"-g", strconv.Itoa(gop), "-keyint_min", strconv.Itoa(gop), "-sc_threshold", "0",
			"-bf", strconv.Itoa(s.BFrames))
		args = append(args, rate...)
		if s.Interlaced {
			args = append(args, "-flags", "+ildct+ilme", "-x264-params", "tff=1")
		}
	}
	switch {
	case s.Breaks > 0:
		args = append(args, "-map", "2:a", "-c:a", s.Audio, "-b:a:0", "384k", "-ac:a:0", "6", "-b:a:1", "192k", "-filter:a:1", "pan=stereo|c0=c0|c1=c1", "-pes_payload_size", "0")
	case s.Audio == "ac3":
		args = append(args, "-c:a:0", "ac3", "-b:a:0", "384k", "-ac:a:0", "6")
	case s.Audio == "mp2":
		args = append(args, "-c:a:0", "mp2", "-b:a:0", "192k", "-ac:a:0", "2")
	default:
		args = append(args, "-c:a", "aac", "-b:a", "128k", "-ac", "2")
	}
	for i, lang := range s.Langs {
		if i > 0 {
			n := strconv.Itoa(i)
			args = append(args, "-map", "2:a", "-c:a:"+n, "aac", "-b:a:"+n, "128k", "-ac:a:"+n, "2")
		}
		args = append(args, "-metadata:s:a:"+strconv.Itoa(i), "language="+lang)
	}
	if s.Radio {
		args = []string{"-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", sound, "-map", "0:a", "-c:a", "aac", "-b:a", "128k", "-ac", "2"}
	}
	if length > 0 {
		args = append(args, "-t", strconv.FormatFloat(length.Seconds(), 'f', 3, 64))
	}
	return append(args,
		"-output_ts_offset", strconv.FormatFloat(math.Mod(unix, ptsWrap), 'f', 3, 64),
		"-f", "mpegts", "-muxdelay", "0", "-muxpreload", "0",
		"-mpegts_flags", "+resend_headers", "-flush_packets", "1", "pipe:1")
}

// held turns a still input into video by repeating its one decoded frame,
// which costs a third of decoding the picture again for every frame.
func held(input int, pixels string, fps int) string {
	return fmt.Sprintf("[%d:v]format=%s,loop=loop=-1:size=1,setpts=N/(%d*TB),fps=%d", input, pixels, fps, fps)
}

// clock burns the wall-clock time of each frame into the top right corner.
func (g *Generator) clock(unix int64, h int) string {
	return fmt.Sprintf(`drawtext=fontfile=%s:fontsize=%d:fontcolor=white:box=1:boxcolor=black@0.45:boxborderw=%d:x=w-tw-h/20:y=h/20:text='%%{pts\:localtime\:%d\:%%T}'`,
		g.font("mono.ttf"), h/14, h/90, unix)
}

func rateLabel(s LiveSpec) string {
	if s.Interlaced {
		return fmt.Sprintf("%di", s.FPS)
	}
	return fmt.Sprintf("%dp", s.FPS)
}

// counter burns a frame number that keeps counting across reconnects (fields
// for an interlaced picture).
func (g *Generator) counter(first int, rate string, h int) string {
	return fmt.Sprintf(`drawtext=fontfile=%s:fontsize=%d:fontcolor=white@0.8:x=h/20:y=h/20:text='frame %%{eif\:n+%d\:d}  %s'`,
		g.font("mono.ttf"), h/28, first, rate)
}
