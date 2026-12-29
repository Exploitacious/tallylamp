package app

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/cmd/fakepanel/catalog"
	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/auth"
	"github.com/Exploitacious/tallylamp/internal/catalog/catalogtest"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// Golden answers: what the server really says, kept where the TV app's tests read it
// (android/core, GoldenTest). An app that was installed a year ago meets the server of today, so
// a change of an answer should be seen by whoever makes it, not by who watches TV:
//
//	go test ./internal/app -run Golden          compares
//	go test ./internal/app -run Golden -update  writes them anew
//
// What differs from one run to the next (random ids, the hour, what an ffmpeg makes of a picture)
// is made the same before it is compared.

var update = flag.Bool("update", false, "write the golden answers anew")

const goldenDir = "../../android/core/src/test/resources/golden"

// golden collects the answers of one test.
type golden struct {
	t    *testing.T
	ids  map[string]string // what is random in them, and what stands for it
	seen map[string]bool
	// flat makes times and measures all the same: for answers that go by the real clock.
	flat bool
}

func newGolden(t *testing.T) *golden {
	return &golden{t: t, ids: map[string]string{}, seen: map[string]bool{}}
}

// call names something random.
func (g *golden) call(id, name string) {
	if id != "" {
		g.ids[id] = name
	}
}

func (g *golden) keep(name string, answer []byte) {
	g.t.Helper()
	if g.seen[name] {
		g.t.Fatalf("%s comes twice", name)
	}
	g.seen[name] = true
	for id, is := range g.ids {
		answer = bytes.ReplaceAll(answer, []byte(id), []byte(is))
	}
	var v any
	d := json.NewDecoder(bytes.NewReader(answer))
	d.UseNumber() // as it was written
	if err := d.Decode(&v); err != nil {
		g.t.Fatalf("%s: %v in %.300s", name, err, answer)
	}
	var out bytes.Buffer
	e := json.NewEncoder(&out)
	e.SetEscapeHTML(false)
	e.SetIndent("", "  ")
	if err := e.Encode(g.same("", v)); err != nil {
		g.t.Fatal(err)
	}
	path := filepath.Join(goldenDir, name+".json")
	had, err := os.ReadFile(path)
	if *update {
		if err := os.MkdirAll(goldenDir, 0o755); err != nil {
			g.t.Fatal(err)
		}
		if err := os.WriteFile(path, out.Bytes(), 0o644); err != nil {
			g.t.Fatal(err)
		}
		return
	}
	if err != nil {
		g.t.Errorf("%s: %v (a new one is written with -update)", name, err)
	} else if !bytes.Equal(had, out.Bytes()) {
		g.t.Errorf("%s is not what it was. If that is meant, run this test with -update and look at the difference; an app that is installed has to live with it.\n%s", name, firstDifference(string(had), out.String()))
	}
}

func firstDifference(was, is string) string {
	a, b := strings.Split(was, "\n"), strings.Split(is, "\n")
	for i := range max(len(a), len(b)) {
		if i >= len(a) || i >= len(b) || a[i] != b[i] {
			from := max(0, i-4)
			return fmt.Sprintf("line %d, was:\n%s\nis:\n%s", i+1, strings.Join(a[min(from, len(a)):min(i+3, len(a))], "\n"), strings.Join(b[min(from, len(b)):min(i+3, len(b))], "\n"))
		}
	}
	return ""
}

// What a machine or a moment decides, by the name of its field, and what stands for it.
var measured = map[string]json.Number{
	"tookUs": "120", "ms": "340", "usual": "2300", "kbps": "2100", "bytes": "48000000", "have": "48000000", "total": "96000000", "bytesSec": "3500000",
	"width": "1280", "height": "720", "reelBytes": "1", "filmBytes": "1", "keepBytes": "1", "freeBytes": "1", "behind": "0", "version": "7",
}

const (
	sameTime = "1931130000" // 2031-03-12 17:00:00 UTC
	sameDate = "2031-03-12T17:00:00Z"
)

var (
	secretPath = regexp.MustCompile(`/m/[A-Za-z0-9_-]{20,}/`)
	clockWords = regexp.MustCompile(`\b\d{1,2}:\d\d( [AP]M)?\b`)
	dayWords   = regexp.MustCompile(`\b(Today|Tonight|Tomorrow|(Mon|Tues|Wednes|Thurs|Fri|Satur|Sun)day|(January|February|March|April|May|June|July|August|September|October|November|December) \d+)\b`)
	movieRow   = regexp.MustCompile(`^movie:\d+$`)
	madeUp     = regexp.MustCompile(`^([A-Za-z0-9_-]{12}|[0-9a-f]{12,16})$`) // sessions, holders, sheets, prompts
)

