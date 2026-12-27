package live

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Exploitacious/tallylamp/internal/media/ts"
	"github.com/Exploitacious/tallylamp/internal/media/ts/tstest"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// Most tests here run in a synctest bubble: time is fake and passes only when
// everybody waits, so a source can send in real time and a test of an hour takes
// a moment.

// provider is an upstream with one connection. serve is called for each
// connection and writes until ctx is done or it returns.
type provider struct {
	t     testing.TB
	serve func(ctx context.Context, n int, w io.Writer) error
	fail  func(n int) error // non-nil results refuse the n-th open

	mu     sync.Mutex
	opens  int
	open   int
	worst  int
	closed time.Time
}

func (p *provider) OpenLive(ctx context.Context, _ model.SourceID) (io.ReadCloser, error) {
	p.mu.Lock()
	p.opens++
	n := p.opens
	p.mu.Unlock()
	if p.fail != nil {
		if err := p.fail(n); err != nil {
			return nil, err
		}
	}
	p.mu.Lock()
	p.open++
	p.worst = max(p.worst, p.open)
	p.mu.Unlock()
	r, w := io.Pipe()
	ctx, cancel := context.WithCancel(ctx)
	go func() { w.CloseWithError(p.serve(ctx, n, w)) }()
	return &body{PipeReader: r, close: sync.OnceFunc(func() {
		cancel()
		p.mu.Lock()
		p.open--
		p.closed = time.Now()
		p.mu.Unlock()
	})}, nil
}

func (*provider) OpenCatchup(context.Context, model.SourceID, time.Time, time.Duration) (io.ReadCloser, error) {
	return nil, errors.New("not used")
}
func (*provider) OpenFilm(context.Context, model.SourceID, string, int64) (*model.Range, error) {
	return nil, errors.New("not used")
}

type body struct {
	*io.PipeReader
	close func()
}

func (b *body) Close() error {
	b.close()
	return b.PipeReader.Close()
}

func (p *provider) connections() (now, ever int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.open, p.opens
}

// grant checks the order that matters: the connection is closed when it is
// released.
type grant struct {
	p        *provider
	revoked  chan struct{}
	released chan struct{}
}

func (p *provider) grant() (model.Grant, error) {
	return &grant{p: p, revoked: make(chan struct{}), released: make(chan struct{})}, nil
}

func (*grant) ID() string                 { return "g" }
func (g *grant) Revoked() <-chan struct{} { return g.revoked }
func (*grant) Reason() string             { return "" }
func (g *grant) Release() {
	if now, _ := g.p.connections(); now != 0 {
		g.p.t.Error("the line was given back while a connection was open")
	}
	close(g.released)
}

// stream sends a clip the way a provider does: burst seconds of it at once, at
// four times the speed, then in real time, over and over with times that go on.
type stream struct {
	b       []byte
	seconds float64
	burst   float64
}

func (s stream) send(ctx context.Context, w io.Writer, from float64) error {
	const perSecond = 10 // pieces
	unit := func(piece int) int {
		return int(float64(piece)/perSecond/s.seconds*float64(len(s.b))) / ts.PacketSize * ts.PacketSize
	}
	round := int(s.seconds * perSecond)
	first := int(from * perSecond)
	for i := first; ; i++ {
		loop, in := i/round, i%round
		b := s.b[unit(in):unit(in+1)]
		if loop > 0 {
			b = bytes.Clone(b)
			ts.Shift(b, int64(float64(loop)*s.seconds*second))
		}
		if _, err := w.Write(b); err != nil {
			return err
		}
		wait := time.Second / perSecond
		if float64(i-first) < s.burst*perSecond {
			wait /= 4
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
}

// clip is 20 s at 25 fps with a keyframe every second.
func clip(t testing.TB) stream {
	return stream{b: tstest.Make(t, tstest.Clip{Seconds: 20}), seconds: 20, burst: 15}
}

func steady(s stream) func(context.Context, int, io.Writer) error {
	return func(ctx context.Context, _ int, w io.Writer) error { return s.send(ctx, w, 0) }
}

func newReel(t testing.TB, p *provider, change func(*Config)) *Reel {
	t.Helper()
	p.t = t
	cfg := Config{Root: filepath.Join(t.TempDir(), "reel"), Open: p}
	if change != nil {
		change(&cfg)
	}
	r, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

const src, channel = model.SourceID("live:1"), "c:us:test-one"

func join(t testing.TB, r *Reel, p *provider) *Reader {
	t.Helper()
	rd, err := r.Join(t.Context(), src, channel, p.grant)
	if err != nil {
		t.Fatal(err)
	}
	return rd.(*Reader)
}

// listing is a playlist read back.
type listing struct {
	text   string
	names  []string
	durs   []float64
	walls  []time.Time // zero where none is given
	breaks []int       // indexes that follow a break
	seq    int
	disc   int
	target int
	start  float64
	ended  bool
	skip   int
}

func parse(t testing.TB, text string) listing {
	t.Helper()
	l := listing{text: text}
	var wall time.Time
	num := func(line string) int {
		n, err := strconv.Atoi(line[strings.LastIndexAny(line, ":=")+1:])
		if err != nil {
			t.Fatalf("bad line %q", line)
		}
		return n
	}
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "#EXT-X-MEDIA-SEQUENCE"):
			l.seq = num(line)
		case strings.HasPrefix(line, "#EXT-X-DISCONTINUITY-SEQUENCE"):
			l.disc = num(line)
		case strings.HasPrefix(line, "#EXT-X-TARGETDURATION"):
			l.target = num(line)
		case strings.HasPrefix(line, "#EXT-X-SKIP"):
			l.skip = num(line)
		case line == "#EXT-X-DISCONTINUITY":
			l.breaks = append(l.breaks, len(l.names))
		case line == "#EXT-X-ENDLIST":
			l.ended = true
		case strings.HasPrefix(line, "#EXT-X-START"):
			fmt.Sscanf(line, "#EXT-X-START:TIME-OFFSET=%f", &l.start)
		case strings.HasPrefix(line, "#EXT-X-PROGRAM-DATE-TIME:"):
			var err error
			if wall, err = time.Parse(time.RFC3339, strings.TrimPrefix(line, "#EXT-X-PROGRAM-DATE-TIME:")); err != nil {
				t.Fatal(err)
			}
		case strings.HasPrefix(line, "#EXTINF:"):
			var d float64
			fmt.Sscanf(line, "#EXTINF:%f", &d)
			l.durs = append(l.durs, d)
			l.walls = append(l.walls, wall)
			wall = time.Time{}
		case line != "" && line[0] != '#':
			l.names = append(l.names, line)
		}
	}
	for _, d := range l.durs {
		if d > float64(l.target)+0.5 {
			t.Errorf("a segment of %.2f s with a target of %d", d, l.target)
		}
	}
	return l
}

