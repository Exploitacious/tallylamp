package catalog

import (
	"bytes"
	"cmp"
	"context"
	"encoding/gob"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// The lists say little about most films: a name, a year, a poster. What they are about and
// who is in them is known only when the engine is asked, one title at a time, and an engine
// may ask the provider. So while nobody watches anything the house asks about the titles it
// is most likely to want, one every few seconds, and pages, walls and the search for people
// get richer by the day. It gives way to everything: to somebody who watches or records, to
// a page somebody opens, to an engine that has trouble, and to the count for the day.

const (
	fillPace  = 4 * time.Second // between two questions
	fillDay   = 1500            // questions a day at most
	fillFilms = 8000            // how far down the lists it goes
	fillShows = 4000
	fillAfter = 2 * time.Minute  // quiet for this long
	fillLook  = 15 * time.Second // how often it looks whether it is quiet
	fillIdle  = 10 * time.Minute // when there is nothing to do for now
	fillFresh = 150 * 24 * time.Hour
	fillName  = "filler" // what the store keeps the day's count under
)

// fillRest is how long it leaves an engine alone that did not answer, longer each time.
var fillRest = []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour}

// Filling is how far it has come.
type Filling struct {
	State string // "off", "working", "waiting" (somebody watches), "resting" (the engine has trouble), "enough" (for today), "done"
	Known int    // of Of titles
	Of    int
	Today int // questions asked
	Most  int
}

type filler struct {
	mu    sync.Mutex
	at    Filling
	day   string
	since time.Time // quiet since then; zero: it is not
	fails int
	until time.Time // resting

	// Only fill touches these.
	made *Titles // what order was made from
	ends time.Time
	next []string
	skip map[string]time.Time // told nothing: not before then
	told int64                // questions that are counted already, those of people too
}

// Filling says how the job in the background is doing.
func (c *Catalog) Filling() Filling {
	c.filler.mu.Lock()
	defer c.filler.mu.Unlock()
	out := c.filler.at
	out.Most = fillDay
	return out
}

func (f *filler) say(state string) {
	f.mu.Lock()
	f.at.State = state
	f.mu.Unlock()
}

// fill runs beside everything else until ctx ends.
func (c *Catalog) fill(ctx context.Context) {
	if c.cfg.Calm == nil {
		return
	}
	var kept struct {
		Day   string
		Calls int
	}
	if _, err := c.cfg.Store.Setting(ctx, fillName, &kept); err != nil {
		c.log.Warn("catalog: how much was asked today was not read", "err", err)
	}
	f := &c.filler
	f.mu.Lock()
	f.day, f.at.Today = kept.Day, kept.Calls
	f.mu.Unlock()
	f.skip = map[string]time.Time{}
	for ctx.Err() == nil {
		wait := c.fillOne(ctx)
		t := time.NewTimer(wait)
		select {
		case <-t.C:
		case <-ctx.Done():
		}
		t.Stop()
	}
}

// fillOne asks one question, or finds out why not now, and says when to come back.
func (c *Catalog) fillOne(ctx context.Context) time.Duration {
	f, s, now := &c.filler, c.Current(), c.now()
	c.mu.Lock()
	ready := c.lister != nil && !s.Titles.Partial && !c.reads[titleList].good.IsZero()
	c.mu.Unlock()
	if !s.Settings.Details {
		f.say("off")
		return time.Minute
	}
	if !ready {
		f.say("waiting")
		return time.Minute
	}
	if f.made != s.Titles || now.After(f.ends) {
		if err := c.plan(ctx, s); err != nil {
			if ctx.Err() == nil {
				c.log.Warn("catalog: which titles to ask about could not be told", "err", err)
			}
			return fillIdle
		}
	}
	if c.joins() {
		f.next = slices.DeleteFunc(f.next, func(key string) bool { return strings.HasPrefix(key, "m:") })
	}
	f.mu.Lock()
	if today := now.In(s.Settings.Zone).Format("2006-01-02"); today != f.day {
		f.day, f.at.Today = today, 0
	}
	enough, resting := f.at.Today >= fillDay, now.Before(f.until)
	f.mu.Unlock()
	switch {
	case len(f.next) == 0:
		f.say("done")
		return fillIdle
	case enough:
		f.say("enough")
		return fillIdle
	case resting:
		f.say("resting")
		return fillLook
	case !c.cfg.Calm():
		f.since = time.Time{}
		f.say("waiting")
		return fillLook
	case f.since.IsZero():
		f.since = now
		return fillLook
	case now.Sub(f.since) < fillAfter:
		return fillLook
	}
	f.say("working")

	key := f.next[0]
	f.next = f.next[1:]
	flight, err := c.details.fly(key, false)
	if err != nil {
		return fillPace // people's own questions fill the queue, or this one failed a moment ago
	}
	c.details.mu.Lock()
	flight.quiet = true
	c.details.mu.Unlock()
	select {
	case <-flight.done:
	case <-ctx.Done():
		return 0
	}
	calls := c.details.calls.Load() // the facts of further copies follow a moment later and count next time
	asked := int(calls - f.told)
	f.told = calls
	f.mu.Lock()
	f.at.Today += asked
	kept := struct {
		Day   string
		Calls int
	}{f.day, f.at.Today}
	switch err := flight.err; {
	case err == nil:
		f.fails = 0
		f.at.Known++
	case errors.Is(err, model.ErrGone), errors.Is(err, ErrUnknown):
		f.skip[key] = now.Add(7 * 24 * time.Hour) // there is nothing to be told about this one
	default:
		f.skip[key] = now.Add(24 * time.Hour)
		f.until = now.Add(fillRest[min(f.fails, len(fillRest)-1)])
		f.fails++
	}
	f.mu.Unlock()
	if err := c.cfg.Store.SetSetting(ctx, fillName, kept); err != nil && ctx.Err() == nil {
		c.log.Warn("catalog: how much was asked today was not saved", "err", err)
	}
	return min(max(1, time.Duration(asked)), 10) * fillPace
}

