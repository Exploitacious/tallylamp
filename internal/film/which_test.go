package film

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// What is here of a film is of one file. Where the engine can hold several under one number, a copy of another
// file than the row means, or of one nobody knows, is not read: the row's own is fetched in its place.
func TestWhatIsHereOfAnotherFileIsThrownAway(t *testing.T) {
	p := &provider{path: film(t, "front.mkv")}
	var means atomic.Int32
	opt := Options{Dir: t.TempDir(), Upstream: p,
		Which: func(context.Context, model.SourceID, int) int { return int(means.Load()) }}
	s := newStore(t, opt)
	l := &line{}
	// watch plays it through, with a provider that hands out the file of and an engine that says the row means m,
	// and says how often the provider was asked.
	watch := func(of, m int) int {
		t.Helper()
		p.mu.Lock()
		p.of = of
		p.mu.Unlock()
		means.Store(int32(m))
		before, _ := p.seen()
		r, err := s.Open(t.Context(), src, "mkv", l.claim)
		if err != nil {
			t.Fatal(err)
		}
		until(t, "all of it", func() bool { return s.Status(src).Complete })
		r.Close()
		until(t, "the line to be free", func() bool { return l.live.Load() == 0 })
		after, _ := p.seen()
		return len(after) - len(before)
	}

	// As every copy was fetched before the files were told apart, and still is where the engine has one per number.
	if watch(0, 0) == 0 || watch(0, 0) != 0 {
		t.Fatal("a copy that is here is played from here")
	}
	// A look, at night say, neither reads it for the row's nor throws it away.
	means.Store(5)
	if _, err := s.Glance(t.Context(), src, "mkv", l.claim); !errors.Is(err, ErrUnsure) || !s.Status(src).Complete {
		t.Errorf("a glance: %v, %+v", err, s.Status(src))
	}
	if watch(5, 5) == 0 {
		t.Error("a copy of nobody knows which file was taken for the row's")
	}
	if watch(5, 5) != 0 || watch(0, 0) != 0 || watch(model.UnsureFile, model.UnsureFile) != 0 {
		t.Error("the row's own copy was fetched again")
	}
	if watch(6, 6) == 0 {
		t.Error("a copy of another file was taken for the row's")
	}
	// What it is of is kept with it.
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = newStore(t, opt)
	if watch(6, 6) != 0 {
		t.Error("which file it is was forgotten")
	}

	// The same number of bytes is not the same file.
	s.mu.Lock()
	f := s.at(src)
	s.mu.Unlock()
	total := s.Status(src).Total
	if err := f.accept(total, 7); err != nil || s.Status(src).Have != 0 {
		t.Errorf("%+v, %v", s.Status(src), err)
	}

	// Its place in the queue stays, whatever is thrown away.
	watch(7, 7)
	s.mu.Lock()
	f = s.at(src)
	s.mu.Unlock()
	f.mu.Lock()
	f.have, f.synced = extents{{0, 100}}, extents{{0, 100}}
	f.mu.Unlock()
	if err := s.Fetch(t.Context(), src, "mkv"); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	err := s.another(src, 8)
	s.mu.Unlock()
	if st := s.Status(src); err != nil || !st.Queued || st.Have != 0 || st.Total != 0 {
		t.Errorf("%+v, %v", st, err)
	}
}

// What is read of a file that nobody can name is not told to anybody who would keep it for the row.
func TestAFileNobodyCanNameIsNotKeptForItsRow(t *testing.T) {
	p := &provider{path: film(t, "front.mkv"), of: model.UnsureFile}
	told := make(chan struct{}, 10)
	s := newStore(t, Options{Upstream: p,
		OnInfo: func(model.SourceID, model.FilmInfo) { told <- struct{}{} },
		Which:  func(context.Context, model.SourceID, int) int { return model.UnsureFile }})
	l := &line{}
	// A look is for keeping what it finds: there is none, and nothing is asked for it.
	if _, err := s.Glance(t.Context(), src, "mkv", l.claim); !errors.Is(err, ErrUnsure) {
		t.Errorf("a glance: %v", err)
	}
	if opens, _ := p.seen(); len(opens) != 0 || l.times() != 0 {
		t.Errorf("asked: %v, %d", opens, l.times())
	}
	r, err := s.Open(t.Context(), src, "mkv", l.claim)
	if err != nil {
		t.Fatal(err)
	}
	until(t, "all of it", func() bool { return s.Status(src).Complete })
	r.Close()
	quiet := func(when string) {
		t.Helper()
		select {
		case <-told:
			t.Errorf("%s: its header was told", when)
		case <-time.After(300 * time.Millisecond): // it is told from a goroutine of its own
		}
	}
	quiet("fetched unnamed")

	// A copy from before files were named, while the engine does not say which it has to be.
	old := &provider{path: p.path}
	var means atomic.Int32
	opt := Options{Dir: t.TempDir(), Upstream: old,
		OnInfo: func(model.SourceID, model.FilmInfo) { told <- struct{}{} },
		Which:  func(context.Context, model.SourceID, int) int { return int(means.Load()) }}
	open := func() {
		t.Helper()
		s := newStore(t, opt)
		r, err := s.Open(t.Context(), src, "mkv", l.claim)
		if err != nil {
			t.Fatal(err)
		}
		until(t, "all of it", func() bool { return s.Status(src).Complete })
		r.Close()
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
	open()
	<-told
	means.Store(model.UnsureFile)
	open()
	quiet("a copy from before")
}
