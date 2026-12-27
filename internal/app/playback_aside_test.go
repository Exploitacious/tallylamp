package app

import (
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/keep"
)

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
