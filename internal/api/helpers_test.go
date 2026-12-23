package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Exploitacious/tallylamp/internal/auth"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
)

var ctx = context.Background()

// Canaries that must never appear in a response or a log (AGENTS.md T3).
const (
	enginePass = "canary-engine-password"
	engineKey  = "canary-admin-key"
	engineURL  = "http://canary-engine.invalid:9999"
	housePass  = "canary-house-password"
)

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// catalog holds one item a child may see and one they may not.
type catalog struct{}

var items = map[string]Item{
	"c:us:toons":  {Card: Card{Key: "c:us:toons", Kind: "channel", Title: "Toons"}, Sources: []model.SourceID{"live:1"}},
	"c:us:latest": {Card: Card{Key: "c:us:latest", Kind: "channel", Title: "Late Night"}, Sources: []model.SourceID{"live:2"}},
}

func (catalog) Status() Catalog { return Catalog{State: "ready", Channels: len(items)} }
func (catalog) Item(key, sees string) (Item, bool) {
	it, ok := items[key]
	if sees != "" && key != "c:us:toons" {
		return Item{}, false
	}
	return it, ok
}

type world struct {
	t     *testing.T
	s     *Server
	st    *store.Store
	au    *auth.Service
	log   *lockedBuffer
	seen  *lockedBuffer // every response: headers and body
	sam   store.Profile
	mila  store.Profile
	parts Parts
}

type option func(*Config, *auth.Options)

func webFS() fs.FS {
	return fstest.MapFS{
		"index.html":        {Data: []byte("<!doctype html><html><head><title>t</title></head><body></body></html>")},
		"assets/app-1a2.js": {Data: []byte(strings.Repeat("console.log('lamp');\n", 200))},
		"sw.js":             {Data: []byte("self.onfetch=null")},
	}
}

// newWorld returns a server; unless fresh, the house is set up with an adult
// (PIN 1234) and a child.
func newWorld(t *testing.T, fresh bool, opts ...option) *world {
	t.Helper()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "lamp.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	w := &world{t: t, st: st, log: &lockedBuffer{}, seen: &lockedBuffer{}}
	c := Config{
		Store: st, Version: "test", Web: webFS(), Parts: Parts{Catalog: catalog{}},
		Log: slog.New(slog.NewTextHandler(w.log, &slog.HandlerOptions{Level: slog.LevelDebug})),
	}
	ao := auth.Options{Params: &auth.Params{Time: 1, Memory: 64, Threads: 1}}
	for _, o := range opts {
		o(&c, &ao)
	}
	w.au = auth.New(st, ao)
	c.Auth = w.au
	if w.s, err = New(c); err != nil {
		t.Fatal(err)
	}
	if fresh {
		return w
	}
	w.sam, err = w.au.Setup(ctx, housePass, "Sam", store.Source{URL: engineURL, Username: "viewer", Password: enginePass, AdminURL: engineURL, AdminKey: engineKey})
	if err != nil {
		t.Fatal(err)
	}
	pin := "1234"
	if w.sam, err = w.au.SaveProfile(ctx, w.sam.ID, auth.ProfileEdit{Name: "Sam", Kind: store.Adult, PIN: &pin}); err != nil {
		t.Fatal(err)
	}
	if w.mila, err = w.au.SaveProfile(ctx, "", auth.ProfileEdit{Name: "Mila", Kind: store.Kid}); err != nil {
		t.Fatal(err)
	}
	return w
}

// screen signs a new browser in with a profile ("" for none).
func (w *world) screen(profile string) (token string, d store.Device) {
	w.t.Helper()
	token, d, err := w.au.NewSession(ctx, "Test screen", "desktop", store.TrustShared, profile)
	if err != nil {
		w.t.Fatal(err)
	}
	return token, d
}

func (w *world) request(method, path, token string, body any) *http.Request {
	w.t.Helper()
	var r io.Reader
	switch v := body.(type) {
	case nil:
	case string:
		r = strings.NewReader(v)
	default:
		b, err := json.Marshal(v)
		if err != nil {
			w.t.Fatal(err)
		}
		r = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, r)
	req.RemoteAddr = "192.168.1.20:5000"
	req.Host = "tallylamp.local"
	if method != http.MethodGet && method != http.MethodHead {
		req.Header.Set("Origin", "http://tallylamp.local")
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: token})
	}
	return req
}

func (w *world) send(req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	// The event stream never ends by itself.
	c, cancel := context.WithTimeout(req.Context(), 500*time.Millisecond)
	defer cancel()
	if strings.HasSuffix(req.URL.Path, "/api/stream") {
		c2, cancel2 := context.WithTimeout(req.Context(), 30*time.Millisecond)
		defer cancel2()
		c = c2
	}
	w.s.ServeHTTP(rec, req.WithContext(c))
	rec.Result().Header.Write(w.seen)
	w.seen.Write(rec.Body.Bytes())
	return rec
}

func (w *world) do(method, path, token string, body any) *httptest.ResponseRecorder {
	w.t.Helper()
	return w.send(w.request(method, path, token, body))
}

func errorCode(rec *httptest.ResponseRecorder) string {
	var e Error
	if json.Unmarshal(rec.Body.Bytes(), &e) != nil {
		return ""
	}
	return e.Error.Code
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("%v in %s", err, rec.Body)
	}
	return v
}

func want(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status || errorCode(rec) != code {
		t.Fatalf("got %d %q, want %d %q (%s)", rec.Code, errorCode(rec), status, code, rec.Body)
	}
}

func (w *world) noSecrets(extra ...string) {
	w.t.Helper()
	for _, secret := range append([]string{enginePass, engineKey, "canary-engine.invalid", housePass}, extra...) {
		if strings.Contains(w.seen.String(), secret) {
			w.t.Errorf("a response carries %q", secret)
		}
		if strings.Contains(w.log.String(), secret) {
			w.t.Errorf("the log carries %q", secret)
		}
	}
}

func mustURL(s string) *url.URL {
	u, err := url.Parse(s)
	if err != nil {
		panic(err)
	}
	return u
}
