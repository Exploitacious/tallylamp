package upstream

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/netguard"
)

var film = []byte(strings.Repeat("0123456789", 100))

// ranged answers a Range request the way a good server does.
func ranged(w http.ResponseWriter, r *http.Request) {
	var from int
	_, _ = fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-", &from)
	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", from, len(film)-1, len(film)))
	w.Header().Set("Content-Length", strconv.Itoa(len(film)-from))
	w.WriteHeader(http.StatusPartialContent)
	_, _ = w.Write(film[from:])
}

func readAll(t *testing.T, r io.ReadCloser) ([]byte, error) {
	t.Helper()
	defer r.Close()
	return io.ReadAll(r)
}

func TestFilmKeepsItsSessionAndSendsNoSecrets(t *testing.T) {
	var minted atomic.Int32
	var expired atomic.Bool
	p := newPanel(t, func(w http.ResponseWriter, r *http.Request) {
		session := r.URL.Query().Get("session_id")
		if session == "" {
			// Dispatcharr: the first request is sent to a URL naming a session.
			http.Redirect(w, r, r.URL.Path+"?session_id=s"+strconv.Itoa(int(minted.Add(1))), http.StatusMovedPermanently)
			return
		}
		if expired.Load() && session == "s1" {
			http.Error(w, "gone", http.StatusNotFound)
			return
		}
		ranged(w, r)
	})
	c := newClient(t, p.URL)
	open := func(from int64) {
		t.Helper()
		r, err := c.OpenFilm(context.Background(), "movie:7", "mkv", from)
		if err != nil {
			t.Fatal(err)
		}
		got, err := readAll(t, r.Body)
		if err != nil || r.Start != from || r.Total != 1000 || r.Type != "video/mp4" || !bytes.Equal(got, film[from:]) {
			t.Fatalf("from %d: start %d total %d len %d err %v", from, r.Start, r.Total, len(got), err)
		}
	}
	open(0)
	open(500)
	open(120)
	if minted.Load() != 1 {
		t.Fatalf("sessions minted = %d, want 1", minted.Load())
	}
	expired.Store(true)
	open(300)
	if minted.Load() != 2 {
		t.Fatalf("an expired session must be replaced, minted = %d", minted.Load())
	}
	reqs := p.requests()
	for i, q := range reqs {
		if q.auth != "" || q.referer != "" || q.rng == "" || q.agent != DefaultUserAgent {
			t.Errorf("request %d: %+v", i, q)
		}
	}
	if reqs[0].path != "/movie/"+testUser+"/"+testPass+"/7.mkv" {
		t.Errorf("path = %q", reqs[0].path)
	}
	// An episode lives under /series.
	r, err := c.OpenFilm(context.Background(), "episode:9", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	last := p.requests()[len(p.requests())-1]
	if last.path != "/series/"+testUser+"/"+testPass+"/9.mp4" {
		t.Errorf("episode path = %q", last.path)
	}
}

// Where a provider sends us is its own choice, and never something in the house: not another
// device, and not another port of the same one. The engine may send us to itself, as above.
func TestARedirectNeverLeadsIntoTheHouse(t *testing.T) {
	device := newPanel(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "[]") })
	p := newPanel(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, device.URL+"/cgi-bin/reboot?confirm=1", http.StatusFound)
	})
	c := newClient(t, p.URL)
	ctx := context.Background()
	for name, call := range map[string]func() error{
		"a list":    func() error { return c.LiveStreams(ctx, func(model.RawLive) error { return nil }) },
		"the guide": func() error { _, err := c.Guide(ctx); return err },
		"a channel": func() error { _, err := c.OpenLive(ctx, "live:1"); return err },
		"a movie":   func() error { _, err := c.OpenFilm(ctx, "movie:1", "mp4", 0); return err },
		"an episode": func() error {
			_, err := c.OpenFilm(ctx, "episode:1", "mkv", 10)
			return err
		},
	} {
		if err := call(); !errors.Is(err, model.ErrUnavailable) || !errors.Is(err, netguard.ErrPrivate) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if n := len(device.requests()); n != 0 {
		t.Errorf("a device in the house was asked %d times", n)
	}
	if n := len(p.requests()); n != 5 {
		t.Errorf("the provider was asked %d times", n)
	}
}