// same takes out of an answer what is another every time.
func (g *golden) same(field string, v any) any {
	switch v := v.(type) {
	case map[string]any:
		if g.flat {
			evened(field, v)
		}
		for _, k := range slices.Sorted(maps.Keys(v)) {
			v[k] = g.same(k, v[k])
		}
	case []any:
		if g.flat {
			switch field {
			case "programs": // as many as the hour has, and with what this hour's happen to say
				if len(v) > 1 {
					v = v[:1]
				}
				for _, p := range v {
					p := p.(map[string]any)
					p["t"] = "A Program"
					for _, k := range []string{"sub", "n", "h", "f"} {
						delete(p, k)
					}
				}
			case "actions": // the beginning is offered where the channel was put on in the first minute of what is on
				v = slices.DeleteFunc(v, func(a any) bool { m, _ := a.(map[string]any); return m["id"] == "start-over" })
			case "parts":
				return []any{[]any{json.Number("0"), json.Number("0.5")}}
			}
		}
		for i := range v {
			v[i] = g.same(field, v[i])
		}
		slices.SortStableFunc(v, func(a, b any) int { // screens seen in the same second come in any order
			x, _ := a.(map[string]any)
			y, _ := b.(map[string]any)
			if x["lastSeen"] == nil || y["lastSeen"] == nil {
				return 0
			}
			return strings.Compare(fmt.Sprint(x["name"]), fmt.Sprint(y["name"]))
		})
		return v
	case json.Number:
		if field == "rev" && v != "0" {
			return json.Number("1") // of a write, by the real clock
		}
		if n, ok := measured[field]; ok && (g.flat || field == "tookUs" || field == "version") {
			return n
		}
		if n, err := v.Float64(); err == nil && n > 1e9 && n < 1e11 && (g.flat || g.isNow(time.Unix(int64(n), 0))) {
			return json.Number(sameTime)
		}
	case string:
		if at, err := time.Parse(time.RFC3339Nano, v); err == nil && at.Year() > 1 && (g.flat || g.isNow(at)) {
			return sameDate
		}
		v = secretPath.ReplaceAllString(v, "/m/token/")
		if field == "stamp" && madeUp.MatchString(v) { // made of hours, and of when a rule was made
			return "some-stamp"
		}
		if g.flat {
			v = dayWords.ReplaceAllString(clockWords.ReplaceAllString(v, "8:00 PM"), "Monday")
			v = movieRow.ReplaceAllString(v, "movie:1001") // the demo makes other movies every year
			if slices.Contains([]string{"id", "holder", "session"}, field) && madeUp.MatchString(v) {
				return "some-" + field
			}
		}
		return v
	}
	return v
}

// evened takes out of one object what the hour, the pictures and the size of a file decide.
func evened(field string, v map[string]any) {
	set := func(k string, to any) {
		if _, ok := v[k]; ok {
			v[k] = to
		}
	}
	if field == "on" { // what is on a channel now, and next
		v["title"], v["next"] = "A Program", "The Next Program"
	}
	if v["id"] == "record" {
		set("note", "A Program")
	}
	if v["measured"] == true {
		v["kbps"] = json.Number("2100") // known some seconds after the rest
	}
	if v["rawRows"] != nil {
		for i, k := range []string{"rawRows", "channels", "events", "films", "shows"} {
			v[k] = json.Number(fmt.Sprint(9000 - i*1000))
		}
		v["work"] = map[string]any{"liveRows": 1, "filmRows": 1, "showRows": 1, "dividers": 1, "emptySlots": 1, "loops": 1}
		v["details"] = map[string]any{"state": "waiting", "known": 1, "of": 2, "today": 0, "most": 1500}
	}
	delete(v, "plate") // known once somebody has seen the logo
	set("logo", "0123456789abcdef01234567")
	set("poster", "0123456789abcdef01234567")
	set("wide", "0123456789abcdef01234567")
	set("tone", "#33413d")
	set("size", "17 MB, 3 min, 854 kbps")
}

// isNow says that a time comes from the real clock and not from the test's.
func (g *golden) isNow(at time.Time) bool {
	d := time.Since(at)
	return d > -400*24*time.Hour && d < 400*24*time.Hour
}

