package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
)

func (h *kidsHouse) lock(keys ...string) {
	h.t.Helper()
	b, err := json.Marshal(map[string]any{"keys": keys, "set": map[string]any{"locked": true}})
	if err != nil {
		h.t.Fatal(err)
	}
	h.want(200, "POST", "/api/channels/edit", "sam", string(b), nil)
}

func refusedAs(t *testing.T, rec *httptest.ResponseRecorder) api.ErrorBody {
	t.Helper()
	var e api.Error
	if rec.Code != http.StatusForbidden {
		return api.ErrorBody{}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &e); err != nil {
		t.Fatal(err)
	}
	return e.Error
}

// Whatever is refused because a channel is locked says what the PIN is to be typed for, and with the right one for that the same
// request is let through. That is all the pad of an app does, and it is the usual case: a screen asks every time.
func TestWhatThePadSendsOpensWhatWasRefused(t *testing.T) {
	h := newKidsHouse(t)
	now := time.Now()
	record := func(title string, start time.Time) string {
		return fmt.Sprintf(`{"channel":%q,"start":%d,"stop":%d,"title":%q}`, news, start.Unix(), start.Add(time.Hour).Unix(), title)
	}
	var rec, gone api.Recording
	h.want(200, "POST", "/api/recordings", "sam", record("Forbidden Evening", now.Add(5*time.Hour)), &rec)
	h.want(200, "POST", "/api/recordings", "sam", record("Forbidden Morning", now.Add(15*time.Hour)), &gone)
	var show, over api.Series
	h.want(200, "POST", "/api/series", "sam", fmt.Sprintf(`{"channel":%q,"title":"Forbidden Evening"}`, news), &show)
	h.want(200, "POST", "/api/series", "sam", fmt.Sprintf(`{"channel":%q,"title":"Forbidden Hour"}`, news), &over)
	var games api.Events
	h.want(200, "GET", "/api/events?when=today", "sam", "", &games)
	game := ""
	for _, g := range games.Events {
		game = g.Key
	}
	if game == "" {
		t.Fatalf("the test needs a game: %+v", games)
	}
	h.lock(news, slot)
	play := func(key string) string {
		return fmt.Sprintf(`{"target":{"key":%q},"caps":{"mse":true},"quality":"auto"}`, key)
	}
	for _, c := range [][3]string{
		{"POST", "/api/play", play(news)},
		{"POST", "/api/play", play(game)},
		{"POST", "/api/play", play(rec.Card.Key)},
		{"GET", fmt.Sprintf("/api/channels/%s/program?start=%d", news, now.Unix()), ""},
		{"POST", "/api/recordings", record("Another", now.Add(25*time.Hour))},
		{"POST", "/api/recordings", fmt.Sprintf(`{"channel":%q,"event":%q,"start":%d,"stop":%d,"title":"x"}`, game, game, now.Add(-time.Minute).Unix(), now.Add(time.Hour).Unix())},
		{"PUT", fmt.Sprintf("/api/recordings/%d", rec.ID), record("x", now.Add(6*time.Hour))},
		{"PUT", fmt.Sprintf("/api/recordings/%d/keep", rec.ID), `{"keep":true}`},
		{"POST", fmt.Sprintf("/api/recordings/%d/stop", rec.ID), ""},
		{"DELETE", fmt.Sprintf("/api/recordings/%d", gone.ID), ""},
		{"POST", "/api/series/try", fmt.Sprintf(`{"channel":%q,"title":"Forbidden Night"}`, news)},
		{"POST", "/api/series", fmt.Sprintf(`{"channel":%q,"title":"Forbidden Night"}`, news)},
		{"PUT", fmt.Sprintf("/api/series/%d", show.ID), fmt.Sprintf(`{"channel":%q,"title":"Forbidden Evening","every":true}`, news)},
		{"POST", fmt.Sprintf("/api/series/%d/record", show.ID), fmt.Sprintf(`{"start":%d}`, now.Unix())},
		{"DELETE", fmt.Sprintf("/api/series/%d", over.ID), ""},
	} {
		name := c[0] + " " + c[1] + " " + c[2]
		body := c[2]
		if body == "" && c[0] != "GET" {
			body = "{}"
		}
		no := refusedAs(t, h.do(c[0], c[1], "sam", body))
		if no.Code != "locked" || no.Key == "" {
			t.Errorf("%s without the PIN: %+v", name, no)
			continue
		}
		h.want(200, "POST", "/api/unlock", "sam", fmt.Sprintf(`{"pin":"1234","what":"channels","key":%q}`, no.Key), nil)
		if again := refusedAs(t, h.do(c[0], c[1], "sam", body)); again.Code == "locked" {
			t.Errorf("%s with the PIN for %s: still locked, now for %s", name, no.Key, again.Key)
		}
		h.want(200, "DELETE", "/api/unlock", "sam", "", nil)
	}
}

