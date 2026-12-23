package catalog

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
)

const lantern, harbor = "m:the-lantern-of-oslo-100-2020", "s:harbor-lights-2020"

func isLantern(name string) bool { return strings.Contains(name, "Oslo 100 ") }

// uhdOf is the copy of the film that is labelled 4K, as it is listed now.
func (w *world) uhdOf(key string) model.SourceID {
	w.t.Helper()
	t, _ := w.c.Current().Title(key)
	if t != nil {
		for _, x := range t.Copies {
			if slices.Contains(x.Tags, "4K") {
				return x.Source
			}
		}
	}
	w.t.Fatalf("%s has no 4K copy: %+v", key, t)
	return ""
}

// keeps saves everything that is kept about one copy, and says where it is.
func (w *world) keeps(src model.SourceID) {
	w.t.Helper()
	w.c.Learn(ctx, src, model.Facts{From: model.FromFile, Video: "hevc", Width: 3840, Height: 2160})
	for _, err := range []error{
		w.st.SavePicked(ctx, "sam", lantern, src),
		w.st.SaveQuality(ctx, src, model.Quality{Height: 2160}),
		w.st.SetRegroup(ctx, store.Regroup{Source: src, Verb: "join", Key: lantern}),
		w.st.AddFavorite(ctx, "sam", lantern, store.Snap{Title: "The Lantern", Sources: []model.SourceID{src}}),
	} {
		if err != nil {
			w.t.Fatal(err)
		}
	}
}

func (w *world) keptBy(src model.SourceID) (out []string) {
	w.t.Helper()
	if f := w.c.Facts(src); f != nil && f.Height == 2160 {
		out = append(out, "facts")
	}
	if all, err := w.st.Facts(ctx); err == nil && all[src] != nil {
		out = append(out, "saved facts")
	}
	if p, err := w.st.Picked(ctx, "sam", lantern); err == nil && p == src {
		out = append(out, "choice")
	}
	if q, err := w.st.Qualities(ctx); err == nil && q[src].Height == 2160 {
		out = append(out, "quality")
	}
	if r, err := w.st.Regroups(ctx); err == nil && slices.ContainsFunc(r, func(r store.Regroup) bool { return r.Source == src }) {
		out = append(out, "correction")
	}
	if f, err := w.st.Favorites(ctx, "sam"); err == nil && len(f) == 1 && f[0].Key == lantern && slices.Contains(f[0].Snap.Sources, src) {
		out = append(out, "favorite")
	}
	return out
}

