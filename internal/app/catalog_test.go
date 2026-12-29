package app

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/auth"
	"github.com/Exploitacious/tallylamp/internal/catalog/catalogtest"
	"github.com/Exploitacious/tallylamp/internal/store"
)

var ctx = context.Background()

const enginePass = "canary-engine-password"

// kidsHouse is a server over a small catalog, with an adult, two kids and a TV.
type kidsHouse struct {
	t      *testing.T
	app    *App
	srv    http.Handler
	c      *Catalog
	st     *store.Store
	e      *catalogtest.Engine
	tokens map[string]string
	ids    map[string]string
}

// more adds rows before the lists are read.
func newKidsHouse(t *testing.T, more ...func(*catalogtest.Engine)) *kidsHouse {
	t.Helper()
	log := slog.New(slog.DiscardHandler)
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "lamp.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	h := &kidsHouse{t: t, st: st, e: catalogtest.New(), tokens: map[string]string{}, ids: map[string]string{}}
	now := time.Now()
	// Everything a kid must not hear of has "Forbidden" in its name, what only an
	// adult may ask for has "Unspeakable".
	h.e.Channel("USA | NEWS", "US - FORBIDDEN NEWS HD", 2)
	h.e.Channel("USA | KIDS", "US - HARBOR TOONS HD", 0)
	h.e.Channel("XXX | FOR ADULTS", "US - UNSPEAKABLE TV HD", 0)
	h.e.Channel("USA | ESPN PLUS", "US - ESPN+ 001 : FORBIDDEN CUP FINAL "+strings.ToUpper(now.In(time.UTC).Format("Jan 2"))+" – "+now.UTC().Format("3:04 PM")+" UK", 0)
	h.e.Program(1, "Forbidden Evening", now.Add(-time.Hour), now.Add(time.Hour))
	h.e.Program(2, "Harbor Pups", now.Add(-time.Hour), now.Add(time.Hour))
	// Later on the same channel: something rated for adults, and a cartoon that is known.
	h.e.Entry(2, "Forbidden Toon", `<sub-title>Forbidden</sub-title><rating system="VCHIP"><value>TV-MA</value></rating>`, now.Add(time.Hour), now.Add(2*time.Hour))
	h.e.Program(2, "Rick and Morty", now.Add(2*time.Hour), now.Add(3*time.Hour))
	h.e.Movie("VOD | EN - THRILLER & HORROR", "EN - The Forbidden Lantern - 2026", 2026, 8, now)
	h.e.Movie("VOD | EN - KIDS & FAMILY", "EN - Harbor Pups at Sea - 2026", 2026, 8, now)
	h.e.Movie("XXX | FOR ADULTS", "EN - Unspeakable Lantern - 2026", 2026, 8, now)
	h.e.Show("SERIES | EN - DRAMA", "EN - Forbidden Floor", "Crime", 2)
	h.e.Show("SERIES | EN - KIDS", "EN - Harbor School", "Kids", 2)
	for _, add := range more {
		add(h.e)
	}

	au := auth.New(st, auth.Options{Params: &auth.Params{Time: 1, Memory: 64, Threads: 1}})
	sam, err := au.Setup(ctx, "canary-house-password", "Sam", store.Source{URL: "http://engine.test", Username: "viewer", Password: enginePass})
	if err != nil {
		t.Fatal(err)
	}
	pin := "1234"
	if _, err := au.SaveProfile(ctx, sam.ID, auth.ProfileEdit{Name: "Sam", Kind: store.Adult, PIN: &pin}); err != nil {
		t.Fatal(err)
	}
	h.ids["sam"] = sam.ID
	for name, sees := range map[string]string{"mila": store.SeesKids, "theo": store.SeesFamily} {
		p, err := au.SaveProfile(ctx, "", auth.ProfileEdit{Name: name, Kind: store.Kid, Sees: sees})
		if err != nil {
			t.Fatal(err)
		}
		h.ids[name] = p.ID
	}
	for name, id := range h.ids {
		if h.tokens[name], _, err = au.NewSession(ctx, "Screen of "+name, "desktop", store.TrustShared, id); err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	if h.app, err = New(ctx, Config{Store: st, Auth: au, Log: log, DataDir: dir, MediaDir: filepath.Join(dir, "media"), BasePath: "/", Version: "test"}); err != nil {
		t.Fatal(err)
	}
	h.srv, h.c = h.app, h.app.Catalog
	t.Cleanup(func() { h.app.Close() })
	if err := h.c.Connect(ctx, "http://engine.test", h.e); err != nil { // these rows instead of a real engine's
		t.Fatal(err)
	}
	run, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { h.app.Run(run); close(done) }()
	t.Cleanup(func() { stop(); <-done })
	h.until("the catalog", func() bool { return h.c.Status().State == "ready" })
	for _, s := range []string{"s:forbidden-floor-2020", "s:harbor-school-2020"} {
		if _, err := h.c.Playable().Episodes(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	return h
}

func (h *kidsHouse) until(what string, is func() bool) {
	h.t.Helper()
	for end := time.Now().Add(20 * time.Second); !is(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			h.t.Fatalf("%s never came", what)
		}
	}
}

func (h *kidsHouse) do(method, path, who, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.RemoteAddr, r.Host = "192.168.1.20:5000", "tallylamp.local"
	r.Header.Set("Origin", "http://tallylamp.local")
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	r.AddCookie(&http.Cookie{Name: auth.CookieName, Value: h.tokens[who]})
	rec := httptest.NewRecorder()
	h.srv.ServeHTTP(rec, r)
	return rec
}

// every asks each route this side answers for each thing there is.
func every() []string {
	out := []string{"/api/history?playable=1", "/api/logs", "/api/boot?with=home", "/api/home", "/api/scopes", "/api/hidden", "/api/library", "/api/history", "/api/shelves/films", "/api/shelves/shows",
		"/api/browse/films?lang=any", "/api/browse/shows?lang=any", "/api/browse/films?genre=adult", "/api/browse/films?sort=title&q=lantern", "/api/tune?n=1", "/api/tune?n=2", "/api/tune?n=3"}
	for _, when := range []string{"now", "today", "week", "undated"} {
		out = append(out, "/api/events?when="+when)
	}
	for _, s := range []string{"fav", "mine", "local", "all", "news", "kids", "country:us", "group:USA%20%7C%20NEWS", "group:XXX%20%7C%20FOR%20ADULTS", "hidden"} {
		out = append(out, "/api/guide?scope="+s, "/api/guide?q=forbidden&scope="+s, "/api/guide?all=1&sort=watched&scope="+s, "/api/guide/sync?hours=48&all=1&scope="+s,
			"/api/guide/place?all=1&channel=c:us:forbidden-news&scope="+s, "/api/guide/place?all=1&channel=c:us:unspeakable-tv&scope="+s, "/api/guide/place?all=1&number=1&scope="+s)
	}
	for _, q := range []string{"forbidden", "unspeakable", "harbor", "f", "un", "lantern", "forbiden", "cup"} {
		out = append(out, "/api/search?q="+q, "/api/search?all=1&q="+q, "/api/search?kind=channels&q="+q, "/api/search?kind=films&all=1&q="+q, "/api/search?kind=shows&q="+q)
	}
	for _, c := range []string{"c:us:forbidden-news", "c:us:unspeakable-tv", "c:us:espn-plus-1", "c:us:harbor-toons"} {
		out = append(out, "/api/channels/"+c, fmt.Sprintf("/api/channels/%s/program?start=%d", c, time.Now().Unix()))
	}
	for _, t := range []string{"m:the-forbidden-lantern-2026", "m:unspeakable-lantern-2026", "s:forbidden-floor-2020", "m:harbor-pups-at-sea-2026", "s:harbor-school-2020"} {
		out = append(out, "/api/titles/"+t)
	}
	return out
}

// T4: whatever a kid asks, on whatever route, nothing outside their reach is named;
// and an adult meets adult titles only by asking for them. T3: no answer carries
// where the engine is or where its pictures are.
func TestNothingOutOfReachIsNamed(t *testing.T) {
	h := newKidsHouse(t)
	// A grown-up's leavings on a kid's profile: it was an adult's before.
	for _, key := range []string{"c:us:forbidden-news", "c:us:harbor-toons"} {
		if err := h.st.AddFavorite(ctx, h.ids["mila"], key, store.Snap{Title: key}); err != nil {
			t.Fatal(err)
		}
	}
	for _, key := range []string{"c:us:forbidden-news", "group:XXX | FOR ADULTS"} {
		if err := h.st.Hide(ctx, h.ids["mila"], key, store.Snap{Title: "Forbidden"}); err != nil {
			t.Fatal(err)
		}
	}
	for _, key := range []string{"m:the-forbidden-lantern-2026", "s:forbidden-floor-2020/1/1"} {
		if _, err := h.st.SaveProgress(ctx, h.ids["mila"], store.Progress{Key: key, Pos: 100, Dur: 1000, Snap: store.Snap{Title: "Forbidden", Kind: "film"}}); err != nil {
			t.Fatal(err)
		}
		if err := h.st.AddWatched(ctx, h.ids["mila"], store.Watched{Key: key, Secs: 900, Snap: store.Snap{Title: "Forbidden"}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.st.AddWatch(ctx, h.ids["mila"], "m:the-forbidden-lantern-2026", store.Snap{Title: "Forbidden"}); err != nil {
		t.Fatal(err)
	}
	// And on every screen, which is what it opens on: they watched these there.
	screens, err := h.st.Devices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range screens {
		for _, key := range []string{"c:us:harbor-toons", "c:us:forbidden-news"} {
			if err := h.st.SaveScreenChannel(ctx, d.ID, key, time.Now()); err != nil {
				t.Fatal(err)
			}
		}
	}
	named := map[string]int{}
	for _, path := range every() {
		for who, words := range map[string][]string{"mila": {"forbidden", "unspeakable", "for adults", "rick and morty"}, "theo": {"unspeakable", "for adults"}, "sam": {"unspeakable"}} {
			rec := h.do("GET", path, who, "")
			if rec.Code == http.StatusInternalServerError || rec.Code == http.StatusNotImplemented {
				t.Fatalf("%s as %s: %d %s", path, who, rec.Code, rec.Body)
			}
			body := strings.ToLower(rec.Body.String())
			if strings.Contains(body, "engine.test") || strings.Contains(body, enginePass) {
				t.Errorf("%s as %s says where the engine is", path, who)
			}
			for _, w := range []string{"forbidden", "harbor"} {
				if strings.Contains(body, w) {
					named[who+" "+w]++
				}
			}
			// They may see their own words again, and an adult what they asked for.
			var r api.Results
			if strings.HasPrefix(path, "/api/search") && json.Unmarshal(rec.Body.Bytes(), &r) == nil {
				body = strings.Replace(body, `"query":"`+r.Query+`"`, "", 1)
			}
			asked := strings.Contains(path, "adult") || strings.Contains(path, "ADULTS") || strings.Contains(path, "unspeakable") || path == "/api/scopes"
			for _, w := range words {
				if strings.Contains(body, w) && !(who == "sam" && asked) {
					t.Errorf("%s as %s names something %s: %.300s", path, who, w, rec.Body)
				}
			}
		}
	}
	if named["sam forbidden"] < 10 || named["theo forbidden"] < 10 || named["mila harbor"] < 5 {
		t.Errorf("the check proves nothing, too little was shown: %v", named)
	}
	for _, c := range []struct {
		who, key string
		want     bool
	}{{"mila", "c:us:forbidden-news", false}, {"mila", "c:us:harbor-toons", true}, {"mila", "s:harbor-school-2020/1/1", true}, {"mila", "s:forbidden-floor-2020/1/1", false},
		{"mila", "e:20261223:unknown", false}, {"theo", "c:us:forbidden-news", true}, {"theo", "m:unspeakable-lantern-2026", false}, {"sam", "m:unspeakable-lantern-2026", true}, {"", "c:us:harbor-toons", false}} {
		if got := h.c.Playable().Allowed(h.ids[c.who], c.key); got != c.want {
			t.Errorf("%q may play %s: %v", c.who, c.key, got)
		}
	}
	for hours, want := range map[time.Duration]bool{0: true, 90 * time.Minute: false, 150 * time.Minute: false, 200 * time.Minute: true} {
		if got, until := h.c.Playable().OpenAt(h.ids["mila"], "c:us:harbor-toons", time.Now().Add(hours)); got != want || hours == 90*time.Minute && !until.IsZero() {
			t.Errorf("a kid may open the kids' channel in %v: %v until %v", hours, got, until)
		}
	}
	if ok, _ := h.c.Playable().OpenAt(h.ids["theo"], "c:us:harbor-toons", time.Now().Add(150*time.Minute)); !ok {
		t.Error("an older kid may not watch a cartoon nobody rated")
	}
	// A jump finds, over HTTP, the row the pages have the channel on; a child is not told of others.
	var window api.GuideWindow
	if err := json.Unmarshal(h.do("GET", "/api/guide?scope=all&sort=name", "sam", "").Body.Bytes(), &window); err != nil || len(window.Channels) < 2 {
		t.Fatalf("a list to jump into: %v, %d channels", err, len(window.Channels))
	}
	second := window.Channels[1]
	for _, how := range []string{"channel=" + second.Key, fmt.Sprintf("number=%d", second.Number)} {
		rec := h.do("GET", "/api/guide/place?scope=all&sort=name&"+how, "sam", "")
		var at api.GuidePlace
		if err := json.Unmarshal(rec.Body.Bytes(), &at); err != nil || rec.Code != http.StatusOK || at.Index != 1 || at.Key != second.Key || at.Version != window.Version {
			t.Errorf("jumping by %s: %d %s", how, rec.Code, rec.Body)
		}
	}
	if rec := h.do("GET", "/api/guide/place?all=1&channel=c:us:forbidden-news", "mila", ""); rec.Code != http.StatusNotFound {
		t.Errorf("a child's jump to the news: %d %s", rec.Code, rec.Body)
	}
	// A kid can't keep what they can't see.
	if rec := h.do("PUT", "/api/favorites/c:us:forbidden-news", "mila", "{}"); rec.Code != http.StatusNotFound {
		t.Errorf("saving: %d", rec.Code)
	}
}

// Settings survive a round trip, a change of language is felt without a new
// reading, and a password never goes to a new address.
func TestTheHousesSettings(t *testing.T) {
	h := newKidsHouse(t)
	reads := h.e.Calls("films")
	var v api.House
	get := func() {
		t.Helper()
		if err := json.Unmarshal(h.do("GET", "/api/house", "sam", "").Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
	}
	get()
	if len(v.LanguagesFound) == 0 || v.Source.URL != "http://engine.test" || v.Source.Password != "" {
		t.Fatalf("house %+v", v)
	}
	for body, want := range map[string]int{
		`{"languages":["fr","en"],"zone":"Europe/Paris","countries":["fr","us"]}`: 200, `{"zone":"Mars/Base"}`: 400, `{"languages":[]}`: 400, `{"reelHours":900}`: 400,
		`{"source":{"url":"http://elsewhere.test","username":"viewer"}}`: 400, `{"source":{"url":"http://engine.test","username":"viewer"}}`: 200,
		`{"names":[{"addr":"192.0.2.7","name":"Living room TV"}]}`: 200,
	} {
		if rec := h.do("PUT", "/api/house", "sam", body); rec.Code != want {
			t.Errorf("%s: %d %s", body, rec.Code, rec.Body)
		}
	}
	get()
	if v.Zone != "Europe/Paris" || strings.Join(v.Countries, " ") != "FR US" || len(v.Names) != 1 {
		t.Errorf("after: %+v", v)
	}
	h.until("the new lineup", func() bool { return h.c.Current().Settings.Zone.String() == "Europe/Paris" })
	if src, _, err := h.st.Source(ctx); err != nil || src.Password != enginePass || src.URL != "http://engine.test" {
		t.Errorf("the connection changed: %v", err)
	}
	if n := h.e.Calls("films"); n != reads {
		t.Errorf("settings cost %d readings", n-reads)
	}
	if rec := h.do("GET", "/api/house", "theo", ""); rec.Code != http.StatusForbidden {
		t.Errorf("a kid reads the settings: %d", rec.Code)
	}
}

// A screen's own choice of when "Still watching?" is asked is one of the hours there are.
func TestAScreensStillWatchingHours(t *testing.T) {
	h := newKidsHouse(t)
	for _, bad := range []string{`9`, `-1`} {
		body := `{"target":{"key":"c:us:harbor-toons"},"caps":{},"still":` + bad + `}`
		if rec := h.do("POST", "/api/play", "sam", body); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "inactivity timer") {
			t.Errorf("still %s: %d %s", bad, rec.Code, rec.Body)
		}
	}
}