func playlist(t testing.TB, rd *Reader) listing {
	t.Helper()
	var b bytes.Buffer
	if err := rd.Playlist(t.Context(), &b); err != nil {
		t.Fatalf("playlist: %v", err)
	}
	return parse(t, b.String())
}

func (l listing) read(t testing.TB, rd *Reader) []byte {
	t.Helper()
	var all []byte
	for _, name := range l.names {
		f, err := rd.Segment(t.Context(), name)
		// A small copy that is still being made on a busy machine: players ask again.
		for tries := 0; errors.Is(err, context.DeadlineExceeded) && tries < 6; tries++ {
			f, err = rd.Segment(t.Context(), name)
		}
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		b, err := io.ReadAll(f)
		if err != nil {
			t.Fatal(err)
		}
		f.Close()
		all = append(all, b...)
	}
	return all
}

func TestOneIngestForEverybody(t *testing.T) {
	s := clip(t)
	synctest.Test(t, func(t *testing.T) {
		p := &provider{serve: steady(s)}
		var stages []Stage
		var mu sync.Mutex
		r := newReel(t, p, func(c *Config) {
			c.OnEvent = func(e Event) { mu.Lock(); stages = append(stages, e.Stage); mu.Unlock() }
		})
		defer r.Close()
		var grants int
		g := func() (model.Grant, error) {
			mu.Lock()
			grants++
			mu.Unlock()
			time.Sleep(time.Second) // others come in while the line is being asked
			return p.grant()
		}
		began := time.Now()
		var wg sync.WaitGroup
		readers := make([]model.LiveReader, 8)
		for i := range readers {
			wg.Go(func() {
				rd, err := r.Join(t.Context(), src, channel, g)
				if err != nil {
					t.Error(err)
					return
				}
				readers[i] = rd
				l := playlist(t, rd.(*Reader))
				if len(l.names) != 1 || l.start >= 0 || l.start < -1 {
					t.Errorf("first playlist:\n%s", l.text)
				}
			})
		}
		wg.Wait()
		// One second of media at four times the speed, and the next keyframe.
		if d := time.Since(began) - time.Second; d > 600*time.Millisecond {
			t.Errorf("the first segment took %v from the first byte", d)
		}
		if _, ever := p.connections(); grants != 1 || ever != 1 {
			t.Errorf("%d grants and %d connections, want one of each", grants, ever)
		}
		if s, c, on := r.OnAir(); !on || s != src || c != channel {
			t.Errorf("on air: %v %v %v", s, c, on)
		}
		time.Sleep(time.Minute)
		if q := readers[0].Quality(); q.Width != 320 || q.Height != 180 || q.FPS != 25 || q.Kbps < 50 || q.Audio != "aac" || !q.Measured {
			t.Errorf("quality %+v", q)
		}
		for _, rd := range readers {
			rd.Close()
			rd.Close()
		}
		time.Sleep(defaultGrace - time.Second)
		if now, _ := p.connections(); now != 1 {
			t.Error("stopped before the grace was over")
		}
		time.Sleep(2 * time.Second)
		if now, _ := p.connections(); now != 0 {
			t.Error("still connected with nobody watching")
		}
		if _, _, on := r.OnAir(); on {
			t.Error("still on air")
		}
		synctest.Wait()
		mu.Lock()
		defer mu.Unlock()
		if want := []Stage{Opening, Bytes, Picture, Ended}; !slices.Equal(stages, want) {
			t.Errorf("stages %v, want %v", stages, want)
		}
	})
}