// goldenEvening is a Wednesday, half past seven in the evening in New York, far from any day on
// which this runs.
var goldenEvening = time.Date(2031, 3, 12, 19, 30, 0, 0, time.FixedZone("EDT", -4*3600))

// shelfHouse is a server over a small catalog of invented things, at one moment.
type shelfHouse struct {
	t   *testing.T
	g   *golden
	app *App
	st  *store.Store
	au  *auth.Service
	sam store.Profile
	kid store.Profile
}

func openShelfHouse(t *testing.T, g *golden, setUp bool) *shelfHouse {
	t.Helper()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	log := slog.New(slog.DiscardHandler)
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "lamp.db"))
	check(err)
	t.Cleanup(func() { st.Close() })
	h := &shelfHouse{t: t, g: g, st: st, au: auth.New(st, auth.Options{Params: &auth.Params{Time: 1, Memory: 64, Threads: 1}})}
	if setUp {
		h.sam, err = h.au.Setup(ctx, "canary-house-password", "Sam", store.Source{URL: "http://engine.test", Username: "viewer", Password: enginePass})
		check(err)
		pin := "1234"
		h.sam, err = h.au.SaveProfile(ctx, h.sam.ID, auth.ProfileEdit{Name: "Sam", Kind: store.Adult, Color: "news", PIN: &pin})
		check(err)
		h.kid, err = h.au.SaveProfile(ctx, "", auth.ProfileEdit{Name: "Mila", Kind: store.Kid, Color: "kids", Sees: store.SeesFamily})
		check(err)
		check(st.SetSetting(ctx, api.HouseSetting, map[string]any{"zone": "America/New_York", "market": "Portland OR", "languages": []string{"en"}, "countries": []string{"US"}}))
		g.call(h.sam.ID, "sam")
		g.call(h.kid.ID, "mila")
	}
	dir := t.TempDir()
	apps := filepath.Join(dir, "app")
	check(os.MkdirAll(apps, 0o755))
	offer, err := os.ReadFile("../apk/testdata/app.apk")
	check(err)
	if setUp { // a house that nobody has set up yet has nothing to give
		check(os.WriteFile(filepath.Join(apps, "tallylamp.apk"), offer, 0o644))
	}
	h.app, err = New(ctx, Config{Store: st, Auth: h.au, Log: log, DataDir: dir, MediaDir: filepath.Join(dir, "media"), AppDir: apps, BasePath: "/", Version: "test",
		Now: func() time.Time { return goldenEvening }})
	check(err)
	t.Cleanup(func() { h.app.Close() })
	if !setUp {
		return h
	}
	check(h.app.Catalog.Connect(ctx, "http://engine.test", goldenEngine()))
	run, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { h.app.Run(run); close(done) }()
	t.Cleanup(func() { stop(); <-done })
	for end := time.Now().Add(30 * time.Second); h.app.Catalog.Status().State != "ready"; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("the catalog never came: %+v", h.app.Catalog.Status())
		}
	}
	for _, s := range []string{"s:harbor-lights-2020", "s:ninth-floor-2020"} {
		_, err := h.app.Catalog.Playable().Episodes(ctx, s)
		check(err)
	}
	return h
}

