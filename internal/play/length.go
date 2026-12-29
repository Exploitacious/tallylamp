package play

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// A provider lists other movies under a movie's name, and files that were cut off (copies/length.go).
// A version of another length than its film never starts by itself: it is left out of what is tried,
// and when nothing else is there in a language somebody understands, they are asked.

// Timekeeper may be implemented by a Catalog: how long a film and its copies run. From memory, but
// for AskLengths, which waits at most as long as it is told.
type Timekeeper interface {
	// Seconds is how long a copy runs; 0 when nobody knows.
	Seconds(x *model.Copy) int
	// Cuts is the shortest and the longest length of a film that the table has, in minutes.
	Cuts(t *model.Title) (least, most int)
	// AskLengths asks the provider about the copies whose length nobody knows.
	AskLengths(ctx context.Context, t *model.Title, languages []string, wait time.Duration)
}

// lengthsWait is the longest a press waits for the lengths. What is not known by then is checked
// when the file is opened.
const lengthsWait = 2 * time.Second

// lengths is what is known about the lengths of a film's copies; zero for anything else.
type lengths struct {
	timed       bool
	child       bool             // it is for one: nothing of another length plays, whoever chose it
	srcs        []model.SourceID // the copies of the film
	secs        []int            // and how long each runs
	least, most int              // the table's
	runs        copies.Length
	far         []try // of another length: nobody plays one by itself
	shut        int   // so many of them, the last, turned out so when they were opened

	stored *Place // the place as it was read, whatever length it was kept in
	apart  []Spot // and the places kept for other lengths
}

var (
	errMayBeAnother = &Problem{http.StatusUnprocessableEntity, "may_be_another", "This may be another movie. Play it first, then save it."}
	errAsksAdult    = &Problem{http.StatusUnprocessableEntity, "may_be_another", copies.AsksAdult}
	errNotBeside    = &Problem{http.StatusUnprocessableEntity, "may_be_another", "This may be another movie. Play it on the whole screen first."}
)

const (
	sayMayBeAnother = "This may be another movie"
	sayAnyway       = "Play it anyway"
	chooseAnyway    = "anyway" // the choice that is sent back with it
)

// askLengths: the choice among the copies of a film goes by their lengths, so those that nobody
// knows are asked for before it is made.
func (p *Player) askLengths(ctx context.Context, who model.Viewer, t api.Target) {
	k, ok := p.d.Catalog.(Timekeeper)
	if !ok || t.Source != "" || !strings.HasPrefix(t.Key, "m:") || !p.d.Catalog.Allowed(who.Profile, t.Key) {
		return
	}
	film, ok := p.d.Catalog.Title(t.Key)
	if !ok {
		return
	}
	prefs, err := p.d.Store.Prefs(ctx, who.Profile)
	if err != nil {
		p.log.Debug("play: reading preferences for the lengths", "error", err) // all are asked about then
	}
	k.AskLengths(ctx, &film, prefs.Languages, lengthsWait)
}

// lengthsOf gives an item what is known about the lengths of its film's copies.
func (p *Player) lengthsOf(it *item, film model.Title) {
	k, ok := p.d.Catalog.(Timekeeper)
	if !ok {
		return
	}
	it.timed = true
	for i := range film.Copies {
		it.srcs = append(it.srcs, film.Copies[i].Source)
		it.secs = append(it.secs, k.Seconds(&film.Copies[i]))
	}
	it.least, it.most = k.Cuts(&film)
	it.runs = copies.LengthOf(it.secs, it.least, it.most)
	if it.runs.Seconds > 0 {
		it.dur = float64(it.runs.Seconds)
	}
}

// measure tells the order of a film's copies, which are in the order of the film, how each one's
// length goes with it.
func (it *item) measure(in []copies.Copy) {
	for i := range min(len(in), len(it.runs.Copies)) {
		in[i].Run = it.runs.Copies[i]
	}
}

