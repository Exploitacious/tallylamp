package line

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// house is a provider with one connection, the engine in front of it, and a TV
// that uses it without asking us. It fails the test when we open a second time
// while the first is still open, or stop something nobody confirmed.
type house struct {
	t *testing.T

	mu      sync.Mutex
	ours    int // our openings and open connections
	opens   int
	serial  int
	listed  []model.ExternalUse // our streams as the engine lists them
	tv      *model.ExternalUse
	asked   bool      // we asked for the line while this TV stream had it
	mayTake int       // claims under way that may stop the TV, when they are counted
	mightAt time.Time // when the last of them was over
	counted bool
	free    chan struct{} // closed when the TV stops
	running string        // our stream that is really open; others listed are lingering
	ofTV    *stream       // our stream when it is open in the TV app's name
	stops   []string
	looks   int
	mayStop bool
	coming  bool      // the TV asked for something and is not on yet
	madeWay bool      // and the engine ended our stream for it
	cuts    int       // how often the engine ended our stream for the TV
	names   []string  // whose name each opening was in
	counts  time.Time // our last connection counts at the engine until then
	turned  int       // openings turned away because of that
	told    int       // how often we said that a stream of ours is over

	// Behaviour.
	latency  time.Duration // until the provider answers
	deaf     time.Duration // how long an opening ignores its cancellation
	patience time.Duration // how long the engine holds a request for a busy line
	linger   time.Duration // how long the engine lists a stream after it ended
	notice   time.Duration // and how long it takes to notice that we hung up: until then nobody gets in
	flags    bool          // the engine knows which streams are ours
	blind    bool          // the engine cannot answer
	mute     bool          // and cannot be told that a stream of ours is over
	refuse   bool          // the provider refuses for no visible reason
	lookTime time.Duration
	stopErrs int
	door     bool          // our streams can be opened in the TV app's name
	settle   time.Duration // from the TV app's request to the engine listing it
}

func film(src model.SourceID) bool { return strings.HasPrefix(string(src), "movie:") }

func newHouse(t *testing.T) *house {
	return &house{t: t, latency: 2 * time.Second, patience: 3 * time.Second, flags: true, lookTime: 20 * time.Millisecond}
}

// watchTV is the TV app asking for a channel. It reports whether it got it.
func (h *house) watchTV(src model.SourceID, title string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.tv != nil || h.coming {
		return false
	}
	switch mine := h.ofTV; {
	case mine != nil && mine.isCut():
	case mine != nil && mine.src != src:
		// The engine makes room for the app by ending the other stream of its user.
		mine.cut()
		h.cuts++
		h.madeWay = true
	case mine == nil && h.ours > 0 && (h.door || len(h.listed) > 0) && (len(h.listed) == 0 || h.listed[len(h.listed)-1].Source != src):
		return false
	}
	if h.settle > 0 {
		h.coming = true
		h.mu.Unlock()
		time.Sleep(h.settle)
		h.mu.Lock()
	}
	h.coming, h.madeWay = false, false
	h.serial++
	h.tv = &model.ExternalUse{
		ID: "tv-" + time.Now().Format("150405.000000"), Source: src, Channel: "c:us:" + title, Title: title,
		Client: "Living room TV", Addr: "192.0.2.9", Started: time.Now(), Sharable: true,
	}
	h.free, h.asked = make(chan struct{}), false
	return true
}

func (h *house) stopTV() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.tv != nil {
		h.tv = nil
		close(h.free)
	}
}