// Two recordings want one hour, and the one that wins is of a locked channel: the list says of the other that something is in
// its way, and nobody who may not hear of it reads what.
func TestNoListNamesTheRecordingThatIsInTheWay(t *testing.T) {
	h := newKidsHouse(t)
	at := time.Now().Add(20 * time.Hour)
	add := func(channel, title string, must bool) *httptest.ResponseRecorder {
		return h.want(200, "POST", "/api/recordings", "sam", fmt.Sprintf(`{"channel":%q,"start":%d,"stop":%d,"title":%q,"must":%v}`, channel, at.Unix(), at.Add(time.Hour).Unix(), title, must), nil)
	}
	add("c:us:unspeakable-tv", "Midnight Bout", true) // this one has no archive to fetch it from
	if body := add(toons, "Harbor Pups", false).Body.String(); !strings.Contains(body, "Overlaps Midnight Bout") {
		t.Fatalf("the test needs two at one hour: %s", body)
	}
	h.lock("c:us:unspeakable-tv")
	for _, who := range []string{"sam", "mila", "theo"} {
		for _, p := range []string{"/api/recordings", "/api/library", "/api/series", "/api/boot?with=home", "/api/line"} {
			if body := h.do("GET", p, who, "").Body.String(); strings.Contains(body, "Midnight Bout") {
				t.Errorf("%s reads it at %s", who, p)
			}
		}
		if body := h.do("GET", "/api/recordings", who, "").Body.String(); !strings.Contains(body, "Overlaps another recording") {
			t.Errorf("%s reads nothing of it: %s", who, body)
		}
	}
	if body := add(toons, "Harbor Pups", false).Body.String(); strings.Contains(body, "Midnight") || !strings.Contains(body, "Overlaps another recording") {
		t.Errorf("asking for it again: %s", body)
	}
}