func goldenEngine() *catalogtest.Engine {
	e, at := catalogtest.New(), goldenEvening
	min := func(n int) time.Time { return at.Add(time.Duration(n) * time.Minute) }
	e.Channel("USA | NEWS", "US - HARBOR NEWS HD", 2)                                                                            // 1
	e.Channel("USA | NEWS", "US - HARBOR NEWS FHD", 2)                                                                           // 2, another feed of it
	e.Channel("USA | SPORTS", "US - TUMBLE SPORTS FHD", 0)                                                                       // 3
	e.Channel("USA | KIDS", "US - OTTER KIDS HD", 0)                                                                             // 4
	e.Channel("USA | MOVIES", "US - LANTERN MOVIES HD", 3)                                                                       // 5
	e.Channel("USA | EVENT PLUS", "US - EVENT 001 : NEWPORT GULLS @ SALEM OTTERS MAR 12 – 7:00 PM ET / MAR 12 – 11:00 PM UK", 0) // 6
	e.Channel("USA | EVENT PLUS", "US - EVENT 002 : HOCKEY – WRENS @ LARKS MAR 12 – 9:30 PM ET / MAR 13 – 1:30 AM UK", 0)        // 7
	e.Channel("USA | 24/7", "US - 24/7 OTTER LANE", 0)                                                                           // 8
	for _, n := range []int{1, 2} {
		e.Program(n, "Afternoon Desk", min(-180), min(-30))
		e.Entry(n, "Evening Watch", `<sub-title>The harbor bridge</sub-title><episode-num system="onscreen">S4 E66</episode-num><category>News</category><new/>`, min(-30), min(30))
		e.Program(n, "Late Watch", min(30), min(90))
		e.Program(n, "Night Desk", min(90), min(330))
	}
	e.Entry(3, "Gulls at Otters", `<category>Sports</category><live/>`, min(-30), min(150))
	e.Entry(4, "Harbor Pups", `<rating system="VCHIP"><value>TV-Y</value></rating>`, min(-10), min(20))
	e.Program(4, "Otter Lane", min(20), min(50))
	e.Entry(5, "The Lantern", `<category>Movie</category><date>1978</date><rating system="VCHIP"><value>TV-14</value></rating>`, min(-60), min(60))
	e.Program(5, "The Glass Harbor", min(60), min(180))
	day := func(n int) time.Time { return at.AddDate(0, 0, -n) }
	e.Movie("VOD | EN - DRAMA", "EN - The Lantern - 1978", 1978, 8, day(9))
	e.Movie("VOD | EN - DRAMA 4K", "4K - EN - The Lantern - 1978", 1978, 8, day(9))
	e.Movie("VOD | FR - DRAME", "FR - The Lantern - 1978", 1978, 8, day(9))
	e.Movie("VOD | EN - KIDS & FAMILY", "EN - Harbor Pups at Sea - 2031", 2031, 7, day(1))
	e.Movie("VOD | EN - DRAMA", "EN - The Glass Harbor - 2030", 2030, 7.9, day(3))
	e.Movie("VOD | EN - COMEDY", "EN - Larks in the Attic - 2029", 2029, 6.4, day(30))
	e.Show("SERIES | EN - DRAMA", "EN - Harbor Lights", "Drama", 3, 2)
	e.Show("SERIES | EN - DRAMA", "EN - Ninth Floor", "Drama", 2)
	return e
}

// a request as a TV makes it.
func (h *shelfHouse) ask(method, path, token, body string, want int) *httptest.ResponseRecorder {
	h.t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.RemoteAddr, r.Host = "192.168.1.20:5000", "tallylamp.local"
	r.Header.Set("Origin", "http://tallylamp.local")
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		r.AddCookie(&http.Cookie{Name: auth.CookieName, Value: token})
	}
	rec := httptest.NewRecorder()
	h.app.ServeHTTP(rec, r)
	if rec.Code != want {
		h.t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body)
	}
	return rec
}