// The picture has to be there within 600 ms of the first byte (docs/PERFORMANCE.md),
// a player's part included, however far apart the keyframes are.
func TestTimeToTheFirstSegment(t *testing.T) {
	for _, gop := range []float64{1, 2, 5, 10} {
		t.Run(fmt.Sprintf("a keyframe every %g s", gop), func(t *testing.T) {
			s := stream{b: tstest.Make(t, tstest.Clip{Seconds: 20, FPS: "50", GOP: int(50 * gop), BFrames: 2}), seconds: 20, burst: 15}
			synctest.Test(t, func(t *testing.T) {
				p := &provider{serve: steady(s)}
				r := newReel(t, p, nil)
				defer r.Close()
				began := time.Now()
				rd := join(t, r, p)
				defer rd.Close()
				playlist(t, rd)
				d := time.Since(began)
				t.Logf("%v", d)
				if d > 400*time.Millisecond {
					t.Errorf("the first segment took %v", d)
				}
			})
		})
	}
}

func TestLeavingAndComingBackKeepsTheIngest(t *testing.T) {
	s := clip(t)
	synctest.Test(t, func(t *testing.T) {
		p := &provider{serve: steady(s)}
		r := newReel(t, p, nil)
		defer r.Close()
		rd := join(t, r, p)
		time.Sleep(20 * time.Second)
		rd.Close()
		time.Sleep(defaultGrace / 2)
		rd = join(t, r, p)
		defer rd.Close()
		time.Sleep(time.Minute)
		if now, ever := p.connections(); now != 1 || ever != 1 {
			t.Errorf("%d connections open, %d ever", now, ever)
		}
	})
}

func TestRevokedStopsUpstreamFirst(t *testing.T) {
	s := clip(t)
	synctest.Test(t, func(t *testing.T) {
		p := &provider{serve: steady(s)}
		r := newReel(t, p, nil)
		defer r.Close()
		rd, g := joinWith(t, r, p)
		defer rd.Close()
		time.Sleep(30*time.Second + 500*time.Millisecond)
		before := playlist(t, rd)
		at := time.Now()
		close(g.revoked)
		<-g.released
		if d := time.Since(at); d > 0 {
			t.Errorf("the line came back after %v", d)
		}
		synctest.Wait()
		l := playlist(t, rd)
		if !l.ended || len(l.names) <= len(before.names) {
			t.Errorf("after being revoked, was %d segments:\n%s", len(before.names), l.text)
		}
		if err := rd.Err(); !errors.Is(err, ErrRevoked) {
			t.Errorf("reason %v", err)
		}
		if n := len(tstest.Packets(t, l.read(t, rd), "v")); n < 25*40 {
			t.Errorf("%d pictures survived", n)
		}
	})
}

// A disk that takes its time must not keep the line from whoever wants it. This
// runs in real time: a bubble cannot pass time while somebody waits for a lock.
func TestRevokedDuringAWrite(t *testing.T) {
	const write = 700 * time.Millisecond
	p := &provider{serve: steady(clip(t))}
	writing := make(chan struct{}, 100)
	r := newReel(t, p, func(c *Config) {
		c.write = func(path string, b []byte) error {
			writing <- struct{}{}
			time.Sleep(write)
			return os.WriteFile(path, b, 0o644)
		}
	})
	defer r.Close()
	rd, g := joinWith(t, r, p)
	defer rd.Close()
	<-writing
	<-writing
	at := time.Now()
	close(g.revoked)
	<-g.released
	if d := time.Since(at); d > write/3 {
		t.Errorf("the line came back after %v", d)
	}
	eventually(t, "the files to be finished", 5*time.Second, func() bool { return playlist(t, rd).ended })
	l := playlist(t, rd)
	if len(l.names) < 2 {
		t.Errorf("only %d segments were finished", len(l.names))
	}
	tstest.Decodes(t, l.read(t, rd), "what was finished")
}

func joinWith(t testing.TB, r *Reel, p *provider) (*Reader, *grant) {
	t.Helper()
	var g *grant
	rd, err := r.Join(t.Context(), src, channel, func() (model.Grant, error) {
		got, err := p.grant()
		g = got.(*grant)
		return got, err
	})
	if err != nil {
		t.Fatal(err)
	}
	return rd.(*Reader), g
}