// What was started, chosen and found out goes by the number of a row in places, and the
// engine changes it.
func TestWhatIsKeptFollowsARowToItsNewNumber(t *testing.T) {
	all := []string{"facts", "saved facts", "choice", "quality", "correction", "favorite"}
	t.Run("from one reading to the next", func(t *testing.T) {
		w := newWorld(t)
		w.all()
		var told map[model.SourceID]model.SourceID
		w.c.cfg.Moved = func(m map[model.SourceID]model.SourceID) { told = m }
		old := w.uhdOf(lantern)
		w.keeps(old)
		w.e.Renumber(9000, isLantern)
		w.read(titleList)
		now := w.uhdOf(lantern)
		if now == old {
			t.Fatal("the engine did not change the number")
		}
		if got := w.keptBy(now); !slices.Equal(got, all) {
			t.Errorf("by the new number: %v", got)
		}
		if got := w.keptBy(old); got != nil {
			t.Errorf("still by the old one: %v", got)
		}
		if told[old] != now || w.c.Now(old) != now || w.c.Kept(old) != now {
			t.Errorf("told %v, now %s", told, w.c.Now(old))
		}
	})
	t.Run("also when it was in no list for a while, over a restart", func(t *testing.T) {
		w := newWorld(t)
		w.all()
		old := w.uhdOf(lantern)
		w.keeps(old)
		rows := w.e.Films_
		w.e.Edit(func() { // it was joined with another copy
			w.e.Films_ = slices.DeleteFunc(slices.Clone(rows), func(r model.RawFilm) bool {
				return strings.Contains(r.Name, "Oslo 100 ") && strings.Contains(r.Name, "4K")
			})
		})
		w.read(titleList)
		w.open()
		w.c.Connect(w.e)
		w.e.Edit(func() { w.e.Films_ = rows })
		w.e.Renumber(9000, func(name string) bool { return isLantern(name) && strings.Contains(name, "4K") })
		w.at = w.at.Add(12 * time.Hour)
		w.read(titleList)
		if got := w.keptBy(w.uhdOf(lantern)); !slices.Equal(got, all) {
			t.Errorf("by the new number: %v", got)
		}
	})
	t.Run("two rows of one name are left alone", func(t *testing.T) {
		w := newWorld(t)
		w.e.Movie("VOD | EN - MOVIES 4K", "EN - The Lantern of Oslo 100 - 2020 [4K] [MULTI-SUB]", 2020, 7, w.at)
		w.all()
		old := w.uhdOf(lantern)
		w.keeps(old)
		w.e.Renumber(9000, isLantern)
		w.read(titleList)
		if w.c.Now(old) != old || len(w.keptBy(old)) == 0 {
			t.Errorf("%s was taken for %s", old, w.c.Now(old))
		}
	})
	t.Run("but not when they are of two years", func(t *testing.T) {
		w := newWorld(t)
		w.e.Movie("VOD | EN - MOVIES 4K", "EN - The Lantern of Oslo 100 - 2020 [4K] [MULTI-SUB]", 1961, 7, w.at)
		w.all()
		old := w.uhdOf(lantern)
		w.keeps(old)
		w.e.Renumber(9000, isLantern)
		w.read(titleList)
		if now := w.uhdOf(lantern); now == old || !slices.Equal(w.keptBy(now), all) {
			t.Errorf("by the new number: %v", w.keptBy(now))
		}
	})
	t.Run("the rows of a show, and its episodes when they are asked for", func(t *testing.T) {
		w := newWorld(t)
		w.all()
		before, err := w.c.Episodes(ctx, harbor)
		if err != nil || len(before) != 5 {
			t.Fatalf("%v, %v", before, err)
		}
		ep := before[3].Copies[0]
		if err := w.st.SavePicked(ctx, "sam", harbor, ep.Of); err != nil {
			t.Fatal(err)
		}
		w.c.Learn(ctx, ep.Source, model.Facts{From: model.FromFile, Video: "h264", Height: 1080})
		w.e.Renumber(700, func(name string) bool { return strings.Contains(name, "Harbor Lights") })
		w.read(titleList)
		eps, err := w.c.Episodes(ctx, harbor)
		if err != nil || eps[3].Copies[0].Of != "series:700" {
			t.Fatalf("the episodes came with %s, %v", eps[3].Copies[0].Of, err)
		}
		if p, _ := w.st.Picked(ctx, "sam", harbor); p != "series:700" {
			t.Errorf("the chosen row is %s", p)
		}
		now, ok := w.c.Again(ctx, ep.Source, ep.Source)
		if !ok || now == ep.Source || w.c.Facts(now) == nil {
			t.Errorf("the episode is %s now, %v, %+v", now, ok, w.c.Facts(now))
		}
		if key, _ := w.c.EpisodeKey(now); key != before[3].Key {
			t.Errorf("which is %s", key)
		}
	})
	t.Run("a show whose row is gone before the lists were read", func(t *testing.T) {
		w := newWorld(t)
		w.all()
		before, err := w.c.Episodes(ctx, harbor)
		if err != nil {
			t.Fatal(err)
		}
		w.e.Renumber(700, func(name string) bool { return strings.Contains(name, "Harbor Lights") })
		src := before[0].Copies[0].Source
		if now, ok := w.c.Again(ctx, src, src); !ok || now == src {
			t.Errorf("the episode is %s now, %v", now, ok)
		}
	})
}