func (h *house) open(ctx context.Context, src model.SourceID, name string) (io.ReadCloser, error) {
	h.mu.Lock()
	h.ours++
	h.opens++
	h.names = append(h.names, name)
	if h.coming && h.madeWay && (name == "tv" || !h.mayStop) { // or an adult took it from the TV just now
		h.t.Errorf("took the line back while the TV was waiting for it")
	}
	if name == "tv" && h.tv != nil && h.tv.Source != src && time.Now().After(h.tv.Started) {
		h.t.Errorf("opened in the TV app's name while it was on, which ends its stream")
	}
	if h.ours > 1 {
		h.t.Errorf("second upstream connection opened while the first is open")
	}
	patience := time.After(h.patience)
	latency, deaf, refuse := h.latency, h.deaf, h.refuse
	h.asked = h.asked || h.tv != nil
	tail := time.Until(h.counts)
	if tail > 0 && (film(src) || tail > h.patience) {
		h.turned++
	}
	h.mu.Unlock()
	fail := func(err error) (io.ReadCloser, error) {
		h.mu.Lock()
		h.ours--
		h.mu.Unlock()
		return nil, err
	}
	if tail > 0 { // a film is turned away at once, a channel after a while
		if film(src) {
			return fail(model.ErrLineBusy)
		}
		select {
		case <-time.After(tail):
		case <-patience:
			return fail(model.ErrLineBusy)
		case <-ctx.Done():
			return fail(ctx.Err())
		}
	}
	for {
		h.mu.Lock()
		busy, free := h.tv != nil && h.tv.Source != src, h.free
		h.asked = h.asked || h.tv != nil
		h.mu.Unlock()
		if !busy {
			break
		}
		select {
		case <-free:
		case <-patience:
			return fail(model.ErrLineBusy)
		case <-ctx.Done():
			return fail(ctx.Err())
		}
	}
	if refuse {
		return fail(model.ErrLineBusy)
	}
	select {
	case <-time.After(latency):
	case <-ctx.Done():
		time.Sleep(deaf)
		h.with(func() { h.counts = time.Now().Add(h.notice) }) // it had asked the provider already
		return fail(ctx.Err())
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.serial++
	u := model.ExternalUse{
		ID: "us-" + time.Now().Format("150405.000000000"), Source: src, Title: "ours", Client: "Another app",
		Started: time.Now(), Ours: h.flags, Sharable: true,
	}
	h.listed, h.running = append(h.listed, u), u.ID
	s := &stream{house: h, id: u.ID, src: src, gone: make(chan struct{}), ended: make(chan struct{})}
	if name == "tv" {
		h.ofTV = s
	}
	return s, nil
}

// AsTV makes it a model.HouseOpener.
func (h *house) AsTV() model.Opener {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.door {
		return nil
	}
	return door{h, "tv"}
}

func (h *house) OpenLive(ctx context.Context, id model.SourceID) (io.ReadCloser, error) {
	return door{h, "own"}.OpenLive(ctx, id)
}

func (h *house) OpenCatchup(ctx context.Context, id model.SourceID, at time.Time, d time.Duration) (io.ReadCloser, error) {
	return door{h, "own"}.OpenCatchup(ctx, id, at, d)
}

func (h *house) OpenFilm(ctx context.Context, id model.SourceID, ext string, from int64) (*model.Range, error) {
	return door{h, "own"}.OpenFilm(ctx, id, ext, from)
}

type door struct {
	h    *house
	name string
}

func (d door) OpenLive(ctx context.Context, id model.SourceID) (io.ReadCloser, error) {
	return d.h.open(ctx, id, d.name)
}

func (d door) OpenCatchup(ctx context.Context, id model.SourceID, _ time.Time, _ time.Duration) (io.ReadCloser, error) {
	return d.h.open(ctx, id, d.name)
}

func (d door) OpenFilm(ctx context.Context, id model.SourceID, _ string, from int64) (*model.Range, error) {
	b, err := d.h.open(ctx, id, d.name)
	if err != nil {
		return nil, err
	}
	return &model.Range{Body: b, Start: from, Total: -1}, nil
}

type stream struct {
	house *house
	id    string
	src   model.SourceID
	once  sync.Once
	gone  chan struct{}
	ended chan struct{} // by the engine
	at    time.Time     // when that was
}

func (s *stream) cut() {
	if !s.isCut() {
		s.at = time.Now()
		close(s.ended)
	}
}

func (s *stream) isCut() bool {
	select {
	case <-s.ended:
		return true
	default:
		return false
	}
}

func (s *stream) Read(p []byte) (int, error) {
	select {
	case <-s.gone:
		return 0, io.ErrClosedPipe
	case <-s.ended:
		return 0, io.ErrUnexpectedEOF
	case <-time.After(100 * time.Millisecond):
		return len(p), nil
	}
}

func (s *stream) Close() error {
	s.once.Do(func() {
		close(s.gone)
		s.house.mu.Lock()
		s.house.ours--
		if s.house.running == s.id {
			s.house.running = ""
		}
		if s.house.ofTV == s {
			s.house.ofTV = nil
			if time.Now().Equal(s.at) {
				s.house.madeWay = false // both in the same instant: we cannot know that it was for the TV
			}
		}
		linger, notice := max(s.house.linger, s.house.notice), s.house.notice
		if !s.isCut() {
			s.house.counts = time.Now().Add(notice)
		}
		s.house.mu.Unlock()
		// listed changes how the engine lists it, or drops it.
		listed := func(as *model.ExternalUse) {
			s.house.mu.Lock()
			defer s.house.mu.Unlock()
			for i, u := range s.house.listed {
				if u.ID != s.id {
					continue
				}
				s.house.listed = slices.Delete(slices.Clone(s.house.listed), i, i+1)
				if as != nil {
					as.Source = u.Source
					s.house.listed = append(s.house.listed, *as)
				}
				return
			}
		}
		if linger == 0 {
			listed(nil)
			return
		}
		if notice > 0 && !film(s.src) { // it has noticed, and shuts the channel down
			time.AfterFunc(notice*4/5, func() {
				listed(&model.ExternalUse{ID: s.id, Title: "ours", Client: "Another app", Sharable: true, Empty: true})
			})
		}
		time.AfterFunc(linger, func() { listed(nil) })
	})
	return nil
}

func (h *house) Name() string { return "fake" }

func (h *house) InUse(ctx context.Context) ([]model.ExternalUse, error) {
	h.mu.Lock()
	h.looks++
	wait := h.lookTime
	h.mu.Unlock()
	select {
	case <-time.After(wait):
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.blind {
		return nil, errors.New("stats did not answer")
	}
	out := append([]model.ExternalUse{}, h.listed...)
	if h.tv != nil {
		out = append(out, *h.tv)
	}
	return out, nil
}

// Gone implements model.Noticer.
func (h *house) Gone(_ context.Context, id string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if id == h.running || h.tv != nil && id == h.tv.ID {
		h.t.Errorf("said that %s is over while it runs", id)
	}
	if h.told++; h.mute {
		return errors.New("stop did not answer")
	}
	if slices.ContainsFunc(h.listed, func(u model.ExternalUse) bool { return u.ID == id && film(u.Source) }) {
		return nil // as the adapter does
	}
	h.counts = time.Now()
	h.listed = slices.DeleteFunc(slices.Clone(h.listed), func(u model.ExternalUse) bool { return u.ID == id })
	return nil
}

func (h *house) Stop(_ context.Context, id string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.stops = append(h.stops, id)
	if h.stopErrs > 0 {
		h.stopErrs--
		return errors.New("stop did not answer")
	}
	if h.tv == nil || h.tv.ID != id {
		if id == h.running {
			h.t.Errorf("stopped our own stream")
		}
		return nil
	}
	if !h.mayStop {
		h.t.Errorf("stopped the TV although nobody confirmed it")
	}
	if !h.asked {
		h.t.Errorf("stopped the TV before our own request was out")
	}
	if h.counted && h.mayTake == 0 && time.Since(h.mightAt) > stopLimit+retryAfter {
		h.t.Errorf("stopped the TV for a claim that nobody confirmed")
	}
	h.tv = nil
	close(h.free)
	return nil
}

// opened is how often a channel was opened so far, read while something may be opening one.
func (h *house) opened() (n int) {
	h.with(func() { n = h.opens })
	return n
}

func (h *house) with(fn func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	fn()
}
