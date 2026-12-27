package app

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// named fails for a channel that the house log or the picker of another screen says by name or key.
func (h *house) keptQuiet(other *screen, beside string, chs ...model.Channel) {
	h.t.Helper()
	var log api.LineLog
	other.do(http.MethodGet, "/api/line/log", nil, &log, http.StatusOK)
	var offered api.Beside
	other.do(http.MethodGet, "/api/play/"+beside+"/beside", nil, &offered, http.StatusOK)
	// What is on the disk is offered as that, and says nothing of who watched it (LINE.md, "Watching privately").
	on := []api.Row{}
	for _, r := range offered.Rows {
		if r.ID == "on" {
			on = append(on, r)
		}
	}
	for _, said := range []any{log.Entries, on} {
		b, err := json.Marshal(said)
		if err != nil {
			h.t.Fatal(err)
		}
		for _, c := range chs {
			if strings.Contains(string(b), c.Name) || strings.Contains(string(b), c.Key) {
				h.t.Errorf("%q was watched privately and is said: %s", c.Name, b)
			}
		}
	}
}

// What a private screen watched stays unsaid when it stops, and when it goes on to something that is in the house:
// the line has the stream for a moment longer, with nobody on it.
func TestWhatWasWatchedPrivatelyIsNotNamedAfterwards(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	desk, sofa := h.signIn("Desk", h.sam), h.signIn("Sofa", h.sam)
	ch := h.cat.plain(t, 3, nil)
	movie := h.cat.films(t, 1, "mp4")[0]
	m := sofa.play(movie.Key)
	sofa.toFirst(m)
	h.until(60*time.Second, "the movie is here", func() bool {
		sofa.beat(m.Session.ID, api.Beat{Pos: 1, State: "playing"})
		return h.p.FilmStatus(m.Session.Source).Complete
	})
	desk.do(http.MethodPut, "/api/private", api.PrivateRequest{On: true}, nil, http.StatusNoContent)
	after := func() {
		for range 6 {
			h.keptQuiet(sofa, m.Session.ID, ch...)
			time.Sleep(500 * time.Millisecond)
		}
	}
	a := desk.play(ch[0].Key)
	desk.toFirst(a)
	b := desk.play(ch[1].Key, func(r *api.PlayRequest) { r.Replace = a.Session.ID })
	desk.toFirst(b)
	desk.stop(b.Session.ID)
	after()
	c := desk.play(ch[2].Key)
	desk.toFirst(c)
	desk.play(movie.Key, func(r *api.PlayRequest) { r.Replace = c.Session.ID })
	after()
}

// A recording with an age above a child is in none of their lists, and is not played to them by its number.
func TestAChildIsNotPlayedARatedRecording(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	sam := h.signIn("Desk", h.sam)
	exact(sam)
	ch := h.cat.plain(t, 1, func(c model.Channel) bool {
		return c.Catchup == 0 && h.app.Catalog.Playable().Allowed(h.mila.ID, c.Key)
	})[0]
	var rec api.Recording
	sam.do(http.MethodPost, "/api/recordings", api.RecordRequest{Channel: ch.Key, Stop: time.Now().Add(8 * time.Second).Unix(), Title: "Evening Block"}, &rec, http.StatusOK)
	h.until(60*time.Second, "it is recorded", func() bool {
		var all []api.Recording
		sam.do(http.MethodGet, "/api/recordings", nil, &all, http.StatusOK)
		return len(all) == 1 && (all[0].State == "done" || all[0].State == "partial")
	})
	// What a time by the clock learns from the guide: an age above the child.
	h.down()
	st, err := store.Open(t.Context(), filepath.Join(h.dir, "tallylamp.db"))
	if err != nil {
		t.Fatal(err)
	}
	list, err := st.Recordings(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	list[0].Snap.Age = 17
	if _, err := st.SaveRecording(t.Context(), list[0]); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	h.start(store.Source{URL: h.where, Username: sourceUser, Password: sourcePass, AdminKey: adminKey, TVUsername: "tv", TVPassword: "tv"}, h.dial)
	kid := h.signIn("Room", h.mila)
	var mine []api.Recording
	kid.do(http.MethodGet, "/api/recordings", nil, &mine, http.StatusOK)
	p, err := kid.press(api.PlayRequest{Target: api.Target{Key: rec.Card.Key}})
	if len(mine) != 0 || err != nil || p.code != http.StatusForbidden {
		t.Errorf("listed %d, played by its number: %d %s %v", len(mine), p.code, p.body, err)
	}
}