func read[T any](t *testing.T, rec *httptest.ResponseRecorder) (v T) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// TestGoldenPages keeps the answers that come from the lists and from what people keep.
func TestGoldenPages(t *testing.T) {
	g := newGolden(t)
	fresh := openShelfHouse(t, g, false)
	g.keep("boot-setup", fresh.ask("GET", "/api/boot", "", "", 200).Body.Bytes())

	h := openShelfHouse(t, g, true)
	g.keep("boot-signed-out", h.ask("GET", "/api/boot", "", "", 200).Body.Bytes())

	// A TV comes in with a code that somebody approves on a phone.
	phone, _, err := h.au.NewSession(ctx, "Sam's phone", "phone", store.TrustPersonal, h.sam.ID)
	if err != nil {
		t.Fatal(err)
	}
	rec := h.ask("POST", "/api/pair", "", `{"screen":"Living room TV","kind":"tv"}`, 200)
	start := read[api.PairStart](t, rec)
	g.call(start.Code, "KFRMPT")
	g.call(start.Secret, "pair-secret")
	g.keep("pair-start", rec.Body.Bytes())
	g.keep("pair-waiting", h.ask("GET", "/api/pair/"+start.Secret, "", "", 200).Body.Bytes())
	h.ask("POST", "/api/pair/approve", phone, `{"code":"`+start.Code+`","first":true}`, 204)
	rec = h.ask("GET", "/api/pair/"+start.Secret, "", "", 200)
	g.keep("pair-approved", rec.Body.Bytes())
	g.keep("pair-expired", h.ask("GET", "/api/pair/"+start.Secret, "", "", 200).Body.Bytes())
	tv := rec.Result().Cookies()[0].Value

	rec = h.ask("GET", "/api/boot", tv, "", 200)
	g.call(read[api.Boot](t, rec).Screen.ID, "tv")
	g.keep("boot-pick-profile", rec.Body.Bytes())
	g.keep("error-profile-needed", h.ask("GET", "/api/home", tv, "", 403).Body.Bytes())
	g.keep("error-pin-needed", h.ask("POST", "/api/profile", tv, `{"id":"`+h.sam.ID+`"}`, 403).Body.Bytes())
	g.keep("error-wrong-pin", h.ask("POST", "/api/profile", tv, `{"id":"`+h.sam.ID+`","pin":"9999"}`, 403).Body.Bytes())
	g.keep("boot-ready", h.ask("POST", "/api/profile", tv, `{"id":"`+h.sam.ID+`","pin":"1234"}`, 200).Body.Bytes())

	// What the app on the TV keeps there: nothing yet, then its settings, and then somebody else has written since.
	config := "/api/screens/" + read[api.Boot](t, h.ask("GET", "/api/boot", tv, "", 200)).Screen.ID + "/config"
	g.keep("config-none", h.ask("GET", config, tv, "", 200).Body.Bytes())
	g.keep("config", h.ask("PUT", config, tv, `{"rev":0,"config":{"version":1,"banner":{"seconds":8}}}`, 200).Body.Bytes())
	g.keep("error-config-changed", h.ask("PUT", config, tv, `{"rev":0,"config":{}}`, 409).Body.Bytes())
	g.keep("configs", h.ask("GET", "/api/screens/configs", tv, "", 200).Body.Bytes())

	// The channels that were on there.
	for i, key := range []string{"c:us:otter-kids", "c:us:harbor-news"} {
		if err := h.st.SaveScreenChannel(ctx, read[api.Boot](t, h.ask("GET", "/api/boot", tv, "", 200)).Screen.ID, key, goldenEvening.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}

	// What Sam keeps.
	put := func(path, body string) { h.ask("PUT", path, tv, body, 204) }
	put("/api/favorites/c:us:harbor-news", "{}")
	put("/api/favorites/c:us:otter-kids", "{}")
	put("/api/watchlist/m:the-glass-harbor-2030", "{}")
	put("/api/seen/s:harbor-lights-2020/1/1", "{}")
	// Not over the route, which goes by the real clock and takes nothing years ahead.
	late := goldenEvening.Add(30 * time.Minute).Unix()
	if err := h.st.SetReminder(ctx, store.Reminder{Profile: h.sam.ID, Key: fmt.Sprintf("c:us:harbor-news@%d", late), Channel: "c:us:harbor-news", Title: "Late Watch", Start: late, Lead: 5}); err != nil {
		t.Fatal(err)
	}
	g.keep("list-made", h.ask("POST", "/api/lists", tv, `{"name":"Evenings","keys":["c:us:lantern-movies","c:us:harbor-news"]}`, 200).Body.Bytes())
	for _, p := range []store.Progress{{Key: "m:the-lantern-1978", Pos: 1260, Dur: 6900}, {Key: "s:harbor-lights-2020/1/2", Pos: 640, Dur: 2700}} {
		p.Place, p.Snap = "Living room TV", store.Snap{Title: "The Lantern", Kind: "film"}
		if _, err := h.st.SaveProgress(ctx, h.sam.ID, p); err != nil {
			t.Fatal(err)
		}
		time.Sleep(1100 * time.Millisecond) // the later one comes first, and the store counts in seconds
	}
	if err := h.st.AddWatched(ctx, h.sam.ID, store.Watched{Key: "m:the-lantern-1978", Secs: 1260, Snap: store.Snap{Title: "The Lantern", Kind: "film"}}); err != nil {
		t.Fatal(err)
	}

	// The lists as they were when the evening began, and what each page asks for.
	from, start2 := goldenEvening.Add(-3*time.Hour).Unix(), goldenEvening.Add(-30*time.Minute).Unix()
	for name, path := range map[string]string{
		"boot-ready-home": "/api/boot?with=home",
		"home":            "/api/home",
		"prefs":           "/api/prefs",
		"scopes":          "/api/scopes",
		"guide":           fmt.Sprintf("/api/guide?scope=mine&from=%d&hours=10&limit=100", from),
		"guide-favorites": "/api/guide?scope=fav",
		"guide-all":       "/api/guide?scope=all&all=1&sort=name",
		"guide-place":     "/api/guide/place?scope=all&number=5",
		"guide-sync":      "/api/guide/sync?scope=fav&hours=3",
		"channel":         "/api/channels/c:us:harbor-news",
		"program":         fmt.Sprintf("/api/channels/c:us:harbor-news/program?start=%d", start2),
		"program-film":    fmt.Sprintf("/api/channels/c:us:lantern-movies/program?start=%d", goldenEvening.Add(-time.Hour).Unix()),
		"tune":            "/api/tune?n=1",
		"events":          "/api/events?when=today",
		"browse-films":    "/api/browse/films?sort=title",
		"browse-shows":    "/api/browse/shows",
		"shelves-films":   "/api/shelves/films",
		"title-film":      "/api/titles/m:the-lantern-1978?on=hevc.hevc10.ac3.eac3.hdr.c8.h2160.t2160",
		"title-show":      "/api/titles/s:harbor-lights-2020",
		"search":          "/api/search?q=harbor",
		"library":         "/api/library",
		"history":         "/api/history",
		"lists":           "/api/lists",
		"reminders":       "/api/reminders",
		"taste":           "/api/taste",
	} {
		g.keep(name, h.settled(path, tv))
	}
	put("/api/hidden/c:us:tumble-sports", "{}")
	put("/api/hidden/group:USA%20%7C%20KIDS", "{}")
	g.keep("hidden", h.ask("GET", "/api/hidden", tv, "", 200).Body.Bytes())
	g.keep("error-not-found", h.ask("GET", "/api/channels/c:us:nobody", tv, "", 404).Body.Bytes())
	g.keep("error-too-large", h.ask("GET", "/api/guide/sync?scope=all&hours=49", tv, "", 422).Body.Bytes())
}

// settled asks until the page has everything the engine told about its titles.
func (h *shelfHouse) settled(path, token string) []byte {
	h.t.Helper()
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		b := h.ask("GET", path, token, "", 200).Body.Bytes()
		if !bytes.Contains(b, []byte(`"pending":true`)) && !bytes.Contains(b, []byte(`"looking":true`)) {
			return b
		}
		if time.Now().After(end) {
			h.t.Fatalf("%s is never complete: %s", path, b)
		}
	}
}

