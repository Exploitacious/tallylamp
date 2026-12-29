package panel

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

func start(t *testing.T, cfg Config) (*Panel, *httptest.Server) {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not installed")
	}
	cfg.Fast = true
	if cfg.Dir == "" {
		cfg.Dir = t.TempDir()
	}
	p, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	s := httptest.NewServer(p.Handler())
	t.Cleanup(s.Close)
	return p, s
}

func get(t *testing.T, url string, header ...string) (int, []byte) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, body
}

// A live stream holds the line while it is read and frees it when the reader
// leaves: the whole of T1 rests on that.
func TestLiveHoldsAndFreesTheLine(t *testing.T) {
	p, s := start(t, Config{})
	ch := p.Catalog().Channels[1]
	url := s.URL + "/live/demo/demo/" + itoa(ch.ID) + ".ts"

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	head := make([]byte, 188*4)
	if _, err := io.ReadFull(res.Body, head); err != nil {
		t.Fatal(err)
	}
	if head[0] != 0x47 || head[188] != 0x47 {
		t.Fatal("not a transport stream")
	}
	if got := p.Active(); len(got) != 1 || got[0].Kind != KindLive {
		t.Fatalf("active %+v", got)
	}

	if status, _ := get(t, s.URL+"/live/demo/demo/"+itoa(ch.ID+1)+".ts"); status != http.StatusServiceUnavailable {
		t.Fatalf("second stream: %d, want 503", status)
	}
	if c := p.Counters(); c.Violations != 1 || c.Refusals != 1 {
		t.Fatalf("counters %+v", c)
	}

	cancel()
	deadline := time.Now().Add(10 * time.Second)
	for len(p.Active()) != 0 {
		if time.Now().After(deadline) {
			t.Fatal("the line was not freed when the reader left")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func TestListsAndCredentials(t *testing.T) {
	p, s := start(t, Config{AdminKey: "admin-key", ExpiresIn: 9, Connections: 2})
	api := s.URL + "/player_api.php?username=demo&password=demo"

	var account struct {
		User struct {
			Auth int    `json:"auth"`
			Max  string `json:"max_connections"`
			Ends string `json:"exp_date"`
		} `json:"user_info"`
	}
	_, body := get(t, api)
	if err := json.Unmarshal(body, &account); err != nil || account.User.Auth != 1 || account.User.Max != "2" {
		t.Fatalf("account %s: %v", body, err)
	}
	if ends, err := strconv.ParseInt(account.User.Ends, 10, 64); err != nil || time.Until(time.Unix(ends, 0)).Round(24*time.Hour) != 9*24*time.Hour {
		t.Errorf("the subscription ends %s, want in nine days (%v)", account.User.Ends, err)
	}
	for action, want := range map[string]int{
		"get_live_streams": len(p.Catalog().Channels),
		"get_vod_streams":  len(p.Catalog().Movies),
		"get_series":       len(p.Catalog().Series),
	} {
		var rows []map[string]any
		_, body := get(t, api+"&action="+action)
		if err := json.Unmarshal(body, &rows); err != nil || len(rows) != want {
			t.Fatalf("%s: %d rows, want %d (%v)", action, len(rows), want, err)
		}
	}
	for _, path := range []string{"/player_api.php?username=demo&password=no", "/xmltv.php?username=x&password=y", "/get.php?username=demo", "/live/demo/no/1001.ts", "/movie/demo/no/100001.mp4"} {
		if status, _ := get(t, s.URL+path); status != http.StatusUnauthorized {
			t.Errorf("%s: %d, want 401", path, status)
		}
	}
	if status, _ := get(t, s.URL+"/proxy/stats/"); status != http.StatusUnauthorized {
		t.Errorf("admin without a key: %d", status)
	}
	if status, _ := get(t, s.URL+"/proxy/stats/", "X-API-Key", "admin-key"); status != http.StatusOK {
		t.Errorf("admin with a key: %d", status)
	}
	_, guide := get(t, s.URL+"/xmltv.php?username=demo&password=demo")
	if !strings.Contains(string(guide), "<programme start=") || !strings.HasSuffix(strings.TrimSpace(string(guide)), "</tv>") {
		t.Fatalf("guide is not complete XMLTV: %d bytes", len(guide))
	}
}

// Films are files: a range answers exactly and the line frees after each one.
func TestFilmRanges(t *testing.T) {
	if testing.Short() {
		t.Skip("generates a film file")
	}
	p, s := start(t, Config{})
	m := p.Catalog().Movies[0]
	url := s.URL + "/movie/demo/demo/" + itoa(m.ID) + "." + m.Ext

	res, err := http.Head(url)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	size := res.ContentLength
	if res.StatusCode != http.StatusOK || size < 1<<20 {
		t.Fatalf("head: %d, %d bytes", res.StatusCode, size)
	}
	status, part := get(t, url, "Range", "bytes=1000-1999")
	if status != http.StatusPartialContent || len(part) != 1000 {
		t.Fatalf("range: %d, %d bytes", status, len(part))
	}
	status, tail := get(t, url, "Range", "bytes=-500")
	if status != http.StatusPartialContent || len(tail) != 500 {
		t.Fatalf("tail: %d, %d bytes", status, len(tail))
	}
	if c := p.Counters(); c.Violations != 0 || c.Opens != 2 || len(p.Active()) != 0 {
		t.Fatalf("counters %+v, active %d", c, len(p.Active()))
	}

	// With Release, the connection outlives its client for that long and no longer.
	if err := p.configure(map[string][]string{"releaseMs": {"400"}, "movieRate": {"200000"}}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if res, err = http.DefaultClient.Do(req); err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if _, err := io.ReadFull(res.Body, make([]byte, 1000)); err != nil {
		t.Fatal(err)
	}
	cancel()
	began, refused := time.Now(), 0
	for {
		if status, _ = get(t, url, "Range", "bytes=0-99"); status == http.StatusPartialContent {
			break
		}
		if refused++; status != http.StatusServiceUnavailable || time.Since(began) > 10*time.Second {
			t.Fatalf("status %d after %v", status, time.Since(began))
		}
		time.Sleep(20 * time.Millisecond)
	}
	if took := time.Since(began); took < 300*time.Millisecond || refused == 0 {
		t.Errorf("let in after %v and %d refusals", took, refused)
	}
	if status, _ := get(t, url, "Range", "bytes=0-99"); status != http.StatusPartialContent {
		t.Errorf("after an answer that was read to its end: %d", status)
	}
	if c := p.Counters(); c.Violations != 0 {
		t.Errorf("counters %+v", c)
	}
}

// A guide by somebody else, for a house that follows more than one: readable without an account, and gone when a test says so.
func TestAnotherGuide(t *testing.T) {
	_, s := start(t, Config{})
	code, body := get(t, s.URL+"/another/guide.xml")
	var guide struct {
		Channels []struct {
			ID   string `xml:"id,attr"`
			Name string `xml:"display-name"`
		} `xml:"channel"`
		Programmes []struct {
			Channel string `xml:"channel,attr"`
			Title   string `xml:"title"`
		} `xml:"programme"`
	}
	if err := xml.Unmarshal(body, &guide); err != nil || code != http.StatusOK {
		t.Fatal(code, err)
	}
	if len(guide.Channels) < 100 || len(guide.Programmes) < 100*len(guide.Channels) {
		t.Errorf("%d channels, %d programs", len(guide.Channels), len(guide.Programmes))
	}
	res, err := http.Post(s.URL+"/_panel/fail?source=guide&mode=refuse", "", nil) //nolint:noctx // a server in this process
	if err != nil {
		t.Fatal(err)
	}
	if _ = res.Body.Close(); res.StatusCode != http.StatusOK {
		t.Fatalf("the panel said %d", res.StatusCode)
	}
	if code, _ := get(t, s.URL+"/another/guide.xml"); code == http.StatusOK {
		t.Error("it is still there")
	}
	if code, _ := get(t, s.URL+"/xmltv.php?username=demo&password=demo"); code != http.StatusOK {
		t.Errorf("the provider's own went with it: %d", code)
	}
}
