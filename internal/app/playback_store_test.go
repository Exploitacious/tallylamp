package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/keep"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// Whether a recording was asked for as a program is there again after a restart: without it, one that began late would
// count as a stretch of that program.
func TestARecordingKeepsThatItIsAPrograms(t *testing.T) {
	st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "lamp.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := st.Close(); err != nil {
			t.Error(err)
		}
	}()
	adapter := recordings{st}
	eight := time.Unix(2_000_000_000, 0)
	for i, of := range []bool{true, false} {
		if _, err := adapter.SaveRecording(t.Context(), keep.Rec{Channel: "c:us:news", Title: "News", State: keep.Scheduled, Start: eight.Add(time.Duration(i) * time.Hour), Stop: eight.Add(2 * time.Hour), OfProgram: of}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := adapter.Recordings(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || !got[0].OfProgram || got[1].OfProgram {
		t.Errorf("%+v", got)
	}
}
