package dispatcharr

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTVReady(t *testing.T) {
	const right = `[{"key":"dvr_settings","value":{"x":1}},{"key":"user_limit_settings","value":{"terminate_on_limit_exceeded":true,"terminate_oldest":true,"ignore_same_channel_connections":true}}]`
	for _, c := range []struct{ name, user, limit, settings, want string }{
		{"right", "tv", "1", right, ""},
		{"no such user", "sofa", "1", right, "no user"},
		{"no limit", "tv", "0", right, "Stream Limit"},
		{"two streams", "tv", "2", right, "Stream Limit"},
		{"never saved", "tv", "1", `[{"key":"dvr_settings","value":{}}]`, "Ignore Same-Channel"},
		{"same channel counts", "tv", "1", strings.Replace(right, `connections":true`, `connections":false`, 1), "Ignore Same-Channel"},
		{"refuses instead", "tv", "1", strings.Replace(right, `exceeded":true`, `exceeded":false`, 1), "Terminate on Limit"},
		{"ends the newest", "tv", "1", strings.Replace(right, `oldest":true`, `oldest":false`, 1), "Terminate Oldest"},
	} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/accounts/users/":
				_, _ = io.WriteString(w, `[{"id":1,"username":"admin","stream_limit":0},{"id":2,"username":"tv","stream_limit":`+c.limit+`}]`)
			case "/api/core/settings/":
				_, _ = io.WriteString(w, c.settings)
			default:
				http.NotFound(w, r)
			}
		}))
		e, err := New(Config{URL: s.URL, APIKey: "k"})
		if err != nil {
			t.Fatal(err)
		}
		got, err := e.TVReady(t.Context(), c.user)
		if err != nil || (got == "") != (c.want == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: %q, %v; want %q", c.name, got, err, c.want)
		}
		s.Close()
		if _, err := e.TVReady(t.Context(), c.user); err == nil {
			t.Errorf("%s: ready although nobody answers", c.name)
		}
	}
}