func TestUpstreamErrors(t *testing.T) {
	never := func(ctx context.Context, _ int, _ io.Writer) error { <-ctx.Done(); return ctx.Err() }
	null := append([]byte{0x47, 0x1f, 0xff, 0x10}, make([]byte, ts.PacketSize-4)...)
	always := func(err error) func(int) error { return func(int) error { return err } }
	for name, tc := range map[string]struct {
		p     *provider
		want  error // nil: it plays
		opens int   // 0: any number
		by    time.Duration
	}{
		"busy":            {&provider{fail: always(fmt.Errorf("engine: %w", model.ErrLineBusy))}, model.ErrLineBusy, 1, time.Second},
		"gone":            {&provider{fail: always(model.ErrGone)}, model.ErrGone, 1, time.Second},
		"denied":          {&provider{fail: always(model.ErrDenied)}, model.ErrDenied, 1, time.Second},
		"not answering":   {&provider{fail: always(model.ErrUnavailable)}, model.ErrUnavailable, 0, 25 * time.Second},
		"silent":          {&provider{serve: never}, ErrNoPicture, 0, 31 * time.Second},
		"open never ends": {&provider{fail: nil, serve: never}, ErrNoPicture, 0, 31 * time.Second},
		"ends at once":    {&provider{serve: func(context.Context, int, io.Writer) error { return io.EOF }}, ErrNoPicture, 0, 31 * time.Second},
		"a page of text": {&provider{serve: func(ctx context.Context, _ int, w io.Writer) error {
			fmt.Fprint(w, strings.Repeat("<p>no</p>", 999))
			return never(ctx, 0, nil)
		}}, ErrNoPicture, 0, 31 * time.Second},
		"filler and no more": {&provider{serve: func(ctx context.Context, _ int, w io.Writer) error {
			for {
				if _, err := w.Write(null); err != nil {
					return err
				}
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(500 * time.Millisecond):
				}
			}
		}}, ErrNoPicture, 0, 31 * time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r := newReel(t, tc.p, nil)
				defer r.Close()
				rd := join(t, r, tc.p)
				defer rd.Close()
				began := time.Now()
				var b bytes.Buffer
				err := rd.Playlist(t.Context(), &b)
				if !errors.Is(err, tc.want) {
					t.Errorf("got %v, want %v", err, tc.want)
				}
				if d := time.Since(began); d > tc.by {
					t.Errorf("it took %v, want at most %v", d, tc.by)
				}
				if _, ever := tc.p.connections(); tc.opens != 0 && ever != tc.opens {
					t.Errorf("opened %d times, want %d", ever, tc.opens)
				}
				if tc.p.worst > 1 {
					t.Errorf("%d connections at once", tc.p.worst)
				}
			})
		})
	}
}

func TestReconnects(t *testing.T) {
	s := clip(t)
	t.Run("and nothing shows", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			// The connection breaks after 33 s of media. The next one starts twelve
			// seconds earlier, as providers do.
			p := &provider{serve: func(ctx context.Context, n int, w io.Writer) error {
				if n == 1 {
					ctx, stop := context.WithTimeout(ctx, 22*time.Second)
					defer stop()
					s.send(ctx, w, 0)
					return io.ErrUnexpectedEOF
				}
				return s.send(ctx, w, 21.3)
			}}
			r := newReel(t, p, nil)
			defer r.Close()
			rd := join(t, r, p)
			defer rd.Close()
			time.Sleep(time.Minute)
			l := playlist(t, rd)
			if len(l.breaks) != 0 {
				t.Errorf("breaks at %v", l.breaks)
			}
			if _, ever := p.connections(); ever != 2 || p.worst != 1 {
				t.Errorf("%d connections, at most %d at once", ever, p.worst)
			}
			pts := tstest.Packets(t, l.read(t, rd), "v")
			for i := 1; i < len(pts); i++ {
				if pts[i].DTS-pts[i-1].DTS != second/25 {
					t.Fatalf("picture %d follows after %d ticks", i, pts[i].DTS-pts[i-1].DTS)
				}
			}
		})
	})
	t.Run("after silence, with new times", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			p := &provider{serve: func(ctx context.Context, n int, w io.Writer) error {
				if n == 1 {
					quiet, stop := context.WithTimeout(ctx, 20*time.Second)
					defer stop()
					s.send(quiet, w, 0)
					<-ctx.Done()
					return ctx.Err()
				}
				return s.send(ctx, w, 5000)
			}}
			var mu sync.Mutex
			var stages []Stage
			r := newReel(t, p, func(c *Config) {
				c.OnEvent = func(e Event) { mu.Lock(); stages = append(stages, e.Stage); mu.Unlock() }
			})
			defer r.Close()
			rd := join(t, r, p)
			defer rd.Close()
			time.Sleep(time.Minute)
			l := playlist(t, rd)
			if len(l.breaks) != 1 {
				t.Errorf("breaks at %v, want one:\n%s", l.breaks, l.text)
			}
			checkClock(t, l)
			mu.Lock()
			defer mu.Unlock()
			if want := []Stage{Opening, Bytes, Picture, Reconnecting, Picture}; !slices.Equal(stages, want) {
				t.Errorf("stages %v, want %v", stages, want)
			}
		})
	})
	t.Run("until it is hopeless", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			p := &provider{serve: func(ctx context.Context, n int, w io.Writer) error {
				ctx, stop := context.WithTimeout(ctx, 20*time.Second)
				defer stop()
				s.send(ctx, w, 0)
				return io.EOF
			}, fail: func(n int) error {
				if n > 1 {
					return model.ErrUnavailable
				}
				return nil
			}}
			r := newReel(t, p, nil)
			defer r.Close()
			rd := join(t, r, p)
			defer rd.Close()
			time.Sleep(20*time.Second + lostWait + 5*time.Second)
			if l := playlist(t, rd); !l.ended || !errors.Is(rd.Err(), ErrLost) {
				t.Errorf("ended %v, because %v", l.ended, rd.Err())
			}
			if _, ever := p.connections(); ever > 20 {
				t.Errorf("tried %d times", ever)
			}
		})
	})
}

