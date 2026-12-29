package play

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// This file is what somebody is told when no copy of a film or an episode that is meant for them
// gives a picture: that, and which other copies there are, each one press away. None of those
// plays by itself: a film that suddenly speaks another language is no help.

const mostOffers = 3 // more buttons than that are a list to study

// without is the sheet for it.
func (p *Player) without(who model.Viewer, it *item, title string) *api.Conflict {
	langs, _ := it.offers(it.others)
	body, options := it.andTheFar(sayOtherCopies(len(it.others), langs), append([]api.ConflictOption{again}, it.ways()...))
	return p.sheet(who, title, body, options...) // the first one is the big one
}

// ways are the buttons that play the other copies.
func (it *item) ways() (options []api.ConflictOption) {
	langs, offers := it.offers(it.others)
	for i, x := range offers[:min(len(offers), mostOffers)] {
		t := &api.Target{Key: it.key, Source: x.src}
		if it.meant {
			at := it.at
			t.At = &at
		}
		options = append(options, api.ConflictOption{ID: fmt.Sprint("copy-", i+1), Label: sayPlayIn(langs[i], it.speaks(langs[i])), Target: t})
	}
	return options
}

// offers are the best of some copies in each language, and what those are called; "" is a
// copy that does not say.
func (it *item) offers(from []try) (langs []string, best []try) {
	for _, x := range from {
		name := ""
		if x.choice.Lang != "" {
			name = text.LangName(x.choice.Lang)
		}
		if !slices.Contains(langs, name) {
			langs, best = append(langs, name), append(best, x)
		}
	}
	return langs, best
}

// speaks: a copy in that language was among those that gave no picture.
func (it *item) speaks(lang string) bool {
	return slices.ContainsFunc(it.tries, func(x try) bool {
		return x.choice != nil && x.choice.Lang != "" && text.LangName(x.choice.Lang) == lang
	})
}

// notComing names the language that is missing, when there are others.
func (it *item) notComing() string {
	if len(it.others) > 0 && len(it.tries) > 0 && !it.explicit {
		if c := it.tries[0].choice; c != nil && c.Lang != "" {
			return sayNotComingIn(it.title, text.LangName(c.Lang))
		}
	}
	return sayNotComing(it.title)
}

// ---- the copy they started with ----

// beganFor is how long the language somebody started a title in is kept to: an evening, and a night.
const beganFor = 12 * time.Hour

// begun is the copy of a film, or the row of a show, that somebody started with.
type begun struct {
	row model.SourceID
	at  time.Time
}

func (p *Player) starts(profile string, it *item, now time.Time) {
	if it.way != wayFilm || len(it.tries) == 0 {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.began[[2]string{profile, it.tracksKey()}] = begun{it.tries[0].row, now}
}

func (p *Player) startedWith(profile string, it *item) model.SourceID {
	p.mu.Lock()
	b := p.began[[2]string{profile, it.tracksKey()}]
	p.mu.Unlock()
	if r, ok := p.d.Catalog.(Registry); ok && b.row != "" {
		return r.Kept(b.row)
	}
	return b.row
}

// ---- a copy that is not what its label says ----

// otherSound ends the opening of a copy that is in a language this person doesn't understand, which
// only its own header told.
type otherSound struct{ choice copies.Choice }

func (*otherSound) Error() string { return "play: the copy is in another language than its label says" }

// surprises says whether a copy that was just opened is in a language its person doesn't understand though nothing
// has said so before. What they picked themselves plays, and so does the only copy there is.
func (it *item) surprises(x try, header model.FilmInfo, ask copies.Ask) (now copies.Choice, odd bool) {
	if it.explicit || x.choice.Picked || x.choice.Foreign || len(it.tries)+len(it.others)+len(it.far) < 2 {
		return now, false
	}
	now = x.choice.Opened(copies.Of(header), it.wish, ask)
	chosen := slices.ContainsFunc(now.Facts.Audio, func(a model.Sound) bool { return a.Lang != "" && strings.EqualFold(a.Lang, it.sound) })
	return now, now.Foreign && !chosen
}

// turnedOut puts a copy that did among those nobody plays without asking.
func (it *item) turnedOut(i int, now copies.Choice) {
	x := it.tries[i]
	x.choice = &now
	it.tries = slices.Delete(slices.Clone(it.tries), i, i+1)
	it.others = slices.Insert(slices.Clone(it.others), it.odd, x)
	it.odd++
}

// unexpected is the sheet when every copy that was opened turned out like that: what they are in, with
// a button to play them all the same.
func (p *Player) unexpected(who model.Viewer, it *item) *api.Conflict {
	odd, rest := it.others[:it.odd], it.others[it.odd:]
	langs, _ := it.offers(odd)
	label := ""
	if l := odd[0].choice.Copy.Lang; l != "" && !slices.ContainsFunc(odd, func(x try) bool { return x.choice.Copy.Lang != l }) {
		label = text.LangName(l)
	}
	options := it.ways()
	if len(it.tries) > 0 { // there was no time for these
		options = append([]api.ConflictOption{again}, options...)
	}
	more, _ := it.offers(rest)
	body, options := it.andTheFar(sayOtherCopies(len(rest), more), options)
	return p.sheet(who, saySpeaks(it.title, label, langs), body, options...)
}
