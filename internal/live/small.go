package live

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"time"

	"github.com/Exploitacious/tallylamp/internal/media/ff"
	"github.com/Exploitacious/tallylamp/internal/media/ts"
	"github.com/Exploitacious/tallylamp/internal/model"
)

const (
	// smallAtOnce is how many pictures are converted at the same time, and one more for every so many cores
	// beyond the first: each uses several already.
	smallAtOnce  = 2
	coresForMore = 8
	// quickBelow is how short a piece is whose picture is always made in a hurry: the first ones of a channel.
	quickBelow = 3 * second / 2
	// smallLimit bounds one conversion.
	smallLimit = 20 * time.Second
	// smallWait bounds how long a request waits for one. Players give up at ten
	// seconds and ask again; the work goes on in between.
	smallWait = 9 * time.Second
	// smallIdle is how long an unused conversion is kept: long enough to go back to the beginning of what one
	// is watching.
	smallIdle = time.Hour
	// voiceIdle is the same for sound, which is kept in memory: a minute of it is 3 MB, and made
	// again in no time.
	voiceIdle = 2 * time.Minute
	// zero is the time a segment is moved to while it is converted. It leaves room
	// below for what is shown before it.
	zero = 3600 * second
)

func atOnce() int { return max(smallAtOnce, runtime.GOMAXPROCS(0)/coresForMore) }

// rung is a picture that is made anew: one step down from the original, for a connection that
// cannot carry it, or the same size for a screen that cannot decode or show it.
type rung struct {
	name   string
	height int  // 0: sound only
	halve  bool // 50 and 60 pictures a second become 25 and 30
	rate   string
	peak   string
	crf    string
	kbps   int // what a viewer should expect, sound included
}

// Sizes for a home that uploads 8 Mbps: two people watch 720 at once, or five 480.
var rungs = map[string]*rung{
	"full":  {name: "full", height: 1080, rate: "7M", peak: "9M", crf: "20", kbps: 7000},
	"720":   {name: "720", height: 720, rate: "2600k", peak: "3200k", crf: "23", kbps: 2800},
	"480":   {name: "480", height: 480, halve: true, rate: "1000k", peak: "1300k", crf: "24", kbps: 1150},
	"audio": {name: "audio", kbps: 160},
}

var full = rungs["full"]

// rendition is something made from one segment, or being made: its picture in another form, or its
// sound.
type rendition struct {
	ready chan struct{}
	err   error // valid after ready, like the next two
	path  string
	sung  *sung // set for sound, which stays in memory: it is small, and gone with the segment
	stop  func()

	// Guarded by Reel.mu.
	bytes int64
	used  time.Time
}

func (q *rendition) finished() bool {
	select {
	case <-q.ready:
		return true
	default:
		return false
	}
}