// The engine says that a row is gone. It is found at once where the engine can be asked, and the
// lists are read again, once, and not while anybody watches.
func TestAGoneRowHasTheListsReadAgain(t *testing.T) {
	w := newWorld(t)
	w.all()
	calm := false
	w.c.cfg.Calm = func() bool { return calm }
	old := w.uhdOf(lantern)
	w.keeps(old)

	// It has the row: there is only no file behind it.
	if now, ok := w.c.Again(ctx, old, old); ok {
		t.Errorf("found under %s", now)
	}
	if due, wait := w.c.again(); due || wait != 0 {
		t.Errorf("the lists are right, and yet they are read again: %v, %v", due, wait)
	}

	w.e.Renumber(9000, isLantern)
	now, ok := w.c.Again(ctx, old, old)
	if !ok || now == old {
		t.Fatalf("not found again: %s, %v", now, ok)
	}
	if got := w.keptBy(old); len(got) != 6 {
		t.Errorf("what is kept has to stay with the lists that are here: %v", got)
	}
	w.at = w.at.Add(time.Minute)
	if due, wait := w.c.again(); due || wait != againLook {
		t.Errorf("read again while somebody watches: %v, %v", due, wait)
	}
	calm = true
	if due, _ := w.c.again(); !due || !w.c.reads[titleList].due.IsZero() {
		t.Error("nobody watches, and they are not read")
	}
	w.read(titleList)
	if got := w.keptBy(now); len(got) != 6 {
		t.Errorf("after the reading: %v", got)
	}

	// The next one has to wait, and one that is still gone is no reason.
	w.e.Edit(func() { w.e.Blind = true })
	w.e.Renumber(9500, isLantern)
	if _, ok := w.c.Again(ctx, now, now); ok {
		t.Error("an engine that cannot be asked was asked")
	}
	if due, wait := w.c.again(); due || wait != againRest {
		t.Errorf("a minute after the last: %v, %v", due, wait)
	}
	w.at = w.at.Add(againRest)
	if due, _ := w.c.again(); !due {
		t.Error("not read after half an hour")
	}
	if _, ok := w.c.Again(ctx, now, now); ok {
		t.Error("found")
	}
	w.at = w.at.Add(againRest)
	if due, wait := w.c.again(); due || wait != 0 {
		t.Errorf("the same row again: %v, %v", due, wait)
	}
}

func TestNumbersAreFollowedThroughSeveralChanges(t *testing.T) {
	var n numbers
	n.add(map[model.SourceID]model.SourceID{"movie:1": "movie:2"})
	n.add(map[model.SourceID]model.SourceID{"movie:2": "movie:3"})
	want := map[model.SourceID]model.SourceID{"movie:1": "movie:3", "movie:2": "movie:3"}
	if !maps.Equal(n.now, want) {
		t.Errorf("%v", n.now)
	}
	n.add(map[model.SourceID]model.SourceID{"movie:3": "movie:1"}) // and back
	want = map[model.SourceID]model.SourceID{"movie:2": "movie:1", "movie:3": "movie:1"}
	if !maps.Equal(n.now, want) {
		t.Errorf("and back: %v", n.now)
	}
}

