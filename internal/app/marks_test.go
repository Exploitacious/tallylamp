package app

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/auth"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// The history is made from what was kept of things, and its cards are still marked as the person marked them: an
// app that offered to add a favorite again would offer to take it away with the Undo.
func TestCardsOfTheHistoryCarryTheMarks(t *testing.T) {
	h := newListsHouse(t)
	const film = "m:the-forbidden-lantern-2026"
	h.want(204, "PUT", "/api/favorites/"+news, "sam", "", nil)
	h.want(204, "PUT", "/api/watchlist/"+film, "sam", "", nil)
	h.want(204, "PUT", "/api/seen/"+film, "sam", "", nil)
	h.want(204, "PUT", "/api/taste/"+film, "sam", `{"verdict":"more"}`, nil)
	for i, key := range []string{news, film} {
		if err := h.st.AddWatched(ctx, h.ids["sam"], store.Watched{Key: key, At: time.Now().Unix() - int64(i*3600), Secs: 300, Screen: "tv"}); err != nil {
			t.Fatal(err)
		}
	}
	var got api.History
	h.want(200, "GET", "/api/history?playable=0", "sam", "", &got)
	cards := map[string]api.Card{}
	for _, x := range got.Items {
		cards[x.Card.Key] = x.Card
	}
	if c := cards[news]; !c.Fav {
		t.Errorf("a favorite channel: %+v", c)
	}
	if c := cards[film]; !c.Listed || !c.Seen || c.Taste != "more" {
		t.Errorf("a film on the watchlist, watched and liked: %+v", c)
	}

	// What this screen watched lately.
	var boot api.Boot
	h.want(200, "GET", "/api/boot", "sam", "", &boot)
	if err := h.st.SaveScreenChannel(ctx, boot.Screen.ID, news, time.Now()); err != nil {
		t.Fatal(err)
	}
	h.want(200, "GET", "/api/boot", "sam", "", &boot)
	if len(boot.Recent) != 1 || !boot.Recent[0].Fav {
		t.Errorf("watched lately: %+v", boot.Recent)
	}

	// A program that is on the list already: the press that adds it again has nothing to take back.
	path := fmt.Sprintf("/api/watchlist/%s@%d?undo=1", news, h.next)
	var first, again api.Undoable
	h.want(200, "PUT", path, "sam", "", &first)
	h.want(200, "PUT", path, "sam", "", &again)
	if first.Undo == "" || again.Undo != "" {
		t.Errorf("added as %q, then again as %q", first.Undo, again.Undo)
	}
	h.want(204, "POST", "/api/undo/"+first.Undo, "sam", "", nil)
	if l := h.library("sam"); len(l.Programs) != 0 {
		t.Errorf("not taken back: %+v", l.Programs)
	}
}

// What another screen plays and the recordings are marked for whoever asks.
func TestCardsAreMarkedForWhoeverAsks(t *testing.T) {
	h := newHouse(t)
	pin := "1357"
	other, err := h.au.SaveProfile(ctx, "", auth.ProfileEdit{Name: "Ada", Kind: store.Adult, Color: h.sam.Color, PIN: &pin})
	if err != nil {
		t.Fatal(err)
	}
	desk, phone := h.signIn("Desk", h.sam), h.signIn("Phone", other)
	ch := h.cat.plain(t, 1, func(c model.Channel) bool { return c.Catchup == 0 })[0]
	desk.do(http.MethodPut, "/api/favorites/"+ch.Key, nil, nil, http.StatusNoContent)

	var rec api.Recording
	desk.do(http.MethodPost, "/api/recordings", api.RecordRequest{Channel: ch.Key, Stop: time.Now().Add(40 * time.Second).Unix(), Title: "The Lamp"}, &rec, http.StatusOK)
	desk.do(http.MethodPut, "/api/seen/"+rec.Card.Key, nil, nil, http.StatusNoContent)
	var all []api.Recording
	h.until(30*time.Second, "something of the recording", func() bool {
		desk.do(http.MethodGet, "/api/recordings", nil, &all, http.StatusOK)
		return len(all) == 1 && all[0].Since > 0
	})
	if !all[0].Card.Seen {
		t.Errorf("a watched recording in the list: %+v", all[0].Card)
	}
	if p := desk.play(rec.Card.Key, at(0)); !p.Session.Card.Seen {
		t.Errorf("a watched recording in the player: %+v", p.Session.Card)
	} else {
		desk.stop(p.Session.ID)
	}

	desk.play(ch.Key)
	playing := func(s *screen) (card api.Card) {
		var screens []api.Screen
		s.do(http.MethodGet, "/api/screens", nil, &screens, http.StatusOK)
		for _, x := range screens {
			if x.Name == "Desk" && x.Playing != nil {
				return *x.Playing
			}
		}
		t.Fatalf("the desk plays nothing: %+v", screens)
		return card
	}
	if c := playing(desk); !c.Fav {
		t.Errorf("their own favorite, playing: %+v", c)
	}
	if c := playing(phone); c.Fav {
		t.Errorf("somebody else's favorite came along with what their screen plays: %+v", c)
	}
}
