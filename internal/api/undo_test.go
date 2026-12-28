package api

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/store"
)

// "Reset channel watch time" writes the present into Prefs.watchedFrom and deletes nothing, so its Undo is
// writing back what was there before, also when that was nothing at all: then as 0, which an app has to send,
// because what a PUT leaves out stays as it is.
func TestAResetOfTheWatchTimeCanBeTakenBack(t *testing.T) {
	w := newWorld(t, false)
	tok, _ := w.screen(w.sam.ID)
	put := func(body string, is int64) {
		t.Helper()
		said := decode[Prefs](t, w.do("PUT", "/api/prefs", tok, body)).WatchedFrom
		if kept := decode[Prefs](t, w.do("GET", "/api/prefs", tok, nil)).WatchedFrom; said != is || kept != is {
			t.Errorf("%s: answered %d and kept %d, want %d", body, said, kept, is)
		}
	}
	// Never reset before.
	put(`{"watchedFrom":1700000000}`, 1700000000)
	put(`{"watchedFrom":0}`, 0)
	// Reset once before.
	put(`{"watchedFrom":1600000000}`, 1600000000)
	put(`{"watchedFrom":1700000000}`, 1700000000)
	put(`{"watchedFrom":1600000000}`, 1600000000)
}

// A mark and a removal can be taken back in one step, by the name of the press. Without ?undo=1 the routes answer as they
// did, so an app that knows nothing of this is not disturbed.
func TestAPressCanBeTakenBackByItsName(t *testing.T) {
	w := newWorld(t, false)
	tok, _ := w.screen(w.sam.ID)
	seen := func() store.Marks {
		t.Helper()
		m, err := w.st.SeenMarks(ctx, w.sam.ID)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	const show = "s:the-lamp-2020"
	want(t, w.do("PUT", "/api/seen/"+show+"/1/1", tok, nil), 204, "")

	// The whole show, then back: the one episode is marked again and nothing else is.
	press := decode[Undoable](t, w.do("PUT", "/api/seen/"+show+"?undo=1", tok, nil)).Undo
	if press == "" || !seen()[show].Seen || len(seen()) != 1 {
		t.Fatalf("the show is not marked: %q %v", press, seen())
	}
	want(t, w.do("POST", "/api/undo/"+press, tok, nil), 204, "")
	if m := seen(); len(m) != 1 || !m[show+"/1/1"].Seen {
		t.Errorf("after undo: %v", m)
	}
	want(t, w.do("POST", "/api/undo/"+press, tok, nil), 410, "gone")

	// Many at once.
	press = decode[Undoable](t, w.do("PUT", "/api/seen?undo=1", tok, `{"keys":["`+show+`/1/2","`+show+`/1/3"],"seen":true}`)).Undo
	want(t, w.do("POST", "/api/undo/"+press, tok, nil), 204, "")
	if m := seen(); len(m) != 1 {
		t.Errorf("after undoing many: %v", m)
	}
	// One of them cannot be marked: none is.
	want(t, w.do("PUT", "/api/seen?undo=1", tok, `{"keys":["`+show+`/1/4","c:us:toons"],"seen":true}`), 400, "bad_request")
	if m := seen(); len(m) != 1 {
		t.Errorf("a refused press left marks: %v", m)
	}

	// Marked the other way since.
	press = decode[Undoable](t, w.do("PUT", "/api/seen/"+show+"/1/5?undo=1", tok, nil)).Undo
	want(t, w.do("DELETE", "/api/seen/"+show+"/1/5", tok, nil), 204, "")
	want(t, w.do("POST", "/api/undo/"+press, tok, nil), 409, "changed_since")

	// Sets: the place in the order comes back with the entry.
	for _, k := range []string{"c:us:toons", "c:us:latest"} {
		want(t, w.do("PUT", "/api/favorites/"+k, tok, nil), 204, "")
	}
	press = decode[Undoable](t, w.do("DELETE", "/api/favorites/c:us:toons?undo=1", tok, nil)).Undo
	want(t, w.do("POST", "/api/undo/"+press, tok, nil), 204, "")
	favs, err := w.st.Favorites(ctx, w.sam.ID)
	if err != nil || len(favs) != 2 || favs[0].Key != "c:us:toons" {
		t.Errorf("favorites after undo: %+v %v", favs, err)
	}
	want(t, w.do("DELETE", "/api/favorites/c:us:toons", tok, nil), 204, "")
	for _, path := range []string{"/api/watchlist/m:one", "/api/follows/t:nhl:rangers", "/api/taste/m:one", "/api/watchlist/c:us:toons@1700000000"} {
		rec := w.do("DELETE", path+"?undo=1", tok, nil)
		if decode[Undoable](t, rec).Undo == "" {
			t.Errorf("%s: no name to take it back by", path)
		}
	}
	// Somebody else's name is no good.
	other, _ := w.screen(w.mila.ID)
	press = decode[Undoable](t, w.do("PUT", "/api/seen/"+show+"/1/6?undo=1", tok, nil)).Undo
	want(t, w.do("POST", "/api/undo/"+press, other, nil), 410, "gone")
}

// Putting something there can be taken back too, and only what that press did: what was there already answers with no
// name, so that no Undo takes away what an earlier press, or another device, put there.
func TestAPressThatPutsSomethingThereSaysWhetherItDid(t *testing.T) {
	w := newWorld(t, false)
	tok, _ := w.screen(w.sam.ID)
	phone, _ := w.screen(w.sam.ID)
	put := func(tok, path, body string) string {
		t.Helper()
		return decode[Undoable](t, w.do("PUT", path+"?undo=1", tok, body)).Undo
	}
	soon := time.Now().Add(time.Hour).Unix()
	count := func(n int, err error) int {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	items := func(read func(context.Context, string) ([]store.Item, error)) func() int {
		return func() int { list, err := read(ctx, w.sam.ID); return count(len(list), err) }
	}
	for path, set := range map[string]struct {
		body string
		rows func() int
	}{
		"/api/favorites/c:us:toons": {"", items(w.st.Favorites)},
		"/api/watchlist/m:one":      {"", items(w.st.Watchlist)},
		"/api/hidden/c:us:toons":    {"", items(w.st.Hidden)},
		"/api/taste/m:one":          {`{"verdict":"more"}`, func() int { list, err := w.st.Verdicts(ctx, w.sam.ID); return count(len(list), err) }},
		"/api/reminders/c:us:toons@" + strconv.FormatInt(soon, 10): {
			`{"channel":"c:us:toons","start":` + strconv.FormatInt(soon, 10) + `,"title":"Mirror","before":5}`,
			func() int { list, err := w.st.Reminders(ctx, w.sam.ID); return count(len(list), err) }},
	} {
		rows := set.rows
		first := put(tok, path, set.body)
		if first == "" || rows() != 1 {
			t.Errorf("%s: added with the name %q, %d rows", path, first, rows())
			continue
		}
		// The phone, which did not know, adds it again: there is nothing of that press to take back.
		if again := put(phone, path, set.body); again != "" {
			t.Errorf("%s: a press that added nothing can be taken back as %q", path, again)
		}
		want(t, w.do("POST", "/api/undo/"+first, tok, nil), 204, "")
		if rows() != 0 {
			t.Errorf("%s: not taken back", path)
		}
	}
	// Another verdict is something this press did, and its Undo gives the first one back.
	put(tok, "/api/taste/m:one", `{"verdict":"more"}`)
	other := put(tok, "/api/taste/m:one", `{"verdict":"less"}`)
	if other == "" {
		t.Fatal("another verdict cannot be taken back")
	}
	want(t, w.do("POST", "/api/undo/"+other, tok, nil), 204, "")
	got, err := w.st.Verdicts(ctx, w.sam.ID)
	if err != nil || len(got) != 1 || got[0].Less {
		t.Errorf("after undo: %+v %v", got, err)
	}
}
