package film

import (
	"context"
	"crypto/md5"
	"errors"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

func sum(t testing.TB, r io.Reader) [16]byte {
	t.Helper()
	h := md5.New()
	if _, err := io.Copy(h, r); err != nil {
		t.Fatal(err)
	}
	return [16]byte(h.Sum(nil))
}

func sumFile(t testing.TB, path string) [16]byte {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	return sum(t, f)
}

// raw is a store entry opened without looking inside the file, for tests of
// arrival alone.
func rawReader(t testing.TB, s *Store, l *line) *Reader {
	t.Helper()
	s.mu.Lock()
	f, err := s.get(src, "mkv")
	s.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	r := &Reader{f: f, line: l.claim, m: &media{info: model.FilmInfo{Bytes: 1 << 32, Duration: time.Hour}}}
	r.ctx, r.cancel = context.WithCancel(s.ctx)
	f.mu.Lock()
	r.epoch = f.epoch
	if err := f.ensure(); err != nil {
		t.Error(err)
	}
	f.readers = append(f.readers, r)
	f.tend()
	f.mu.Unlock()
	t.Cleanup(r.Close)
	return r
}

func bigFile(t testing.TB, size int) string {
	t.Helper()
	b := make([]byte, size)
	x := uint32(1)
	for i := range b {
		x = x*1664525 + 1013904223
		b[i] = byte(x >> 24)
	}
	path := filepath.Join(t.TempDir(), "big")
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func at(t testing.TB, r *Reader, off int64) {
	t.Helper()
	var b [4]byte
	if _, err := r.ReadAtContext(t.Context(), b[:], off); err != nil {
		t.Fatalf("reading at %d: %v", off, err)
	}
}

// upTo reads from the start, as a player does.
func upTo(t testing.TB, r *Reader, end int64) {
	t.Helper()
	for off := int64(0); off <= end; off += 256 << 10 {
		at(t, r, off)
	}
}

// The puller goes where a reader needs bytes, comes back for the gaps, holds the
// line once, opens the provider once at a time, and lets go when it is done.
func TestPullerServesAndFills(t *testing.T) {
	const size = 24 << 20
	p := &provider{path: bigFile(t, size), latency: 30 * time.Millisecond, rate: 40 << 20}
	s := newStore(t, Options{Upstream: p})
	l := &line{}
	r := rawReader(t, s, l)
	at(t, r, 0)
	at(t, r, size-4)
	at(t, r, 100<<10)
	at(t, r, 12<<20)
	until(t, "the film is complete", func() bool { return s.Status(src).Complete })
	until(t, "the line is given back", func() bool { return l.live.Load() == 0 })
	if got := sum(t, io.NewSectionReader(readerAt{r}, 0, size)); got != sumFile(t, p.path) {
		t.Error("the house copy differs")
	}
	opens, over := p.seen()
	if over > 0 || l.most.Load() > 1 {
		t.Errorf("%d times two connections, %d grants at once", over, l.most.Load())
	}
	if len(opens) > 6 {
		t.Errorf("%d opens for four places: %v", len(opens), opens)
	}
	r.Close()

	// Complete: never the line again, not even after a restart.
	l.take(&model.Busy{})
	if _, err := s.OpenAt(t.Context(), src, "mkv", 0, l.claim); errors.Is(err, ErrNotHere) || errors.As(err, new(*model.Busy)) {
		t.Errorf("a complete file asked for the line: %v", err)
	}
	if n, _ := p.seen(); len(n) != len(opens) {
		t.Error("a complete file was fetched again")
	}
}

type readerAt struct{ r *Reader }

func (r readerAt) ReadAt(p []byte, off int64) (int, error) {
	return r.r.ReadAtContext(context.Background(), p, off)
}

// Two places read in turn do not make the puller run back and forth.
func TestPullerDoesNotThrash(t *testing.T) {
	const size = 64 << 20
	p := &provider{path: bigFile(t, size), latency: 50 * time.Millisecond, rate: 16 << 20}
	s := newStore(t, Options{Upstream: p})
	r := rawReader(t, s, &line{})
	for i := range int64(40) {
		at(t, r, i*300<<10)
		at(t, r, 40<<20+i*300<<10)
	}
	if opens, _ := p.seen(); len(opens) > 14 {
		t.Errorf("%d opens for two streams of reads", len(opens))
	}
}

// Losing the line stops the fetch and nothing else: what is here plays on, a
// read beyond it waits and says for what, and the fetch goes on when the line
// is free.
func TestLineTakenAway(t *testing.T) {
	const size = 16 << 20
	p := &provider{path: bigFile(t, size), latency: 10 * time.Millisecond, rate: 4 << 20}
	s := newStore(t, Options{Upstream: p, Wait: 300 * time.Millisecond})
	l := &line{}
	r := rawReader(t, s, l)
	upTo(t, r, 1<<20)
	l.take(&model.Busy{Holder: model.LineUse{Title: "News"}})
	until(t, "the line is given back", func() bool { return l.live.Load() == 0 })
	if p.mu.Lock(); p.open != 0 {
		t.Error("the connection outlived the grant")
	}
	p.mu.Unlock()
	at(t, r, 500<<10)

	began := time.Now()
	_, err := r.ReadAtContext(t.Context(), make([]byte, 4), size-4)
	var late *WaitError
	var busy *model.Busy
	if !errors.As(err, &late) || late.For != "line" || !errors.As(err, &busy) || busy.Holder.Title != "News" {
		t.Errorf("waiting beyond what is here: %v", err)
	}
	if d := time.Since(began); d > 2*time.Second {
		t.Errorf("gave up after %v", d)
	}

	l.take(nil)
	s.LineFree()
	until(t, "the film is complete", func() bool { return s.Status(src).Complete })
	if got := sum(t, io.NewSectionReader(readerAt{r}, 0, size)); got != sumFile(t, p.path) {
		t.Error("the house copy differs")
	}
	if _, over := p.seen(); over > 0 {
		t.Errorf("%d times two connections", over)
	}
}

func TestStatusWhileWaiting(t *testing.T) {
	p := &provider{path: bigFile(t, 8<<20), rate: 1 << 20}
	s := newStore(t, Options{Upstream: p, Wait: 2 * time.Second})
	l := &line{}
	r := rawReader(t, s, l)
	upTo(t, r, 768<<10)
	if st := s.Status(src); !st.Fetching || st.BytesSec < 500<<10 || st.BytesSec > 2<<20 || st.ETA.IsZero() {
		t.Errorf("while it comes in: %+v", st)
	}
	l.take(&model.Busy{})
	go r.ReadAtContext(t.Context(), make([]byte, 4), 7<<20)
	until(t, "the status says what it waits for", func() bool { return s.Status(src).Waiting == "line" && !s.Status(src).Fetching })
}

// What had arrived survives a restart, a cut connection and a kill; a file that
// changed at the provider does not.
func TestSurvival(t *testing.T) {
	const size = 12 << 20
	dir := t.TempDir()
	p := &provider{path: bigFile(t, size), rate: 8 << 20, broken: 3 << 20}
	s, err := New(Options{Dir: dir, Upstream: p})
	if err != nil {
		t.Fatal(err)
	}
	r := rawReader(t, s, &line{})
	upTo(t, r, 5<<20) // across the first cut
	r.Close()
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	before, _ := p.seen()

	s = newStore(t, Options{Dir: dir, Upstream: p})
	had := s.Status(src)
	if had.Have < 5<<20 || had.Total != size {
		t.Fatalf("after a restart: %+v", had)
	}
	r = rawReader(t, s, &line{})
	at(t, r, size-4)
	until(t, "the film is complete", func() bool { return s.Status(src).Complete })
	if got := sum(t, io.NewSectionReader(readerAt{r}, 0, size)); got != sumFile(t, p.path) {
		t.Error("the house copy differs")
	}
	after, _ := p.seen()
	for _, o := range after[len(before):] {
		if o < had.Have {
			t.Errorf("fetched from %d again, %d were here", o, had.Have)
		}
	}
	r.Close()
	if err := s.Remove(src); err != nil {
		t.Fatal(err)
	}
	if list, err := os.ReadDir(dir); err != nil || len(list) > 0 {
		t.Errorf("left after removing: %v %v", list, err)
	}

	// Part of a film, then the provider has another file under the same number.
	r = rawReader(t, s, &line{})
	upTo(t, r, 1<<20)
	p.mu.Lock()
	p.grow = 5
	p.mu.Unlock()
	_, err = r.ReadAtContext(t.Context(), make([]byte, 4), 9<<20)
	if !errors.Is(err, ErrChanged) {
		t.Errorf("reading a changed file: %v", err)
	}
	if st := s.Status(src); st.Total != size+5 {
		t.Errorf("after the change: %+v", st)
	}
}

// Damage to the map or the data costs the entry, never the start of the server.
func TestDamagedStore(t *testing.T) {
	dir := t.TempDir()
	for name, b := range map[string]string{
		"movie-1.json": "{", "movie-2.json": `{"source":"movie:2","total":9,"have":[[0,20]]}`,
		"movie-3.json": `{"source":"../3","total":9}`, "movie-4.json": `{"source":"movie:4","total":9,"have":[[0,9]]}`,
		"movie-4.film": "short", "movie-5.film": "no map", "movie-6.tmp": "", "holiday.mp4": "not ours",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(b), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s := newStore(t, Options{Dir: dir})
	if l := s.List(); len(l) != 0 {
		t.Errorf("kept %v", l)
	}
	if list, err := os.ReadDir(dir); err != nil || len(list) != 1 || list[0].Name() != "holiday.mp4" {
		t.Errorf("left behind: %v %v; only someone else's file should be", list, err)
	}
	if _, err := s.OpenAt(t.Context(), "movie:../../etc/passwd", "mkv", 0, (&line{}).claim); err == nil {
		t.Error("a source became a path")
	}
}

func TestProviderErrors(t *testing.T) {
	path := bigFile(t, 4<<20)
	t.Run("gone", func(t *testing.T) {
		p := &provider{path: path, fail: func(int, int64) error { return model.ErrGone }}
		s := newStore(t, Options{Upstream: p})
		l := &line{}
		if _, err := s.OpenAt(t.Context(), src, "mkv", 0, l.claim); !errors.Is(err, model.ErrGone) {
			t.Errorf("got %v", err)
		}
		until(t, "the line is given back", func() bool { return l.live.Load() == 0 })
		if n, _ := p.seen(); len(n) != 1 {
			t.Errorf("asked %d times for what is gone", len(n))
		}
	})
	t.Run("not answering at first", func(t *testing.T) {
		p := &provider{path: path, fail: func(n int, _ int64) error {
			if n < 2 {
				return model.ErrUnavailable
			}
			return nil
		}}
		s := newStore(t, Options{Upstream: p})
		at(t, rawReader(t, s, &line{}), 1<<20)
	})
	t.Run("not answering", func(t *testing.T) { // there may be another copy, so nobody waits for this one
		p := &provider{path: path, fail: func(int, int64) error { return model.ErrUnavailable }}
		s := newStore(t, Options{Upstream: p})
		l := &line{}
		began := time.Now()
		if _, err := s.OpenAt(t.Context(), src, "mkv", 0, l.claim); !errors.Is(err, model.ErrUnavailable) || time.Since(began) > 5*time.Second {
			t.Errorf("got %v after %v", err, time.Since(began))
		}
		until(t, "the line is given back", func() bool { return l.live.Load() == 0 })
	})
	t.Run("busy although the line is ours", func(t *testing.T) {
		p := &provider{path: path, fail: func(int, int64) error { return model.ErrLineBusy }}
		s := newStore(t, Options{Upstream: p})
		l := &line{}
		began := time.Now()
		_, err := s.OpenAt(t.Context(), src, "mkv", 0, l.claim)
		var late *WaitError
		if !errors.As(err, &late) || late.For != "line" || !errors.Is(err, model.ErrLineBusy) {
			t.Errorf("got %v", err)
		}
		if d := time.Since(began); d > 10*time.Second {
			t.Errorf("said so after %v", d)
		}
		until(t, "the line is given back", func() bool { return l.live.Load() == 0 })
	})
	t.Run("the line says no", func(t *testing.T) {
		s := newStore(t, Options{Upstream: &provider{path: path}})
		l := &line{busy: &model.Busy{Holder: model.LineUse{Title: "News"}}}
		var busy *model.Busy
		if _, err := s.OpenAt(t.Context(), src, "mkv", 0, l.claim); !errors.As(err, &busy) {
			t.Errorf("got %v", err)
		}
		if len(s.List()) != 0 {
			t.Error("a film nobody got is listed")
		}
	})
}

// The budget deletes what was watched longest ago, and never what is open.
func TestBudget(t *testing.T) {
	const size = 1 << 20
	p := &provider{path: bigFile(t, size)}
	s := newStore(t, Options{Upstream: p, Budget: 5 * size / 2,
		Background: func(context.Context, model.SourceID) (model.Grant, error) { return (&line{}).claim(model.PriFetch) }})
	bring := func(id model.SourceID) {
		t.Helper()
		if err := s.Fetch(t.Context(), id, "mkv"); err != nil {
			t.Fatal(err)
		}
		until(t, string(id)+" is in the house", func() bool { return s.Status(id).Complete })
	}
	bring("movie:1")
	bring("movie:2")
	s.mu.Lock()
	open := s.files["movie:1"]
	s.mu.Unlock()
	open.mu.Lock()
	r := &Reader{f: open, m: &media{}}
	r.ctx, r.cancel = context.WithCancel(s.ctx)
	open.readers = append(open.readers, r)
	open.mu.Unlock()
	bring("movie:3")
	if s.Status("movie:2").Have != 0 || !s.Status("movie:1").Complete {
		t.Error("the wrong film was deleted")
	}
	if n := s.Bytes(); n > 5*size/2 {
		t.Errorf("%d bytes are over the budget", n)
	}
	r.Close()
	s.SetBudget(size)
	if n := s.Bytes(); n > size {
		t.Errorf("%d bytes after the budget shrank", n)
	}
}

// Queued films come in one at a time, wait for viewers, and are remembered.
func TestQueue(t *testing.T) {
	dir := t.TempDir()
	p := &provider{path: bigFile(t, 4<<20), rate: 16 << 20}
	s, err := New(Options{Dir: dir, Upstream: p}) // no way to the line yet
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []model.SourceID{"movie:1", "episode:2"} {
		if err := s.Fetch(t.Context(), id, "mkv"); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	l := &line{}
	s = newStore(t, Options{Dir: dir, Upstream: p, Background: func(context.Context, model.SourceID) (model.Grant, error) { return l.claim(model.PriFetch) }})
	until(t, "both are in the house", func() bool { return s.Status("movie:1").Complete && s.Status("episode:2").Complete })
	if _, over := p.seen(); over > 0 || l.most.Load() > 1 {
		t.Error("two at once")
	}
	for _, a := range l.asked {
		if a != model.PriFetch {
			t.Error("background work asked as a person")
		}
	}
}

func TestGlance(t *testing.T) {
	p := &provider{path: film(t, "heavy.mkv")}
	s := newStore(t, Options{Upstream: p})
	l := &line{}
	info, err := s.Glance(t.Context(), src, "mkv", l.claim)
	if err != nil {
		t.Fatal(err)
	}
	if len(info.Tracks) != 2 {
		t.Errorf("it is made of %+v", info.Tracks)
	}
	until(t, "the line is given back", func() bool { return l.live.Load() == 0 })
	if s.Status(src).Have != 0 || s.Bytes() != 0 {
		t.Error("a glance left the film in the house")
	}
	// Somebody watches it: a glance then leaves theirs alone.
	r, err := s.Open(t.Context(), src, "mkv", l.claim)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if _, err := s.Glance(t.Context(), src, "mkv", l.claim); err != nil {
		t.Fatal(err)
	}
	if s.Status(src).Have == 0 {
		t.Error("a glance threw out what somebody watches")
	}
	// The line is somebody else's: nothing is opened and nothing stays.
	l.take(&model.Busy{})
	opened, _ := p.seen()
	if _, err := s.Glance(t.Context(), "movie:8", "mkv", l.claim); err == nil {
		t.Error("it looked without the line")
	}
	if now, _ := p.seen(); len(now) != len(opened) || s.Status("movie:8").Have != 0 {
		t.Error("it opened a film without the line")
	}
}

// A header is no reason to throw out what somebody brought in for later.
func TestGlanceMakesNoRoom(t *testing.T) {
	path := film(t, "heavy.mkv")
	is, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	p, l := &provider{path: path}, &line{}
	s := newStore(t, Options{Upstream: p, Budget: is.Size() * 3 / 2, Background: func(context.Context, model.SourceID) (model.Grant, error) { return l.claim(model.PriFetch) }})
	if err := s.Fetch(t.Context(), "movie:1", "mkv"); err != nil {
		t.Fatal(err)
	}
	until(t, "it is in the house", func() bool { return s.Status("movie:1").Complete })
	if _, err := s.Glance(t.Context(), "movie:2", "mkv", l.claim); err != nil {
		t.Fatal(err)
	}
	if !s.Status("movie:1").Complete {
		t.Error("a look into another film threw it out")
	}
}

// What is here of a film stays here when the provider lists it under another number, whoever
// has it open.
func TestAFilmWithAnotherNumber(t *testing.T) {
	dir := t.TempDir()
	p := &provider{path: bigFile(t, 2<<20), rate: 64 << 20}
	l := &line{}
	s, err := New(Options{Dir: dir, Upstream: p})
	if err != nil {
		t.Fatal(err)
	}
	r := rawReader(t, s, l)
	upTo(t, r, 1<<20)
	until(t, "it is in the house", func() bool { return s.Status(src).Complete })
	if err := s.Fetch(t.Context(), "movie:2", "mkv"); err != nil {
		t.Fatal(err)
	}
	s.Move(map[model.SourceID]model.SourceID{src: "movie:70", "movie:2": "movie:80", "movie:3": "movie:90"})
	at(t, r, 1<<20) // still open: nothing changes for whoever watches it
	for _, id := range []model.SourceID{src, "movie:70"} {
		if st := s.Status(id); !st.Complete {
			t.Errorf("%s while it is open: %+v", id, st)
		}
	}
	if st := s.Status("movie:80"); !st.Queued || st.Source != "movie:80" {
		t.Errorf("what is asked for: %+v", st)
	}
	s.Move(map[model.SourceID]model.SourceID{"movie:70": "movie:71"})
	r.Close()
	until(t, "it goes by its new number once it is closed", func() bool { st := s.Status("movie:71"); return st.Complete && st.Source == "movie:71" })
	if st := s.Status(src); !st.Complete {
		t.Errorf("by a number from before: %+v", st)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = newStore(t, Options{Dir: dir, Upstream: p})
	if st := s.Status("movie:71"); !st.Complete || sumFile(t, filepath.Join(dir, "movie-71.film")) != sumFile(t, p.path) {
		t.Errorf("after a restart: %+v", st)
	}
	if st := s.Status("movie:80"); !st.Queued {
		t.Errorf("what is asked for, after a restart: %+v", st)
	}
	if list := s.List(); len(list) != 2 {
		t.Errorf("%d films: %+v", len(list), list)
	}
}

// T1: whatever viewers, the queue and the line do, and even when the line grants
// carelessly, the store never has two connections open.
func TestNeverTwoConnections(t *testing.T) {
	const size = 6 << 20
	p := &provider{path: bigFile(t, size), latency: time.Millisecond, rate: 60 << 20, broken: 5 << 20}
	l := &line{}
	s := newStore(t, Options{Upstream: p, Wait: 3 * time.Second, Budget: 4 * size,
		Background: func(context.Context, model.SourceID) (model.Grant, error) { return l.claim(model.PriFetch) }})
	var wg sync.WaitGroup
	stop := time.Now().Add(3 * time.Second)
	for i := range 6 {
		wg.Go(func() {
			rnd := rand.New(rand.NewPCG(uint64(i), 9))
			for time.Now().Before(stop) {
				id := model.SourceID("movie:" + string(rune('1'+rnd.IntN(4))))
				switch rnd.IntN(8) {
				case 0:
					_ = s.Fetch(t.Context(), id, "mkv")
				case 1:
					l.take(&model.Busy{})
					time.Sleep(time.Duration(rnd.IntN(5)) * time.Millisecond)
					l.take(nil)
					s.LineFree()
				case 2:
					_ = s.Remove(id) // refused while someone watches
				default:
					s.mu.Lock()
					f, err := s.get(id, "mkv")
					if err != nil {
						s.mu.Unlock()
						t.Error(err)
						return
					}
					r := &Reader{f: f, line: l.claim, m: &media{info: model.FilmInfo{Bytes: size, Duration: time.Hour}}}
					r.ctx, r.cancel = context.WithCancel(s.ctx)
					f.mu.Lock()
					r.epoch = f.epoch
					if err := f.ensure(); err != nil {
						t.Error(err)
					}
					f.readers = append(f.readers, r)
					f.mu.Unlock()
					s.mu.Unlock()
					s.schedule()
					ctx, cancel := context.WithTimeout(t.Context(), time.Duration(rnd.IntN(200))*time.Millisecond)
					for range 4 {
						off := rnd.Int64N(size - 4)
						b := make([]byte, 4)
						if _, err := r.ReadAtContext(ctx, b, off); err == nil && [4]byte(b) != p.at(t, off) {
							t.Errorf("wrong bytes at %d", off)
						}
					}
					cancel()
					r.Close()
				}
			}
		})
	}
	wg.Wait()
	if n, over := p.seen(); over > 0 || len(n) < 20 {
		t.Errorf("%d of %d opens overlapped", over, len(n))
	}
}

// at reads the true bytes.
func (p *provider) at(t testing.TB, off int64) (b [4]byte) {
	f, err := os.Open(p.path)
	if err != nil {
		t.Error(err)
		return b
	}
	defer f.Close()
	if _, err := f.ReadAt(b[:], off); err != nil {
		t.Error(err)
	}
	return b
}

// A viewer who opens a film that was coming in for nobody turns that work into
// theirs, so that it is not stopped as background work.
func TestViewerRaisesPriority(t *testing.T) {
	p := &provider{path: bigFile(t, 8<<20), rate: 2 << 20}
	l := &line{}
	s := newStore(t, Options{Upstream: p, Background: func(context.Context, model.SourceID) (model.Grant, error) { return l.claim(model.PriFetch) }})
	if err := s.Fetch(t.Context(), src, "mkv"); err != nil {
		t.Fatal(err)
	}
	until(t, "it comes in", func() bool { return s.Status(src).Have > 0 })
	at(t, rawReader(t, s, l), 1<<20)
	until(t, "the line is asked for as a person", func() bool {
		l.mu.Lock()
		defer l.mu.Unlock()
		return len(l.asked) == 2 && l.asked[1] == model.PriPerson
	})
	if l.most.Load() > 1 {
		t.Error("two grants at once")
	}
}

// A film whose index is at its far end is on its way to a picture after two requests, not
// three: the beginning is brought along before the index is fetched. A provider that is slow
// is not waited for longer than coming back would take.
func TestTheBeginningComesBeforeTheIndex(t *testing.T) {
	path := film(t, "heavy.mp4")
	for _, c := range []struct {
		name string
		rate int
		at   time.Duration
		want int // requests until the index and the first 64 KB from the place are here; 0: any
	}{
		{"from the start", 8 << 20, 0, 2},
		{"from a slow provider", 500_000, 0, 2},
		{"taken up later on", 8 << 20, 12 * time.Second, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := &provider{path: path, latency: 300 * time.Millisecond, rate: c.rate}
			s := newStore(t, Options{Upstream: p})
			l := &line{}
			r, err := s.OpenAt(t.Context(), src, "mp4", c.at, l.claim)
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close()
			if _, err := r.ReadAtContext(t.Context(), make([]byte, 64<<10), r.m.byteAt(c.at)); err != nil {
				t.Fatal(err)
			}
			opens, over := p.seen()
			// With the first picture here it goes on with the rest of the film, which a slow machine
			// gets to see: that is another request, for what comes after.
			enough := r.m.byteAt(c.at) + 64<<10
			if c.want > 0 && (len(opens) < c.want || slices.ContainsFunc(opens[c.want:], func(off int64) bool { return off < enough })) || over != 0 {
				t.Errorf("asked %d times, from %v", len(opens), opens)
			}
			r.f.mu.Lock()
			head := r.f.have.reach(0)
			r.f.mu.Unlock()
			if c.want == 0 && head >= headPart/2 {
				t.Errorf("%d bytes of the beginning, which nobody is going to see", head)
			}
		})
	}
}
