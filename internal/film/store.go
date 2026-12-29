// Package film brings films into the house and plays them from there.
//
// A Store keeps one sparse file per source with a map of the parts that have
// arrived. One puller at a time holds the line: it reads from where a viewer
// needs bytes to the end of the file, then fills what is missing. Readers wait
// for bytes that are not here yet and never notice when they are.
//
// A Reader is one viewer's handle. It serves the file as it is, or a Playback:
// HLS cut from the same bytes, where every segment depends only on a stretch of
// the file. ffmpeg runs only for what a screen cannot decode.
package film

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// Options configure a Store.
type Options struct {
	Dir      string // where the films are kept
	Budget   int64  // bytes to keep; 0 means no limit
	Upstream model.Opener

	// Background asks for the line for films nobody is watching yet. Without
	// it, Fetch only remembers what to bring in.
	Background func(ctx context.Context, src model.SourceID) (model.Grant, error)

	// OnChange is called when the status of a film changes in a way worth
	// showing, at most about once a second per film. It must not block or call
	// the store.
	OnChange func(model.FilmStatus)

	// OnInfo is told what a film is made of whenever its header has been read, unless nobody can say
	// which file that was. It must not call the store.
	OnInfo func(model.SourceID, model.FilmInfo)

	// Which is asked before what is here of a film is read: here is the file that is here (model.Range.File),
	// and the answer is the one it has to be. 0 is for an engine that has one file under a number; where it
	// names one, a copy of another file, or of nobody knows which, is thrown away.
	Which func(ctx context.Context, src model.SourceID, here int) int

	// Wait is the longest a read waits for bytes before it gives up with
	// ErrWait. Default 20 s.
	Wait time.Duration

	FFmpeg  string // default "ffmpeg"
	FFprobe string // default "ffprobe"
	Render  string // the graphics card, such as /dev/dri/renderD128; empty: none
	Convert int    // pictures converted at once; default 2
	Log     *slog.Logger

	free func(dir string) (int64, error) // free disk space; nil means the real thing
}

// Store is the house copy of films. It implements model.Films.
type Store struct {
	opt    Options
	log    *slog.Logger
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	line   chan struct{} // held while an upstream read is open: never two, whatever the grants say
	conv   chan struct{} // held by each running conversion
	loop   loopback
	enc    encoder

	mu     sync.Mutex // taken before any file's lock, never after
	files  map[model.SourceID]*file
	moved  map[model.SourceID]model.SourceID // see Move
	budget int64
	closed bool
}

var _ model.Films = (*Store)(nil)

// Errors a reader can meet. Upstream errors come through wrapped.
var (
	ErrWait    = errors.New("film: the bytes did not arrive in time")
	ErrChanged = errors.New("film: the provider's file changed")
	ErrNotHere = errors.New("film: not in the house yet")
	ErrClosed  = errors.New("film: closed")
	ErrLength  = errors.New("film: the provider does not say how long the file is")
	ErrNoRoom  = errors.New("film: no room on the disk") // for more of a film somebody watches; or in the budget, for one nobody does
	ErrUnsure  = errors.New("film: nobody can say which file this is")
)

var (
	// Only these sources are files. The name becomes a file name, so it is
	// checked here once.
	sourceName = regexp.MustCompile(`^(movie|episode):[0-9]{1,18}$`)
	// Only files with these names are ours to delete.
	fileName = regexp.MustCompile(`^(movie|episode)-[0-9]{1,18}\.(json|film|tmp)$`)
)

const (
	metaSuffix = ".json"
	dataSuffix = ".film"
	tempSuffix = ".tmp"
	convDir    = ".tallylamp-converted"
)

// New opens the store in opt.Dir and picks up what is there.
func New(opt Options) (*Store, error) {
	if opt.Wait <= 0 {
		opt.Wait = 20 * time.Second
	}
	opt.FFmpeg = cmp.Or(opt.FFmpeg, "ffmpeg")
	opt.FFprobe = cmp.Or(opt.FFprobe, "ffprobe")
	if opt.Convert <= 0 {
		opt.Convert = 2
	}
	if opt.Log == nil {
		opt.Log = slog.New(slog.DiscardHandler)
	}
	if opt.free == nil {
		opt.free = diskFree
	}
	if err := os.MkdirAll(opt.Dir, 0o700); err != nil {
		return nil, fmt.Errorf("film: making the directory: %w", err)
	}
	s := &Store{opt: opt, log: opt.Log, files: map[model.SourceID]*file{}, moved: map[model.SourceID]model.SourceID{}, budget: opt.Budget,
		line: make(chan struct{}, 1), conv: make(chan struct{}, opt.Convert)}
	s.ctx, s.cancel = context.WithCancel(context.Background())
	if err := s.load(); err != nil {
		return nil, err
	}
	s.wg.Add(1)
	go func() { // so that no viewer waits for it
		defer s.wg.Done()
		s.find()
	}()
	s.schedule()
	return s, nil
}