// The provider drops a locked channel, or a whole locked group, for a day, or gives the group another name. On a shared
// screen what was recorded and watched there says as little as before, nothing plays, and no lock comes off without the PIN.
func TestALockHoldsWhileTheProviderChangesItsLists(t *testing.T) {
	const group = "/api/groups/group:USA%20%7C%20NEWS"
	set := func(h *kidsHouse) {
		sam := h.ids["sam"]
		later := time.Now().Add(3 * time.Hour).Unix()
		h.want(200, "POST", "/api/recordings", "sam", fmt.Sprintf(`{"channel":%q,"start":%d,"stop":%d,"title":"Forbidden Evening"}`, news, later, later+3600), nil)
		h.want(200, "POST", "/api/series", "sam", fmt.Sprintf(`{"channel":%q,"title":"Forbidden Evening"}`, news), nil)
		h.want(204, "PUT", fmt.Sprintf("/api/reminders/%s@%d", news, later), "sam", fmt.Sprintf(`{"channel":%q,"start":%d,"title":"Forbidden Evening","before":5}`, news, later), nil)
		if err := h.st.AddWatched(ctx, sam, store.Watched{Key: "r:1", At: time.Now().Unix(), Secs: 900, Snap: store.Snap{Kind: "recording", Title: "Forbidden Evening"}}); err != nil {
			h.t.Fatal(err)
		}
		if _, err := h.st.LogLine(ctx, store.LineEntry{Who: "Sam", What: "Forbidden Evening", Key: news, Channel: news}); err != nil {
			h.t.Fatal(err)
		}
	}
	look := func(t *testing.T, h *kidsHouse) {
		t.Helper()
		for _, p := range []string{"/api/recordings", "/api/history", "/api/series", "/api/reminders", "/api/line/log", "/api/library", "/api/home", "/api/channels/" + news, "/api/search?q=forbidden", "/api/guide?scope=all"} {
			if rec := h.do("GET", p, "sam", ""); strings.Contains(rec.Body.String(), "Forbidden Evening") {
				t.Errorf("told by %s: %s", p, rec.Body)
			}
		}
		if no := refusedAs(t, h.do("POST", "/api/recordings/1/stop", "sam", "{}")); no.Code != "locked" {
			t.Errorf("stopping its recording: %+v", no)
		}
		for _, x := range [][3]string{{"GET", "/api/export", ""}, {"POST", "/api/import", "{}"}, {"PUT", "/api/profiles/" + h.ids["sam"], `{"name":"Sam","kind":"adult","pin":"0000"}`}} {
			if no := refusedAs(t, h.do(x[0], x[1], "sam", x[2])); no.Code != "settings_locked" {
				t.Errorf("%s %s asks for nothing: %+v", x[0], x[1], no)
			}
		}
	}
	reads := func(h *kidsHouse, what string, change func(), is func() bool) {
		h.t.Helper()
		h.e.Edit(change)
		h.c.Refresh()
		h.until(what, is)
	}
	gone := func(h *kidsHouse) func() bool {
		return func() bool { _, ok := h.c.Playable().Channel(news); return !ok }
	}
	drop := func(h *kidsHouse) func() { return func() { h.e.Live = slices.Clone(h.e.Live[1:]) } }

	t.Run("a channel is away", func(t *testing.T) {
		h := newKidsHouse(t)
		set(h)
		h.lock(news)
		look(t, h)
		reads(h, "the list without it", drop(h), gone(h))
		look(t, h)
		for _, x := range [][3]string{{"PUT", "/api/channels/" + news, `{"locked":false}`}, {"DELETE", "/api/channels/" + news, "{}"}} {
			if no := refusedAs(t, h.do(x[0], x[1], "sam", x[2])); no.Code != "settings_locked" {
				t.Errorf("%s takes the lock off: %+v", x[0], no)
			}
		}
		var boot api.Boot
		if h.want(200, "GET", "/api/boot", "sam", "", &boot); !boot.Locks.Any {
			t.Error("nothing is locked, it says")
		}
		h.want(200, "POST", "/api/unlock", "sam", `{"pin":"1234","what":"settings"}`, nil)
		h.want(200, "PUT", "/api/channels/"+news, "sam", `{"locked":false}`, nil)
		if body := h.do("GET", "/api/recordings", "sam", "").Body.String(); !strings.Contains(body, "Forbidden Evening") {
			t.Errorf("the lock is off, and it is still shut: %s", body)
		}
	})
	t.Run("a group goes by another name", func(t *testing.T) {
		h := newKidsHouse(t)
		set(h)
		h.want(200, "PUT", group, "sam", `{"name":"Headlines","locked":true}`, nil)
		look(t, h)
		reads(h, "the new name", func() {
			all := slices.Clone(h.e.Categories["live"])
			i := slices.IndexFunc(all, func(c model.RawCategory) bool { return c.Name == "USA | NEWS" })
			all[i].Name = "US | NEWS"
			h.e.Categories["live"] = all
		}, func() bool { return h.c.Current().ScopeOf("group:US | NEWS") != nil })
		look(t, h)
		if no := refusedAs(t, h.do("POST", "/api/play", "sam", fmt.Sprintf(`{"target":{"key":%q},"caps":{"mse":true},"quality":"auto"}`, news))); no.Code != "locked" {
			t.Errorf("it plays: %+v", no)
		}
		var all api.Groups
		h.want(200, "GET", "/api/groups", "sam", "", &all)
		i := slices.IndexFunc(all.Groups, func(g api.Group) bool { return g.ID == "group:US | NEWS" })
		if i < 0 || !all.Groups[i].Locked || all.Groups[i].Name != "Headlines" || slices.ContainsFunc(all.Groups, func(g api.Group) bool { return g.Gone }) {
			t.Errorf("%+v", all.Groups)
		}
	})
	t.Run("a group is away with all that it had", func(t *testing.T) {
		h := newKidsHouse(t)
		set(h)
		h.want(200, "PUT", group, "sam", `{"locked":true}`, nil)
		reads(h, "the list without it", drop(h), gone(h))
		look(t, h)
		find := func() *api.Group {
			var all api.Groups
			h.want(200, "GET", "/api/groups", "sam", "", &all)
			for i := range all.Groups {
				if all.Groups[i].ID == "group:USA | NEWS" {
					return &all.Groups[i]
				}
			}
			return nil
		}
		if g := find(); g == nil || !g.Gone || !g.Locked || g.Name != "USA | NEWS" || g.Kind != "group" {
			t.Fatalf("nothing tells of a lock that has nothing to hold: %+v", g)
		}
		for _, x := range [][3]string{{"DELETE", group, "{}"}, {"PUT", group, `{"locked":false}`}} {
			if no := refusedAs(t, h.do(x[0], x[1], "sam", x[2])); no.Code != "settings_locked" {
				t.Errorf("%s takes the lock off: %+v", x[0], no)
			}
		}
		// With the PIN it comes off, and then the last PIN may go as well.
		h.want(200, "POST", "/api/unlock", "sam", `{"pin":"1234","what":"settings"}`, nil)
		var g api.Group
		if h.want(200, "PUT", group, "sam", `{"locked":false}`, &g); g.Locked || !g.Gone {
			t.Errorf("%+v", g)
		}
		if g := find(); g != nil {
			t.Errorf("it is still there: %+v", g)
		}
		for _, kid := range []string{"mila", "theo"} {
			h.want(204, "DELETE", "/api/profiles/"+h.ids[kid], "sam", "{}", nil)
		}
		h.want(200, "PUT", "/api/profiles/"+h.ids["sam"], "sam", `{"name":"Sam","kind":"adult","pin":""}`, nil)
	})
}