func TestWhoMaySendUsWhere(t *testing.T) {
	const nas, provider = "http://192.168.1.10:9191/movie/a/b/7.mkv", "http://8.8.8.8/movie/a/b/7.mkv"
	for _, c := range []struct {
		engine string
		hops   []string
		ok     bool
	}{
		{nas, []string{nas, nas + "?session_id=a"}, true},
		{nas, []string{nas, provider, "https://1.1.1.1:8443/7.mkv"}, true}, // a stream profile that redirects
		{nas, []string{nas, provider, "http://192.168.1.10:9191/api/core/settings/"}, false},
		{provider, []string{provider, "http://1.1.1.1:2095/7.mkv?token=a"}, true},
		{provider, []string{provider, "http://1.1.1.1/7.mkv", provider + "?token=a"}, true},
		{provider, []string{provider, "ftp://1.1.1.1/7.mkv"}, false},
	} {
		u, err := url.Parse(c.engine)
		if err != nil {
			t.Fatal(err)
		}
		check := checkRedirect(netguard.Typed(u, nil))
		var via []*http.Request
		for _, hop := range c.hops {
			req := httptest.NewRequest(http.MethodGet, hop, nil)
			if len(via) > 0 {
				err = errors.Join(err, check(req, via))
			}
			via = append(via, req)
		}
		if (err == nil) != c.ok {
			t.Errorf("%v: %v", c.hops, err)
		}
	}
}

func TestARedirectCannotAddAuthorization(t *testing.T) {
	p := newPanel(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/elsewhere" {
			ranged(w, r)
			return
		}
		w.Header().Set("Location", "http://someone:secret@"+r.Host+"/elsewhere")
		w.WriteHeader(http.StatusFound)
	})
	r, err := newClient(t, p.URL).OpenFilm(context.Background(), "movie:1", "mp4", 0)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	for _, q := range p.requests() {
		if q.auth != "" || q.referer != "" {
			t.Errorf("%+v", q)
		}
	}
}

func TestBusyOnASessionURLIsNotRetried(t *testing.T) {
	var busy atomic.Bool
	p := newPanel(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("session_id") == "" {
			http.Redirect(w, r, r.URL.Path+"?session_id=a", http.StatusMovedPermanently)
			return
		}
		if busy.Load() {
			http.Error(w, "No available stream", http.StatusServiceUnavailable)
			return
		}
		ranged(w, r)
	})
	c := newClient(t, p.URL)
	r, err := c.OpenFilm(context.Background(), "movie:1", "mp4", 0)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	busy.Store(true)
	before := len(p.requests())
	if _, err := c.OpenFilm(context.Background(), "movie:1", "mp4", 10); !errors.Is(err, model.ErrLineBusy) {
		t.Fatalf("err = %v", err)
	}
	if n := len(p.requests()) - before; n != 1 {
		t.Fatalf("a busy line was asked %d times", n)
	}
}

// A file that is named goes by its provider's number in the address, each with a session of its own, and no
// message says the number.
func TestANamedFileHasItsOwnAddress(t *testing.T) {
	var minted atomic.Int32
	p := newPanel(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("session_id") == "" {
			q := r.URL.Query()
			q.Set("session_id", strconv.Itoa(int(minted.Add(1))))
			http.Redirect(w, r, r.URL.Path+"?"+q.Encode(), http.StatusMovedPermanently)
			return
		}
		if r.URL.Query().Get("stream_id") == "81234567" {
			http.Error(w, "gone", http.StatusNotFound)
			return
		}
		ranged(w, r)
	})
	c := newClient(t, p.URL)
	open := func(stream int) error {
		r, err := c.OpenFile(context.Background(), "movie:7", "mkv", 0, stream)
		if err == nil {
			_, err = readAll(t, r.Body)
		}
		return err
	}
	for _, stream := range []int{41, 42, 41, 0} {
		if err := open(stream); err != nil {
			t.Fatal(err)
		}
	}
	var asked []string
	for _, r := range p.requests() {
		q, err := url.ParseQuery(r.query)
		if err != nil {
			t.Fatal(err)
		}
		asked = append(asked, q.Get("stream_id")+"/"+q.Get("session_id"))
	}
	if want := []string{"41/", "41/1", "42/", "42/2", "41/1", "/", "/3"}; !slices.Equal(asked, want) {
		t.Errorf("asked for %v, want %v", asked, want)
	}
	if err := open(81234567); err == nil || strings.Contains(err.Error(), "81234567") || strings.Contains(err.Error(), "stream_id") {
		t.Errorf("the error says %v", err)
	}
}

