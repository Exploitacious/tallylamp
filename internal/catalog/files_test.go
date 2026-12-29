package catalog

import (
	"errors"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// two are the copies of the film that has two, and what the engine holds of them: each under its own number.
type two struct {
	*world
	plain, uhd         model.SourceID
	plainFile, uhdFile model.File
}

func newTwo(t *testing.T) two {
	t.Helper()
	w := two{world: newWorld(t)}
	w.all()
	w.uhd = w.uhdOf(lantern)
	film, _ := w.c.Current().Title(lantern)
	for _, x := range film.Copies {
		if x.Source != w.uhd {
			w.plain, w.plainFile = x.Source, model.File{Stream: 501, Name: x.RawName, Ext: x.Ext}
		} else {
			w.uhdFile = model.File{Stream: 502, Name: x.RawName, Ext: x.Ext}
		}
	}
	w.e.Held = map[model.SourceID][]model.File{w.plain: {w.plainFile}, w.uhd: {w.uhdFile}}
	return w
}

// join puts both files under one row's number, the other one's is gone.
func (w two) join(under, gone model.SourceID) {
	w.e.Edit(func() {
		w.e.Held[under] = []model.File{w.plainFile, w.uhdFile} // the plain one has the older relation
		delete(w.e.Held, gone)
	})
}

func (w two) later() { w.at = w.at.Add(fileFresh + time.Second) }

func (w two) is(src, at model.SourceID, stream int) model.Which {
	w.t.Helper()
	got, err := w.c.File(ctx, src)
	if err != nil || got.At != at || got.Stream != stream {
		w.t.Fatalf("%s is %+v, %v; want file %d under %s", src, got, err, stream, at)
	}
	return got
}

// An entry that holds several files hands out the first: the row's own is named, by the name it is listed under
// and then by the number that was kept.
func TestARowNamesItsOwnFile(t *testing.T) {
	w := newTwo(t)
	if got := w.is(w.uhd, w.uhd, 502); got.Other {
		t.Errorf("unnamed it would play another: %+v", got)
	}
	w.join(w.uhd, w.plain)
	w.later()
	if got := w.is(w.uhd, w.uhd, 502); !got.Other {
		t.Errorf("unnamed it would play the plain one: %+v", got)
	}
	// The row whose entry went is found under the other's, by its name.
	if got := w.is(w.plain, w.uhd, 501); got.Other {
		t.Errorf("it is the one that plays unnamed there: %+v", got)
	}
	// Files that are all named otherwise: nobody can say which the engine's word is about.
	w.later()
	w.e.Edit(func() {
		w.e.Held[w.uhd] = []model.File{{Stream: 8, Name: "one"}, {Stream: 9, Name: "two"}}
	})
	if err := w.st.KeepFile(ctx, w.uhd, "what it was called", 502); err != nil {
		t.Fatal(err)
	}
	if got := w.is(w.uhd, w.uhd, 0); !got.Other {
		t.Errorf("%+v", got)
	}
	w.join(w.uhd, w.plain)
	if err := w.st.KeepFile(ctx, w.uhd, w.uhdFile.Name, 502); err != nil {
		t.Fatal(err)
	}
	// And the number counts when the engine lists the file under another name.
	w.later()
	w.e.Edit(func() {
		w.e.Held[w.uhd] = []model.File{{Stream: 501, Name: w.uhdFile.Name}, {Stream: 502, Name: "another name"}}
	})
	w.is(w.uhd, w.uhd, 502)
	// A provider that numbers its files anew is followed by the name.
	w.later()
	w.e.Edit(func() {
		w.e.Held[w.uhd] = []model.File{w.plainFile, {Stream: 900, Name: w.uhdFile.Name}}
	})
	w.is(w.uhd, w.uhd, 900)
	if name, stream, err := w.st.KeptFile(ctx, w.uhd); err != nil || stream != 900 || name != w.uhdFile.Name {
		t.Errorf("kept %q %d, %v", name, stream, err)
	}
}

func TestOfTwoFilesOfOneNameTheKindOfFileDecides(t *testing.T) {
	w := newTwo(t)
	other := model.File{Stream: 77, Name: w.uhdFile.Name, Ext: "avi"}
	w.e.Held[w.uhd] = []model.File{other, w.uhdFile}
	w.is(w.uhd, w.uhd, 502)
}

// Lists can have the language behind a name that the file has without.
func TestAFileNamedWithoutItsLanguage(t *testing.T) {
	r := &fileRow{name: "EN - Kite Season [EN]", ext: "mkv"}
	for _, c := range []struct {
		names []string
		want  int
	}{
		{[]string{"EN - Kite Season [4K]", "EN - Kite Season"}, 2},
		{[]string{"EN - Kite Season", "EN - Kite Season [EN]"}, 2}, // the very name goes first
		{[]string{"EN - Kite", "Kite Season"}, 0},
		{[]string{"EN - Kite Season [4K]", "EN - Kite Seaso"}, 0},
		{[]string{"", ""}, 0},
	} {
		var files []model.File
		for i, n := range c.names {
			files = append(files, model.File{Stream: i + 1, Name: n})
		}
		if got, _ := pick(files, r); got != c.want {
			t.Errorf("%q: file %d, want %d", c.names, got, c.want)
		}
	}
	// An engine's name that ends in a blank is listed with two before the language, and the file's has none.
	r.name = "EN - Kite Season  [EN]"
	if got, _ := pick([]model.File{{Stream: 1, Name: "EN - Kite Season"}}, r); got != 1 {
		t.Errorf("file %d", got)
	}
}

// The engine is asked once, and again only when what it said is old.
func TestWhatWasSaidAboutAFileStandsForAWhile(t *testing.T) {
	w := newTwo(t)
	w.is(w.uhd, w.uhd, 502)
	before := w.e.Calls("files")
	w.at = w.at.Add(fileFresh - time.Second)
	if got := w.is(w.uhd, w.uhd, 502); !got.Before || w.e.Calls("files") != before {
		t.Errorf("asked again: %+v, %d times", got, w.e.Calls("files")-before)
	}
	w.at = w.at.Add(2 * time.Second)
	w.is(w.uhd, w.uhd, 502)
	if n := w.e.Calls("files") - before; n != 1 {
		t.Errorf("asked %d times", n)
	}
}

// An engine that cannot say costs about a second once, and what was kept is named all the same.
func TestAnEngineThatCannotSayWhichFilesItHas(t *testing.T) {
	w := newTwo(t)
	w.e.Fail["files"] = model.ErrUnavailable
	w.is(w.uhd, w.uhd, 0)
	w.is(w.uhd, w.uhd, 0)
	if n := w.e.Calls("files"); n != 1 {
		t.Errorf("asked %d times within the rest", n)
	}
	w.is(w.plain, w.plain, 0)
	if n := w.e.Calls("files"); n != 2 {
		t.Errorf("one row's trouble kept another from being asked about: %d", n)
	}
	delete(w.e.Fail, "files")
	w.at = w.at.Add(fileRest)
	w.is(w.uhd, w.uhd, 502)

	w.later()
	w.e.Edit(func() { w.e.Mute = true })
	began := time.Now()
	w.is(w.uhd, w.uhd, 502)
	if d := time.Since(began); d > 3*fileWait {
		t.Errorf("waited %v", d)
	}
}

// Nothing plays in the place of a file that is not there: not found is better than another film.
func TestAnEntryWithoutTheRowsFile(t *testing.T) {
	w := newTwo(t)
	// Nothing was kept yet and there is one file: it is the one there is, as before, and is not kept.
	w.e.Held[w.uhd] = []model.File{{Stream: 9, Name: "another name"}}
	w.is(w.uhd, w.uhd, 9)
	if _, _, err := w.st.KeptFile(ctx, w.uhd); err == nil {
		t.Error("a file of another name was kept")
	}
	w.later()
	w.e.Held[w.uhd] = []model.File{w.uhdFile}
	w.is(w.uhd, w.uhd, 502)
	w.later()
	w.e.Held[w.uhd] = []model.File{{Stream: 9, Name: "another name"}}
	if got, err := w.c.File(ctx, w.uhd); !errors.Is(err, model.ErrGone) || got.At != w.uhd {
		t.Errorf("%+v, %v", got, err)
	}
}

// With the number known, another row's own file of the same name is not this one.
func TestAnotherRowsFileOfTheSameNameIsNotThisOne(t *testing.T) {
	w := newTwo(t)
	w.is(w.uhd, w.uhd, 502)
	w.later()
	w.e.Edit(func() {
		delete(w.e.Held, w.uhd)
		w.e.Held[w.plain] = []model.File{{Stream: 501, Name: w.uhdFile.Name}}
	})
	w.is(w.uhd, w.uhd, 502) // the opening says it is not there
}

// After a refresh of the engine's library the files are under new numbers, which the lists here do not have yet.
func TestAFileUnderANewNumberIsFoundByItsName(t *testing.T) {
	w := newTwo(t)
	w.is(w.uhd, w.uhd, 502)
	w.later()
	old := w.uhd
	w.e.Renumber(9000, func(name string) bool { return name == w.uhdFile.Name })
	w.e.Edit(func() {
		w.e.Held["movie:9000"] = []model.File{w.uhdFile}
		delete(w.e.Held, old)
	})
	w.is(old, "movie:9000", 502)
	if w.c.Now(old) != "movie:9000" {
		t.Errorf("it goes by %s", w.c.Now(old))
	}
	// Asked about under the number it has now, as the details are, the row is known by its old one still.
	w.later()
	w.is("movie:9000", "movie:9000", 502)
}

// What the engine did not have where it said is asked about again.
func TestAFileThatMovedSinceItWasAskedAbout(t *testing.T) {
	w := newTwo(t)
	first := w.is(w.plain, w.plain, 501)
	first = w.is(w.plain, w.plain, 501) // from memory
	w.join(w.uhd, w.plain)
	got, ok := w.c.FileAgain(ctx, w.plain, first)
	if !ok || got.At != w.uhd || got.Stream != 501 {
		t.Errorf("%+v %v", got, ok)
	}
}

// A row that was renamed may mean another file: the number kept under its old name is not used.
func TestAKeptNumberGoesWithTheName(t *testing.T) {
	w := newTwo(t)
	if err := w.st.KeepFile(ctx, w.uhd, "what it was called", 111); err != nil {
		t.Fatal(err)
	}
	w.e.Held[w.uhd] = []model.File{{Stream: 111, Name: "what it was called"}, w.uhdFile}
	w.is(w.uhd, w.uhd, 502)
}

// The same for an episode: the entry can hold the files of two rows of a show.
func TestAnEpisodeNamesItsOwnFile(t *testing.T) {
	w := newWorld(t)
	w.all()
	eps, err := w.c.Episodes(ctx, harbor)
	if err != nil || len(eps) == 0 {
		t.Fatal(eps, err)
	}
	x := eps[0].Copies[0]
	n, _ := strconv.Atoi(string(x.Source[len("episode:"):]))
	older := model.File{Stream: 1, Name: "another row's file", Ext: x.Ext}
	mine := model.File{Stream: n, Name: x.RawName, Ext: x.Ext}
	w.e.Held = map[model.SourceID][]model.File{x.Source: {older, mine}}
	got, err := w.c.File(ctx, x.Source)
	if err != nil || got.At != x.Source || got.Stream != n || !got.Other {
		t.Errorf("%+v, %v", got, err)
	}
	if !slices.Equal([]int{w.e.Calls("files")}, []int{1}) {
		t.Errorf("asked %d times", w.e.Calls("files"))
	}
}

// A name alone is taken for a film only with the same year: two films can be listed under one name.
func TestAFileFoundByNameAloneHasTheSameYear(t *testing.T) {
	w := newTwo(t)
	delete(w.e.Held, w.uhd)
	w.e.Edit(func() {
		w.e.Films_ = append(w.e.Films_, model.RawFilm{ID: 9100, Name: w.uhdFile.Name, Year: 1970})
		w.e.Held["movie:9100"] = []model.File{w.uhdFile}
	})
	w.is(w.uhd, w.uhd, 0) // not the one of 1970: the opening says it is not there
}

// The number is the very file, whatever year its row has: by the name alone another year's movie is not taken.
func TestAnotherYearsMovieIsTakenByTheNumberAlone(t *testing.T) {
	w := newTwo(t)
	w.is(w.uhd, w.uhd, 502)
	w.later()
	w.e.Edit(func() {
		delete(w.e.Held, w.uhd)
		w.e.Films_ = append(w.e.Films_, model.RawFilm{ID: 9100, Name: w.uhdFile.Name, Year: 1970})
		w.e.Held["movie:9100"] = []model.File{{Stream: 999, Name: w.uhdFile.Name, Ext: w.uhdFile.Ext}}
	})
	w.is(w.uhd, w.uhd, 502) // the opening says it is not there
	if _, stream, err := w.st.KeptFile(ctx, w.uhd); err != nil || stream != 502 {
		t.Errorf("kept %d, %v", stream, err)
	}
	w.later()
	w.e.Edit(func() { w.e.Held["movie:9100"] = []model.File{w.uhdFile} })
	w.is(w.uhd, "movie:9100", 502)
}

// Two files of one name and kind under one number cannot be told apart by anything the engine says. The first
// plays, as it would unnamed, and neither the number nor what is found in it is taken for the row's.
func TestTwoFilesOfOneNameAreNobodys(t *testing.T) {
	w := newTwo(t)
	alike := w.uhdFile
	alike.Stream = 7
	w.e.Held[w.uhd] = []model.File{alike, w.uhdFile}
	if got := w.is(w.uhd, w.uhd, 7); !got.Unsure || got.Of() != model.UnsureFile {
		t.Errorf("%+v", got)
	}
	if _, stream, err := w.st.KeptFile(ctx, w.uhd); err == nil {
		t.Errorf("kept %d", stream)
	}
	// Apart again, after the engine has read its library anew, the row has its own.
	w.later()
	w.e.Held[w.uhd] = []model.File{w.uhdFile}
	if got := w.is(w.uhd, w.uhd, 502); got.Unsure {
		t.Errorf("%+v", got)
	}
}

// What was found under another row's number is taken from there by the engine's next refresh, and named there
// after that, the first file of that entry would play: such an answer stands only a moment.
func TestAFileUnderAnotherRowsNumberIsSoonAskedAbout(t *testing.T) {
	w := newTwo(t)
	w.join(w.uhd, w.plain)
	w.is(w.plain, w.uhd, 501)
	w.e.Edit(func() {
		w.e.Held[w.uhd], w.e.Held["movie:9000"] = []model.File{w.uhdFile}, []model.File{w.plainFile}
		for i := range w.e.Films_ {
			if "movie:"+strconv.Itoa(w.e.Films_[i].ID) == string(w.plain) {
				w.e.Films_[i].ID = 9000
			}
		}
	})
	w.at = w.at.Add(fileAway + time.Second)
	w.is(w.plain, "movie:9000", 501)
}

// Whether what is found in a file is the row's: not when nobody can say which file it is, yes when the number
// was kept, and yes where there is nobody to ask at all, as before there was.
func TestWhenNobodyCanSayWhichFile(t *testing.T) {
	w := newTwo(t)
	w.e.Fail["files"] = model.ErrUnavailable
	if got := w.is(w.uhd, w.uhd, 0); !got.Unsure {
		t.Errorf("%+v", got)
	}
	// A question about the file waits longer than an opening, and is not held off by what an opening got.
	delete(w.e.Fail, "files")
	if got, err := w.c.AboutFile(ctx, w.uhd); err != nil || got.Stream != 502 || got.Unsure || got.Before {
		t.Errorf("%+v, %v", got, err)
	}
	w.later()
	w.e.Fail["files"] = model.ErrUnavailable
	if got := w.is(w.uhd, w.uhd, 502); got.Unsure {
		t.Errorf("%+v", got)
	}
	w.e.Fail["files"] = errors.ErrUnsupported
	if got := w.is(w.plain, w.plain, 0); got.Unsure {
		t.Errorf("%+v", got)
	}
}

// A copy in the house of the very file that was kept for the row is taken without asking; of another, or of
// none that is known, the engine is asked which it has to be.
func TestACopyOfTheKeptFileNeedsNoAsking(t *testing.T) {
	w := newTwo(t)
	w.is(w.uhd, w.uhd, 502)
	w.later()
	before := w.e.Calls("files")
	if got := w.c.HeldFile(ctx, w.uhd, 502); got != 502 || w.e.Calls("files") != before {
		t.Errorf("%d, asked %d times", got, w.e.Calls("files")-before)
	}
	for _, here := range []int{0, 7} {
		if got := w.c.HeldFile(ctx, w.uhd, here); got != 502 {
			t.Errorf("here %d: %d", here, got)
		}
	}
	// Where the file is nowhere, nothing that is here can be called the row's.
	w.later()
	w.e.Held[w.uhd] = []model.File{{Stream: 9, Name: "another name"}}
	if got := w.c.HeldFile(ctx, w.uhd, 7); got != model.UnsureFile {
		t.Errorf("gone: %d", got)
	}
}

// Episodes of one slot can be named alike. Nothing is known of this one but its name, and another row's own
// episode of that name is not taken for it.
func TestAnotherRowsPilotIsNotThisOne(t *testing.T) {
	w := newWorld(t)
	w.e.Show("SERIES | DE - DRAMA", "DE - Harbor Lights", "Drama", 3)
	w.set.Languages = []string{"en", "de"}
	w.all()
	eps, err := w.c.Episodes(ctx, harbor)
	if err != nil || len(eps) == 0 || len(eps[0].Copies) != 2 {
		t.Fatal(eps, err)
	}
	mine, other := eps[0].Copies[0], eps[0].Copies[1]
	at := two{world: w}
	w.e.Held = map[model.SourceID][]model.File{other.Source: {{Stream: 7, Name: mine.RawName, Ext: mine.Ext}}}
	at.is(mine.Source, mine.Source, 0)
	// An entry that holds more than its own has taken this one in.
	at.later()
	w.e.Held[other.Source] = []model.File{{Stream: 7, Name: "its own"}, {Stream: 8, Name: mine.RawName}}
	at.is(mine.Source, other.Source, 8)
}

// What was said goes by the engine's numbers: nothing of it stands once rows have others, or for another engine.
func TestWhatWasSaidGoesWithTheNumbers(t *testing.T) {
	w := newTwo(t)
	old := w.uhd
	w.is(old, old, 502)
	w.c.Connect(w.e)
	if got := w.is(old, old, 502); got.Before {
		t.Errorf("another engine was not asked: %+v", got)
	}
	w.e.Renumber(9000, func(name string) bool { return name == w.uhdFile.Name })
	w.e.Edit(func() { w.e.Held["movie:9000"] = []model.File{w.uhdFile} })
	w.read(titleList)
	w.is(old, "movie:9000", 502)
}