// checkClock makes sure that wall clock time only goes forward and never ahead of
// the clock.
func checkClock(t testing.TB, l listing) {
	t.Helper()
	var at time.Time
	for i, d := range l.durs {
		if w := l.walls[i]; !w.IsZero() {
			if !at.IsZero() && w.Before(at.Add(-time.Duration(d/10*float64(time.Second)))) {
				t.Errorf("segment %d: the clock steps back from %v to %v", i, at, w)
			}
			at = w
		}
		at = at.Add(time.Duration(d * float64(time.Second)))
	}
	if ahead := time.Until(at); ahead > 500*time.Millisecond {
		t.Errorf("the edge is %v in the future", ahead)
	}
	if ahead := time.Until(at); ahead < -20*time.Second {
		t.Errorf("the edge is %v ago", -ahead)
	}
}

func TestClockSurvivesTheBurst(t *testing.T) {
	s := clip(t)
	for _, burst := range []float64{0, 5, 15, 30} {
		t.Run(fmt.Sprintf("%g s", burst), func(t *testing.T) {
			s := s
			s.burst = burst
			synctest.Test(t, func(t *testing.T) {
				p := &provider{serve: steady(s)}
				r := newReel(t, p, nil)
				defer r.Close()
				rd := join(t, r, p)
				defer rd.Close()
				first := playlist(t, rd).walls[0]
				time.Sleep(20 * time.Second)
				if burst <= 15 {
					checkClock(t, playlist(t, rd))
				}
				time.Sleep(5 * time.Minute)
				l := playlist(t, rd)
				checkClock(t, l)
				if !l.walls[0].Equal(first) {
					t.Errorf("the first picture moved from %v to %v", first, l.walls[0])
				}
				if start, edge := rd.Window(); !start.Equal(first) || edge.After(time.Now()) {
					t.Errorf("window %v to %v", start, edge)
				}
			})
		})
	}
}

func TestComingBackToAChannel(t *testing.T) {
	s := clip(t)
	synctest.Test(t, func(t *testing.T) {
		p := &provider{serve: steady(s)}
		r := newReel(t, p, nil)
		defer r.Close()
		rd := join(t, r, p)
		time.Sleep(3 * time.Minute)
		rd.Close()
		time.Sleep(30 * time.Minute)
		rd = join(t, r, p)
		first := playlist(t, rd)
		if len(first.breaks) != 1 {
			t.Fatalf("breaks at %v, want one", first.breaks)
		}
		fresh := 0.0
		for _, d := range first.durs[first.breaks[0]:] {
			fresh += d
		}
		if -first.start > fresh {
			t.Errorf("a player would start %.2f s from the edge, but only %.2f s are new", -first.start, fresh)
		}
		time.Sleep(time.Minute)
		l := playlist(t, rd)
		checkClock(t, l)
		if spans := r.Span(channel); len(spans) != 2 || !spans[0].From.After(spans[1].To.Add(25*time.Minute)) {
			t.Errorf("stretches %v", spans)
		}
		rd.Close()
		// At once: the new stretch must not claim time the old one covers.
		time.Sleep(defaultGrace + 100*time.Millisecond)
		rd = join(t, r, p)
		defer rd.Close()
		time.Sleep(2 * time.Minute)
		l = playlist(t, rd)
		checkClock(t, l)
		if len(l.breaks) != 2 {
			t.Errorf("breaks at %v, want two", l.breaks)
		}
	})
}

