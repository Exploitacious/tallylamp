package live

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// Errors a caller can act on. Upstream errors (model.ErrLineBusy and the others)
// pass through as they are.
var (
	// ErrNoPicture: the source was open long enough and nothing playable came.
	ErrNoPicture = errors.New("live: no picture arrived in time")
	// ErrRevoked: the line was given to somebody else.
	ErrRevoked = errors.New("live: the line was taken back")
	// ErrLost: the source was playing, stopped, and did not come back.
	ErrLost = errors.New("live: the source stopped and did not come back")
	// ErrNoConverter: the stream needs ffmpeg and there is none, or it failed.
	ErrNoConverter = errors.New("live: this stream cannot be converted here")
	// ErrDisk: segments cannot be written.
	ErrDisk = errors.New("live: the reel cannot be written")
	// ErrClosed: the reader or the reel was closed.
	ErrClosed = errors.New("live: closed")
	// ErrNotHere: the reel has nothing of that channel and time.
	ErrNotHere = errors.New("live: nothing recorded there")

	errIdle = errors.New("live: nobody is watching")
)

// Stage is a step on the way to a picture, for the screen that waits for it.
type Stage string

const (
	Opening      Stage = "opening"
	Bytes        Stage = "bytes"        // the first media arrived
	Converting   Stage = "converting"   // the stream has to go through ffmpeg first
	Picture      Stage = "picture"      // the first segment can be played
	Reconnecting Stage = "reconnecting" // it was playing and stopped coming
	Ended        Stage = "ended"
)

// Event reports progress of an ingest.
type Event struct {
	Source  model.SourceID
	Channel string
	Stage   Stage
	After   time.Duration // since the grant
	Err     error         // for Ended; nil when it ended because nobody was watching
}

// Config sets a Reel up. Root and Open are required.
type Config struct {
	Root    string // directory for this package alone
	Open    model.Opener
	Hours   time.Duration // how far back a channel can be rewound; 4 h by default
	Bytes   int64         // how much disk the reel may use; 20 GB by default
	MinFree int64         // how much disk it leaves to others; 1 GB by default, negative for none
	Grace   time.Duration // how long an ingest outlives its last reader; 10 s by default
	FFmpeg  string        // path of the program; empty means nothing can be converted
	GPU     string        // render node for VAAPI, like /dev/dri/renderD128; empty means none

	// OnEvent and OnQuality are called from the ingest; they must not block.
	OnEvent   func(Event)
	OnQuality func(src model.SourceID, channel string, q model.Quality)

	Log *slog.Logger

	// Replaced in tests.
	stuck  time.Duration
	finish time.Duration
	now    func() time.Time
	write  func(path string, b []byte) error
	free   func(path string) (int64, error)
}

const (
	defaultHours = 4 * time.Hour
	defaultBytes = 20 << 30
	defaultFree  = 1 << 30
	defaultGrace = 10 * time.Second

	// edgeKept is what is never evicted from a channel that is on.
	edgeKept = time.Minute
	// retiredFor is how long a file outlives its place in the playlist, for players
	// that act on a playlist they read just before.
	retiredFor = 30 * time.Second
)

// Reel records whatever channel is on and lets any number of screens play it.
// It implements model.Reel.
type Reel struct {
	cfg  Config
	log  *slog.Logger
	ctx  context.Context
	stop context.CancelFunc
	wg   sync.WaitGroup

	made     atomic.Int64 // pictures of segments, to name their files
	gpuFails atomic.Int32
	gpuBlind atomic.Int32 // decodes of HEVC in a row that the graphics card failed

	strained sync.Mutex
	strains  map[load]*strain

	mu      sync.Mutex
	changed chan struct{}      // closed and replaced whenever something a waiter may want happened
	shelves map[string]*shelf  // by shelf.key
	ingests map[string]*ingest // by ingest.key
	onAir   *ingest
	pins    map[*Pin]struct{}
	kept    map[string]*shelf // recordings that are open, by directory
	bytes   int64
	closed  bool
	tight   bool // the disk has made the reel shorter than it is set to be (room.go)

	pictures, voices places // the conversions of segments that run, and those that wait for their turn
}