// judge is how a copy's length goes with the film now that it is known to run so long.
func (it *item) judge(src model.SourceID, sec int) copies.Run {
	i := slices.Index(it.srcs, src)
	if i < 0 {
		return copies.Run{}
	}
	secs := slices.Clone(it.secs)
	secs[i] = sec
	return copies.LengthOf(secs, it.least, it.most).Copies[i]
}

// leaveOut takes what is of another length out of what plays by itself, and out of what is offered
// as a copy in another language. What they picked, or pressed for, stays, but not for a child: a wrong
// file can be any movie.
func (it *item) leaveOut() {
	split := func(from []try) []try {
		var keep []try
		for _, x := range from {
			if x.choice.Run.Fit == copies.Far && (it.child || !x.choice.Picked) {
				it.far = append(it.far, x)
			} else {
				keep = append(keep, x)
			}
		}
		return keep
	}
	if it.child || !it.explicit {
		it.tries = split(it.tries)
	}
	it.others = split(it.others)
}

// runs is how long a copy runs, as far as it was known when the order was made.
func (x try) runs() float64 {
	if x.choice == nil {
		return 0
	}
	return float64(x.choice.Run.Seconds)
}

// ---- what only the header tells ----

// wrongLength ends the opening of a file whose header says that it is not this film, or not all of it.
type wrongLength struct{ choice copies.Choice }

func (*wrongLength) Error() string { return "play: the file is of another length than the film" }

// ofAnotherLength says whether a file that was just opened runs far longer or shorter than the film
// though nothing has said so before. What a grown-up picked plays.
func (it *item) ofAnotherLength(x try, seconds float64) (now copies.Choice, far bool) {
	if !it.timed || !it.child && (it.explicit || x.choice.Picked) {
		return now, false
	}
	now = *x.choice
	now.Run = it.judge(x.src, int(math.Round(seconds)))
	return now, now.Run.Fit == copies.Far
}

// setAside puts a copy that did among those nobody plays without asking.
func (it *item) setAside(i int, now copies.Choice) {
	x := it.tries[i]
	x.choice = &now
	it.tries = slices.Delete(slices.Clone(it.tries), i, i+1)
	it.far = append(slices.Clone(it.far), x)
	it.shut++
}

// opens takes in what the header of the file that plays says about its length.
func (p *Player) opens(it *item, i int, seconds float64) {
	if !it.timed || seconds <= 0 {
		return
	}
	now := *it.tries[i].choice
	now.Run = it.judge(it.tries[i].src, int(math.Round(seconds)))
	p.mu.Lock()
	defer p.mu.Unlock()
	it.tries[i].choice = &now
}

// ---- the list of versions ----

// asRow is a version as the player lists it. Of one of another length the sentence about that stands alone:
// the TV app gives a row two lines under its name, what stands at the end takes most of their width, and
// what the version is made of would push the sentence out of sight.
func asRow(v api.CopyLine) api.CopyLine {
	if v.Odd {
		v.Line, v.Size = "", ""
	}
	return v
}

// ---- the place ----

// otherPlaces reads, for a film, what is kept besides the place itself: a place in a version of
// another length.
func (p *Player) otherPlaces(ctx context.Context, profile string, it *item, pl Place) error {
	if !it.timed {
		return nil
	}
	apart, err := p.d.Store.KeptApart(ctx, profile, it.key)
	if err != nil {
		return fmt.Errorf("play: reading the places: %w", err)
	}
	it.stored, it.apart = &pl, apart
	return nil
}

