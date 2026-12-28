package api

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/auth"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// A household survives going out as a file and coming back; a file that is not
// one changes nothing (T2).
func TestExportComesBackAndJunkChangesNothing(t *testing.T) {
	w := newWorld(t, false)
	tok, _ := w.screen(w.sam.ID)
	for _, key := range []string{"c:us:toons", "c:us:latest"} {
		if rec := w.do("PUT", "/api/favorites/"+key, tok, nil); rec.Code != 204 {
			t.Fatalf("favorite: %d %s", rec.Code, rec.Body)
		}
	}
	rec := w.do("GET", "/api/export", tok, nil)
	file := rec.Body.String()
	if rec.Code != 200 || !strings.Contains(rec.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("export: %d %v", rec.Code, rec.Header())
	}
	w.noSecrets() // no engine login and no house password in it

	for _, junk := range []string{`{"format":1,"tables":{}}`, `{"format":99,"tables":{}}`, `[]`} {
		want(t, w.do("POST", "/api/import", tok, junk), 422, "not_an_export")
	}
	favorites := func() []store.Item {
		t.Helper()
		list, err := w.st.Favorites(ctx, w.sam.ID)
		if err != nil {
			t.Fatal(err)
		}
		return list
	}
	if n := len(favorites()); n != 2 {
		t.Fatalf("after junk: %d favorites", n)
	}
	want(t, w.do("DELETE", "/api/favorites/c:us:toons", tok, nil), 204, "")
	want(t, w.do("POST", "/api/import", tok, file), 204, "")
	if n := len(favorites()); n != 2 {
		t.Fatalf("after import: %d favorites", n)
	}
	// The same browser is still signed in and asks who is watching.
	if b := decode[Boot](t, w.do("GET", "/api/boot", tok, nil)); b.State != "pick-profile" || len(b.Profiles) != 2 {
		t.Fatalf("boot after import: %+v", b)
	}
}

// The file is read whole before anything is held still. From then on a browser that goes away changes nothing about how
// it ends: the file is taken in, and every part is told so.
func TestAnImportDoesNotHangOnTheBrowser(t *testing.T) {
	var leave context.CancelFunc
	var told []bool
	w := newWorld(t, false, func(c *Config, _ *auth.Options) {
		c.Parts.Importing = func(context.Context) (func(context.Context, bool) error, error) {
			leave()
			return func(ctx context.Context, replaced bool) error {
				told = append(told, replaced)
				return ctx.Err()
			}, nil
		}
	})
	tok, _ := w.screen(w.sam.ID)
	file := w.do("GET", "/api/export", tok, nil).Body.String()
	want(t, w.do("PUT", "/api/favorites/c:us:toons", tok, nil), 204, "") // after the file, so not in it

	req := w.request("POST", "/api/import", tok, file)
	here, cancel := context.WithCancel(req.Context())
	leave = cancel
	want(t, w.send(req.WithContext(here)), 204, "")
	if !slices.Equal(told, []bool{true}) {
		t.Errorf("the parts were told %v", told)
	}
	if list, err := w.st.Favorites(ctx, w.sam.ID); err != nil || len(list) != 0 {
		t.Errorf("after the file: %d favorites, %v", len(list), err)
	}
}

// A backup from before locks may have no PIN. Restoring it must not leave the TV
// asking for a PIN that nobody has any more.
func TestAnOldExportCannotRemoveTheLastPIN(t *testing.T) {
	w := newWorld(t, true)
	sam, err := w.au.Setup(ctx, housePass, "Sam", store.Source{})
	if err != nil {
		t.Fatal(err)
	}
	token, tv := w.screen(sam.ID)
	var file struct {
		Format int                        `json:"format"`
		Tables map[string]json.RawMessage `json:"tables"`
	}
	if err := json.Unmarshal(w.do("GET", "/api/export", token, nil).Body.Bytes(), &file); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"channel_edits", "group_edits", "screen_locks"} {
		delete(file.Tables, name)
	}
	pin := "1234"
	want(t, w.do("PUT", "/api/profiles/"+sam.ID, token, ProfileRequest{Name: "Sam", Kind: store.Adult, PIN: &pin}), 200, "")
	want(t, w.do("PUT", "/api/screens/"+tv.ID+"/locks", token, LockRules{Start: true}), 200, "")
	want(t, w.do("POST", "/api/import", token, file), 409, "locks_need_pin")
	if b := decode[Boot](t, w.do("GET", "/api/boot?start=1", token, nil)); b.State != "closed" {
		t.Fatalf("the screen lost its lock: %s", b.State)
	}
	want(t, w.do("POST", "/api/unlock", token, Unlock{What: "app", PIN: pin}), 200, "")
}

