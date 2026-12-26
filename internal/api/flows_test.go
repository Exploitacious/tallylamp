package api

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/auth"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
)

func cookieOf(t *testing.T, header http.Header) *http.Cookie {
	t.Helper()
	for _, c := range (&http.Response{Header: header}).Cookies() {
		if c.Name == auth.CookieName {
			return c
		}
	}
	t.Fatal("no session cookie")
	return nil
}

type tester struct{ err error }

func (t tester) Test(context.Context, store.Source) (Catalog, error) {
	return Catalog{Channels: 9}, t.err
}

func TestFirstRunThroughSignInAndOut(t *testing.T) {
	probe := &tester{}
	var saved store.Source
	w := newWorld(t, true, func(c *Config, o *auth.Options) {
		c.Parts.Source = probe
		c.Parts.SourceChanged = func(s store.Source) { saved = s }
		o.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("192.168.1.20/32")}
	})
	token := w.au.NewSetupToken()
	if b := decode[Boot](t, w.do("GET", "/api/boot", "", nil)); b.State != "setup" || b.Screen != nil {
		t.Fatalf("boot: %+v", b)
	}
	source := SourceSettings{URL: engineURL + "/", Username: "viewer", Password: enginePass}
	want(t, w.do("POST", "/api/setup/test", "", source), 401, "bad_token")
	test := func() *http.Request {
		r := w.request("POST", "/api/setup/test", "", source)
		r.Header.Set("X-Setup-Token", token)
		return r
	}
	if c := decode[Catalog](t, w.send(test())); c.Channels != 9 {
		t.Fatalf("counts: %+v", c)
	}
	// An engine error that quotes the address and password reaches nobody.
	for code, err := range map[string]error{
		"engine_denied":      model.ErrDenied,
		"engine_unreachable": model.ErrUnavailable,
		"engine_failed":      fmt.Errorf("boom"),
	} {
		probe.err = fmt.Errorf("get %s/player_api.php?password=%s: %w", engineURL, enginePass, err)
		want(t, w.send(test()), 502, code)
	}

	setup := SetupRequest{Token: "WRONG", Password: housePass, Source: source, Profile: "Sam"}
	want(t, w.do("POST", "/api/setup", "", setup), 401, "bad_token")
	setup.Token = token
	weak := setup
	weak.Password = "short"
	want(t, w.do("POST", "/api/setup", "", weak), 400, "weak_password")

	// Behind a trusted TLS proxy the cookie must be Secure.
	req := w.request("POST", "/api/setup", "", setup)
	req.Header.Set("X-Forwarded-Proto", "https")
	req.Header.Set("Origin", "https://tallylamp.local")
	rec := w.send(req)
	b := decode[Boot](t, rec)
	cookie := cookieOf(t, rec.Result().Header)
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" || cookie.MaxAge < 360*86400 {
		t.Fatalf("cookie: %+v", cookie)
	}
	if b.State != "ready" || b.Profile.Name != "Sam" || b.Screen.Trust != "personal" || saved.Password != enginePass || saved.URL != engineURL {
		t.Fatalf("after setup: %+v saved %q", b, saved.URL)
	}
	want(t, w.do("POST", "/api/setup", "", setup), 409, "already_set_up")
	// Once set up, only an adult tests a connection, and the saved password is
	// reused only for the same address.
	probe.err = nil
	decode[Catalog](t, w.do("POST", "/api/setup/test", cookie.Value, SourceSettings{URL: engineURL, Username: "viewer"}))
	want(t, w.do("POST", "/api/setup/test", cookie.Value, SourceSettings{URL: "http://elsewhere.invalid", Username: "viewer"}), 400, "bad_request")

	want(t, w.do("POST", "/api/signin", "", SignInRequest{Password: "not it at all"}), 401, "bad_password")
	// One person lives here: there is nobody to choose.
	b = decode[Boot](t, w.do("POST", "/api/signin", "", SignInRequest{Password: housePass, Screen: "Desk", Kind: "desktop"}))
	if b.State != "ready" || b.Profile == nil || b.Prefs == nil || b.Screen.Trust != "shared" {
		t.Fatalf("sign in alone: %+v", b)
	}
	if rec := w.do("POST", "/api/profiles", cookie.Value, ProfileRequest{Name: "Mila", Kind: "adult"}); rec.Code >= 300 {
		t.Fatalf("a second person: %d %s", rec.Code, rec.Body)
	}
	rec = w.do("POST", "/api/signin", "", SignInRequest{Password: housePass, Screen: "Kitchen iPad", Kind: "tablet"})
	b = decode[Boot](t, rec)
	second := cookieOf(t, rec.Result().Header)
	want(t, w.do("GET", "/api/prefs", second.Value, nil), 403, "profile_needed")
	if b.State != "pick-profile" || b.Screen.Name != "Kitchen iPad" || b.Screen.Trust != "shared" || second.Secure {
		t.Fatalf("sign in: %+v", b)
	}
	b = decode[Boot](t, w.do("POST", "/api/profile", second.Value, SelectProfile{ID: b.Profiles[0].ID}))
	if b.State != "ready" || b.Prefs == nil || b.Prefs.SkipAhead != 30 {
		t.Fatalf("after picking: %+v", b)
	}
	rec = w.do("POST", "/api/signout", second.Value, nil)
	if rec.Code != 204 || cookieOf(t, rec.Result().Header).MaxAge >= 0 {
		t.Fatalf("sign out: %d", rec.Code)
	}
	if b := decode[Boot](t, w.do("GET", "/api/boot", second.Value, nil)); b.State != "signed-out" || b.Catalog.Channels != 0 || len(b.Profiles) != 0 {
		t.Fatalf("after sign out: %+v", b)
	}
	// The source never comes back: not in boot, not in errors, not in logs.
	w.seen.b.Reset()
	decode[Boot](t, w.do("GET", "/api/boot?with=home", cookie.Value, nil))
	w.noSecrets(token)
}