// meta is what the disk remembers about a file.
type meta struct {
	Source model.SourceID `json:"source"`
	Ext    string         `json:"ext"`
	Total  int64          `json:"total"`
	Of     int            `json:"of,omitempty"` // see file.of
	Have   extents        `json:"have"`
	Used   time.Time      `json:"used"`
	Queued time.Time      `json:"queued,omitzero"`
	Look   bool           `json:"look,omitempty"` // see file.look
}

func (s *Store) load() error {
	if err := os.RemoveAll(filepath.Join(s.opt.Dir, convDir)); err != nil {
		return fmt.Errorf("film: clearing old conversions: %w", err)
	}
	list, err := os.ReadDir(s.opt.Dir)
	if err != nil {
		return fmt.Errorf("film: reading the directory: %w", err)
	}
	keep := map[string]bool{}
	for _, e := range list {
		if !fileName.MatchString(e.Name()) || !strings.HasSuffix(e.Name(), metaSuffix) {
			continue
		}
		f, err := s.loadOne(filepath.Join(s.opt.Dir, e.Name()))
		if err != nil {
			s.log.Warn("film: dropping a damaged entry", "err", err)
			continue
		}
		if f.look { // the server was cut off in the middle of a glance or a listen
			continue
		}
		s.files[f.src] = f
		keep[filepath.Base(f.base)+metaSuffix] = true
		keep[filepath.Base(f.base)+dataSuffix] = true
	}
	for _, e := range list {
		if keep[e.Name()] || !fileName.MatchString(e.Name()) {
			continue
		}
		if err := os.Remove(filepath.Join(s.opt.Dir, e.Name())); err != nil {
			return fmt.Errorf("film: removing a leftover: %w", err)
		}
	}
	return nil
}

func (s *Store) loadOne(path string) (*file, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m meta
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	if !sourceName.MatchString(string(m.Source)) || m.Total < 0 || !m.Have.sound(m.Total) {
		return nil, errors.New("unsound map")
	}
	f := s.newFile(m.Source, m.Ext)
	if f.base+metaSuffix != path {
		return nil, errors.New("misplaced map")
	}
	f.used, f.queued, f.look = m.Used, m.Queued, m.Look
	if m.Total == 0 {
		if m.Queued.IsZero() {
			return nil, errors.New("empty")
		}
		return f, nil
	}
	st, err := os.Stat(f.base + dataSuffix)
	if err != nil {
		return nil, err
	}
	if st.Size() != m.Total {
		return nil, errors.New("the file is not the length its map says")
	}
	f.total, f.of, f.have = m.Total, m.Of, m.Have
	return f, nil
}

func (s *Store) newFile(src model.SourceID, ext string) *file {
	return &file{
		s: s, src: src, ext: ext,
		base:  filepath.Join(s.opt.Dir, strings.ReplaceAll(string(src), ":", "-")),
		waits: map[*wait]struct{}{},
		used:  time.Now(),
	}
}

// get returns the file for src, making it when needed.
func (s *Store) get(src model.SourceID, ext string) (*file, error) {
	if !sourceName.MatchString(string(src)) {
		return nil, fmt.Errorf("film: %q is not a film or an episode", src)
	}
	if s.closed {
		return nil, ErrClosed
	}
	f := s.at(src)
	if f == nil {
		f = s.newFile(src, ext)
		s.files[src] = f
	}
	return f, nil
}

// Fetch queues a film to be brought in when nobody needs the line. The queue
// survives a restart.
func (s *Store) Fetch(_ context.Context, src model.SourceID, ext string) error {
	s.mu.Lock()
	f, err := s.get(src, ext)
	if err != nil {
		s.mu.Unlock()
		return err
	}
	f.mu.Lock()
	keep := f.look // now it is wanted for itself
	f.look = false
	if !f.complete() && f.queued.IsZero() {
		f.quitListening()
		f.queued = time.Now()
		f.failed = nil
		keep = true
	}
	if keep {
		err = f.save()
	}
	f.mu.Unlock()
	s.mu.Unlock()
	s.schedule()
	return err
}

