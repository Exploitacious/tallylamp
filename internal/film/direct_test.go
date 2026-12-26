package film

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/media/mkv"
	"github.com/Exploitacious/tallylamp/internal/media/mp4"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// tvBox is what an app on a TV says it does: it opens the file itself.
var tvBox = Ask{Caps: Caps{MKV: true, HEVC: true, HEVC10: true, AC3: true, EAC3: true, DTS: true, TrueHD: true, Pictures: true, HDR: true,
	Channels: 8, MaxHeight: 2160, Codecs: []string{"mpeg2", "vc1", "vp9", "mpeg4"}}}

// ranged asks a playback for a part of the file, as a player does.
func ranged(t testing.TB, p *Playback, rng string) *httptest.ResponseRecorder {
	t.Helper()
	q := httptest.NewRequest(http.MethodGet, "/m/x/file", nil)
	q.Header.Set("Range", rng)
	w := httptest.NewRecorder()
	p.Serve(w, q, "file")
	return w
}

// A player that opens the file finds every track in it, so the session names them all, in the
// file's order, by the numbers the file gives them and with the file's marks. A browser is named
// what it can be given, as before.
func TestTheFileNamesItsTracksForAPlayerThatOpensIt(t *testing.T) {
	r, _ := openFilm(t, "disc.mkv", "mkv")
	p := play(t, r, tvBox)
	if p.Mode() != AsFile || p.Entry() != "file" || p.Path() != "as is" {
		t.Fatalf("%s %s: %s", p.Mode(), p.Path(), p.Say())
	}
	f, err := os.Open(film(t, "disc.mkv"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	head, err := mkv.ReadHeader(mkv.From(f))
	if err != nil {
		t.Fatal(err)
	}
	var numbers []int
	for _, x := range head.Tracks[1:] { // after the picture
		numbers = append(numbers, int(x.Number))
	}
	want := []model.Track{
		{Kind: "audio", Codec: "dts", Lang: "en", Default: true, Channels: 6},
		{Kind: "audio", Codec: "ac3", Lang: "de", Channels: 6},
		{Kind: "audio", Codec: "ac3", Lang: "en", Channels: 6, Role: "commentary"},
		{Kind: "audio", Codec: "truehd", Lang: "fr", Channels: 6},
		{Kind: "text", Codec: "srt", Lang: "en"},
		{Kind: "text", Codec: "srt", Lang: "en", Role: "hearing"},
		{Kind: "image", Codec: "pgs", Lang: "de", Forced: true},
	}
	got := append(p.Audio(), p.Text()...)
	if len(got) != len(want) || len(numbers) != len(want) {
		t.Fatalf("%+v of %v", got, numbers)
	}
	for i := range want {
		want[i].ID = numbers[i]
		if got[i] != want[i] {
			t.Errorf("track %d:\n got %+v\nwant %+v", i, got[i], want[i])
		}
	}
	info := p.Info()
	if len(info.Chapters) != 2 || info.Chapters[1].Name != "End Credits" || p.Credits() != 20 {
		t.Errorf("chapters %+v, credits %v", info.Chapters, p.Credits())
	}
	if q := info.Quality; q.FPS != 25 || q.Range != model.RangeSDR || q.Width != 192 || q.Height != 108 {
		t.Errorf("quality %+v", q)
	}
	whole, err := os.ReadFile(film(t, "disc.mkv"))
	if err != nil {
		t.Fatal(err)
	}
	w := ranged(t, p, "bytes=1000-4999")
	if w.Code != http.StatusPartialContent || w.Header().Get("Content-Type") != "video/x-matroska" || !bytes.Equal(w.Body.Bytes(), whole[1000:5000]) {
		t.Errorf("%d %s, %d bytes", w.Code, w.Header().Get("Content-Type"), w.Body.Len())
	}

	// The same file for a browser: repackaged, with the sound it can be given and no marks it did
	// not get before.
	web := play(t, r, Ask{Caps: Caps{MSE: true, MaxHeight: 1080}})
	if web.Mode() != AsHLS {
		t.Fatalf("a browser gets %s", web.Mode())
	}
	for _, x := range append(web.Audio(), web.Text()...) {
		if x.Role != "" || x.Kind == "image" {
			t.Errorf("a browser is named %+v", x)
		}
	}
}

// MP4, AVI and transport streams go as they are too, each named by its own numbers: the track ID,
// the stream number, the PID.
func TestOtherFilesByTheirOwnNumbers(t *testing.T) {
	for _, c := range []struct {
		name, ext, typ string
		want           []model.Track
	}{
		{"disc.mp4", "mp4", "video/mp4", []model.Track{
			{ID: 2, Kind: "audio", Codec: "ac3", Lang: "en", Default: true, Channels: 6}, // the channels it says for itself
			{ID: 3, Kind: "audio", Codec: "aac", Lang: "de", Channels: 6},
			{ID: 4, Kind: "text", Codec: "tx3g", Lang: "es", Default: true},
		}},
		{"old.avi", "avi", "video/x-msvideo", []model.Track{{ID: 1, Kind: "audio", Codec: "mp3", Channels: 1}}},
		{"disc.ts", "ts", "video/mp2t", []model.Track{
			{ID: 0x101, Kind: "audio", Codec: "ac3", Lang: "en", Channels: 6},
			{ID: 0x102, Kind: "audio", Codec: "mp2", Lang: "de", Channels: 2},
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r, _ := openFilm(t, c.name, c.ext)
			p := play(t, r, tvBox)
			if p.Mode() != AsFile {
				t.Fatalf("%s: %s", p.Path(), p.Say())
			}
			got := append(p.Audio(), p.Text()...)
			for i := range got {
				got[i].Name = "" // what the writer called its handlers
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("tracks:\n got %+v\nwant %+v", got, c.want)
			}
			whole, err := os.ReadFile(film(t, c.name))
			if err != nil {
				t.Fatal(err)
			}
			w := ranged(t, p, "bytes=-2000")
			if w.Code != http.StatusPartialContent || w.Header().Get("Content-Type") != c.typ || !bytes.Equal(w.Body.Bytes(), whole[len(whole)-2000:]) {
				t.Errorf("%d %s, %d bytes", w.Code, w.Header().Get("Content-Type"), w.Body.Len())
			}
		})
	}
}

// A screen without Dolby Vision gets profile 7 the repackaged way, without the box that says it is
// Dolby Vision, so that it shows the HDR10 picture underneath. A browser is told what it was told.
func TestDolbyVisionComesOffForAScreenWithoutIt(t *testing.T) {
	r, _ := openFilm(t, "bright.mkv", "mkv")
	// ffmpeg writes no Dolby Vision: the file is said to have it, as its header would.
	record := make([]byte, 24)
	record[0], record[2], record[3] = 1, 7<<1, 6<<3
	r.m.first(mp4.Video).out.Light.Dolby = record

	with := tvBox
	with.Caps.DV = true
	if p := play(t, r, with); p.Mode() != AsFile {
		t.Errorf("with Dolby Vision: %s", p.Say())
	}
	for _, c := range []struct {
		name  string
		ask   Ask
		boxed bool
	}{
		{"a player without it", tvBox, false},
		{"a browser without it", Ask{Caps: Caps{MSE: true, HEVC: true, HEVC10: true, HDR: true, MaxHeight: 2160}}, true},
	} {
		p := play(t, r, c.ask)
		if p.Mode() != AsHLS || p.d.Convert {
			t.Fatalf("%s: %s, %s", c.name, p.Path(), p.Say())
		}
		init := get(t, p, "v.mp4")
		if got := bytes.Contains(init, []byte("dvcC")); got != c.boxed {
			t.Errorf("%s: the box is there: %v", c.name, got)
		}
		if !bytes.Contains(init, []byte("mdcv")) || !bytes.Contains(init, []byte("hvcC")) {
			t.Errorf("%s: the picture underneath lost its description", c.name)
		}
	}
}

// What the player costs the provider when it starts: the head of the file, the index at its far
// end, and the film from where it is watched. The head comes along also when the film is taken up
// later on, since the player reads it first, and the index is all here before the film is handed out.
func TestTheStartOfAPlayerThatOpensTheFile(t *testing.T) {
	path := film(t, "heavy.mkv")
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	head, err := mkv.ReadHeader(mkv.From(f))
	if err != nil {
		t.Fatal(err)
	}
	cues := head.CuesAt()
	if cues < 40<<20 {
		t.Fatalf("the index is at %d", cues)
	}
	for _, c := range []struct {
		name string
		rate int
		at   time.Duration
	}{
		{"from the start", 8 << 20, 0},
		{"from a slow provider", 500_000, 0},
		{"taken up later on", 8 << 20, 80 * time.Second},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := &provider{path: path, latency: 300 * time.Millisecond, rate: c.rate}
			s := newStore(t, Options{Upstream: p})
			l := &line{}
			pb, err := s.Play(t.Context(), src, "mkv", c.at, tvBox, l.claim)
			if err != nil {
				t.Fatal(err)
			}
			defer pb.Close()
			if pb.Mode() != AsFile {
				t.Fatalf("%s: %s", pb.Path(), pb.Say())
			}
			if _, done, _ := pb.m.index.list(); !done {
				t.Error("handed out before the index was here")
			}
			pb.r.f.mu.Lock()
			here := pb.r.f.have.reach(0)
			pb.r.f.mu.Unlock()
			if least := min(int64(c.rate)*int64(headTime/time.Millisecond)/1000, headPart) / 2; here < least {
				t.Errorf("%d bytes of the head", here)
			}
			// The player: the header, the index, a moment at the first cluster (ExoPlayer goes back there
			// before it seeks), then the film from where it is watched.
			from := pb.r.m.byteAt(c.at)
			for _, rng := range [][2]int64{{0, head.FirstCluster}, {cues, cues + 512}, {head.FirstCluster, head.FirstCluster + 32<<10}, {from, from + 256<<10}} {
				var b [512]byte
				if _, err := pb.r.ReadAtContext(t.Context(), b[:], rng[0]); err != nil {
					t.Fatal(err)
				}
				if _, err := pb.r.ReadAtContext(t.Context(), b[:], rng[1]-int64(len(b))); err != nil {
					t.Fatal(err)
				}
			}
			opens, over := p.seen()
			if over != 0 || len(opens) < 2 || opens[0] != 0 || opens[1] != cues {
				t.Fatalf("asked from %v, the index at %d; %d overlaps", opens, cues, over)
			}
			// After the index only what is not here yet is asked for, and the index not again. That is
			// one request, or two when the fill has begun behind the head before the film says where it
			// is watched: a matter of microseconds.
			if len(opens) > 4 || slices.ContainsFunc(opens[2:], func(o int64) bool { return o >= cues || o < min(here, from) }) {
				t.Errorf("asked from %v", opens)
			}
		})
	}
}

