package app

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/catalog/catalogtest"
	"github.com/Exploitacious/tallylamp/internal/config"
	"github.com/Exploitacious/tallylamp/internal/store"
)

type listsHouse struct {
	*kidsHouse
	on, was, gone, next int64 // starts: on the news now, on it yesterday, on the toons this morning, coming on the news
}

// newListsHouse has a past: the news keeps two days of it, the toons keep none.
func newListsHouse(t *testing.T) listsHouse {
	now := time.Now().Truncate(time.Minute)
	was, gone, next := now.Add(-20*time.Hour), now.Add(-7*time.Hour), now.Add(3*time.Hour)
	h := newKidsHouse(t, func(e *catalogtest.Engine) {
		e.Program(1, "Harbor Yesterday", was, was.Add(time.Hour))
		e.Program(1, "Harbor Tomorrow", next, next.Add(time.Hour))
		e.Program(2, "Harbor Morning", gone, gone.Add(time.Hour))
	})
	// What is on was listed by the house itself, at its own moment: the guide says when it began.
	var detail api.ChannelDetail
	h.want(200, "GET", "/api/channels/"+news, "sam", "", &detail)
	on := int64(0)
	for _, p := range detail.Schedule {
		if p.Title == "Forbidden Evening" {
			on = p.Start
		}
	}
	return listsHouse{kidsHouse: h, on: on, was: was.Unix(), gone: gone.Unix(), next: next.Unix()}
}

func (h listsHouse) library(who string) api.Library {
	h.t.Helper()
	var l api.Library
	h.want(200, "GET", "/api/library", who, "", &l)
	return l
}

func programsSaid(l api.Library) (out []string) {
	for _, p := range l.Programs {
		out = append(out, p.Card.Title+": "+p.State)
	}
	slices.Sort(out)
	return out
}

func refusedWith(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status || !strings.Contains(rec.Body.String(), `"`+code+`"`) {
		t.Errorf("want %d %s: %d %s", status, code, rec.Code, rec.Body)
	}
}

