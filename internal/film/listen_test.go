package film

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// lengthy is a film of ten minutes at about 2 Mbit/s: twenty seconds of it, thirty times over.
func lengthy(t testing.TB, ext string) string {
	t.Helper()
	made.Lock()
	defer made.Unlock()
	name := "lengthy." + ext
	path := filepath.Join(made.dir, name)
	err, ok := made.done[name]
	if !ok {
		once := filepath.Join(made.dir, "once-"+name)
		for _, args := range [][]string{
			{"-f", "lavfi", "-i", "testsrc2=s=640x360:r=24:d=20", "-f", "lavfi", "-i", "sine=f=440:r=48000:d=20",
				"-vf", "noise=alls=8:allf=t", "-c:v", "libx264", "-preset", "ultrafast", "-b:v", "2M", "-maxrate", "2M", "-bufsize", "2M", "-g", "48", "-c:a", "aac", "-pix_fmt", "yuv420p", once},
			{"-stream_loop", "29", "-i", once, "-map", "0", "-c", "copy", path},
		} {
			c := exec.Command("ffmpeg", append([]string{"-v", "error", "-nostdin", "-y"}, args...)...)
			if out, e := c.CombinedOutput(); e != nil {
				err = errors.New(e.Error() + ": " + string(out))
				break
			}
		}
		made.done[name] = err
	}
	if err != nil {
		t.Fatalf("making %s: %v", name, err)
	}
	return path
}

