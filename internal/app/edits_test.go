package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// want asks and reads the answer into v, when there is something to read.
func (h *kidsHouse) want(status int, method, path, who, body string, v any) *httptest.ResponseRecorder {
	h.t.Helper()
	rec := h.do(method, path, who, body)
	if rec.Code != status {
		h.t.Fatalf("%s %s %s: %d %s", method, path, body, rec.Code, rec.Body)
	}
	if v != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
			h.t.Fatal(err)
		}
	}
	return rec
}

func (h *kidsHouse) screen(who string) store.Device {
	h.t.Helper()
	all, err := h.st.Devices(ctx)
	if err != nil {
		h.t.Fatal(err)
	}
	return all[slices.IndexFunc(all, func(d store.Device) bool { return d.Name == "Screen of "+who })]
}

const (
	news  = "c:us:forbidden-news"
	toons = "c:us:harbor-toons"
	slot  = "c:us:espn-plus-1"
)

// The grown-up of this house sits at a shared screen, where a locked channel says nothing about what is on
// until somebody types the PIN: on every route, also for a home automation's key.
func TestALockHoldsOnEveryRoute(t *testing.T) {
	h := newKidsHouse(t)
	sam := h.ids["sam"]
	for _, key := range []string{news, "e:x"} {
		if err := h.st.AddWatched(ctx, sam, store.Watched{Key: key, At: time.Now().Unix(), Secs: 900, Snap: store.Snap{Kind: "channel", Title: "Forbidden News"}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.st.AddFavorite(ctx, sam, news, store.Snap{}); err != nil {
		t.Fatal(err)
	}
	if err := h.st.SaveScreenChannel(ctx, h.screen("sam").ID, news, time.Now()); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(3 * time.Hour).Unix()
	h.want(200, "POST", "/api/series", "sam", fmt.Sprintf(`{"channel":%q,"title":"Forbidden Evening"}`, news), nil)
	h.want(200, "POST", "/api/recordings", "sam", fmt.Sprintf(`{"channel":%q,"start":%d,"stop":%d,"title":"Forbidden Evening"}`, news, later, later+3600), nil)
	h.want(204, "PUT", fmt.Sprintf("/api/reminders/%s@%d", news, later), "sam", fmt.Sprintf(`{"channel":%q,"start":%d,"title":"Forbidden Evening","before":5}`, news, later), nil)
	if _, err := h.st.LogLine(ctx, store.LineEntry{Who: "Sam", What: "Forbidden Evening", Key: news}); err != nil {
		t.Fatal(err)
	}
	var key api.AccessToken
	h.want(201, "POST", "/api/tokens", "sam", `{"name":"Home","scope":"read"}`, &key)
	ask := append(every(), "/api/recordings", "/api/reminders", "/api/series", "/api/series/find?q=forbidden", "/api/line", "/api/line/log", "/api/screens", "/api/library",
		"/api/channels/edits", "/api/groups", "/api/guide?scope=recent")
	// Titles of films and shows are no channel's.
	ask = slices.DeleteFunc(ask, func(p string) bool {
		return strings.HasPrefix(p, "/api/titles/") || strings.HasPrefix(p, "/api/browse") || strings.HasPrefix(p, "/api/shelves")
	})
	told := func(who string) (names []string) {
		for _, p := range ask {
			body := h.do("GET", p, who, "").Body.String()
			for _, word := range []string{"Forbidden Evening", "Cup Final", "CUP FINAL"} {
				if strings.Contains(body, word) {
					names = append(names, p)
					break
				}
			}
		}
		r := httptest.NewRequest("GET", "/api/state", nil)
		r.RemoteAddr, r.Host = "192.168.1.30:5000", "tallylamp.local"
		r.Header.Set("Authorization", "Bearer "+key.Secret)
		rec := httptest.NewRecorder()
		h.srv.ServeHTTP(rec, r)
		if strings.Contains(rec.Body.String(), "Forbidden Evening") {
			names = append(names, "/api/state")
		}
		return names
	}
	before := told("sam")
	if len(before) < 25 || !slices.Contains(before, "/api/state") || !slices.Contains(before, "/api/line/log") || !slices.Contains(before, "/api/boot?with=home") {
		t.Fatalf("the test looks at little: %d %v", len(before), before)
	}
	h.want(200, "POST", "/api/channels/edit", "sam", fmt.Sprintf(`{"keys":[%q,%q],"set":{"locked":true}}`, news, slot), nil)
	if n := told("sam"); len(n) > 0 {
		t.Errorf("told by %v", n)
	}
	var boot api.Boot
	h.want(200, "GET", "/api/boot", "sam", "", &boot)
	if l := boot.Locks; l == nil || !l.Asks || l.Open || !l.PIN || !l.Any || len(boot.Recent) != 1 || boot.Recent[0].Lock != api.LockShut {
		t.Errorf("boot: %+v %+v", boot.Locks, boot.Recent)
	}
	refused := func(why string, rec *httptest.ResponseRecorder) {
		t.Helper()
		if rec.Code != 403 || !strings.Contains(rec.Body.String(), `"`+why+`"`) {
			t.Errorf("want %s: %d %s", why, rec.Code, rec.Body)
		}
	}
	play := fmt.Sprintf(`{"target":{"key":%q},"caps":{"mse":true},"quality":"auto"}`, news)
	refused("locked", h.do("POST", "/api/play", "sam", play))
	refused("locked", h.do("POST", "/api/recordings", "sam", fmt.Sprintf(`{"channel":%q,"start":%d,"stop":%d,"title":"x"}`, news, later, later+60)))
	refused("locked", h.do("GET", fmt.Sprintf("/api/channels/%s/program?start=%d", news, time.Now().Unix()), "sam", ""))
	// Every way round the PIN asks for it as well.
	for _, x := range [][3]string{
		{"PUT", "/api/channels/" + news, `{"locked":false}`}, {"DELETE", "/api/channels/" + news, ""}, {"POST", "/api/channels/edit", fmt.Sprintf(`{"keys":[%q],"reset":true}`, news)},
		{"PUT", "/api/screens/" + h.screen("sam").ID, `{"trust":"personal"}`}, {"PUT", "/api/screens/" + h.screen("sam").ID + "/locks", `{"minutes":120}`},
		{"PUT", "/api/profiles/" + sam, `{"name":"Sam","kind":"adult","pin":"0000"}`}, {"PUT", "/api/profiles/" + h.ids["mila"], `{"name":"Mila","kind":"adult"}`},
		{"PUT", "/api/profiles/" + h.ids["mila"], `{"name":"Mila","kind":"kid","sees":"family"}`}, {"POST", "/api/profiles", `{"name":"Noor","kind":"adult"}`}, {"DELETE", "/api/profiles/" + h.ids["mila"], ""},
		{"PUT", "/api/house", `{"countries":["CA"]}`}, {"POST", "/api/channels/regroup", `{"source":"live:1","verb":"apart"}`},
		{"GET", "/api/export", ""}, {"POST", "/api/import", `{}`},
	} {
		refused("settings_locked", h.do(x[0], x[1], "sam", x[2]))
	}
	// What says nothing about a program is as easy as before.
	h.want(200, "PUT", "/api/profiles/"+h.ids["mila"], "sam", `{"name":"Mila M","kind":"kid","sees":"kids","color":"news"}`, nil)
	h.want(200, "PUT", "/api/house", "sam", `{"countries":["US"]}`, nil)
	h.want(200, "PUT", "/api/channels/"+news, "sam", `{"name":"Evening News"}`, nil)

	refused("wrong_pin", h.do("POST", "/api/unlock", "sam", fmt.Sprintf(`{"pin":"9999","key":%q}`, news)))
	h.want(400, "POST", "/api/unlock", "sam", `{"pin":"1234"}`, nil) // it asks every time: for what?
	h.want(200, "POST", "/api/unlock", "sam", fmt.Sprintf(`{"pin":"1234","key":%q}`, news), nil)
	if body := h.do("GET", "/api/channels/"+news, "sam", "").Body.String(); !strings.Contains(body, "Forbidden Evening") || !strings.Contains(body, `"lock":"open"`) {
		t.Error("the PIN opened nothing")
	}
	if rec := h.do("POST", "/api/play", "sam", play); strings.Contains(rec.Body.String(), `"locked"`) {
		t.Errorf("with the PIN: %s", rec.Body)
	}
	h.want(200, "DELETE", "/api/unlock", "sam", "", nil)
	refused("locked", h.do("POST", "/api/play", "sam", play))
	// The settings, and then for half an hour.
	h.want(200, "POST", "/api/unlock", "sam", `{"pin":"1234","what":"settings"}`, nil)
	h.want(200, "PUT", "/api/screens/"+h.screen("sam").ID+"/locks", "sam", `{"minutes":30}`, nil)
	var l api.Locks
	h.want(200, "POST", "/api/unlock", "sam", `{"pin":"1234"}`, &l)
	if !l.Open || l.Until < time.Now().Add(29*time.Minute).Unix() || l.Minutes != 30 {
		t.Errorf("%+v", l)
	}
	if n := told("sam"); !slices.Contains(n, "/api/home") || !slices.Contains(n, "/api/recordings") || slices.Contains(n, "/api/state") {
		t.Errorf("with the PIN for half an hour: %v", n)
	}
	// A child's reach is the stronger rule: the PIN opens a locked channel for them, and no other.
	h.want(200, "PUT", "/api/channels/"+toons, "sam", `{"locked":true}`, nil)
	refused("locked", h.do("POST", "/api/play", "mila", strings.Replace(play, news, toons, 1)))
	h.want(200, "POST", "/api/unlock", "mila", fmt.Sprintf(`{"pin":"1234","key":%q}`, news), nil)
	refused("not_allowed", h.do("POST", "/api/play", "mila", play))
}

func TestTheAppAndTheSettingsAskForThePIN(t *testing.T) {
	h := newKidsHouse(t)
	id := h.screen("sam").ID
	h.want(200, "PUT", "/api/screens/"+id+"/locks", "sam", `{"start":true,"settings":true}`, nil)
	h.want(200, "GET", "/api/house", "sam", "", nil) // whoever just set it is in the settings
	var b api.Boot
	h.want(200, "GET", "/api/boot?with=home&start=1", "sam", "", &b)
	if b.State != "closed" || b.Home != nil || b.Profile != nil || !b.Locks.Closed {
		t.Fatalf("%q %+v", b.State, b.Locks)
	}
	if rec := h.do("GET", "/api/home", "sam", ""); !strings.Contains(rec.Body.String(), "app_locked") {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
	if rec := h.do("POST", "/api/profile", "sam", fmt.Sprintf(`{"id":%q}`, h.ids["mila"])); !strings.Contains(rec.Body.String(), "app_locked") {
		t.Errorf("another person is a way in: %s", rec.Body)
	}
	h.want(200, "POST", "/api/unlock", "sam", `{"pin":"1234","what":"app"}`, nil)
	if h.want(200, "GET", "/api/boot?with=home", "sam", "", &b); b.State != "ready" || b.Home == nil {
		t.Errorf("after the PIN: %q", b.State)
	}
	h.want(200, "DELETE", "/api/unlock", "sam", "", nil)
	if rec := h.do("GET", "/api/house", "sam", ""); !strings.Contains(rec.Body.String(), "settings_locked") {
		t.Errorf("the settings: %d %s", rec.Code, rec.Body)
	}
	h.want(200, "POST", "/api/unlock", "sam", `{"pin":"1234","what":"settings"}`, nil)
	h.want(200, "GET", "/api/house", "sam", "", nil)
}

func TestOneRouteForAllOfAChannel(t *testing.T) {
	h := newKidsHouse(t)
	h.e.Edit(func() { h.e.Live[1].Icon = "http://engine.test/toons.png" })
	h.c.Refresh()
	h.until("the logo", func() bool { c, _ := h.c.Playable().Channel(toons); return c.LogoID != "" })
	number := func(key string) int { c, _ := h.c.Playable().Channel(key); return c.Number }
	was, other := number(news), number(toons)

	var out api.ChannelsChanged
	h.want(200, "PUT", "/api/channels/"+news, "sam", fmt.Sprintf(`{"name":"  Night   News 🌙 ","number":%d,"shift":-30,"logo":%q,"hidden":true}`, other, toons), &out)
	if len(out.Moved) != 1 || out.Moved[0].Key != toons || out.Moved[0].To != was || !strings.Contains(out.Say, fmt.Sprintf("had number %d. It has %d now", other, was)) {
		t.Errorf("what happened to the other one: %+v", out)
	}
	c, _ := h.c.Playable().Channel(news)
	if t2, _ := h.c.Playable().Channel(toons); c.Name != "Night News 🌙" || c.Number != other || c.LogoID != t2.LogoID {
		t.Errorf("%+v", c)
	}
	var d api.ChannelDetail
	h.want(200, "GET", "/api/channels/"+news, "sam", "", &d)
	if d.Edit == nil || d.Edit.Shift != -30 || d.Was.Number != was || !strings.HasPrefix(d.Was.Name, "Forbidden") {
		t.Errorf("%+v %+v", d.Edit, d.Was)
	}
	d = api.ChannelDetail{}
	if h.want(200, "GET", "/api/channels/"+toons, "theo", "", &d); d.Edit != nil || d.Was != nil {
		t.Error("a child is told what the house changed")
	}
	// What makes no sense changes nothing.
	for _, body := range []string{`{"number":100000}`, `{"number":-1}`, `{"shift":2000}`, `{"logo":"c:us:nobody"}`, `{"logo":"file:///etc/passwd"}`, `{"name":"` + strings.Repeat("x", 61) + `"}`} {
		h.want(400, "PUT", "/api/channels/"+news, "sam", body, nil)
	}
	h.want(404, "PUT", "/api/channels/c:us:nobody", "sam", `{"name":"x"}`, nil)
	h.want(400, "POST", "/api/channels/edit", "sam", fmt.Sprintf(`{"keys":[%q,%q],"set":{"name":"Same"}}`, news, toons), nil)
	h.want(403, "PUT", "/api/channels/"+news, "theo", `{"name":"x"}`, nil)
	// Everything back in one press.
	h.want(200, "DELETE", "/api/channels/"+news, "sam", "", &out)
	if c, _ := h.c.Playable().Channel(news); c.Number != was || number(toons) != other || !strings.HasPrefix(c.Name, "Forbidden") {
		t.Errorf("back: %+v", c)
	}
}

func TestAPictureFromAnAddress(t *testing.T) {
	h := newKidsHouse(t)
	m := image.NewNRGBA(image.Rect(0, 0, 900, 300))
	for x := range 900 {
		m.Set(x, 100+x%100, color.NRGBA{200, 30, 90, 255})
	}
	var file bytes.Buffer
	if err := png.Encode(&file, m); err != nil {
		t.Fatal(err)
	}
	asked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if asked++; r.URL.Path != "/logo.png" {
			_, _ = w.Write([]byte("<svg/>"))
			return
		}
		_, _ = w.Write(file.Bytes())
	}))
	h.want(200, "PUT", "/api/channels/"+news, "sam", fmt.Sprintf(`{"logo":%q}`, srv.URL+"/logo.png"), nil)
	if rec := h.do("PUT", "/api/channels/"+news, "sam", fmt.Sprintf(`{"logo":%q}`, srv.URL+"/page")); rec.Code != 400 || strings.Contains(rec.Body.String(), "127.0.0.1") {
		t.Errorf("no picture: %d %s", rec.Code, rec.Body)
	}
	srv.Close() // it is never asked again
	var d api.ChannelDetail
	h.want(200, "GET", "/api/channels/"+news, "sam", "", &d)
	rec := h.want(200, "GET", "/img/"+d.Card.Logo+"/240", "sam", "", nil)
	if cfg, err := png.DecodeConfig(rec.Body); err != nil || cfg.Width != 240 || d.Edit.Logo != "own" || asked != 2 {
		t.Errorf("%+v %v, asked %d times", cfg, err, asked)
	}
	// It is in the export, and comes back with it.
	saved := h.want(200, "GET", "/api/export", "sam", "", nil).Body.String()
	h.want(200, "DELETE", "/api/channels/"+news, "sam", "", nil)
	h.want(204, "POST", "/api/import", "sam", saved, nil)
	if c, _ := h.c.Playable().Channel(news); c.LogoID != d.Card.Logo {
		t.Errorf("after the import the logo is %q", c.LogoID)
	}
}

func TestGroupsOverTheWire(t *testing.T) {
	h := newKidsHouse(t)
	var g api.Group
	h.want(200, "POST", "/api/groups", "sam", fmt.Sprintf(`{"name":"Kitchen","keys":[%q]}`, toons), &g)
	h.want(400, "POST", "/api/groups", "sam", `{"name":" "}`, nil)
	var out api.ChannelsChanged
	h.want(200, "POST", "/api/channels/edit", "sam", fmt.Sprintf(`{"where":{"scope":"all","q":"forbidden news"},"into":[%q,"fav"],"try":true}`, g.ID), &out)
	if out.Count != 1 {
		t.Errorf("it would be %d", out.Count)
	}
	h.want(200, "POST", "/api/channels/edit", "sam", fmt.Sprintf(`{"where":{"scope":"all","q":"forbidden news"},"into":[%q,"fav"]}`, g.ID), &out)
	h.want(404, "POST", "/api/channels/edit", "sam", fmt.Sprintf(`{"keys":[%q],"into":["house:99"]}`, news), nil)
	h.want(200, "PUT", "/api/groups/"+g.ID, "sam", fmt.Sprintf(`{"keys":[%q,%q]}`, news, toons), &g)
	if !slices.Equal(g.Keys, []string{news, toons}) || g.Count != 2 {
		t.Errorf("%+v", g)
	}
	// Everybody has it, and sees of it what they may.
	for who, want := range map[string]int{"sam": 2, "theo": 2, "mila": 1} {
		var w api.GuideWindow
		if h.want(200, "GET", "/api/guide?scope="+g.ID, who, "", &w); w.Total != want {
			t.Errorf("%s sees %d", who, w.Total)
		}
	}
	h.want(200, "PUT", "/api/groups/group:USA%20%7C%20ESPN%20PLUS", "sam", `{"name":"Games","locked":true}`, &g)
	if g.Name != "Games" || g.Was != "USA | ESPN PLUS" || !g.Locked {
		t.Errorf("%+v", g)
	}
	h.want(400, "PUT", "/api/groups/news", "sam", fmt.Sprintf(`{"add":[%q]}`, toons), nil)
	h.want(400, "PUT", "/api/groups/all", "sam", `{"locked":true}`, nil)
	if rec := h.do("DELETE", "/api/groups/group:USA%20%7C%20ESPN%20PLUS", "sam", ""); !strings.Contains(rec.Body.String(), "settings_locked") {
		t.Errorf("a lock is taken off without the PIN: %d %s", rec.Code, rec.Body)
	}
	var names []api.GroupName
	h.want(200, "POST", "/api/groups/preview", "sam", `{"clean":true}`, &names)
	if len(names) != 4 || !slices.ContainsFunc(names, func(n api.GroupName) bool { return n.Was == "USA | NEWS" && n.Name == "News" }) {
		t.Errorf("%+v", names)
	}
	var all api.Groups
	h.want(200, "PUT", "/api/groups", "sam", `{"by":"hand","keys":["group:USA | KIDS"],"clean":true}`, &all)
	if all.Groups[0].Name != "Kids" || *all.Rules.By != "hand" {
		t.Errorf("%+v", all.Groups[0])
	}
	h.want(204, "PUT", "/api/hidden", "sam", `{"keys":["scope:news","films:thriller","group:USA | KIDS"],"hidden":true}`, nil)
	h.want(400, "PUT", "/api/hidden", "sam", `{"keys":["m:x"],"hidden":true}`, nil)
	var hid api.Hidden
	if h.want(200, "GET", "/api/hidden", "sam", "", &hid); len(hid.Groups) != 3 {
		t.Errorf("%+v", hid.Groups)
	}
}

func TestBringingFavoritesAlong(t *testing.T) {
	h := newKidsHouse(t)
	h.e.Edit(func() {
		h.e.Channel("USA | NEWS", "US - TIDE NEWS HD", 0)
		h.e.Channel("UK | NEWS", "UK - TIDE NEWS HD", 0)
		h.e.Channel("CA | NEWS", "CA - TIDE NEWS HD", 0)
		h.e.Channel("UK | FILM", "UK - PIER ONE", 0)
	})
	h.c.Refresh()
	h.until("the new channels", func() bool { _, ok := h.c.Playable().Channel("c:uk:pier-one"); return ok })
	match := func(text string) api.BringMatch {
		t.Helper()
		b, err := json.Marshal(api.BringRequest{Text: text})
		if err != nil {
			t.Fatal(err)
		}
		var out api.BringMatch
		rec := h.want(200, "POST", "/api/bring/match", "sam", string(b), &out)
		if strings.Contains(rec.Body.String(), "canary") {
			t.Error("the answer has the login of a playlist")
		}
		return out
	}
	say := func(rows []api.BroughtRow) (out []string) {
		for _, r := range rows {
			s := r.How + " " + r.Key
			if r.How == "unsure" {
				s = "unsure"
				for _, c := range r.Cards {
					s += " " + c.Key
				}
			}
			out = append(out, s)
		}
		return out
	}
	got := match("US| Forbidden News FHD\nHarbor Toons\n5\n\nUS - TIDE NEWS HD\nUK: Tide News\nPier One\nNobody Knows This Qqq\n")
	// The 5 is the channel with that number here, or the provider's row, which stands behind the same line.
	want := []string{"sure " + news, "sure " + toons, "unsure c:ca:tide-news c:us:tide-news", "sure c:us:tide-news", "sure c:uk:tide-news", "unsure c:uk:pier-one", "none "}
	if s := say(got.Lists[0].Rows); got.Format != "names" || !slices.Equal(s, want) {
		t.Errorf("names: %q\nwant   %q", s, want)
	}
	got = match("#EXTM3U\n#EXTINF:-1 tvg-id=\"g1\" group-title=\"Favorites\",US - FORBIDDEN NEWS HD\nhttp://box.test/canary/canary/1.ts\n" +
		"#EXTINF:-1 group-title=\"Sea, sand\",Whatever\nhttp://box.test/canary/canary/2.ts?x=1\n")
	if got.Format != "m3u" || len(got.Lists) != 2 || got.Lists[0].For != "favorites" || got.Lists[1].Name != "Sea, sand" || got.Lists[1].For != "list" {
		t.Errorf("m3u: %+v", got.Lists)
	}
	if s := say(got.Lists[1].Rows); s[0] == "sure "+toons || !strings.Contains(s[0], toons) { // the number alone may be another row by now
		t.Errorf("by its number under another name: %q", s)
	}
	got = match(`{"favorites":[{"name":"Harbor Toons","stream_id":2},"Tide News"],"hidden_groups":["USA | NEWS","FOR ADULTS"],"playlists":[{"name":"Mornings","channels":["US - TIDE NEWS HD"]}]}`)
	if len(got.Lists) != 2 || got.Lists[0].For != "favorites" || got.Lists[1].Name != "Mornings" {
		t.Fatalf("json: %+v", got.Lists)
	}
	if s := say(got.Lists[0].Rows); !slices.Equal(s, []string{"sure " + toons, "sure c:us:tide-news"}) { // of three the household's own country
		t.Errorf("json: %q", s)
	}
	if s := say(got.Groups); !slices.Equal(s, []string{"sure group:USA | NEWS", "unsure group:XXX | FOR ADULTS"}) {
		t.Errorf("groups: %q", s)
	}
	h.want(400, "POST", "/api/bring/match", "sam", `{"text":"  "}`, nil)

	h.want(204, "PUT", "/api/bring", "sam", fmt.Sprintf(`{"profile":%q,"favorites":[%q],"hidden":["group:XXX | FOR ADULTS"],"lists":[{"name":"Mornings","keys":["c:us:tide-news"]}]}`, h.ids["theo"], toons), nil)
	var lib api.Library
	if h.want(200, "GET", "/api/library", "theo", "", &lib); len(lib.Favorites) != 1 || len(lib.Lists) != 1 || lib.Lists[0].Name != "Mornings" {
		t.Errorf("%+v %+v", lib.Favorites, lib.Lists)
	}
	h.want(400, "PUT", "/api/bring", "sam", `{"favorites":["group:USA | NEWS"]}`, nil)
	h.want(403, "PUT", "/api/bring", "theo", `{}`, nil)
}
