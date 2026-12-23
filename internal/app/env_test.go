package app

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/config"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// Whoever edits the environment and starts the server again gets what they wrote; what is
// left out stays as it was saved.
func TestTheEnvironmentWins(t *testing.T) {
	saved := store.Source{URL: "http://old", Username: "lamp", Password: "secret", AdminKey: "key", TVUsername: "sofa", TVPassword: "couch"}
	with := func(change func(*store.Source)) store.Source { s := saved; change(&s); return s }
	for name, tc := range map[string]struct {
		env  config.Engine
		want store.Source
		from string
	}{
		"nothing is set": {config.Engine{}, saved, ""},
		"all as it was":  {config.Engine(saved), saved, "TALLYLAMP_SOURCE_URL TALLYLAMP_SOURCE_USERNAME TALLYLAMP_SOURCE_PASSWORD TALLYLAMP_ENGINE_ADMIN_KEY TALLYLAMP_TV_USERNAME TALLYLAMP_TV_PASSWORD"},
		"the TV's login": {config.Engine{TVUsername: "tv", TVPassword: "new"},
			with(func(s *store.Source) { s.TVUsername, s.TVPassword = "tv", "new" }), "TALLYLAMP_TV_USERNAME TALLYLAMP_TV_PASSWORD"},
		"another TV user without a password": {config.Engine{TVUsername: "tv"}, // the saved one is somebody else's
			with(func(s *store.Source) { s.TVUsername, s.TVPassword = "tv", "" }), "TALLYLAMP_TV_USERNAME"},
		"only a new password": {config.Engine{Password: "changed"},
			with(func(s *store.Source) { s.Password = "changed" }), "TALLYLAMP_SOURCE_PASSWORD"},
		"the engine moved": {config.Engine{URL: "http://new", AdminURL: "http://new:9191"},
			with(func(s *store.Source) { s.URL, s.AdminURL = "http://new", "http://new:9191" }), "TALLYLAMP_SOURCE_URL TALLYLAMP_ENGINE_ADMIN_URL"},
	} {
		got, from := overlaid(saved, tc.env)
		if got != tc.want || strings.Join(from, " ") != tc.from {
			t.Errorf("%s: %+v from %v", name, got, from)
		}
	}
}

// The same with the server: it was set up without the TV's login, which is then added to the
// environment. It is used at the next start, said in the log and shown in Settings, and what
// is set there can't be changed here. Taken out again, it stays.
func TestAddedToTheEnvironmentLater(t *testing.T) {
	t.Parallel()
	h := newHouse(t, func(s *setting) { s.noTV = true })
	src := store.Source{URL: h.where, Username: sourceUser, Password: sourcePass, AdminKey: adminKey}
	h.until(10*time.Second, "a word in the log", func() bool { return strings.Contains(h.log.String(), "the TV rule is off") })
	settings := func() api.House {
		t.Helper()
		var set api.House
		h.signIn("Desk", h.sam).do(http.MethodGet, "/api/house", nil, &set, http.StatusOK)
		return set
	}
	if s := settings().Source; s.HasTV || s.TVProblem == "" || len(s.Env) != 0 {
		t.Errorf("before: %+v", s)
	}

	h.down()
	h.engine = config.Engine{TVUsername: "tv", TVPassword: "tv"}
	h.start(src, h.dial)
	h.until(10*time.Second, "the TV rule", func() bool { return h.p.room.AsTV() != nil })
	set := settings()
	if s := set.Source; !s.HasTV || s.TVProblem != "" || !slices.Equal(s.Env, []string{"tvUsername", "tvPassword"}) || s.TVPassword != "" {
		t.Errorf("after: %+v", s)
	}
	for _, say := range []string{"TALLYLAMP_TV_USERNAME, TALLYLAMP_TV_PASSWORD", "the TV rule is on"} {
		if !strings.Contains(h.log.String(), say) {
			t.Errorf("the log does not say %q", say)
		}
	}
	sam := h.signIn("Desk", h.sam)
	sam.do(http.MethodPut, "/api/house", set, nil, http.StatusOK) // the page as it is
	set.Source.TVUsername = ""
	if code, body, _ := sam.call(http.MethodPut, "/api/house", set, nil); code != http.StatusBadRequest || !strings.Contains(string(body), "TALLYLAMP_TV_USERNAME") {
		t.Errorf("changed in Settings what the environment sets: %d %s", code, body)
	}

	h.down()
	h.engine = config.Engine{}
	h.keepSource = true
	h.start(src, h.dial)
	if s := settings().Source; !s.HasTV || len(s.Env) != 0 {
		t.Errorf("taken out again: %+v", s)
	}
}
