package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/config"
	"github.com/Exploitacious/tallylamp/internal/opensubtitles/ostest"
	"github.com/Exploitacious/tallylamp/internal/store"
	"github.com/Exploitacious/tallylamp/internal/trakt/trakttest"
)

type stands struct {
	online *ostest.Fake
	trakt  *trakttest.Fake
}

// servicedHouse is a house with a stand-in for each of the two services.
func servicedHouse(t *testing.T) (*house, stands) {
	t.Helper()
	s := stands{ostest.New(), trakttest.New()}
	a, b := httptest.NewServer(s.online), httptest.NewServer(s.trakt)
	t.Cleanup(a.Close)
	t.Cleanup(b.Close)
	h := newHouse(t, func(x *setting) { x.online = config.Services{SubtitlesURL: a.URL + "/api/v1", TraktURL: b.URL} })
	return h, s
}

func setUpServices(sam *screen) {
	sam.do("PUT", "/api/services/opensubtitles", api.SubtitleServiceEdit{Key: ostest.Key, Username: ostest.Username, Password: ostest.Password}, nil, 200)
	sam.do("PUT", "/api/services/trakt", api.TraktHouseEdit{ClientID: trakttest.ClientID}, nil, 200)
}

// films are the keys of two films in the house's lists, their pages opened.
func someFilms(h *house, sam *screen) []string {
	var page api.Browse
	sam.do("GET", "/api/browse/films?limit=10&sort=rating", nil, &page, 200)
	var keys []string
	for _, c := range page.Cards {
		keys = append(keys, c.Key)
	}
	if len(keys) < 3 {
		h.t.Fatalf("only %d films", len(keys))
	}
	return keys
}

const upload = "1\n00:00:01,000 --> 00:00:04,000\nHello from a file.\n"

func uploaded(name, lang, data string) api.SubtitleUpload {
	return api.SubtitleUpload{Name: name, Lang: lang, Data: base64.StdEncoding.EncodeToString([]byte(data))}
}

func TestSubtitleEventsRespectTheTitleAudience(t *testing.T) {
	h, _ := servicedHouse(t)
	sam := h.signIn("Desk", h.sam)
	kid := h.signIn("Room", h.mila)
	for _, key := range someFilms(h, sam) {
		if h.app.Catalog.Browse.Allowed(t.Context(), h.mila.ID, key) {
			continue
		}
		path := "/api/titles/" + key + "/subtitles"
		kid.do("GET", path, nil, nil, 404)
		sam.do("POST", path, uploaded("Film.srt", "en", upload), nil, 201)
		// Wait until the child's stream has passed the upload.
		h.app.hub.Broadcast("after-upload", true)
		h.until(5*time.Second, "the subtitle change", func() bool {
			return slices.Contains(heard[titleArrived](sam, "title"), titleArrived{key}) && len(heard[bool](kid, "after-upload")) > 0
		})
		if slices.Contains(heard[titleArrived](kid, "title"), titleArrived{key}) {
			t.Fatal("a subtitle change named a restricted title to a child")
		}
		return
	}
	t.Fatal("no restricted film")
}

