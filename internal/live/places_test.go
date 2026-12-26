package live

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/media/ts/tstest"
)

// fields is a channel that a browser cannot show as it comes, in pieces of two seconds.
func fields(t testing.TB, sec float64) []byte {
	return tstest.Make(t, tstest.Clip{Seconds: sec, Size: "320x180", Video: []string{"-c:v", "mpeg2video", "-g", "25", "-b:v", "300k", "-flags", "+ilme+ildct"}})
}

// slowly is an ffmpeg that takes a moment before it begins.
func slowly(t testing.TB, d time.Duration) (bin string, pids func() []int) {
	real, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Fatal(err)
	}
	return counted(t, fmt.Sprintf(`sleep %.2f; exec %s "$@"`, d.Seconds(), real))
}

// crowd is an ffmpeg that writes down when it begins and ends, and most says how many ran at the same time.
func crowd(t testing.TB, do string) (bin string, most func() int) {
	dir := t.TempDir()
	bin, book := filepath.Join(dir, "ffmpeg"), filepath.Join(dir, "book")
	script := fmt.Sprintf("#!/bin/sh\necho + >> %s\n%s\ncode=$?\necho - >> %s\nexit $code\n", book, do, book)
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin, func() (worst int) {
		b, err := os.ReadFile(book)
		if err != nil {
			t.Fatal(err)
		}
		on := 0
		for line := range strings.Lines(string(b)) {
			if strings.HasPrefix(line, "+") {
				on++
			} else {
				on--
			}
			worst = max(worst, on)
		}
		return worst
	}
}

func get(ctx context.Context, rd *Reader, name string) error {
	f, err := rd.Segment(ctx, name)
	if err != nil {
		return err
	}
	_, err = io.Copy(io.Discard, f)
	return errors.Join(err, f.Close())
}

// A screen that goes somewhere else, or goes away, takes nothing from anybody who waits: neither from somebody who plays
// the past of the channel, nor from one who watches a recording, nor from another screen on the channel.
func TestNobodyLosesWhatTheyWaitFor(t *testing.T) {
	b := fields(t, 24)
	for name, tc := range map[string]struct {
		open func(t *testing.T, r *Reel, p *provider, dir string) (goes, waits *Reader)
	}{
		"the past of the channel": {func(t *testing.T, r *Reel, p *provider, _ string) (goes, waits *Reader) {
			goes = openFor(t, r, p, laptop)
			eventually(t, "the segments", 30*time.Second, func() bool {
				return r.Span(channel) != nil && r.Span(channel)[0].To.Sub(r.Span(channel)[0].From) > 20*time.Second
			})
			past, err := r.Past(channel, time.Now().Add(-time.Hour), time.Now().Add(-time.Second))
			if err != nil {
				t.Fatal(err)
			}
			past.For(laptop)
			return goes, past
		}},
		"another screen": {func(t *testing.T, r *Reel, p *provider, _ string) (goes, waits *Reader) {
			goes, waits = openFor(t, r, p, laptop), openFor(t, r, p, laptop)
			eventually(t, "the segments", 30*time.Second, func() bool {
				return r.Span(channel) != nil && r.Span(channel)[0].To.Sub(r.Span(channel)[0].From) > 20*time.Second
			})
			return goes, waits
		}},
		"a recording": {func(t *testing.T, r *Reel, _ *provider, dir string) (goes, waits *Reader) {
			for _, rd := range []**Reader{&goes, &waits} {
				var err error
				if *rd, err = r.OpenKept(dir); err != nil {
					t.Fatal(err)
				}
				(*rd).For(laptop)
			}
			return goes, waits
		}},
	} {
		for _, how := range []string{"goes somewhere else", "goes away"} {
			t.Run(name+", one "+how, func(t *testing.T) {
				t.Parallel()
				dir := ""
				if name == "a recording" {
					dir = record(t, &provider{serve: whole(b)}, 20)
				}
				bin, pids := slowly(t, 1200*time.Millisecond)
				r, p := once(t, b, func(c *Config) { c.FFmpeg = bin })
				defer r.Close()
				goes, waits := tc.open(t, r, p, dir)
				defer goes.Close()
				defer waits.Close()
				l := playlist(t, goes)
				if len(l.names) < 9 {
					t.Fatalf("too short:\n%s", l.text)
				}
				if err := get(t.Context(), goes, l.names[0]); err != nil {
					t.Fatal(err)
				}
				before := len(pids())
				got := make(chan error, 1)
				go func() { got <- get(t.Context(), waits, l.names[2]) }()
				eventually(t, "the conversion to begin", 10*time.Second, func() bool { return len(pids()) > before || len(got) > 0 })
				if how == "goes away" {
					goes.Close()
				} else if err := get(t.Context(), goes, l.names[8]); err != nil {
					t.Errorf("who has gone there: %v", err)
				}
				if err := <-got; err != nil {
					t.Errorf("who waited gets %v", err)
				}
			})
		}
	}
}

