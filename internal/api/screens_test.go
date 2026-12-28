package api

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func settings(w *world, method, screen, token string, body any) (int, string, ScreenConfig) {
	w.t.Helper()
	rec := w.do(method, "/api/screens/"+screen+"/config", token, body)
	if rec.Code != 200 {
		return rec.Code, errorCode(rec), ScreenConfig{}
	}
	return rec.Code, "", decode[ScreenConfig](w.t, rec)
}

func TestAScreenKeepsItsOwnSettings(t *testing.T) {
	w := newWorld(t, false)
	tvTok, tv := w.screen("") // the app reads them before anybody is picked
	kidTok, kid := w.screen(w.mila.ID)
	samTok, _ := w.screen(w.sam.ID)

	status, _, none := settings(w, "GET", tv.ID, tvTok, nil)
	if status != 200 || none.Rev != 0 || string(none.Config) != "{}" {
		t.Fatalf("before any was saved: %d %+v", status, none)
	}
	status, _, first := settings(w, "PUT", tv.ID, tvTok, `{"rev": 0, "config": { "zap": "up", "n": 10000000000000001 }}`)
	if status != 200 || first.Rev == 0 || string(first.Config) != `{"zap":"up","n":10000000000000001}` {
		t.Fatalf("first write, kept as it came: %d %s", status, first.Config)
	}
	// Somebody else read before that write.
	if status, code, _ := settings(w, "PUT", tv.ID, samTok, `{"rev":0,"config":{}}`); status != 409 || code != "changed" {
		t.Errorf("a write over what was not read: %d %s", status, code)
	}
	listening, _, _, _, _ := w.s.hub.subscribe(tv.ID, "", false, "")
	status, _, second := settings(w, "PUT", tv.ID, samTok, ScreenConfigWrite{Rev: first.Rev, Config: []byte(`{"zap":"down"}`)})
	if status != 200 || second.Rev <= first.Rev {
		t.Fatalf("a grown-up's write: %d %+v", status, second)
	}
	if got := queued(listening); got != "changed" {
		t.Errorf("the screen was told %q", got)
	}
	if status, code, _ := settings(w, "PUT", tv.ID, tvTok, ScreenConfigWrite{Rev: first.Rev, Config: []byte(`{}`)}); status != 409 || code != "changed" {
		t.Errorf("the screen's own write from before: %d %s", status, code)
	}
	if status, _, now := settings(w, "GET", tv.ID, tvTok, nil); status != 200 || string(now.Config) != `{"zap":"down"}` || now.Rev != second.Rev {
		t.Errorf("after the refused ones: %d %+v", status, now)
	}

	// A child has their own screen and no other.
	for _, method := range []string{"GET", "PUT", "DELETE"} {
		if status, code, _ := settings(w, method, tv.ID, kidTok, ScreenConfigWrite{Rev: second.Rev, Config: []byte(`{}`)}); status != 403 || code != "other_screen" {
			t.Errorf("%s of another screen as a child: %d %s", method, status, code)
		}
	}
	status, _, own := settings(w, "PUT", kid.ID, kidTok, `{"rev":0,"config":{"mine":true}}`)
	if status != 200 {
		t.Fatalf("a child's own: %d", status)
	}
	if status, code, _ := settings(w, "PUT", kid.ID, kidTok, ScreenConfigWrite{Rev: own.Rev, From: tv.ID}); status != 403 || code != "other_screen" {
		t.Errorf("a child copying another screen: %d %s", status, code)
	}

	for _, bad := range []string{`{"rev":0}`, `{"rev":0,"config":[1]}`, `{"rev":0,"config":"x"}`, `{"rev":0,"config":null}`, `{"rev":0,"config":{},"from":"x"}`} {
		if status, code, _ := settings(w, "PUT", tv.ID, tvTok, bad); status != 400 {
			t.Errorf("%s: %d %s", bad, status, code)
		}
	}
	whole := `{"a":"` + strings.Repeat("x", maxScreenConfig-len(`{"a":""}`)) + `"}`
	status, _, big := settings(w, "PUT", tv.ID, tvTok, ScreenConfigWrite{Rev: second.Rev, Config: []byte(whole)})
	if status != 200 {
		t.Fatalf("64 KB: %d", status)
	}
	if status, code, _ := settings(w, "PUT", tv.ID, tvTok, ScreenConfigWrite{Rev: big.Rev, Config: []byte(`{"b":1,` + whole[1:])}); status != 413 || code != "too_big" {
		t.Errorf("more than 64 KB: %d %s", status, code)
	}

	// Somebody else is picked on the screen: it keeps its settings.
	if rec := w.do("POST", "/api/profile", tvTok, SelectProfile{ID: w.mila.ID}); rec.Code != 200 {
		t.Fatalf("picking: %d %s", rec.Code, rec.Body)
	}
	if status, _, now := settings(w, "GET", tv.ID, tvTok, nil); status != 200 || now.Rev != big.Rev {
		t.Errorf("after another person was picked: %d %d", status, now.Rev)
	}
}