// await waits for it, but not without end.
func (q *rendition) await(ctx context.Context, limit <-chan time.Time) error {
	select {
	case <-q.ready:
		return q.err
	case <-limit:
		return fmt.Errorf("live: converting a segment: %w", context.DeadlineExceeded)
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *Reel) smallRoot() string { return filepath.Join(r.cfg.Root, ".small") }

// prepare gets everything going that a segment needs to go out one way, unless somebody else has. waits says
// that somebody waits for it now. The caller holds mu.
//
// What is made has the same playlist as the original, segment for segment, and is made from the one
// original segment when somebody asks for it. So everything behind the edge can be rewound to at once,
// viewers of the same kind share the work and the result, a recording works the same way, and there is
// no long-running process to look after.
func (r *Reel) prepare(sh *shelf, s *segment, w way, waits bool) (picture, sound *rendition) {
	if w.rung != nil && w.rung.height > 0 {
		before := sh.group(s)
		if before == nil && s.in != nil && s.in.Interlaced {
			before = sh.upTo(s) // what fills the lines between those of a field is in the picture before it, too
		}
		picture = r.make(s, w.rung.name, before, func(ctx context.Context, q *rendition) (n int64, err error) {
			// A name of its own, because one that was stopped may still be cleaning up after itself.
			q.path = filepath.Join(r.smallRoot(), sh.name+"."+w.rung.name, fmt.Sprintf("%d-%d.ts", s.n, r.made.Add(1)))
			return r.makePicture(ctx, before, s, w.rung, waits, q.path)
		})
	}
	var before *segment
	if s.n > 0 {
		before = sh.find(s.n - 1)
	}
	switch {
	case s.in == nil:
	case w.voice != nil && !s.in.common() && s.in.Sound != "":
		var t *tap
		if sh.live != nil && s.in.tapped() {
			t = sh.live.of(*w.voice)
		}
		var near []*segment
		if before != nil {
			near = []*segment{before}
		}
		sound = r.make(s, w.voice.name(), near, func(ctx context.Context, q *rendition) (n int64, err error) {
			q.sung, err = r.makeVoice(ctx, before, s, *w.voice, t)
			return 0, err
		})
	case s.mixed && s.in.common() && r.cfg.FFmpeg != "":
		sound = r.make(s, "mended", nil, func(ctx context.Context, q *rendition) (n int64, err error) {
			q.sung, err = r.mendVoice(ctx, s)
			return 0, err
		})
	}
	return picture, sound
}

// errDropped is why something is not there that was being made and that nobody needed any more.
var errDropped = errors.New("live: nobody waits for it any more")

// make returns what has been made from s under a name, starting the work if nobody has. The caller
// holds mu.
func (r *Reel) make(s *segment, name string, needs []*segment, do func(context.Context, *rendition) (int64, error)) *rendition {
	if q := s.small[name]; q != nil {
		q.used = r.cfg.now()
		return q
	}
	ctx, stop := context.WithCancel(r.ctx)
	q := &rendition{ready: make(chan struct{}), used: r.cfg.now(), stop: stop}
	if r.closed {
		stop()
		q.err = ErrClosed
		close(q.ready)
		return q
	}
	if s.small == nil {
		s.small = map[string]*rendition{}
	}
	s.small[name] = q
	s.refs++
	for _, b := range needs {
		b.refs++
	}
	r.wg.Go(func() {
		n, err := do(ctx, q)
		gone := ctx.Err() != nil
		stop()
		r.mu.Lock()
		s.refs--
		for _, b := range needs {
			b.refs--
		}
		wanted := s.small[name] == q // another one may have taken its place, when this one was stopped
		if !wanted {
			err = errDropped // also when it was done just then: its file goes
		}
		if q.err = err; err != nil {
			if wanted {
				delete(s.small, name) // the next request tries again
			}
			if !gone {
				r.log.Warn("converting a segment failed", "copy", name, "why", kind(err))
			}
		} else {
			q.bytes = n
			r.bytes += n
		}
		close(q.ready)
		r.mu.Unlock()
		if !wanted && q.path != "" {
			if err := os.Remove(q.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
				r.log.Warn("cannot delete a small segment", "why", kind(err))
			}
		}
	})
	return q
}

// ahead is how much of a channel is got ready beyond what a screen has asked for.
const ahead = 6 * second

// prepareAfter gets the segments after s going, so that the player does not have to wait for them. The caller
// holds mu.
func (rd *Reader) prepareAfter(s *segment) {
	left := int64(ahead)
	for next := rd.sh.find(s.n + 1); next != nil && left > 0; next = rd.sh.find(next.n + 1) {
		if w, err := rd.way(next); err == nil {
			rd.r.prepare(rd.sh, next, w, false)
		}
		left -= next.dur
	}
}

// jumped stops what was got ready for where a screen was before it went somewhere else, so that what it waits for
// now has the machine for itself. When somebody else may need it, it goes on. The caller holds mu.
func (rd *Reader) jumped(was, now *segment) {
	if now.n >= was.n-3 && now.n <= was.n+1 || rd.in == nil && rd.sh.readers > 1 {
		return
	}
	if rd.in != nil {
		for _, other := range rd.in.on {
			if w, err := other.way(was); other != rd && err == nil && !w.plain() {
				return
			}
		}
	}
	left := int64(ahead)
	for s := rd.sh.find(was.n + 1); s != nil && left > 0; s = rd.sh.find(s.n + 1) {
		if s != now {
			s.halt()
		}
		left -= s.dur
	}
}

// halt stops what is being made of a segment. Whoever asks for it later has it made anew. The caller holds mu.
func (s *segment) halt() {
	for name, q := range s.small {
		if !q.finished() {
			q.stop()
			delete(s.small, name)
		}
	}
}

// drop stops what is being made of a shelf, as when nobody watches it any more: whoever has changed the channel
// needs the machine for the next one. The caller holds mu.
func (sh *shelf) drop() {
	for _, s := range slices.Concat(sh.segs, sh.retired) {
		s.halt()
	}
}

// makePicture writes the picture of a segment in another form and returns its size. Its sound stays
// where it is.
func (r *Reel) makePicture(ctx context.Context, before []*segment, s *segment, g *rung, waits bool, path string) (int64, error) {
	if waits { // whoever has just gone somewhere else is not behind what was got ready for where they were
		r.hasty.Add(1)
		defer r.hasty.Add(-1)
	} else {
		select {
		case r.conv <- struct{}{}:
			defer func() { <-r.conv }()
		case <-ctx.Done():
			return 0, ErrClosed
		}
	}
	x := extract{}
	for _, b := range before {
		if err := x.read(b.path()); err != nil {
			return 0, err
		}
	}
	x.leadIn()
	if err := x.read(s.path()); err != nil {
		return 0, err
	}
	if x.first == ts.NoTime {
		return 0, fmt.Errorf("%w: there is no picture in it", ErrNoConverter)
	}
	shift := zero - x.first
	ts.Shift(x.b, shift) // the tables hold no times
	size, ok := r.steps(g, s.in)
	if !ok {
		return 0, fmt.Errorf("%w: too slow for it", ErrNoConverter)
	}
	p := picturing{rung: g, step: size, in: s.in, first: x.first, fps: float64(x.fields) / 2 / seconds(s.dur), preset: usualPreset}
	if waits || s.dur < quickBelow || r.hurries(s.in) {
		p.preset = quickPreset // somebody looks at a dark screen or a still one, or soon would
	}
	began, beside := r.cfg.now(), len(r.conv)+int(r.hasty.Load())
	out, err := r.paint(ctx, p, append(x.tables, x.b...))
	if err != nil {
		return 0, err
	}
	r.took(s.in, ticks(s.dur), r.cfg.now().Sub(began), beside)
	ts.Shift(out, -shift)
	if len(out) == 0 {
		return 0, fmt.Errorf("%w: nothing came out", ErrNoConverter)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return 0, fmt.Errorf("live: making a directory for small segments: %w", err)
	}
	if err := r.cfg.write(path, out); err != nil {
		return 0, errors.Join(fmt.Errorf("%w: %w", ErrDisk, err), os.Remove(path))
	}
	return int64(len(out)), nil
}

// paint runs one conversion with the best this machine has, and with the next best when that fails. A
// graphics card that decodes HEVC saves most of the work, but not every one does; that it cannot says
// nothing about its encoder.
func (r *Reel) paint(ctx context.Context, p picturing, in []byte) ([]byte, error) {
	p.gpu = r.gpu()
	if p.gpu != "" && p.in != nil && p.in.Video == ts.HEVC && !p.in.Interlaced && r.gpuBlind.Load() < 3 {
		p.decode = true
		out, err := r.runOnce(ctx, p.args(), in)
		if err == nil && len(out) > 0 || ctx.Err() != nil {
			r.gpuBlind.Store(0)
			return out, err
		}
		if r.gpuBlind.Add(1) == 3 {
			r.log.Warn("the graphics card does not decode HEVC here; the processor does")
		}
		p.decode = false
	}
	out, err := r.runOnce(ctx, p.args(), in)
	if err != nil && p.gpu != "" && ctx.Err() == nil {
		r.gpuFails.Add(1)
		p.gpu = ""
		out, err = r.runOnce(ctx, p.args(), in)
	}
	return out, err
}

// extract collects the pictures of our own segments, and tables that say what is left.
type extract struct {
	tables []byte
	b      []byte
	first  int64 // time of the first picture shown
	fields int   // twice the number of pictures
	key    int   // where the last key picture begins
}

// leadIn says that what was read so far only leads up to what is wanted. From its last key picture on is
// enough for that, which saves decoding the rest.
func (x *extract) leadIn() {
	x.b, x.key = x.b[x.key:], 0
	x.first, x.fields = ts.NoTime, 0
}

func (x *extract) read(path string) error {
	return units(path, func(p *ts.Program, u *ts.Unit) {
		if u.Kind == ts.Audio || u.Kind == ts.Extra {
			return
		}
		if x.tables == nil {
			x.tables = p.Tables(true, false)
		}
		if u.Kind == ts.Video && u.Key != ts.NotKey && u.Params {
			x.key = len(x.b)
		}
		x.fields += u.Fields
		if u.Kind == ts.Video && u.PTS != ts.NoTime && (x.first == ts.NoTime || u.PTS < x.first) {
			x.first = u.PTS
		}
		x.b = append(x.b, u.Raw...)
	})
}

// picturing is one conversion of a segment that was moved to zero and showed its first picture at first
// before that.
type picturing struct {
	*rung
	step
	in     *inside
	first  int64
	fps    float64
	preset string
	gpu    string
	decode bool // the graphics card decodes too
}

// args is the command line. Times stay as they are. Each output starts with a key picture, because each is
// made by an encoder of its own.
func (p picturing) args() []string {
	a := head()
	if p.gpu != "" {
		a = append(a, gpuDevice(p.gpu)...)
	}
	if p.decode {
		a = append(a, "-hwaccel", "vaapi", "-hwaccel_device", "va", "-hwaccel_output_format", "vaapi")
	}
	a = append(a, "-copyts", "-probesize", "256M", "-analyzeduration", "60M", "-f", "mpegts", "-i", "pipe:0", "-map", "0:v:0", "-an", "-sn", "-dn")
	filters := fmt.Sprintf("trim=start=%d", int64(zero/second))
	// Of what leads up to it the last pictures are woven too, for the sake of the first one, and then cut off.
	near := fmt.Sprintf("trim=start=%.1f,", seconds(zero)-0.2)
	switch {
	case p.in != nil && p.in.Interlaced && p.step.halve:
		filters = near + halfWeave + "," + filters
	case p.in != nil && p.in.Interlaced:
		filters = near + weave + "," + filters
	case p.step.halve && p.fps > 31:
		// Every second picture, counted on the channel's own time line rather than
		// from the start of the segment, so that the rhythm holds across segments.
		filters += fmt.Sprintf(",select='not(mod(round((t%+.6f)*%.5f),2))'", seconds(p.first-zero), standard(p.fps))
	}
	bright := p.in != nil && p.in.hdr()
	switch {
	case !p.decode:
		filters += fmt.Sprintf(",scale=w=-2:h='min(%d,ih)'", p.step.height)
		if bright {
			filters += "," + ff.ToSDR(p.in.Transfer)
		}
		a = append(a, encode(p.gpu, p.preset, filters, p.rate, p.peak, p.crf)...)
	default:
		// The card makes it smaller too: what goes back and forth is then a quarter of a 4K picture.
		h := min(p.step.height, p.in.Height)
		w := (p.in.Width*h/max(p.in.Height, 1) + 1) &^ 1
		if filters += fmt.Sprintf(",scale_vaapi=w=%d:h=%d", w, h); bright {
			filters += ":format=p010,hwdownload,format=p010le," + ff.ToSDR(p.in.Transfer) + ",format=nv12,hwupload"
		} else {
			filters += ":format=nv12"
		}
		a = append(append(a, "-vf", filters), coder(p.gpu, p.preset, p.rate, p.peak, p.crf)...)
	}
	a = append(a, "-fps_mode", "passthrough", "-enc_time_base", "1:90000")
	return append(a, tsOut()...)
}

// standard is the frame rate meant by a measured one.
func standard(fps float64) float64 {
	for _, f := range [...]float64{48000.0 / 1001, 48, 50, 60000.0 / 1001, 60} {
		if math.Abs(fps-f) < 0.02 {
			return f
		}
	}
	return fps
}

// quality is what a viewer of this rung gets.
func (g *rung) quality(s step, q model.Quality) model.Quality {
	q.Kbps, q.HDR, q.Range, q.Interlace = min(g.kbps, max(q.Kbps, 1)), false, "", false
	if g.height == 0 {
		q.Width, q.Height, q.FPS, q.Video = 0, 0, 0, ""
		return q
	}
	q.Video = ts.H264
	if q.Height > s.height {
		q.Width, q.Height = (q.Width*s.height/q.Height+1)&^1, s.height
	}
	if s.halve && q.FPS > 31 {
		q.FPS /= 2
	}
	return q
}

// runOnce sends in through ffmpeg and returns what comes out.
func (r *Reel) runOnce(ctx context.Context, args []string, in []byte) ([]byte, error) {
	p, err := start(r.cfg.FFmpeg, args)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNoConverter, err)
	}
	limit := time.AfterFunc(smallLimit, p.kill)
	defer limit.Stop()
	stop := context.AfterFunc(ctx, p.kill)
	defer stop()
	go func() {
		p.stdin.Write(in) // cut short only when the process ends, which wait reports
		p.stdin.Close()
	}()
	out, readErr := io.ReadAll(p.stdout)
	p.stdout.Close()
	if err := errors.Join(p.wait(r.cfg.finish), readErr); err != nil {
		r.log.Debug("ffmpeg said", "text", p.notes.String())
		return nil, fmt.Errorf("%w: %w", ErrNoConverter, err)
	}
	return out, nil
}