func TestPlayerDirectives(t *testing.T) {
	s := clip(t)
	synctest.Test(t, func(t *testing.T) {
		p := &provider{serve: steady(s)}
		r := newReel(t, p, nil)
		defer r.Close()
		rd := join(t, r, p)
		defer rd.Close()
		time.Sleep(10 * time.Minute)
		full := playlist(t, rd)
		last := full.seq + len(full.names) - 1
		ask := func(msn int, skip bool) (listing, time.Duration) {
			var b bytes.Buffer
			at := time.Now()
			if err := rd.PlaylistFor(t.Context(), &b, int64(msn), skip); err != nil {
				t.Fatal(err)
			}
			return parse(t, b.String()), time.Since(at)
		}
		l, waited := ask(last+1, true)
		if got := l.seq + l.skip + len(l.names) - 1; got != last+1 || waited > 4500*time.Millisecond {
			t.Errorf("asked for %d, got up to %d after %v", last+1, got, waited)
		}
		if l.skip < 100 || len(l.text) > 1000 {
			t.Errorf("a delta of %d bytes that skips %d:\n%s", len(l.text), l.skip, l.text)
		}
		if _, waited := ask(last, false); waited != 0 {
			t.Errorf("waited %v for a segment that is there", waited)
		}
		if _, waited := ask(last+50, false); waited != 0 {
			t.Errorf("waited %v for a segment far ahead", waited)
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if err := rd.PlaylistFor(ctx, io.Discard, int64(last+2), false); !errors.Is(err, context.Canceled) {
			t.Errorf("a canceled request returned %v", err)
		}
	})
}

func TestRestart(t *testing.T) {
	s := clip(t)
	synctest.Test(t, func(t *testing.T) {
		p := &provider{serve: steady(s)}
		root := filepath.Join(t.TempDir(), "reel")
		at := func(c *Config) { c.Root = root }
		r := newReel(t, p, at)
		rd := join(t, r, p)
		time.Sleep(2 * time.Minute)
		before := playlist(t, rd)
		quality := rd.Quality()
		r.Close()
		if err := rd.Playlist(t.Context(), io.Discard); err != nil && !errors.Is(err, ErrClosed) {
			t.Errorf("a playlist after closing: %v", err)
		}

		// A crash leaves half a line, a file nobody listed, a file cut short and a
		// conversion.
		dir := filepath.Join(root, shelfName(channel))
		f, err := os.OpenFile(filepath.Join(dir, indexName), os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		f.WriteString(`{"t":"segment","n":9`)
		f.Close()
		stray := filepath.Join(dir, "9999.ts")
		os.WriteFile(stray, []byte("x"), 0o644)
		os.Truncate(filepath.Join(dir, before.names[0]), 100)
		os.MkdirAll(filepath.Join(root, ".small", "x"), 0o755)
		// Neither somebody else's directory nor one that cannot be read just now is
		// ours to delete.
		other, locked := filepath.Join(root, "not-ours"), filepath.Join(root, shelfName("c:us:locked"))
		for _, d := range []string{other, locked} {
			os.Mkdir(d, 0o755)
			os.WriteFile(filepath.Join(d, indexName), nil, 0o000)
		}
		empty := filepath.Join(root, shelfName("c:us:empty"))
		os.Mkdir(empty, 0o755)

		r = newReel(t, p, at)
		defer r.Close()
		if _, err := os.Stat(stray); !errors.Is(err, os.ErrNotExist) {
			t.Error("the stray file is still there")
		}
		if _, err := os.Stat(other); err != nil {
			t.Error("a directory that is not ours was touched")
		}
		if _, err := os.Stat(locked); err != nil && os.Getuid() != 0 {
			t.Error("a channel that could not be read was deleted")
		}
		if _, err := os.Stat(empty); err == nil {
			t.Error("an empty directory was left behind")
		}
		spans := r.Span(channel)
		if len(spans) != 1 || spans[0].To.Sub(spans[0].From) < 2*time.Minute {
			t.Fatalf("after the restart there is %v", spans)
		}
		past, err := r.Past(channel, spans[0].From, spans[0].To)
		if err != nil {
			t.Fatal(err)
		}
		if q := past.Quality(); q.Width != quality.Width || q.FPS != quality.FPS || !q.Measured {
			t.Errorf("quality was %+v, now %+v", quality, q)
		}
		past.Close()

		rd = join(t, r, p)
		defer rd.Close()
		l := playlist(t, rd)
		if l.seq != before.seq+1 {
			t.Errorf("the window starts at %d, want %d", l.seq, before.seq+1)
		}
		if len(l.breaks) != 1 {
			t.Errorf("breaks at %v, want one", l.breaks)
		}
		if l.seq+len(l.names) <= before.seq+len(before.names) {
			t.Error("numbers were used again")
		}
	})
}

func files(t testing.TB, r *Reel, channel string) []int {
	t.Helper()
	list, err := filepath.Glob(filepath.Join(r.cfg.Root, shelfName(channel), "*.ts"))
	if err != nil {
		t.Fatal(err)
	}
	var out []int
	for _, f := range list {
		n, _ := strconv.Atoi(strings.TrimSuffix(filepath.Base(f), ".ts"))
		out = append(out, n)
	}
	slices.Sort(out)
	return out
}

func TestEviction(t *testing.T) {
	s := clip(t)
	t.Run("by size", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			const limit = 16 << 20
			p := &provider{serve: steady(s)}
			r := newReel(t, p, func(c *Config) { c.Bytes = limit })
			defer r.Close()
			old, err := r.Join(t.Context(), "live:2", "c:us:older", p.grant)
			if err != nil {
				t.Fatal(err)
			}
			time.Sleep(2 * time.Minute)
			old.Close()
			time.Sleep(time.Minute)
			rd := join(t, r, p)
			defer rd.Close()
			first := playlist(t, rd)
			// Someone reads the first segment very slowly.
			slow, err := rd.Segment(t.Context(), first.names[0])
			if err != nil {
				t.Fatal(err)
			}
			pin := r.Pin(channel, first.walls[0].Add(40*time.Second), first.walls[0].Add(60*time.Second))
			for range 60 {
				time.Sleep(10 * time.Second)
				if n := r.Usage(); n > limit {
					t.Fatalf("%d bytes, the limit is %d", n, limit)
				}
				l := playlist(t, rd)
				if l.seq > 0 && len(l.names) < 14 {
					t.Fatalf("the window shrank to:\n%s", l.text)
				}
			}
			if left := files(t, r, "c:us:older"); len(left) != 0 {
				t.Errorf("the older channel still has %v", left)
			}
			l := playlist(t, rd)
			have := files(t, r, channel)
			if have[0] != 0 {
				t.Error("the segment being read is gone")
			}
			if have[1] < 10 || have[1] > 16 || have[2] != have[1]+1 {
				t.Errorf("the pinned stretch is gone: %v", have)
			}
			// The window leaves both out: it cannot have holes.
			if l.seq <= have[6]-1 || len(l.breaks) != 0 {
				t.Errorf("window from %d, files %v", l.seq, have)
			}
			b, err := io.ReadAll(slow)
			if err != nil || len(tstest.Packets(t, b, "v")) != 25 {
				t.Errorf("the slow reader got %d bytes and %v", len(b), err)
			}
			slow.Close()
			pin.Release()
			pin.Release()
			time.Sleep(2 * time.Minute)
			if have := files(t, r, channel); have[0] < 20 {
				t.Errorf("released segments stay: %v", have)
			}
		})
	})
	t.Run("by age", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			p := &provider{serve: steady(s)}
			r := newReel(t, p, func(c *Config) { c.Hours = 5 * time.Minute })
			defer r.Close()
			rd := join(t, r, p)
			time.Sleep(20 * time.Minute)
			start, edge := rd.Window()
			if d := edge.Sub(start); d < 4*time.Minute || d > 6*time.Minute {
				t.Errorf("the window is %v", d)
			}
			if n := len(files(t, r, channel)); n > 90 {
				t.Errorf("%d files are left", n)
			}
			rd.Close()
			time.Sleep(10 * time.Minute)
			if have := files(t, r, channel); len(have) != 0 {
				t.Errorf("files %v are left", have)
			}
		})
	})
	t.Run("when others need the disk", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			var free atomic.Int64
			free.Store(10 << 30)
			p := &provider{serve: steady(s)}
			r := newReel(t, p, func(c *Config) { c.free = func(string) (int64, error) { return free.Load(), nil } })
			defer r.Close()
			rd := join(t, r, p)
			defer rd.Close()
			time.Sleep(10 * time.Minute)
			synctest.Wait()
			if r.Tight() || !slices.Equal(r.Channels(), []string{channel}) {
				t.Errorf("tight %v with room enough, channels %v", r.Tight(), r.Channels())
			}
			free.Store(1 << 20)
			time.Sleep(10 * time.Second)
			start, edge := rd.Window()
			if d := edge.Sub(start); d < 50*time.Second || d > 80*time.Second {
				t.Errorf("the window is %v, want the last minute", d)
			}
			if !r.Tight() {
				t.Error("the disk has made the reel shorter, and it does not say so")
			}
			free.Store(10 << 30)
			time.Sleep(10 * time.Second)
			if r.Tight() {
				t.Error("there is room again")
			}
		})
	})
}

