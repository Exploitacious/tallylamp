package browse

import (
	"context"
	"slices"

	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// What the pages say and show goes by the lengths that the player goes by (copies/length.go): another
// movie under a film's name is not the film being here, nor a place in it.

// runs readies the page of a film: it says the length the film should run, not that of whichever
// version came first, and the order of its copies is told how each one's length goes with that. When
// whole, what is missing of the lengths is asked for; a "title" event says when it is here.
func (v *view) runs(ctx context.Context, t *model.Title, whole bool) func([]copies.Copy) {
	if whole {
		v.b.cat.AskLengths(ctx, t, v.p.prefs.Languages, 0)
	}
	l := v.b.cat.Lengths(t)
	if l.Seconds > 0 {
		t.RuntimeMin = (l.Seconds + 30) / 60
	}
	return func(in []copies.Copy) {
		for i := range min(len(in), len(l.Copies)) {
			in[i].Run = l.Copies[i]
		}
	}
}

// film is a film with what is said about the length of each copy, and the copy this person picked
// for it: -1 when they did not, or it is none of these.
func (v *view) film(ctx context.Context, key string) (*model.Title, copies.Length, int, bool) {
	t, ok := v.s.Title(key)
	if !ok || t.Kind != model.Film {
		return nil, copies.Length{}, -1, false
	}
	picked, err := v.b.st.Picked(ctx, v.p.id, key)
	if err != nil {
		v.b.log.Warn("browse: the chosen copy was not read", "err", err) // as if none were
	}
	at := slices.IndexFunc(t.Copies, func(x model.Copy) bool { return picked != "" && x.Source == picked })
	return t, v.b.cat.Lengths(t), at, true
}

// notTheFilm says whether a copy of a film is another movie, or a piece of one, that nobody picked.
func (v *view) notTheFilm(ctx context.Context, src model.SourceID, key string) bool {
	t, l, picked, ok := v.film(ctx, key)
	if !ok {
		return false
	}
	i := slices.IndexFunc(t.Copies, func(x model.Copy) bool { return x.Source == src })
	return i >= 0 && i != picked && l.Copies[i].Fit == copies.Far
}

// elsewhere says whether a place was kept in a version of another length than the one that would play:
// it is not gone on from.
func (v *view) elsewhere(ctx context.Context, key string, dur float64) bool {
	_, l, picked, ok := v.film(ctx, key)
	if !ok {
		return false
	}
	plays := l.Seconds
	if picked >= 0 && l.Copies[picked].Seconds > 0 {
		plays = l.Copies[picked].Seconds
	}
	for i := 0; plays == 0 && i < len(l.Copies); i++ {
		plays = l.Copies[i].Seconds
	}
	return copies.OtherLength(dur, float64(plays))
}
