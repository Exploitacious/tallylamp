package dispatcharr

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/model"
)

func TestProviderFilm(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Header.Get("X-API-Key") == "" {
			t.Errorf("%s %s without a key", r.Method, r.URL.Path)
		}
		switch r.URL.Path {
		case "/api/vod/movies/7/providers/":
			_, _ = io.WriteString(w, `[{"id":90,"stream_id":"1154080","container_extension":"mp4","m3u_account":{"id":2,"server_url":"http://x"}}]`)
		case "/api/vod/movies/8/providers/": // two films that were joined: the older copy plays
			_, _ = io.WriteString(w, `[{"id":95,"stream_id":952527},{"id":91,"stream_id":"81286"},{"id":80,"stream_id":""}]`)
		case "/api/vod/movies/9/providers/":
			_, _ = io.WriteString(w, `[]`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer s.Close()
	e := newEngine(t, Config{URL: s.URL})
	for id, want := range map[int]int{7: 1154080, 8: 81286} {
		if got, err := e.ProviderFilm(context.Background(), id); err != nil || got != want {
			t.Errorf("film %d: %d, %v, want %d", id, got, err, want)
		}
	}
	for _, id := range []int{9, 10} {
		if _, err := e.ProviderFilm(context.Background(), id); !errors.Is(err, model.ErrGone) {
			t.Errorf("film %d: %v", id, err)
		}
	}
}

// A film that has another number by now is found by the name it is listed under, and by nothing less.
// Which of several it is the catalog decides, by their years.
func TestFind(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("%s: it changes something", r.Method)
		}
		switch r.URL.Path + " " + r.URL.Query().Get("name") {
		case "/api/vod/movies/ EN - The Glass Harbor - 2025":
			_, _ = io.WriteString(w, `{"count":3,"results":[{"id":7,"name":"EN - The Glass Harbor - 2025 [4K]","language":""},{"id":8,"name":"EN - The Glass Harbor - 2025","language":"en"},{"id":9,"name":"EN - The Glass Harbor - 2025","language":"de"}]}`)
		case "/api/vod/movies/ EN - Twins":
			_, _ = io.WriteString(w, `{"results":[{"id":1,"name":"EN - Twins","year":1988},{"id":2,"name":"EN - Twins","year":null}]}`)
		case "/api/vod/series/ EN - Harbor Lights":
			_, _ = io.WriteString(w, `{"results":[{"id":30,"name":"EN - Harbor Lights","language":null,"year":"2020"}]}`)
		default:
			_, _ = io.WriteString(w, `{"count":0,"results":[]}`)
		}
	}))
	defer s.Close()
	e := newEngine(t, Config{URL: s.URL})
	for _, c := range []struct {
		show bool
		name string
		want []model.ListedRow
	}{
		{false, "EN - The Glass Harbor - 2025 [EN]", []model.ListedRow{{ID: 8}}}, // the lists add the language
		{false, "EN - The Glass Harbor - 2025 [4K]", []model.ListedRow{{ID: 7}}}, // and this is no language
		{false, "EN - The Glass Harbor - 2025", nil},
		{false, "EN - Twins", []model.ListedRow{{ID: 1, Year: 1988}, {ID: 2}}},
		{false, "EN - Harbor Lights", nil},
		{true, "EN - Harbor Lights", []model.ListedRow{{ID: 30, Year: 2020}}},
	} {
		if got, err := e.Find(context.Background(), c.show, c.name); err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%q: %v, %v, want %v", c.name, got, err, c.want)
		}
	}
}

func TestIs(t *testing.T) {
	for name, c := range map[string]struct {
		code int
		body string
		is   bool
		err  bool
		to   string // where it sends us
	}{
		"dispatcharr":        {200, `{"version":"0.35.0","timestamp":null}`, true, false, ""},
		"a panel":            {404, "not found", false, false, ""},
		"a web page":         {200, "<!doctype html>", false, false, ""},
		"in trouble":         {502, "", false, true, ""},
		"too busy":           {429, `{"detail":"Request was throttled."}`, false, true, ""},
		"a wall":             {403, "forbidden", false, true, ""},
		"a shop window":      {302, "", false, false, "http://192.168.1.1/cgi-bin/reboot"},
		"on another port":    {302, "", false, true, "http://127.0.0.1:1/api/core/version/"}, // may well be one
		"sent nowhere by it": {302, "", false, true, ""},
	} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if c.to != "" {
				w.Header().Set("Location", c.to)
			}
			w.WriteHeader(c.code)
			_, _ = io.WriteString(w, c.body)
		}))
		client := s.Client()
		client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		if is, err := Is(context.Background(), client, s.URL); is != c.is || (err != nil) != c.err {
			t.Errorf("%s: %v, %v", name, is, err)
		}
		s.Close()
	}
}