func TestFilmRangeIsVerified(t *testing.T) {
	answer := func(status int, contentRange string, body []byte, length int) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "video/x-matroska")
			if contentRange != "" {
				w.Header().Set("Content-Range", contentRange)
			}
			if length >= 0 {
				w.Header().Set("Content-Length", strconv.Itoa(length))
			}
			w.WriteHeader(status)
			_, _ = w.Write(body)
			w.(http.Flusher).Flush()
		}
	}
	open := func(h http.HandlerFunc, from int64) (*model.Range, error) {
		return newClient(t, newPanel(t, h).URL).OpenFilm(context.Background(), "movie:1", "mkv", from)
	}

	for name, h := range map[string]http.HandlerFunc{
		"wrong start":     answer(206, "bytes 0-999/1000", film, 1000),
		"no range header": answer(206, "", film, 1000),
		"nonsense":        answer(206, "bytes a-b/c", film, 1000),
		"length mismatch": answer(206, "bytes 100-999/1000", film[100:200], 100),
		"end past total":  answer(206, "bytes 100-1000/1000", film[100:], 900),
		"a page": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<p>"))
		},
		"not satisfiable": answer(416, "bytes */1000", nil, 0),
	} {
		if r, err := open(h, 100); err == nil {
			r.Body.Close()
			t.Errorf("%s: accepted", name)
		}
	}

	// A server that ignores the range says so through Start.
	r, err := open(answer(200, "", film, 1000), 100)
	if err != nil || r.Start != 0 || r.Total != 1000 {
		t.Fatalf("ignored range: %+v %v", r, err)
	}
	if got, err := readAll(t, r.Body); err != nil || !bytes.Equal(got, film) {
		t.Fatalf("ignored range body: %d %v", len(got), err)
	}

	// A shorter part than "to the end" is fine and ends where it said.
	r, err = open(answer(206, "bytes 100-199/1000", film[100:200], 100), 100)
	if err != nil || r.Total != 1000 {
		t.Fatalf("short part: %+v %v", r, err)
	}
	if got, err := readAll(t, r.Body); err != nil || len(got) != 100 {
		t.Fatalf("short part body: %d %v", len(got), err)
	}

	// A chunked answer that stops short of its promise is an error, not an end.
	r, err = open(answer(206, "bytes 100-999/1000", film[100:200], -1), 100)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := readAll(t, r.Body); !errors.Is(err, io.ErrUnexpectedEOF) || !errors.Is(err, model.ErrUnavailable) {
		t.Fatalf("cut body: %v", err)
	}
}

func TestOnlyDigitsAndShortExtensionsReachAURL(t *testing.T) {
	p := newPanel(t, ranged)
	c := newClient(t, p.URL)
	ctx := context.Background()
	for _, id := range []model.SourceID{"movie:1/../2", "movie:-1", "movie:", "movie", "live:1", "series:1", "movie:1?x"} {
		if _, err := c.OpenFilm(ctx, id, "mp4", 0); err == nil {
			t.Errorf("film %q accepted", id)
		}
	}
	for _, ext := range []string{"../x", "mp4?a=1", "toolongext", "m p"} {
		if _, err := c.OpenFilm(ctx, "movie:1", ext, 0); err == nil {
			t.Errorf("ext %q accepted", ext)
		}
	}
	if _, err := c.OpenLive(ctx, "movie:1"); err == nil {
		t.Error("live took a film")
	}
	if n := len(p.requests()); n != 0 {
		t.Errorf("%d requests were sent", n)
	}
}