// plan lists what to ask about, what matters most first: what people keep and watch, then
// what is new and what many have heard of, in the household's languages. What is known
// already is left out, so a restart goes on where it was.
func (c *Catalog) plan(ctx context.Context, s *Snapshot) error {
	f, now := &c.filler, c.now()
	had, err := c.cfg.Store.TitlesKnown(ctx)
	if err != nil {
		return err
	}
	var wanted []string
	if c.cfg.Wanted != nil {
		if wanted, err = c.cfg.Wanted(ctx); err != nil {
			return err
		}
	}
	known, all := 0, 0
	seen := map[string]bool{}
	var next []string
	add := func(t *model.Title) {
		if t == nil || seen[t.Key] || t.Adult {
			return
		}
		seen[t.Key] = true
		all++
		at, ok := had[t.Key]
		switch {
		case ok && now.Sub(at) < fillFresh && len(c.likely(t, 1, true)) == 0:
			known++
		case now.Before(f.skip[t.Key]):
		default:
			next = append(next, t.Key)
		}
	}
	for _, key := range wanted {
		root, _ := Root(s.Resolve(key))
		if t, ok := s.Title(root); ok {
			add(t)
		}
	}
	films, shows := s.Titles.Films.likely(s.Settings.Languages, fillFilms), s.Titles.Shows.likely(s.Settings.Languages, fillShows)
	for i := range s.Titles.Films.Titles { // best known first; whether a label is true is what people cannot see for themselves
		if t := &s.Titles.Films.Titles[i]; t.UHD && slices.ContainsFunc(c.likely(t, 1, false), func(x model.Copy) bool { return slices.Contains(x.Tags, copies.TagUHD) }) {
			add(t)
		}
	}
	for i := range max(len(films), len(shows)) {
		if i < len(films) {
			add(films[i])
		}
		if i < len(shows) {
			add(shows[i])
		}
	}
	f.made, f.ends, f.next = s.Titles, now.Add(6*time.Hour), next
	f.mu.Lock()
	f.at.Known, f.at.Of = known, all
	f.mu.Unlock()
	return nil
}

// likely are the titles in one of these languages that are newest or best known, the two
// taken in turn.
func (w *Wall) likely(languages []string, most int) []*model.Title {
	ours := func(t *model.Title) bool {
		return slices.ContainsFunc(t.Langs, func(l string) bool { return slices.Contains(languages, l) })
	}
	var out []*model.Title
	taken := make([]bool, len(w.Titles))
	for i := 0; i < len(w.Titles) && len(out) < most; i++ {
		for _, by := range [...]Sort{ByNew, ByFame} {
			if at := w.orders[by][i]; !taken[at] && ours(&w.Titles[at]) {
				taken[at] = true
				out = append(out, &w.Titles[at])
			}
		}
	}
	return out[:min(len(out), most)]
}

// overlay adds what was ever told about single titles to the ones a list was made into, so
// that walls and the search know it too. Genres stay as the lists have them: they decide
// what a child may see, and the provider's own shelves are the safer word on that.
func (c *Catalog) overlay(ctx context.Context, titles []model.Title) {
	at := make(map[string]int, len(titles))
	for i := range titles {
		at[titles[i].Key] = i
	}
	err := c.cfg.Store.Titles(ctx, func(key string, body []byte) error {
		i, ok := at[key]
		if !ok {
			return nil
		}
		var d Detail
		if err := gob.NewDecoder(bytes.NewReader(body)).Decode(&d); err != nil {
			return nil // damaged: it is asked for again when somebody opens the page
		}
		t := &titles[i]
		was := *t
		*t = d.Over(was)
		t.Genres = was.Genres
		// Nothing has an id yet at this point, so the artwork goes by its reference.
		t.PosterRef, t.BackdropRef = cmp.Or(was.PosterRef, d.Poster), cmp.Or(d.Backdrop, was.BackdropRef)
		return nil
	})
	if err != nil && ctx.Err() == nil {
		c.log.Warn("catalog: saved details were not read", "err", err)
	}
}
