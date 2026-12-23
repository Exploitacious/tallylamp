package img

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var (
	red   = color.NRGBA{200, 20, 20, 255}
	white = color.NRGBA{255, 255, 255, 255}
)

// card draws a w by h picture of bg with a box of fg in the middle half.
func card(w, h int, bg, fg color.NRGBA) *image.NRGBA {
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := bg
			if x >= w/4 && x < 3*w/4 && y >= h/4 && y < 3*h/4 {
				c = fg
			}
			m.SetNRGBA(x, y, c)
		}
	}
	return m
}

func pngOf(t testing.TB, m image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func jpegOf(t testing.TB, m image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, m, nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func decoded(t *testing.T, data []byte) (image.Image, string) {
	t.Helper()
	m, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return m, format
}

func TestLogosAreTrimmedAndMeasured(t *testing.T) {
	out, ext, meta, err := render(pngOf(t, card(400, 200, color.NRGBA{}, white)), Logo, 160)
	if err != nil {
		t.Fatal(err)
	}
	m, _ := decoded(t, out)
	if ext != "png" || m.Bounds().Dx() != 160 || m.Bounds().Dy() != 80 || meta.Width != 200 || meta.Height != 100 {
		t.Errorf("trimmed: %s %v %+v", ext, m.Bounds(), meta)
	}
	if meta.Light < 0.99 || meta.Clear {
		t.Errorf("a solid white mark: %+v", meta)
	}
	// Part transparent: a dark mark with a hole.
	mark := card(100, 100, color.NRGBA{0, 0, 0, 255}, color.NRGBA{})
	_, _, meta, err = render(pngOf(t, mark), Logo, 96)
	if err != nil || !meta.Clear || meta.Light > 0.01 {
		t.Errorf("dark with a hole: %+v %v", meta, err)
	}
	// On its own flat background: the box is trimmed and the plate is that color.
	_, _, meta, err = render(pngOf(t, card(400, 200, white, red)), Logo, 160)
	if err != nil || meta.Width != 200 || meta.Tone != "#ffffff" || meta.Clear {
		t.Errorf("boxed: %+v %v", meta, err)
	}
	// Nothing but margin stays as it is.
	_, _, meta, err = render(pngOf(t, card(40, 40, white, white)), Logo, 96)
	if err != nil || meta.Width != 40 {
		t.Errorf("blank: %+v %v", meta, err)
	}
}

func TestPhotographs(t *testing.T) {
	out, ext, meta, err := render(jpegOf(t, card(600, 900, red, red)), Poster, 240)
	if err != nil {
		t.Fatal(err)
	}
	m, format := decoded(t, out)
	if ext != "jpg" || format != "jpeg" || m.Bounds().Dx() != 240 || m.Bounds().Dy() != 360 {
		t.Errorf("%s %s %v", ext, format, m.Bounds())
	}
	if !strings.HasPrefix(meta.Tone, "#c") || meta.Width != 600 {
		t.Errorf("%+v", meta)
	}
	// Never enlarged.
	out, _, _, err = render(jpegOf(t, card(100, 150, red, white)), Poster, 500)
	if err != nil {
		t.Fatal(err)
	}
	if m, _ := decoded(t, out); m.Bounds().Dx() != 100 {
		t.Errorf("enlarged to %v", m.Bounds())
	}
	// Transparency survives.
	_, ext, _, err = render(pngOf(t, card(100, 100, color.NRGBA{}, red)), Still, 96)
	if err != nil || ext != "png" {
		t.Errorf("transparent still: %s %v", ext, err)
	}
}

func TestFormats(t *testing.T) {
	webp, err := base64.StdEncoding.DecodeString("UklGRhoAAABXRUJQVlA4TA0AAAAvAAAAEAcQERGIiP4HAA==")
	if err != nil {
		t.Fatal(err)
	}
	var animated bytes.Buffer
	frame := func(c color.Color) *image.Paletted {
		return image.NewPaletted(image.Rect(0, 0, 8, 8), color.Palette{c})
	}
	if err := gif.EncodeAll(&animated, &gif.GIF{Image: []*image.Paletted{frame(red), frame(white)}, Delay: []int{1, 1}}); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"webp": webp, "gif": animated.Bytes()} {
		if _, _, meta, err := render(data, Backdrop, 96); err != nil || name == "gif" && !strings.HasPrefix(meta.Tone, "#c") {
			t.Errorf("%s: %+v %v", name, meta, err)
		}
	}

	// A header that claims a picture far larger than the file.
	bomb := pngOf(t, card(2, 2, red, red))
	binary.BigEndian.PutUint32(bomb[16:], 100_000)
	binary.BigEndian.PutUint32(bomb[20:], 100_000)
	binary.BigEndian.PutUint32(bomb[29:], crc32.ChecksumIEEE(bomb[12:29]))

	for name, data := range map[string][]byte{
		"svg":    []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>x</script></svg>`),
		"xml":    []byte(`<?xml version="1.0"?><svg/>`),
		"page":   []byte("<html>"),
		"empty":  nil,
		"broken": []byte("\x89PNG\r\n\x1a\nnonsense"),
		"cut":    pngOf(t, card(50, 50, red, white))[:60],
		"bomb":   bomb,
	} {
		if _, _, _, err := render(data, Poster, 96); err == nil {
			t.Errorf("%s rendered", name)
		}
	}
}

type origin struct {
	*httptest.Server
	mu   sync.Mutex
	hits map[string]int
}

func newOrigin(t *testing.T, h http.HandlerFunc) *origin {
	o := &origin{hits: map[string]int{}}
	o.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		o.mu.Lock()
		o.hits[r.URL.Path]++
		o.mu.Unlock()
		h(w, r)
	}))
	t.Cleanup(o.Close)
	return o
}

func (o *origin) count(path string) int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.hits[path]
}

func open(t *testing.T, cfg Config) *Service {
	t.Helper()
	s, err := Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func get(s *Service, id string, width int) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/base/img/"+id+"/"+strconv.Itoa(width), nil))
	return w
}

func TestFetchedOnceAndRemembered(t *testing.T) {
	poster := jpegOf(t, card(600, 900, red, white))
	release := make(chan struct{})
	var once sync.Once
	o := newOrigin(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/p.jpg" {
			http.NotFound(w, r)
			return
		}
		<-release
		_, _ = w.Write(poster)
	})
	t.Cleanup(func() { once.Do(func() { close(release) }) })
	dir := t.TempDir()
	s := open(t, Config{Dir: dir, Engine: o.URL})
	id := s.Register(Poster, o.URL+"/p.jpg")
	if !validID(id) || s.Register(Poster, "/p.jpg") != id || s.Register(Logo, "/p.jpg") == id {
		t.Fatalf("id %q", id)
	}
	if len(s.Meta([]string{id})) != 0 {
		t.Error("meta before any fetch")
	}

	var wg sync.WaitGroup
	var bad atomic.Int32
	for _, width := range []int{96, 240, 240, 360, 240, 96} {
		wg.Go(func() {
			if w := get(s, id, width); w.Code != 200 || w.Header().Get("Content-Type") != "image/jpeg" ||
				!strings.Contains(w.Header().Get("Cache-Control"), "immutable") {
				bad.Add(1)
			}
		})
	}
	time.Sleep(50 * time.Millisecond)
	once.Do(func() { close(release) })
	wg.Wait()
	get(s, id, 500)
	if bad.Load() != 0 || o.count("/p.jpg") != 1 {
		t.Fatalf("%d bad answers, %d fetches", bad.Load(), o.count("/p.jpg"))
	}
	meta := s.Meta([]string{id, "nope"})
	if len(meta) != 1 || meta[id].Width != 600 || meta[id].Tone == "" {
		t.Fatalf("meta: %+v", meta)
	}

	gone := s.Register(Poster, o.URL+"/missing.jpg")
	for range 3 {
		if w := get(s, gone, 240); w.Code != 204 || !strings.HasPrefix(w.Header().Get("Cache-Control"), "private, max-age=21") { // six hours
			t.Fatalf("missing: %d, %q", w.Code, w.Header().Get("Cache-Control"))
		}
	}
	get(s, gone, 96)
	if o.count("/missing.jpg") != 1 {
		t.Errorf("a missing picture was asked for %d times", o.count("/missing.jpg"))
	}

	// After a restart, what is on disk is served before anything is registered.
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(filepath.Join(dir, "meta.log"), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(`abc {"w":`) // a write cut off by a crash
	_ = f.Close()
	again := open(t, Config{Dir: dir, Engine: o.URL})
	for _, width := range []int{240, 780} { // one cached, one made from the cached source
		if w := get(again, id, width); w.Code != 200 {
			t.Errorf("after restart, width %d: %d", width, w.Code)
		}
	}
	if again.Meta([]string{id})[id].Width != 600 || o.count("/p.jpg") != 1 {
		t.Error("meta or source was lost")
	}
}

func TestRefusals(t *testing.T) {
	picture := pngOf(t, card(10, 10, red, white))
	var inside atomic.Int32
	private := newOrigin(t, func(w http.ResponseWriter, _ *http.Request) {
		inside.Add(1)
		_, _ = w.Write(picture)
	})
	_, port, err := net.SplitHostPort(private.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	engine := newOrigin(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/away":
			http.Redirect(w, r, private.URL+"/secret", http.StatusFound)
		case "/big":
			_, _ = w.Write(append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, maxBytes)...))
		case "/loop":
			http.Redirect(w, r, "/loop", http.StatusFound)
		case "/svg":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write([]byte("<svg/>"))
		default:
			_, _ = w.Write(picture)
		}
	})
	s := open(t, Config{Dir: t.TempDir(), Engine: engine.URL})
	for _, ref := range []string{
		private.URL + "/a.png",
		"http://localhost:" + port + "/a.png", // a name that resolves inward
		engine.URL + "/away",
		engine.URL + "/big",
		engine.URL + "/loop",
		engine.URL + "/svg",
	} {
		id := s.Register(Logo, ref)
		if w := get(s, id, 96); w.Code != 204 {
			t.Errorf("%s: %d", ref, w.Code)
		}
	}
	if inside.Load() != 0 {
		t.Fatalf("a private address was reached %d times", inside.Load())
	}
	if w := get(s, s.Register(Logo, engine.URL+"/ok.png"), 96); w.Code != 200 {
		t.Fatalf("the engine's own art: %d", w.Code)
	}

	for _, ref := range []string{"", "file:///etc/passwd", "data:image/png;base64,AA", "ftp://h/x", "http://u:p@h/x", "relative.png", "//host/x", "http://[::1", "javascript:x"} {
		if id := s.Register(Logo, ref); id != "" {
			t.Errorf("%q registered", ref)
		}
	}
	for _, path := range []string{"/img/../../etc/passwd/96", "/img/zz/96", "/img/0123456789abcdef01234567/97", "/img/x"} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.URL.Path = path
		s.ServeHTTP(w, r)
		if w.Code != 404 {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/img/x/96", nil))
	if w.Code != 405 {
		t.Errorf("post: %d", w.Code)
	}
}

// A picture whose end is missing has a readable head. It must not be kept as the original, or
// the house reads the same broken file for ever, also when the provider has mended it.
func TestABrokenPictureIsFetchedAgain(t *testing.T) {
	good := jpegOf(t, card(300, 450, color.NRGBA{40, 60, 80, 255}, color.NRGBA{200, 90, 30, 255}))
	var mended atomic.Bool
	o := newOrigin(t, func(w http.ResponseWriter, _ *http.Request) {
		if mended.Load() {
			_, _ = w.Write(good)
			return
		}
		_, _ = w.Write(good[:len(good)/2])
	})
	s := open(t, Config{Dir: t.TempDir(), Engine: o.URL})
	id := s.Register(Poster, o.URL+"/film.jpg")
	if r := get(s, id, Widths[0]); r.Code != http.StatusNoContent {
		t.Fatalf("half a picture was answered with %d", r.Code)
	}
	mended.Store(true)
	s.mu.Lock()
	clear(s.missing) // the hours until it is tried again have passed
	s.mu.Unlock()
	if r := get(s, id, Widths[0]); r.Code != http.StatusOK || o.count("/film.jpg") != 2 {
		t.Fatalf("after it was mended: %d, fetched %d times", r.Code, o.count("/film.jpg"))
	}
}

func TestTheDiskBudgetIsKept(t *testing.T) {
	o := newOrigin(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(jpegOf(t, card(300, 450, red, white)))
	})
	dir := t.TempDir()
	const budget = 40 << 10
	// A stranger's file in the directory is neither counted nor touched.
	stray := filepath.Join(dir, "x", "a.b")
	if err := os.MkdirAll(filepath.Dir(stray), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stray, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := open(t, Config{Dir: dir, Engine: o.URL, Budget: budget})
	var last string
	for i := range 30 {
		last = s.Register(Poster, o.URL+"/"+strconv.Itoa(i))
		if w := get(s, last, 240); w.Code != 200 {
			t.Fatal(w.Code)
		}
	}
	var onDisk int64
	files := 0
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() && info.Name() != "meta.log" && path != stray {
			onDisk += info.Size()
			files++
		}
		return err
	})
	if err != nil || onDisk > budget || files == 0 {
		t.Fatalf("%d files, %d bytes, %v", files, onDisk, err)
	}
	if _, err := os.Stat(stray); err != nil {
		t.Error("a stranger's file was removed")
	}
	if _, _, ok := s.cache.read(last + "-240"); !ok {
		t.Error("the newest picture was evicted")
	}
}

func TestNobodyWaitingIsNotFetched(t *testing.T) {
	o := newOrigin(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(pngOf(t, card(4, 4, red, red))) })
	s := open(t, Config{Dir: t.TempDir(), Engine: o.URL, Fetches: 1})
	id := s.Register(Logo, o.URL+"/l.png")
	s.fetches <- struct{}{} // the only slot is taken
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/img/"+id+"/96", nil).WithContext(ctx))
	}()
	time.Sleep(50 * time.Millisecond)
	cancel()
	<-done
	<-s.fetches
	// The abandoned job must end, not start itself over and over.
	deadline := time.Now().Add(2 * time.Second)
	for s.variants.running()+s.sources.running() != 0 {
		if time.Now().After(deadline) {
			t.Fatal("a job nobody wants is still running")
		}
		time.Sleep(time.Millisecond)
	}
	if n := o.count("/l.png"); n != 0 {
		t.Errorf("fetched %d times for nobody", n)
	}
	if w := get(s, id, 160); w.Code != 200 {
		t.Fatal(w.Code)
	}
}

// Two widths share a fetch; the first asker leaving must not fail the second.
func TestOneLeavingDoesNotCostTheOther(t *testing.T) {
	o := newOrigin(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(pngOf(t, card(4, 4, red, red))) })
	s := open(t, Config{Dir: t.TempDir(), Engine: o.URL, Fetches: 1})
	id := s.Register(Logo, o.URL+"/l.png")
	s.fetches <- struct{}{}
	ctx, cancel := context.WithCancel(context.Background())
	first := make(chan struct{})
	go func() {
		defer close(first)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/img/"+id+"/96", nil).WithContext(ctx))
	}()
	time.Sleep(50 * time.Millisecond)
	second := make(chan int)
	go func() { second <- get(s, id, 160).Code }()
	time.Sleep(50 * time.Millisecond)
	cancel()
	<-first
	<-s.fetches
	select {
	case code := <-second:
		if code != 200 || o.count("/l.png") != 1 {
			t.Errorf("code %d, %d fetches", code, o.count("/l.png"))
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the second asker never got an answer")
	}
}

func BenchmarkPoster(b *testing.B) {
	data := jpegOf(b, card(1000, 1500, red, white))
	for b.Loop() {
		if _, _, _, err := render(data, Poster, 240); err != nil {
			b.Fatal(err)
		}
	}
}

func (f *flight[T]) running() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}