func TestSubtitlesFromAFileAndFromOpenSubtitles(t *testing.T) {
	h, f := servicedHouse(t)
	sam := h.signIn("Desk", h.sam)
	kid := h.signIn("Room", h.mila)
	key := someFilms(h, sam)[0]
	path := "/api/titles/" + key + "/subtitles"

	// Off until a grown-up enters a key.
	var list api.Subtitles
	sam.do("GET", path, nil, &list, 200)
	if list.Find || !list.Change || len(list.Items) != 0 {
		t.Fatalf("%+v", list)
	}
	code, b, err := sam.call("GET", path+"/find", nil, nil)
	if err != nil || code != 409 || !strings.Contains(string(b), "not_set_up") {
		t.Fatalf("%d %s %v", code, b, err)
	}
	if len(f.online.Asked()) != 0 {
		t.Fatalf("asked before it was on: %q", f.online.Asked())
	}
	var house api.Services
	sam.do("PUT", "/api/services/opensubtitles", api.SubtitleServiceEdit{Key: ostest.Key, Username: ostest.Username, Password: "wrong"}, &house, 200)
	if !strings.Contains(house.Subtitles.Problem, "password") {
		t.Fatalf("a wrong password is said: %+v", house.Subtitles)
	}
	house = api.Services{}
	sam.do("PUT", "/api/services/opensubtitles", api.SubtitleServiceEdit{Password: ostest.Password}, &house, 200)
	if house.Subtitles.Problem != "" || !house.Subtitles.On || house.Subtitles.Left == nil || *house.Subtitles.Left != 20 {
		t.Fatalf("%+v", house.Subtitles)
	}
	// No answer holds the key or the password.
	_, b, _ = sam.call("GET", "/api/services", nil, nil)
	if strings.Contains(string(b), ostest.Key) || strings.Contains(string(b), ostest.Password) {
		t.Fatalf("a secret in an answer: %s", b)
	}

	// From a file.
	var mine api.Subtitle
	sam.do("POST", path, uploaded("My Film.de.sdh.srt", "", upload), &mine, 201)
	if mine.Lang != "de" || !mine.Hearing || mine.Lines != 1 || mine.Name != "My Film.de.sdh" {
		t.Fatalf("%+v", mine)
	}
	code, b, _ = sam.call("POST", path, uploaded("x.srt", "en", "no subtitles here"), nil)
	if code != 422 {
		t.Fatalf("%d %s", code, b)
	}

	// From OpenSubtitles: searched only when asked, fetched once.
	var offers api.SubtitleOffers
	sam.do("GET", path+"/find?lang=all", nil, &offers, 200)
	if len(offers.Items) != 5 || offers.Left == nil {
		t.Fatalf("%+v", offers)
	}
	if asked := f.online.Asked(); !strings.Contains(strings.Join(asked, " "), "tmdb_id=") {
		t.Fatalf("not searched by its number: %q", asked)
	}
	var got, again api.Subtitle
	sam.do("POST", path+"/find", api.SubtitleFetch{ID: offers.Items[0].ID}, &got, 201)
	if !got.Online || got.Lang != "en" {
		t.Fatalf("%+v", got)
	}
	sam.do("POST", path+"/find", api.SubtitleFetch{ID: offers.Items[0].ID}, &again, 200)
	if again.ID != got.ID || f.online.Count("POST /download") != 1 {
		t.Fatalf("fetched twice: %d", f.online.Count("POST /download"))
	}
	code, b, _ = sam.call("POST", path+"/find", api.SubtitleFetch{ID: "999999"}, nil)
	if code != 409 {
		t.Fatalf("only what was offered: %d %s", code, b)
	}
	sam.do("GET", path+"/find?lang=all", nil, &offers, 200)
	kept := 0
	for _, o := range offers.Items {
		if o.Kept == got.ID {
			kept++
		}
	}
	if kept != 1 {
		t.Fatalf("what is here is marked: %+v", offers)
	}
	// The day used up, said in words.
	f.online.Use(20)
	code, b, _ = sam.call("POST", path+"/find", api.SubtitleFetch{ID: offers.Items[len(offers.Items)-1].ID}, nil)
	if code != 429 || !strings.Contains(string(b), "used up") {
		t.Fatalf("%d %s", code, b)
	}

	// A child sees them and changes nothing.
	kid.do("POST", path, uploaded("x.srt", "en", upload), nil, 403)
	kid.do("DELETE", "/api/subtitles/"+strconv.FormatInt(mine.ID, 10), nil, nil, 403)
	kid.do("GET", path+"/find", nil, nil, 403)

	// Offered with the film, at the timing somebody set.
	sam.do("PUT", "/api/subtitles/"+strconv.FormatInt(mine.ID, 10), map[string]any{"shift": 1500}, nil, 200)
	p := sam.play(key)
	var house1 []api.TextTrack
	for _, x := range p.Session.Text {
		if x.House != 0 {
			house1 = append(house1, x)
		}
	}
	if len(house1) != 2 || house1[0].ID < 1_000_000 || house1[0].URL == "" {
		t.Fatalf("%+v", p.Session.Text)
	}
	body, _, err := sam.get(context.Background(), house1[0].URL, "")
	if err != nil || !strings.Contains(string(body), "00:00:02.500 --> 00:00:05.500\nHello from a file.") {
		t.Fatalf("%q %v", body, err)
	}
	// The token is good for this title's subtitles only.
	other := someFilms(h, sam)[1]
	var theirs api.Subtitle
	sam.do("POST", "/api/titles/"+other+"/subtitles", uploaded("y.srt", "en", upload), &theirs, 201)
	base := house1[0].URL[:strings.LastIndex(house1[0].URL, "-")+1]
	if _, _, err := sam.get(context.Background(), base+strconv.FormatInt(theirs.ID, 10)+".vtt", ""); err == nil {
		t.Fatal("another title's subtitles through this session")
	}
	sam.stop(p.Session.ID)

	sam.do("DELETE", "/api/subtitles/"+strconv.FormatInt(mine.ID, 10), nil, nil, 204)
	sam.do("GET", path, nil, &list, 200)
	if len(list.Items) != 1 || list.Items[0].ID != got.ID {
		t.Fatalf("%+v", list)
	}

	// An export carries the subtitles and none of the keys; a file from before them leaves them alone.
	_, out, _ := sam.call("GET", "/api/export", nil, nil)
	if bytes.Contains(out, []byte(ostest.Key)) || bytes.Contains(out, []byte(ostest.Password)) || !bytes.Contains(out, []byte(`"subtitles"`)) {
		t.Fatal("what an export carries")
	}
	var file map[string]any
	if err := json.Unmarshal(out, &file); err != nil {
		t.Fatal(err)
	}
	delete(file["tables"].(map[string]any), "subtitles")
	sam.do("POST", "/api/import", file, nil, 204)
	if left, err := h.st.Subtitles(context.Background(), key); err != nil || len(left) != 1 {
		t.Fatalf("an older export took the subtitles: %v %v", left, err)
	}
	sam2 := h.signIn("Desk2", h.sam)
	var full map[string]any
	if err := json.Unmarshal(out, &full); err != nil {
		t.Fatal(err)
	}
	if err := h.st.DeleteSubtitle(context.Background(), got.ID); err != nil {
		t.Fatal(err)
	}
	sam2.do("POST", "/api/import", full, nil, 204)
	if left, err := h.st.Subtitles(context.Background(), key); err != nil || len(left) != 1 || left[0].ID != got.ID {
		t.Fatalf("they did not come back: %v %v", left, err)
	}
	for _, secret := range []string{ostest.Key, ostest.Password, "token-"} {
		if strings.Contains(h.log.String(), secret) {
			t.Fatalf("the log has %q", secret)
		}
	}
	h.noTwo()
}

