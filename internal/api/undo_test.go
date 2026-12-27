package api

import "testing"

// "Reset channel watch time" writes the present into Prefs.watchedFrom and deletes nothing, so its Undo is
// writing back what was there before, also when that was nothing at all: then as 0, which an app has to send,
// because what a PUT leaves out stays as it is.
func TestAResetOfTheWatchTimeCanBeTakenBack(t *testing.T) {
	w := newWorld(t, false)
	tok, _ := w.screen(w.sam.ID)
	put := func(body string, is int64) {
		t.Helper()
		said := decode[Prefs](t, w.do("PUT", "/api/prefs", tok, body)).WatchedFrom
		if kept := decode[Prefs](t, w.do("GET", "/api/prefs", tok, nil)).WatchedFrom; said != is || kept != is {
			t.Errorf("%s: answered %d and kept %d, want %d", body, said, kept, is)
		}
	}
	// Never reset before.
	put(`{"watchedFrom":1700000000}`, 1700000000)
	put(`{"watchedFrom":0}`, 0)
	// Reset once before.
	put(`{"watchedFrom":1600000000}`, 1600000000)
	put(`{"watchedFrom":1700000000}`, 1700000000)
	put(`{"watchedFrom":1600000000}`, 1600000000)
}
