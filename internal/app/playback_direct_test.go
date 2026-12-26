package app

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/cmd/fakepanel/panel"
	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/media/mkv"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// onTheTV is what the app on the television says it can do.
func onTheTV(r *api.PlayRequest) {
	r.Caps = api.Caps{MKV: true, HEVC: true, HEVC10: true, AC3: true, EAC3: true, DTS: true, TrueHD: true, Pictures: true, HDR: true,
		Channels: 8, MaxHeight: 2160, Codecs: []string{"mpeg2", "vc1", "vp9", "mpeg4"}}
}

// asked notes from which byte on each film is asked of the provider.
type asked struct {
	mu   sync.Mutex
	from []int64
}

func (a *asked) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/movie/") {
			rng := strings.TrimSuffix(strings.TrimPrefix(r.Header.Get("Range"), "bytes="), "-")
			from, _ := strconv.ParseInt(rng, 10, 64) // no range: from the start
			a.mu.Lock()
			a.from = append(a.from, from)
			a.mu.Unlock()
		}
		next.ServeHTTP(w, r)
	})
}

func (a *asked) all() []int64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.from)
}

// jump asks for the file from one byte on, takes n bytes (all that is left when n is 0) and hangs
// up, as ExoPlayer does when it is sent elsewhere in the file. Its read timeout is 50 s.
func (s *screen) jump(url string, from, n int64) []byte {
	s.h.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Second)
	defer cancel()
	q, err := http.NewRequestWithContext(ctx, http.MethodGet, s.h.web.URL+url, nil)
	if err != nil {
		s.h.t.Fatal(err)
	}
	q.Header.Set("Range", "bytes="+strconv.FormatInt(from, 10)+"-")
	res, err := s.client.Do(q)
	if err != nil {
		s.h.t.Fatalf("from %d: %v", from, err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusPartialContent {
		s.h.t.Fatalf("from %d: %s\n%s", from, res.Status, s.h.tail())
	}
	var in io.Reader = res.Body
	if n > 0 {
		in = io.LimitReader(res.Body, n)
	}
	b, err := io.ReadAll(in)
	if err != nil || n > 0 && int64(len(b)) != n {
		s.h.t.Fatalf("from %d: %d bytes, %v", from, len(b), err)
	}
	return b
}

// piece is a part of a file, read as if it stood where it does.
type piece struct {
	at int64
	b  []byte
}

func (p piece) ReadAt(q []byte, off int64) (int, error) {
	return bytes.NewReader(p.b).ReadAt(q, off-p.at)
}

// The app on the television gets a movie as its file and reads it as ExoPlayer does: the head, the
// index at the far end, back again, and a new request at every jump, while the file is still
// coming in. The provider never has two connections from us, and is asked for the index once. When
// all of it is here, the provider is not asked at all.
func TestAMovieAsItsFileOnTheTV(t *testing.T) {
	t.Parallel()
	seen := &asked{}
	h := newHouse(t, func(s *setting) {
		s.wrap = seen.wrap
		s.panel.Timing = panel.FastTiming()
		s.panel.Timing.MovieFirstByte, s.panel.Timing.MovieRate = 200*time.Millisecond, 2_000_000
	})
	sam := h.signIn("Sofa", h.sam)
	movie := h.cat.films(t, 1, "mkv")[0]

	p := sam.play(movie.Key, onTheTV)
	s := p.Session
	if s.Mode != "file" || !strings.HasSuffix(s.URL, "/file") || s.Path != "as is" {
		t.Fatalf("%s %s %s", s.Mode, s.URL, s.Path)
	}
	src := s.Source

	top := sam.jump(s.URL, 0, 64<<10)
	head, err := mkv.ReadHeader(mkv.From(bytes.NewReader(top)))
	if err != nil {
		t.Fatal(err)
	}
	cues := head.CuesAt()
	if cues <= head.FirstCluster {
		t.Fatalf("the index is at %d", cues)
	}
	index := sam.jump(s.URL, cues, 0)
	if err := head.ReadCues(mkv.From(piece{cues, index})); err != nil || len(head.Cues) < 10 || head.Tracks[0].Kind != mkv.Video {
		t.Fatalf("%d entries in the index, %v", len(head.Cues), err)
	}
	var keys []int64 // where the picture can be entered; other tracks have entries of their own
	for _, c := range head.Cues {
		if x := head.Tracks[0]; x.Kind == mkv.Video && c.Track == x.Number {
			keys = append(keys, c.Cluster)
		}
	}
	later, sooner := keys[len(keys)*2/3], keys[len(keys)/3]
	parts := []piece{{0, top}, {cues, index}}
	for _, at := range []int64{head.FirstCluster, later, sooner, later} {
		parts = append(parts, piece{at, sam.jump(s.URL, at, 32<<10)})
	}
	if st := h.p.FilmStatus(src); st.Complete {
		t.Error("it was all here before the player had jumped about: nothing was proved about a film coming in")
	}

	// Every track is named, by the number the file gives it.
	var sound, text []int
	for _, x := range head.Tracks {
		switch x.Kind {
		case mkv.Audio:
			sound = append(sound, int(x.Number))
		case mkv.Text:
			text = append(text, int(x.Number))
		}
	}
	var named, subtitled []int
	for _, x := range s.Audio {
		named = append(named, x.ID)
	}
	for _, x := range s.Text {
		subtitled = append(subtitled, x.ID)
	}
	if !slices.Equal(named, sound) || !slices.Equal(subtitled, text) || s.Quality.FPS == 0 || s.Quality.Height == 0 {
		t.Errorf("sound %v of %v, subtitles %v of %v, %+v", named, sound, subtitled, text, s.Quality)
	}

	h.until(60*time.Second, "all of it", func() bool { return h.p.FilmStatus(src).Complete })
	whole := sam.jump(s.URL, 0, 0)
	for _, x := range parts {
		if !bytes.Equal(x.b, whole[x.at:x.at+int64(len(x.b))]) {
			t.Errorf("what came from %d is not what the file has there", x.at)
		}
	}
	from := seen.all()
	t.Logf("the provider was asked from %v; the index is at %d", from, cues)
	indexed := 0
	for _, at := range from {
		if at >= cues {
			indexed++
		}
	}
	// The head, the index, on from the head, and each of two new places once, with what was left
	// between them filled in afterwards.
	if indexed != 1 || len(from) > 7 {
		t.Errorf("the provider was asked from %v; the index is at %d", from, cues)
	}
	h.noTwo()
	sam.stop(s.ID)

	// All here: the same again, and the provider hears nothing of it.
	again := sam.play(movie.Key, onTheTV).Session
	if again.Mode != "file" {
		t.Fatalf("%s %s", again.Mode, again.Path)
	}
	for _, at := range []int64{0, cues, later, sooner} {
		n := min(4096, int64(len(whole))-at) // the index is at the very end
		if b := sam.jump(again.URL, at, n); !bytes.Equal(b, whole[at:at+n]) {
			t.Errorf("from %d", at)
		}
	}
	if now := seen.all(); len(now) != len(from) {
		t.Errorf("a movie that is all here was asked for: %v", now[len(from):])
	}
	sam.stop(again.ID)
	h.until(10*time.Second, "the provider to be let go", func() bool { return len(h.panel.Active()) == 0 })
	h.noTwo()
}

// A recording is no one file: it plays on the television as it does elsewhere, from its playlist,
// and its pieces are served by byte ranges.
func TestARecordingOnTheTV(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	sam := h.signIn("Sofa", h.sam)
	exact(sam)
	ch := h.cat.plain(t, 1, func(c model.Channel) bool { return c.Catchup == 0 })[0] // an archive would take its time to fill the beginning
	var rec api.Recording
	sam.do(http.MethodPost, "/api/recordings", api.RecordRequest{Channel: ch.Key, Stop: time.Now().Add(20 * time.Second).Unix(), Title: "The Lamp"}, &rec, http.StatusOK)
	h.until(90*time.Second, "the recording to be over", func() bool {
		var all []api.Recording
		sam.do(http.MethodGet, "/api/recordings", nil, &all, http.StatusOK)
		return len(all) == 1 && (all[0].State == "done" || all[0].State == "partial")
	})

	p := sam.play(rec.Card.Key, onTheTV)
	if p.Session.Kind != "recording" || p.Session.Mode != "hls" {
		t.Fatalf("%s as %s", p.Session.Kind, p.Session.Mode)
	}
	v := sam.open(p)
	first, err := v.first(context.Background())
	if err != nil || len(first) < 188 {
		t.Fatalf("%d bytes, %v\n%s", len(first), err, h.tail())
	}
	part, _, err := sam.get(context.Background(), v.base+v.names[0], "bytes=188-375")
	if err != nil || len(part) != 188 {
		t.Errorf("a range of a piece: %d bytes, %v", len(part), err)
	}
	h.noTwo()
}
