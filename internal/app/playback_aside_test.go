package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/keep"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// footage records a moment of a channel.
func (h *house) footage(s *screen, channel, title string) api.Recording {
	h.t.Helper()
	p := s.play(channel)
	s.toFirst(p)
	var r api.Recording
	s.do(http.MethodPost, "/api/recordings", map[string]any{"channel": channel, "title": title}, &r, http.StatusOK)
	h.until(20*time.Second, "something to be recorded", func() bool {
		one, err := h.p.keep.Recording(context.Background(), r.ID)
		return err == nil && one.Since != 0
	})
	s.do(http.MethodPost, fmt.Sprintf("/api/recordings/%d/stop", r.ID), struct{}{}, &r, http.StatusOK)
	s.stop(p.Session.ID)
	if r.State != "done" && r.State != "partial" {
		h.t.Fatalf("it is %+v", r)
	}
	return r
}

// onDisk is what matches a pattern under media/keep.
func (h *house) onDisk(pattern ...string) []string {
	h.t.Helper()
	got, err := filepath.Glob(filepath.Join(append([]string{h.dir, "media", "keep"}, pattern...)...))
	if err != nil {
		h.t.Fatal(err)
	}
	return got
}

// What no list has is put aside as well, at a start and at an import. The recorder of a database made anew gives its
// numbers out again, and what was left under one would be taken for the new recording, which would not be held itself.
func TestFootageThatNothingListsIsPutAside(t *testing.T) {
	t.Parallel()
	old := newHouse(t)
	sam := old.signIn("Desk", old.sam)
	before := old.footage(sam, old.cat.plain(t, 2, nil)[0].Key, "Before The Database Was Lost")
	old.down()
	db, err := filepath.Glob(filepath.Join(old.dir, "tallylamp.db*"))
	if err != nil || len(db) == 0 {
		t.Fatalf("no database: %v", err)
	}
	for _, f := range db {
		if err := os.Remove(f); err != nil {
			t.Fatal(err)
		}
	}

	h := newHouse(t, func(s *setting) { s.dir = old.dir }) // the disk with the recordings came along
	id := fmt.Sprint(before.ID)
	if h.onDisk("aside", id+".*", "*") == nil || h.onDisk(id+".json") != nil {
		t.Fatalf("after the start: %q", h.onDisk("*"))
	}
	sam = h.signIn("Desk", h.sam)
	empty := sam.export()
	ch := h.cat.plain(t, 2, nil)[1].Key
	fresh := h.footage(sam, ch, "Brand New")
	if fresh.ID != before.ID {
		t.Fatalf("it is number %d and the old one was %d: this says nothing", fresh.ID, before.ID)
	}
	h.p.reel.kept.mu.Lock()
	got := h.p.reel.kept.pins[fresh.ID].Channel
	h.p.reel.kept.mu.Unlock()
	if got != ch {
		t.Errorf("what is under the new recording's number is of %q, not of %q", got, ch)
	}

	full := sam.export()
	sam.do(http.MethodPost, "/api/import", empty, nil, http.StatusNoContent)
	if h.onDisk(id+".json") != nil || len(h.onDisk("aside", id+".*.json")) != 2 {
		t.Errorf("after a file without it: %q, aside %q", h.onDisk("*"), h.onDisk("aside", "*"))
	}
	two := h.signIn("Desk2", h.sam)
	two.do(http.MethodPost, "/api/import", full, nil, http.StatusNoContent)
	if _, err := h.p.reel.Kept(context.Background(), fresh.ID); err != nil {
		t.Errorf("the file that has it did not bring it back: %v", err)
	}
}

