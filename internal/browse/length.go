package browse

import (
	"context"
	"slices"
	"strings"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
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

// pageLine is the few words a page has about the version that would play. Where its length is not the
// film's and nothing else says so there, they are the sentence about that: the TV app shows this line on the
// page, and the words beside a version only where its picture is converted or cannot play.
func pageLine(first api.CopyLine, run copies.Run) string {
	if say := run.Says(); say != "" && first.Way == "as-is" {
		return strings.TrimSuffix(say, ".")
	}
	return first.Line
}

// film is a film with what is said about the length of each copy, and the copy this person picked
// for it: -1 when they did not, it is none of these, or it does not play for them.
func (v *view) film(ctx context.Context, key string) (*model.Title, copies.Length, int, bool) {
	t, ok := v.s.Title(key)
	if !ok || t.Kind != model.Film {
		return nil, copies.Length{}, -1, false
	}
	picked, err := v.b.st.Picked(ctx, v.p.id, key)
	if err != nil {
		v.b.log.Warn("browse: the chosen copy was not read", "err", err) // as if none were
	}
	l := v.b.cat.Lengths(t)
	picked = v.counts(t, l, picked)
	at := slices.IndexFunc(t.Copies, func(x model.Copy) bool { return picked != "" && x.Source == picked })
	return t, l, at, true
}

// counts is what this person picked of a film, "" where that does not count: a child's pick of another movie, since a
// wrong file can be any movie.
func (v *view) counts(t *model.Title, l copies.Length, picked model.SourceID) model.SourceID {
	i := slices.IndexFunc(t.Copies, func(x model.Copy) bool { return x.Source == picked })
	if !v.who.Adult && i >= 0 && i < len(l.Copies) && l.Copies[i].Fit == copies.Far {
		return ""
	}
	return picked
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

// plays is how long the version of a film runs that would play, in seconds; 0: nobody knows.
func (v *view) plays(ctx context.Context, key string) float64 {
	_, l, picked, ok := v.film(ctx, key)
	if !ok {
		return 0
	}
	plays := l.Seconds
	if picked >= 0 && l.Copies[picked].Seconds > 0 {
		plays = l.Copies[picked].Seconds
	}
	for i := 0; plays == 0 && i < len(l.Copies); i++ {
		plays = l.Copies[i].Seconds
	}
	return float64(plays)
}

// elsewhere says whether a place was kept in a version of another length than the one that would play:
// it is not gone on from.
func (v *view) elsewhere(ctx context.Context, key string, dur float64) bool {
	return copies.OtherLength(dur, v.plays(ctx, key))
}

// placeHere is where somebody is in the version of a film that would play: the place that was kept, or
// when that is from a version of another length, the one that was kept apart for this length.
func (v *view) placeHere(ctx context.Context, key string, p store.Progress) (store.Progress, bool) {
	plays := v.plays(ctx, key)
	if !copies.OtherLength(p.Dur, plays) {
		return p, true
	}
	apart, err := v.b.st.KeptApart(ctx, v.p.id, key)
	if err != nil {
		v.b.log.Warn("browse: the places of other versions were not read", "err", err) // as if none were
	}
	for _, at := range apart {
		if !copies.OtherLength(at.Dur, plays) {
			p.Pos, p.Dur, p.Place, p.Updated = at.Pos, at.Dur, at.Place, at.At
			return p, true
		}
	}
	return p, false
}