// here is what is here of a film: of which file, and whether there is anything.
func (s *Store) here(src model.SourceID) (of int, some bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f := s.at(src)
	if f == nil {
		return 0, false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.of, f.total > 0
}

// another throws away what is here of a film when it is not of the file of, and keeps its place in the
// queue. Who is watching it keeps it. When nobody can say which file that has to be, a copy nothing is
// known about becomes one that nobody can name, and its header is not told. Called with the lock held.
func (s *Store) another(src model.SourceID, of int) error {
	f := s.at(src)
	if f == nil || of == 0 {
		return nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if of == model.UnsureFile && f.of == 0 {
		f.of = of
	}
	if of == model.UnsureFile || f.total == 0 || f.of == of || len(f.readers) > 0 {
		return nil
	}
	queued := f.queued
	if err := s.drop(f); err != nil || queued.IsZero() {
		return err
	}
	g := s.newFile(src, f.ext)
	g.queued, s.files[src] = queued, g
	return g.save()
}

// lookInside reads the header of a film that came in while nobody watched, from the disk.
func (s *Store) lookInside(src model.SourceID, ext string) {
	r, err := s.openAt(s.ctx, src, ext, 0, func(model.Priority) (model.Grant, error) { return nil, ErrClosed }, opening{came: true})
	if err != nil {
		s.log.Debug("film: what came in could not be looked at", "source", src, "err", err)
		return
	}
	r.Close()
}

// Glance reads the header of a film and nothing more: what is spoken in it and which subtitles it has.
// What came in for that goes again, unless some of the film was here before or somebody has begun to
// watch it meanwhile. No other film makes room for it. line is as for OpenAt.
func (s *Store) Glance(ctx context.Context, src model.SourceID, ext string, line func(model.Priority) (model.Grant, error)) (info model.FilmInfo, err error) {
	r, err := s.openAt(ctx, src, ext, 0, line, opening{brief: true})
	if err == nil {
		info = r.Info()
		r.Close()
	}
	return info, errors.Join(err, s.putBack(src))
}

// putBack deletes what came in of a film for a look into it, unless somebody has begun to watch it
// or asked for it meanwhile (see file.look).
func (s *Store) putBack(src model.SourceID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	f := s.at(src)
	if f == nil {
		return nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.look || len(f.readers) > 0 || !f.queued.IsZero() {
		return nil
	}
	return s.drop(f)
}

// Unfetch takes a film off the queue. What has arrived stays.
func (s *Store) Unfetch(src model.SourceID) error {
	s.mu.Lock()
	f := s.at(src)
	s.mu.Unlock()
	if f == nil {
		return nil
	}
	f.mu.Lock()
	f.queued = time.Time{}
	err := f.save()
	f.mu.Unlock()
	s.schedule()
	return err
}

// LineFree tells the store the line may be free, so that waiting work asks for
// it now instead of at its next try.
func (s *Store) LineFree() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, f := range s.files {
		f.mu.Lock()
		if f.pull != nil {
			f.pull.nudge()
		}
		f.mu.Unlock()
	}
}

// schedule decides which queued film, if any, may use the line: the oldest,
// and only while no viewer's film is coming in.
func (s *Store) schedule() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.settle()
	var first *file
	watched := false
	for _, f := range s.files {
		f.mu.Lock()
		if !f.complete() && f.failed == nil {
			if f.watched() {
				watched = true
			} else if !f.queued.IsZero() && (first == nil || f.queued.Before(first.queued)) {
				first = f
			}
		}
		f.mu.Unlock()
	}
	if watched || s.opt.Background == nil {
		first = nil
	}
	for _, f := range s.files {
		f.mu.Lock()
		f.turn = f == first
		f.tend()
		f.mu.Unlock()
	}
}

// Status says how much of a film is here.
func (s *Store) Status(src model.SourceID) model.FilmStatus {
	s.mu.Lock()
	f := s.at(src)
	s.mu.Unlock()
	if f == nil {
		return model.FilmStatus{Source: src}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.status()
}

// List is every film that is at least partly here or queued, most recently
// watched first.
func (s *Store) List() []model.FilmStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	files := make([]*file, 0, len(s.files))
	used := map[*file]time.Time{}
	for _, f := range s.files {
		f.mu.Lock()
		if f.total > 0 || !f.queued.IsZero() {
			files = append(files, f)
			used[f] = f.used
		}
		f.mu.Unlock()
	}
	slices.SortFunc(files, func(a, b *file) int { return used[b].Compare(used[a]) })
	out := make([]model.FilmStatus, len(files))
	for i, f := range files {
		f.mu.Lock()
		out[i] = f.status()
		f.mu.Unlock()
	}
	return out
}

// Bytes is how much disk the films use.
func (s *Store) Bytes() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	var n int64
	for _, f := range s.files {
		f.mu.Lock()
		n += f.have.sum()
		f.mu.Unlock()
	}
	return n
}