var _ model.Reel = (*Reel)(nil)

// New opens the reel in cfg.Root and picks up what an earlier run left there.
func New(cfg Config) (*Reel, error) {
	if cfg.Root == "" || cfg.Open == nil {
		return nil, errors.New("live: a root directory and an opener are required")
	}
	def(&cfg.Hours, defaultHours)
	def(&cfg.Bytes, defaultBytes)
	def(&cfg.MinFree, defaultFree)
	def(&cfg.Grace, defaultGrace)
	def(&cfg.stuck, defaultStuck)
	def(&cfg.finish, defaultFinish)
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	if cfg.OnEvent == nil {
		cfg.OnEvent = func(Event) {}
	}
	if cfg.OnQuality == nil {
		cfg.OnQuality = func(model.SourceID, string, model.Quality) {}
	}
	if cfg.now == nil {
		cfg.now = time.Now
	}
	if cfg.write == nil {
		cfg.write = func(path string, b []byte) error { return os.WriteFile(path, b, 0o644) }
	}
	if cfg.free == nil {
		cfg.free = diskFree
	}
	r := &Reel{
		cfg:      cfg,
		log:      cfg.Log,
		changed:  make(chan struct{}),
		shelves:  map[string]*shelf{},
		ingests:  map[string]*ingest{},
		pins:     map[*Pin]struct{}{},
		kept:     map[string]*shelf{},
		strains:  map[load]*strain{},
		pictures: places{many: picturesAtOnce()},
		voices:   places{many: voicesAtOnce()},
	}
	r.ctx, r.stop = context.WithCancel(context.Background())
	if err := r.load(); err != nil {
		r.stop()
		return nil, err
	}
	r.wg.Go(r.keepTidy)
	return r, nil
}

func def[T int64 | time.Duration](v *T, d T) {
	if *v == 0 {
		*v = d
	}
}

func diskFree(path string) (int64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, err
	}
	return int64(st.Bavail) * int64(st.Bsize), nil
}

// load reads the shelves back. It deletes only what it has read and found to be
// empty or without a usable index.
func (r *Reel) load() error {
	if err := os.MkdirAll(r.cfg.Root, 0o755); err != nil {
		return fmt.Errorf("live: making the reel directory: %w", err)
	}
	// Conversions are cheap to make again and tied to readers that are gone.
	if err := os.RemoveAll(r.smallRoot()); err != nil {
		return fmt.Errorf("live: clearing old conversions: %w", err)
	}
	dirs, err := os.ReadDir(r.cfg.Root)
	if err != nil {
		return fmt.Errorf("live: reading the reel directory: %w", err)
	}
	for _, d := range dirs {
		if !d.IsDir() || !ours.MatchString(d.Name()) {
			continue
		}
		dir := filepath.Join(r.cfg.Root, d.Name())
		sh, err := loadShelf(dir, true)
		if err != nil && !errors.Is(err, errNoChannel) && !errors.Is(err, fs.ErrNotExist) {
			// It could not be read just now, which does not mean that it is worthless.
			r.log.Warn("a channel of the reel cannot be read and is left alone", "why", kind(err))
			continue
		}
		if err == nil && len(sh.segs) > 0 && sh.name == shelfName(sh.key()) {
			if err := sh.rewrite(sh.segs, sh.next, sh.disc); err != nil {
				return fmt.Errorf("live: %w", err)
			}
			r.shelves[sh.key()] = sh
			for _, s := range sh.segs {
				r.bytes += s.bytes
			}
			continue
		}
		if err := os.RemoveAll(dir); err != nil {
			return fmt.Errorf("live: removing an empty reel directory: %w", err)
		}
	}
	return nil
}

