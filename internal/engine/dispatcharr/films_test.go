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

// What Dispatcharr holds under a number: the files, each with the provider's own number and name, the one
// it hands out unnamed first. An account of a higher priority goes before an older entry. Nothing of the
// account is read, which has the provider's login in it.
func TestFiles(t *testing.T) {
	const account = `"m3u_account":{"id":2,"priority":0,"server_url":"http://provider.invalid","username":"CANARY-USER","password":"CANARY-PASS"}`
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Header.Get("X-API-Key") == "" {
			t.Errorf("%s %s without a key", r.Method, r.URL.Path)
		}
		switch r.URL.Path {
		case "/api/vod/movies/7/providers/":
			// As the provider sent it: with blanks around it, a line break and what cannot be seen.
			_, _ = io.WriteString(w, `[{"id":90,"stream_id":"1154080","container_extension":"MP4",`+account+`,"custom_properties":{"basic_data":{"name":"\t EN - Kite\nSeason\u0007 "}}}]`)
		case "/api/vod/movies/8/providers/": // two films that were joined, the older file first
			_, _ = io.WriteString(w, `[{"id":95,"stream_id":952527,"m3u_account":2,"custom_properties":null},{"id":91,"stream_id":"81286","custom_properties":{"basic_data":false}},{"id":80,"stream_id":""}]`)
		case "/api/vod/movies/11/providers/":
			_, _ = io.WriteString(w, `[{"id":1,"stream_id":5},{"id":2,"stream_id":6,"m3u_account":{"priority":3}}]`)
		case "/api/vod/series/30/episodes/":
			_, _ = io.WriteString(w, `[{"id":4001,"providers":[{"id":60,"stream_id":"700","container_extension":"mkv","custom_properties":{"info":{"title":" ","name":"Harbor Lights - S01E01 "}}}]},{"id":4002,"providers":[]}]`)
		case "/api/vod/movies/9/providers/":
			_, _ = io.WriteString(w, `[]`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer s.Close()
	e := newEngine(t, Config{URL: s.URL})
	for _, c := range []struct {
		src, show model.SourceID
		want      []model.File
		gone      bool
	}{
		{"movie:7", "", []model.File{{Stream: 1154080, Name: "EN - Kite Season", Ext: "mp4"}}, false},
		{"movie:8", "", []model.File{{Stream: 81286}, {Stream: 952527}}, false},
		{"movie:11", "", []model.File{{Stream: 6}, {Stream: 5}}, false},
		{"movie:9", "", nil, false},
		{"movie:10", "", nil, true},
		{"episode:4001", "series:30", []model.File{{Stream: 700, Name: "Harbor Lights - S01E01", Ext: "mkv"}}, false},
		{"episode:4009", "series:30", nil, true},
		{"episode:4001", "series:31", nil, true},
	} {
		got, err := e.Files(context.Background(), c.src, c.show)
		if errors.Is(err, model.ErrGone) != c.gone || err != nil && !c.gone || !slices.Equal(got, c.want) {
			t.Errorf("%s of %s: %+v, %v, want %+v", c.src, c.show, got, err, c.want)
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
			_, _ = io.WriteString(w, `{"results":[{"id":1,"name":"EN - Twins","year":1988},{"id":2,"name":" EN - Twins ","year":null}]}`)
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