func TestPairingOverHTTP(t *testing.T) {
	w := newWorld(t, false)
	start := decode[PairStart](t, w.do("POST", "/api/pair", "", SignInRequest{Screen: "Living room TV", Kind: "tv"}))
	if st := decode[PairState](t, w.do("GET", "/api/pair/"+start.Secret, "", nil)); st.State != "waiting" {
		t.Fatalf("%+v", st)
	}
	adult, _ := w.screen(w.sam.ID)
	if rec := w.do("POST", "/api/pair/approve", adult, PairApprove{Code: start.Code}); rec.Code != 204 {
		t.Fatalf("approve: %d %s", rec.Code, rec.Body)
	}
	rec := w.do("GET", "/api/pair/"+start.Secret, "", nil)
	if st := decode[PairState](t, rec); st.State != "approved" {
		t.Fatalf("%+v", st)
	}
	b := decode[Boot](t, w.do("GET", "/api/boot", cookieOf(t, rec.Result().Header).Value, nil))
	if b.State != "pick-profile" || b.Screen.Name != "Living room TV" {
		t.Fatalf("%+v", b)
	}
	if st := decode[PairState](t, w.do("GET", "/api/pair/"+start.Secret, "", nil)); st.State != "expired" {
		t.Fatalf("a code worked twice: %+v", st)
	}
}