// left checks that nothing of a film is left in the house.
func left(t *testing.T, s *Store, src model.SourceID) {
	t.Helper()
	if st := s.Status(src); st.Have != 0 || st.Total != 0 {
		t.Errorf("left in the house: %+v", st)
	}
	list, err := os.ReadDir(s.opt.Dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range list {
		if e.Name() != convDir {
			t.Errorf("left on the disk: %s", e.Name())
		}
	}
}

// loud is the root of the mean square of 16-bit sound.
func loud(b []byte) float64 {
	var sum float64
	for i := 0; i+1 < len(b); i += 2 {
		v := float64(int16(binary.LittleEndian.Uint16(b[i:])))
		sum += v * v
	}
	return sum / float64(max(len(b)/2, 1))
}

// A listen takes half a minute of sound and fifteen pictures at each place, fetching no more of the
// film than that takes, gives the line back and leaves nothing.
func TestListen(t *testing.T) {
	for _, ext := range []string{"mkv", "mp4"} { // the index of the MP4 is at its end
		t.Run(ext, func(t *testing.T) {
			path := lengthy(t, ext)
			is, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			p := &provider{path: path}
			s := newStore(t, Options{Upstream: p})
			l := &line{}
			info, got, err := s.Listen(t.Context(), src, ext, []float64{0.2, 0.7}, l.claim)
			if err != nil {
				t.Fatal(err)
			}
			if info.Duration < 599*time.Second || len(info.Tracks) != 2 {
				t.Errorf("it is made of %+v", info)
			}
			if len(got) != 2 {
				t.Fatalf("%d places", len(got))
			}
			for i, x := range got {
				if n := len(x.Sound); n < 29*soundRate*2 || n > 30*soundRate*2 || loud(x.Sound) < 100 {
					t.Errorf("place %d: %d bytes of sound, level %.0f", i, n, loud(x.Sound))
				}
				if len(x.Pictures) < 14 || len(x.Pictures) > 15 {
					t.Fatalf("place %d: %d pictures", i, len(x.Pictures))
				}
				for _, pic := range x.Pictures {
					if pic.W != 1280 || pic.H != 288 || len(pic.Pix) != 1280*288 {
						t.Fatalf("a picture of %d by %d, %d bytes", pic.W, pic.H, len(pic.Pix))
					}
				}
			}
			if l.live.Load() != 0 {
				t.Error("the line was not given back")
			}
			if len(l.asked) != 1 {
				t.Errorf("the line was asked for %d times", len(l.asked))
			}
			// Two places of 30 s of 600 s, the index and a little beyond each.
			if n := p.served.Load(); n > is.Size()*2/5 {
				t.Errorf("%d of %d bytes were fetched for two places", n, is.Size())
			}
			if _, over := p.seen(); over > 0 {
				t.Error("two connections at once")
			}
			left(t, s, src)
		})
	}
}

// Somebody else takes the line in the middle of a place: it ends at once, and nothing stays.
func TestListenGivesTheLineUp(t *testing.T) {
	p := &provider{path: lengthy(t, "mkv"), rate: 1 << 20}
	s := newStore(t, Options{Upstream: p})
	l := &line{}
	done := make(chan error, 1)
	go func() {
		_, _, err := s.Listen(t.Context(), src, "mkv", []float64{0.5}, l.claim)
		done <- err
	}()
	until(t, "a few megabytes have come", func() bool { return p.served.Load() > 3<<20 })
	began := time.Now()
	l.take(&model.Busy{Holder: model.LineUse{Title: "News"}})
	select {
	case err := <-done:
		if _, taken := errors.AsType[*model.Busy](err); !taken {
			t.Errorf("got %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("it went on")
	}
	if d := time.Since(began); d > 3*time.Second {
		t.Errorf("it took %v to end", d)
	}
	if l.live.Load() != 0 {
		t.Error("the line was kept")
	}
	left(t, s, src)
}

// A film that somebody watches or that is coming in is left alone, and a viewer who comes while it
// is listened to has it at once; what came in then stays with them.
func TestListenLeavesWhatIsWatched(t *testing.T) {
	path := lengthy(t, "mkv")
	p := &provider{path: path}
	s := newStore(t, Options{Upstream: p})
	l := &line{}
	r, err := s.Open(t.Context(), src, "mkv", l.claim)
	if err != nil {
		t.Fatal(err)
	}
	until(t, "a part is here", func() bool { return s.Status(src).Have > 1<<20 })
	asked := len(l.asked)
	if _, _, err := s.Listen(t.Context(), src, "mkv", []float64{0.5}, l.claim); !errors.Is(err, ErrInUse) {
		t.Errorf("listening to what is watched: %v", err)
	}
	if len(l.asked) != asked {
		t.Error("it asked for the line")
	}
	r.Close()

	// Coming in for later.
	s2 := newStore(t, Options{Upstream: &provider{path: path}})
	if err := s2.Fetch(t.Context(), src, "mkv"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s2.Listen(t.Context(), src, "mkv", []float64{0.5}, l.claim); !errors.Is(err, ErrInUse) {
		t.Errorf("listening to what is coming in: %v", err)
	}
	if !s2.Status(src).Queued {
		t.Error("it was taken off the queue")
	}

	// A viewer arrives in the middle of a listen.
	p3 := &provider{path: path, rate: 1 << 20}
	s3 := newStore(t, Options{Upstream: p3})
	mine := &line{}
	done := make(chan error, 1)
	go func() {
		_, _, err := s3.Listen(t.Context(), src, "mkv", []float64{0.5}, mine.claim)
		done <- err
	}()
	until(t, "a few megabytes have come", func() bool { return p3.served.Load() > 2<<20 })
	theirs := &line{}
	viewer, err := s3.Open(t.Context(), src, "mkv", theirs.claim)
	if err != nil {
		t.Fatal(err)
	}
	defer viewer.Close()
	select {
	case err := <-done:
		if !errors.Is(err, ErrInUse) {
			t.Errorf("got %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("it went on")
	}
	until(t, "the viewer has the line, not the listen", func() bool { return theirs.times() > 0 && theirs.live.Load() == 1 && mine.live.Load() == 0 })
	if s3.Status(src).Have == 0 {
		t.Error("what the viewer has was thrown away")
	}
	var b [4]byte
	if _, err := viewer.(*Reader).ReadAtContext(t.Context(), b[:], 8<<20); err != nil {
		t.Errorf("the viewer: %v", err)
	}
}

// No film makes room for a listen, and what was here of the film stays.
func TestListenMakesNoRoom(t *testing.T) {
	path := lengthy(t, "mkv")
	is, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	p, l := &provider{path: path}, &line{}
	s := newStore(t, Options{Upstream: p, Budget: is.Size() + 1<<20, Background: func(context.Context, model.SourceID) (model.Grant, error) { return l.claim(model.PriFetch) }})
	if err := s.Fetch(t.Context(), "movie:1", "mkv"); err != nil {
		t.Fatal(err)
	}
	until(t, "it is in the house", func() bool { return s.Status("movie:1").Complete })
	if _, _, err := s.Listen(t.Context(), "movie:2", "mkv", []float64{0.5}, l.claim); err != nil {
		t.Fatal(err)
	}
	if !s.Status("movie:1").Complete || s.Status("movie:2").Have != 0 {
		t.Errorf("after a listen: %+v, %+v", s.Status("movie:1"), s.Status("movie:2"))
	}
	// Listened to from the disk: it needs no line and it stays.
	before := p.served.Load()
	if _, got, err := s.Listen(t.Context(), "movie:1", "mkv", []float64{0.5}, l.claim); err != nil || len(got) != 1 || len(got[0].Sound) == 0 {
		t.Fatalf("a film in the house: %v", err)
	}
	if !s.Status("movie:1").Complete || p.served.Load() != before {
		t.Error("a film in the house was fetched again, or thrown out")
	}
}

// What cannot be listened to says so, and leaves nothing.
func TestListenToWhatCannotBe(t *testing.T) {
	s := newStore(t, Options{Upstream: &provider{path: film(t, "plain.mkv")}})
	if _, _, err := s.Listen(t.Context(), src, "mkv", []float64{0.5}, (&line{}).claim); !errors.Is(err, ErrNotMedia) {
		t.Errorf("forty seconds: %v", err)
	}
	left(t, s, src)
	s = newStore(t, Options{Upstream: &provider{path: lengthy(t, "mkv"), fail: func(int, int64) error { return model.ErrGone }}})
	l := &line{}
	if _, _, err := s.Listen(t.Context(), src, "mkv", []float64{0.5}, l.claim); !errors.Is(err, model.ErrGone) {
		t.Errorf("gone: %v", err)
	}
	until(t, "the line is given back", func() bool { return l.live.Load() == 0 })
	left(t, s, src)
}

// Who comes to watch gets the line in their own name, also when enough of the film is in the house
// to start at once, and also from a glance. The grant of a glance or a listen is the least of all:
// whoever wants the line takes it from a viewer on it, without asking.
func TestAViewerTakesOverTheLine(t *testing.T) {
	path := lengthy(t, "mkv")
	listen := func(places ...float64) func(*Store, *line) error {
		return func(s *Store, l *line) error {
			_, _, err := s.Listen(context.Background(), src, "mkv", places, l.claim)
			return err
		}
	}
	for name, c := range map[string]struct {
		look  func(*Store, *line) error
		ready int64 // fetched before the viewer comes
	}{
		"short of film": {listen(0.5), 1},
		"film to go on": {listen(0, 0.5), 12 << 20},
		"from a glance": {func(s *Store, l *line) error {
			_, err := s.Glance(context.Background(), src, "mkv", l.claim)
			return err
		}, 1},
	} {
		t.Run(name, func(t *testing.T) {
			p := &provider{path: path, rate: 4 << 20, latency: 300 * time.Millisecond}
			if name == "from a glance" {
				p.rate = 256 << 10
			}
			s := newStore(t, Options{Upstream: p})
			mine, theirs := &line{}, &line{}
			done := make(chan error, 1)
			go func() { done <- c.look(s, mine) }()
			until(t, "the look is under way", func() bool { return p.served.Load() >= c.ready })
			viewer, err := s.Open(t.Context(), src, "mkv", theirs.claim)
			if err != nil {
				t.Fatal(err)
			}
			defer viewer.Close()
			until(t, "the viewer has the line", func() bool { return theirs.live.Load() == 1 && mine.live.Load() == 0 })
			var b [4]byte
			if _, err := viewer.(*Reader).ReadAtContext(t.Context(), b[:], 100<<20); err != nil {
				t.Errorf("the viewer: %v", err)
			}
			<-done
			if _, over := p.seen(); over > 0 {
				t.Error("two connections at once")
			}
		})
	}
}

// The server is cut off in the middle of a listen. What had come in for it is gone at the next
// start; what somebody has come to watch meanwhile is not.
func TestListenCutOff(t *testing.T) {
	path := lengthy(t, "mkv")
	// asLeft is the store's directory as a power cut would leave it now.
	asLeft := func(t *testing.T, s *Store) *Store {
		t.Helper()
		dir := t.TempDir()
		var m meta
		base := filepath.Join(s.opt.Dir, "movie-7")
		until(t, "the map is on the disk", func() bool {
			b, err := os.ReadFile(base + metaSuffix)
			return err == nil && json.Unmarshal(b, &m) == nil && m.Total > 0
		})
		b, err := os.ReadFile(base + metaSuffix)
		if err != nil {
			t.Fatal(err)
		}
		for name, body := range map[string][]byte{"movie-7" + metaSuffix: b, "movie-7" + dataSuffix: nil} {
			if err := os.WriteFile(filepath.Join(dir, name), body, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Truncate(filepath.Join(dir, "movie-7"+dataSuffix), m.Total); err != nil {
			t.Fatal(err)
		}
		return newStore(t, Options{Dir: dir, Upstream: &provider{path: path}})
	}
	for name, watched := range map[string]bool{"nobody came": false, "a viewer came": true} {
		t.Run(name, func(t *testing.T) {
			p := &provider{path: path, rate: 768 << 10}
			s := newStore(t, Options{Upstream: p})
			done := make(chan error, 1)
			ctx, stop := context.WithCancel(context.Background())
			defer func() { stop(); <-done }()
			go func() {
				_, _, err := s.Listen(ctx, src, "mkv", []float64{0.5}, (&line{}).claim)
				done <- err
			}()
			until(t, "a few megabytes have come", func() bool { return p.served.Load() > 2<<20 })
			if watched {
				viewer, err := s.Open(t.Context(), src, "mkv", (&line{}).claim)
				if err != nil {
					t.Fatal(err)
				}
				defer viewer.Close()
			}
			after := asLeft(t, s)
			switch list := after.List(); {
			case watched && len(list) != 1:
				t.Errorf("what somebody watches: %+v", list)
			case !watched:
				if len(list) != 0 {
					t.Errorf("a film nobody asked for is listed: %+v", list)
				}
				left(t, after, src)
			}
		})
	}
}

// slowly is an ffmpeg that takes sound at the pace of the film, and says when it does.
func slowly(t *testing.T, started string) string {
	t.Helper()
	return script(t, `case "$*" in *s16le*) : > "`+started+`"; exec "$real" -readrate 1 "$@";; esac
exec "$real" "$@"
`)
}

// script stands in for ffmpeg: a shell script in which $real is the program itself.
func script(t *testing.T, body string) string {
	t.Helper()
	real, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "ffmpeg")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nreal='"+real+"'\n"+body), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

// A film in the house can be deleted while it is listened to: nobody is watching it.
func TestRemoveWhileListenedTo(t *testing.T) {
	p, l := &provider{path: lengthy(t, "mkv")}, &line{}
	started := filepath.Join(t.TempDir(), "started")
	s := newStore(t, Options{Upstream: p, FFmpeg: slowly(t, started), Background: func(context.Context, model.SourceID) (model.Grant, error) { return l.claim(model.PriFetch) }})
	if err := s.Fetch(t.Context(), src, "mkv"); err != nil {
		t.Fatal(err)
	}
	until(t, "it is in the house", func() bool { return s.Status(src).Complete })
	done := make(chan error, 1)
	go func() {
		_, _, err := s.Listen(context.Background(), src, "mkv", []float64{0.5}, l.claim)
		done <- err
	}()
	until(t, "the converter runs", func() bool { _, err := os.Stat(started); return err == nil })
	if err := s.Remove(src); err != nil {
		t.Errorf("remove: %v", err)
	}
	select {
	case err := <-done:
		if !errors.Is(err, ErrInUse) {
			t.Errorf("got %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("it went on")
	}
	left(t, s, src)
}

// Resampled from between two samples, 30 s of 44.1 kHz sound come out a sample or two longer than
// 30 s. That is no flood: it is cut to length.
func TestListenToSoundThatRunsOver(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cd.mkv")
	if out, err := exec.Command("ffmpeg", "-v", "error", "-nostdin", "-f", "lavfi", "-i", "testsrc2=s=192x108:r=24:d=100",
		"-f", "lavfi", "-i", "aevalsrc=0.3*sin(2*PI*440*t)|0.3*sin(2*PI*550*t):s=44100:d=100", "-c:v", "libx264", "-preset", "ultrafast", "-c:a", "aac", "-pix_fmt", "yuv420p", path).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	// Places at which ffmpeg 8.0 writes two bytes too many; other versions have others, so
	// some are added here too.
	over := script(t, `"$real" "$@" || exit
case "$*" in *s16le*) printf '\0\0\0\0\0\0\0\0';; esac
`)
	s := newStore(t, Options{Upstream: &provider{path: path}, FFmpeg: over})
	_, got, err := s.Listen(t.Context(), src, "mkv", []float64{10.639 / 100.023, 52.644 / 100.023}, (&line{}).claim)
	if err != nil {
		t.Fatal(err)
	}
	for i, x := range got {
		if len(x.Sound) != int(Stretch.Seconds())*soundRate*2 {
			t.Errorf("place %d: %d bytes of sound", i, len(x.Sound))
		}
	}
}

// A listen's read does not go on from where nobody reads any more: the reads may have gone far ahead
// in what is in the house already, and all that lies between would come in for nothing.
func TestListenReadsOnlyWhereItIsAskedFor(t *testing.T) {
	s := newStore(t, Options{})
	f := s.newFile(src, "mkv")
	f.readers = []*Reader{{f: f, brief: true, quit: func(error) {}}}
	f.focus = 100 << 20
	for _, c := range []struct {
		name  string
		pos   int64
		waits bool
	}{
		{"far short of what was read last", 1 << 20, true},
		{"a little short of it", 99 << 20, false},
		{"a little past it", 101 << 20, false},
		{"far past it", 110 << 20, true},
	} {
		p := newPuller(f)
		p.nudge() // or it would wait here until asked
		stall := time.NewTimer(time.Hour)
		if held := p.hold(t.Context(), stall, c.pos); held != c.waits {
			t.Errorf("%s: waits %v", c.name, held)
		}
		stall.Stop()
		p.cancel()
	}
	f.readers = nil
}