// begin puts a session where its film is to begin in a version that runs so many seconds: at the
// place that was kept in a version of about this length, else at the beginning. A place from another
// length is left as it is until something of this one was watched, and then it is kept apart
// (store/apart.go), so that each has its own.
func (p *Player) begin(s *session, it *item, seconds float64) {
	if it.stored == nil {
		return
	}
	was, had := *it.stored, !it.stored.Done && it.stored.Pos >= 1
	other := copies.OtherLength(was.Dur, seconds)
	if other {
		had = false
		for _, x := range it.apart {
			if !copies.OtherLength(x.Dur, seconds) {
				was, had = Place{Key: it.key, Pos: x.Pos, Dur: x.Dur, Where: x.Where, Updated: x.At}, true
				break
			}
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	it.was, it.had = was, had
	if it.kept { // no moment was asked for
		it.at = 0
		if had {
			it.at = was.Pos
		}
		s.run.pos, s.kept = it.at, it.at
	}
	// Over a place of another length nothing is written until something of this one was watched.
	s.hadPlace, s.stood = had && !other, nil
	if had && was.Pos >= startedAt {
		s.stood = &Spot{Pos: was.Pos, Dur: was.Dur, Where: was.Where, At: was.Updated}
	}
}

// ---- the question ----

// anyway is the button that plays a version of another length all the same. Pressing it is picking it.
func (it *item) anyway(x try) api.ConflictOption {
	t := &api.Target{Key: it.key, Source: x.src}
	if it.meant {
		at := it.at
		t.At = &at
	}
	return api.ConflictOption{ID: chooseAnyway, Label: sayAnyway, Target: t}
}

// pickedAnyway keeps a version somebody pressed "Play it anyway" for, as any version they picked. A
// private screen writes nothing.
func (p *Player) pickedAnyway(ctx context.Context, who model.Viewer, it *item) {
	if !it.timed || !it.explicit || it.child || who.Private {
		return
	}
	it.tries[0].choice.Picked = true
	if err := p.d.Store.SavePicked(ctx, who.Profile, it.tracksKey(), it.tries[0].src); err != nil {
		p.log.Error("play: remembering the chosen version", "error", err) // it plays all the same
	}
}

// mayBeAnother is the question before a version of another length plays: nothing else is left in a
// language they understand. A child is not asked: where they picked that version themselves, or nothing but
// another one is left to press, they are told who can play it.
func (p *Player) mayBeAnother(who model.Viewer, it *item) (*api.Conflict, error) {
	if it.child && it.explicit {
		return nil, errAsksAdult
	}
	x := it.far[0]
	if it.shut > 0 { // the one that was about to play
		x = it.far[len(it.far)-it.shut]
	}
	langs, _ := it.offers(it.others)
	body := sayIsAnother(it.title, x.choice.Run, len(it.srcs) == 1, len(it.others) == 0)
	if more := sayOtherCopies(len(it.others), langs); more != "" {
		body += " " + more
	}
	// What plays the movie comes first and is the big button, so that a second press of OK never starts another
	// one: it in another language, then the versions there was no time for.
	options := it.ways()
	if len(it.tries) > 0 {
		options = append(options, again)
	}
	if !it.child {
		options = append(options, it.anyway(x))
	}
	if len(options) == 0 {
		return nil, errAsksAdult
	}
	return p.which(who, sayMayBeAnother, body, options...), nil
}

// andTheFar adds a version of another length to a sheet about what gave no picture: what it is, and
// a button to play it all the same.
func (it *item) andTheFar(body string, options []api.ConflictOption) (string, []api.ConflictOption) {
	if len(it.far) == 0 || it.child {
		return body, options
	}
	x := it.far[0]
	return strings.TrimSpace(body + " " + sayFarToo(x.choice.Run)), append(options, it.anyway(x))
}

// sayLengths is "runs 2 hours 8 minutes, but the movie is 48 minutes long."
func sayLengths(r copies.Run) string {
	if r.Unsure {
		return "runs " + copies.Span(r.Seconds) + ", another version " + copies.Span(r.Than) + "."
	}
	return "runs " + copies.Span(r.Seconds) + ", but the movie is " + copies.Span(r.Than) + " long."
}

func sayIsAnother(what string, r copies.Run, only, all bool) string {
	switch {
	case only:
		return "The only version of " + what + " " + sayLengths(r)
	case all:
		return "Every version of " + what + " is of another length. This one " + sayLengths(r)
	}
	return "This version of " + what + " " + sayLengths(r)
}

func sayFarToo(r copies.Run) string {
	what := "may be another movie"
	if !r.Unsure && !r.Longer {
		what = "may not be the whole movie" // nobody takes a piece for another movie
	}
	return "One more version " + what + ": it " + sayLengths(r)
}
