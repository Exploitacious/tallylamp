package film

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/Exploitacious/tallylamp/internal/media/mkv"
	"github.com/Exploitacious/tallylamp/internal/media/mp4"
)

// Converting a picture.
const (
	convStep  = 3 * time.Second // length of a converted segment, in whole seconds
	shortRest = 500 * time.Millisecond
	convAhead = 12  // segments made beyond the last one asked for
	convNear  = 4   // a request this far beyond the work waits instead of starting over
	convKeep  = 300 // segments kept on disk
	convStall = 20 * time.Second
	gpuStall  = 8 * time.Second  // before the first output: some drivers hang on some films
	convIdle  = 10 * time.Minute // a paused viewer's ffmpeg is let go after this
	convLimit = 60 * time.Second // the longest a segment request waits
)

var errStuck = errors.New("film: the converter stopped making progress")

// session converts a film's picture for one viewer. The list of segments is
// known from the film's length at once; ffmpeg fills them in from wherever the
// viewer is, and starts over somewhere else when they seek far.
type session struct {
	r        *Reader
	m        *media
	d        Decision
	pic      *track
	sound    int // the sound track carried along, -1 for none
	heard    int // channels it has
	channels int // and keeps
	dir      string
	count    int

	mu   sync.Mutex
	have map[int]bool
	init []byte
	conf []byte // the encoder's configuration, which must not change between runs
	str  string
	run  *conversion
	want int // the last segment asked for
	more chan struct{}
	err  error
	fell int // runs in a row that ended without a segment
	gpu  bool
	end  int // segments the film really has, once known; else count
	gone bool
}

// conversion is one run of ffmpeg.
type conversion struct {
	cancel context.CancelCauseFunc
	next   int // the segment being made
	from   int
}

func newSession(p *Playback) (*session, error) {
	dir := filepath.Join(p.r.f.s.opt.Dir, convDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("film: making room for a conversion: %w", err)
	}
	dir, err := os.MkdirTemp(dir, "")
	if err != nil {
		return nil, fmt.Errorf("film: making room for a conversion: %w", err)
	}
	// A film's length often includes a moment of sound after the last picture. A
	// segment of nothing else would have no picture, so a short rest joins the
	// segment before it.
	n := int((p.m.info.Duration - shortRest + convStep - time.Millisecond) / convStep)
	s := &session{r: p.r, m: p.m, d: p.d, pic: p.m.first(mp4.Video), sound: -1, dir: dir, count: max(n, 1), have: map[int]bool{}, more: make(chan struct{}), gpu: p.r.f.s.GPU()}
	s.end = s.count
	return s, nil
}

// cuts is the list of segments, complete from the start.
func (s *session) cuts() []cut {
	out := make([]cut, s.count)
	for i := range out {
		out[i] = cut{start: time.Duration(i) * convStep, end: time.Duration(i+1) * convStep}
	}
	last := &out[s.count-1]
	last.end = max(s.m.info.Duration, last.start+time.Millisecond)
	return out
}

func (s *session) tell() {
	close(s.more)
	s.more = make(chan struct{})
}

func (s *session) path(k int) string { return filepath.Join(s.dir, strconv.Itoa(k)+".m4s") }

// segment returns a converted segment, making it if need be.
func (s *session) segment(ctx context.Context, k int) ([]byte, error) {
	if k < 0 || k >= s.count {
		return nil, errNoSegment
	}
	ctx, cancel := context.WithTimeoutCause(ctx, convLimit, &WaitError{For: "conversion"})
	defer cancel()
	first := true
	for {
		s.mu.Lock()
		switch {
		case s.gone:
			s.mu.Unlock()
			return nil, ErrClosed
		case s.have[k]:
			s.want = k
			s.tell()
			b, err := os.ReadFile(s.path(k))
			s.mu.Unlock()
			if err != nil {
				return nil, fmt.Errorf("film: reading a converted segment: %w", err)
			}
			return b, nil
		case k >= s.end: // the film is a little shorter than it says
			s.mu.Unlock()
			return s.empty(k)
		case s.err != nil:
			err := s.err
			s.mu.Unlock()
			return nil, err
		}
		if first { // a later request has the say over where to work
			first = false
			s.want = k
			if s.run == nil || k < s.run.next || k > s.run.next+convNear {
				s.start(k)
			}
			s.tell()
		} else if s.run == nil && s.want == k {
			s.start(k)
		}
		more := s.more
		s.mu.Unlock()
		select {
		case <-more:
		case <-ctx.Done():
			return nil, context.Cause(ctx)
		}
	}
}