// What an export has of a TV, and what an import does to one: the settings its app keeps and when "Still watching?" is
// asked travel. Whether it comes first and what it watched last belong to its sign-in, so they are in no file and stay.
func TestAnImportAndTheTV(t *testing.T) {
	w := newWorld(t, false)
	sam, _ := w.screen(w.sam.ID)
	tok, tv := w.screen(w.sam.ID)
	yes, no := true, false
	want(t, w.do("PUT", "/api/screens/"+tv.ID, sam, ScreenEdit{Name: "Living room TV", First: &yes}), 200, "")
	status, _, kept := settings(w, "PUT", tv.ID, tok, `{"rev":0,"config":{"keys":"as before"}}`)
	if status != 200 {
		t.Fatalf("its settings: %d", status)
	}
	hours := func(n int) {
		t.Helper()
		p := decode[Prefs](t, w.do("GET", "/api/prefs", tok, nil))
		p.StillHours = n
		want(t, w.do("PUT", "/api/prefs", tok, p), 200, "")
	}
	hours(2)
	if err := w.st.SaveScreenChannel(ctx, tv.ID, "c:us:latest", time.Now()); err != nil {
		t.Fatal(err)
	}
	file := w.do("GET", "/api/export", sam, nil).Body.String()
	if !strings.Contains(file, "as before") || strings.Contains(file, "comes_first") || strings.Contains(file, "c:us:latest") {
		t.Errorf("the export has too little of a screen, or too much: %s", file)
	}

	settings(w, "PUT", tv.ID, tok, ScreenConfigWrite{Rev: kept.Rev, Config: []byte(`{"keys":"new"}`)})
	hours(0)
	want(t, w.do("POST", "/api/import", sam, file), 204, "")
	b := decode[Boot](t, w.do("GET", "/api/boot", tok, nil))
	if b.State != "pick-profile" || !b.Screen.First || b.Screen.Name != "Living room TV" {
		t.Errorf("the TV starts with %s, %+v", b.State, b.Screen)
	}
	if status, _, c := settings(w, "GET", tv.ID, tok, nil); status != 200 || string(c.Config) != `{"keys":"as before"}` {
		t.Errorf("its settings: %d %s", status, c.Config)
	}
	want(t, w.do("POST", "/api/profile", tok, SelectProfile{ID: w.sam.ID, PIN: "1234"}), 200, "")
	if b := decode[Boot](t, w.do("GET", "/api/boot", tok, nil)); b.Prefs.StillHours != 2 || len(b.Recent) != 1 || b.Recent[0].Key != "c:us:latest" {
		t.Errorf("asked after %d hours, last channels %+v", b.Prefs.StillHours, b.Recent)
	}
	// And a flag that was taken away since is not brought back.
	want(t, w.do("POST", "/api/profile", sam, SelectProfile{ID: w.sam.ID, PIN: "1234"}), 200, "")
	want(t, w.do("PUT", "/api/screens/"+tv.ID, sam, ScreenEdit{First: &no}), 200, "")
	want(t, w.do("POST", "/api/import", sam, file), 204, "")
	if decode[Boot](t, w.do("GET", "/api/boot", tok, nil)).Screen.First {
		t.Error("an import made it come first again")
	}
}

// The app gives an import two minutes to arrive, so nothing may stop it before: a big file over slow Wi-Fi.
func TestAnImportHasTimeToArrive(t *testing.T) {
	for path, least := range map[string]time.Duration{"/api/import": importWait + 10*time.Second, "/api/play": playLimit, "/api/home": requestLimit} {
		if got, limited := limitOf(path); !limited || got < least {
			t.Errorf("%s: %v, want at least %v", path, got, least)
		}
	}
	if _, limited := limitOf("/api/stream"); limited {
		t.Error("the stream of news has an end")
	}
}

// A new kid gets the narrow reach, an edit keeps it, and only a named one widens it (T4).
func TestAKidsReach(t *testing.T) {
	w := newWorld(t, false)
	if w.mila.Sees != store.SeesKids {
		t.Fatalf("a new kid sees %q", w.mila.Sees)
	}
	save := func(e auth.ProfileEdit) (store.Profile, error) { return w.au.SaveProfile(ctx, w.mila.ID, e) }
	if _, err := save(auth.ProfileEdit{Name: "Mila", Kind: store.Kid, Sees: "everything"}); err == nil {
		t.Fatal("an unknown reach was saved")
	}
	for _, step := range []struct{ kind, set, want string }{
		{store.Kid, store.SeesFamily, store.SeesFamily},
		{store.Kid, "", store.SeesFamily},
		{store.Kid, store.SeesKids, store.SeesKids},
	} {
		if p, err := save(auth.ProfileEdit{Name: "Mila", Kind: step.kind, Sees: step.set}); err != nil || p.Sees != step.want {
			t.Fatalf("%+v: %q %v", step, p.Sees, err)
		}
	}
}

// It takes the house password to bring a screen back, so a child can't send it away, nor turn
// off what grown-ups are told there (T4).
func TestAKidDoesNotSignTheHouseOut(t *testing.T) {
	w := newWorld(t, false)
	kid, _ := w.screen(w.mila.ID)
	want(t, w.do("POST", "/api/signout", kid, nil), 403, "adult_needed")
	want(t, w.do("DELETE", "/api/push", kid, nil), 403, "adult_needed")
	if b := decode[Boot](t, w.do("GET", "/api/boot", kid, nil)); b.State != "ready" {
		t.Fatalf("the screen is %q", b.State)
	}
	sam, _ := w.screen(w.sam.ID)
	want(t, w.do("POST", "/api/signout", sam, nil), 204, "")
}

// A grown-up's film does not play on for the child who takes the screen after them (T4).
func TestAnotherPersonEndsWhatWasPlaying(t *testing.T) {
	var ended []string
	w := newWorld(t, false, func(c *Config, _ *auth.Options) {
		c.Parts.ScreenGone = func(screen string) { ended = append(ended, screen) }
	})
	tok, d := w.screen(w.sam.ID)
	want(t, w.do("POST", "/api/profile", tok, SelectProfile{ID: w.sam.ID}), 200, "")
	if len(ended) != 0 {
		t.Error("picking the same person stopped what they watch")
	}
	want(t, w.do("POST", "/api/profile", tok, SelectProfile{ID: w.mila.ID}), 200, "")
	if len(ended) != 1 || ended[0] != d.ID {
		t.Errorf("ended on %q", ended)
	}
}
