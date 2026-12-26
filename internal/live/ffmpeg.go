package live

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Exploitacious/tallylamp/internal/media/ff"
)

// process is one supervised ffmpeg. It gets its input and gives its output
// through pipes, so it never opens a file or a connection itself.
//
// Nothing it does can leave it behind: it runs in its own process group, which is
// killed as a whole; it is waited for in every case; and if this server is killed
// without a chance to clean up, the kernel kills it (see leash). Even without
// that it would end by itself, because its input ends.
type process struct {
	stdin  *os.File
	stdout *os.File
	cmd    *exec.Cmd
	notes  *notes
	done   chan struct{} // closed when it has been waited for
	err    error         // valid after done
}

// start runs ffmpeg with fixed arguments. Nothing in args may come from a
// provider or a person.
func start(bin string, args []string) (*process, error) {
	inR, inW, err := os.Pipe()
	if err != nil {
		return nil, fmt.Errorf("making a pipe: %w", err)
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		return nil, errors.Join(fmt.Errorf("making a pipe: %w", err), inR.Close(), inW.Close())
	}
	p := &process{stdin: inW, stdout: outR, notes: &notes{}, done: make(chan struct{})}
	p.cmd = exec.Command(bin, args...)
	p.cmd.Stdin, p.cmd.Stdout, p.cmd.Stderr = inR, outW, p.notes
	p.cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=/nonexistent", "LC_ALL=C"}
	if v := os.Getenv("LIBVA_DRIVER_NAME"); v != "" {
		p.cmd.Env = append(p.cmd.Env, "LIBVA_DRIVER_NAME="+v)
	}
	p.cmd.WaitDelay = 2 * time.Second
	leash(p.cmd)

	started := make(chan error, 1)
	go func() {
		// The kernel ties the leash to the thread that started the process, so that
		// thread has to live as long as the process does.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		err := p.cmd.Start()
		inR.Close()
		outW.Close()
		started <- err
		if err != nil {
			return
		}
		p.err = p.cmd.Wait()
		close(p.done)
	}()
	if err := <-started; err != nil {
		return nil, errors.Join(fmt.Errorf("starting ffmpeg: %w", err), inW.Close(), outR.Close())
	}
	return p, nil
}

// kill ends the process group at once.
func (p *process) kill() {
	select {
	case <-p.done:
		return // its number may belong to somebody else by now
	default:
	}
	syscall.Kill(-p.cmd.Process.Pid, syscall.SIGKILL) // it fails only when nothing is left to kill
}

// wait gives the process some time to end by itself, then kills it.
func (p *process) wait(d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-p.done:
	case <-t.C:
		p.kill()
		<-p.done
	}
	return p.err
}

func (p *process) ended() bool {
	select {
	case <-p.done:
		return true
	default:
		return false
	}
}

// notes keeps the end of what ffmpeg writes to its error output.
type notes struct {
	mu sync.Mutex
	b  []byte
}

const notesKept = 4 << 10

func (n *notes) Write(b []byte) (int, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.b = append(n.b, b...)
	if len(n.b) > 2*notesKept {
		n.b = append(n.b[:0], n.b[len(n.b)-notesKept:]...)
	}
	return len(b), nil
}

func (n *notes) String() string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return strings.TrimSpace(string(n.b[max(0, len(n.b)-notesKept):]))
}

// ---- argument templates ----

const (
	x264 = "libx264"
	vaai = "h264_vaapi"

	usualPreset = "veryfast"
	// quickPreset takes two thirds of the time, and more bits or a slightly worse picture.
	quickPreset = "superfast"

	// weave makes a picture of every field, 50 or 60 a second, which is what they were filmed at.
	weave = "bwdif=mode=send_field:deint=interlaced"
	// halfWeave makes one of every two.
	halfWeave = "bwdif=mode=send_frame:deint=interlaced"
)

func head() []string {
	return []string{"-hide_banner", "-nostdin", "-nostats", "-loglevel", "warning", "-protocol_whitelist", "pipe"}
}

func gpuDevice(node string) []string {
	return []string{"-init_hw_device", "vaapi=va:" + node, "-filter_hw_device", "va"}
}

// liveArgs converts a whole channel that cannot be cut as it comes. Sound that some screen plays
// stays as it is.
func liveArgs(n needs, gpu string) []string {
	a := head()
	if gpu != "" {
		a = append(a, gpuDevice(gpu)...)
	}
	// What it gets starts with the tables of one program, some sound and a key
	// picture (see converter.send), so a short look tells it everything. A longer
	// one would be time in front of a dark screen.
	a = append(a, "-fflags", "+genpts", "-probesize", "4000000", "-analyzeduration", "400000",
		"-f", "mpegts", "-i", "pipe:0", "-map", "0:v:0", "-map", "0:a:0?", "-sn", "-dn")
	filters := weave + ",scale=w=-2:h='min(1080,ih)'"
	if n.light != 0 {
		filters += "," + ff.ToSDR(n.light)
	}
	a = append(a, encode(gpu, usualPreset, filters, "7M", "9M", "20")...)
	// Keyframes close together at first, for a quick start, then every two seconds.
	a = append(a, "-force_key_frames", "expr:if(lt(t,4),gte(t,n_forced),gte(t,4+(n_forced-4)*2))")
	if n.audio {
		a = append(a, "-c:a", "aac", "-ac", strconv.Itoa(n.channels), "-b:a", strconv.Itoa(ff.Kbps(n.channels))+"k", "-af", ff.Resample(ff.Rate, n.channels, n.channels, 0))
	} else {
		a = append(a, "-c:a", "copy")
	}
	return append(a, tsOut()...)
}

// encode is H.264 every browser plays. filters end in frames in memory; the GPU
// variant uploads them, because decoding in software copes with every codec and
// damaged input, and is the smaller part of the work.
func encode(gpu, preset, filters, rate, peak, crf string) []string {
	end := ",format=yuv420p"
	if gpu != "" {
		end = ",format=nv12,hwupload"
	}
	return append([]string{"-vf", filters + end}, coder(gpu, preset, rate, peak, crf)...)
}

// coder is the encoder alone.
func coder(gpu, preset, rate, peak, crf string) []string {
	if gpu != "" {
		return []string{"-c:v", vaai, "-profile:v", "high",
			"-rc_mode", "VBR", "-b:v", rate, "-maxrate", peak, "-bufsize", peak, "-bf", "0"}
	}
	return []string{"-c:v", x264, "-preset", preset, "-profile:v", "high",
		"-crf", crf, "-maxrate", peak, "-bufsize", peak, "-sc_threshold", "0", "-x264-params", "open-gop=0",
		// Each thread holds a picture back, so more of them make a slower start.
		"-threads", strconv.Itoa(min(runtime.NumCPU(), 8))}
}

func tsOut() []string {
	return []string{"-muxdelay", "0", "-muxpreload", "0", "-flush_packets", "1", "-f", "mpegts", "pipe:1"}
}