// A read for a part that has not come, because somebody else has the line, is held and answered
// when it has: never an error while a player still waits for it.
func TestAReadIsHeldWhileTheLineIsElsewhere(t *testing.T) {
	const size = 12 << 20
	path := bigFile(t, size)
	whole, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	p := &provider{path: path, rate: 4 << 20}
	s := newStore(t, Options{Upstream: p, Wait: 200 * time.Millisecond})
	l := &line{}
	r := rawReader(t, s, l)
	r.m = &media{info: model.FilmInfo{Container: "mkv", Bytes: size, Duration: time.Hour}}
	pb := &Playback{r: r, m: r.m, d: Decision{Mode: AsFile, Caps: tvBox.Caps}}
	server := httptest.NewServer(pb)
	defer server.Close()

	at(t, r, 0)
	l.take(&model.Busy{})
	until(t, "the line is given back", func() bool { return l.live.Load() == 0 })
	back := time.AfterFunc(1500*time.Millisecond, func() { l.take(nil); s.LineFree() }) // many times Options.Wait
	defer back.Stop()

	q, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+"/file", nil)
	if err != nil {
		t.Fatal(err)
	}
	from := int64(size - 4096)
	q.Header.Set("Range", "bytes="+strconv.FormatInt(from, 10)+"-")
	began := time.Now()
	res, err := http.DefaultClient.Do(q)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != http.StatusPartialContent || !bytes.Equal(b, whole[from:]) {
		t.Errorf("%d, %d bytes, %v", res.StatusCode, len(b), err)
	}
	if time.Since(began) < time.Second {
		t.Error("the line never was elsewhere")
	}
	if _, over := p.seen(); over != 0 {
		t.Errorf("%d times two connections", over)
	}
	if filePatience < 2*50*time.Second {
		t.Errorf("a player waits 50 s for its bytes, and a read is given up after %v", filePatience)
	}
}
