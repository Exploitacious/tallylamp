package api

import (
	"bufio"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/store"
)

func testHub() *Hub { return NewHub(slog.New(slog.NewTextHandler(io.Discard, nil))) }

func queued(s *subscriber) string {
	var out []string
	for {
		select {
		case f := <-s.queue:
			out = append(out, f.name)
		default:
			return strings.Join(out, " ")
		}
	}
}

func TestHubAudiences(t *testing.T) {
	h := testHub()
	tv, _, _, _, _ := h.subscribe("tv", "sam", true, "")
	pad, _, _, _, _ := h.subscribe("pad", "mila", false, "")
	h.ToScreen("tv", "a", 1)
	h.ToProfile("mila", "", "b", 1)
	h.ToProfile("sam", "tv", "not-to-the-one-that-did-it", 1)
	h.ToAdults("c", 1)
	h.Broadcast("d", 1)
	h.ToScreen("", "nobody", 1)
	h.ToProfile("", "", "nobody", 1)
	if got := queued(tv); got != "a c d" {
		t.Errorf("tv got %q", got)
	}
	if got := queued(pad); got != "b d" {
		t.Errorf("pad got %q", got)
	}
	h.SetProfile("pad", "sam", true)
	h.ToAdults("e", 1)
	if got := queued(pad); got != "e" {
		t.Errorf("after switching profile: %q", got)
	}
	if !h.Online("pad") || !h.ProfileOnline("sam") || h.ProfileOnline("mila") {
		t.Error("presence is wrong")
	}
	h.subscribe("pad", "sam", true, "") // a second tab of the same screen
	if got := h.Listening(); len(got) != 2 {
		t.Errorf("listening: %+v", got)
	}
	h.Drop("pad")
	select {
	case <-pad.gone:
	default:
		t.Error("a revoked screen's stream stayed open")
	}
	h.Close()
	if _, _, _, _, ok := h.subscribe("x", "", false, ""); ok || h.Online("tv") {
		t.Error("a closed hub took a screen")
	}
}

func TestHubReplayGapAndSlowScreens(t *testing.T) {
	h := testHub()
	h.Broadcast("one", 1)
	h.ToScreen("other", "two", 1)
	h.ToScreen("tv", "three", 1)
	if h.Now("tv", "command", 1) {
		t.Fatal("delivered to a screen that isn't there")
	}
	id := func(n int) string { return fmt.Sprintf("%s-%d", h.boot, n) }
	_, replay, gap, _, _ := h.subscribe("tv", "", false, id(1))
	if gap || len(replay) != 1 || replay[0].name != "three" {
		t.Fatalf("replay %d gap %v", len(replay), gap)
	}
	for _, bad := range []string{"deadbeef-1", id(99), "junk"} {
		if _, _, gap, _, _ := h.subscribe("x", "", false, bad); !gap {
			t.Errorf("%s: no gap reported", bad)
		}
	}
	for range ringSize + 5 {
		h.Broadcast("flood", 1)
	}
	if _, _, gap, _, _ := h.subscribe("y", "", false, id(1)); !gap {
		t.Error("events older than the ring were not reported as missed")
	}

	// A screen that stops reading is dropped, and publishing never blocks.
	slow, _, _, _, _ := h.subscribe("slow", "", false, "")
	for range queueSize + 1 {
		h.Broadcast("x", 1)
	}
	select {
	case <-slow.gone:
	default:
		t.Fatal("a stuck screen was kept")
	}

	// Many tabs of one screen: the oldest goes.
	first, _, _, _, _ := h.subscribe("tabs", "", false, "")
	for range perScreen {
		h.subscribe("tabs", "", false, "")
	}
	select {
	case <-first.gone:
	default:
		t.Fatal("tabs are unbounded")
	}
}

// What was kept for a grown-up names what they looked at. The child who takes the screen after
// them can ask for it by hand (T4).
func TestNobodyIsReplayedWhatWasKeptForSomebodyElse(t *testing.T) {
	h := testHub()
	replayed := func(profile string, adult bool, from uint64) string {
		t.Helper()
		sub, replay, gap, _, _ := h.subscribe("tablet", profile, adult, fmt.Sprintf("%s-%d", h.boot, from))
		h.leave(sub)
		if gap {
			t.Fatal("a gap was reported where there is none")
		}
		var out []string
		for _, f := range replay {
			out = append(out, f.name)
		}
		return strings.Join(out, " ")
	}
	h.Broadcast("first", 1)
	h.subscribe("tablet", "sam", true, "")
	h.ToScreen("tablet", "grown-up", 1)
	h.ToScreen("phone", "elsewhere", 1)
	h.SetProfile("tablet", "sam", true) // somebody's profile was edited: everybody is said again
	if got := replayed("sam", true, 1); got != "grown-up" {
		t.Fatalf("for Sam: %q", got)
	}
	h.SetProfile("tablet", "mila", false)
	h.ToScreen("tablet", "theirs", 1)
	h.Broadcast("all", 1)
	if got := replayed("mila", false, 1); got != "theirs all" {
		t.Errorf("for Mila: %q", got)
	}
	h.SetProfile("tablet", "sam", true)
	if got := replayed("sam", true, 1); got != "all" {
		t.Errorf("for Sam again: %q", got)
	}
	// Asked in the moment between the choice and the word of it.
	h.ToScreen("tablet", "grown-up", 1)
	if got := replayed("mila", false, 1); got != "all" {
		t.Errorf("for Mila, too early: %q", got)
	}
}