func TestDiskFull(t *testing.T) {
	s := clip(t)
	full := &os.PathError{Op: "write", Path: "x", Err: syscall.ENOSPC}
	t.Run("for a while", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			var broken atomic.Bool
			p := &provider{serve: steady(s)}
			r := newReel(t, p, func(c *Config) {
				c.write = func(path string, b []byte) error {
					if broken.Load() {
						os.WriteFile(path, b[:len(b)/2], 0o644)
						return full
					}
					return os.WriteFile(path, b, 0o644)
				}
			})
			defer r.Close()
			rd := join(t, r, p)
			defer rd.Close()
			time.Sleep(3 * time.Minute)
			synctest.Wait()
			had := r.Usage()
			broken.Store(true)
			time.Sleep(9 * time.Second)
			synctest.Wait()
			broken.Store(false)
			time.Sleep(20 * time.Second)
			if r.Usage() >= had {
				t.Error("nothing was evicted to make room")
			}
			l := playlist(t, rd)
			if l.ended || len(l.breaks) != 1 {
				t.Errorf("ended %v, breaks %v", l.ended, l.breaks)
			}
			if n := len(tstest.Packets(t, l.read(t, rd), "v")); n == 0 {
				t.Error("nothing is left")
			}
			for _, n := range files(t, r, channel) {
				if n >= l.seq && !slices.Contains(l.names, fmt.Sprintf("%d.ts", n)) {
					t.Errorf("half a file %d.ts was left behind", n)
				}
			}
		})
	})
	t.Run("for good", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			p := &provider{serve: steady(s)}
			r := newReel(t, p, func(c *Config) { c.write = func(string, []byte) error { return full } })
			defer r.Close()
			rd := join(t, r, p)
			defer rd.Close()
			if err := rd.Playlist(t.Context(), io.Discard); !errors.Is(err, ErrDisk) || !errors.Is(err, syscall.ENOSPC) && err != ErrDisk {
				t.Errorf("got %v", err)
			}
			if now, _ := p.connections(); now != 0 {
				t.Error("still connected")
			}
		})
	})
}

