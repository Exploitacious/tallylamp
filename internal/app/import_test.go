package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
)

// An import replaces what people decided. These hold that the running server goes by the file from that moment,
// without a restart, and that nothing of the household before is written over it.

func (s *screen) export() json.RawMessage {
	s.h.t.Helper()
	code, b, err := s.call(http.MethodGet, "/api/export", nil, nil)
	if err != nil || code != http.StatusOK {
		s.h.t.Fatalf("export: %d %s, %v", code, b, err)
	}
	return b
}

func (s *screen) titles() []string {
	s.h.t.Helper()
	var list []api.Recording
	s.do(http.MethodGet, "/api/recordings", nil, &list, http.StatusOK)
	out := []string{}
	for _, r := range list {
		out = append(out, r.Card.Title)
	}
	slices.Sort(out)
	return out
}

func (s *screen) seriesTitles() []string {
	s.h.t.Helper()
	var list []api.Series
	s.do(http.MethodGet, "/api/series", nil, &list, http.StatusOK)
	out := []string{}
	for _, x := range list {
		out = append(out, x.Title)
	}
	slices.Sort(out)
	return out
}

func (s *screen) record(title, channel string, in int64, more ...string) api.Recording {
	s.h.t.Helper()
	now := time.Now().Unix()
	// Only what is said here: what is left out is what the house does, and that is what is under test.
	body := map[string]any{"channel": channel, "title": title, "start": now + in, "stop": now + in + 900}
	var r api.Recording
	s.do(http.MethodPost, "/api/recordings", body, &r, http.StatusOK)
	return r
}

func (h *house) padStop(s *screen, minutes int) {
	h.t.Helper()
	var set api.House
	s.do(http.MethodGet, "/api/house", nil, &set, http.StatusOK)
	set.PadStop = minutes
	s.do(http.MethodPut, "/api/house", set, nil, http.StatusOK)
}

