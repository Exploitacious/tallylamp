package film

import (
	"context"
	"encoding/binary"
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
			// Two places of 30 s of 600 s, the index and a little beyond each.
			if n := p.served.Load(); n > is.Size()*2/5 {
				t.Errorf("%d of %d bytes were fetched for two places", n, is.Size())
			}
			for _, a := range l.asked {
				if a != model.PriPerson && a != model.PriFetch {
					t.Error("an odd priority", a)
				}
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