func TestSubtitlesByThemselvesOnlyWhenAskedFor(t *testing.T) {
	h, f := servicedHouse(t)
	sam := h.signIn("Desk", h.sam)
	setUpServices(sam)
	keys := someFilms(h, sam)
	var prefs api.Prefs
	sam.do("GET", "/api/prefs", nil, &prefs, 200)
	// The films carry English, French, German and Spanish; Dutch has to be fetched.
	f.online.Subtitles = append(f.online.Subtitles, ostest.Subtitle{ID: 106, Lang: "nl", Release: "Stand.In.Dutch", Text: upload})
	prefs.Subtitles, prefs.SubtitlesWhen, prefs.Languages = "nl", "always", []string{"en"}
	sam.do("PUT", "/api/prefs", prefs, nil, 200)

	p := sam.play(keys[0])
	sam.stop(p.Session.ID)
	time.Sleep(500 * time.Millisecond)
	if n := f.online.Count("GET /subtitles"); n != 0 {
		t.Fatalf("searched by itself while off: %d", n)
	}
	on := true
	sam.do("PUT", "/api/services/opensubtitles", api.SubtitleServiceEdit{Auto: &on}, nil, 200)
	p = sam.play(keys[1])
	h.until(10*time.Second, "subtitles fetched by themselves", func() bool {
		list, err := h.st.Subtitles(context.Background(), keys[1])
		return err == nil && len(list) == 1 && list[0].Lang == "nl"
	})
	sam.stop(p.Session.ID)
	// A child's film is not.
	kid := h.signIn("Room", h.mila)
	var shelf api.Browse
	kid.do("GET", "/api/browse/films?limit=3", nil, &shelf, 200)
	if len(shelf.Cards) > 0 {
		before := f.online.Count("GET /subtitles")
		p := kid.play(shelf.Cards[0].Key)
		time.Sleep(500 * time.Millisecond)
		kid.stop(p.Session.ID)
		if f.online.Count("GET /subtitles") != before {
			t.Fatal("something of a child's left the house")
		}
	}
	h.noTwo()
}

