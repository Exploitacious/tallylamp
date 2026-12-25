//go:build unix

package film

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// disk is one of a certain size that this store shares with others.
type disk struct {
	dir   string
	size  int64        // free for films when nothing is on it, the reserve aside
	other atomic.Int64 // what others have written to it
}

// used is what the files of the store really take: they are as long as the film from the start.
func (d *disk) used() (n int64) {
	list, _ := filepath.Glob(filepath.Join(d.dir, "*.film"))
	for _, name := range list {
		if st, err := os.Stat(name); err == nil {
			n += st.Sys().(*syscall.Stat_t).Blocks * 512
		}
	}
	return n
}

func (d *disk) free(string) (int64, error) { return diskReserve + d.left(), nil }

func (d *disk) left() int64 { return d.size - d.used() - d.other.Load() }

// watch is a viewer of a film of a megabyte a minute.
func watch(t *testing.T, s *Store, l *line, size int64) *Reader {
	r := rawReader(t, s, l)
	r.f.mu.Lock()
	r.m = &media{info: model.FilmInfo{Bytes: size, Duration: time.Duration(size>>20) * time.Minute}}
	r.f.mu.Unlock()
	return r
}

// A film that is larger than what is free on the disk comes in as it is watched, not as fast as
// it can. When the disk is full it stops short of what is left for live television, says why, and
// goes on when there is room.
func TestAFilmLargerThanTheDisk(t *testing.T) {
	const size = 160 << 20
	d := &disk{dir: t.TempDir(), size: 90 << 20}
	p := &provider{path: bigFile(t, size)}
	s := newStore(t, Options{Dir: d.dir, Upstream: p, Budget: 10 << 20, Wait: 2 * time.Second, free: d.free}) // longer than a slow machine takes to see that the disk is full
	l := &line{}
	r := watch(t, s, l, size)
	at(t, r, 0)
	paused := func() bool { st := s.Status(src); return st.Short && !st.Fetching && l.live.Load() == 0 }
	until(t, "it stops when there is enough for now", paused)
	time.Sleep(200 * time.Millisecond)
	if st := s.Status(src); st.Have > 40<<20 || !paused() || st.Waiting != "" {
		t.Errorf("read ahead on a disk that is short: %+v", st)
	}

	var err error
	off := int64(0)
	for ; off < size && err == nil; off += 256 << 10 {
		r.asked(time.Duration(off>>20) * time.Minute)
		_, err = r.ReadAtContext(t.Context(), make([]byte, 4), off)
	}
	var late *WaitError
	if !errors.As(err, &late) || late.For != "disk" || !errors.Is(err, ErrNoRoom) || off < 60<<20 {
		t.Fatalf("at %d MB: %v", off>>20, err)
	}
	if left := d.left(); left < 0 {
		t.Errorf("%d MB of what others need were taken", -left>>20)
	}
	if opens, _ := p.seen(); len(opens) > 8 {
		t.Errorf("the provider was asked %d times", len(opens))
	}
	go func() { _, _ = r.ReadAtContext(t.Context(), make([]byte, 4), off) }()
	until(t, "the status says so", func() bool { return s.Status(src).Waiting == "disk" })

	soon, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if err := (&Reader{f: r.f, line: l.claim, ctx: r.ctx}).askForLine(soon); !errors.Is(err, ErrNoRoom) {
		t.Errorf("somebody else who wants to begin it now: %v", err)
	}

	d.other.Store(-2 * size) // somebody deleted recordings
	until(t, "the rest comes in", func() bool { st := s.Status(src); return st.Complete && !st.Short })
	if got := sum(t, io.NewSectionReader(readerAt{r}, 0, size)); got != sumFile(t, p.path) {
		t.Error("the house copy differs")
	}
}

// Others write to the disk while a film comes in for later: it makes way, and says why.
func TestAQueuedFilmMakesWay(t *testing.T) {
	const size = 160 << 20
	d := &disk{dir: t.TempDir(), size: 2 * size}
	l := &line{}
	p := &provider{path: bigFile(t, size), rate: 200 << 20}
	s := newStore(t, Options{Dir: d.dir, Upstream: p, free: d.free,
		Background: func(context.Context, model.SourceID) (model.Grant, error) { return l.claim(model.PriFetch) }})
	if err := s.Fetch(t.Context(), src, "mkv"); err != nil {
		t.Fatal(err)
	}
	until(t, "it comes in", func() bool { return s.Status(src).Have > 20<<20 })
	d.other.Store(size + size/2)
	until(t, "it stops", func() bool { st := s.Status(src); return st.Waiting == "disk" && !st.Queued && l.live.Load() == 0 })
	if st := s.Status(src); st.Complete || d.left() < 0 {
		t.Errorf("%+v, %d MB left", st, d.left()>>20)
	}
}

// Whoever starts a film on a full disk hears it at once.
func TestStartingAFilmOnAFullDisk(t *testing.T) {
	d := &disk{dir: t.TempDir(), size: 1 << 20}
	p := &provider{path: film(t, "heavy.mkv")}
	s := newStore(t, Options{Dir: d.dir, Upstream: p, free: d.free})
	l := &line{}
	began := time.Now()
	if _, err := s.OpenAt(t.Context(), src, "mkv", 0, l.claim); !errors.Is(err, ErrNoRoom) || time.Since(began) > 5*time.Second {
		t.Errorf("after %v: %v", time.Since(began), err)
	}
	until(t, "the line is given back", func() bool { return l.live.Load() == 0 })
	if opens, _ := p.seen(); len(opens) != 1 || d.left() < 0 {
		t.Errorf("asked %d times, %d MB left", len(opens), d.left()>>20)
	}
}

// A provider can say of a film that it is larger than any disk. Nobody's films are deleted for it.
func TestNothingIsDeletedForWhatNeverFits(t *testing.T) {
	const size = 1 << 20
	d := &disk{dir: t.TempDir(), size: 100 << 20}
	p := &provider{path: bigFile(t, size)}
	l := &line{}
	s := newStore(t, Options{Dir: d.dir, Upstream: p, Budget: 50 << 20, free: d.free,
		Background: func(context.Context, model.SourceID) (model.Grant, error) { return l.claim(model.PriFetch) }})
	for _, id := range []model.SourceID{"movie:1", "movie:2"} {
		if err := s.Fetch(t.Context(), id, "mkv"); err != nil {
			t.Fatal(err)
		}
		until(t, string(id)+" is in the house", func() bool { return s.Status(id).Complete })
	}
	p.mu.Lock()
	p.grow = 1 << 40
	p.mu.Unlock()
	r := watch(t, s, l, 1<<40+size)
	at(t, r, size/2)
	if !s.Status("movie:1").Complete || !s.Status("movie:2").Complete || !s.Status(src).Short {
		t.Errorf("left: %+v", s.List())
	}
	r.Close()
	if err := s.Fetch(t.Context(), src, "mkv"); err != nil {
		t.Fatal(err)
	}
	until(t, "it is refused", func() bool { return s.Status(src).Waiting == "disk" })
	if !s.Status("movie:1").Complete || !s.Status("movie:2").Complete {
		t.Errorf("left: %+v", s.List())
	}
}
