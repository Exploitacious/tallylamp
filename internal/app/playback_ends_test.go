package app

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/config"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// The date comes from the login that knows it: the provider's own, or a plain panel's. Never
// from Dispatcharr's account, which ends 90 days from now whatever anybody paid for.
func TestWhenTheSubscriptionEnds(t *testing.T) {
	account := func(expires string, down *bool) *httptest.Server {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/player_api.php" || down != nil && *down {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			_, _ = io.WriteString(w, `{"user_info":{"auth":1,"status":"Active","exp_date":`+expires+`},"server_info":{}}`)
		}))
		t.Cleanup(s.Close)
		return s
	}
	var down bool
	engine, provider := account(`"1900000000"`, nil), account(`"1800000000"`, &down)
	st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "lamp.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	homes, err := newTyped(t.Context(), st, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	connect := func(info config.Provider, key string) *connection {
		t.Helper()
		room := &engineRoom{log: slog.New(slog.DiscardHandler), homes: homes, info: info}
		c, err := room.connect(store.Source{URL: engine.URL, Username: "lamp", Password: "lamp", AdminKey: key}, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	at := time.Now()
	ends := func(c *connection, at time.Time) int64 {
		_ = c.checkEnds(t.Context(), at) // the error is why it is asked again
		return c.ends.Load()
	}
	own := config.Provider{URL: provider.URL, Username: "house", Password: "p"}
	for _, key := range []string{"", "key"} { // with and without the engine's key
		if got := ends(connect(own, key), at); got != 1_800_000_000 {
			t.Errorf("the provider's own login, key %q: %d", key, got)
		}
	}
	unknown := connect(config.Provider{}, "key")
	if got := ends(unknown, at); got != 0 {
		t.Errorf("Dispatcharr's account was believed: %d", got)
	}
	if got := ends(connect(config.Provider{}, ""), at); got != 0 {
		t.Errorf("an engine that may be Dispatcharr was believed: %d", got)
	}
	plain := connect(config.Provider{}, "")
	plain.plain.Store(true) // what kind() finds out
	if got := ends(plain, at); got != 1_900_000_000 {
		t.Errorf("a plain panel: %d", got)
	}
	// Without an answer the last one stands, and the provider is asked again soon.
	c := connect(own, "")
	ends(c, at)
	down = true
	if got := ends(c, at.Add(endsAgain)); got != 1_800_000_000 || c.endsDue != at.Add(endsAgain+endsSoon) {
		t.Errorf("while it does not answer: %d, asked again %v", got, c.endsDue.Sub(at))
	}
}

// Grown-ups read the date in the settings of the house; it is never saved as a setting.
func TestTheHouseSaysWhenTheSubscriptionEnds(t *testing.T) {
	t.Parallel()
	h := newHouse(t, func(s *setting) { s.provider = config.Provider{Username: "provider", Password: "provider"} })
	sam := h.signIn("Desk", h.sam)
	var set api.House
	h.until(20*time.Second, "the provider's date", func() bool {
		set = api.House{}
		sam.do(http.MethodGet, "/api/house", nil, &set, http.StatusOK)
		return set.Expires != 0
	})
	// The fake provider says three months from its start.
	if ahead := time.Until(time.Unix(set.Expires, 0)); ahead < 80*24*time.Hour || ahead > 95*24*time.Hour {
		t.Errorf("ends in %v", ahead)
	}
	sam.do(http.MethodPut, "/api/house", set, nil, http.StatusOK)
	var saved api.House
	if _, err := h.st.Setting(t.Context(), api.HouseSetting, &saved); err != nil || saved.Expires != 0 {
		t.Errorf("saved %d, %v", saved.Expires, err)
	}
}

// Half a provider login is a mistake to say so about, never a reason for the TV to stay off: what
// the login adds (what is in the files, when the subscription ends) is extra.
func TestHalfAProviderLogin(t *testing.T) {
	st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "lamp.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	homes, err := newTyped(t.Context(), st, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	const at = "http://provider.example"
	for missing, info := range map[string]config.Provider{
		"TALLYLAMP_PROVIDER_PASSWORD":                              {URL: at, Username: "house"},
		"TALLYLAMP_PROVIDER_USERNAME":                              {URL: at, Password: "canary"},
		"TALLYLAMP_PROVIDER_URL":                                   {Username: "house", Password: "canary"},
		"TALLYLAMP_PROVIDER_URL, TALLYLAMP_PROVIDER_USERNAME":      {Password: "canary"},
		"TALLYLAMP_PROVIDER_USERNAME, TALLYLAMP_PROVIDER_PASSWORD": {URL: at},
	} {
		for _, key := range []string{"", "key"} { // with and without the engine's key
			var said strings.Builder
			room := &engineRoom{log: slog.New(slog.NewTextHandler(&said, nil)), homes: homes, info: info}
			c, err := room.connect(store.Source{URL: "http://engine.example", Username: "lamp", Password: "lamp", AdminKey: key}, nil, nil)
			if err != nil {
				t.Errorf("without %s, key %q: %v", missing, key, err)
				continue
			}
			if c.payer != nil || c.provider != nil || c.keyless {
				t.Errorf("without %s, key %q: half a login is used: %v %v %v", missing, key, c.payer, c.provider, c.keyless)
			}
			if !strings.Contains(said.String(), `missing="`+missing+`"`) && !strings.Contains(said.String(), "missing="+missing+"\n") {
				t.Errorf("without %s, key %q, the log says: %s", missing, key, said.String())
			}
			if strings.Contains(said.String(), "canary") {
				t.Errorf("the log has the password: %s", said.String())
			}
		}
	}
}

// A whole login that can't be used, here for an address without its http, is left out the same way.
func TestAnUnusableProviderLogin(t *testing.T) {
	st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "lamp.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	homes, err := newTyped(t.Context(), st, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	var said strings.Builder
	room := &engineRoom{log: slog.New(slog.NewTextHandler(&said, nil)), homes: homes, info: config.Provider{URL: "provider.example", Username: "house", Password: "canary"}}
	c, err := room.connect(store.Source{URL: "http://engine.example", Username: "lamp", Password: "lamp", AdminKey: "key"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if c.payer != nil || c.provider != nil || !strings.Contains(said.String(), "is not used") || strings.Contains(said.String(), "canary") {
		t.Errorf("%v %v, the log says: %s", c.payer, c.provider, said.String())
	}
}

// The server starts with half a provider login, and serves.
func TestAHouseStartsWithHalfAProviderLogin(t *testing.T) {
	t.Parallel()
	h := newHouse(t, func(s *setting) { s.provider = config.Provider{Username: "provider"} })
	h.signIn("Desk", h.sam).do(http.MethodGet, "/api/house", nil, nil, http.StatusOK)
	if !strings.Contains(h.log.String(), "TALLYLAMP_PROVIDER_PASSWORD") {
		t.Error("nothing says which setting is missing")
	}
}