func connect(h *house, f stands, who *screen) {
	var tr api.Trakt
	who.do("POST", "/api/trakt/connect", nil, &tr, 200)
	if tr.Code == nil || !f.trakt.Approve(tr.Code.Code) {
		h.t.Fatalf("no code: %+v", tr)
	}
	h.until(10*time.Second, "the sign-in", func() bool {
		var now api.Trakt
		who.do("GET", "/api/trakt", nil, &now, 200)
		return now.Connected && now.Name == "stand-in-viewer" && now.Synced > 0
	})
}

// finish plays a film and says that it ran to its end.
func finish(sam *screen, key string) {
	p := sam.play(key)
	dur := p.Session.Duration
	sam.beat(p.Session.ID, api.Beat{Seq: 1, Pos: dur, State: "ended", Played: 1, Act: "seek"})
	sam.stop(p.Session.ID)
}

func tmdbOf(h *house, key string) int {
	it, _, known := (library{h.app.online}).Item(context.Background(), key)
	if !known {
		h.t.Fatalf("%s has no number", key)
	}
	return it.TMDB
}

func TestInvalidTraktAppEditLeavesAccountsConnected(t *testing.T) {
	h, f := servicedHouse(t)
	sam := h.signIn("Desk", h.sam)
	setUpServices(sam)
	connect(h, f, sam)
	secret := "first line\nsecond line"
	sam.do("PUT", "/api/services/trakt", api.TraktHouseEdit{ClientID: "another-app", ClientSecret: &secret}, nil, 400)
	var account api.Trakt
	sam.do("GET", "/api/trakt", nil, &account, 200)
	if !account.Connected || f.trakt.State().Revoked != 0 {
		t.Fatal("a rejected settings edit disconnected the account")
	}
}

// A page that was not asked for another app sends the new secret alone: the app and who is connected to it stay.
func TestATraktSecretAloneKeepsTheApp(t *testing.T) {
	h, f := servicedHouse(t)
	sam := h.signIn("Desk", h.sam)
	setUpServices(sam)
	connect(h, f, sam)
	secret := "a-new-secret"
	var all api.Services
	sam.do("PUT", "/api/services/trakt", api.TraktHouseEdit{ClientSecret: &secret}, &all, 200)
	if all.Trakt.ClientID != trakttest.ClientID || !all.Trakt.HasSecret || len(all.Trakt.People) != 1 {
		t.Errorf("after a secret alone: %+v", all.Trakt)
	}
}