// A program is saved by its channel and start, comes back with what it can still do, locked and kids'
// rules hold, a kind can be emptied and put back, and what nothing can play leaves after a week.
func TestProgramsOnMyList(t *testing.T) {
	h := newListsHouse(t)
	save := func(who, channel string, start int64) *httptest.ResponseRecorder {
		return h.do("PUT", fmt.Sprintf("/api/watchlist/%s@%d", channel, start), who, "")
	}
	for _, start := range []int64{h.on, h.was, h.next} {
		if rec := save("sam", news, start); rec.Code != 204 {
			t.Fatalf("saving %d: %d %s", start, rec.Code, rec.Body)
		}
	}
	refusedWith(t, save("sam", toons, h.gone), 409, "over")
	refusedWith(t, save("sam", news, h.was+60), 404, "not_found")
	refusedWith(t, save("mila", news, h.was), 404, "not_found") // a channel that is not for them
	h.want(204, "PUT", "/api/watchlist/m:the-forbidden-lantern-2026", "sam", "", nil)
	h.want(204, "PUT", "/api/watchlist/s:forbidden-floor-2020", "sam", "", nil)

	l := h.library("sam")
	if got := programsSaid(l); !slices.Equal(got, []string{"Forbidden Evening: on", "Harbor Tomorrow: coming", "Harbor Yesterday: archive"}) {
		t.Fatalf("%v", got)
	}
	if len(l.Watchlist) != 2 {
		t.Errorf("films and shows stay apart: %+v", l.Watchlist)
	}
	for _, p := range l.Programs {
		if p.Start == h.was && (p.Card.Play == nil || p.Card.Play.Start != h.was || p.Card.Play.Stop != h.was+3600 || p.Until != h.was+2*24*3600 || !p.Card.Listed) {
			t.Errorf("yesterday's: %+v", p)
		}
	}
	var detail api.ProgramDetail
	h.want(200, "GET", fmt.Sprintf("/api/channels/%s/program?start=%d", news, h.was), "sam", "", &detail)
	if !detail.Saved || !detail.Savable {
		t.Errorf("the sheet: %+v", detail)
	}

	// Emptying one kind leaves the others, and it comes back.
	var n api.WatchlistEmptied
	h.want(200, "DELETE", "/api/watchlist?kind=programs", "sam", "", &n)
	if l := h.library("sam"); n.Count != 3 || len(l.Programs) != 0 || len(l.Watchlist) != 2 {
		t.Fatalf("%d %d %d", n.Count, len(l.Programs), len(l.Watchlist))
	}
	h.want(200, "DELETE", "/api/watchlist?kind=programs", "sam", "", &n) // nothing there: the way back stays
	h.want(200, "DELETE", "/api/watchlist?kind=films", "sam", "", &n)
	h.want(200, "POST", "/api/watchlist/restore?kind=programs", "sam", "", &n)
	if l := h.library("sam"); n.Count != 3 || len(l.Programs) != 3 || len(l.Watchlist) != 1 || l.Watchlist[0].Kind != "show" {
		t.Fatalf("restored %d: %v %+v", n.Count, programsSaid(l), l.Watchlist)
	}
	h.want(200, "DELETE", "/api/watchlist?kind=all", "sam", "", &n)
	h.want(200, "POST", "/api/watchlist/restore?kind=all", "sam", "", &n)
	// What can be put back is what that press took: the movie went with an earlier one.
	if l = h.library("sam"); len(l.Programs) != 3 || len(l.Watchlist) != 1 {
		t.Fatalf("all of it: %v %+v", programsSaid(l), l.Watchlist)
	}
	// Only what is named: what was saved after it was counted stays.
	show, one := l.Watchlist[0].Key, l.Programs[0].Key
	h.want(204, "PUT", "/api/watchlist/m:the-forbidden-lantern-2026", "sam", "", nil)
	h.want(200, "DELETE", "/api/watchlist?kind=all", "sam", fmt.Sprintf(`{"keys":[%q,%q]}`, show, one), &n)
	if l = h.library("sam"); n.Count != 2 || len(l.Programs) != 2 || len(l.Watchlist) != 1 || l.Watchlist[0].Kind != "film" {
		t.Fatalf("%d named: %v %+v", n.Count, programsSaid(l), l.Watchlist)
	}
	h.want(200, "DELETE", "/api/watchlist?kind=all", "sam", `{"keys":[]}`, &n)
	if n.Count != 0 {
		t.Errorf("nothing named took %d", n.Count)
	}
	h.want(200, "POST", "/api/watchlist/restore?kind=all", "sam", "", &n)
	if l = h.library("sam"); n.Count != 2 || len(l.Programs) != 3 || len(l.Watchlist) != 2 {
		t.Fatalf("%d back: %v %+v", n.Count, programsSaid(l), l.Watchlist)
	}
	refusedWith(t, h.do("DELETE", "/api/watchlist", "sam", ""), 400, "bad_request")

	// What a grown-up saved says nothing to a child who gets the profile's list, and nothing on a locked channel.
	if err := h.st.SaveProgram(ctx, store.SavedProgram{Profile: h.ids["mila"], Channel: news, Start: h.on, Stop: h.on + 7200, Title: "Forbidden Evening"}); err != nil {
		t.Fatal(err)
	}
	if body := h.do("GET", "/api/library", "mila", "").Body.String(); strings.Contains(body, "Forbidden") {
		t.Errorf("a child was told: %s", body)
	}
	h.want(200, "PUT", "/api/channels/"+news, "sam", `{"locked":true}`, nil)
	body := h.do("GET", "/api/library", "sam", "").Body.String()
	if strings.Contains(body, "Forbidden Evening") || strings.Contains(body, "Harbor Yesterday") || strings.Contains(body, "Harbor Tomorrow") || !strings.Contains(body, `"Locked"`) {
		t.Errorf("locked: %s", body)
	}
	if rec := save("sam", news, h.was); rec.Code != 403 || !strings.Contains(rec.Body.String(), `"key":"`+news+`"`) {
		t.Errorf("saving on a locked channel: %d %s", rec.Code, rec.Body)
	}
	h.want(204, "DELETE", fmt.Sprintf("/api/watchlist/%s@%d", news, h.was), "sam", "", nil)

	// Nothing can play what the archive has let go of; a week later it leaves by itself.
	old := time.Now().Add(-72 * time.Hour).Unix()
	if err := h.st.SaveProgram(ctx, store.SavedProgram{Profile: h.ids["sam"], Channel: toons, Start: old, Stop: old + 3600, Title: "Harbor Long Ago"}); err != nil {
		t.Fatal(err)
	}
	states := func() (out []string) {
		for _, p := range h.library("sam").Programs {
			if p.Start == old {
				out = append(out, p.State, p.Goes)
			}
		}
		return out
	}
	sweep := func() {
		t.Helper()
		if err := h.app.Catalog.Browse.SweepSaved(ctx); err != nil {
			t.Fatal(err)
		}
	}
	sweep()
	if got := states(); len(got) != 2 || got[0] != "gone" || !strings.HasPrefix(got[1], "Will be removed on ") {
		t.Fatalf("%v", got)
	}
	if err := h.st.LoseProgram(ctx, h.ids["sam"], toons, old, time.Now().Add(-8*24*time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	sweep()
	if got := states(); len(got) != 0 {
		t.Errorf("still there: %v", got)
	}
}

// The history can leave out what nothing can play, by the request or by the person, in full pages.
func TestHistoryWithoutWhatIsGone(t *testing.T) {
	h := newListsHouse(t)
	add := func(key, kind, title string, at int64) {
		t.Helper()
		if err := h.st.AddWatched(ctx, h.ids["sam"], store.Watched{Key: key, At: at, Secs: 600, Screen: title, Snap: store.Snap{Kind: kind, Title: title}}); err != nil {
			t.Fatal(err)
		}
	}
	add(news, "channel", "kept", h.was+1800)
	add(toons, "channel", "not kept", h.gone+1800)
	add("m:the-forbidden-lantern-2026", "film", "a film that is listed", h.gone+100)
	add("m:a-film-that-left-1999", "film", "Left Long Ago", h.gone+200)
	add("r:999", "", "", h.gone+300) // as the player keeps a recording: with no name
	titles := func(path string) (out []string, got api.History) {
		t.Helper()
		h.want(200, "GET", path, "sam", "", &got)
		for _, i := range got.Items {
			out = append(out, i.Card.Key)
		}
		slices.Sort(out)
		return out, got
	}
	all, _ := titles("/api/history")
	if len(all) != 5 {
		t.Fatalf("%v", all)
	}
	var plain api.History
	h.want(200, "GET", "/api/history", "sam", "", &plain)
	for _, i := range plain.Items {
		if i.Card.Title == "" {
			t.Errorf("a line without a name: %+v", i.Card)
		}
	}
	left, got := titles("/api/history?playable=1")
	if !slices.Equal(left, []string{news, "m:the-forbidden-lantern-2026"}) {
		t.Fatalf("%v", left)
	}
	for _, i := range got.Items {
		if i.Card.Key == news && (i.Then != "Harbor Yesterday" || i.Replay == nil || i.Replay.Start != h.was || i.Replay.Stop != h.was+3600) {
			t.Errorf("what was on: %+v %+v", i.Then, i.Replay)
		}
	}
	h.want(200, "PUT", "/api/prefs", "sam", `{"historyPlayable":true}`, nil)
	if n, _ := titles("/api/history"); len(n) != 2 {
		t.Errorf("by the person: %v", n)
	}
	if n, _ := titles("/api/history?playable=0"); len(n) != 5 {
		t.Errorf("the request says otherwise: %v", n)
	}
	refusedWith(t, h.do("GET", "/api/history?playable=yes", "sam", ""), 400, "bad_request")
	// 150 entries of which every third can be played: the pages are full, and together they are all of them.
	for i := range 210 {
		key, kind := "m:a-film-that-left-1999", "film"
		if i%3 == 0 {
			key = "m:the-forbidden-lantern-2026"
		}
		add(key, kind, fmt.Sprintf("s%d", i), h.gone-int64(1000+i*700))
	}
	_, first := titles("/api/history")
	if len(first.Items) != 60 || !first.More {
		t.Fatalf("first page: %d %v", len(first.Items), first.More)
	}
	_, second := titles(fmt.Sprintf("/api/history?before=%d", first.Items[len(first.Items)-1].At))
	if len(second.Items) != 12 || second.More {
		t.Errorf("second page: %d %v", len(second.Items), second.More)
	}
	// A locked channel says nothing of what was on.
	h.want(200, "PUT", "/api/channels/"+news, "sam", `{"locked":true}`, nil)
	if body := h.do("GET", "/api/history?playable=1", "sam", "").Body.String(); strings.Contains(body, "Harbor Yesterday") {
		t.Errorf("locked: %s", body)
	}
}

// The search has what has been on and can still be played, and lists all of one kind in pages.
func TestSearchThePastAndAllOfAKind(t *testing.T) {
	h := newListsHouse(t)
	search := func(who, query string) api.Results {
		t.Helper()
		var r api.Results
		h.want(200, "GET", "/api/search?"+query, who, "", &r)
		return r
	}
	past := func(r api.Results) (out []string) {
		for _, g := range r.Groups {
			if g.ID == "past" {
				if g.Title != "Earlier" { // "Already on" reads as if it were still running
					t.Errorf("the group is called %q", g.Title)
				}
				for _, c := range g.Cards {
					out = append(out, c.Title)
					if c.Play == nil || c.Play.Start == 0 || c.Play.Stop == 0 {
						t.Errorf("no way to play it: %+v", c)
					}
				}
			}
		}
		return out
	}
	// The index is made behind the lists: wait for one that has the past in it.
	h.until("the search", func() bool { return len(past(search("sam", "q=harbor+yesterday"))) == 1 })
	if got := past(search("sam", "q=harbor+morning")); len(got) != 0 {
		t.Errorf("the toons keep nothing: %v", got)
	}
	r := search("sam", "kind=channels&q=us&limit=1")
	if len(r.Groups) != 1 || r.Groups[0].ID != "channels" || len(r.Groups[0].Cards) > 1 {
		t.Fatalf("%+v", r.Groups)
	}
	r = search("sam", "kind=channels&q=harbor+toons")
	if r.Groups[0].Total != 1 || r.Groups[0].Cards[0].Key != toons {
		t.Fatalf("%+v", r.Groups)
	}
	if r = search("sam", "kind=channels&q=harbor+toons&offset=1"); r.Groups[0].Total != 1 || len(r.Groups[0].Cards) != 0 {
		t.Errorf("past the end: %+v", r.Groups)
	}
	for who, q := range map[string]string{"mila": "kind=films&q=forbidden", "theo": "kind=films&q=unspeakable", "sam": "kind=channels&q=unspeakable"} {
		if r := search(who, q); r.Groups[0].Total != 0 {
			t.Errorf("%s %s: %+v", who, q, r.Groups)
		}
	}
	people := h.do("GET", "/api/search?kind=people&q=x", "sam", "")
	refusedWith(t, people, 400, "bad_request")
	if !strings.Contains(people.Body.String(), "Show all works only for channels, movies and shows.") {
		t.Errorf("%s", people.Body)
	}
	h.want(200, "PUT", "/api/channels/"+news, "sam", `{"locked":true}`, nil)
	if got := past(search("sam", "q=harbor+yesterday")); len(got) != 0 {
		t.Errorf("locked: %v", got)
	}
}

// A screen leaves its own log, scrubbed; a grown-up reads and deletes it.
func TestAScreensLog(t *testing.T) {
	h := newKidsHouse(t)
	id := h.screen("mila").ID
	body := fmt.Sprintf(`{"about":"it stopped at engine.test","text":"GET http://engine.test/live/viewer/%s/1.ts\nplayer stopped"}`, enginePass)
	refusedWith(t, h.do("POST", "/api/screens/"+id+"/logs", "sam", body), 403, "other_screen")
	h.want(201, "POST", "/api/screens/"+id+"/logs", "mila", body, nil)
	var logs []api.ScreenLog
	h.want(200, "GET", "/api/logs", "sam", "", &logs)
	if len(logs) != 1 || logs[0].Name != "Screen of mila" || logs[0].Size == 0 || strings.Contains(logs[0].About, "engine.test") {
		t.Fatalf("%+v", logs)
	}
	one := fmt.Sprintf("/api/logs/%d", logs[0].ID)
	rec := h.want(200, "GET", one, "sam", "", nil)
	if got := rec.Body.String(); strings.Contains(got, enginePass) || strings.Contains(got, "engine.test") || !strings.Contains(got, "player stopped") ||
		!strings.HasPrefix(rec.Header().Get("Content-Disposition"), "attachment") {
		t.Errorf("%s %q", rec.Header(), got)
	}
	refusedWith(t, h.do("GET", "/api/logs", "mila", ""), 403, "adult_needed")
	refusedWith(t, h.do("GET", one, "theo", ""), 403, "adult_needed")
	// Where something is locked and shut on this screen, reading asks for the PIN.
	h.want(200, "PUT", "/api/channels/"+news, "sam", `{"locked":true}`, nil)
	refusedWith(t, h.do("GET", "/api/logs", "sam", ""), 403, "settings_locked")
	refusedWith(t, h.do("GET", one, "sam", ""), 403, "settings_locked")
	h.want(200, "POST", "/api/unlock", "sam", `{"pin":"1234","what":"settings"}`, nil)
	h.want(200, "GET", one, "sam", "", nil)
	refusedWith(t, h.do("POST", "/api/screens/"+id+"/logs", "mila", `{"text":"  "}`), 400, "bad_request")
	for range store.LogsPerScreen + 2 {
		h.want(201, "POST", "/api/screens/"+id+"/logs", "mila", `{"text":"again"}`, nil)
	}
	h.want(200, "GET", "/api/logs", "sam", "", &logs)
	if len(logs) != store.LogsPerScreen {
		t.Errorf("%d are kept", len(logs))
	}
	h.want(204, "DELETE", fmt.Sprintf("/api/logs/%d", logs[0].ID), "sam", "", nil)
	refusedWith(t, h.do("GET", fmt.Sprintf("/api/logs/%d", logs[0].ID), "sam", ""), 404, "not_found")
	var file strings.Builder
	if err := h.st.Export(ctx, &file); err != nil || strings.Contains(file.String(), "player stopped") || strings.Contains(file.String(), "screen_logs") {
		t.Errorf("a log is in the export: %v", err)
	}
}

// The house chooses how long single recordings stay, and it counts from the choice.
func TestTheHouseChoosesHowLongRecordingsStay(t *testing.T) {
	h := newKidsHouse(t)
	var house api.House
	h.want(200, "GET", "/api/house", "sam", "", &house)
	if house.RecordDays != 0 || house.RecordSince != 0 {
		t.Fatalf("never, unless somebody chooses: %d %d", house.RecordDays, house.RecordSince)
	}
	h.want(200, "PUT", "/api/house", "sam", `{"recordDays":14,"recordSince":5}`, &house)
	since := house.RecordSince
	if house.RecordDays != 14 || since < time.Now().Add(-time.Minute).Unix() {
		t.Fatalf("%d %d", house.RecordDays, since)
	}
	h.want(200, "PUT", "/api/house", "sam", `{"padStop":10}`, &house)
	if house.RecordDays != 14 || house.RecordSince != since {
		t.Errorf("another change moved it: %d %d", house.RecordDays, house.RecordSince)
	}
	refusedWith(t, h.do("PUT", "/api/house", "sam", `{"recordDays":-1}`), 400, "bad_request")
	refusedWith(t, h.do("PUT", "/api/recordings/1/goes", "mila", `{"days":3}`), 403, "adult_needed")
}

// How many connections the subscription allows is said by the login that knows it, and by nobody else.
func TestHowManyConnections(t *testing.T) {
	account := func(most string) *httptest.Server {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, `{"user_info":{"auth":1,"status":"Active","max_connections":`+most+`},"server_info":{}}`)
		}))
		t.Cleanup(s.Close)
		return s
	}
	engine, provider := account(`"99"`), account(`"3"`)
	st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "lamp.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	homes, err := newTyped(t.Context(), st, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		info config.Provider
		want int32
	}{{config.Provider{}, 0}, {config.Provider{URL: provider.URL, Username: "house", Password: "p"}, 3}} {
		room := &engineRoom{log: slog.New(slog.DiscardHandler), homes: homes, info: c.info}
		got, err := room.connect(store.Source{URL: engine.URL, Username: "lamp", Password: "lamp", AdminKey: "key"}, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := got.checkEnds(t.Context(), time.Now()); err != nil {
			t.Fatal(err)
		}
		if n := got.allowed.Load(); n != c.want {
			t.Errorf("provider login %q: %d connections", c.info.Username, n)
		}
	}
}