// What was being made for a screen that has gone away is of no use to a TV that watches the channel as it comes.
func TestWhatIsForNobodyStops(t *testing.T) {
	t.Parallel()
	real, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Fatal(err)
	}
	bin, pids := counted(t, `sleep 1; exec `+real+` "$@"`)
	r, p := once(t, fields(t, 24), func(c *Config) { c.FFmpeg = bin })
	defer r.Close()
	tv := openFor(t, r, p, television)
	defer tv.Close()
	eventually(t, "the segments", 30*time.Second, func() bool { return length(playlist(t, tv)) > 20 })
	l := playlist(t, tv)
	rd := openFor(t, r, p, laptop)
	ctx, hangUp := context.WithCancel(t.Context())
	got := make(chan error, 1)
	go func() { got <- get(ctx, rd, l.names[3]) }()
	eventually(t, "the conversion to begin", 10*time.Second, func() bool { return len(pids()) > 0 })
	if err := get(t.Context(), tv, l.names[4]); err != nil {
		t.Fatal(err)
	}
	hangUp()
	if err := <-got; !errors.Is(err, context.Canceled) {
		t.Errorf("who hung up gets %v", err)
	}
	rd.Close()
	eventually(t, "ffmpeg to be gone", 700*time.Millisecond, func() bool { return !slices.ContainsFunc(pids(), alive) })
}

// Forty requests for forty pieces are no reason to start forty programs, whether the picture is made or the sound.
func TestFortyRequestsAtOnce(t *testing.T) {
	latm := func(t testing.TB) []byte {
		return tstest.Make(t, tstest.Clip{Seconds: 180, Audio: []string{"-c:a", "aac", "-b:a", "96k", "-mpegts_flags", "+latm"}})
	}
	cores := runtime.GOMAXPROCS(0)
	for name, tc := range map[string]struct {
		clip func(testing.TB) []byte
		sec  float64
		most int
	}{
		"pictures": {func(t testing.TB) []byte { return fields(t, 90) }, 85, 2 * max(2, cores/8)},
		"voices":   {latm, 165, 2 * min(max(2, cores/2), 8)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			real, err := exec.LookPath("ffmpeg")
			if err != nil {
				t.Fatal(err)
			}
			dir := record(t, &provider{serve: whole(tc.clip(t))}, tc.sec)
			bin, most := crowd(t, `sleep 0.2; `+real+` "$@"`)
			r := newReel(t, &provider{}, func(c *Config) { c.FFmpeg = bin })
			defer r.Close()
			rd, err := r.OpenKept(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer rd.Close()
			rd.For(laptop)
			l := playlist(t, rd)
			if len(l.names) < 40 {
				t.Fatalf("%d pieces", len(l.names))
			}
			var all sync.WaitGroup
			for _, name := range l.names[:40] {
				all.Go(func() {
					err := get(t.Context(), rd, name)
					for errors.Is(err, context.DeadlineExceeded) { // players ask again
						err = get(t.Context(), rd, name)
					}
					if err != nil {
						t.Errorf("%s: %v", name, err)
					}
				})
			}
			all.Wait()
			if n := most(); n > tc.most {
				t.Errorf("%d programs ran at once, not %d at most", n, tc.most)
			}
		})
	}
}

