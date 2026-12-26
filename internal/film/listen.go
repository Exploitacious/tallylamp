package film

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/Exploitacious/tallylamp/internal/child"
	"github.com/Exploitacious/tallylamp/internal/media/mp4"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// Listening. Where a file does not name the language of its sound, the house takes the sound of a
// few places of the film, and pictures of its lower part, to hear what is spoken and to see whether
// subtitles are burned in (internal/ear). It is a glance that reads a little more: the same least
// use of the line, and nothing of it stays. ffmpeg goes to the places by the loopback, so that only
// what it asks for is fetched.

const (
	Stretch = 30 * time.Second // of sound at a place
	// One picture every two seconds, the lower two fifths of it, so wide: where subtitles stand,
	// and large enough to read them.
	pictureEvery = 2 * time.Second
	pictureWide  = 1280
	soundRate    = 16000
	windowLimit  = 2 * time.Minute // for one run of ffmpeg over one place
	// farther is how much more than a place holds, three times over, may come in for it: a file
	// whose places cannot be gone to would be read from its start otherwise.
	farther = 64 << 20
)

// Picture is the lower part of a picture in gray, a byte for each point, row by row.
type Picture struct {
	W, H int
	Pix  []byte
}

// Sample is what one place of a film gave.
type Sample struct {
	Sound    []byte // 16 kHz, one channel, signed 16-bit little endian; nil when the film has none
	Pictures []Picture
}

// Why a film is not listened to.
var (
	ErrInUse  = errors.New("film: somebody watches it, or it is coming in")
	ErrNoSeek = errors.New("film: a place in this file cannot be gone to without reading all of it")
	errTooBig = errors.New("film: the converter sent more than was asked for")
)

// Listen takes the sound and pictures of places of a film, each a share of its running time, and
// says what the film is made of as a glance does. It never touches a film that somebody watches or
// that is coming in, ends at once when somebody else needs the line or the film, makes no other
// film give way, and leaves nothing behind unless the film was here before or somebody has begun to
// watch it meanwhile. line is as for OpenAt. It has given the line back when it returns.
func (s *Store) Listen(ctx context.Context, src model.SourceID, ext string, places []float64, line func(model.Priority) (model.Grant, error)) (info model.FilmInfo, out []Sample, err error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	claim := func(p model.Priority) (model.Grant, error) {
		g, err := line(p)
		if err != nil {
			cancel(err)
			return nil, err
		}
		go func() {
			select {
			case <-g.Revoked():
				cancel(&model.Busy{}) // somebody else wants the line: nothing is worth keeping them
			case <-ctx.Done():
			}
		}()
		return g, nil
	}
	// why is the error to return: what ended the listen says more than what failed because of it.
	why := func(err error) error {
		if cause := context.Cause(ctx); err != nil && cause != nil && !errors.Is(err, cause) {
			return fmt.Errorf("%w (%w)", cause, err)
		}
		return err
	}

	had := s.has(src)
	// Past the first seconds, so that the index is read before anything else and nothing is read ahead.
	r, err := s.openAt(ctx, src, ext, time.Minute, claim, true, cancel)
	if err != nil {
		if !had && !errors.Is(err, ErrInUse) {
			err = errors.Join(err, s.putBack(src))
		}
		return info, nil, why(err)
	}
	defer func() {
		s.letGo(r)
		if !had {
			err = errors.Join(err, s.putBack(src))
		}
	}()
	info = r.Info()
	out, err = r.samples(ctx, cancel, places)
	return info, out, why(err)
}

// letGo closes a reader and waits for the line to be given back, unless others have the film.
func (s *Store) letGo(r *Reader) {
	f := r.f
	f.mu.Lock()
	p := f.pull
	f.mu.Unlock()
	r.Close()
	f.mu.Lock()
	alone := len(f.readers) == 0
	f.mu.Unlock()
	if p == nil || !alone {
		return
	}
	t := time.NewTimer(10 * time.Second)
	defer t.Stop()
	select {
	case <-p.done:
	case <-t.C:
		s.log.Warn("film: a listen has not given the line back yet", "source", f.src)
	}
}

