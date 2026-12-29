package film

import (
	"context"
	"errors"
	"io"
	"math"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// Reader is one viewer's handle on a film. It implements model.FilmReader.
type Reader struct {
	f      *file
	line   func(model.Priority) (model.Grant, error)
	ctx    context.Context
	cancel context.CancelFunc
	epoch  int
	m      *media
	once   sync.Once

	place time.Duration // up to where the player has asked for film; guarded by the file's lock
	brief bool          // a glance or a listen: it takes a little and leaves
	// direct: its player opens the file itself, so it reads the head of it and its index
	// wherever it starts, and nothing needs to be cut from it.
	direct bool
	// quit is set for a reader that listens (Listen): it ends it when somebody else wants the film.
	quit context.CancelCauseFunc
	away bool // nobody has heard of the viewer for a while; guarded by the file's lock

	mu    sync.Mutex
	plays []*Playback
}

var _ model.FilmReader = (*Reader)(nil)

// Open makes a source playable from its start. See OpenAt.
func (s *Store) Open(ctx context.Context, src model.SourceID, ext string, line func(model.Priority) (model.Grant, error)) (model.FilmReader, error) {
	r, err := s.OpenAt(ctx, src, ext, 0, line)
	if err != nil {
		return nil, err
	}
	return r, nil
}

// OpenAt makes a source playable from a position. When what is in the house can
// be played from there for a while, the line is not asked for before it returns.
// Otherwise line is called first, and its refusal (a *model.Busy) is the error.
//
// line is called again, from another goroutine, whenever the film needs the
// line back: with PriPerson while the viewer is short of film, with PriFetch
// while they have plenty.
func (s *Store) OpenAt(ctx context.Context, src model.SourceID, ext string, at time.Duration, line func(model.Priority) (model.Grant, error)) (*Reader, error) {
	return s.openAt(ctx, src, ext, at, line, opening{})
}

// opening is what kind of viewer opens a film.
type opening struct {
	brief  bool
	quit   context.CancelCauseFunc
	direct bool
	came   bool // it has just come in: the header is read as it is
}

func (s *Store) openAt(ctx context.Context, src model.SourceID, ext string, at time.Duration, line func(model.Priority) (model.Grant, error), how opening) (*Reader, error) {
	brief, quit := how.brief, how.quit
	of := 0
	if here, some := s.here(src); s.opt.Which != nil && !how.came && (some || brief) {
		// A look is for keeping what it finds, and throws nothing away that somebody fetched.
		if of = s.opt.Which(ctx, src, here); brief && (of == model.UnsureFile || some && of > 0 && of != here) {
			return nil, ErrUnsure
		}
	}
	s.mu.Lock()
	if err := s.another(src, of); err != nil {
		s.mu.Unlock()
		return nil, err
	}
	fresh := s.at(src) == nil
	f, err := s.get(src, ext)
	if err != nil {
		s.mu.Unlock()
		return nil, err
	}
	r := &Reader{f: f, line: line, place: at, brief: brief, quit: quit, direct: how.direct}
	r.ctx, r.cancel = context.WithCancel(s.ctx)
	f.mu.Lock()
	s.mu.Unlock()
	switch {
	case quit == nil:
		f.quitListening()
		f.used = time.Now()
	case len(f.readers) > 0 || !f.complete() && (!f.queued.IsZero() || f.pull != nil):
		// Listening never touches a film that somebody watches or that is coming in.
		f.mu.Unlock()
		r.cancel()
		return nil, ErrInUse
	}
	f.failed = nil
	r.epoch = f.epoch
	err = f.ensure()
	f.readers = append(f.readers, r)
	switch {
	case brief:
		f.look = f.look || fresh
	case f.look: // somebody has come to watch it: what is here is theirs, also after a restart
		f.look = false
		if f.total > 0 {
			err = errors.Join(err, f.save())
		}
	}
	f.mu.Unlock()
	if err != nil {
		r.Close()
		return nil, err
	}
	if err := r.start(ctx, at); err != nil {
		r.Close()
		return nil, err
	}
	return r, nil
}

// playableFor is how much film must be here to start without the line.
const playableFor = 30 * time.Second

func (r *Reader) start(ctx context.Context, at time.Duration) error {
	if ok, err := r.here(at); err != nil {
		return err
	} else if ok {
		r.f.s.schedule() // starts the puller if anything is missing
		return nil
	}
	if err := r.askForLine(ctx); err != nil {
		return err
	}
	r.f.mu.Lock() // the first answer may have shown that the provider's file changed
	r.epoch = r.f.epoch
	r.f.mu.Unlock()
	m, err := r.probe(ctx, pullIt, at)
	if errors.Is(err, ErrChanged) {
		r.f.mu.Lock()
		r.epoch = r.f.epoch
		r.f.mu.Unlock()
		m, err = r.probe(ctx, pullIt, at)
	}
	if err != nil {
		return err
	}
	r.learn(m)
	if r.quit == nil { // who listens goes where it needs to, and no earlier
		r.head(at)
	}
	return nil
}

func (r *Reader) learn(m *media) {
	r.f.mu.Lock()
	r.m = m // the puller looks at it, under this lock, to see how far ahead we are
	if r.quit == nil && r.place > 0 {
		r.f.focus = m.byteAt(r.place) // and goes there, not on from where the index ended
	}
	r.f.mu.Unlock()
}

// here says whether the film's index and enough film from at are in the house.
func (r *Reader) here(at time.Duration) (bool, error) {
	f := r.f
	f.mu.Lock()
	known, complete := f.total > 0 && len(f.have) > 0, f.complete()
	f.mu.Unlock()
	if !known {
		return false, nil
	}
	m, err := r.probe(r.ctx, noWait, at)
	if errors.Is(err, ErrNotHere) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	r.learn(m)
	f.mu.Lock()
	defer f.mu.Unlock()
	return complete || f.ahead(m, at) >= min(playableFor, m.info.Duration-at-time.Second), nil
}

// askForLine waits until the line is granted or refused.
func (r *Reader) askForLine(ctx context.Context) error {
	f := r.f
	var c chan error
	ask := func(p *puller) { // with the lock held
		c = make(chan error, 1)
		p.asks = append(p.asks, c)
		p.handOver()
		p.nudge()
	}
	f.mu.Lock()
	if p := f.pull; p != nil && p.lent() {
		// A glance or a listen has the line, which is not ours to watch on. Ask before anything
		// ends its read, so that the answer to the next claim is heard here.
		ask(p)
	}
	f.mu.Unlock()
	f.s.schedule()
	if c == nil {
		f.mu.Lock()
		p := f.pull
		if p == nil || p.held && p.ctx.Err() == nil && !p.lent() {
			err := f.failed
			f.mu.Unlock()
			return err
		}
		ask(p)
		f.mu.Unlock()
	}
	select {
	case err := <-c:
		return err
	case <-ctx.Done():
		return context.Cause(ctx)
	case <-r.ctx.Done():
		return ErrClosed
	}
}

// head sends the puller to where the viewer will start, before the player has
// asked for anything.
func (r *Reader) head(at time.Duration) {
	off := r.m.byteAt(at)
	f := r.f
	f.mu.Lock()
	f.focus = off
	missing := !f.complete() && f.have.reach(off) == off
	f.mu.Unlock()
	if !missing {
		return
	}
	f.s.wg.Add(1)
	go func() {
		defer f.s.wg.Done()
		var b [1]byte
		_, err := f.read(r.ctx, nil, r.epoch, b[:], 1, off, pullIt)
		if err != nil {
			f.s.log.Debug("film: could not get ahead of the player", "err", err)
		}
	}()
}

// Info says what the film is made of.
func (r *Reader) Info() model.FilmInfo { return r.m.info }

// Status says how much of the film is here.
func (r *Reader) Status() model.FilmStatus {
	r.f.mu.Lock()
	defer r.f.mu.Unlock()
	return r.f.status()
}

// asked notes how far the player has got.
func (r *Reader) asked(at time.Duration) {
	r.f.mu.Lock()
	r.place = at
	r.f.mu.Unlock()
}

// ahead is how much film is in the house from a moment on without a gap. Called
// with the lock held.
func (f *file) ahead(m *media, from time.Duration) time.Duration {
	if f.complete() {
		return max(m.info.Duration-from, 0)
	}
	return max(m.timeAt(f.have.reach(m.byteAt(from)))-from, 0)
}

// Ahead is how many seconds after pos are in the house without a gap. It knows
// this only while the film is open, or complete.
func (s *Store) Ahead(src model.SourceID, pos float64) float64 {
	s.mu.Lock()
	f := s.at(src)
	s.mu.Unlock()
	if f == nil {
		return 0
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case f.media.m != nil:
		return f.ahead(f.media.m, time.Duration(pos*float64(time.Second))).Seconds()
	case f.complete():
		return math.MaxInt32 // all of it, however long that is
	}
	return 0
}

// byteAt is where in the file a moment is: exactly when the index reaches that
// far, else by proportion.
func (m *media) byteAt(at time.Duration) int64 {
	if m.index != nil {
		if cuts, ok := m.index.covers(at); ok {
			return cuts[find(cuts, at)].pos
		}
	}
	d := m.info.Duration
	if d <= 0 {
		return 0
	}
	return int64(float64(m.info.Bytes) * min(max(at.Seconds()/d.Seconds(), 0), 1))
}

// timeAt is the moment up to which the bytes before off are enough.
func (m *media) timeAt(off int64) time.Duration {
	if m.index != nil {
		if cuts, done, _ := m.index.list(); len(cuts) > 0 && (done || off < cuts[len(cuts)-1].pos) {
			i := sort.Search(len(cuts), func(i int) bool { return cuts[i].pos > off })
			return cuts[max(i-1, 0)].start
		}
	}
	if m.info.Bytes <= 0 {
		return 0
	}
	return time.Duration(float64(m.info.Duration) * float64(off) / float64(m.info.Bytes))
}

// size waits for the length of the file.
func (r *Reader) size(ctx context.Context, h how) (int64, error) {
	r.f.mu.Lock()
	n := r.f.total
	r.f.mu.Unlock()
	if n > 0 {
		return n, nil
	}
	var b [1]byte
	if _, err := r.f.read(ctx, r.ctx.Done(), r.epoch, b[:], 1, 0, h); err != nil {
		return 0, err
	}
	r.f.mu.Lock()
	defer r.f.mu.Unlock()
	return r.f.total, nil
}

// ReadAtContext reads the house copy, waiting for bytes that are on their way.
func (r *Reader) ReadAtContext(ctx context.Context, p []byte, off int64) (int, error) {
	return r.source(ctx, pullIt).ReadAt(p, off)
}

// File is the file as it is. Reads wait for bytes to arrive.
func (r *Reader) File() io.ReadSeeker { return r.file(r.ctx) }

func (r *Reader) file(ctx context.Context) io.ReadSeeker {
	return &fileReader{ctx: ctx, r: r, size: r.m.info.Bytes, patient: filePatience}
}

// Rest says that nobody has heard of the viewer for a while, or that they are back. What is
// here still plays for them, but nothing is brought in on their behalf.
func (r *Reader) Rest(away bool) {
	f := r.f
	f.mu.Lock()
	changed := r.away != away
	r.away = away
	if changed && away && f.pull != nil {
		f.pull.cancel() // if it is wanted for later, or by somebody else, it goes on as theirs
	}
	f.tend()
	f.mu.Unlock()
	if changed {
		f.s.schedule()
	}
}

// Close ends the viewer's hold on the film. The puller stops unless someone
// else watches it or it is queued.
func (r *Reader) Close() {
	r.once.Do(func() {
		r.cancel()
		r.mu.Lock()
		plays := r.plays
		r.plays = nil
		r.mu.Unlock()
		for _, p := range plays {
			if p.conv != nil {
				p.conv.close()
			}
		}
		f := r.f
		f.mu.Lock()
		f.readers = slices.DeleteFunc(f.readers, func(x *Reader) bool { return x == r })
		if r.quit == nil {
			f.used = time.Now()
		}
		if f.total > 0 {
			if err := f.save(); err != nil {
				f.s.log.Warn("film: could not save when it was watched", "err", err)
			}
		}
		empty := f.total == 0 && f.queued.IsZero()
		f.tend()
		f.idle()
		f.mu.Unlock()
		if empty {
			f.s.forget(f)
		}
		f.s.schedule()
	})
}

// forget removes a file of which nothing ever arrived.
func (s *Store) forget(f *file) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.readers) == 0 && f.total == 0 && f.queued.IsZero() && s.files[f.src] == f {
		f.gone = true
		f.tend()
		delete(s.files, f.src)
	}
}