// Whoever waits for something that does not come is told so in time, also when its turn never came.
func TestAnAnswerAtTheDeadline(t *testing.T) {
	t.Parallel()
	dir := record(t, &provider{serve: whole(fields(t, 40))}, 35)
	bin, pids := counted(t, `exec sleep 60`)
	r := newReel(t, &provider{}, func(c *Config) { c.FFmpeg = bin })
	defer r.Close()
	rd, err := r.OpenKept(dir)
	if err != nil {
		t.Fatal(err)
	}
	rd.For(laptop)
	at := time.Now()
	var all sync.WaitGroup
	for n := range 15 {
		all.Go(func() {
			err := get(t.Context(), rd, fmt.Sprintf("%d.ts", n))
			if took := time.Since(at); !errors.Is(err, ErrBehind) || took < smallWait-time.Second || took > smallWait+3*time.Second {
				t.Errorf("piece %d: %v after %v", n, err, took)
			}
		})
	}
	time.Sleep(smallWait - time.Second)
	if n := len(pids()); n == 0 || n > 2*max(2, runtime.GOMAXPROCS(0)/8) {
		t.Errorf("%d programs were started", n)
	}
	all.Wait()
	rd.Close()
	eventually(t, "the programs to be gone", 3*time.Second, func() bool { return !slices.ContainsFunc(pids(), alive) })
}

// When a machine turns out to be too slow for a size, whoever waits for a picture in it gets the smaller one instead.
func TestSmallerForEverybodyWhoWaits(t *testing.T) {
	t.Parallel()
	b := tstest.Make(t, tstest.Clip{Seconds: 6, Size: "1920x1080", FPS: "50", Filter: "interlace=lowpass=off",
		Video: []string{"-c:v", "libx264", "-preset", "ultrafast", "-g", "25", "-flags", "+ilme+ildct", "-x264-params", "tff=1"}})
	real, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Fatal(err)
	}
	bin, _ := counted(t, `case "$*" in *min\(1080*) exec sleep 60;; esac; exec `+real+` "$@"`)
	r, p := once(t, b, func(c *Config) { c.FFmpeg = bin })
	defer r.Close()
	tv, rd, other := openFor(t, r, p, television), openFor(t, r, p, laptop), openFor(t, r, p, laptop)
	defer tv.Close()
	defer rd.Close()
	defer other.Close()
	first := playlist(t, tv).names[0]
	began := make(chan struct{})
	go func() {
		defer close(began)
		playlist(t, rd)
	}()
	time.Sleep(5 * time.Second)
	if err := get(t.Context(), other, first); err != nil {
		t.Errorf("who waited gets %v", err)
	}
	<-began
	if h := rd.Gets().Height; h != 720 {
		t.Errorf("the first screen gets %d lines", h)
	}
}