func TestAnImportReachesTheRecorder(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	sam := h.signIn("Desk", h.sam)
	ch := h.cat.plain(t, 2, nil)
	series := func(title string) api.Series {
		var out api.Series
		sam.do(http.MethodPost, "/api/series", map[string]any{"channel": ch[1].Key, "title": title}, &out, http.StatusOK)
		return out
	}

	first := sam.record("Kept Appointment", ch[0].Key, 7200)
	quiz := series("Quiz Night")
	h.padStop(sam, 9)
	file := sam.export()

	// The house goes on: the file is older than it.
	h.padStop(sam, 2)
	sam.do(http.MethodDelete, fmt.Sprintf("/api/recordings/%d", first.ID), struct{}{}, nil, http.StatusNoContent)
	sam.record("Later Addition", ch[0].Key, 20_000)
	sam.do(http.MethodDelete, fmt.Sprintf("/api/series/%d", quiz.ID), struct{}{}, nil, http.StatusNoContent)
	series("Later Show")

	sam.do(http.MethodPost, "/api/import", file, nil, http.StatusNoContent)
	after := h.signIn("Desk2", h.sam) // everybody is new
	if got := after.titles(); !slices.Equal(got, []string{"Kept Appointment"}) {
		t.Errorf("recordings after the import: %q", got)
	}
	if got := after.seriesTitles(); !slices.Equal(got, []string{"Quiz Night"}) {
		t.Errorf("series after the import: %q", got)
	}
	// The house's settings are the file's: a new recording runs over as long as the file says.
	if r := after.record("New One", ch[0].Key, 40_000); r.PadStop != 9 {
		t.Errorf("a new recording runs %d minutes over, the file says 9", r.PadStop)
	}
	// Nothing of the household before is written back.
	rows, err := h.st.Recordings(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var stored []string
	for _, r := range rows {
		stored = append(stored, r.Title)
	}
	slices.Sort(stored)
	if !slices.Equal(stored, []string{"Kept Appointment", "New One"}) {
		t.Errorf("stored: %q", stored)
	}
	h.noTwo()
}

func TestAnImportIsRefusedWhileSomethingIsRecorded(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	sam := h.signIn("Desk", h.sam)
	ch := h.cat.plain(t, 1, nil)[0]
	file := sam.export()

	var r api.Recording
	sam.do(http.MethodPost, "/api/recordings", map[string]any{"channel": ch.Key, "title": "Evening Quiz"}, &r, http.StatusOK)
	h.until(20*time.Second, "the recording to run", func() bool {
		_, on := h.p.keep.Running()
		return on
	})
	code, body, err := sam.call(http.MethodPost, "/api/import", file, nil)
	if err != nil || code != http.StatusConflict || !strings.Contains(string(body), `"recording"`) || !strings.Contains(string(body), "Evening Quiz is being recorded") {
		t.Fatalf("an import while something is recorded: %d %s %v", code, body, err)
	}
	// Nothing has changed: it records on, and the list is the house's.
	if got := sam.titles(); !slices.Equal(got, []string{"Evening Quiz"}) {
		t.Errorf("recordings: %q", got)
	}
	if _, on := h.p.keep.Running(); !on {
		t.Error("the recording stopped")
	}
	sam.do(http.MethodPost, fmt.Sprintf("/api/recordings/%d/stop", r.ID), struct{}{}, nil, http.StatusOK)
	sam.do(http.MethodPost, "/api/import", file, nil, http.StatusNoContent)
	if got := h.signIn("Desk2", h.sam).titles(); len(got) != 0 {
		t.Errorf("recordings after the import: %q", got)
	}
	h.noTwo()
}

// What plays is somebody's of the household before: it ends, and writes nothing over the file.
func TestWhatPlaysIsNotWrittenOverAnImport(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	sam := h.signIn("Desk", h.sam)
	film := h.cat.films(t, 1, "mp4")[0]
	devices, err := h.st.Devices(t.Context())
	if err != nil || len(devices) != 1 {
		t.Fatalf("screens: %v %v", devices, err)
	}
	desk := devices[0].ID
	at := func() float64 {
		t.Helper()
		p, err := h.st.Progress(context.Background(), h.sam.ID, film.Key)
		if err != nil {
			t.Fatal(err)
		}
		return p.Pos
	}
	watch := func(pos float64) {
		t.Helper()
		p := sam.play(film.Key)
		sam.toFirst(p)
		sam.beat(p.Session.ID, api.Beat{Pos: pos, State: "playing", Played: 6, Act: "seek"})
	}

	watch(30)
	file := sam.export()
	watch(70)
	if got := at(); got != 70 {
		t.Fatalf("the place is %v", got)
	}

	// A file that is refused changes nothing, also for what plays.
	sam.do(http.MethodPost, "/api/import", json.RawMessage(`{"format":1,"tables":{}}`), nil, http.StatusUnprocessableEntity)
	if !h.p.play.Watching() {
		t.Fatal("a refused file ended what played")
	}

	sam.do(http.MethodPost, "/api/import", file, nil, http.StatusNoContent)
	if h.p.play.Watching() {
		t.Error("what played before the import still runs")
	}
	h.p.play.StopScreen(desk) // as its end would save its place, when nobody has heard of it for a while
	if got := at(); got != 30 {
		t.Errorf("the place is %v, the file says 30", got)
	}
	h.until(15*time.Second, "the provider to be let go", func() bool { return len(h.panel.Active()) == 0 })
	h.noTwo()
}

// A number of a recording is only good within one house. What is on the disk under a number that the file gives to
// something else is not played as that, and is not lost: a file that has it brings it back.
func TestFootageStaysWithItsRecording(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	sam := h.signIn("Desk", h.sam)
	ch := h.cat.plain(t, 2, nil)

	p := sam.play(ch[0].Key)
	sam.toFirst(p)
	var r api.Recording
	sam.do(http.MethodPost, "/api/recordings", map[string]any{"channel": ch[0].Key, "title": "House Footage"}, &r, http.StatusOK)
	h.until(20*time.Second, "something to be recorded", func() bool {
		one, err := h.p.keep.Recording(context.Background(), r.ID)
		return err == nil && one.Since != 0
	})
	sam.do(http.MethodPost, fmt.Sprintf("/api/recordings/%d/stop", r.ID), struct{}{}, &r, http.StatusOK)
	sam.stop(p.Session.ID)
	if r.State != "done" && r.State != "partial" {
		t.Fatalf("it is %+v", r)
	}
	file := sam.export()

	// Another house's file: the same number, another recording.
	var other map[string]any
	if err := json.Unmarshal(file, &other); err != nil {
		t.Fatal(err)
	}
	row := other["tables"].(map[string]any)["recordings"].([]any)[0].(map[string]any)
	row["channel"], row["title"], row["created"] = ch[1].Key, "Another House", 1000
	sam.do(http.MethodPost, "/api/import", other, nil, http.StatusNoContent)
	two := h.signIn("Desk2", h.sam)
	if got := two.titles(); !slices.Equal(got, []string{"Another House"}) {
		t.Fatalf("recordings: %q", got)
	}
	if _, err := h.p.reel.Kept(context.Background(), r.ID); err == nil {
		t.Error("the footage of this house plays under a recording of another one")
	}
	if kept, err := filepath.Glob(filepath.Join(h.dir, "media", "keep", "aside", "*", "*")); err != nil || len(kept) == 0 {
		t.Errorf("the footage is gone: %v %v", kept, err)
	}

	two.do(http.MethodPost, "/api/import", file, nil, http.StatusNoContent)
	three := h.signIn("Desk3", h.sam)
	if got := three.titles(); !slices.Equal(got, []string{"House Footage"}) {
		t.Fatalf("recordings: %q", got)
	}
	kept, err := h.p.reel.Kept(context.Background(), r.ID)
	if err != nil || len(kept.Stretches) == 0 {
		t.Fatalf("the footage did not come back: %+v %v", kept, err)
	}
	back := three.play(fmt.Sprintf("r:%d", r.ID))
	three.toFirst(back)
	three.stop(back.Session.ID)
	if _, err := os.Stat(filepath.Join(h.dir, "media", "keep", fmt.Sprintf("%d.json", r.ID))); err != nil {
		t.Error(err)
	}
	h.noTwo()
}
