package film

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

func answer(p *Playback, method, name string, header ...string) *httptest.ResponseRecorder {
	q := httptest.NewRequest(method, "/m/token/"+name, nil)
	for i := 0; i+1 < len(header); i += 2 {
		q.Header.Set(header[i], header[i+1])
	}
	w := httptest.NewRecorder()
	p.ServeHTTP(w, q)
	return w
}

// Every line of a main playlist is one of the kinds players know, whatever the
// provider put in the names of its tracks.
func TestMainPlaylist(t *testing.T) {
	r, _ := openFilm(t, "open.mkv", "mkv")
	p, err := r.Play(Decision{Mode: AsHLS, Caps: everything.Caps})
	if err != nil {
		t.Fatal(err)
	}
	p.sound[0].name = clean("Evil\",URI=\"http://x/\"\n#EXT-X-ENDLIST\r\u2028\x00")
	p.sound[1].name, p.sound[1].lang = p.sound[0].name, `fr",X="1`
	line := regexp.MustCompile(`^(#EXTM3U|#EXT-X-VERSION:7|#EXT-X-INDEPENDENT-SEGMENTS|#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="sound",NAME="[^"]*"(,LANGUAGE="[A-Za-z0-9-]+")?,DEFAULT=(YES|NO),AUTOSELECT=YES,CHANNELS="6",URI="a\d+\.m3u8"|#EXT-X-STREAM-INF:BANDWIDTH=\d+,AVERAGE-BANDWIDTH=\d+,CODECS="avc1\.[0-9A-F]{6},mp4a\.40\.2",RESOLUTION=192x108,FRAME-RATE=25\.000,VIDEO-RANGE=SDR,AUDIO="sound",CLOSED-CAPTIONS=NONE|v\.m3u8)$`)
	b := string(get(t, p, "index.m3u8"))
	names := map[string]bool{}
	for _, l := range strings.Split(strings.TrimSuffix(b, "\n"), "\n") {
		if !line.MatchString(l) {
			t.Errorf("a strange line: %q", l)
		}
		if m := regexp.MustCompile(`NAME="([^"]*)"`).FindStringSubmatch(l); m != nil {
			if names[m[1]] {
				t.Errorf("two tracks are called %q", m[1])
			}
			names[m[1]] = true
		}
	}

	only, err := r.Play(r.Decide(Ask{Caps: everything.Caps, Quality: "audio"}))
	if err != nil {
		t.Fatal(err)
	}
	if b := string(get(t, only, "index.m3u8")); strings.Contains(b, "avc1") || !strings.HasSuffix(b, "AUDIO=\"sound\"\na2.m3u8\n") {
		t.Errorf("sound only: %s", b)
	}
	if w := answer(only, http.MethodGet, "v-0.m4s"); w.Code != http.StatusNotFound {
		t.Errorf("sound only has a picture: %d", w.Code)
	}
}

func TestServeRefuses(t *testing.T) {
	r, _ := openFilm(t, "plain.mkv", "mkv")
	p := play(t, r, everything)
	for name, want := range map[string]int{
		"v-999.m4s": 404, "v--1.m4s": 404, "a1.m3u8": 404, "a2.m3u8": 404, "t9.m3u8": 404, "v-0.vtt": 404, "t3.mp4": 404,
		"v-99999999999999999999.m4s": 404, "..": 404, "passwd": 404, "index.m3u": 404, "index.m3u8": 200, "v.mp4": 200,
	} {
		w := httptest.NewRecorder()
		p.Serve(w, httptest.NewRequest(http.MethodGet, "/", nil), name)
		if w.Code != want {
			t.Errorf("%s: %d, want %d", name, w.Code, want)
		}
	}
	if w := answer(p, http.MethodPost, "v.mp4"); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: %d", w.Code)
	}
	if w := answer(p, http.MethodHead, "v-0.m4s"); w.Code != 200 || w.Body.Len() != 0 || w.Header().Get("Content-Type") != "video/mp4" {
		t.Errorf("HEAD: %d %d %v", w.Code, w.Body.Len(), w.Header())
	}
	r.Close()
	if w := answer(p, http.MethodGet, "v.mp4"); w.Code != http.StatusGone {
		t.Errorf("after the end: %d", w.Code)
	}
}

// An MP4 is served as it is, by ranges, while it is still coming in.
func TestFileWhileItArrives(t *testing.T) {
	p := &provider{path: film(t, "tail.mp4"), latency: 20 * time.Millisecond, rate: 1 << 20}
	s := newStore(t, Options{Upstream: p})
	b, err := s.Play(t.Context(), src, "mp4", 0, everything, (&line{}).claim)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if b.Mode() != AsFile || b.Path() != "as is" || b.Entry() != "file" {
		t.Fatalf("%s %s %s", b.Mode(), b.Path(), b.Entry())
	}
	want, err := os.ReadFile(p.path)
	if err != nil {
		t.Fatal(err)
	}
	n := len(want)
	for _, c := range []struct {
		ask      string
		from, to int
	}{{"bytes=0-99", 0, 100}, {"bytes=-1000", n - 1000, n}, {fmt.Sprintf("bytes=%d-%d", n/2, n/2+70000), n / 2, n/2 + 70001}, {"bytes=100-", 100, n}} {
		w := answer(b, http.MethodGet, "file", "Range", c.ask)
		if w.Code != http.StatusPartialContent || !bytes.Equal(w.Body.Bytes(), want[c.from:c.to]) || w.Header().Get("Content-Type") != "video/mp4" {
			t.Errorf("%s: %d, %d bytes", c.ask, w.Code, w.Body.Len())
		}
	}
}