func TestLiveDeadlines(t *testing.T) {
	stall := func(write int) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "video/mp2t")
			w.WriteHeader(200)
			_, _ = w.Write(make([]byte, write))
			w.(http.Flusher).Flush()
			hang(r)
		}
	}
	for name, tc := range map[string]struct {
		h    http.HandlerFunc
		why  string
		read int
	}{
		"silent after data":   {stall(188), "went quiet", 188},
		"headers then silent": {stall(0), "no answer in time", 0},
		"no headers":          {func(_ http.ResponseWriter, r *http.Request) { hang(r) }, "no answer in time", 0},
		"empty body":          {func(w http.ResponseWriter, _ *http.Request) { w.Header().Set("Content-Type", "video/mp2t") }, "before any data", 0},
	} {
		c := newClient(t, newPanel(t, tc.h).URL)
		started := time.Now()
		body, err := c.OpenLive(context.Background(), "live:1")
		var got []byte
		if err == nil {
			got, err = readAll(t, body)
		}
		if !errors.Is(err, model.ErrUnavailable) || !strings.Contains(err.Error(), tc.why) || len(got) != tc.read {
			t.Errorf("%s: %d bytes, %v", name, len(got), err)
		}
		if d := time.Since(started); d > 3*time.Second {
			t.Errorf("%s took %v", name, d)
		}
	}
}

func TestASlowReaderIsNotASilentStream(t *testing.T) {
	p := newPanel(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "video/mp2t")
		_, _ = w.Write(make([]byte, 4096))
	})
	body, err := newClient(t, p.URL).OpenLive(context.Background(), "live:1")
	if err != nil {
		t.Fatal(err)
	}
	defer body.Close()
	buf := make([]byte, 1024)
	for range 3 {
		if _, err := io.ReadFull(body, buf); err != nil {
			t.Fatal(err)
		}
		time.Sleep(300 * time.Millisecond) // longer than Idle
	}
}

func TestCloseAndCancelHangUp(t *testing.T) {
	gone := make(chan struct{}, 2)
	p := newPanel(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "video/mp2t")
		_, _ = w.Write(make([]byte, 188))
		w.(http.Flusher).Flush()
		hang(r)
		gone <- struct{}{}
	})
	c := newClient(t, p.URL)
	wait := func(what string) {
		select {
		case <-gone:
		case <-time.After(2 * time.Second):
			t.Fatalf("%s: the server still sees the request", what)
		}
	}

	body, err := c.OpenLive(context.Background(), "live:1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(body, make([]byte, 188)); err != nil {
		t.Fatal(err)
	}
	body.Close()
	body.Close()
	wait("close")

	ctx, cancel := context.WithCancel(context.Background())
	body, err = c.OpenLive(ctx, "live:1")
	if err != nil {
		t.Fatal(err)
	}
	defer body.Close()
	time.AfterFunc(50*time.Millisecond, cancel)
	if _, err := io.ReadAll(body); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
	wait("cancel")
}

func TestStatusesMeanSomething(t *testing.T) {
	for status, want := range map[int]error{
		503: model.ErrLineBusy, 429: model.ErrLineBusy, 404: model.ErrGone,
		403: model.ErrDenied, 401: model.ErrDenied, 500: model.ErrUnavailable, 502: model.ErrUnavailable,
	} {
		p := newPanel(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) })
		c := newClient(t, p.URL)
		ctx := context.Background()
		_, liveErr := c.OpenLive(ctx, "live:1")
		_, filmErr := c.OpenFilm(ctx, "movie:1", "mp4", 0)
		for _, err := range []error{liveErr, filmErr} {
			if !errors.Is(err, want) {
				t.Errorf("media %d: %v", status, err)
			}
		}
		// Away from media the line has nothing to do with it.
		_, listErr := c.LiveCategories(ctx)
		if errors.Is(listErr, model.ErrLineBusy) || listErr == nil {
			t.Errorf("list %d: %v", status, listErr)
		}
	}
}