func TestRecording(t *testing.T) {
	s := clip(t)
	synctest.Test(t, func(t *testing.T) {
		p := &provider{serve: steady(s)}
		r := newReel(t, p, func(c *Config) { c.Hours = 5 * time.Minute })
		defer r.Close()
		rd := join(t, r, p)
		time.Sleep(2 * time.Minute)
		from, to := time.Now().Add(-time.Minute), time.Now().Add(4*time.Minute)
		pin := r.Pin(channel, from, to)

		// Someone watches it from the start while it is being made.
		early, err := r.Past(channel, from, to)
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Minute)
		l := playlist(t, early)
		if l.ended || l.seq != 0 || !strings.Contains(l.text, "TYPE:EVENT") || l.start < 0 || l.start > l.durs[0] {
			t.Errorf("a recording under way:\n%s", l.text)
		}
		time.Sleep(4 * time.Minute)
		grown := playlist(t, early)
		if !grown.ended || !slices.Equal(grown.names[:len(l.names)], l.names) {
			t.Errorf("when it is over:\n%s", grown.text)
		}
		early.Close()
		rd.Close()
		time.Sleep(20 * time.Minute) // everything else has gone by now

		have, size := pin.Have()
		if len(have) != 1 || have[0].From.After(from) || have[0].To.Before(to) || size == 0 {
			t.Fatalf("recorded %v, %d bytes", have, size)
		}
		dir := filepath.Join(t.TempDir(), "keep", "12")
		if err := pin.Export(t.Context(), dir); err != nil {
			t.Fatal(err)
		}
		if err := pin.Export(t.Context(), dir); !errors.Is(err, os.ErrExist) {
			t.Errorf("exporting over a recording: %v", err)
		}
		one, _ := os.Stat(filepath.Join(r.cfg.Root, shelfName(channel), grown.names[0]))
		two, err := os.Stat(filepath.Join(dir, "0.ts"))
		if err != nil || !os.SameFile(one, two) {
			t.Errorf("the recording is a copy, not a link (%v)", err)
		}
		pin.Release()
		time.Sleep(time.Minute)
		if left := files(t, r, channel); len(left) != 0 {
			t.Errorf("the reel still has %v", left)
		}

		k, err := ReadKept(dir)
		if err != nil || k.Channel != channel || k.Bytes != size || !slices.Equal(k.Stretches, have) || k.Quality.Height != 180 {
			t.Errorf("read back %+v, %v", k, err)
		}
		kept, err := r.OpenKept(dir)
		if err != nil {
			t.Fatal(err)
		}
		defer kept.Close()
		l = playlist(t, kept)
		if !l.ended || !strings.Contains(l.text, "TYPE:VOD") || l.seq != 0 {
			t.Errorf("a finished recording:\n%s", l.text)
		}
		total := 0.0
		for _, d := range l.durs {
			total += d
		}
		if n := len(tstest.Packets(t, l.read(t, kept), "v")); float64(n) != total*25 {
			t.Errorf("%d pictures in %.2f s", n, total)
		}
		if err := r.Pin(channel, from, to).Export(t.Context(), dir+"x"); err == nil {
			t.Error("exported a recording of nothing")
		}
	})
}

func TestNamesNeverReachTheDisk(t *testing.T) {
	s := clip(t)
	synctest.Test(t, func(t *testing.T) {
		p := &provider{serve: steady(s)}
		r := newReel(t, p, nil)
		defer r.Close()
		evil := "../../c:us:\x00/etc/" + strings.Repeat("é", 300)
		rd, err := r.Join(t.Context(), src, evil, p.grant)
		if err != nil {
			t.Fatal(err)
		}
		defer rd.Close()
		playlist(t, rd.(*Reader))
		if name := shelfName(evil); !ours.MatchString(name) {
			t.Errorf("directory %q", name)
		}
		for _, name := range []string{"../index", "index", "0", "-1.ts", "0.ts/../0.ts", "99.ts", "0x0.ts", "", ".ts"} {
			if f, err := rd.Segment(t.Context(), name); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("segment %q: %v %v", name, f, err)
			}
		}
	})
}
