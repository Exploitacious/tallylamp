package film

import (
	"context"
	"fmt"
	"math"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/Exploitacious/tallylamp/internal/media/ff"
	"github.com/Exploitacious/tallylamp/internal/media/mp4"
)

// encoder is what this machine can encode H.264 with, found by trying.
type encoder struct {
	once sync.Once
	mu   sync.Mutex
	gpu  bool
	cpu  bool
	fell int // films the graphics card failed on
}

// find tries the graphics card and the processor. It runs once; whoever comes
// before it is done waits.
func (s *Store) find() *encoder {
	e := &s.enc
	e.once.Do(func() {
		try := func(args ...string) bool {
			ctx, cancel := context.WithTimeout(s.ctx, 15*time.Second)
			defer cancel()
			p, err := spawn(ctx, nil, "", s.opt.FFmpeg, append([]string{"-hide_banner", "-nostdin", "-loglevel", "error"}, args...)...)
			if err != nil {
				s.log.Debug("film: no ffmpeg", "err", err)
				return false
			}
			if err := p.wait(); err != nil {
				s.log.Debug("film: an encoder does not work here", "err", err)
				return false
			}
			return true
		}
		test := []string{"-f", "lavfi", "-i", "testsrc2=s=640x360:r=25:d=0.4"}
		cpu := try(append(test, "-c:v", "libx264", "-preset", "ultrafast", "-f", "null", "-")...)
		gpu := false
		if _, err := os.Stat(s.opt.Render); err == nil {
			gpu = try(append(append([]string{"-init_hw_device", "vaapi=va:" + s.opt.Render, "-filter_hw_device", "va"}, test...),
				"-vf", "format=nv12,hwupload", "-c:v", "h264_vaapi", "-f", "null", "-")...)
		}
		e.mu.Lock()
		e.cpu, e.gpu = cpu, gpu
		e.mu.Unlock()
		s.log.Info("film: encoders", "gpu", gpu, "cpu", cpu)
	})
	return e
}

// CanConvert says whether this server can convert pictures and sound at all.
func (s *Store) CanConvert() bool {
	e := s.find()
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.cpu || e.gpu
}

// GPU says whether conversions run on the graphics card.
func (s *Store) GPU() bool {
	e := s.find()
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.gpu
}

// tooMany failures of the graphics card and nobody is made to wait for it again
// until the next start.
const tooMany = 3

// failed records that the graphics card failed on a film. It reports whether the
// processor can take over.
func (e *encoder) failed() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.fell++; e.fell >= tooMany {
		e.gpu = false
	}
	return e.cpu
}

// job describes one run of ffmpeg over a film's picture.
type job struct {
	url      string
	from     int           // the first segment to make
	count    int           // of the whole film
	origin   time.Duration // the file's time at the start of the film
	gpu      bool
	render   string
	w, h     int
	kbps     int
	sdr      bool // tone map
	weave    bool // deinterlace
	color    mp4.Color
	heard    int // channels of that sound in the file
	channels int // and in the result
	sound    int // which sound track to bring along, -1 for none
	format   string
}

// Output times are moved by this much so that nothing in front of the film's
// zero needs a negative time.
const outputShift = 10 * time.Second