// The screen that always comes first: a grown-up says so as it is let in, or later; it travels with whoever
// plays something there.
func TestAScreenThatComesFirst(t *testing.T) {
	w := newWorld(t, false)
	start := decode[PairStart](t, w.do("POST", "/api/pair", "", SignInRequest{Screen: "Living room TV", Kind: "tv"}))
	adult, _ := w.screen(w.sam.ID)
	if rec := w.do("POST", "/api/pair/approve", adult, PairApprove{Code: start.Code, First: true}); rec.Code != 204 {
		t.Fatalf("approve: %d %s", rec.Code, rec.Body)
	}
	tv := cookieOf(t, w.do("GET", "/api/pair/"+start.Secret, "", nil).Result().Header).Value
	b := decode[Boot](t, w.do("GET", "/api/boot", tv, nil))
	if !b.Screen.First {
		t.Fatalf("%+v", b.Screen)
	}
	first := func(list []Screen) bool {
		i := slices.IndexFunc(list, func(s Screen) bool { return s.ID == b.Screen.ID })
		return i >= 0 && list[i].First
	}
	if !first(decode[[]Screen](t, w.do("GET", "/api/screens", adult, nil))) {
		t.Error("not in the list of screens")
	}
	path, yes, no := "/api/screens/"+b.Screen.ID, true, false
	if !first(decode[[]Screen](t, w.do("PUT", path, adult, ScreenEdit{Name: "Den TV"}))) {
		t.Error("a new name took it away")
	}
	if first(decode[[]Screen](t, w.do("PUT", path, adult, ScreenEdit{First: &no}))) || !first(decode[[]Screen](t, w.do("PUT", path, adult, ScreenEdit{First: &yes}))) {
		t.Error("not as it was set")
	}
	kid, kids := w.screen(w.mila.ID)
	want(t, w.do("PUT", "/api/screens/"+kids.ID, kid, ScreenEdit{First: &yes}), 403, "adult_needed")
	want(t, w.do("PUT", path, adult, ScreenEdit{Trust: "kid", First: &yes}), 409, "kids_screen")
	if first(decode[[]Screen](t, w.do("PUT", path, adult, ScreenEdit{Trust: "kid"}))) {
		t.Error("a kid's screen comes first")
	}
}

// "Bring it here" stops the other screen by remote control before asking for the line.
// A child cannot use that to end the TV's picture even when it was left on their profile.
func TestAChildCannotDriveAnotherScreenThatComesFirst(t *testing.T) {
	w := newWorld(t, false)
	adult, _ := w.screen(w.sam.ID)
	kid, _ := w.screen(w.mila.ID)
	_, tv := w.screen(w.mila.ID)
	path := "/api/screens/" + tv.ID
	yes := true
	decode[[]Screen](t, w.do("PUT", path, adult, ScreenEdit{First: &yes}))
	sub, _, _, _, _ := w.s.hub.subscribe(tv.ID, w.mila.ID, false, "")
	for _, c := range []Command{{Do: "stop"}, {Do: "play", Target: &Target{Key: "c:us:toons"}}} {
		want(t, w.do("POST", path+"/command", kid, c), 403, "adult_needed")
	}
	if got := queued(sub); got != "" {
		t.Errorf("the TV received %q", got)
	}
	if got := w.do("POST", path+"/command", adult, Command{Do: "stop"}); got.Code != 204 {
		t.Fatalf("adult remote control: %d", got.Code)
	}
}

// Whose box is at an address, and when an address tells nothing (docs/LINE.md, "Two apps on one TV").
func TestWhichBoxAScreenIsOn(t *testing.T) {
	w := newWorld(t, false, func(_ *Config, o *auth.Options) {
		o.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("192.168.1.2/32")}
	})
	var seen model.Viewer
	w.s.handlers["GET /api/line"] = func(rw http.ResponseWriter, _ *http.Request, who Who) error {
		seen = who.Viewer()
		NoContent(rw)
		return nil
	}
	at := func(token, from string, headers ...string) string {
		t.Helper()
		req := w.request("GET", "/api/line", token, nil)
		req.RemoteAddr = from + ":5000"
		for i := 0; i < len(headers); i += 2 {
			req.Header.Set(headers[i], headers[i+1])
		}
		if rec := w.send(req); rec.Code != 204 {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		return seen.Addr
	}
	now := time.Now()
	w.s.now = func() time.Time { return now }
	tv, _ := w.screen(w.sam.ID)
	phone, phones := w.screen(w.sam.ID)
	for _, c := range [][]string{
		{"192.168.1.20", "192.168.1.20"},
		{"192.168.1.21", "192.168.1.2", "X-Forwarded-For", "192.168.1.21"}, // through a proxy we know
		{"", "192.168.1.3", "X-Forwarded-For", "192.168.1.22"},             // and through one we don't
		{"", "203.0.113.9"},
		{"", "127.0.0.1"},
	} {
		if got := at(tv, c[1], c[2:]...); got != c[0] {
			t.Errorf("from %v: %q", c[1:], got)
		}
	}
	// The whole house behind one address.
	at(phone, "172.18.0.1")
	if got := at(tv, "172.18.0.1"); got != "" {
		t.Errorf("one address for two screens tells them apart: %q", got)
	}
	now = now.Add(boxFor)
	if got := at(tv, "172.18.0.1"); got == "" {
		t.Error("a screen that was there days ago still counts")
	}
	at(phone, "172.18.0.1")
	w.s.gone(phones.ID)
	if got := at(tv, "172.18.0.1"); got == "" {
		t.Error("a screen that signed out still counts")
	}
}