func TestPrivateViewingTakesBackAnEarlyTraktStart(t *testing.T) {
	h, f := servicedHouse(t)
	sam := h.signIn("Desk", h.sam)
	setUpServices(sam)
	connect(h, f, sam)
	on := true
	sam.do("PUT", "/api/trakt", api.TraktEdit{Playing: &on}, nil, 200)
	p := sam.play(someFilms(h, sam)[0])
	sam.beat(p.Session.ID, api.Beat{Seq: 1, State: "playing"})
	h.until(5*time.Second, "the start", func() bool { return len(f.trakt.State().Scrobbles) == 1 })
	sam.do("PUT", "/api/private", api.PrivateRequest{On: true}, nil, 204)
	h.until(5*time.Second, "Trakt to take back the start", func() bool {
		got := f.trakt.State().Scrobbles
		return len(got) == 2 && got[0].Action == "start" && got[1].Action == "pause" && got[0].TMDB == got[1].TMDB
	})
	sam.stop(p.Session.ID)
}

func TestTraktTellsAndAsks(t *testing.T) {
	h, f := servicedHouse(t)
	sam := h.signIn("Desk", h.sam)
	kid := h.signIn("Room", h.mila)
	setUpServices(sam)
	keys := someFilms(h, sam)

	// Nothing is told before somebody connects.
	finish(sam, keys[0])
	if asked := f.trakt.Asked(); len(asked) != 0 {
		t.Fatalf("%q", asked)
	}
	kid.do("GET", "/api/trakt", nil, nil, 403)
	kid.do("POST", "/api/trakt/connect", nil, nil, 403)
	// With no account there is nothing to sync, and it is not said to have been asked for.
	sam.do("POST", "/api/trakt/sync", nil, nil, 409)

	// A film on their Trakt already, and one on their watchlist.
	seenThere, wanted := tmdbOf(h, keys[1]), tmdbOf(h, keys[2])
	f.trakt.Watched(trakttest.Play{TMDB: seenThere})
	f.trakt.Want(wanted, false)
	connect(h, f, sam)
	on := true
	sam.do("PUT", "/api/trakt", api.TraktEdit{Watchlist: &on, Playing: &on}, nil, 200)
	marks := func() store.Marks {
		m, err := h.st.SeenMarks(context.Background(), h.sam.ID)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	h.until(10*time.Second, "what they watched and want elsewhere", func() bool {
		list, err := h.st.Watchlist(context.Background(), h.sam.ID)
		return err == nil && marks()[keys[1]].Seen && len(list) == 1 && list[0].Key == keys[2]
	})
	// Taken off here, it stays off, however often Trakt says it.
	sam.do("DELETE", "/api/seen/"+keys[1], nil, nil, 204)
	sam.do("DELETE", "/api/watchlist/"+keys[2], nil, nil, 204)
	sam.do("POST", "/api/trakt/sync", nil, nil, 202)
	time.Sleep(time.Second)
	if marks()[keys[1]].Seen {
		t.Fatal("a tick came back")
	}
	if list, _ := h.st.Watchlist(context.Background(), h.sam.ID); len(list) != 0 {
		t.Fatal("a title came back to the watchlist")
	}

	// What is finished here goes out once, also when finished twice.
	history := func() []trakttest.Play { return f.trakt.State().History }
	before := len(history())
	finish(sam, keys[0])
	finish(sam, keys[0])
	n := tmdbOf(h, keys[0])
	h.until(10*time.Second, "what was watched", func() bool {
		return slices.ContainsFunc(history(), func(p trakttest.Play) bool { return p.TMDB == n })
	})
	time.Sleep(time.Second)
	if len(history()) != before+1 {
		t.Fatalf("%+v", history())
	}
	if s := f.trakt.State().Scrobbles; len(s) == 0 || s[0].Action != "start" && s[0].Action != "pause" {
		t.Logf("scrobbles: %+v", s)
	}

	// Trakt away: it waits, over a restart, and goes later. A child's watching never goes.
	f.trakt.Away(true)
	third := keys[3]
	finish(sam, third)
	var shelf api.Browse
	kid.do("GET", "/api/browse/films?limit=3", nil, &shelf, 200)
	if len(shelf.Cards) > 0 {
		finish(kid, shelf.Cards[0].Key)
	}
	h.until(10*time.Second, "it to wait", func() bool {
		var now api.Trakt
		sam.do("GET", "/api/trakt", nil, &now, 200)
		return now.Waiting == 1 && now.Problem != ""
	})
	if n, err := h.st.TraktWaiting(context.Background(), h.mila.ID); err != nil || n != 0 {
		t.Fatalf("something of a child's waits: %d %v", n, err)
	}
	h.down()
	h.keepSource = true
	src := store.Source{URL: h.where, Username: sourceUser, Password: sourcePass, AdminKey: adminKey, TVUsername: "tv", TVPassword: "tv"}
	f.trakt.Away(false)
	f.trakt.Life(3600) // the next token is near its end, and is traded for a new one
	h.start(src, h.dial)
	third3 := tmdbOf(h, third)
	h.until(15*time.Second, "what waited", func() bool {
		return slices.ContainsFunc(history(), func(p trakttest.Play) bool { return p.TMDB == third3 })
	})

	// An export holds no token; disconnecting takes it back and leaves both sides.
	sam = h.signIn("Desk3", h.sam)
	_, out, _ := sam.call("GET", "/api/export", nil, nil)
	if bytes.Contains(out, []byte("access-")) || bytes.Contains(out, []byte("refresh-")) || bytes.Contains(out, []byte(trakttest.ClientID)) {
		t.Fatal("an export holds a token or the app")
	}
	told := len(history())
	var gone api.TraktGone
	sam.do("DELETE", "/api/trakt", nil, &gone, http.StatusOK)
	if !gone.Revoked || f.trakt.State().Revoked != 1 || len(history()) != told || marks() == nil {
		t.Fatalf("%+v", gone)
	}
	for _, secret := range []string{"access-", "refresh-"} {
		if strings.Contains(h.log.String(), secret) {
			t.Fatalf("the log has %q", secret)
		}
	}
	h.noTwo()
}

// A person may save an empty list of languages. Nothing that takes their first one may trip over it.
func TestSomebodyWithNoLanguages(t *testing.T) {
	h, _ := servicedHouse(t)
	sam := h.signIn("Desk", h.sam)
	setUpServices(sam)
	key := someFilms(h, sam)[0]
	path := "/api/titles/" + key + "/subtitles"
	sam.do("PUT", "/api/prefs", map[string]any{"languages": []string{}}, nil, 200)

	var got api.Subtitle
	sam.do("POST", path, uploaded("Film.srt", "", upload), &got, 201)
	if got.Lang != "" {
		t.Fatalf("a language out of nowhere: %+v", got)
	}
	sam.do("POST", path, uploaded("Film.de.srt", "", upload), &got, 201)
	if got.Lang != "de" {
		t.Fatalf("the file's name says it: %+v", got)
	}
	for _, page := range []string{"/api/home", "/api/shelves/films", "/api/shelves/shows", "/api/browse/films", "/api/titles/" + key, path, path + "/find"} {
		sam.do("GET", page, nil, nil, 200)
	}
	p := sam.play(key)
	sam.stop(p.Session.ID)
}

func TestAnOldOfferIsNotFetched(t *testing.T) {
	h, f := servicedHouse(t)
	sam := h.signIn("Desk", h.sam)
	setUpServices(sam)
	path := "/api/titles/" + someFilms(h, sam)[0] + "/subtitles/find"
	var offers api.SubtitleOffers
	sam.do("GET", path+"?lang=all", nil, &offers, 200)
	s := h.app.online
	s.mu.Lock()
	for k, o := range s.offers {
		o.at = o.at.Add(-offersKept - time.Second)
		s.offers[k] = o
	}
	s.mu.Unlock()
	code, b, err := sam.call("POST", path, api.SubtitleFetch{ID: offers.Items[0].ID}, nil)
	if err != nil || code != 409 || !strings.Contains(string(b), "search_again") || f.online.Count("POST /download") != 0 {
		t.Fatalf("%d %s %v", code, b, err)
	}
}