// args is the whole ffmpeg command line. Everything in it is ours: numbers,
// fixed words, and a loopback address.
func (j job) args() []string {
	a := []string{"-hide_banner", "-nostdin", "-loglevel", "error"}
	hwDecode := j.gpu && !j.sdr
	if j.gpu {
		a = append(a, "-init_hw_device", "vaapi=va:"+j.render, "-filter_hw_device", "va")
	}
	if hwDecode {
		a = append(a, "-hwaccel", "vaapi", "-hwaccel_device", "va", "-hwaccel_output_format", "vaapi")
	}
	a = append(a, safeInput()...)
	if j.format != "" {
		a = append(a, "-f", j.format)
	}
	// The file's own times are kept, moved so that the film starts at zero.
	// Decoding begins at a keyframe before the first segment and the filters
	// drop what is early: ffmpeg's own trimming counts from the file's start
	// time, which sound can put before the first picture.
	start := time.Duration(j.from) * convStep
	a = append(a, "-copyts", "-itsoffset", seconds(-j.origin))
	if j.from > 0 {
		a = append(a, "-seek_timestamp", "1", "-noaccurate_seek", "-ss", seconds(start+j.origin))
	}
	a = append(a, "-i", j.url, "-map", "0:V:0")
	if j.sound >= 0 {
		a = append(a, "-map", fmt.Sprintf("0:a:%d", j.sound), "-c:a", "aac", "-ac", fmt.Sprint(j.channels), "-ar", fmt.Sprint(aacRate),
			"-b:a", fmt.Sprintf("%dk", ff.Kbps(j.channels)), "-af", fmt.Sprintf("%s,atrim=start=%.6f", ff.Resample(aacRate, j.heard, j.channels, 0), aacTime(aacGrid(start)).Seconds()))
	}
	a = append(a, "-sn", "-dn", "-map_metadata", "-1", "-map_chapters", "-1", "-fps_mode", "passthrough", "-vf", j.filters())
	rate, peak, buf := fmt.Sprintf("%dk", j.kbps), fmt.Sprintf("%dk", j.kbps*5/4), fmt.Sprintf("%dk", j.kbps*2)
	if j.gpu {
		a = append(a, "-c:v", "h264_vaapi", "-rc_mode", "VBR", "-b:v", rate, "-maxrate", peak, "-bufsize", buf, "-bf", "0")
	} else {
		a = append(a, "-c:v", "libx264", "-preset", "veryfast", "-crf", "21", "-maxrate", rate, "-bufsize", buf, "-sc_threshold", "0", "-forced-idr", "1")
	}
	return append(a, "-profile:v", "high", "-g", "600",
		"-force_key_frames", j.keyframes(),
		"-max_muxing_queue_size", "4096",
		"-output_ts_offset", seconds(outputShift), "-avoid_negative_ts", "disabled",
		"-f", "matroska", "-cluster_time_limit", "250", "-flush_packets", "1", "pipe:1")
}

// keyframes lists where segments begin, one by one: an expression would count from
// the first picture of this run and put the cuts of another run elsewhere.
func (j job) keyframes() string {
	var b strings.Builder
	for k := j.from; k < j.count; k++ {
		if k > j.from {
			b.WriteByte(',')
		}
		fmt.Fprint(&b, int(time.Duration(k)*convStep/time.Second))
	}
	return b.String()
}

func seconds(d time.Duration) string { return fmt.Sprintf("%.3f", d.Seconds()) }

// filters is the picture's way from what the file has to 8-bit SDR H.264 at the
// size asked for.
func (j job) filters() string {
	size := fmt.Sprintf("%d:%d", j.w, j.h)
	f := ""
	if j.from > 0 {
		f = "trim=start=" + seconds(time.Duration(j.from)*convStep) + ","
	}
	if !j.gpu || j.sdr {
		if j.weave {
			f += "bwdif=mode=send_frame:deint=interlaced,"
		}
		f += "scale=" + size + ":flags=bicubic,setsar=1"
		if j.sdr {
			f += "," + ff.ToSDR(j.color.Transfer)
		}
		if j.gpu {
			return f + ",format=nv12,hwupload"
		}
		return f + ",format=yuv420p"
	}
	// Frames the card could not decode arrive in memory and are sent up.
	f += "format=nv12|vaapi,hwupload"
	if j.weave {
		f += ",deinterlace_vaapi=rate=frame:auto=1"
	}
	return f + ",scale_vaapi=w=" + fmt.Sprint(j.w) + ":h=" + fmt.Sprint(j.h) + ":format=nv12,setsar=1"
}

// fit is the size of a picture h lines high with square pixels.
func fit(t *track, h int) (int, int) {
	w, sh := float64(t.out.Width), float64(t.out.Height)
	if t.out.SarNum > 0 && t.out.SarDen > 0 {
		w *= float64(t.out.SarNum) / float64(t.out.SarDen)
	}
	if w <= 0 || sh <= 0 {
		return -2, h
	}
	// A wide film has few lines for its size: 1920x800 is as large as 1920x1080.
	wide := float64(h) * 16 / 9
	k := min(wide/w, float64(h)/sh, 1)
	even := func(v float64) int { return max(int(math.Round(v/2))*2, 2) }
	return even(w * k), even(sh * k)
}
