package odd

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// What an app gets from a house that is odd is still an answer it can read: the same shape, with the same types.
func TestAnswersKeepTheirShape(t *testing.T) {
	const said = `{"state":"ready","rows":[{"key":"a","kind":"film","hue":"film","title":"One","year":1999,"on":{"start":5,"stop":9}},` +
		`{"key":"b","kind":"show","hue":"news","title":"Two","year":2001},{"key":"c","kind":"film","hue":"docs","title":"Three","year":1987}]}`
	house := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != r.Context().Value(http.LocalAddrContextKey).(interface{ String() string }).String() || r.Header.Get("Origin") != "http://"+r.Host {
			t.Errorf("asked as %q from %q", r.Host, r.Header.Get("Origin"))
		}
		switch r.URL.Path {
		case "/api/events":
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "event: line\ndata: "+said+"\n\n")
		default:
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, said)
		}
	}))
	defer house.Close()
	at, err := url.Parse(house.URL)
	if err != nil {
		t.Fatal(err)
	}
	door := httptest.NewServer(Handler(at))
	defer door.Close()
	ask := func(path string) string {
		req, _ := http.NewRequest("GET", door.URL+path, nil)
		req.Header.Set("Origin", door.URL)
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return string(b)
	}
	if got := ask("/api/signin"); got != said {
		t.Errorf("letting a screen in is changed: %s", got)
	}
	got := ask("/api/home")
	var v struct {
		State string
		Rows  []struct {
			Key, Kind, Hue, Title string
			Year                  int
		}
	}
	if err := json.Unmarshal([]byte(got), &v); err != nil {
		t.Fatalf("%v in %s", err, got)
	}
	if v.State != "ready" || len(v.Rows) != 5 || v.Rows[3].Key != "b" || !strings.Contains(got, Word) {
		t.Errorf("got %s", got)
	}
	if again := ask("/api/home"); again != got {
		t.Error("the same question has another answer")
	}
	if got := ask("/api/events"); !strings.HasPrefix(got, "event: line\ndata: {") || !strings.Contains(got, Word) || !strings.HasSuffix(got, "\n\n") {
		t.Errorf("an event became %s", got)
	}
}
