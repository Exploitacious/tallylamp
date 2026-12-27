package listings

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/guide"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
)

func zipped(s string) []byte {
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	_, _ = w.Write([]byte(s))
	_ = w.Close()
	return b.Bytes()
}

// host is somebody's web server with a guide on it.
type host struct {
	*httptest.Server
	mu    sync.Mutex
	body  []byte
	etag  string
	code  int
	asked []http.Header
	pass  string
}

func newHost(t *testing.T, body []byte) *host {
	h := &host{body: body, etag: `"one"`, code: 200}
	h.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.asked = append(h.asked, r.Header.Clone())
		_, h.pass, _ = r.BasicAuth()
		w.Header().Set("ETag", h.etag)
		switch {
		case h.code != 200:
			w.WriteHeader(h.code)
		case r.Header.Get("If-None-Match") == h.etag:
			w.WriteHeader(http.StatusNotModified)
		default:
			_, _ = w.Write(h.body)
		}
	}))
	t.Cleanup(h.Close)
	return h
}

func (h *host) set(fn func()) { h.mu.Lock(); defer h.mu.Unlock(); fn() }

func (h *host) questions() int { h.mu.Lock(); defer h.mu.Unlock(); return len(h.asked) }

type world struct {
	*Service
	t   *testing.T
	st  *store.Store
	at  time.Time
	set *Set
	cat Catalog
}