// Yesterday's game is in no list any more, and neither is a recording that was deleted: where they were on a locked channel
// their names are in the history all the same, and in the house log.
func TestWhatIsOverOnALockedChannelHasNoName(t *testing.T) {
	h := newKidsHouse(t)
	var games api.Events
	h.want(200, "GET", "/api/events?when=today", "sam", "", &games)
	for _, g := range games.Events {
		item, ok := h.c.Playable().Item(g.Key, false)
		if !ok || len(item.Sources) == 0 {
			t.Fatalf("a game is saved without what it was on: %+v", item)
		}
		s := api.SnapOf(item)
		if err := h.st.AddWatched(ctx, h.ids["sam"], store.Watched{Key: "e:20200101:over", At: time.Now().Unix(), Secs: 900, Snap: store.Snap{Kind: s.Kind, Title: "Forbidden Final", Sources: s.Sources}}); err != nil {
			t.Fatal(err)
		}
	}
	for _, e := range []store.LineEntry{
		{Who: "Sam", What: "Forbidden Final", Key: "e:20200101:over", Channel: slot, Why: "Kids switched to Harbor Toons", After: toons},
		{Who: "Sam", What: "Harbor Toons", Key: toons, Channel: toons, Why: "Sam switched to Forbidden Final", After: slot},
		{Who: "Sam", What: "Harbor Toons", Key: toons, Channel: toons, Why: "Sam switched to Harbor Pups", After: toons},
	} {
		if _, err := h.st.LogLine(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	read := func(p string) string { return h.want(200, "GET", p, "sam", "", nil).Body.String() }
	if !strings.Contains(read("/api/history"), "Forbidden Final") || strings.Count(read("/api/line/log"), "Forbidden Final") != 2 {
		t.Fatal("the test looks at nothing")
	}
	h.lock(slot)
	for _, p := range []string{"/api/history", "/api/line/log"} {
		if body := read(p); strings.Contains(body, "Forbidden Final") {
			t.Errorf("%s: %s", p, body)
		}
	}
	if body := read("/api/line/log"); !strings.Contains(body, "Sam switched to something else") || !strings.Contains(body, "Sam switched to Harbor Pups") {
		t.Errorf("the reasons: %s", body)
	}
	// The provider can take the whole slot down when the game is over.
	h.e.Edit(func() { h.e.Live = slices.Clone(h.e.Live[:3]) })
	h.c.Refresh()
	h.until("the list without the slot", func() bool { _, ok := h.c.Playable().Channel(slot); return !ok })
	if body := read("/api/history"); strings.Contains(body, "Forbidden Final") {
		t.Errorf("history while the slot is away: %s", body)
	}
}

// "All of them" is what somebody has read: a list by names, not whatever a word finds in the listings of the hours to come.
func TestAllOfAListIsTheListThatWasShown(t *testing.T) {
	h := newKidsHouse(t)
	count := func(q string) int {
		t.Helper()
		var out api.ChannelsChanged
		h.want(200, "POST", "/api/channels/edit", "sam", fmt.Sprintf(`{"where":{"scope":"all","q":%q},"set":{"locked":true},"try":true}`, q), &out)
		return out.Count
	}
	shown := func(query string) int {
		t.Helper()
		var g api.GuideWindow
		h.want(200, "GET", "/api/guide?scope=all&"+query, "sam", "", &g)
		return g.Total
	}
	if shown("q=morty") != 1 { // it is on in two hours
		t.Fatal("the test looks at nothing")
	}
	if n := count("morty"); n != 0 || shown("q=morty&names=1") != 0 {
		t.Errorf("%d channels would be locked for what they show, %d shown", n, shown("q=morty&names=1"))
	}
	if n := count("harbor"); n != 1 || shown("q=harbor&names=1") != 1 {
		t.Errorf("by name: %d, shown %d", n, shown("q=harbor&names=1"))
	}
	h.want(200, "POST", "/api/channels/edit", "sam", `{"where":{"scope":"all","q":"morty"},"set":{"locked":true}}`, nil)
	if h.c.Current().Live.Locks() {
		t.Error("something is locked")
	}
}

// A change that is refused has changed nothing, whatever part of it was wrong.
func TestARefusedChangeChangesNothing(t *testing.T) {
	h := newKidsHouse(t)
	h.want(200, "PUT", "/api/channels/"+toons, "sam", `{"name":"Toons"}`, nil)
	for _, x := range [][3]string{
		{"PUT", "/api/channels/" + news, `{"name":"Half","guide":{"guide":"nobody","id":"x"}}`},
		{"POST", "/api/channels/edit", fmt.Sprintf(`{"keys":[%q],"reset":true,"set":{"guide":{"guide":"nobody","id":"x"}}}`, toons)},
		{"POST", "/api/channels/edit", fmt.Sprintf(`{"keys":[%q],"set":{"locked":true,"hidden":true,"number":-1}}`, news)},
		{"POST", "/api/channels/edit", fmt.Sprintf(`{"keys":[%q],"set":{"locked":true},"into":["fav","list:99"]}`, news)},
		{"PUT", "/api/scopes/hidden", `{"sort":"name","hidden":true}`},
	} {
		if rec := h.do(x[0], x[1], "sam", x[2]); rec.Code < 400 {
			t.Fatalf("%s %s is not refused: %s", x[1], x[2], rec.Body)
		}
	}
	all, err := h.st.ChannelEdits(ctx)
	if err != nil || len(all) != 1 || all[0].Key != toons || all[0].Name != "Toons" {
		t.Errorf("kept: %+v %v", all, err)
	}
	hidden, err := h.st.Hidden(ctx, h.ids["sam"])
	if err != nil || len(hidden) != 0 {
		t.Errorf("hidden: %+v %v", hidden, err)
	}
	if by, _, err := h.st.Sorts(ctx, h.ids["sam"]); err != nil || len(by) != 0 {
		t.Errorf("sorted: %v %v", by, err)
	}
	fav, err := h.st.Favorites(ctx, h.ids["sam"])
	if err != nil || len(fav) != 0 {
		t.Errorf("favorites: %+v %v", fav, err)
	}
}

// A number beside a name that belongs to another channel makes both of them possible. Where every row is numbered
// some other way than here, as in an app that goes to the provider past the engine, the numbers say nothing.
func TestANumberThatSaysSomethingElse(t *testing.T) {
	h := newKidsHouse(t)
	h.e.Edit(func() {
		h.e.Channel("USA | NEWS", "US - TIDE NEWS HD", 0) // row 5
		h.e.Channel("UK | NEWS", "UK - TIDE NEWS HD", 0)  // row 6
		for i := range 8 {
			h.e.Channel("USA | SPORTS", fmt.Sprintf("US - TIDE SPORTS %d HD", i+1), 0) // rows 7 to 14
		}
		h.e.Live[1].Num = 777 // Harbor Toons in the provider's list
	})
	h.c.Refresh()
	h.until("the new channels", func() bool { _, ok := h.c.Playable().Channel("c:us:tide-sports-8"); return ok })
	match := func(text string) []string {
		t.Helper()
		b, err := json.Marshal(api.BringRequest{Text: text})
		if err != nil {
			t.Fatal(err)
		}
		var got api.BringMatch
		h.want(200, "POST", "/api/bring/match", "sam", string(b), &got)
		var out []string
		for _, l := range got.Lists {
			for _, r := range l.Rows {
				s := r.How
				for _, c := range r.Cards {
					s += " " + strings.TrimPrefix(c.Key, "c:")
				}
				out = append(out, s)
			}
		}
		return out
	}
	number := func(key string) int { c, _ := h.c.Playable().Channel(key); return c.Number }
	row := func(name string, id int) string { return fmt.Sprintf(`{"name":%q,"stream_id":%d}`, name, id) }
	for name, c := range map[string]struct {
		text string
		want []string
	}{
		"the number is that of the one in the UK": {"[" + row("Tide News", 6) + "]", []string{"unsure us:tide-news uk:tide-news"}},
		"and so in a playlist":                    {"#EXTM3U\n#EXTINF:-1,Tide News\nhttp://box.test/u/p/6.ts\n", []string{"unsure us:tide-news uk:tide-news"}},
		"a name with its country":                 {"[" + row("US - TIDE NEWS HD", 6) + "]", []string{"unsure us:tide-news uk:tide-news"}},
		"it is that of the same one":              {"[" + row("Tide News", 5) + "]", []string{"sure us:tide-news"}},
		"it is nobody's here":                     {"[" + row("Tide News", 60_000) + "]", []string{"sure us:tide-news"}},
		"all are numbered some other way": {"[" + row("Tide Sports 1", 8) + "," + row("Tide Sports 2", 9) + "," + row("Tide Sports 3", 10) + "," + row("Tide Sports 4", 11) + "," + row("Tide Sports 5", 12) + "," + row("Tide News", 6) + "]",
			[]string{"sure us:tide-sports-1", "sure us:tide-sports-2", "sure us:tide-sports-3", "sure us:tide-sports-4", "sure us:tide-sports-5", "sure us:tide-news"}},
		"a number in the provider's list alone":        {"777", []string{"unsure us:harbor-toons"}},
		"a row by its number, which the file calls so": {`[{"stream_id":2}]`, []string{"sure us:harbor-toons"}},
		"a number that nobody has":                     {"4040", []string{"none"}},
	} {
		if got := match(c.text); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	// A number alone: the channel that has it here, and the row that has it with the provider.
	for n := 1; n <= 14; n++ {
		var here, theirs string
		for _, c := range h.c.Current().Live.Channels {
			if c.Number == n {
				here = strings.TrimPrefix(c.Key, "c:")
			}
		}
		if key, ok := h.c.Current().KeyOf(model.SourceID(fmt.Sprint("live:", n))); ok {
			theirs = strings.TrimPrefix(key, "c:")
		}
		want := "unsure " + here + " " + theirs
		switch {
		case here == theirs || theirs == "":
			want = "sure " + here
		case here == "":
			want = "unsure " + theirs
		}
		if got := match(fmt.Sprint(n)); got[0] != want {
			t.Errorf("%d: %q, want %q", n, got[0], want)
		}
	}
	h.want(200, "PUT", "/api/channels/"+toons, "sam", `{"number":777}`, nil)
	if got := match("777"); number(toons) != 777 || got[0] != "sure us:harbor-toons" {
		t.Errorf("the same here and there: %q", got)
	}
}