// dropIdleSmall forgets conversions nobody asked for lately and returns their
// files. The caller holds mu.
func (r *Reel) dropIdleSmall(sh *shelf, now time.Time) (dead []string) {
	for _, s := range sh.segs {
		if len(s.small) == 0 || s.refs > 0 {
			continue
		}
		for name, q := range s.small {
			idle := smallIdle
			if q.sung != nil {
				idle = voiceIdle
			}
			if q.finished() && now.Sub(q.used) > idle {
				delete(s.small, name)
				r.bytes -= q.bytes
				if q.path != "" {
					dead = append(dead, q.path)
				}
			}
		}
	}
	return dead
}

// forgetKept drops what was made for a recording nobody watches any more. The
// files under .small are deleted with the directory; one still being written is
// deleted by whoever writes it. The caller holds mu.
func (r *Reel) forgetKept(sh *shelf) {
	delete(r.kept, sh.dir)
	names := map[string]bool{}
	for _, s := range sh.segs {
		for name, q := range s.small {
			r.bytes -= q.bytes
			names[name] = rungs[name] != nil || names[name]
		}
		s.small = nil
	}
	if r.closed { // New clears the directory
		return
	}
	for name, files := range names {
		if !files {
			continue
		}
		r.wg.Go(func() {
			if err := os.RemoveAll(filepath.Join(r.smallRoot(), sh.name+"."+name)); err != nil {
				r.log.Warn("cannot delete the small copy of a recording", "why", kind(err))
			}
		})
	}
}
