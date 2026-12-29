package film

import (
	"testing"
	"time"
)

// Between the end of the index and the first wish of whoever starts in the middle, nothing is opened: it would be where the
// reading of the beginning stopped, and a provider that takes 0.7 s to answer would be asked once more for nothing.
func TestNothingIsOpenedBeforeThePlaceIsKnown(t *testing.T) {
	p := &provider{path: film(t, "heavy.mkv"), rate: 4 << 20}
	s := newStore(t, Options{Upstream: p})
	r, err := s.OpenAt(t.Context(), src, "mkv", 80*time.Second, (&line{}).claim)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	m := r.m
	until(t, "the first bytes of the place are here", func() bool {
		r.f.mu.Lock()
		defer r.f.mu.Unlock()
		p := r.f.pull // which may still be at the end of the index, with the place not asked for yet
		return !r.f.wanted() && p.reading && p.from == m.byteAt(80*time.Second) && p.pos > p.from
	})
	// The same moment again, and as long as it takes to look at: the index is read, and its place not found yet.
	r.f.mu.Lock()
	r.m, r.f.focus = nil, 0
	before, _ := p.seen()
	r.f.pull.stop(errMoved)
	r.f.mu.Unlock()
	time.Sleep(300 * time.Millisecond)
	if after, _ := p.seen(); len(after) != len(before) {
		t.Fatalf("opened at %v while nobody knew where to", after[len(before):])
	}
	r.learn(m)
	until(t, "it goes on", func() bool { after, _ := p.seen(); return len(after) > len(before) })
	if after, _ := p.seen(); after[len(before)] < m.byteAt(80*time.Second) {
		t.Fatalf("went on at %d, before the place at %d", after[len(before)], m.byteAt(80*time.Second))
	}
}