// Two shows of one listed name, as 215 names in a real list are: only their years differ. The
// engine loses the older one, and neither its page nor its episodes become the other show.
func TestAShowIsNotTakenForItsNamesake(t *testing.T) {
	const listed, older, newer = "EN - Salt and Tin", "s:salt-and-tin-2014", "s:salt-and-tin-2025"
	begin := func(t *testing.T) (w *world, lost, other model.SourceID, eps []model.Episode) {
		w = newWorld(t)
		for _, year := range []string{"2014", "2025"} {
			w.e.Show("SERIES | ENGLISH", listed, "Drama", 2)
			w.e.Series_[len(w.e.Series_)-1].ReleaseDate = year
		}
		w.all()
		rows := func(key string) model.SourceID {
			show, ok := w.c.Current().Title(key)
			if !ok || len(show.Copies) != 1 {
				t.Fatalf("%s: %+v", key, show)
			}
			return show.Copies[0].Source
		}
		eps, err := w.c.Episodes(ctx, older)
		if err != nil || len(eps) != 2 {
			t.Fatalf("%d episodes, %v", len(eps), err)
		}
		w.c.cfg.Moved = func(m map[model.SourceID]model.SourceID) { t.Errorf("moved: %v", m) }
		return w, rows(older), rows(newer), eps
	}
	drop := func(w *world, src model.SourceID) {
		id := -rowID(src)
		w.e.Edit(func() {
			w.e.Series_ = slices.DeleteFunc(slices.Clone(w.e.Series_), func(r model.RawSeries) bool { return r.ID == id })
			delete(w.e.Info, id)
		})
	}
	same := func(w *world, eps []model.Episode) {
		t.Helper()
		if now, err := w.c.Episodes(ctx, older); err != nil || len(now) != len(eps) || now[0].Copies[0].Source != eps[0].Copies[0].Source {
			t.Errorf("the page of the older one lists %+v, %v", now, err)
		}
	}
	t.Run("the other one is in our lists", func(t *testing.T) {
		w, lost, _, eps := begin(t)
		drop(w, lost)
		if now, ok := w.c.Again(ctx, lost, lost); ok {
			t.Errorf("the row was found under %s", now)
		}
		src := eps[0].Copies[0].Source
		if now, ok := w.c.Again(ctx, src, src); ok {
			t.Errorf("the episode was found under %s", now)
		}
		same(w, eps)
	})
	t.Run("it is new to us", func(t *testing.T) {
		w, lost, other, eps := begin(t)
		drop(w, lost)
		w.e.Renumber(900, func(name string) bool { return name == listed }) // which is the other one alone now
		if now, ok := w.c.Again(ctx, lost, lost); ok {
			t.Errorf("the row was found under %s", now)
		}
		same(w, eps)
		w.c.cfg.Moved = nil
		w.read(titleList)
		if w.c.Now(lost) != lost || w.c.Now(other) != "series:900" {
			t.Errorf("after the reading they are %s and %s", w.c.Now(lost), w.c.Now(other))
		}
	})
	t.Run("both have other numbers: the year says which is which", func(t *testing.T) {
		w, lost, _, eps := begin(t)
		w.c.cfg.Moved = nil
		w.e.Renumber(900, func(name string) bool { return name == listed })
		if now, ok := w.c.Again(ctx, lost, lost); !ok || now != "series:900" {
			t.Errorf("the row is %s, %v", now, ok)
		}
		src := eps[0].Copies[0].Source
		if now, ok := w.c.Again(ctx, src, src); !ok || now != "episode:9000000" {
			t.Errorf("the episode is %s, %v", now, ok)
		}
	})
	t.Run("one of the same year that is in our lists is itself", func(t *testing.T) {
		w := newWorld(t)
		w.e.Movie("VOD | EN - DRAMA", "EN - The Paper Ferry - 2022", 2022, 7, w.at)
		w.e.Movie("VOD | EN - ANIMATION", "EN - The Paper Ferry - 2022", 2022, 7, w.at)
		w.all()
		n := len(w.e.Films_)
		src := model.SourceID("movie:" + strconv.Itoa(w.e.Films_[n-1].ID))
		w.e.Edit(func() { w.e.Films_ = slices.Clone(w.e.Films_[:n-1]) })
		if now, ok := w.c.Again(ctx, src, src); ok {
			t.Errorf("found under %s", now)
		}
	})
	t.Run("neither has a year", func(t *testing.T) {
		w := newWorld(t)
		w.e.Show("SERIES | ENGLISH", "EN - Tide Tables", "Drama", 2)
		at := len(w.e.Series_) - 1
		w.e.Series_[at].ReleaseDate = ""
		w.all()
		src := model.SourceID("series:" + strconv.Itoa(w.e.Series_[at].ID))
		w.e.Renumber(900, func(name string) bool { return strings.Contains(name, "Tide Tables") })
		if now, ok := w.c.Again(ctx, src, src); !ok || now != "series:900" { // the engine's own rule: one name, one year or none, one row
			t.Errorf("the row is %s, %v", now, ok)
		}
	})
}
