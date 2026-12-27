package keep

import (
	"testing"
	"testing/synctest"
	"time"
)

// A recording's note is kept once, and each person reads its time the way their own clock shows it.
func TestANoteIsReadByEachPersonsClock(t *testing.T) {
	inDen(t, func(d *den) {
		d.k.o.Clock24 = func(profile string) bool { return profile == mila.Profile }
		start := time.Now()
		id := d.in("c:abc", time.Minute, 30*time.Minute)
		time.Sleep(12 * time.Minute)
		if err := d.k.StopRunning(d.t.Context()); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		stopped := start.Add(12 * time.Minute).UTC()
		for who, at := range map[string]string{sam.Profile: stopped.Format("3:04 PM"), mila.Profile: stopped.Format("15:04")} {
			viewer := sam
			if who == mila.Profile {
				viewer = mila
			}
			want := "Ends 19 minutes early. Stopped at " + at + "."
			got := ""
			for _, r := range d.k.List(viewer) {
				if r.ID == id {
					got = r.Note
				}
			}
			if got != want {
				t.Errorf("%s reads %q, want %q", viewer.Name, got, want)
			}
		}
	})
}

// Notes that were kept before times were kept as moments read as they were written.
func TestAnOldNoteStays(t *testing.T) {
	for _, note := range []string{"Stopped at 12:12.", "", "Skipped."} {
		if got := written(note, true, time.UTC); got != note {
			t.Errorf("%q became %q", note, got)
		}
	}
}