func TestOnlyAllowedHostsOriginsAndJSON(t *testing.T) {
	w := newWorld(t, false, func(c *Config, _ *auth.Options) {
		c.Hosts = []string{"tv.example.net"}
		c.PublicURL = mustURL("https://lamp.example.org")
	})
	tok, _ := w.screen(w.sam.ID)
	for host, ok := range map[string]bool{
		"tallylamp.local": true, "tallylamp": true, "192.168.1.5:9292": true, "[::1]:9292": true, "100.101.1.2": true,
		"tv.example.net": true, "lamp.example.org": true, "nas.lan": true,
		"evil.example.com": false, "8.8.8.8": false, "192.168.1.5.evil.com": false, "": false,
	} {
		r := w.request("GET", "/api/health", "", nil)
		r.Host = host
		rec := w.send(r)
		if (rec.Code == 200) != ok {
			t.Errorf("host %q: %d", host, rec.Code)
		}
	}
	for name, c := range map[string]struct {
		origin, fetchSite, host string
		ok                      bool
	}{
		"same":                 {"http://tallylamp.local", "", "tallylamp.local", true},
		"default port":         {"http://tallylamp.local:80", "", "tallylamp.local", true},
		"public address":       {"https://lamp.example.org", "", "tallylamp.local", true},
		"browser says same":    {"", "same-origin", "tallylamp.local", true},
		"another site":         {"https://evil.example.com", "", "tallylamp.local", false},
		"another port":         {"http://tallylamp.local:8080", "", "tallylamp.local", false},
		"another house device": {"http://192.168.1.50", "", "tallylamp.local", false},
		"public over http":     {"http://lamp.example.org", "", "tallylamp.local", false},
		"sandboxed":            {"null", "", "tallylamp.local", false},
		"says nothing":         {"", "", "tallylamp.local", false},
		"cross-site, unnamed":  {"", "cross-site", "tallylamp.local", false},
	} {
		r := w.request("PUT", "/api/favorites/c:us:toons", tok, nil)
		r.Header.Del("Origin")
		r.Host = c.host
		if c.origin != "" {
			r.Header.Set("Origin", c.origin)
		}
		if c.fetchSite != "" {
			r.Header.Set("Sec-Fetch-Site", c.fetchSite)
		}
		rec := w.send(r)
		if (rec.Code == 204) != c.ok {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	for _, ct := range []string{"", "text/plain", "application/x-www-form-urlencoded", "multipart/form-data; boundary=x"} {
		r := w.request("PUT", "/api/favorites", tok, `{"keys":[]}`)
		r.Header.Set("Content-Type", ct)
		want(t, w.send(r), 415, "not_json")
	}
	want(t, w.do("PUT", "/api/favorites", tok, `{"keys":[]} {}`), 400, "bad_request")
	want(t, w.do("PUT", "/api/favorites", tok, `{"keys":["`+strings.Repeat("a", maxBody)+`"]}`), 413, "too_big")

	rec := w.do("GET", "/", "", nil)
	csp := rec.Header().Get("Content-Security-Policy")
	for _, part := range []string{"default-src 'none'", "script-src 'self';", "media-src 'self' blob: data:", "worker-src 'self' blob:", "frame-ancestors 'none'"} {
		if !strings.Contains(csp, part) {
			t.Errorf("CSP lacks %q: %s", part, csp)
		}
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("Referrer-Policy") != "no-referrer" || rec.Header().Get("X-Request-Id") == "" {
		t.Errorf("headers: %v", rec.Header())
	}
}

func TestBasePathWebAppAndCaching(t *testing.T) {
	w := newWorld(t, false, func(c *Config, _ *auth.Options) { c.BasePath = "/tv/" })
	if rec := w.do("GET", "/tv", "", nil); rec.Code != 308 || rec.Header().Get("Location") != "/tv/" {
		t.Fatalf("/tv: %d %v", rec.Code, rec.Header())
	}
	if rec := w.do("GET", "/api/health", "", nil); rec.Code != 404 {
		t.Fatalf("outside the base path: %d", rec.Code)
	}
	for _, page := range []string{"/tv/", "/tv/guide/sports", "/tv/index.html"} {
		rec := w.do("GET", page, "", nil)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), `<head><base href="/tv/">`) || rec.Header().Get("Cache-Control") != "no-cache" {
			t.Fatalf("%s: %d %s", page, rec.Code, rec.Body)
		}
	}
	want(t, w.do("GET", "/tv/assets/gone.js", "", nil), 404, "not_found")
	if rec := w.do("GET", "/tv/assets/gone", "", nil); strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Fatal("the fallback page would be cached for a year")
	}
	want(t, w.do("GET", "/tv/api/nothing", "", nil), 404, "no_such_route")
	want(t, w.do("POST", "/tv/api/boot", "", nil), 404, "no_such_route")

	r := w.request("GET", "/tv/assets/app-1a2.js", "", nil)
	r.Header.Set("Accept-Encoding", "br, gzip")
	rec := w.send(r)
	if rec.Header().Get("Content-Encoding") != "gzip" || !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("asset: %v", rec.Header())
	}
	z, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := io.ReadAll(z); err != nil || !strings.HasPrefix(string(b), "console.log") {
		t.Fatalf("asset body: %v", err)
	}
	r.Header.Set("If-None-Match", rec.Header().Get("ETag"))
	if again := w.send(r); again.Code != 304 || again.Body.Len() != 0 {
		t.Fatalf("revalidation: %d", again.Code)
	}

	tok, _ := w.screen(w.sam.ID)
	first := w.do("GET", "/tv/api/prefs", tok, nil)
	r = w.request("GET", "/tv/api/prefs", tok, nil)
	r.Header.Set("If-None-Match", first.Header().Get("ETag"))
	if rec := w.send(r); first.Header().Get("ETag") == "" || rec.Code != 304 {
		t.Fatalf("JSON revalidation: %d %q", rec.Code, first.Header().Get("ETag"))
	}
}