func (s *session) empty(k int) ([]byte, error) {
	var b bytes.Buffer
	at := ticks(time.Duration(k)*convStep, videoScale)
	err := mp4.WriteFragment(&b, uint32(k+1), mp4.Run{Track: 1, Kind: mp4.Video, Base: at})
	return b.Bytes(), err
}

// header returns the initialization segment and codec string, which exist once
// the first run has started to deliver.
func (s *session) header(ctx context.Context) ([]byte, string, error) {
	ctx, cancel := context.WithTimeoutCause(ctx, convLimit, &WaitError{For: "conversion"})
	defer cancel()
	for {
		s.mu.Lock()
		init, str, err, more, gone := s.init, s.str, s.err, s.more, s.gone
		if init == nil && err == nil && !gone && s.run == nil {
			s.start(s.want)
			more = s.more
		}
		s.mu.Unlock()
		switch {
		case gone:
			return nil, "", ErrClosed
		case init != nil:
			return init, str, nil
		case err != nil:
			return nil, "", err
		}
		select {
		case <-more:
		case <-ctx.Done():
			return nil, "", context.Cause(ctx)
		}
	}
}

// start replaces the current run with one that begins at segment k. Called with
// the lock held.
func (s *session) start(k int) {
	if s.run != nil {
		s.run.cancel(errMoved)
	}
	ctx, cancel := context.WithCancelCause(s.r.ctx)
	c := &conversion{cancel: cancel, next: k, from: k}
	s.run = c
	gpu := s.gpu
	s.r.f.s.wg.Add(1)
	go func() {
		defer s.r.f.s.wg.Done()
		defer cancel(nil)
		err := s.convert(ctx, c, gpu)
		if cause := context.Cause(ctx); cause != nil {
			err = cause
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.run != c { // someone moved the work; this run's end means nothing
			return
		}
		s.run = nil
		switch {
		case err == nil, errors.Is(err, errRest), errors.Is(err, ErrClosed), errors.Is(err, context.Canceled):
			s.fell = 0
		default:
			if c.next > c.from {
				s.fell = 0
			}
			s.fell++
			s.r.f.s.log.Warn("film: a conversion failed", "gpu", gpu, "segment", c.next, "err", err)
			if gpu && s.r.f.s.enc.failed() {
				s.gpu, s.fell = false, 0 // the processor takes over at the next look
				break
			}
			if s.fell > 1 {
				s.err = fmt.Errorf("film: converting: %w", err)
			}
		}
		s.tell()
	}()
}

// errRest ends a run nobody has asked anything of for a long time.
var errRest = errors.New("film: nobody is watching the conversion")

// convert runs ffmpeg from segment c.from and stores what it makes.
func (s *session) convert(ctx context.Context, c *conversion, gpu bool) error {
	st := s.r.f.s
	select {
	case st.conv <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-st.conv }()

	url, tap, done, err := st.loop.open(s.r)
	if err != nil {
		return err
	}
	defer done()
	w, h := fit(s.pic, s.d.Height)
	j := job{url: url, from: c.from, count: s.count, origin: s.m.origin, gpu: gpu, render: st.opt.Render, w: w, h: h, kbps: s.d.Kbps, sdr: s.d.SDR, weave: s.d.Weave,
		color: s.pic.video.Color, sound: s.sound, heard: s.heard, channels: s.channels, format: map[string]string{"mkv": "matroska", "mp4": "mov", "avi": "avi"}[s.m.info.Container]}
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	p, err := spawn(ctx, nil, url, st.opt.FFmpeg, j.args()...)
	if err != nil {
		return err
	}
	defer p.kill()

	out := newPipeSource(p.stdout)
	watch := make(chan struct{})
	go func() { // the watchdog: ffmpeg must deliver while it has input and we take its output
		defer close(watch)
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				starved, fed := tap.starved()
				taking, got := out.waiting()
				limit := convStall
				if gpu && out.quiet() {
					limit = gpuStall
				}
				if taking && !starved && time.Since(got) > limit && time.Since(fed) > limit {
					stop(errStuck)
					return
				}
			}
		}
	}()
	defer func() { stop(nil); <-watch }()

	err = s.collect(ctx, c, out, w, h)
	if cause := context.Cause(ctx); cause != nil {
		return cause
	}
	if errors.Is(err, mkv.ErrNotMKV) && c.from > 0 { // nothing left to convert there
		if werr := p.wait(); werr != nil {
			return werr
		}
		s.mu.Lock()
		s.end = min(s.end, c.from)
		s.mu.Unlock()
		return nil
	}
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		if errors.Is(err, mkv.ErrNotMKV) { // it said why on its way out
			return errors.Join(p.wait(), err)
		}
		return err
	}
	return p.wait()
}