// Close stops every ingest, finishes the files and waits for both.
func (r *Reel) Close() {
	r.mu.Lock()
	r.closed = true
	r.wake()
	r.mu.Unlock()
	r.stop()
	r.wg.Wait()
	for _, sh := range r.shelves {
		sh.writing.Lock()
		sh.shut()
		sh.writing.Unlock()
	}
}

// SetLimits changes how much is kept. It takes effect within seconds.
func (r *Reel) SetLimits(hours time.Duration, bytes int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if hours > 0 {
		r.cfg.Hours = hours
	}
	if bytes > 0 {
		r.cfg.Bytes = bytes
	}
}

// wake lets everybody who waits look again. The caller holds mu.
func (r *Reel) wake() {
	close(r.changed)
	r.changed = make(chan struct{})
}

// Join implements model.Reel. g is called at most once per call, and only when
// the source is not coming in already; the line decides behind it who has to give
// way. Join returns as soon as the ingest is on its way: the reader's first
// playlist waits for the picture.
func (r *Reel) Join(ctx context.Context, src model.SourceID, channel string, g func() (model.Grant, error)) (model.LiveReader, error) {
	rd, err := r.join(ctx, src, channel, g)
	if err != nil {
		return nil, err
	}
	return rd, nil
}

func (r *Reel) join(ctx context.Context, src model.SourceID, channel string, g func() (model.Grant, error)) (*Reader, error) {
	return r.bring(ctx, &ingest{r: r, key: string(src), src: src, channel: channel, first: -1}, g)
}