func TestAPersonsThings(t *testing.T) {
	w := newWorld(t, false)
	tok, _ := w.screen(w.sam.ID)
	ok := func(method, path string, body any) {
		t.Helper()
		if rec := w.do(method, path, tok, body); rec.Code != 204 {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body)
		}
	}
	ok("PUT", "/api/favorites/c:us:latest", nil)
	ok("PUT", "/api/favorites/c:us:toons", nil)
	ok("PUT", "/api/favorites", KeyOrder{Keys: []string{"c:us:toons", "c:us:latest"}})
	favs, err := w.st.Favorites(ctx, w.sam.ID)
	if err != nil || len(favs) != 2 || favs[0].Key != "c:us:toons" || favs[1].Snap.Title != "Late Night" || favs[1].Snap.Sources[0] != "live:2" {
		t.Fatalf("favorites: %+v %v", favs, err)
	}
	// Keys with slashes work encoded and plain.
	ok("PUT", "/api/seen/s:show-2020%2F1%2F2", nil)
	ok("PUT", "/api/seen/s:show-2020/1/3", nil)
	marks, err := w.st.SeenMarks(ctx, w.sam.ID)
	if err != nil || !marks["s:show-2020/1/2"].Seen || !marks["s:show-2020/1/3"].Seen {
		t.Fatalf("marks: %v %v", marks, err)
	}
	ok("PUT", "/api/hidden/group:US%20%7C%20NEWS%2FTALK", nil)
	hidden, err := w.st.Hidden(ctx, w.sam.ID)
	if err != nil || len(hidden) != 1 || hidden[0].Key != "group:US | NEWS/TALK" {
		t.Fatalf("hidden: %+v %v", hidden, err)
	}
	ok("PUT", "/api/follows/t:nhl:new-york-rangers", nil)
	teams, err := w.st.Follows(ctx, w.sam.ID)
	if err != nil || teams[0].Snap.Title != "New York Rangers" {
		t.Fatalf("teams: %+v %v", teams, err)
	}
	want(t, w.do("PUT", "/api/favorites/m:dune-2021", tok, nil), 400, "bad_request")
	want(t, w.do("PUT", "/api/watchlist/s:show-2020", tok, nil), 204, "")
	want(t, w.do("PUT", "/api/favorites/c:%00", tok, nil), 400, "bad_request")
	ok("PUT", "/api/taste/m:dune-2021", TasteChoice{Verdict: "more"})
	ok("PUT", "/api/taste/m:dune-2021", TasteChoice{Verdict: "less"}) // the last one counts
	said, err := w.st.Verdicts(ctx, w.sam.ID)
	if err != nil || len(said) != 1 || !said[0].Less {
		t.Fatalf("verdicts: %+v %v", said, err)
	}
	want(t, w.do("PUT", "/api/taste/m:dune-2021", tok, TasteChoice{Verdict: "maybe"}), 400, "bad_request")
	want(t, w.do("PUT", "/api/taste/s:show-2020/1/2", tok, TasteChoice{Verdict: "less"}), 400, "bad_request")
	want(t, w.do("PUT", "/api/taste/c:us:toons", tok, TasteChoice{Verdict: "less"}), 400, "bad_request")
	ok("DELETE", "/api/taste", nil)
	if said, err = w.st.Verdicts(ctx, w.sam.ID); err != nil || len(said) != 0 {
		t.Fatalf("verdicts after forgetting them: %+v %v", said, err)
	}

	list := decode[Scope](t, w.do("POST", "/api/lists", tok, ListRequest{Name: " News ", Keys: []string{"c:us:latest", "c:us:latest"}}))
	if list.Name != "News" || list.Count != 1 || list.Kind != "personal" {
		t.Fatalf("list: %+v", list)
	}
	decode[Scope](t, w.do("PUT", "/api/lists/"+list.ID, tok, ListRequest{Name: "Mine", Keys: []string{"c:us:toons"}}))
	if got := decode[[]Scope](t, w.do("GET", "/api/lists", tok, nil)); len(got) != 1 || got[0].Name != "Mine" || !slices.Equal(got[0].Keys, []string{"c:us:toons"}) {
		t.Fatalf("lists: %+v", got)
	}
	// A game is on no channel until it starts: its reminder names the event.
	soon := time.Now().Add(time.Hour).Unix()
	ok("PUT", "/api/reminders/e:20261222:devils-rangers", ReminderRequest{Channel: "e:20261222:devils-rangers", Start: soon, Title: "Devils at Rangers", Before: 5})
	want(t, w.do("PUT", "/api/reminders/x", tok, ReminderRequest{Channel: "m:dune-2021", Start: soon, Title: "Dune"}), 400, "bad_request")
	// Another person can't reach it.
	kid, _ := w.screen(w.mila.ID)
	want(t, w.do("DELETE", "/api/lists/"+list.ID, kid, nil), 404, "not_found")
	ok("DELETE", "/api/lists/"+list.ID, nil)

	if err := w.st.AddWatched(ctx, w.sam.ID, store.Watched{Key: "c:us:toons", Secs: 100, Place: "Den", Snap: store.Snap{Title: "old"}}); err != nil {
		t.Fatal(err)
	}
	h := decode[History](t, w.do("GET", "/api/history", tok, nil))
	if len(h.Items) != 1 || h.Items[0].Card.Title != "Toons" || h.Items[0].Card.Play.Key != "c:us:toons" || h.Items[0].Where != "Den" {
		t.Fatalf("history: %+v", h)
	}
	ok("DELETE", fmt.Sprintf("/api/history/%d", h.Items[0].ID), nil)

	p := decode[Prefs](t, w.do("PUT", "/api/prefs", tok, `{"theme":"black"}`))
	if p.Theme != "black" || p.SkipBack != 10 || !p.AutoNext {
		t.Fatalf("a partial change lost values: %+v", p)
	}
	want(t, w.do("PUT", "/api/prefs", tok, `{"skipAhead":100000}`), 400, "bad_request")
}