// source reads for one request, which ends with the reader if not before.
func (r *Reader) source(ctx context.Context, h how) source {
	return &window{ctx: ctx, gone: r.ctx.Done(), f: r.f, epoch: r.epoch, how: h}
}

// lasting reads for work that everyone watching the film shares.
func (r *Reader) lasting(life context.Context, h how) source {
	return &window{ctx: life, f: r.f, epoch: r.epoch, how: h}
}

// window is a source: the house copy as one request sees it.
type window struct {
	ctx   context.Context
	gone  <-chan struct{}
	f     *file
	epoch int
	how   how
}

func (w *window) ReadSome(p []byte, least int, off int64) (int, error) {
	return w.f.read(w.ctx, w.gone, w.epoch, p, least, off, w.how)
}

func (w *window) ReadAt(p []byte, off int64) (int, error) {
	n := 0
	for n < len(p) {
		// In steps, so that a long read is served as it arrives and a slow
		// line is not taken for a dead one.
		step := min(len(p)-n, 256<<10)
		m, err := w.f.read(w.ctx, w.gone, w.epoch, p[n:], step, off+int64(n), w.how)
		n += m
		if err != nil {
			return n, err
		}
	}
	return n, nil
}

func (w *window) still() source {
	c := *w
	c.how = noWait
	return &c
}

// fileReader is the whole file as a stream.
type fileReader struct {
	ctx     context.Context
	r       *Reader
	pos     int64
	size    int64
	patient time.Duration // how long to go on after a read has waited too long
}

// A browser that plays the file itself takes a broken answer for a broken film,
// so it is kept waiting while the line is elsewhere; the status says why.
const filePatience = 10 * time.Minute

func (f *fileReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	began := time.Now()
	for {
		n, err := f.r.f.read(f.ctx, f.r.ctx.Done(), f.r.epoch, p, 1, f.pos, pullIt)
		if errors.Is(err, ErrWait) && f.ctx.Err() == nil && time.Since(began) < f.patient {
			continue
		}
		f.pos += int64(n)
		if f.r.m != nil {
			f.r.asked(f.r.m.timeAt(f.pos))
		}
		return n, err
	}
}

func (f *fileReader) Seek(off int64, whence int) (int64, error) {
	switch whence {
	case io.SeekCurrent:
		off += f.pos
	case io.SeekEnd:
		off += f.size
	}
	if off < 0 {
		return 0, errors.New("film: seek before the start")
	}
	f.pos = off
	return off, nil
}