func TestCatchupSpeaksTheServersTime(t *testing.T) {
	var accounts atomic.Int32
	p := newPanel(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/player_api.php" {
			accounts.Add(1)
			_, _ = io.WriteString(w, `{"user_info":{"auth":1},"server_info":{"timezone":"Europe/Lisbon"}}`)
			return
		}
		w.Header().Set("Content-Type", "video/mp2t")
		_, _ = w.Write(make([]byte, 188))
	})
	c := newClient(t, p.URL)
	for _, start := range []time.Time{
		time.Date(2026, 7, 1, 19, 0, 30, 0, time.UTC), // summer: Lisbon is UTC+1
		time.Date(2026, 1, 1, 19, 0, 0, 0, time.UTC),
	} {
		body, err := c.OpenCatchup(context.Background(), "live:42", start, 30*time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		body.Close()
	}
	var paths []string
	for _, q := range p.requests() {
		if strings.HasPrefix(q.path, "/timeshift/") {
			paths = append(paths, q.path)
		}
	}
	want := []string{
		"/timeshift/" + testUser + "/" + testPass + "/31/2026-07-01:20-00/42.ts",
		"/timeshift/" + testUser + "/" + testPass + "/30/2026-01-01:19-00/42.ts",
	}
	if strings.Join(paths, " ") != strings.Join(want, " ") {
		t.Errorf("paths = %v", paths)
	}
	if accounts.Load() != 1 {
		t.Errorf("the zone was asked for %d times", accounts.Load())
	}
}

func TestGzippedGuideFile(t *testing.T) {
	p := newPanel(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/gzip")
		z := gzip.NewWriter(w)
		defer z.Close()
		_, _ = io.WriteString(z, "<tv></tv>")
	})
	body, err := newClient(t, p.URL).Guide(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got, err := readAll(t, body)
	if err != nil || string(got) != "<tv></tv>" {
		t.Fatalf("%q %v", got, err)
	}
}