func (r *Reader) samples(ctx context.Context, cancel context.CancelCauseFunc, places []float64) ([]Sample, error) {
	m, f := r.m, r.f
	long := m.info.Duration
	if long < 2*Stretch {
		return nil, ErrNotMedia
	}
	if d, ok := m.demux.(*matroska); ok {
		if _, done, _ := d.index.list(); !done {
			return nil, ErrNoSeek
		}
	}
	sound := -1
	if a := m.first(mp4.Audio); a != nil {
		sound = slices.Index(m.of(mp4.Audio), a)
	}
	wide, high := 0, 0
	if v := m.first(mp4.Video); v != nil {
		wide, high = lowerSize(v.out.Width, v.out.Height, v.out.SarNum, v.out.SarDen)
	}

	f.mu.Lock()
	had := f.have.sum()
	f.mu.Unlock()
	each := int64(float64(m.info.Bytes)*Stretch.Seconds()/long.Seconds())*3 + farther
	most := had + each*int64(len(places))
	over := make(chan struct{})
	defer close(over)
	go func() {
		t := time.NewTicker(200 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-over:
				return
			case <-ctx.Done():
				return
			case <-t.C:
				f.mu.Lock()
				n := f.have.sum()
				f.mu.Unlock()
				if n > most {
					cancel(ErrNoSeek)
					return
				}
			}
		}
	}()

	out := make([]Sample, 0, len(places))
	for _, place := range places {
		at := min(max(time.Duration(place*float64(long)), 0), long-Stretch)
		var x Sample
		if sound >= 0 {
			b, err := r.take(ctx, at, soundRate*2*int(Stretch.Seconds()), nil,
				"-map", "0:a:"+strconv.Itoa(sound), "-vn", "-sn", "-dn", "-ac", "1", "-ar", strconv.Itoa(soundRate), "-c:a", "pcm_s16le", "-f", "s16le")
			if err != nil {
				return out, err
			}
			x.Sound = b[:len(b)&^1]
		}
		if wide > 0 {
			n := int(Stretch / pictureEvery)
			b, err := r.take(ctx, at, wide*high*n, []string{"-skip_frame", "noref"},
				"-map", "0:V:0", "-an", "-sn", "-dn", "-vf", fmt.Sprintf("fps=1/%d,crop=iw:trunc(ih/5)*2:0:ih-oh,scale=%d:%d,format=gray", int(pictureEvery.Seconds()), wide, high),
				"-frames:v", strconv.Itoa(n), "-f", "rawvideo", "-pix_fmt", "gray")
			if err != nil {
				return out, err
			}
			for size := wide * high; len(b) >= size; b = b[size:] {
				x.Pictures = append(x.Pictures, Picture{W: wide, H: high, Pix: b[:size:size]})
			}
		}
		out = append(out, x)
	}
	return out, nil
}

// lowerSize is how large the lower part of a picture is made: always as wide, and as high as its
// shape asks for. Zeros when the file does not say how large its picture is.
func lowerSize(w, h, sarNum, sarDen int) (int, int) {
	if w <= 0 || h <= 0 {
		return 0, 0
	}
	shape := 1.0
	if sarNum > 0 && sarDen > 0 {
		shape = float64(sarNum) / float64(sarDen)
	}
	high := 2 * int(math.Round(float64(h)*0.4*pictureWide/(float64(w)*shape)/2))
	return pictureWide, min(max(high, 16), pictureWide)
}

// take runs ffmpeg over one stretch of the film at at and returns what it writes, at most most
// bytes. in are options for reading it, out for what is made of it.
func (r *Reader) take(ctx context.Context, at time.Duration, most int, in []string, out ...string) ([]byte, error) {
	f := r.f
	url, _, done, err := f.s.loop.open(r)
	if err != nil {
		return nil, err
	}
	defer done()
	ctx, stop := context.WithTimeout(ctx, windowLimit)
	defer stop()
	defer context.AfterFunc(r.ctx, stop)() // the store closes

	args := []string{"-hide_banner", "-nostdin", "-loglevel", "error", "-threads", "2"}
	args = append(args, in...)
	args = append(args, safeInput()...)
	args = append(args, "-ss", strconv.FormatFloat(at.Seconds(), 'f', 3, 64), "-t", strconv.Itoa(int(Stretch.Seconds())), "-i", url, "-filter_threads", "1")
	args = append(args, out...)
	p, err := spawn(ctx, nil, url, f.s.opt.FFmpeg, append(args, "pipe:1")...)
	if err != nil {
		return nil, err
	}
	child.Lower(p.cmd)
	b, rerr := io.ReadAll(io.LimitReader(p.stdout, int64(most)+1))
	if len(b) > most {
		p.kill()
		return nil, errTooBig
	}
	werr := p.wait()
	if werr == nil && rerr == nil {
		return b, nil
	}
	f.mu.Lock()
	failed := f.failed // what the provider said, which ffmpeg only saw as a broken answer
	f.mu.Unlock()
	switch {
	case failed != nil:
		return nil, failed
	case ctx.Err() != nil:
		return nil, fmt.Errorf("film: listening took too long: %w", ctx.Err())
	case werr != nil:
		return nil, errors.Join(ErrNotMedia, werr)
	}
	return nil, fmt.Errorf("film: reading what the converter sent: %w", rerr)
}