// T4 beyond the gate: what a child can name, drive and read.
func TestAChildStaysInside(t *testing.T) {
	w := newWorld(t, false)
	kid, kidScreen := w.screen(w.mila.ID)
	adult, adultScreen := w.screen(w.sam.ID)

	want(t, w.do("PUT", "/api/favorites/c:us:latest", kid, nil), 404, "not_found")
	want(t, w.do("POST", "/api/lists", kid, ListRequest{Name: "x", Keys: []string{"c:us:latest"}}), 404, "not_found")
	if rec := w.do("PUT", "/api/favorites/c:us:toons", kid, nil); rec.Code != 204 {
		t.Fatalf("a child's own channel: %d %s", rec.Code, rec.Body)
	}
	// From a shared screen, the adult profile needs its PIN.
	want(t, w.do("POST", "/api/profile", kid, SelectProfile{ID: w.sam.ID}), 403, "pin_needed")
	want(t, w.do("POST", "/api/profile", kid, SelectProfile{ID: w.sam.ID, PIN: "0000"}), 403, "wrong_pin")

	want(t, w.do("POST", "/api/screens/"+adultScreen.ID+"/command", kid, Command{Do: "stop"}), 403, "adult_needed")
	want(t, w.do("POST", "/api/screens/"+kidScreen.ID+"/command", kid, Command{Do: "play", Target: &Target{Key: "c:us:latest"}}), 404, "not_found")
	// Its own screen, but nothing is listening.
	want(t, w.do("POST", "/api/screens/"+kidScreen.ID+"/command", kid, Command{Do: "pause"}), 409, "screen_offline")

	w.s.parts.Playing = playing{adultScreen.ID: "c:us:latest"}
	for tok, sees := range map[string]bool{kid: false, adult: true} {
		for _, s := range decode[[]Screen](t, w.do("GET", "/api/screens", tok, nil)) {
			if s.ID == adultScreen.ID && (s.Playing != nil) != sees {
				t.Errorf("playing shown=%v, want %v", s.Playing != nil, sees)
			}
		}
	}

	for _, e := range []store.LineEntry{{What: "Cartoons", Key: "c:us:toons"}, {What: "Late", Key: "c:us:latest"}, {What: "Grown-up film", Adult: true}} {
		if _, err := w.st.LogLine(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	// What an adult-turned-child saved earlier is not shown back to them.
	for _, key := range []string{"c:us:toons", "c:us:latest"} {
		if err := w.st.AddWatched(ctx, w.mila.ID, store.Watched{Key: key, Secs: 60, Snap: store.Snap{Title: "Earlier"}}); err != nil {
			t.Fatal(err)
		}
	}
	if h := decode[History](t, w.do("GET", "/api/history", kid, nil)); len(h.Items) != 1 || h.Items[0].Card.Key != "c:us:toons" {
		t.Errorf("a child's history: %+v", h)
	}

	want(t, w.do("GET", "/api/line/log", kid, nil), 403, "adult_needed") // it is about them, not for them
	if got := decode[LineLog](t, w.do("GET", "/api/line/log", adult, nil)); len(got.Entries) != 3 {
		t.Errorf("an adult's house log: %+v", got)
	}
}

func TestTheHousePasswordIsChanged(t *testing.T) {
	w := newWorld(t, false)
	sam, _ := w.screen(w.sam.ID)
	sofa, _ := w.screen(w.sam.ID)
	kid, _ := w.screen(w.mila.ID)
	change := func(old, now string, out bool) *httptest.ResponseRecorder {
		return w.do("POST", "/api/house/password", sam, PasswordChange{Old: old, New: now, SignOut: out})
	}
	want(t, w.do("POST", "/api/house/password", kid, PasswordChange{Old: housePass, New: "long enough"}), 403, "adult_needed")
	want(t, change("not this one", "long enough", false), 401, "bad_password")
	want(t, change(housePass, "short", false), 400, "weak_password")
	if got := decode[PasswordChanged](t, change(housePass, "a second password", false)); got.SignedOut != 0 {
		t.Errorf("%+v", got)
	}
	want(t, w.do("GET", "/api/line/log", sofa, nil), 200, "")
	want(t, change(housePass, "long enough", false), 401, "bad_password")
	// Somebody who had a screen may have made a key on it, which would let them in for good.
	var key AccessToken
	if rec := w.do("POST", "/api/tokens", sofa, AccessToken{Name: "Home Assistant", Scope: "control"}); json.Unmarshal(rec.Body.Bytes(), &key) != nil || key.Secret == "" {
		t.Fatalf("making a key: %d %s", rec.Code, rec.Body)
	}
	look := func() *httptest.ResponseRecorder {
		r := w.request("GET", "/api/state", "", nil)
		r.Header.Set("Authorization", "Bearer "+key.Secret)
		return w.send(r)
	}
	want(t, look(), 200, "")
	if got := decode[PasswordChanged](t, change("a second password", "a third password", true)); got.SignedOut != 2 || got.Keys != 1 {
		t.Errorf("%+v", got)
	}
	want(t, look(), 401, "token_needed")
	want(t, w.do("GET", "/api/line/log", sofa, nil), 401, "signin_needed")
	want(t, w.do("GET", "/api/line/log", sam, nil), 200, "")
	for range 6 {
		change("not this one", "long enough", false)
	}
	want(t, change("a third password", "long enough", false), 429, "slow_down")
}

type playing map[string]string

func (p playing) Playing(screen string) *Card {
	if key := p[screen]; key != "" {
		return &Card{Key: key, Title: "On now"}
	}
	return nil
}

func TestRegroupChecksTheRow(t *testing.T) {
	calls := 0
	w := newWorld(t, false, func(c *Config, _ *auth.Options) { c.Parts.Regrouped = func() { calls++ } })
	tok, _ := w.screen(w.sam.ID)
	for _, bad := range []Regroup{{Source: "live:1", Verb: "apart"}, {Source: "movie:../x", Verb: "apart"}, {Source: "movie:1", Verb: "delete"}, {Source: "movie:1", Verb: "join"}} {
		want(t, w.do("POST", "/api/titles/regroup", tok, bad), 400, "bad_request")
	}
	if rec := w.do("POST", "/api/titles/regroup", tok, Regroup{Source: "movie:1", Verb: "join", Key: "m:x-2000"}); rec.Code != 204 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	got, err := w.st.Regroups(ctx)
	if err != nil || len(got) != 1 || got[0].Key != "m:x-2000" || calls != 1 {
		t.Fatalf("%+v %v calls=%d", got, err, calls)
	}
}

func TestRemindersAreListedWhileTheyMatter(t *testing.T) {
	w := newWorld(t, false)
	tok, _ := w.screen(w.sam.ID)
	start := time.Now().Add(time.Hour).Unix()
	for key, in := range map[string]ReminderRequest{
		"c:us:toons@1": {Channel: "c:us:toons", Start: start, Title: "Quiz", Before: 5},
		"e:game":       {Channel: "e:game", Start: start + 60, Title: "Game", Before: 5},
		"c:us:toons@2": {Channel: "c:us:toons", Start: start - 3660, Title: "Begun", Before: 5},
	} {
		if rec := w.do("PUT", "/api/reminders/"+key, tok, in); rec.Code != 204 {
			t.Fatalf("%s: %d %s", key, rec.Code, rec.Body)
		}
	}
	var got []Reminder
	rec := w.do("GET", "/api/reminders", tok, nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || len(got) != 2 || got[0].Key != "c:us:toons@1" || got[1].Channel != "e:game" {
		t.Fatalf("%v %+v", err, got)
	}
}

func TestChosenVariant(t *testing.T) {
	w := newWorld(t, false)
	tok, _ := w.screen(w.sam.ID)
	for _, bad := range []FirstVariant{{Source: "movie:1"}, {Source: "live:x"}, {Source: "live:2"}, {}} {
		want(t, w.do("PUT", "/api/channels/c:us:toons/first", tok, bad), 400, "bad_request")
	}
	if rec := w.do("PUT", "/api/channels/c:us:toons/first", tok, FirstVariant{Source: "live:1"}); rec.Code != 204 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if got, err := w.st.FirstVariants(ctx); err != nil || len(got) != 1 || got["c:us:toons"] != "live:1" {
		t.Fatalf("%v %v", got, err)
	}
	w.do("DELETE", "/api/channels/c:us:toons/first", tok, nil)
	if got, err := w.st.FirstVariants(ctx); err != nil || len(got) != 0 {
		t.Fatalf("%v %v", got, err)
	}
}
