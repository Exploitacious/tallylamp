package catalog

import (
	"strconv"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// A film whose file names no language is one to listen to once its header was read, and what was
// heard is kept beside the header, over a restart.
func TestWhatNeedsListeningTo(t *testing.T) {
	w := newWorld(t)
	w.e.Movie("VOD | EN - DRAMA", "EN - Parasite - 2019", 2019, 8, w.at)
	id := len(w.e.Films_)
	w.all()
	src := model.SourceID("movie:" + strconv.Itoa(id))
	never := func(model.SourceID) bool { return false }
	next := func(f func(func(model.SourceID) bool) (Doubt, bool), want bool) Doubt {
		t.Helper()
		d, ok := f(never)
		if ok != want || ok && (d.Row != src || d.Made != "ko" || d.Fame <= 0 || d.Show) {
			t.Fatalf("got %+v %v, want %v", d, ok, want)
		}
		return d
	}
	next(w.c.Doubtful, true)
	next(w.c.Nameless, false)

	w.c.Hear(ctx, src, model.Ear{Heard: "ko"}) // nothing to hang it on yet
	if f := w.c.Facts(src); f != nil {
		t.Fatalf("heard before it was read: %+v", f)
	}
	w.c.Learn(ctx, src, model.Facts{From: model.FromFile, Video: "h264", Audio: []model.Sound{{Codec: "aac"}}, Bytes: 100})
	next(w.c.Doubtful, false)
	next(w.c.Nameless, true)
	if _, ok := w.c.Nameless(func(row model.SourceID) bool { return row == src }); ok {
		t.Error("one that is left alone was chosen")
	}
	w.c.Hear(ctx, src, model.Ear{Bytes: 100}) // nothing could be made out: it may be tried again
	next(w.c.Nameless, true)
	w.c.Hear(ctx, src, model.Ear{Shown: "fr", Bytes: 100}) // of no use to who reads no French
	next(w.c.Nameless, true)
	w.c.Hear(ctx, src, model.Ear{Heard: "ko", Sure: true, Bytes: 100})
	next(w.c.Nameless, false)

	w.open()
	if f := w.c.Facts(src); f == nil || f.Ear == nil || f.Ear.Heard != "ko" || !f.Ear.Sure {
		t.Errorf("after a restart: %+v", f)
	}
}
