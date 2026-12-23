package dispatcharr

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

const uuid = "11111111-2222-3333-4444-555555555555"

type server struct {
	*httptest.Server
	mu    sync.Mutex
	stats string
	code  int
	posts []string
	heads []string
}

func newServer(t *testing.T) *server {
	t.Helper()
	recorded, err := os.ReadFile("testdata/stats.json")
	if err != nil {
		t.Fatal(err)
	}
	s := &server{stats: string(recorded), code: 200}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		defer s.mu.Unlock()
		s.heads = append(s.heads, r.Header.Get("X-API-Key"))
		switch {
		case r.URL.Path == "/proxy/stats/":
			w.WriteHeader(s.code)
			_, _ = io.WriteString(w, s.stats)
		case r.URL.Path == "/api/channels/channels/by-uuids/":
			_, _ = io.WriteString(w, `[{"id":901,"uuid":"`+uuid+`","name":"Harbor One"}]`)
		case r.URL.Path == "/api/accounts/users/":
			_, _ = io.WriteString(w, `[{"id":3,"username":"sofa","api_key":"k"},{"id":4,"username":"lamp","custom_properties":{"xc_password":"p"}}]`)
		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/proxy/"):
			s.posts = append(s.posts, r.URL.Path+" "+string(body))
			if strings.Contains(string(body), "vanished") {
				http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
				return
			}
			_, _ = io.WriteString(w, `{"message":"ok"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *server) set(code int, stats string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.code, s.stats = code, stats
}

func newEngine(t *testing.T, cfg Config) *Engine {
	t.Helper()
	if cfg.APIKey == "" && cfg.Username == "" {
		cfg.APIKey = "key-SENTINEL"
	}
	e, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

const empty = `{"live":{"channels":[],"count":0},"vod":{"vod_connections":[],"total_connections":0},
 "catchup":{"timeshift_sessions":[],"total_connections":0}}`

func TestInUseNamesEveryoneOnTheLine(t *testing.T) {
	s := newServer(t)
	e := newEngine(t, Config{URL: s.URL, UserAgent: "Tallylamp", Own: []string{"lamp"}, Resolve: func(id model.SourceID) (string, string) {
		if id == "live:901" {
			return "Harbor One", "c:xx:harbor-one"
		}
		return "", ""
	}})
	e.SetNames(map[string]string{"192.0.2.10": "Living room TV", "::ffff:192.0.2.30": "Office"})
	got, err := e.InUse(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 {
		t.Fatalf("%d entries: %+v", len(got), got)
	}
	tv, ours, film, catch := got[0], got[1], got[2], got[3]
	if tv.Source != "live:901" || tv.Title != "Harbor One" || tv.Channel != "c:xx:harbor-one" || tv.Client != "Living room TV" ||
		tv.Ours || !tv.Sharable || tv.Started.Unix() != 1700000001 || tv.ID != "live|"+uuid+"|client_1700000001_1111" {
		t.Errorf("tv: %+v", tv)
	}
	if !ours.Ours || ours.Client != "Another app" {
		t.Errorf("ours: %+v", ours)
	}
	if !film.Ours || film.Client != "Office" || film.Title != "Kite Season" || film.Source != "" || film.Sharable || film.Started.Unix() != 1700000003 {
		t.Errorf("film: %+v", film)
	}
	if catch.Ours || catch.Source != "live:77" || catch.Title != "XX - TIDE TV" || catch.ID != "catchup||ts_abc123" {
		t.Errorf("catch-up: %+v", catch)
	}
	if strings.Contains(fmt.Sprintf("%+v", got), "SENTINEL") {
		t.Error("the provider URL came through")
	}
}

// A TV app that plays an episode fetches all of it in two minutes and shows it from its own
// memory for the next twenty. The engine lists it while it is connected, and for up to an
// hour after it has let go.
func TestWhoReallyPlaysAFilm(t *testing.T) {
	s := newServer(t)
	now := time.Unix(1700010000, 0)
	open := 0
	e := newEngine(t, Config{URL: s.URL, TV: "sofa", Active: func(context.Context) (int, error) { return open, nil },
		Film: func(l Listed) (string, string) {
			if l.Show != "" {
				return fmt.Sprintf("%s S%d E%d", strings.TrimPrefix(l.Show, "EN - "), l.Season, l.Episode), "s:otter-lane-2012/1/1"
			}
			return strings.TrimPrefix(l.Name, "EN - "), ""
		}})
	e.now = func() time.Time { return now }
	// episode is 28 minutes and 500 MB, began so long ago, and moved last so long ago after sent MB.
	episode := func(id string, began, moved time.Duration, sent int) string {
		return fmt.Sprintf(`{"content_type":"episode","content_uuid":"u","content_name":"EN - Otter Lane - EN - Otter Lane - S01E01 - Pilot",
			"content_metadata":{"series_name":"EN - Otter Lane","episode_name":"EN - Otter Lane - S01E01 - Pilot","season_number":1,"episode_number":1,"duration_secs":1680},
			"connections":[{"client_id":%q,"client_ip":"192.0.2.30","user_id":"3","user_agent":"TiviMate/5.3.3","connected_at":"%d.5","last_activity":"%d.25",
			"bytes_sent":%d,"total_content_size":500000000,"last_seek_timestamp":0.0}]}`, id, now.Add(-began).Unix(), now.Add(-moved).Unix(), sent*1_000_000)
	}
	stats := func(count int, items ...string) []model.ExternalUse {
		t.Helper()
		open = count
		s.set(200, fmt.Sprintf(`{"live":{"channels":[],"count":0},"vod":{"vod_connections":[%s],"total_connections":%d},"catchup":{"timeshift_sessions":[],"total_connections":0}}`,
			strings.Join(items, ","), len(items)))
		got, err := e.InUse(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	m := time.Minute

	got := stats(1, episode("a", m, time.Second, 200))
	if len(got) != 1 || got[0].Title != "Otter Lane S1 E1" || got[0].Key != "s:otter-lane-2012/1/1" || got[0].Client != TheTV || got[0].Idle {
		t.Errorf("coming in: %+v", got)
	}
	// All of it is there and it keeps the connection: somebody watches.
	if got = stats(1, episode("a", 15*m, 13*m, 499)); len(got) != 1 || got[0].Idle {
		t.Errorf("showing it from memory: %+v", got)
	}
	// Paused a while over supper is not left behind.
	if got = stats(1, episode("a", 40*m, 38*m, 499)); len(got) != 1 || got[0].Idle {
		t.Errorf("a break: %+v", got)
	}
	if got = stats(1, episode("a", 60*m, 58*m, 499)); len(got) != 1 || !got[0].Idle {
		t.Errorf("left on: %+v", got)
	}
	// A big buffer that is not full yet: 100 MB are five and a half minutes.
	if got = stats(1, episode("a", 30*m, 29*m, 100)); len(got) != 1 || !got[0].Idle {
		t.Errorf("left on early: %+v", got)
	}
	// It has let go, and only the list has not noticed.
	if got = stats(0, episode("a", 15*m, 13*m, 499)); len(got) != 0 {
		t.Errorf("over, and still on: %+v", got)
	}
	// Moments after its last byte the count and the list may disagree about it: it counts.
	if got = stats(0, episode("a", 2*m, 3*time.Second, 499)); len(got) != 1 {
		t.Errorf("just now: %+v", got)
	}
	// The one that moved last is the one that is still open.
	if got = stats(1, episode("old", 50*m, 40*m, 499), episode("new", 5*m, 3*m, 499)); len(got) != 1 || got[0].ID != "vod||new" {
		t.Errorf("two listed, one open: %+v", got)
	}
}

func TestAnUnknownLineIsNeverFree(t *testing.T) {
	s := newServer(t)
	count, countErr := 0, error(nil)
	e := newEngine(t, Config{URL: s.URL, Active: func(context.Context) (int, error) { return count, countErr }})
	ctx := context.Background()

	s.set(200, empty)
	if got, err := e.InUse(ctx); err != nil || len(got) != 0 {
		t.Fatalf("a quiet line: %v %v", got, err)
	}
	// The builders swallow their errors and answer empty. The count disagrees.
	count = 1
	if _, err := e.InUse(ctx); !errors.Is(err, model.ErrUnavailable) {
		t.Fatalf("a swallowed error read as free: %v", err)
	}
	count, countErr = 0, errors.New("account call failed at http://SENTINEL")
	if _, err := e.InUse(ctx); err == nil || strings.Contains(err.Error(), "SENTINEL") {
		t.Fatalf("no second opinion: %v", err)
	}
	countErr = nil

	for name, tc := range map[string]struct {
		code int
		body string
	}{
		"no sections":      {200, `{}`},
		"null list":        {200, `{"live":{"channels":null},"vod":{"vod_connections":[]},"catchup":{"timeshift_sessions":[]}}`},
		"missing part":     {200, `{"live":{"channels":[],"count":0},"vod":{"vod_connections":[]}}`},
		"count disagrees":  {200, strings.Replace(empty, `"count":0`, `"count":2`, 1)},
		"vod disagrees":    {200, strings.Replace(empty, `"total_connections":0}`, `"total_connections":1}`, 1)},
		"redis gone":       {500, `{"error":"Redis not available"}`},
		"not json":         {200, `<html>`},
		"refused":          {403, `{}`},
		"redirected":       {302, ``},
		"no channel id":    {200, strings.Replace(empty, `"channels":[],"count":0`, `"channels":[{"state":"active"}],"count":1`, 1)},
		"truncated answer": {200, `{"live":{"channels":[`},
	} {
		s.set(tc.code, tc.body)
		if got, err := e.InUse(ctx); err == nil {
			t.Errorf("%s: read as %v", name, got)
		} else if strings.Contains(err.Error(), "SENTINEL") || strings.Contains(err.Error(), "127.0.0.1") {
			t.Errorf("%s: %v", name, err)
		}
	}
	s.Close()
	if _, err := e.InUse(ctx); !errors.Is(err, model.ErrUnavailable) || strings.Contains(err.Error(), "127.0.0.1") {
		t.Errorf("server down: %v", err)
	}
}

func TestAChannelWithNoReaderStillHoldsTheLine(t *testing.T) {
	s := newServer(t)
	e := newEngine(t, Config{URL: s.URL, UserAgent: "Tallylamp"})
	channel := func(state, clients string, n int) string {
		return strings.Replace(empty, `"channels":[],"count":0`, fmt.Sprintf(
			`"channels":[{"channel_id":%q,"state":%q,"client_count":%d,"uptime":10,"channel_name":"N","clients":%s}],"count":1`,
			uuid, state, n, clients), 1)
	}
	inUse := func(body string) []model.ExternalUse {
		t.Helper()
		s.set(200, body)
		got, err := e.InUse(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	for _, count := range []int{0, 1} { // the count may still have the one who has just left
		if got := inUse(channel("active", "[]", count)); len(got) != 1 || !got[0].Empty || got[0].Ours || got[0].ID != "live|"+uuid+"|" {
			t.Fatalf("nobody on it: %+v", got)
		}
	}
	if got := inUse(channel("active", `[{"client_id":"c1","user_agent":"Tallylamp"}]`, 1)); len(got) != 1 || got[0].Empty || !got[0].Ours {
		t.Fatalf("ours: %+v", got)
	}
	if got := inUse(channel("stopping", "[]", 0)); len(got) != 0 {
		t.Fatalf("stopping: %+v", got)
	}
	// More readers than the list shows: one of them may be anybody.
	if got := inUse(channel("active", `[{"client_id":"c1","user_agent":"Tallylamp"}]`, 12)); len(got) != 2 || got[1].Ours {
		t.Fatalf("hidden readers: %+v", got)
	}
}

func TestStop(t *testing.T) {
	s := newServer(t)
	e := newEngine(t, Config{URL: s.URL})
	ctx := context.Background()
	for _, id := range []string{"live|" + uuid + "|c_1", "live|" + uuid + "|", "vod||vod_1_2", "catchup||ts_9", "vod||vanished"} {
		if err := e.Stop(ctx, id); err != nil {
			t.Errorf("%s: %v", id, err)
		}
	}
	want := []string{
		"/proxy/ts/stop_client/" + uuid + ` {"client_id":"c_1"}`,
		"/proxy/ts/stop/" + uuid + " ",
		`/proxy/vod/stop_client/ {"client_id":"vod_1_2"}`,
		`/proxy/catchup/stop_client/ {"session_id":"ts_9"}`,
		`/proxy/vod/stop_client/ {"client_id":"vanished"}`,
	}
	if strings.Join(s.posts, "\n") != strings.Join(want, "\n") {
		t.Errorf("posts:\n%s", strings.Join(s.posts, "\n"))
	}
	before := len(s.posts)
	for _, id := range []string{"", "live", "live|../../x|c", "live|" + uuid + "|a/b", "vod||", "catchup||x y", "x||y"} {
		if err := e.Stop(ctx, id); err == nil {
			t.Errorf("%q accepted", id)
		}
	}
	if len(s.posts) != before {
		t.Error("a bad handle reached the server")
	}
}

func TestSignInRenewsAndHoldsBack(t *testing.T) {
	var mu sync.Mutex
	logins, refreshes, access := 0, 0, 0
	valid := ""
	throttle := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		var in map[string]string
		_ = json.UnmarshalRead(r.Body, &in)
		switch r.URL.Path {
		case "/api/accounts/token/":
			logins++
			if throttle {
				w.Header().Set("Retry-After", "120")
				w.WriteHeader(429)
				return
			}
			access++
			valid = fmt.Sprintf("a%d", access)
			fmt.Fprintf(w, `{"access":%q,"refresh":"r"}`, valid)
		case "/api/accounts/token/refresh/":
			refreshes++
			if refreshes > 1 {
				w.WriteHeader(401) // the day is over
				return
			}
			access++
			valid = fmt.Sprintf("a%d", access)
			fmt.Fprintf(w, `{"access":%q}`, valid)
		default:
			if r.Header.Get("Authorization") != "Bearer "+valid {
				w.WriteHeader(401)
				return
			}
			_, _ = io.WriteString(w, empty)
		}
	}))
	defer srv.Close()
	e := newEngine(t, Config{URL: srv.URL, Username: "admin", Password: "pw-SENTINEL"})
	now := time.Unix(1700000000, 0)
	e.now = func() time.Time { return now }
	ctx := context.Background()
	call := func() error { _, err := e.InUse(ctx); return err }
	expire := func() { mu.Lock(); valid = "expired"; mu.Unlock() }

	if err := call(); err != nil || call() != nil || logins != 1 {
		t.Fatalf("first: %v, %d logins", err, logins)
	}
	expire()
	if err := call(); err != nil || refreshes != 1 || logins != 1 {
		t.Fatalf("renew: %v, %d refreshes %d logins", err, refreshes, logins)
	}
	// The refresh token is spent too soon after a sign-in: wait, do not hammer.
	expire()
	if err := call(); !errors.Is(err, model.ErrUnavailable) || logins != 1 {
		t.Fatalf("held back: %v, %d logins", err, logins)
	}
	now = now.Add(time.Minute)
	throttle = true
	if err := call(); err == nil || strings.Contains(err.Error(), "SENTINEL") || logins != 2 {
		t.Fatalf("throttled: %v, %d logins", err, logins)
	}
	now = now.Add(time.Minute)
	if err := call(); err == nil || logins != 2 {
		t.Fatalf("Retry-After ignored: %v, %d logins", err, logins)
	}
	throttle = false
	now = now.Add(time.Hour)
	if err := call(); err != nil || logins != 3 {
		t.Fatalf("back: %v, %d logins", err, logins)
	}
}