func readEvent(t *testing.T, r *bufio.Reader) (name, id, data string) {
	t.Helper()
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		line = strings.TrimSuffix(line, "\n")
		key, value, _ := strings.Cut(line, ": ")
		switch key {
		case "event":
			name = value
		case "id":
			id = value
		case "data":
			data = value
		case "":
			if name != "" {
				return
			}
		}
	}
}

func TestStreamDeliversResumesAndCarriesCommands(t *testing.T) {
	w := newWorld(t, false)
	srv := httptest.NewServer(w.s)
	defer srv.Close()
	defer w.s.Events().Close() // before the server waits for its handlers
	tok, d := w.screen(w.sam.ID)
	open := func(last string) (*bufio.Reader, io.Closer) {
		t.Helper()
		req, err := http.NewRequest("GET", srv.URL+"/api/stream", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(&http.Cookie{Name: "tallylamp", Value: tok})
		if last != "" {
			req.Header.Set("Last-Event-ID", last)
		}
		client := &http.Client{Timeout: 5 * time.Second}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if res.Header.Get("Content-Type") != "text/event-stream" || res.Header.Get("Content-Encoding") != "" {
			t.Fatalf("headers %v", res.Header)
		}
		return bufio.NewReader(res.Body), res.Body
	}
	r, body := open("")
	if name, _, _ := readEvent(t, r); name != "hello" {
		t.Fatalf("first event %s", name)
	}
	if name, _, data := readEvent(t, r); name != "catalog" || !strings.Contains(data, `"ready"`) {
		t.Fatalf("first event %s %s", name, data)
	}
	// The connection drops before any numbered event: nothing may be lost.
	var held string
	for held == "" {
		line, err := r.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		held, _ = strings.CutPrefix(strings.TrimSpace(line), "id: ")
		if !strings.HasPrefix(line, "id: ") {
			held = ""
		}
	}
	body.Close()
	w.s.Events().ToScreen(d.ID, "notice", Notice{Say: "early"})
	r, body = open(held)
	for name := ""; name != "notice"; {
		var data string
		if name, _, data = readEvent(t, r); name == "notice" && !strings.Contains(data, "early") {
			t.Fatalf("replayed %s", data)
		}
	}
	w.s.Events().ToScreen(d.ID, "notice", Notice{Say: "hello\nthere"})
	name, id, data := readEvent(t, r)
	if name != "notice" || id == "" || !strings.Contains(data, `hello\nthere`) {
		t.Fatalf("%s %q %s", name, id, data)
	}
	// A phone drives this screen.
	phone, phoneScreen := w.screen(w.sam.ID)
	if rec := w.do("POST", "/api/screens/"+d.ID+"/command", phone, Command{Do: "pause", From: "spoofed"}); rec.Code != 204 {
		t.Fatalf("command: %d %s", rec.Code, rec.Body)
	}
	if name, id2, data := readEvent(t, r); name != "command" || id2 != "" || !strings.Contains(data, `"from":"`+phoneScreen.Name+`"`) {
		t.Fatalf("%s %q %s", name, id2, data)
	}
	body.Close()
	w.s.Events().ToScreen(d.ID, "notice", Notice{Say: "while away"})
	r, body = open(id)
	defer body.Close()
	for {
		name, _, data := readEvent(t, r)
		if name == "catalog" || name == "hello" {
			continue
		}
		if name != "notice" || !strings.Contains(data, "while away") {
			t.Fatalf("after reconnect: %s %s", name, data)
		}
		break
	}
}

func TestReminderTellsTheRightScreensOnce(t *testing.T) {
	w := newWorld(t, false)
	clock := time.Unix(1_800_000_000, 0)
	w.s.now = func() time.Time { return clock }
	set := func(key string, start time.Time) {
		t.Helper()
		if err := w.st.SetReminder(ctx, store.Reminder{Profile: w.sam.ID, Key: key, Channel: "c:us:toons", Title: "Game", Start: start.Unix(), Lead: 5}); err != nil {
			t.Fatal(err)
		}
	}
	set("soon", clock.Add(3*time.Minute))
	set("gone", clock.Add(-time.Hour))
	run := func() {
		t.Helper()
		if err := w.s.remind(ctx); err != nil {
			t.Fatal(err)
		}
	}
	run() // nobody listening: the live one waits
	sam, _, _, _, _ := w.s.hub.subscribe("tv", w.sam.ID, true, "")
	kid, _, _, _, _ := w.s.hub.subscribe("pad", w.mila.ID, false, "")
	run()
	select {
	case f := <-sam.queue:
		if f.name != "notice" || !strings.Contains(string(f.data), "Game starts in 3 min") || !strings.Contains(string(f.data), "c:us:toons") {
			t.Fatalf("%s %s", f.name, f.data)
		}
	default:
		t.Fatal("no reminder")
	}
	run()
	if got := queued(sam) + queued(kid); got != "" {
		t.Fatalf("extra reminders: %q", got)
	}
}