// Remove deletes a film from the house. It refuses while someone watches it; a listen is not
// somebody, and ends.
func (s *Store) Remove(src model.SourceID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	f := s.at(src)
	if f == nil {
		return nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if slices.ContainsFunc(f.readers, func(r *Reader) bool { return r.quit == nil }) {
		return errors.New("film: someone is watching it")
	}
	f.quitListening()
	return s.drop(f)
}

// drop deletes a file. Both locks are held.
func (s *Store) drop(f *file) error {
	f.queued, f.turn = time.Time{}, false
	f.gone = true
	f.tend()
	f.failWaits(ErrClosed)
	f.closeData()
	delete(s.files, f.src)
	err := os.Remove(f.base + metaSuffix)
	if err2 := os.Remove(f.base + dataSuffix); err == nil || errors.Is(err, fs.ErrNotExist) {
		err = err2
	}
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	return err
}

// SetBudget changes the byte budget and makes room for it.
func (s *Store) SetBudget(bytes int64) {
	s.mu.Lock()
	s.budget = bytes
	s.mu.Unlock()
	s.room(nil, 0, 0)
}

// spare says whether the file may be deleted for room. A puller that has just
// finished counts as gone. Called with the lock held.
func (f *file) spare() bool {
	return len(f.readers) == 0 && (f.complete() || f.queued.IsZero() && f.pull == nil)
}

// diskReserve is what the store leaves free on the disk, for live television, recordings and
// the database. It is more than the reel leaves (live.Config.MinFree, 1 GB): that throws its
// own past away below it, which must not happen for a film.
const diskReserve = 1536 << 20

// room deletes films, the least recently watched first, until extra bytes for f
// fit the budget and spare bytes fit the disk. It never touches a film that is
// open or coming in, deletes nothing for what would not fit even then, and says
// which of the two it achieved.
func (s *Store) room(f *file, extra, spare int64) (budget, disk bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	type idle struct {
		f    *file
		used time.Time
		size int64
	}
	var list []idle
	total := extra
	for _, g := range s.files {
		g.mu.Lock()
		size := g.have.sum()
		total += size
		if g != f && g.spare() {
			list = append(list, idle{g, g.used, size})
		}
		g.mu.Unlock()
	}
	slices.SortFunc(list, func(a, b idle) int { return a.used.Compare(b.used) })
	short := int64(0)
	if spare > 0 {
		free, err := s.opt.free(s.opt.Dir)
		if err != nil {
			s.log.Warn("film: free disk space is unknown", "err", err)
		} else {
			short = spare + diskReserve - free
		}
	}
	most := int64(0) // that deleting can bring
	for _, i := range list {
		most += i.size
	}
	over := func() bool { return s.budget > 0 && total > s.budget }
	forBudget := extra == 0 || total-most <= s.budget
	forDisk := short <= most
	for _, i := range list {
		if !(forBudget && over()) && !(forDisk && short > 0) {
			break
		}
		i.f.mu.Lock()
		if i.f.spare() {
			if err := s.drop(i.f); err != nil {
				s.log.Warn("film: could not delete a film to make room", "err", err)
			} else {
				total -= i.size
				short -= i.size
			}
		}
		i.f.mu.Unlock()
	}
	return !over(), short <= 0
}

// roomForLittle says whether the disk takes a few megabytes. It deletes nothing for them.
func (s *Store) roomForLittle() bool {
	free, err := s.opt.free(s.opt.Dir)
	if err != nil {
		s.log.Warn("film: free disk space is unknown", "err", err)
		return true
	}
	return free >= diskReserve+lookEvery
}

// Close stops everything: the puller, conversions and open readers.
func (s *Store) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	var readers []*Reader
	for _, f := range s.files {
		f.mu.Lock()
		readers = append(readers, f.readers...)
		f.mu.Unlock()
	}
	s.mu.Unlock()
	for _, r := range readers {
		r.Close()
	}
	s.cancel()
	s.loop.close()
	s.mu.Lock()
	for _, f := range s.files {
		f.mu.Lock()
		f.tend() // starts nothing any more; after it nobody else does either
		f.mu.Unlock()
	}
	s.mu.Unlock()
	s.wg.Wait()
	s.mu.Lock()
	defer s.mu.Unlock()
	var first error
	for _, f := range s.files {
		f.mu.Lock()
		if f.total > 0 || !f.queued.IsZero() {
			if err := f.save(); err != nil && first == nil {
				first = err
			}
		}
		f.closeData()
		f.mu.Unlock()
	}
	return first
}
