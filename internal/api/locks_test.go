package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/auth"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// Turning the setting on from a phone must not leave the TV's settings open.
func TestAnotherScreenSetsTheSettingsLock(t *testing.T) {
	w := newWorld(t, false)
	phone, _ := w.screen(w.sam.ID)
	tv, d := w.screen(w.sam.ID)
	want(t, w.do("PUT", "/api/screens/"+d.ID+"/locks", phone, LockRules{Settings: true}), 200, "")
	want(t, w.do("GET", "/api/screens/configs", tv, nil), 403, "settings_locked")
	want(t, w.do("POST", "/api/unlock", tv, Unlock{What: "settings", PIN: "1234"}), 200, "")
	want(t, w.do("GET", "/api/screens/configs", tv, nil), 200, "")
}

// Whoever leaves the settings closes them behind them, and a channel that a PIN has opened stays open.
func TestTheSettingsAloneAreClosedAgain(t *testing.T) {
	w := newWorld(t, false)
	tv, d := w.screen(w.sam.ID)
	if err := w.st.SetLocks(ctx, d.ID, store.Locks{Settings: true, Minutes: 30}); err != nil {
		t.Fatal(err)
	}
	for _, what := range []string{"channels", "settings"} {
		want(t, w.do("POST", "/api/unlock", tv, Unlock{What: what, PIN: "1234"}), 200, "")
	}
	want(t, w.do("DELETE", "/api/unlock?what=settings", tv, nil), 200, "")
	want(t, w.do("GET", "/api/screens/configs", tv, nil), 403, "settings_locked")
	now, err := w.st.Device(ctx, d.ID)
	if err != nil || now.Open.Until == 0 {
		t.Errorf("the channels went with them: %+v, %v", now.Open, err)
	}
	want(t, w.do("DELETE", "/api/unlock?what=channels", tv, nil), 400, "bad_request")
	want(t, w.do("DELETE", "/api/unlock", tv, nil), 200, "")
	if now, err = w.st.Device(ctx, d.ID); err != nil || now.Open.Until != 0 {
		t.Errorf("and without a word for what, everything is closed: %+v, %v", now.Open, err)
	}
}

func TestAClosedAppWaitsForItsPINBeforeReadingScreenData(t *testing.T) {
	var ended []string
	w := newWorld(t, false, func(c *Config, _ *auth.Options) {
		c.Parts.ScreenGone = func(screen string) { ended = append(ended, screen) }
	})
	token, d := w.screen(w.sam.ID)
	want(t, w.do("GET", "/api/boot?start=1", token, nil), 200, "")
	if len(ended) != 0 {
		t.Error("an app that begins without a PIN ends what it has just put on")
	}
	want(t, w.do("PUT", "/api/screens/"+d.ID+"/locks", token, LockRules{Start: true}), 200, "")
	want(t, w.do("GET", "/api/boot?start=1", token, nil), 200, "")
	if len(ended) != 1 || ended[0] != d.ID {
		t.Errorf("what the app had tuned to before it heard of the PIN goes on behind the pad: %q", ended)
	}
	for _, path := range []string{"/api/screens/" + d.ID + "/config", "/api/stream"} {
		want(t, w.do("GET", path, token, nil), 403, "app_locked")
	}
	want(t, w.do("POST", "/api/unlock", token, Unlock{What: "app", PIN: "1234"}), 200, "")
	want(t, w.do("GET", "/api/screens/"+d.ID+"/config", token, nil), 200, "")
}

// A screen that asks for the PIN at its settings asks on every route that is marked for it, and on no other.
func TestTheSettingsAreMarkedInThePolicy(t *testing.T) {
	w := newWorld(t, false)
	token, d := w.screen(w.sam.ID)
	if err := w.st.SetLocks(ctx, d.ID, store.Locks{Settings: true}); err != nil {
		t.Fatal(err)
	}
	for _, rule := range Routes {
		method, path, _ := strings.Cut(rule.Pattern, " ")
		if rule.Pattern == "POST /api/signout" {
			continue
		}
		var body any
		if method == http.MethodPost || method == http.MethodPut {
			body = "{}"
		}
		got := errorCode(w.do(method, concrete(path), token, body)) == "settings_locked"
		if want := rule.Level == NeedSettings; got != want {
			t.Errorf("%s asks for the PIN: %v, want %v", rule.Pattern, got, want)
		}
	}
}