func TestOneScreenIsMadeLikeAnother(t *testing.T) {
	w := newWorld(t, false)
	samTok, sam := w.screen(w.sam.ID)
	oldTok, old := w.screen(w.sam.ID)
	if status, _, _ := settings(w, "PUT", old.ID, oldTok, `{"rev":0,"config":{"keys":"mine"}}`); status != 200 {
		t.Fatalf("write: %d", status)
	}
	setups := func() []ScreenSetup {
		t.Helper()
		return decode[[]ScreenSetup](t, w.do("GET", "/api/screens/configs", samTok, nil))
	}
	want(t, w.do("PUT", "/api/screens/"+old.ID, samTok, ScreenEdit{Name: "Bedroom TV"}), 200, "")
	want(t, w.do("DELETE", "/api/screens/"+old.ID, samTok, nil), 200, "") // the box is paired anew
	if list := setups(); len(list) != 1 || list[0].ID != old.ID || list[0].Name != "Bedroom TV" || !list[0].Gone {
		t.Fatalf("what can be copied: %+v", list)
	}
	status, _, copied := settings(w, "PUT", sam.ID, samTok, ScreenConfigWrite{From: old.ID})
	if status != 200 || string(copied.Config) != `{"keys":"mine"}` {
		t.Fatalf("made like the bedroom TV: %d %s", status, copied.Config)
	}
	if status, code, _ := settings(w, "PUT", old.ID, samTok, `{"rev":0,"config":{}}`); status != 404 {
		t.Errorf("writing to a screen that is gone: %d %s", status, code)
	}
	if status, code, _ := settings(w, "PUT", sam.ID, samTok, ScreenConfigWrite{Rev: copied.Rev, From: "nobody"}); status != 404 {
		t.Errorf("copying a screen that never was: %d %s", status, code)
	}
	// A screen that never saved anything is one with the usual settings.
	_, plain := w.screen(w.sam.ID)
	if status, _, now := settings(w, "PUT", sam.ID, samTok, ScreenConfigWrite{Rev: copied.Rev, From: plain.ID}); status != 200 || string(now.Config) != `{}` {
		t.Errorf("made like a new one: %d %s", status, now.Config)
	}
	want(t, w.do("DELETE", "/api/screens/"+old.ID+"/config", samTok, nil), 204, "")
	if list := setups(); len(list) != 1 || list[0].ID != sam.ID || !list[0].This {
		t.Errorf("after the gone one was forgotten: %+v", list)
	}
}

// Boot names what this screen watched, as this person may see it: the first of them is what
// "open on the last channel" opens.
func TestBootNamesTheScreensLastChannels(t *testing.T) {
	w := newWorld(t, false)
	tok, d := w.screen(w.sam.ID)
	other, _ := w.screen(w.sam.ID)
	at := time.Now().Add(-time.Hour)
	for i, key := range []string{"c:us:toons", "c:us:gone", "c:us:latest"} {
		if err := w.st.SaveScreenChannel(ctx, d.ID, key, at.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	recent := func(token string) []string {
		var out []string
		for _, c := range decode[Boot](t, w.do("GET", "/api/boot", token, nil)).Recent {
			out = append(out, c.Key)
		}
		return out
	}
	if got := recent(tok); !slices.Equal(got, []string{"c:us:latest", "c:us:toons"}) {
		t.Errorf("an adult's: %v", got)
	}
	if got := recent(other); len(got) != 0 {
		t.Errorf("another screen's: %v", got)
	}
	want(t, w.do("POST", "/api/profile", tok, SelectProfile{ID: w.mila.ID}), 200, "")
	if got := recent(tok); !slices.Equal(got, []string{"c:us:toons"}) {
		t.Errorf("a child's: %v", got)
	}
}

func TestStillWatchingIsAPreference(t *testing.T) {
	w := newWorld(t, false)
	tok, _ := w.screen(w.sam.ID)
	prefs := func() Prefs { return decode[Prefs](t, w.do("GET", "/api/prefs", tok, nil)) }
	if p := prefs(); p.StillHours != 4 {
		t.Errorf("unless somebody chose: %d", p.StillHours)
	}
	for _, bad := range []string{`{"stillHours":9}`, `{"stillHours":-1}`} {
		want(t, w.do("PUT", "/api/prefs", tok, bad), 400, "bad_request")
	}
	want(t, w.do("PUT", "/api/prefs", tok, `{"stillHours":0}`), 200, "")
	if p := prefs(); p.StillHours != 0 {
		t.Errorf("never: %d", p.StillHours)
	}
	// Saving something else leaves it.
	want(t, w.do("PUT", "/api/prefs", tok, `{"theme":"black"}`), 200, "")
	if p := prefs(); p.StillHours != 0 {
		t.Errorf("after another change: %d", p.StillHours)
	}
}

// A device that another one's change leaves with nobody on it is told to ask who is there: its pages learn that from
// nothing else.
func TestADevicePutOffItsProfileIsTold(t *testing.T) {
	w := newWorld(t, false)
	_, tv := w.screen(w.sam.ID)
	samTok, _ := w.screen(w.sam.ID)
	listening, _, _, _, _ := w.s.hub.subscribe(tv.ID, w.sam.ID, true, "")
	want(t, w.do("PUT", "/api/screens/"+tv.ID, samTok, ScreenEdit{Trust: "kid"}), 200, "")
	for {
		select {
		case f := <-listening.queue:
			if f.name == "changed" && strings.Contains(string(f.data), `"locks"`) {
				return
			}
		default:
			t.Fatal("the device was not told to ask again who is on it")
		}
	}
}
