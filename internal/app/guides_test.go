package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// An adult adds a guide of their own: tomorrow fills in, a restart keeps it, a child sees
// only the hours of what is not for them, and nobody learns the address.
func TestExtraGuides(t *testing.T) {
	h := newKidsHouse(t)
	now := time.Now().Truncate(time.Hour)
	entry := func(id, title, inner string, from, to int) string {
		const stamp = "20060102150405 -0700"
		return fmt.Sprintf(`<programme channel="%s" start="%s" stop="%s"><title>%s</title>%s</programme>`, id, now.Add(time.Duration(from)*time.Hour).Format(stamp), now.Add(time.Duration(to)*time.Hour).Format(stamp), title, inner)
	}
	doc := `<tv><channel id="news"><display-name>Forbidden News HD</display-name></channel><channel id="toons"><display-name>Harbor Toons</display-name></channel><channel id="else"><display-name>Something Else</display-name></channel>` +
		entry("news", "Forbidden Tomorrow", `<sub-title>Part one</sub-title><episode-num system="onscreen">S2 E3</episode-num><category>Documentary</category>`, 30, 31) +
		entry("news", "Live: NHL Hockey", `<desc>The Boston Bruins host the Buffalo Sabres at TD Garden.</desc><category>Sports</category>`, 31, 34) +
		entry("toons", "Harbor Pups at Sea", `<category>Movie</category><date>2026</date>`, 30, 32) +
		entry("toons", "Forbidden Night", `<rating system="VCHIP"><value>TV-MA</value></rating>`, 32, 34) + entry("else", "Elsewhere", "", 30, 31) + `</tv>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(doc)) }))
	defer srv.Close()
	read := func(path, who string, v any) {
		t.Helper()
		rec := h.do("GET", path, who, "")
		if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "canary") || strings.Contains(rec.Body.String(), srv.URL) {
			t.Fatalf("%s as %s: %d %.300s", path, who, rec.Code, rec.Body)
		}
		if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
			t.Fatal(err)
		}
	}
	for _, who := range []string{"mila", "theo"} {
		if rec := h.do("GET", "/api/guides", who, ""); rec.Code != http.StatusForbidden {
			t.Errorf("%s reads the guides: %d", who, rec.Code)
		}
	}
	if rec := h.do("POST", "/api/guides", "sam", `{"address":"`+srv.URL+`/guide.xml?password=canary","name":"Mine"}`); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "canary") {
		t.Fatalf("adding: %d %s", rec.Code, rec.Body)
	}
	var g api.Guides
	h.until("the guide was matched", func() bool {
		g = api.Guides{} // what is false is left out, and would stay as it was
		read("/api/guides", "sam", &g)
		return len(g.Sources) == 1 && g.Sources[0].Channels == 2 && !g.Sources[0].Busy
	})
	at := now.Add(30 * time.Hour).Unix()
	rows := func(who string) map[string][]string {
		var w api.GuideWindow
		read(fmt.Sprintf("/api/guide?scope=country:us&hours=6&from=%d", at), who, &w)
		out := map[string][]string{}
		for i, c := range w.Channels {
			for _, p := range w.Rows[i] {
				out[c.Key] = append(out[c.Key], p.Title)
			}
		}
		return out
	}
	const news, toons = "c:us:forbidden-news", "c:us:harbor-toons"
	h.until("tomorrow is in the guide", func() bool { return len(rows("sam")[news]) == 2 })
	if r := rows("sam"); strings.Join(r[news], ",") != "Forbidden Tomorrow,NHL Hockey" || strings.Join(r[toons], ",") != "Harbor Pups at Sea,Forbidden Night" {
		t.Errorf("tomorrow: %v", r)
	}
	if r := rows("mila"); strings.Join(r[toons], ",") != "Harbor Pups at Sea,Adults only" || r[news] != nil {
		t.Errorf("tomorrow for a kid: %v", r)
	}
	var p api.ProgramDetail
	read(fmt.Sprintf("/api/channels/%s/program?start=%d", news, at), "sam", &p)
	if p.Program.Code != "S2 E3" || p.Program.Hue != model.HueDocs {
		t.Errorf("the program: %+v", p)
	}
	read(fmt.Sprintf("/api/channels/%s/program?start=%d", toons, at), "sam", &p)
	if p.Title == nil || p.Title.Key != "m:harbor-pups-at-sea-2026" {
		t.Errorf("not linked to the library: %+v", p.Title)
	}
	var ev api.Events
	read("/api/events?when=week", "sam", &ev)
	found := false
	for _, e := range ev.Events {
		found = found || e.Title == "Sabres at Bruins" && len(e.Feeds) == 1 && e.Feeds[0].Channel == news
	}
	if !found {
		t.Errorf("the game is not on the Events page: %+v", ev.Events)
	}
	// Somebody corrects it.
	var o []api.GuideOption
	read("/api/channels/"+news+"/guide?q=else", "sam", &o)
	if len(o) != 1 || o[0].From != "Mine" {
		t.Fatalf("options: %+v", o)
	}
	if rec := h.do("PUT", "/api/channels/"+news+"/guide", "sam", `{"guide":"`+o[0].Guide+`","id":"else"}`); rec.Code != http.StatusNoContent {
		t.Fatalf("choosing: %d %s", rec.Code, rec.Body)
	}
	var c api.ChannelDetail
	h.until("the choice is in use", func() bool {
		c = api.ChannelDetail{}
		read("/api/channels/"+news, "sam", &c)
		return c.Guide != nil && c.Guide.Why == "chosen"
	})
	if r := rows("sam"); strings.Join(r[news], ",") != "Elsewhere" {
		t.Errorf("after choosing: %v", r)
	}
	if set := h.app.Catalog.Extra(); set == nil || len(set.Matches) != 2 {
		t.Errorf("what a restart begins with: %+v", set)
	}
	// A choice made with other changes to a channel is taken back with them, and the guide is matched again.
	var done api.ChannelsChanged
	h.want(200, "DELETE", "/api/channels/"+news+"?undo=1", "sam", "", &done)
	h.until("the reset dropped the choice", func() bool { return strings.Join(rows("sam")[news], ",") != "Elsewhere" })
	h.want(200, "POST", "/api/channels/undo/"+done.Undo, "sam", "", nil)
	h.until("the choice is back in use", func() bool { return strings.Join(rows("sam")[news], ",") == "Elsewhere" })
	// A choice is part of what an export has, and an import has the guides matched with the file's choices at once.
	saved := h.do("GET", "/api/export", "sam", "").Body.String()
	if rec := h.do("DELETE", "/api/channels/"+news+"/guide", "sam", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("forgetting the choice: %d %s", rec.Code, rec.Body)
	}
	h.until("the choice is gone", func() bool { return strings.Join(rows("sam")[news], ",") != "Elsewhere" })
	if rec := h.do("POST", "/api/import", "sam", saved); rec.Code != http.StatusNoContent {
		t.Fatalf("import: %d %s", rec.Code, rec.Body)
	}
	if rec := h.do("POST", "/api/profile", "sam", `{"id":"`+h.ids["sam"]+`","pin":"1234"}`); rec.Code != http.StatusOK { // everybody is new
		t.Fatalf("who is watching: %d %s", rec.Code, rec.Body)
	}
	h.until("the file's choice is in use", func() bool { return strings.Join(rows("sam")[news], ",") == "Elsewhere" })
}