// bring attaches to the ingest with the key of fresh, or gets fresh going.
func (r *Reel) bring(ctx context.Context, fresh *ingest, g func() (model.Grant, error)) (*Reader, error) {
	for {
		r.mu.Lock()
		if r.closed {
			r.mu.Unlock()
			return nil, ErrClosed
		}
		in := r.ingests[fresh.key]
		if in != nil && in.state == running {
			rd := r.attach(in)
			r.mu.Unlock()
			return rd, nil
		}
		if in == nil {
			r.ingests[fresh.key] = fresh
			r.mu.Unlock()
			return r.start(ctx, fresh, g)
		}
		// Somebody else is asking for the line for this source, or an ingest of it
		// is on its way out. Either is over soon.
		changed := r.changed
		r.mu.Unlock()
		select {
		case <-changed:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// start asks for the line and gets an ingest going.
func (r *Reel) start(ctx context.Context, in *ingest, g func() (model.Grant, error)) (*Reader, error) {
	var grant model.Grant
	var err error
	if in.past == nil || !in.past.here {
		if grant, err = g(); err == nil && ctx.Err() != nil {
			grant.Release() // whoever asked is gone
			err = ctx.Err()
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err == nil && r.closed {
		if grant != nil {
			grant.Release()
		}
		err = ErrClosed
	}
	if err != nil {
		delete(r.ingests, in.key)
		r.wake()
		return nil, err
	}
	past := int64(0)
	if in.past != nil {
		past = in.past.from.Unix()
	}
	sh := r.shelves[shelfKey(in.channel, past)]
	if sh == nil {
		sh = newShelf(r.cfg.Root, in.channel, past)
		r.shelves[sh.key()] = sh
	}
	sh.writers++
	in.sh, in.state, in.since = sh, running, r.cfg.now()
	in.taps.in, sh.live = in, &in.taps
	ictx, cancel := context.WithCancelCause(r.ctx)
	in.cancel = cancel
	if in.past == nil {
		r.onAir = in
	}
	rd := r.attach(in)
	r.wake()
	r.wg.Go(func() { in.run(ictx, grant, g) })
	return rd, nil
}

// attach adds a reader to a running ingest. The caller holds mu.
func (r *Reel) attach(in *ingest) *Reader {
	in.readers++
	if in.idle != nil {
		in.idle.Stop()
		in.idle = nil
	}
	rd := r.reader(in.sh)
	rd.in, rd.born = in, in.sh.next
	in.on = append(in.on, rd)
	if p := in.past; p != nil {
		rd.pin = r.pin(in.channel, p.start, p.to, in.sh)
		rd.pin.reader = rd
	}
	return rd
}

// OnAir implements model.Reel.
func (r *Reel) OnAir() (model.SourceID, string, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if in := r.onAir; in != nil && in.state == running {
		return in.src, in.channel, true
	}
	return "", "", false
}

// Span implements model.Reel. What was recorded live comes before what was brought in
// from the archive.
func (r *Reel) Span(channel string) []model.Stretch {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []model.Stretch
	for _, sh := range r.shelvesOf(channel) {
		out = append(out, stretches(sh.segs)...)
	}
	return out
}

// Usage is how much disk the reel takes, not counting what only recordings hold.
func (r *Reel) Usage() int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.bytes
}

// gpu is the device to encode with, or empty. A device that keeps failing is left
// alone until the next start: every try costs somebody a second.
func (r *Reel) gpu() string {
	if r.gpuFails.Load() >= 3 {
		return ""
	}
	return r.cfg.GPU
}

// ---- making room ----

// keepTidy removes what is too old while nothing else would notice.
func (r *Reel) keepTidy() {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-r.ctx.Done():
			return
		case <-t.C:
			r.trim(0, false)
		}
	}
}

// trim evicts the oldest segments until the reel is within its limits with room
// for need more bytes, and deletes files whose time has come. It never touches a
// segment that is pinned, being read, or at the edge of a channel that is on.
// With force it frees need bytes whatever the limits say, and at once: a write
// has just failed.
func (r *Reel) trim(need int64, force bool) {
	now := r.cfg.now()
	free := int64(math.MaxInt64)
	if r.cfg.MinFree > 0 {
		if f, err := r.cfg.free(r.cfg.Root); err != nil {
			r.log.Warn("cannot tell how much disk is free", "err", err)
		} else {
			free = f - r.cfg.MinFree - need
		}
	}

	r.mu.Lock()
	limit := r.cfg.Bytes - need
	if force {
		free = min(free, -need)
	}
	urgent := free < 0
	if urgent {
		limit = min(limit, r.bytes+free)
	}
	old := now.Add(-r.cfg.Hours)
	if r.cfg.MinFree > 0 && free != math.MaxInt64 && free >= roomEnough {
		r.tight = false
	}
	var dead []string
	for {
		sh, i := r.oldest()
		if sh == nil {
			break
		}
		s := sh.segs[i]
		if r.bytes <= limit && sh.age(s).After(old) {
			break
		}
		if urgent && sh.age(s).After(old) && r.bytes <= r.cfg.Bytes {
			r.tight = true // it goes for the disk's sake: neither its age nor the reel's size asked for that
		}
		sh.remove(i)
		r.bytes -= s.size()
		s.gone = now
		sh.retired = append(sh.retired, s)
	}
	for _, sh := range r.shelves {
		keep := sh.retired[:0]
		for _, s := range sh.retired {
			waits := !urgent && (len(sh.on) > 0 || sh.writers > 0) && now.Sub(s.gone) < retiredFor
			if s.refs > 0 || waits {
				keep = append(keep, s)
				continue
			}
			dead = append(dead, s.path())
			for _, q := range s.small {
				if q.path != "" {
					dead = append(dead, q.path)
				}
			}
		}
		clear(sh.retired[len(keep):])
		sh.retired = keep
		dead = append(dead, r.dropIdleSmall(sh, now)...)
	}
	for _, sh := range r.kept {
		dead = append(dead, r.dropIdleSmall(sh, now)...)
	}
	r.mu.Unlock()

	for _, path := range dead {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			r.log.Warn("cannot delete an old segment", "file", filepath.Base(path), "err", errors.Unwrap(err))
		}
	}
}

// age is what decides which segment goes first: when it was on air, or for the
// archive, which is old to begin with, when anybody last wanted it.
func (sh *shelf) age(s *segment) time.Time {
	if sh.past != 0 {
		return sh.used
	}
	return s.to()
}

// oldest finds the oldest segment that may go. The caller holds mu.
func (r *Reel) oldest() (*shelf, int) {
	var best *shelf
	at := 0
	for _, sh := range r.shelves {
		edge := time.Time{}
		if sh.past != 0 && (sh.writers > 0 || len(sh.on) > 0) {
			continue
		}
		if n := len(sh.segs); n > 0 && (sh.writers > 0 || len(sh.on) > 0) {
			edge = sh.segs[n-1].to().Add(-edgeKept)
		}
		for i, s := range sh.segs {
			if !edge.IsZero() && s.to().After(edge) {
				break
			}
			if s.pins > 0 || s.refs > 0 {
				continue
			}
			if best == nil || sh.age(s).Before(best.age(best.segs[at])) {
				best, at = sh, i
			}
			break
		}
	}
	return best, at
}

// add puts a finished segment on the shelf: file first, then the index, then the
// list that players see.
func (r *Reel) add(in *ingest, k *cut, q *model.Quality) error {
	sh := in.sh
	sh.writing.Lock()
	defer sh.writing.Unlock()

	r.mu.Lock()
	s := &segment{home: sh, n: sh.next, disc: sh.disc, dur: k.dur, lead: k.lead, bytes: int64(len(k.data)), key: k.key, quality: q}
	s.start, s.heard, s.spoken, s.mixed, s.final, s.lacks = k.start, k.heard, k.spoken, k.mixed, k.final, k.lacks
	var end time.Time
	var before *inside
	if n := len(sh.segs); n > 0 {
		end, before = sh.segs[n-1].to(), sh.segs[n-1].in
	}
	s.in = insideOf(k, before)
	breaks := k.disc || in.gap || in.first < 0
	if (breaks || apart(before, s.in)) && s.n > 0 {
		s.disc++
	}
	s.wall = in.stamp(k, end, breaks).UnixMicro()
	fresh := s.n == 0 || len(sh.segs) == 0
	compact := sh.lines > 2*len(sh.segs)+1000
	listed := sh.segs[:len(sh.segs):len(sh.segs)]
	r.mu.Unlock()

	if fresh || compact {
		if err := sh.rewrite(listed, s.n, sh.disc); err != nil {
			in.gap = true
			return fmt.Errorf("%w: %w", ErrDisk, err)
		}
	}
	path := s.path()
	err := r.put(sh, s, path, k.data)
	if err != nil {
		// Most likely the disk is full. Make room and try once more.
		r.trim(4*s.bytes, true)
		err = r.put(sh, s, path, k.data)
	}
	if err != nil {
		in.gap = true
		return fmt.Errorf("%w: %w", ErrDisk, err)
	}
	in.gap = false

	r.mu.Lock()
	sh.segs = append(sh.segs, s)
	sh.next, sh.disc, sh.used = s.n+1, s.disc, r.cfg.now()
	r.bytes += s.bytes
	in.last = s.n
	if s.in != before {
		in.gather() // it may have turned out to be in stereo, or in 5.1 at last
	}
	for _, rd := range in.on { // whoever is close to the edge will ask for it soon
		if _, near := rd.reaches(s, 0); near {
			if w, err := rd.way(s); err == nil {
				r.prepare(sh, s, w)
			}
		}
	}
	if in.first < 0 {
		in.first = s.n
	}
	for p := range r.pins {
		p.offer(sh, s)
	}
	over := r.bytes > r.cfg.Bytes
	r.wake()
	r.mu.Unlock()
	if over {
		r.trim(0, false)
	}
	return nil
}

func (r *Reel) put(sh *shelf, s *segment, path string, data []byte) error {
	err := r.cfg.write(path, data)
	if err == nil {
		err = sh.note(s)
	}
	if err != nil {
		if rm := os.Remove(path); rm != nil && !errors.Is(rm, fs.ErrNotExist) {
			err = errors.Join(err, rm)
		}
	}
	return err
}
