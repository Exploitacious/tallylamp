package catalog

import (
	"slices"

	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// Doubt is a copy that only a look into the file can say something about.
type Doubt struct {
	Key  string
	Show bool
	Row  model.SourceID // the film, or the show's row in the lists
	Ext  string         // of a film
}

// doubtWorth is how good a title has to be before anybody opens a file for it.
const doubtWorth = 5

// Doubtful is the next title of which nobody knows whether this household can follow it: it was made
// in another language, the lists promise neither sound nor subtitles in theirs, and no file of it was
// read yet. The best known come first, films and shows by turns. leave says which rows not to
// bother with now.
func (c *Catalog) Doubtful(leave func(model.SourceID) bool) (Doubt, bool) {
	s := c.Current()
	langs := s.Settings.Languages
	next := func(w *Wall) (Doubt, float32, bool) {
		for i := range w.Titles {
			t := &w.Titles[i]
			if t.Adult || t.PosterRef == "" || t.Rating < doubtWorth || t.Orig == "" || copies.Understood(t.Orig, langs) {
				continue
			}
			if g := copies.Follow(t, func(x *model.Copy) *model.Facts { return c.Facts(x.Source) }, langs); g.Grasp != copies.Doubtful {
				continue
			}
			for k := range t.Copies {
				x := &t.Copies[k]
				if x.Lang != "" && !slices.Contains(langs, x.Lang) || leave(x.Source) || c.Facts(x.Source).Whole() {
					continue
				}
				return Doubt{Key: t.Key, Show: t.Kind == model.Show, Row: x.Source, Ext: x.Ext}, w.Fame[i], true
			}
		}
		return Doubt{}, 0, false
	}
	film, known, some := next(&s.Titles.Films)
	show, famous, more := next(&s.Titles.Shows)
	if more && (!some || famous > known) {
		return show, true
	}
	return film, some
}
