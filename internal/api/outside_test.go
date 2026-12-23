package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Another program of the house: a key an adult makes, that can look or also act, that is
// told once, counted, and taken back at once.
func TestKeysForOtherPrograms(t *testing.T) {
	w := newWorld(t, false)
	adult, _ := w.screen(w.sam.ID)
	make := func(scope string) AccessToken {
		t.Helper()
		rec := w.do("POST", "/api/tokens", adult, AccessToken{Name: "Home Assistant", Scope: scope})
		var out AccessToken
		if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &out) != nil || !strings.HasPrefix(out.Secret, "lamp_") || len(out.Secret) < 40 {
			t.Fatalf("making a key: %d %s", rec.Code, rec.Body)
		}
		return out
	}
	call := func(method, path, secret, body string) *httptest.ResponseRecorder {
		var in any
		if body != "" {
			in = body
		}
		r := w.request(method, path, "", in)
		r.Header.Del("Origin") // a program has none
		if secret != "" {
			r.Header.Set("Authorization", "Bearer "+secret)
		}
		return w.send(r)
	}
	look, act := make("read"), make("control")

	rec := call("GET", "/api/state", look.Secret, "")
	var state HouseState
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &state) != nil || state.Line == "" || len(state.Screens) == 0 {
		t.Fatalf("looking: %d %s", rec.Code, rec.Body)
	}
	if rec := call("POST", "/api/do", look.Secret, `{"do":"stop","screen":"Desk"}`); rec.Code != 403 || errorCode(rec) != "read_only" {
		t.Errorf("a key that may only look acted: %d %s", rec.Code, rec.Body)
	}
	if rec := call("POST", "/api/do", act.Secret, `{"do":"stop","screen":"nowhere"}`); errorCode(rec) != "no_screen" {
		t.Errorf("an unknown screen: %d %s", rec.Code, rec.Body)
	}
	if rec := call("POST", "/api/do", act.Secret, `{"do":"stop","screen":"`+strings.ToUpper(state.Screens[0].Name)+`"}`); errorCode(rec) != "screen_offline" {
		t.Errorf("a screen that is closed, by its name: %d %s", rec.Code, rec.Body)
	}
	if rec := call("POST", "/api/do", act.Secret, `{"do":"delete everything"}`); rec.Code != 400 {
		t.Errorf("an unknown wish: %d %s", rec.Code, rec.Body)
	}
	// A key opens these two routes and no other, and a browser's session does not open them.
	for _, path := range []string{"/api/house", "/api/tokens", "/api/home", "/api/export"} {
		if rec := call("GET", path, act.Secret, ""); rec.Code != 401 {
			t.Errorf("%s with a key: %d", path, rec.Code)
		}
	}
	if rec := w.do("GET", "/api/state", adult, nil); errorCode(rec) != "token_needed" {
		t.Errorf("with a session: %d %s", rec.Code, rec.Body)
	}
	// The list never tells the secret, and nothing that leaves or is logged does.
	rec = w.do("GET", "/api/tokens", adult, nil)
	if s := rec.Body.String(); strings.Contains(s, act.Secret) || !strings.Contains(s, `"lastUsed"`) || strings.Contains(w.log.String(), act.Secret) {
		t.Errorf("the list: %s", s)
	}
	for range aMinute {
		rec = call("GET", "/api/state", look.Secret, "")
	}
	if rec.Code != http.StatusTooManyRequests {
		t.Errorf("asked %d times in a minute: %d", aMinute+1, rec.Code)
	}
	if rec := w.do("DELETE", "/api/tokens/"+act.ID, adult, nil); rec.Code != 204 {
		t.Fatalf("taking it back: %d", rec.Code)
	}
	if rec := call("GET", "/api/state", act.Secret, ""); rec.Code != 401 {
		t.Errorf("a key that was taken back: %d", rec.Code)
	}
	// Guessing gets slower, and does not keep anybody from signing in.
	slowed := false
	for range 30 {
		slowed = slowed || call("GET", "/api/state", "lamp_guess", "").Code == http.StatusTooManyRequests
	}
	if !slowed {
		t.Error("guessing is as fast as ever")
	}
}