// collect cuts ffmpeg's output into segments.
func (s *session) collect(ctx context.Context, c *conversion, out *pipeSource, w, h int) error {
	head, err := mkv.ReadHeader(out)
	if err != nil {
		return err
	}
	var pic, snd *mkv.Track
	for _, t := range head.Tracks {
		switch t.Kind {
		case mkv.Video:
			pic = t
		case mkv.Audio:
			snd = t
		}
	}
	if pic == nil {
		return errors.New("film: the converter made no picture")
	}
	vt := mkvTrack(pic)
	if !vt.packable() {
		return errors.New("film: the converter's picture has no configuration")
	}
	vt.out.Width, vt.out.Height, vt.out.SarNum, vt.out.SarDen = w, h, 0, 0
	if w < 0 {
		vt.out.Width = vt.video.Width
	}
	tracks := []mp4.Out{vt.out}
	str := vt.str
	var at *track
	if snd != nil {
		at = mkvTrack(snd)
		if !at.packable() || at.out.Timescale != aacRate || at.frame != aacFrame {
			return errors.New("film: the converter's sound is not what was asked for")
		}
		at.out.ID = 2
		tracks = append(tracks, at.out)
		str += "," + at.str
	}
	init, err := mp4.Init(tracks...)
	if err != nil {
		return err
	}
	s.mu.Lock()
	if s.init == nil {
		s.init, s.conf, s.str = init, pic.Private, str
		s.tell()
	}
	// The player has the first run's configuration. Should an encoder ever pick
	// another, its parameter sets go in front of each keyframe.
	var sets []byte
	if !bytes.Equal(s.conf, pic.Private) {
		sets = parameterSets(pic.Private)
	}
	s.mu.Unlock()

	var now, next []frame // the picture of this segment and of the one after
	var sound []frame
	beat, lead := int64(math.MinInt64), aacGrid(time.Duration(c.from)*convStep)*aacFrame // where the next frame of sound belongs, and the first one to keep
	bound := func(k int) int64 { return ticks(time.Duration(k)*convStep, videoScale) }
	k := c.from
	closed := false // the picture of segment k is complete
	heard := time.Duration(0)
	store := func(end int64) error {
		runs := []mp4.Run{pictures(1, now, now[0].at, end)}
		if at != nil {
			until := aacGrid(time.Duration(k+1)*convStep) * aacFrame
			n := 0
			for n < len(sound) && (sound[n].at < until || k == s.count-1) {
				n++
			}
			runs = append(runs, sounds(2, sound[:n:n], ticks(dur(now[0].at, videoScale), at.out.Timescale)))
			sound = sound[n:]
		}
		if err := s.keep(k, runs); err != nil {
			return err
		}
		now, next, closed = next, nil, false
		k++
		s.mu.Lock()
		c.next = k
		s.tell()
		s.mu.Unlock()
		return s.rest(ctx, k)
	}
	scan := head.Scan(out, head.FirstCluster)
	for {
		b, err := scan.Next(func(*mkv.Block) mkv.Want { return mkv.Take })
		if err != nil {
			if !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) || ctx.Err() != nil {
				return err
			}
			if closed {
				if err := store(next[0].at); err != nil {
					return err
				}
			}
			if len(now) > 0 {
				if err := store(lastPicture(now, vt)); err != nil {
					return err
				}
			}
			s.mu.Lock()
			s.end = min(max(k, 1), s.count)
			s.mu.Unlock()
			return io.EOF
		}
		out.release(b.Pos)
		t := b.Time - outputShift
		if b.Track == snd {
			for _, f := range b.Frames {
				if beat == math.MinInt64 {
					beat = roundDiv(ticks(t, aacRate), aacFrame) * aacFrame
				}
				if beat >= lead { // before it is the encoder's own
					sound = append(sound, frame{at: beat, dur: aacFrame, key: true, data: f})
				}
				beat += aacFrame
			}
			heard = t
		} else if b.Track == pic {
			f := frame{at: ticks(t, videoScale), key: b.Key, data: b.Frames[0]}
			if b.Key && len(sets) > 0 {
				f.data = append(bytes.Clone(sets), f.data...)
			}
			// A keyframe on or a hair before the boundary opens the next segment.
			if !closed && len(now) > 0 && b.Key && f.at >= bound(k+1)-ticks(timeJitter, videoScale) {
				closed = true
			}
			if closed {
				next = append(next, f)
			} else {
				now = append(now, f)
			}
		}
		if closed && (at == nil || heard >= dur(next[0].at, videoScale) || len(next) > 100) {
			if err := store(next[0].at); err != nil {
				return err
			}
		}
	}
}