// One folder that can't be moved stops neither a file nor the next start, and what is in it is not taken for the
// recording that has the number now.
func TestOneFolderThatCannotBeMoved(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	sam := h.signIn("Desk", h.sam)
	ch := h.cat.plain(t, 2, nil)
	r := h.footage(sam, ch[0].Key, "House Footage")
	sam.record("Tonight", ch[0].Key, 7200)

	// Another house's file gives the number to something else, and where the footage is to go something is in the way.
	var other map[string]any
	if err := json.Unmarshal(sam.export(), &other); err != nil {
		t.Fatal(err)
	}
	for _, x := range other["tables"].(map[string]any)["recordings"].([]any) {
		if row := x.(map[string]any); row["title"] == "House Footage" {
			row["channel"], row["title"], row["created"] = ch[1].Key, "Another House", 1000
		}
	}
	h.p.reel.kept.mu.Lock()
	p := h.p.reel.kept.pins[r.ID]
	blocked := h.p.reel.kept.asideFolder(fmt.Sprintf("%d.%d.%d", r.ID, p.From.Unix(), p.To.Unix()))
	h.p.reel.kept.mu.Unlock()
	if err := os.MkdirAll(filepath.Join(blocked, "in-the-way"), 0o700); err != nil {
		t.Fatal(err)
	}

	sam.do(http.MethodPost, "/api/import", other, nil, http.StatusNoContent)
	check := func() {
		t.Helper()
		if got := h.signIn("Desk2", h.sam).titles(); !slices.Equal(got, []string{"Another House", "Tonight"}) {
			t.Errorf("the recorder goes by %q", got)
		}
		if _, err := h.p.reel.Kept(context.Background(), r.ID); !errors.Is(err, keep.ErrNotFound) {
			t.Errorf("the footage is served as the other recording: %v", err)
		}
		if err := h.p.reel.Unpin(context.Background(), r.ID); !errors.Is(err, keep.ErrNotFound) {
			t.Errorf("deleting the other recording reaches it: %v", err)
		}
		if err := h.p.reel.Pin(context.Background(), r.ID, ch[1].Key, time.Now(), time.Now().Add(time.Hour)); err == nil {
			t.Error("the number was held again over the footage that is there")
		}
		if h.onDisk(fmt.Sprint(r.ID), "*") == nil {
			t.Fatal("the footage is gone")
		}
	}
	check()

	h.down()
	h.keepSource = true
	h.start(store.Source{URL: h.where, Username: sourceUser, Password: sourcePass, AdminKey: adminKey, TVUsername: "tv", TVPassword: "tv"}, h.dial)
	check()

	// With the way free again it goes aside, and the number can be held.
	if err := os.RemoveAll(blocked); err != nil {
		t.Fatal(err)
	}
	if err := h.p.reel.Pin(context.Background(), r.ID, ch[1].Key, time.Now(), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if h.onDisk("aside", fmt.Sprintf("%d.*", r.ID), "*") == nil {
		t.Errorf("the footage was not put aside: %q", h.onDisk("aside", "*"))
	}
}

// What is on the disk under a number is played only as the recording it is of.
func TestWhichRecordingTheFootageIs(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	eight := time.Date(2026, 12, 19, 20, 0, 0, 0, time.UTC)
	held := func(change ...func(*pinned)) *pinned {
		p := &pinned{Channel: "c:us:news", From: eight.Add(-time.Minute), To: eight.Add(65 * time.Minute), Done: true, Made: 500}
		for _, c := range change {
			c(p)
		}
		return p
	}
	row := func(change ...func(*keep.Rec)) keep.Rec {
		r := keep.Rec{Channel: "c:us:news", Start: eight, Stop: eight.Add(time.Hour), PadStart: time.Minute, PadStop: 5 * time.Minute,
			State: keep.Done, Created: time.Unix(900, 0)}
		for _, c := range change {
			c(&r)
		}
		return r
	}
	renamed := func(a, b string) bool { return a == b || a == "c:us:news" && b == "c:us:news-now" }
	for name, c := range map[string]struct {
		r    keep.Rec
		p    *pinned
		want bool
	}{
		"the same row, whatever its channel is called now": {row(func(r *keep.Rec) { r.Channel, r.Created = "c:us:other", time.Unix(500, 0) }), held(), true},
		"another file's row of that hour":                  {row(), held(), true},
		"on a channel that was renamed":                    {row(), held(func(p *pinned) { p.Channel = "c:us:news" }), true},
		"stopped early":                                    {row(), held(func(p *pinned) { p.To = eight.Add(10 * time.Minute) }), true},
		"another channel":                                  {row(func(r *keep.Rec) { r.Channel = "c:us:toons" }), held(), false},
		"the program after it":                             {row(func(r *keep.Rec) { r.Start, r.Stop = eight.Add(time.Hour), eight.Add(2*time.Hour) }), held(), false},
		"one of which something is still to come": {row(func(r *keep.Rec) { r.State, r.Stop, r.Created = keep.Scheduled, now.Add(time.Hour), time.Unix(500, 0) }),
			held(), false},
		"one that is still coming in": {row(func(r *keep.Rec) { r.State, r.Stop, r.Created = keep.Waiting, now.Add(time.Hour), time.Unix(500, 0) }),
			held(func(p *pinned) { p.Done = false }), true},
	} {
		if got := belongs(c.r, c.p, renamed, now); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// A database that was lost and made anew can give the same program the same number again. Neither recording is in the
// other's way, and each comes back with the list that has its row.
func TestTwoOfOneNumberAndTime(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	eight := time.Date(2026, 12, 19, 20, 0, 0, 0, time.UTC)
	write := func(name string, made int64) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(dir, name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name, "of"), fmt.Append(nil, made), 0o600); err != nil {
			t.Fatal(err)
		}
		note, err := json.Marshal(pinned{Channel: "c:us:news", From: eight, To: eight.Add(time.Hour), Done: true, Made: made})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name+".json"), note, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join("aside", fmt.Sprintf("1.%d.%d", eight.Unix(), eight.Add(time.Hour).Unix())), 500)
	write("1", 700)
	same := func(a, b string) bool { return a == b }
	reads := func() *reel {
		t.Helper()
		d, err := newDrawer(dir)
		if err != nil {
			t.Fatal(err)
		}
		return &reel{kept: d, log: slog.New(slog.DiscardHandler)}
	}
	reads().Belong(t.Context(), nil, same)
	if left, err := filepath.Glob(filepath.Join(dir, "1*")); err != nil || len(left) != 0 {
		t.Fatalf("still under its number: %q, %v", left, err)
	}
	for _, made := range []int64{500, 700, 500} {
		r := reads()
		if len(r.kept.aside) != 2 {
			t.Fatalf("aside are %d", len(r.kept.aside))
		}
		r.Belong(t.Context(), []keep.Rec{{ID: 1, Channel: "c:us:news", Start: eight, Stop: eight.Add(time.Hour), State: keep.Done, Created: time.Unix(made, 0)}}, same)
		if got, err := os.ReadFile(filepath.Join(dir, "1", "of")); err != nil || string(got) != fmt.Sprint(made) {
			t.Errorf("the list with the row of %d brought back that of %q: %v", made, got, err)
		}
		r.Belong(t.Context(), nil, same)
	}
}

// What one house has seen of an address is not forgotten for a file, and what only the file knows is taken in.
func TestAnImportedAddress(t *testing.T) {
	h := newKidsHouse(t)
	ctx := t.Context()
	mine, err := newTyped(ctx, h.st, h.app.cfg.Log)
	if err != nil {
		t.Fatal(err)
	}
	mine.found("seen-here", false)
	if err := h.st.SetSetting(ctx, typedSetting, map[string]bool{"seen-here": true, "only-the-file": true}); err != nil {
		t.Fatal(err)
	}
	if err := mine.imported(ctx); err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	if _, err := h.st.Setting(ctx, typedSetting, &got); err != nil {
		t.Fatal(err)
	}
	if in, ok := got["seen-here"]; !ok || in {
		t.Errorf("what was seen here: %v", got)
	}
	if !got["only-the-file"] {
		t.Errorf("what the file knows: %v", got)
	}
}
