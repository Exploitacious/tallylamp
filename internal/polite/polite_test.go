package polite

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestOnlyAStandInMayBeInsideTheHouse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(r.Header.Get("User-Agent"))) }))
	defer srv.Close()
	real, err := New("Tallylamp vtest", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := real.Do(context.Background(), Request{Method: "GET", URL: srv.URL + "/?query=secret-title"}); !errors.Is(err, ErrAway) || strings.Contains(err.Error(), "secret-title") {
		t.Fatalf("a private address: %v", err)
	}
	fake, err := New("Tallylamp vtest", srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	res, err := fake.Do(context.Background(), Request{Method: "GET", URL: srv.URL, Header: http.Header{"User-Agent": {"something else"}}})
	if err != nil || string(res.Body) != "Tallylamp vtest" {
		t.Fatalf("%v %v", res, err)
	}
}

func TestPatienceAndLimits(t *testing.T) {
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/later":
			if asked.Add(1) < 3 {
				w.Header().Set("Retry-After", "0")
				w.WriteHeader(429)
				return
			}
		case "/long":
			w.Header().Set("Retry-After", "3600")
			w.WriteHeader(429)
		case "/trouble":
			asked.Add(1)
			w.WriteHeader(503)
		case "/big":
			w.Write(make([]byte, 101))
		case "/away":
			http.Redirect(w, r, "https://elsewhere.example/", http.StatusFound)
		}
	}))
	defer srv.Close()
	c, err := New("x", srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	get := func(method, path string) (*Response, error) {
		return c.Do(ctx, Request{Method: method, URL: srv.URL + path, Limit: 100, Header: http.Header{"Api-Key": {"k"}}})
	}
	if res, err := get("POST", "/later"); err != nil || res.Status != 200 || asked.Load() != 3 {
		t.Fatalf("waited out: %v %v after %d", res, err, asked.Load())
	}
	began := time.Now()
	if res, err := get("GET", "/long"); err != nil || res.Status != 429 || After(res.Header) != time.Hour || time.Since(began) > 2*time.Second {
		t.Fatalf("a long wait is the caller's to know: %v %v", res, err)
	}
	asked.Store(0)
	if res, err := get("POST", "/trouble"); err != nil || res.Status != 503 || asked.Load() != 1 {
		t.Fatalf("a change is sent once: %d", asked.Load())
	}
	asked.Store(0)
	if _, err := get("GET", "/trouble"); err != nil || asked.Load() != 2 {
		t.Fatalf("a read is asked twice: %d", asked.Load())
	}
	if _, err := get("GET", "/big"); !errors.Is(err, ErrBig) {
		t.Fatalf("big: %v", err)
	}
	if _, err := get("GET", "/away"); !errors.Is(err, ErrAway) {
		t.Fatalf("a redirect to another host takes the keys along: %v", err)
	}
}