// TestGoldenPlaying keeps the answers that only a house with a line has, from real streams, and one
// event of each kind.
func TestGoldenPlaying(t *testing.T) {
	g := newGolden(t)
	g.flat = true
	h := newHouse(t)
	pin := "1357"
	ada, err := h.au.SaveProfile(ctx, "", auth.ProfileEdit{Name: "Ada", Kind: store.Adult, Color: "docs", PIN: &pin})
	if err != nil {
		t.Fatal(err)
	}
	for id, name := range map[string]string{h.sam.ID: "sam", h.mila.ID: "mila", ada.ID: "ada", strings.TrimPrefix(h.where, "http://"): "engine.test"} {
		g.call(id, name)
	}
	tv, kitchen, tablet := h.signIn("Living room TV", h.sam), h.signIn("Kitchen", h.sam), h.signIn("Tablet", ada)
	all := []*screen{tv, kitchen, tablet}
	var screens []api.Screen
	tv.do(http.MethodGet, "/api/screens", nil, &screens, http.StatusOK)
	for _, s := range screens {
		g.call(s.ID, strings.ToLower(strings.ReplaceAll(s.Name, " ", "-")))
	}
	get := func(name, path string) {
		t.Helper()
		code, b, err := tv.call(http.MethodGet, path, nil, nil)
		if err != nil || code != http.StatusOK {
			t.Fatalf("%s: %d %s, %v", path, code, b, err)
		}
		g.keep(name, b)
	}
	// As a TV box asks.
	box := func(r *api.PlayRequest) {
		r.Quality = "original"
		r.Caps = api.Caps{HEVC: true, HEVC10: true, AC3: true, EAC3: true, HDR: true, Channels: 8, MaxHeight: 2160, Tallest: 2160}
	}
	beat := func(s *screen, name, id string, pos float64) {
		t.Helper()
		s.seq++
		code, answer, err := s.call(http.MethodPost, "/api/play/"+id+"/beat", api.Beat{Seq: s.seq, Pos: pos, State: "playing", Played: 1}, nil)
		if err != nil || code != http.StatusOK {
			t.Fatalf("%s: %d %s, %v", name, code, answer, err)
		}
		g.keep(name, answer)
	}
	now := func() float64 { return float64(time.Now().Unix()) }

	// As the app asks for something in place of what it has on: it names it.
	instead := func(of pressed) func(*api.PlayRequest) {
		return func(r *api.PlayRequest) { r.Replace = of.Session.ID }
	}

	ch := h.cat.plain(t, 3, nil)
	for _, c := range ch { // what sentences may name, for as long as this takes
		for _, p := range h.cat.Programs(c.Key, time.Now().Add(-time.Minute), time.Now().Add(20*time.Minute)) {
			g.call(p.Title, "A Program")
		}
	}
	year := fmt.Sprint(time.Now().Year() - 1)
	film := "m:the-snow-orchard-" + year // one copy, with several sounds, subtitles and chapters
	g.call(year, "2030")

	h.until(10*time.Second, "the line to be known", func() bool { return h.p.line.Status().State == model.LineFree })
	get("line-free", "/api/line")

	// A channel, asked for again once it is known what it sends, and as a second screen gets it.
	first := tv.play(ch[0].Key, box)
	tv.toFirst(first)
	h.until(10*time.Second, "what the channel sends", func() bool {
		return tv.beat(first.Session.ID, api.Beat{Pos: now(), State: "playing", Played: 1}).Live.Comes != nil
	})
	again := tv.play(ch[0].Key, box, instead(first))
	tv.toFirst(again)
	g.keep("play-live", []byte(again.body))
	beat(tv, "beat-live", again.Session.ID, now())
	get("line-busy", "/api/line")
	event := func(name string, is func([]byte) bool) {
		t.Helper()
		var data []byte
		h.until(10*time.Second, "the event "+name, func() bool {
			for _, s := range all {
				if data = s.last(name, is); data != nil {
					return true
				}
			}
			return false
		})
		g.keep("event-"+name, fmt.Appendf(nil, `{"event":%q,"data":%s}`, name, data))
	}
	event("line", func(b []byte) bool { return bytes.Contains(b, []byte(`"mine":true`)) }) // later it is somebody else's
	joined := tablet.play(ch[0].Key, box)
	tablet.toFirst(joined)
	g.keep("play-live-joined", []byte(joined.body))
	tablet.stop(joined.Session.ID)
	tv.stop(again.Session.ID)

	// The same on a TV with a player of its own: a channel in 1080i with three languages, as it came.
	whole := tv.play(tv.find(catalog.StudioFields), saysAll)
	tv.toFirst(whole)
	h.until(40*time.Second, "what is in the stream", func() bool {
		c := tv.beat(whole.Session.ID, api.Beat{Pos: now(), State: "playing", Played: 1}).Live.Comes
		return c != nil && len(c.Audio) > 1 && c.Rate > 0
	})
	beat(tv, "beat-live-tracks", whole.Session.ID, now())
	whole = tv.play(tv.find(catalog.StudioFields), saysAll, instead(whole))
	tv.toFirst(whole)
	g.keep("play-live-tracks", []byte(whole.body))
	tv.stop(whole.Session.ID)

	// Somebody else has the line: the sheet, a question that is answered with no, and then all the same.
	hers := tablet.play(ch[1].Key, box)
	tablet.toFirst(hers)
	asked := mustSheet(tv, ch[2].Key, box)
	g.keep("conflict", []byte(asked.body))
	r := api.PlayRequest{Target: api.Target{Key: ch[2].Key}, Choice: "ask", Conflict: asked.Conflict.ID}
	box(&r)
	prompts := func() []api.Prompt { return heard[api.Prompt](tablet, "prompt") }
	hasty, hangUp := context.WithCancel(ctx) // thinks better of it while the question is open
	go func() {
		b, err := json.Marshal(r)
		if err != nil {
			t.Error(err)
		}
		req, err := http.NewRequestWithContext(hasty, http.MethodPost, h.web.URL+"/api/play", bytes.NewReader(b))
		if err != nil {
			t.Error(err)
			return
		}
		if res, err := tv.client.Do(req); err == nil {
			t.Errorf("the question was answered: %d", res.StatusCode)
			res.Body.Close()
		}
	}()
	h.until(10*time.Second, "the question", func() bool { return len(prompts()) == 1 })
	hangUp()
	h.until(10*time.Second, "the question to be withdrawn", func() bool { return len(heard[api.Gone](tablet, "unprompt")) == 1 })
	no := make(chan pressed, 1)
	go func() {
		p, err := tv.press(r)
		if err != nil {
			t.Error(err)
		}
		no <- p
	}()
	h.until(10*time.Second, "the question again", func() bool { return len(prompts()) == 2 })
	tablet.do(http.MethodPost, "/api/prompts/"+prompts()[1].ID, api.PromptAnswer{Option: "keep"}, nil, http.StatusNoContent)
	g.keep("conflict-refused", []byte((<-no).body))
	taken := tv.play(ch[2].Key, box, choose("switch"))
	tv.toFirst(taken)
	h.until(5*time.Second, "the tablet to be told", func() bool { return len(heard[api.Stopped](tablet, "stopped")) == 1 })
	beat(tablet, "beat-stopped", hers.Session.ID, now())
	tv.stop(taken.Session.ID)

	// A movie, once it is here.
	f := tv.play(film, box)
	tv.toFirst(f)
	h.until(60*time.Second, "the movie to be here", func() bool {
		st := h.p.FilmStatus(f.Session.Source)
		return st.Complete && !st.Fetching
	})
	f = tv.play(film, box, instead(f))
	tv.toFirst(f)
	g.keep("play-film", []byte(f.body))
	beat(tv, "beat-film", f.Session.ID, 10)
	tv.stop(f.Session.ID)
	f = tv.play(film, saysAll) // and as the file it is
	g.keep("play-film-file", []byte(f.body))
	tv.stop(f.Session.ID)

	// An app that is not ours has the line, and cannot be asked.
	h.until(15*time.Second, "the line to come free", func() bool { return len(h.panel.Active()) == 0 })
	other := h.tv(h.address(ch[0].Variants[0].Source, "ts"))
	h.until(8*time.Second, "the other app", func() bool { _, _, _, on := other.state(); return on })
	g.keep("conflict-app", []byte(mustSheet(tv, ch[1].Key, box).body))
	other.off()

	// What is planned.
	tomorrow := time.Now().Add(30 * time.Hour)
	tv.do(http.MethodPost, "/api/recordings", api.RecordRequest{Channel: ch[0].Key, Start: tomorrow.Unix(), Stop: tomorrow.Add(time.Hour).Unix(), Title: "The Lamp"}, nil, http.StatusOK)
	get("recordings", "/api/recordings")
	tv.do(http.MethodPost, "/api/series", api.SeriesRule{Channel: ch[1].Key, Title: "The Lamp", At: "20:00"}, nil, http.StatusOK)
	get("series", "/api/series")
	get("screens", "/api/screens")

	// Events: those that came by themselves, and those that take a phone or a page to be sent.
	id := func(name string) string {
		return screens[slices.IndexFunc(screens, func(s api.Screen) bool { return s.Name == name })].ID
	}
	kitchen.do(http.MethodPost, "/api/screens/"+id("Living room TV")+"/command", api.Command{Do: "play", Target: &api.Target{Key: ch[0].Key}}, nil, http.StatusNoContent)
	tv.do(http.MethodGet, "/api/titles/m:the-paper-ferry-"+year, nil, nil, http.StatusOK)
	h.app.hub.Broadcast("screens", screens)                                                                 // in the contract, and sent by nothing today: screens hear "changed" instead
	which := map[string]string{"changed": `"recordings"`, "stage": `"picture"`, "title": "the-paper-ferry"} // of several
	for _, name := range eventNames(t) {
		if name != "line" {
			event(name, func(b []byte) bool { return bytes.Contains(b, []byte(which[name])) })
		}
	}
	h.noTwo()
}

// last is the last event of a name and a kind that a screen heard, nil when there was none.
func (s *screen) last(name string, is func([]byte) bool) json.RawMessage {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range slices.Backward(s.events) {
		if e.name == name && is(e.data) {
			return e.data
		}
	}
	return nil
}

// eventNames reads the events from the list in internal/api/types.go, where they are written down.
func eventNames(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile("../api/types.go")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, m := range regexp.MustCompile(`(?m)^// event: (\w+)`).FindAllSubmatch(b, -1) {
		if name := string(m[1]); name != "ping" { // {}, every 20 s
			out = append(out, name)
		}
	}
	if len(out) < 12 {
		t.Fatalf("the list of events in types.go was not understood: %v", out)
	}
	return out
}

func mustSheet(s *screen, key string, opt ...func(*api.PlayRequest)) pressed {
	s.h.t.Helper()
	req := api.PlayRequest{Target: api.Target{Key: key}}
	for _, o := range opt {
		o(&req)
	}
	p, err := s.press(req)
	if err != nil || p.Conflict == nil {
		s.h.t.Fatalf("%s plays %s: want a sheet, got %d %s, %v", s.name, key, p.code, p.body, err)
	}
	return p
}