// Every way of failing, through every call: no message may say where we went or
// who we are.
func TestNoErrorNamesTheServerOrTheAccount(t *testing.T) {
	write := func(status int, contentType, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", contentType)
			w.WriteHeader(status)
			_, _ = io.WriteString(w, body)
		}
	}
	behaviours := map[string]http.HandlerFunc{
		"401": write(401, "text/plain", "no"), "403": write(403, "text/plain", "no"), "404": write(404, "text/html", "no"),
		"429": write(429, "application/json", "{}"), "500": write(500, "text/plain", "x"), "503": write(503, "text/plain", "x"),
		"page":    write(200, "text/html", "<html>"+testPass),
		"garbage": write(200, "application/json", "{\""+testPass),
		"cut": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "1000")
			_, _ = io.WriteString(w, `[{"stream_id":1`)
		},
		"reset": func(w http.ResponseWriter, _ *http.Request) {
			conn, buf, err := w.(http.Hijacker).Hijack()
			if err != nil {
				return
			}
			_, _ = buf.WriteString("HTTP/1.1 200 OK\r\nContent-Type: video/mp2t\r\nTransfer-Encoding: chunked\r\n\r\nzz\r\n")
			_ = buf.Flush()
			_ = conn.Close()
		},
		"hangup": func(w http.ResponseWriter, _ *http.Request) {
			if conn, _, err := w.(http.Hijacker).Hijack(); err == nil {
				_ = conn.Close()
			}
		},
		"silent": func(_ http.ResponseWriter, r *http.Request) { hang(r) },
		"stall": func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, "[")
			w.(http.Flusher).Flush()
			hang(r)
		},
		"loop": func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, r.URL.String(), http.StatusFound)
		},
		"ftp": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", "ftp://"+testUser+":"+testPass+"@files.invalid/x")
			w.WriteHeader(302)
		},
		"nowhere": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", "http://"+testPass+".invalid/x?password="+testPass)
			w.WriteHeader(302)
		},
		"bad location": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", "http://[::1]:namedport/"+testPass)
			w.WriteHeader(302)
		},
	}
	drain := func(r io.ReadCloser, err error) error {
		if err != nil {
			return err
		}
		defer r.Close()
		_, err = io.Copy(io.Discard, r)
		return err
	}
	ctx := context.Background()
	calls := map[string]func(*Client) error{
		"live categories":   func(c *Client) error { _, err := c.LiveCategories(ctx); return err },
		"film categories":   func(c *Client) error { _, err := c.FilmCategories(ctx); return err },
		"series categories": func(c *Client) error { _, err := c.SeriesCategories(ctx); return err },
		"live list":         func(c *Client) error { return c.LiveStreams(ctx, func(model.RawLive) error { return nil }) },
		"films":             func(c *Client) error { return c.Films(ctx, "", func(model.RawFilm) error { return nil }) },
		"series":            func(c *Client) error { return c.Series(ctx, "", func(model.RawSeries) error { return nil }) },
		"film info":         func(c *Client) error { _, err := c.FilmInfo(ctx, 1); return err },
		"series info":       func(c *Client) error { _, err := c.SeriesInfo(ctx, 1); return err },
		"account":           func(c *Client) error { _, err := c.Account(ctx); return err },
		"guide":             func(c *Client) error { return drain(c.Guide(ctx)) },
		"live":              func(c *Client) error { return drain(c.OpenLive(ctx, "live:1")) },
		"catch-up": func(c *Client) error {
			return drain(c.OpenCatchup(ctx, "live:1", time.Unix(1700000000, 0), time.Hour))
		},
		"film": func(c *Client) error {
			r, err := c.OpenFilm(ctx, "movie:1", "mp4", 0)
			if err != nil {
				return err
			}
			return drain(r.Body, nil)
		},
		"canceled": func(c *Client) error {
			done, cancel := context.WithCancel(ctx)
			cancel()
			_, err := c.OpenLive(done, "live:1")
			return err
		},
	}

	check := func(t *testing.T, label, base string, err error) {
		t.Helper()
		u, perr := url.Parse(base)
		if perr != nil {
			t.Fatal(perr)
		}
		secrets := []string{"SENTINEL", u.Host, u.Hostname(), "http://", "ftp:", "player_api", "xmltv.php", "/live/", "/movie/", ".invalid"}
		var walk func(error)
		walk = func(e error) {
			if e == nil {
				return
			}
			text := fmt.Sprintf("%v|%+v|%#v", e, e, e)
			for _, s := range secrets {
				if strings.Contains(text, s) {
					t.Errorf("%s: %q appears in %s", label, s, text)
				}
			}
			switch x := e.(type) {
			case interface{ Unwrap() []error }:
				for _, inner := range x.Unwrap() {
					walk(inner)
				}
			case interface{ Unwrap() error }:
				walk(x.Unwrap())
			}
		}
		walk(err)
	}

	var failed atomic.Int32
	t.Run("answers", func(t *testing.T) {
		for bname, h := range behaviours {
			t.Run(bname, func(t *testing.T) {
				t.Parallel()
				p := newPanel(t, h)
				for cname, call := range calls {
					err := call(newClient(t, p.URL))
					if err != nil {
						failed.Add(1)
					}
					check(t, bname+"/"+cname, p.URL, err)
				}
			})
		}
	})
	// Nothing listening, and a name that does not resolve.
	for _, base := range []string{"http://127.0.0.1:1", "https://no-such-host.invalid:8443", "https://127.0.0.1:1"} {
		for cname, call := range calls {
			err := call(newClient(t, base))
			if err == nil {
				t.Errorf("%s/%s succeeded", base, cname)
			}
			check(t, base+"/"+cname, base, err)
		}
	}
	if want := len(behaviours) * len(calls) / 2; int(failed.Load()) < want {
		t.Errorf("only %d of the failure cases failed", failed.Load())
	}
}