// Whose turn it is: first what somebody waits for, and of that first what is for the screen that has the least left to play.
func TestWhoRunsDryFirst(t *testing.T) {
	r := newReel(t, &provider{}, nil)
	defer r.Close()
	now := time.Now()
	r.cfg.now = func() time.Time { return now }
	r.pictures.many = 1
	sh := newShelf(t.TempDir(), channel, 0)
	in := &inside{Video: "mpeg2", Height: 1080, Interlaced: true}
	r.strains[r.kindOf(in)] = &strain{}
	r.cfg.FFmpeg = "ffmpeg"
	for n := range 40 {
		sh.segs = append(sh.segs, &segment{home: sh, n: int64(n), dur: 2 * second, in: in})
	}
	var mu sync.Mutex
	var order []int64
	finish := make(chan struct{})
	work := func(s *segment) *rendition {
		return r.make(s, full.name, nil, func(ctx context.Context, q *rendition) (int64, error) {
			leave, err := r.place(ctx, &r.pictures, q)
			if err != nil {
				return 0, err
			}
			defer leave()
			mu.Lock()
			order = append(order, s.n)
			mu.Unlock()
			select {
			case <-finish:
				return 0, nil
			case <-ctx.Done():
				return 0, ctx.Err()
			}
		})
	}
	screen := func(at int, left time.Duration) *Reader {
		rd := r.reader(sh)
		rd.ask, rd.asked = copies.Ask{Quality: "auto"}, true
		rd.asks, rd.fed, rd.dry, rd.due = sh.segs[at], sh.segs[at], now.Add(left), now.Add(left)
		return rd
	}
	inLine := func(n int) {
		eventually(t, "the line", 5*time.Second, func() bool { r.mu.Lock(); defer r.mu.Unlock(); return len(r.pictures.line) == n })
	}
	r.mu.Lock()
	var qs []*rendition
	hold := screen(0, 0)
	qs = append(qs, work(sh.segs[0]))
	r.mu.Unlock()
	eventually(t, "the first", 5*time.Second, func() bool { r.mu.Lock(); defer r.mu.Unlock(); return len(r.pictures.run) == 1 })
	r.mu.Lock()
	hold.waitFor(qs[0])
	calm, close1, dry := screen(10, 30*time.Second), screen(20, 5*time.Second), screen(30, -time.Second)
	add := func(s int, rd *Reader) {
		q := work(sh.segs[s])
		qs = append(qs, q)
		if rd != nil {
			rd.waitFor(q)
		}
	}
	add(12, nil)    // ahead of the calm one
	add(21, nil)    // ahead of the one that has five seconds
	add(11, calm)   // what it waits for
	add(22, close1) // the same
	add(31, dry)    // and of who stands still
	add(1, nil)     // ahead of the first
	r.mu.Unlock()
	inLine(6)
	for i := range qs {
		eventually(t, "the next", 5*time.Second, func() bool { mu.Lock(); defer mu.Unlock(); return len(order) == i+1 })
		finish <- struct{}{}
	}
	for _, q := range qs {
		<-q.ready
	}
	if got, want := fmt.Sprint(order), "[0 31 22 11 1 21 12]"; got != want {
		t.Errorf("made in the order %s, want %s", got, want)
	}
}

// Somebody may leave between two steps of a request of theirs. Nothing is begun for them any more: nobody would stop it.
func TestNothingIsBegunForWhoHasLeft(t *testing.T) {
	t.Parallel()
	b := tstest.Make(t, tstest.Clip{Seconds: 8, FPS: "50", GOP: 25, Audio: []string{"-c:a", "ac3", "-b:a", "192k"}})
	dir := record(t, &provider{serve: whole(b)}, 5)
	bin, pids := counted(t, "")
	r := newReel(t, &provider{}, func(c *Config) { c.FFmpeg = bin })
	defer r.Close()
	rd, err := r.OpenKept(dir)
	if err != nil {
		t.Fatal(err)
	}
	rd.For(laptop)
	playlist(t, rd)
	s := rd.sh.segs[1]
	for _, one := range rd.sh.segs { // what the playlist has got ready
		for _, q := range one.small {
			<-q.ready
		}
	}
	rd.Close()
	was := len(pids())
	if _, err := rd.send(t.Context(), s, 0, inStream, func() {}); !errors.Is(err, ErrClosed) {
		t.Errorf("a segment: %v", err)
	}
	if _, err := rd.openingFor(t.Context(), s); !errors.Is(err, ErrClosed) {
		t.Errorf("the beginning of a stretch: %v", err)
	}
	r.mu.Lock()
	for _, s := range rd.sh.segs {
		if len(s.small) > 0 {
			t.Errorf("%d conversions of segment %d", len(s.small), s.n)
		}
	}
	r.mu.Unlock()
	r.Close() // waits for what runs
	if n := len(pids()) - was; n > 0 {
		t.Errorf("ffmpeg ran %d times", n)
	}
}