// When the line goes to someone else, what is here plays, and what is not
// answers in time with the reason.
func TestSegmentsWithoutTheLine(t *testing.T) {
	p := &provider{path: film(t, "heavy.mkv"), rate: 30 << 20}
	s := newStore(t, Options{Upstream: p, Wait: 400 * time.Millisecond})
	l := &line{}
	b, err := s.Play(t.Context(), src, "mkv", 0, Ask{Caps: everything.Caps, Quality: "original"}, l.claim)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	until(t, "the list is whole", func() bool { _, _, ended := segments(t, b, "v.m3u8"); return ended })
	until(t, "enough is here to start again", func() bool { return s.Ahead(src, 0) > playableFor.Seconds()+5 })
	l.take(&model.Busy{Holder: model.LineUse{Title: "News"}})
	until(t, "the line is given back", func() bool { return l.live.Load() == 0 })
	get(t, b, "v-1.m4s")
	_, segs, _ := segments(t, b, "v.m3u8")
	name := segs[len(segs)-4].name
	if s.Status(src).Complete {
		t.Skip("too fast a machine: all of it is here")
	}
	began := time.Now()
	w := answer(b, http.MethodGet, name)
	if w.Code != http.StatusServiceUnavailable || w.Header().Get("X-Waiting-For") != "line" || w.Header().Get("Retry-After") == "" {
		t.Errorf("%s: %d %v", name, w.Code, w.Header())
	}
	if d := time.Since(began); d > 3*time.Second {
		t.Errorf("it took %v to say so", d)
	}
	b.Close()

	// Opened again without the line: the start is here, the end is not.
	again, err := s.OpenAt(t.Context(), src, "mkv", 0, l.claim)
	if err != nil {
		t.Fatalf("what is here should play: %v", err)
	}
	again.Close()
	var busy *model.Busy
	if _, err := s.OpenAt(t.Context(), src, "mkv", 110*time.Second, l.claim); !errors.As(err, &busy) {
		t.Errorf("from where nothing is: %v", err)
	}
}

// The loopback gives a film to whoever has its token, and to nobody after.
func TestLoopback(t *testing.T) {
	r, _ := openFilm(t, "tail.mp4", "mp4")
	url, _, done, err := r.f.s.loop.open(r)
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^http://127\.0\.0\.1:\d+/[A-Z2-7]{26}$`).MatchString(url) {
		t.Errorf("an address like %s", url)
	}
	fetch := func(u string) int {
		q, err := http.NewRequest(http.MethodGet, u, nil)
		if err != nil {
			t.Fatal(err)
		}
		q.Header.Set("Range", "bytes=10-19")
		w, err := http.DefaultClient.Do(q)
		if err != nil {
			t.Fatal(err)
		}
		defer w.Body.Close()
		if b, _ := io.ReadAll(w.Body); w.StatusCode == http.StatusPartialContent && len(b) != 10 {
			t.Errorf("%d bytes", len(b))
		}
		return w.StatusCode
	}
	if c := fetch(url); c != http.StatusPartialContent {
		t.Errorf("with the token: %d", c)
	}
	if c := fetch(url[:len(url)-1]); c != http.StatusNotFound {
		t.Errorf("with half a token: %d", c)
	}
	done()
	if c := fetch(url); c != http.StatusNotFound {
		t.Errorf("after it was done: %d", c)
	}
}

func TestCredits(t *testing.T) {
	for _, c := range []struct {
		name string
		at   float64
		want float64
	}{
		{"End Credits", 5400, 5400}, {"Credits", 5400, 5400}, {"closing titles", 5400, 5400}, {"Outro", 5400, 5400}, {"Ending", 5400, 5400},
		{"Opening Credits", 30, 0}, {"Credits", 30, 0}, {"Chapter 12", 5400, 0}, {"The Accredited Man", 5400, 0},
	} {
		p := &Playback{m: &media{info: model.FilmInfo{Seconds: 6000, Chapters: []model.Chapter{{Name: "Start"}, {Start: c.at, Name: c.name}}}}}
		if got := p.Credits(); got != c.want {
			t.Errorf("%s at %.0f: %.0f", c.name, c.at, got)
		}
	}
}

// Closing a film ends whatever still waits for its bytes, at once.
func TestCloseEndsWaiting(t *testing.T) {
	for _, name := range []string{"heavy.mp4", "heavy.mkv"} {
		p := &provider{path: film(t, name), rate: 4 << 20}
		s := newStore(t, Options{Upstream: p})
		l := &line{}
		b, err := s.Play(t.Context(), src, name[6:], 0, Ask{Caps: everything.Caps, Quality: "original"}, l.claim)
		if err != nil {
			t.Fatal(err)
		}
		until(t, "the list is whole", func() bool {
			if b.Mode() == AsFile {
				return true
			}
			_, _, ended := segments(t, b, "v.m3u8")
			return ended
		})
		l.take(&model.Busy{})
		done := make(chan struct{})
		go func() {
			defer close(done)
			if b.Mode() == AsFile {
				answer(b, http.MethodGet, "file", "Range", "bytes=50000000-50000100")
			} else {
				answer(b, http.MethodGet, "v-20.m4s")
			}
		}()
		until(t, "it waits", func() bool { return s.Status(src).Waiting == "line" })
		b.Close()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatalf("%s: a request outlived the film", name)
		}
	}
}