func newWorld(t *testing.T) *world {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "x.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	w := &world{t: t, st: st, at: time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)}
	w.cat.Channels = []Channel{{Key: "c:us:harbor", Name: "Harbor", Type: model.Linear, Country: "US"}}
	w.Service, err = New(Config{Store: st, Log: slog.New(slog.DiscardHandler), Dir: filepath.Join(t.TempDir(), "guides"), Catalog: func() Catalog { return w.cat },
		Ready: func(s *Set) { w.set = s }, Now: func() time.Time { return w.at }}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

// settle runs whatever is due.
func (w *world) settle() time.Duration {
	w.t.Helper()
	for range 20 {
		wait, err := w.step(context.Background())
		if err != nil {
			w.t.Fatal(err)
		}
		if wait > 0 {
			return wait
		}
	}
	w.t.Fatal("there is always something to do")
	return 0
}

func (w *world) one() State {
	w.t.Helper()
	all, err := w.Guides(context.Background())
	if err != nil || len(all) != 1 {
		w.t.Fatalf("guides: %+v, %v", all, err)
	}
	return all[0]
}

// harbor is a guide with one channel and one title, every evening until the new year.
func harbor(title string) string {
	doc := xmltv(entry{"harbor.us", "Harbor HD", []show{{"18:00", "19:00", title, ""}}})
	i := strings.Index(doc, "<programme")
	head, one := doc[:i], strings.TrimSuffix(doc[i:], "</tv>")
	for d := 23; d <= 31; d++ {
		head += strings.ReplaceAll(one, "20261223", fmt.Sprintf("202612%d", d))
	}
	return head + "</tv>"
}

func TestFetchingIsPolite(t *testing.T) {
	ctx := context.Background()
	h := newHost(t, zipped(harbor("Tide")))
	w := newWorld(t)
	if err := w.Add(ctx, "", "", strings.Replace(h.URL, "http://", "http://me:secret@", 1)+"/guide.xml.gz"); err != nil {
		t.Fatal(err)
	}
	wait := w.settle()
	if g := w.one(); g.Channels != 1 || g.Problem != "" || g.Host != "127.0.0.1" || !g.Home || g.Busy || g.Reach == 0 {
		t.Fatalf("after the first reading: %+v", g)
	}
	if w.set.Guide.Stats().Programs != 7 || h.pass != "secret" {
		t.Errorf("programs %+v, password %q", w.set.Guide.Stats(), h.pass)
	}
	if wait < 18*time.Hour || wait > 27*time.Hour {
		t.Errorf("asks again in %v", wait)
	}
	first := w.set
	for i := 0; h.questions() < 2 && i < 5; i++ {
		w.at = w.at.Add(w.settle())
	}
	if n := h.questions(); n != 2 || w.set != first {
		t.Errorf("%d questions, matched again: %v", n, w.set != first)
	}
	h.set(func() { h.body, h.etag = []byte(harbor("Storm")), `"two"` }) // and not packed this time
	w.at = w.at.Add(30 * time.Hour)
	w.settle()
	if p := w.set.Guide.Schedule(w.one().ID+"/harbor.us", 0, 1<<40); len(p) == 0 || p[0].Title != "Storm" {
		t.Errorf("after a new file: %+v", p)
	}
	// It is down for a while: what is here stays, and it is not hammered.
	h.set(func() { h.code = 503 })
	w.at = w.at.Add(30 * time.Hour)
	n := h.questions()
	for range 6 {
		w.at = w.at.Add(w.settle())
	}
	if g := w.one(); g.Problem == "" || g.Channels != 1 || h.questions()-n > 7 || strings.Contains(g.Problem, "127.0.0.1") {
		t.Errorf("while its server is down: %+v after %d questions", g, h.questions()-n)
	}
}

func TestWhatIsNoGuideIsNotUsed(t *testing.T) {
	ctx := context.Background()
	for name, body := range map[string][]byte{"page": []byte("<html>gone</html>"), "archive": []byte("PK\x03\x04............"), "cut": zipped(harbor("Tide"))[:80], "nothing": nil} {
		h := newHost(t, body)
		w := newWorld(t)
		if err := w.Add(ctx, "", "Mine", h.URL); err != nil {
			t.Fatal(err)
		}
		w.settle()
		if g := w.one(); g.Problem == "" || g.Channels != 0 || g.Busy {
			t.Errorf("%s: %+v", name, g)
		}
		if n := h.questions(); n != 1 {
			t.Errorf("%s: asked %d times", name, n)
		}
	}
}

// An address inside the house is fetched only when an adult typed exactly that one.
func TestPrivateAddresses(t *testing.T) {
	ctx := context.Background()
	h := newHost(t, zipped(harbor("Tide")))
	u, err := url.Parse(h.URL)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "g.xml.gz")
	if _, err := fetch(ctx, u, false, "x", "", "", path); err == nil || !strings.Contains(say(err), "on your network") {
		t.Errorf("a stranger's name that leads here: %v", err)
	}
	other := httptest.NewServer(http.RedirectHandler(h.URL, http.StatusFound))
	defer other.Close()
	o, err := url.Parse(other.URL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fetch(ctx, o, true, "x", "", "", path); err == nil {
		t.Error("followed from one address in the house to another")
	}
	if h.questions() != 0 {
		t.Error("something was asked for")
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("something was kept")
	}
	w := newWorld(t)
	for _, bad := range []string{"", "ftp://x/y", "file:///etc/passwd", "guide.xml", "http://"} {
		var no *Refusal
		if err := w.Add(ctx, "", "", bad); !errors.As(err, &no) {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

func TestChoosingAGuideChannel(t *testing.T) {
	ctx := context.Background()
	h := newHost(t, zipped(xmltv(entry{"harbor.us", "Harbor HD", []show{{"18:00", "19:00", "Tide", ""}}}, entry{"port.us", "Port", []show{{"18:00", "19:00", "Cranes", ""}}})))
	w := newWorld(t)
	if err := w.Add(ctx, "", "Mine", h.URL); err != nil {
		t.Fatal(err)
	}
	w.settle()
	id := w.one().ID
	c := &w.cat.Channels[0]
	if o := w.Options(c, ""); len(o) != 1 || !o[0].Likely || o[0].Name != "Harbor HD" {
		t.Errorf("offered: %+v", o)
	}
	if o := w.Options(c, "por"); len(o) != 1 || o[0].ID != "port.us" {
		t.Errorf("looked for: %+v", o)
	}
	if err := w.Choose(ctx, c.Key, Choice{id, "port.us"}, store.Snap{}); err != nil {
		t.Fatal(err)
	}
	w.settle()
	if m := w.set.Matches[c.Key]; m.ID != "port.us" || m.Why != ByChoice {
		t.Errorf("chosen: %+v", m)
	}
	if err := w.Choose(ctx, c.Key, Choice{}, store.Snap{}); err != nil {
		t.Fatal(err)
	}
	w.settle()
	if m, ok := w.set.Matches[c.Key]; ok {
		t.Errorf("none: %+v", m)
	}
	if err := w.Forget(ctx, c.Key); err != nil {
		t.Fatal(err)
	}
	w.settle()
	if m := w.set.Matches[c.Key]; m.ID != "harbor.us" || m.Why != ByName {
		t.Errorf("by itself again: %+v", m)
	}
	if err := w.Choose(ctx, c.Key, Choice{id, "made.up"}, store.Snap{}); err == nil {
		t.Error("a channel that is in no guide was accepted")
	}
	off := false
	if err := w.Edit(ctx, id, nil, &off); err != nil {
		t.Fatal(err)
	}
	w.settle()
	if len(w.set.Matches) != 0 {
		t.Errorf("a guide that is off: %+v", w.set.Matches)
	}
}

// A build waits for the channels to settle, because they move all day.
func TestChannelsMoving(t *testing.T) {
	ctx := context.Background()
	h := newHost(t, zipped(harbor("Tide")))
	w := newWorld(t)
	if err := w.Add(ctx, "", "Mine", h.URL); err != nil {
		t.Fatal(err)
	}
	w.settle()
	first := w.set
	w.cat.Channels = append(w.cat.Channels, Channel{Key: "c:us:new", Name: "New", Country: "US"})
	wait := w.settle()
	if w.set != first || wait > calm {
		t.Errorf("matched at once, or not for %v", wait)
	}
	w.at = w.at.Add(calm)
	if w.settle(); w.set == first {
		t.Error("not matched after a while")
	}
	// The provider's own guide arrives: now there is something to compare with.
	g, err := guide.Parse(ctx, strings.NewReader(harbor("Tide")))
	if err != nil {
		t.Fatal(err)
	}
	w.cat.Own = g
	w.at = w.at.Add(calm)
	before := w.set
	if w.settle(); w.set == before {
		t.Error("not compared with the provider's guide")
	}
}
