package upstream

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// Credentials that would stand out in any message.
const (
	testUser = "userSENTINEL"
	testPass = "passSENTINEL"
)

type seen struct {
	path, query, rng, auth, referer, agent string
}

type panel struct {
	*httptest.Server
	mu   sync.Mutex
	reqs []seen
}

func newPanel(t *testing.T, h http.HandlerFunc) *panel {
	t.Helper()
	p := &panel{}
	p.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		p.reqs = append(p.reqs, seen{
			path: r.URL.Path, query: r.URL.RawQuery, rng: r.Header.Get("Range"),
			auth: r.Header.Get("Authorization"), referer: r.Header.Get("Referer"), agent: r.UserAgent(),
		})
		p.mu.Unlock()
		h(w, r)
	}))
	t.Cleanup(p.Close)
	return p
}

func (p *panel) requests() []seen {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]seen(nil), p.reqs...)
}

func newClient(t *testing.T, base string) *Client {
	t.Helper()
	c, err := New(Config{
		URL: base, Username: testUser, Password: testPass,
		Connect: time.Second, FirstByte: 400 * time.Millisecond, Idle: 200 * time.Millisecond,
		ListFirstByte: 400 * time.Millisecond, ListIdle: 200 * time.Millisecond, ListTotal: 5 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// serve answers player_api.php by action with fixed bodies.
func serve(t *testing.T, answers map[string]string) *Client {
	t.Helper()
	p := newPanel(t, func(w http.ResponseWriter, r *http.Request) {
		body, ok := answers[r.URL.Query().Get("action")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			w.Header().Set("Content-Encoding", "gzip")
			z := gzip.NewWriter(w)
			defer z.Close()
			_, _ = io.WriteString(z, body)
			return
		}
		_, _ = io.WriteString(w, body)
	})
	return newClient(t, p.URL)
}

// hang blocks until the client goes away.
func hang(r *http.Request) {
	select {
	case <-r.Context().Done():
	case <-time.After(10 * time.Second):
	}
}