// keep writes a segment to disk and deletes the ones furthest behind.
func (s *session) keep(k int, runs []mp4.Run) error {
	var b bytes.Buffer
	b.Grow(int(mp4.FragmentSize(runs...)))
	if err := mp4.WriteFragment(&b, uint32(k+1), runs...); err != nil {
		return err
	}
	if err := os.WriteFile(s.path(k), b.Bytes(), 0o600); err != nil {
		return fmt.Errorf("film: storing a converted segment: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gone {
		return ErrClosed
	}
	s.have[k] = true
	for len(s.have) > convKeep {
		far, away := -1, -1
		for i := range s.have {
			d := i - s.want
			if d < 0 {
				d = -d
			}
			if d > away {
				far, away = i, d
			}
		}
		delete(s.have, far)
		if err := os.Remove(s.path(far)); err != nil {
			return fmt.Errorf("film: deleting an old converted segment: %w", err)
		}
	}
	return nil
}

// rest holds the work when it is far enough ahead of the viewer. ffmpeg stops by
// itself when nobody takes its output.
func (s *session) rest(ctx context.Context, next int) error {
	idle := time.NewTimer(convIdle)
	defer idle.Stop()
	for {
		s.mu.Lock()
		ahead, more := next-s.want, s.more
		s.mu.Unlock()
		if ahead <= convAhead {
			return nil
		}
		select {
		case <-more:
		case <-ctx.Done():
			return ctx.Err()
		case <-idle.C:
			return errRest
		}
	}
}

// onGPU says what does the work.
func (s *session) onGPU() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.gpu
}

func (s *session) close() {
	s.mu.Lock()
	s.gone = true
	if s.run != nil {
		s.run.cancel(ErrClosed)
	}
	s.tell()
	s.mu.Unlock()
	if err := os.RemoveAll(s.dir); err != nil {
		s.r.f.s.log.Warn("film: could not clean up a conversion", "err", err)
	}
}

// parameterSets are the SPS and PPS of an avcC, as length-prefixed NAL units.
func parameterSets(avcc []byte) []byte {
	var out []byte
	if len(avcc) < 7 {
		return nil
	}
	p := 5
	for range 2 {
		if p >= len(avcc) {
			return nil
		}
		n := int(avcc[p] & 31)
		p++
		for range n {
			if p+2 > len(avcc) {
				return nil
			}
			size := int(avcc[p])<<8 | int(avcc[p+1])
			if p+2+size > len(avcc) {
				return nil
			}
			out = append(out, 0, 0)
			out = append(out, avcc[p:p+2+size]...)
			p += 2 + size
		}
	}
	return out
}

// pipeSource makes a one-way stream readable by the Matroska reader, holding only
// what has not been released.
type pipeSource struct {
	r    io.Reader
	base int64
	buf  []byte
	err  error

	mu   sync.Mutex
	busy bool
	any  bool
	got  time.Time
}

func newPipeSource(r io.Reader) *pipeSource { return &pipeSource{r: r, got: time.Now()} }

func (s *pipeSource) ReadSome(p []byte, least int, off int64) (int, error) {
	if off < s.base {
		return 0, errors.New("film: a stream cannot go back")
	}
	for s.err == nil && off+int64(least) > s.base+int64(len(s.buf)) {
		s.mark(true, false)
		s.buf = append(s.buf, make([]byte, 64<<10)...)
		old := len(s.buf) - 64<<10
		n, err := s.r.Read(s.buf[old:])
		s.buf, s.err = s.buf[:old+n], err
		s.mark(false, n > 0)
	}
	if off >= s.base+int64(len(s.buf)) {
		return 0, s.err
	}
	n := copy(p, s.buf[off-s.base:])
	if n < least {
		return n, s.err
	}
	return n, nil
}

func (s *pipeSource) mark(busy, some bool) {
	s.mu.Lock()
	s.busy, s.any, s.got = busy, s.any || some, time.Now()
	s.mu.Unlock()
}

// waiting says whether we are waiting for the stream, and since when.
func (s *pipeSource) waiting() (bool, time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.busy, s.got
}

// quiet says whether nothing has come yet.
func (s *pipeSource) quiet() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.any
}

// release forgets what is before off.
func (s *pipeSource) release(off int64) {
	if n := off - s.base; n > 1<<20 && n <= int64(len(s.buf)) {
		s.buf = append(s.buf[:0:0], s.buf[n:]...)
		s.base = off
	}
}
