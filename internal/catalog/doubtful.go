package catalog

import (
	"slices"

	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// Doubt is a copy that only a look into the file, or a listen to it, can say something about.
type Doubt struct {
	Key  string
	Show bool
	Row  model.SourceID // the film, or the show's row in the lists
	Ext  string         // of a film
	Made string         // the language it was made in
	Fame float32        // as the wall orders: the better known, the higher
}

// doubtWorth is how good a title has to be before anybody opens a file for it.
const doubtWorth = 5

// Doubtful is the next title of which nobody knows whether this household can follow it: it was made
// in another language, the lists promise neither sound nor subtitles in theirs, and no file of it was
// read yet. The best known come first, films and shows by turns. leave says which rows not to
// bother with now.
func (c *Catalog) Doubtful(leave func(model.SourceID) bool) (Doubt, bool) {
	return c.doubt(func(x *model.Copy) bool { return !leave(x.Source) && !c.Facts(x.Source).Whole() })
}

// Nameless is the next title of which only listening can tell: its file was read and names no
// language for its sound, and it was never listened to, or nothing could be made out then that
// is of use here: subtitles in the picture that nobody of this household reads are not.
func (c *Catalog) Nameless(leave func(model.SourceID) bool) (Doubt, bool) {
	langs := c.Current().Settings.Languages
	return c.doubt(func(x *model.Copy) bool {
		f := c.Facts(x.Source)
		return copies.Nameless(f) && (f.Ear == nil || f.Ear.Heard == "" && !copies.Understood(f.Ear.Shown, langs)) && !leave(x.Source)
	})
}

// doubt is the best known title that nobody can say this household could follow, with a copy that
// could be asked about. Films and shows go by turns, as the fame of the two walls has it.
func (c *Catalog) doubt(ask func(*model.Copy) bool) (Doubt, bool) {
	s := c.Current()
	langs := s.Settings.Languages
	next := func(w *Wall) (Doubt, bool) {
		for i := range w.Titles {
			t := &w.Titles[i]
			if t.Adult || t.PosterRef == "" || t.Rating < doubtWorth || t.Orig == "" || copies.Understood(t.Orig, langs) {
				continue
			}
			k := slices.IndexFunc(t.Copies, func(x model.Copy) bool { return (x.Lang == "" || slices.Contains(langs, x.Lang)) && ask(&x) })
			if k < 0 || copies.Follow(t, func(x *model.Copy) *model.Facts { return c.Facts(x.Source) }, langs).Grasp != copies.Doubtful {
				continue
			}
			x := &t.Copies[k]
			return Doubt{Key: t.Key, Show: t.Kind == model.Show, Row: x.Source, Ext: x.Ext, Made: t.Orig, Fame: w.Fame[i]}, true
		}
		return Doubt{}, false
	}
	film, some := next(&s.Titles.Films)
	show, more := next(&s.Titles.Shows)
	if more && (!some || show.Fame > film.Fame) {
		return show, true
	}
	return film, some
}
