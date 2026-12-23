package dispatcharr

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

const request = "2026-12-23 18:28:24,000 INFO uwsgi.requests Worker ID: 1 "

// The lines are those of Dispatcharr 0.34.1 and 0.35.0.
func TestWhoWasTurnedAwayIsReadFromTheLog(t *testing.T) {
	for _, c := range []struct {
		name, log string
		asked     []model.SourceID
		told      bool
	}{
		{"a channel", request + "GET 503 /live/[username]/[password]/3.ts 2774ms\n", []model.SourceID{"live:3"}, true},
		{"the short form", request + "GET 503 /tv/secret/3.ts 2774ms\n", []model.SourceID{"live:3"}, true},
		{"a film", request + "GET 503 /movie/[username]/[password]/245.mkv?session_id=vod_1_2 43ms\n", []model.SourceID{"movie:245"}, true},
		{"an episode", request + "GET 503 /series/[username]/[password]/77.mp4 43ms\n", []model.SourceID{"episode:77"}, true},
		{"the archive", request + "GET 429 /timeshift/[username]/[password]/30/2026-12-23:18-00/3.ts 43ms\n", []model.SourceID{"live:3"}, true},
		{"what played", request + "GET 200 /live/[username]/[password]/3.ts 90000ms\n", nil, true},
		{"our own, in a log without masks", request + "GET 503 /live/tallylamp/secret/3.ts 20ms\n", nil, true},
		{"other trouble", request + "GET 503 /api/core/version/ 20ms\n" + request + "GET 500 /live/[username]/[password]/3.ts 20ms\n", nil, true},
		{"not a request", "2026-12-23 18:28:24,255 ERROR live_proxy.url_utils No stream available for channel 7e6c: GET 503 /live/a/b/3.ts 1ms\n", nil, false},
		{"nonsense", request + "GET 503 /live/a/b/../../x.ts 1ms\n" + request + "GET 503\n" + request + "GET 503 /live/a/b/0.ts 1ms\n", nil, true},
		{"nothing", "", nil, false},
	} {
		asked, told := turnedAway(c.log, map[string]bool{"tallylamp": true})
		if !slices.Equal(asked, c.asked) || told != c.told {
			t.Errorf("%s: %v, told %v", c.name, asked, told)
		}
	}
}

func TestTheLogIsReadFromNowOn(t *testing.T) {
	var log strings.Builder
	old := request + `GET 503 /live/[username]/[password]/9.ts 1ms "cursor":"1-1"` + "\n" // what a log says about itself
	log.WriteString(strings.Repeat(old, 2000))
	status, calls := http.StatusOK, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != logPath || r.Header.Get("X-API-Key") != "K" {
			t.Errorf("%s with %q", r.URL.Path, r.Header.Get("X-API-Key"))
		}
		if status != http.StatusOK {
			w.WriteHeader(status)
			return
		}
		from := 0
		if _, err := fmt.Sscanf(r.URL.Query().Get("cursor"), "7-%d", &from); err != nil {
			from = 0
		}
		_ = json.NewEncoder(w).Encode(struct {
			Content string `json:"content"`
			Cursor  string `json:"cursor"`
			Reset   bool   `json:"reset"`
		}{log.String()[from:], fmt.Sprintf("7-%d", log.Len()), from == 0})
	}))
	defer srv.Close()
	e, err := New(Config{URL: srv.URL, APIKey: "K"})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_700_000_000, 0)
	e.now = func() time.Time { return now }
	ask := func(want []model.SourceID, told bool) {
		t.Helper()
		got, ok, err := e.TurnedAway(context.Background())
		if err != nil || !slices.Equal(got, want) || ok != told {
			t.Fatalf("%v, told %v, %v", got, ok, err)
		}
	}
	ask(nil, false) // only where to begin
	now = now.Add(5 * time.Second)
	ask(nil, false) // not one request since, not even ours: this log keeps none
	log.WriteString(request + "GET 503 /live/[username]/[password]/3.ts 2774ms\n")
	now = now.Add(5 * time.Second)
	ask([]model.SourceID{"live:3"}, true)
	log.WriteString(old)
	now = now.Add(time.Hour) // nobody looked for a while, so what is in there is no news
	ask(nil, false)

	status = http.StatusNotFound // an older Dispatcharr
	now = now.Add(5 * time.Second)
	ask(nil, false)
	before := calls
	now = now.Add(5 * time.Second)
	ask(nil, false)
	if calls != before {
		t.Error("asked again for a log that isn't there")
	}
}
