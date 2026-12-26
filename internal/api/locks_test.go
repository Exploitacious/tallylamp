package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/store"
)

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
