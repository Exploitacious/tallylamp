package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/media/ts/tstest"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// outside fetches an address as another app on the box does: with nothing but the address.
func (h *house) outside(url, rng string) (int, []byte) {
	h.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		h.t.Fatal(err)
	}
	if rng != "" {
		req.Header.Set("Range", rng)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		h.t.Fatal(err)
	}
	return res.StatusCode, b
}

// Another app gets complete addresses that need no cookie, for a channel and for a movie's own file, and
// nothing of them names the engine or is logged.
func TestAnotherAppPlaysFromTheAddress(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	sam := h.signIn("Living room TV", h.sam)
	ch := h.cat.plain(t, 1, nil)[0]
	external := func(r *api.PlayRequest) { r.External = true }

	p := sam.play(ch.Key, external)
	url := p.Session.URL
	if !p.Session.External || !strings.HasPrefix(url, h.web.URL+"/m/") {
		t.Fatalf("session %+v", p.Session)
	}
	h.noSecrets("POST /api/play", []byte(p.body))
	code, list := h.outside(url, "")
	if code != 200 || !strings.Contains(string(list), "#EXTM3U") {
		t.Fatalf("%d %.200s", code, list)
	}
	base := url[:strings.LastIndex(url, "/")+1]
	var seg string
	for line := range strings.Lines(string(list)) {
		if line = strings.TrimSpace(line); line != "" && line[0] != '#' {
			seg = line
		}
	}
	if code, b := h.outside(base+seg, ""); code != 200 || len(tstest.Packets(t, b, "v")) == 0 {
		t.Fatalf("segment %s: %d, %d bytes", seg, code, len(b))
	}

	movie := h.cat.films(t, 1, "mkv")[0]
	m := sam.play(movie.Key, external)
	if m.Session.Mode != "file" || !strings.HasSuffix(m.Session.URL, "/file") || !strings.HasPrefix(m.Session.URL, h.web.URL) {
		t.Fatalf("movie %+v", m.Session)
	}
	if code, b := h.outside(m.Session.URL, "bytes=0-3"); code != 206 || string(b) != "\x1a\x45\xdf\xa3" {
		t.Errorf("the file as it is: %d %x", code, b)
	}
	// The channel's address died with the next press on that screen.
	if code, _ := h.outside(url, ""); code != 410 {
		t.Errorf("the old address answers %d", code)
	}
	token := strings.Split(strings.TrimPrefix(m.Session.URL, h.web.URL+"/m/"), "/")[0]
	if strings.Contains(h.log.String(), token) {
		t.Error("the log has the address")
	}
	h.noSecrets("the log", []byte(h.log.String()))
	h.noTwo()
}

// A second picture, the switch for watching privately and the picker, over HTTP.
func TestASecondPictureAndAPrivateScreen(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	desk, kitchen, sofa := h.signIn("Desk", h.sam), h.signIn("Kitchen", h.mila), h.signIn("Sofa", h.sam)
	ch := h.cat.plain(t, 2, nil)
	movie := h.cat.films(t, 1, "mp4")[0]

	// The movie comes into the house first.
	m := desk.play(movie.Key)
	desk.toFirst(m)
	h.until(60*time.Second, "the movie is here", func() bool {
		desk.beat(m.Session.ID, api.Beat{Pos: 1, State: "playing"})
		return h.p.FilmStatus(m.Session.Source).Complete
	})
	first := desk.play(ch[0].Key)
	desk.toFirst(first)
	beside := func(r *api.PlayRequest) { r.Beside = first.Session.ID }

	var offered api.Beside
	desk.do(http.MethodGet, "/api/play/"+first.Session.ID+"/beside", nil, &offered, http.StatusOK)
	var films []string
	for _, r := range offered.Rows {
		for _, c := range r.Cards {
			if r.ID == "films" {
				films = append(films, c.Key)
			}
		}
	}
	if !slices.Contains(films, movie.Key) {
		t.Errorf("offered %+v", offered)
	}
	second := desk.play(movie.Key, beside)
	desk.toFirst(second)
	refused, err := desk.press(api.PlayRequest{Target: api.Target{Key: ch[1].Key}, Beside: first.Session.ID, Caps: api.Caps{MSE: true}})
	if err != nil || refused.code != 422 || !strings.Contains(refused.body, `"needs_line"`) {
		t.Fatalf("%d %s %v", refused.code, refused.body, err)
	}
	if !desk.beat(first.Session.ID, api.Beat{Pos: float64(time.Now().Unix()), State: "playing"}).OK ||
		!desk.beat(second.Session.ID, api.Beat{Pos: 3, State: "playing"}).OK {
		t.Fatal("a picture ended")
	}

	// The switch: what plays becomes private, the line says something is on, and the screen knows.
	desk.do(http.MethodPut, "/api/private", api.PrivateRequest{On: true}, nil, http.StatusNoContent)
	if b := desk.boot(); !b.Screen.Private {
		t.Errorf("boot %+v", b.Screen)
	}
	var line api.Line
	h.until(5*time.Second, "the lamp says something", func() bool {
		sofa.do(http.MethodGet, "/api/line", nil, &line, http.StatusOK)
		return line.Say == "Desk: something"
	})
	raw, _ := json.Marshal(line)
	if strings.Contains(string(raw), ch[0].Name) || strings.Contains(string(raw), ch[0].Key) {
		t.Errorf("the lamp names it: %s", raw)
	}
	var screens []api.Screen
	sofa.do(http.MethodGet, "/api/screens", nil, &screens, http.StatusOK)
	for _, s := range screens {
		if s.Name == "Desk" && (s.Playing != nil || s.Private) {
			t.Errorf("the list of screens tells: %+v", s)
		}
	}
	next := desk.play(ch[1].Key)
	if !next.Session.Private {
		t.Errorf("session %+v", next.Session)
	}
	code, body, err := kitchen.call(http.MethodPut, "/api/private", api.PrivateRequest{On: true}, nil)
	if err != nil || code != 403 {
		t.Errorf("a child's switch: %d %s %v", code, body, err)
	}
	desk.do(http.MethodPut, "/api/private", api.PrivateRequest{}, nil, http.StatusNoContent)

	// A child who is chosen on that screen is never private, and reads nothing else: their app would ask for what is refused. The grown-up who
	// comes back is as unseen as before, and a start of the app ends it also while the child is there.
	choose := func(who store.Profile, pin string) {
		if err := h.au.SelectProfile(t.Context(), store.Device{ID: desk.boot().Screen.ID}, who.ID, pin); err != nil {
			t.Fatal(err)
		}
	}
	desk.do(http.MethodPut, "/api/private", api.PrivateRequest{On: true}, nil, http.StatusNoContent)
	choose(h.mila, "")
	if b := desk.boot(); b.Screen.Private {
		t.Errorf("a child on it: %+v", b.Screen)
	}
	choose(h.sam, "2468")
	if b := desk.boot(); !b.Screen.Private {
		t.Errorf("the grown-up is back: %+v", b.Screen)
	}
	choose(h.mila, "")
	desk.do(http.MethodPut, "/api/private", api.PrivateRequest{}, nil, http.StatusNoContent)
	choose(h.sam, "2468")
	if b := desk.boot(); b.Screen.Private {
		t.Errorf("it was turned off: %+v", b.Screen)
	}

	var log api.LineLog
	h.until(5*time.Second, "the log knows that something was on", func() bool {
		sofa.do(http.MethodGet, "/api/line/log", nil, &log, http.StatusOK)
		return len(log.Entries) > 0 && log.Entries[0].What == "Something private"
	})
	h.noTwo()
}
