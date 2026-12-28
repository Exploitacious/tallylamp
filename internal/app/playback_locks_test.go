package app

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// A screen that asks every time asks again when somebody comes back to a channel, however soon that is. A second picture
// beside it does not leave it, and neither does playing it anew.
func TestWhoeverComesBackToALockedChannelIsAskedAgain(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	tv := h.signInOn(store.TrustShared, "Living room TV", h.sam)
	two := h.cat.plain(t, 2, nil)
	secret, other := two[0].Key, two[1].Key
	h.signIn("Phone", h.sam).do("PUT", "/api/channels/"+secret, map[string]any{"locked": true}, nil, http.StatusOK)

	asked := func(opt ...func(*api.PlayRequest)) bool {
		t.Helper()
		req := api.PlayRequest{Target: api.Target{Key: secret}}
		for _, o := range opt {
			o(&req)
		}
		p, err := tv.press(req)
		if err != nil {
			t.Fatal(err)
		}
		return p.code == http.StatusForbidden && strings.Contains(p.body, `"locked"`)
	}
	pin := func() {
		t.Helper()
		tv.do("POST", "/api/unlock", api.Unlock{What: "channels", Key: secret, PIN: "2468"}, nil, http.StatusOK)
	}
	if !asked() {
		t.Fatal("it is not locked")
	}
	pin()
	if asked() {
		t.Fatal("asked again right after the PIN")
	}
	first := tv.play(secret)
	if _, err := tv.press(api.PlayRequest{Target: api.Target{Key: other}, Beside: first.Session.ID}); err != nil {
		t.Fatal(err)
	}
	if asked() {
		t.Error("asked again, and nobody has left it")
	}
	told := func() bool {
		return slices.ContainsFunc(heard[api.Changed](tv, "changed"), func(c api.Changed) bool { return c.What == "locks" })
	}
	if told() {
		t.Error("told that it is shut while it plays")
	}
	tv.play(other)
	if !asked() {
		t.Error("back at it, and nobody was asked")
	}
	h.until(5*time.Second, "the screen to hear that it is shut", told)
	pin()
	if asked() {
		t.Error("the PIN does not open it again")
	}
}
