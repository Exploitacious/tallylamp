package catalog

import (
	"context"
	"errors"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/guide"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
)

const (
	liveEvery   = 5 * time.Minute
	guideEvery  = 4 * time.Hour
	titlesEvery = 6 * time.Hour
	// ageEvery is how long a build stands when the rows have not moved: games end
	// and days change without the provider doing anything.
	ageEvery = 30 * time.Minute
)

func (c *Catalog) every(l feed) time.Duration {
	set, def := c.cfg.LiveEvery, liveEvery
	switch l {
	case guideList:
		set, def = c.cfg.GuideEvery, guideEvery
	case titleList:
		set, def = c.cfg.TitlesEvery, titlesEvery
	}
	if set > 0 {
		return set
	}
	return def
}

// Run keeps the catalog fresh until ctx ends. One list is read at a time, except
// on the very first run, where the guide and the household's own films come in
// side by side.
func (c *Catalog) Run(ctx context.Context) {
	c.recall(ctx)
	filled := make(chan struct{})
	go func() {
		defer close(filled)
		c.fill(ctx)
	}()
	go c.reindex(ctx)
	defer func() { <-filled }()
	for ctx.Err() == nil {
		c.mu.Lock()
		lister, changed, rebuild, extra := c.lister, c.wait, c.rebuild, c.pending
		c.rebuild, c.pending = false, nil
		what := liveList
		for l := range lists {
			if c.reads[l].due.Before(c.reads[what].due) {
				what = l
			}
		}
		due := c.reads[what].due
		c.mu.Unlock()

		if extra != nil {
			c.takePending(ctx, extra)
		}
		if rebuild {
			c.remake(ctx)
			continue
		}
		pause := due.Sub(c.now())
		if lister == nil {
			pause = time.Hour // nothing to read; a kick ends the wait
		} else if now, wait := c.again(); now {
			continue
		} else if wait > 0 {
			pause = min(pause, wait)
		}
		if pause > 0 {
			t := time.NewTimer(pause)
			select {
			case <-ctx.Done():
			case <-c.kick:
			case <-t.C:
			}
			t.Stop()
			continue
		}

		// A new engine ends the reading of the old one.
		jobCtx, cancel := context.WithTimeout(ctx, readLimit)
		go func() {
			select {
			case <-changed:
				cancel()
			case <-jobCtx.Done():
			}
		}()
		c.read(jobCtx, lister, what)
		cancel()
	}
}

func (c *Catalog) read(ctx context.Context, l model.Lister, what feed) {
	c.mu.Lock()
	first := c.reads[titleList].good.IsZero() && what != liveList
	c.mu.Unlock()
	switch {
	case what == liveList:
		c.setStage("Reading the channels")
		c.done(ctx, liveList, c.readLive(ctx, l))
	case first:
		c.begin(ctx, l)
	case what == guideList:
		g, err := readGuide(ctx, l)
		c.done(ctx, guideList, c.takeGuide(ctx, g, err))
	default:
		c.setStage("Reading every movie and show")
		c.done(ctx, titleList, c.readTitles(ctx, l))
	}
	c.setStage("")
}

// done records how a reading went and plans the next one.
func (c *Catalog) done(ctx context.Context, l feed, err error) {
	if err != nil && ctx.Err() != nil && !errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return // stopped, or the engine was changed: not the list's fault
	}
	now := c.now()
	every := c.every(l)
	if l == guideList {
		every = guidePause(c.own, now, every)
	}
	c.mu.Lock()
	r := &c.reads[l]
	before := r.problem
	switch {
	case err == nil:
		r.good, r.fails, r.short, r.problem = now, 0, 0, ""
	case errors.Is(err, errShort):
		r.short++
		r.fails++
		r.problem = say(l, err)
	default:
		r.fails++
		r.problem = say(l, err)
	}
	wait := every
	if r.fails > 0 && !errors.Is(err, model.ErrTooLarge) { // a list without end is not read again and again
		wait = min(every, 30*time.Second<<min(r.fails-1, 10))
	}
	r.due = now.Add(wait*9/10 + rand.N(wait/5+1))
	if l == titleList && err == nil {
		c.numbers.caughtUp()
	}
	c.first = c.reads[liveList].good.IsZero() || c.reads[titleList].good.IsZero()
	changed := before != r.problem
	c.mu.Unlock()
	if err != nil {
		// Upstream errors carry no address; anything else is ours.
		c.log.Warn("catalog: a list was not read", "list", [lists]string{"live", "guide", "titles"}[l], "err", err, "next", wait.Round(time.Second))
	}
	if changed {
		c.cfg.Changed(Change{})
	}
}

// ---- the live rows ----

func (c *Catalog) readLive(ctx context.Context, l model.Lister) error {
	rows, err := readLive(ctx, l)
	if err != nil {
		return err
	}
	if c.tooShort(liveList, len(c.live.Rows), len(rows.Rows)) {
		return errShort
	}
	h := hashOf(rows)
	c.mu.Lock()
	r := &c.reads[liveList]
	same := r.hash == h && c.last != nil && c.now().Sub(c.built) < ageEvery
	r.hash = h
	c.mu.Unlock()
	c.live = rows
	if same {
		return nil
	}
	if err := c.build(ctx, nil, false, Change{Live: true}); err != nil {
		return err
	}
	return c.save(ctx, partLive, c.now())
}

// tooShort reports a list that lost most of its rows, unless it has done so a few
// times now.
func (c *Catalog) tooShort(l feed, was, is int) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return fell(was, is) && c.reads[l].short < believe-1
}

// ---- the guide ----

func (c *Catalog) takeGuide(ctx context.Context, g *guide.Guide, err error) error {
	if err != nil {
		return err
	}
	if c.tooShort(guideList, c.own.Stats().Programs, g.Stats().Programs) {
		return errShort
	}
	c.own = guide.Carry(c.own, g, c.now(), c.keptSince())
	c.republish(Change{Guide: true})
	return c.save(ctx, partGuide, c.now())
}

// Programs that have been on are kept for as long as the archive of their channel reaches,
// for catch-up to pick from, and for a day where there is none: what was that last night?
const (
	keptLeast = 24 * time.Hour
	keptMost  = 7 * 24 * time.Hour
)

// keptSince is from when on the programs of a listed channel are kept.
func (c *Catalog) keptSince() func(id string) time.Time {
	reach := map[string]time.Duration{}
	for i := range c.Current().Live.Channels {
		ch := &c.Current().Live.Channels[i]
		for _, id := range ch.EPGIDs {
			reach[id] = max(reach[id], time.Duration(ch.Catchup)*24*time.Hour)
		}
	}
	now := c.now()
	return func(id string) time.Time { return now.Add(-min(max(reach[id], keptLeast), keptMost)) }
}

// ---- films and shows ----

func (c *Catalog) readTitles(ctx context.Context, l model.Lister) error {
	rows, err := readTitles(ctx, l)
	if err != nil {
		return err
	}
	c.mu.Lock()
	was := c.health
	c.mu.Unlock()
	if old := c.Current().Titles; !old.Partial && (c.tooShort(titleList, was.FilmRows, len(rows.Films)) || c.tooShort(titleList, was.SeriesRows, len(rows.Series))) {
		return errShort
	}
	if err := c.build(ctx, &rows, false, Change{Titles: true}); err != nil {
		return err
	}
	err = c.saveTitles(ctx, &rows, c.now())
	settle()
	return err
}

// begin is the first run once the channels are there: the guide and the
// household's own languages come in together, then everything else.
func (c *Catalog) begin(ctx context.Context, l model.Lister) {
	c.setStage("Reading the guide and your movies")
	c.mu.Lock()
	wantGuide := !c.reads[guideList].due.After(c.now())
	c.mu.Unlock()
	type listing struct {
		g   *guide.Guide
		err error
	}
	var guides chan listing
	if wantGuide {
		guides = make(chan listing, 1)
		go func() {
			g, err := readGuide(ctx, l)
			guides <- listing{g, err}
		}()
	}
	var parts chan *titleRows
	if len(c.Current().Titles.All) == 0 {
		parts = make(chan *titleRows)
		go func() {
			defer close(parts)
			c.readOwn(ctx, l, parts)
		}()
	}
	for guides != nil || parts != nil {
		select {
		case x := <-guides:
			guides = nil
			c.done(ctx, guideList, c.takeGuide(ctx, x.g, x.err))
		case rows, ok := <-parts:
			if !ok {
				parts = nil
				continue
			}
			if err := c.build(ctx, rows, true, Change{Titles: true}); err != nil {
				c.log.Warn("catalog: the first movies were not sorted", "err", err)
			}
		}
	}
	if ctx.Err() != nil {
		return
	}
	c.setStage("Reading every movie and show")
	c.done(ctx, titleList, c.readTitles(ctx, l))
}

// readOwn reads the categories in the household's languages and sends what it has
// after the newest ones and again at the end. Trouble here only means that the
// whole list, which comes next, brings them.
func (c *Catalog) readOwn(ctx context.Context, l model.Lister, out chan<- *titleRows) {
	set, err := c.cfg.Settings(ctx)
	if err != nil {
		c.log.Warn("catalog: reading the household's settings", "err", err)
		return
	}
	var rows titleRows
	var sum load
	if rows.FilmCategories, err = l.FilmCategories(ctx); err == nil {
		rows.SeriesCategories, err = l.SeriesCategories(ctx)
	}
	if err != nil {
		c.log.Warn("catalog: the movie categories were not read", "err", err)
		return
	}
	films, shows := ownCategories(rows.FilmCategories, set.Languages), ownCategories(rows.SeriesCategories, set.Languages)
	seen := map[int]bool{}
	send := func() bool {
		part := rows
		part.Films, part.Series = slices.Clone(rows.Films), slices.Clone(rows.Series)
		select {
		case out <- &part:
			return true
		case <-ctx.Done():
			return false
		}
	}
	const soon = 3 // categories of each kind before something is shown
	for i := range max(len(films), len(shows)) {
		if i < len(films) {
			err = l.Films(ctx, films[i], func(r model.RawFilm) error {
				if !seen[r.ID] {
					seen[r.ID] = true
					rows.Films = append(rows.Films, r)
				}
				return sum.film(&r)
			})
		}
		if err == nil && i < len(shows) {
			err = l.Series(ctx, shows[i], func(r model.RawSeries) error {
				if !seen[-r.ID] {
					seen[-r.ID] = true
					rows.Series = append(rows.Series, r)
				}
				return sum.series(&r)
			})
		}
		if err != nil {
			c.log.Warn("catalog: a movie category was not read", "err", err)
			if errors.Is(err, model.ErrTooLarge) {
				return // nothing of it is used
			}
			break
		}
		if i == soon-1 && !send() {
			return
		}
	}
	if len(rows.Films)+len(rows.Series) > 0 {
		send()
	}
}

// ---- settings and corrections ----

// remake builds again from what was read before.
func (c *Catalog) remake(ctx context.Context) {
	if len(c.live.Rows) == 0 {
		return // nothing was ever read; the first reading takes the new settings
	}
	set, err := c.cfg.Settings(ctx)
	if err != nil {
		c.log.Error("catalog: reading the household's settings", "err", err)
		return
	}
	old := c.Current().Settings
	if !slices.Equal(old.Countries, set.Countries) || old.Market != set.Market {
		c.mu.Lock()
		c.renumber = true
		c.mu.Unlock()
	}
	fixes, err := c.cfg.Store.Regroups(ctx)
	if err != nil {
		c.log.Error("catalog: reading corrections", "err", err)
		return
	}
	var rows *titleRows
	if c.last != nil && len(c.last.Titles) > 0 && (!slices.Equal(old.Languages, set.Languages) || !slices.Equal(titleFixes(fixes), c.fixes)) {
		rows, err = c.loadRows(ctx)
		if err != nil {
			// They were never saved, or the copy is damaged: read them again.
			c.log.Warn("catalog: the saved movie rows are not usable, reading them again", "err", err)
			c.mu.Lock()
			c.reads[titleList].due = time.Time{}
			c.mu.Unlock()
		}
	}
	if err := c.build(ctx, rows, false, Change{Live: true, Titles: rows != nil}); err != nil {
		c.log.Error("catalog: building again", "err", err)
		return
	}
	c.mu.Lock()
	reads := c.reads
	c.mu.Unlock()
	err = c.save(ctx, partLive, reads[liveList].good)
	if rows != nil {
		err = errors.Join(err, c.save(ctx, partTitles, reads[titleList].good))
		settle()
	}
	if err != nil {
		c.log.Error("catalog: saving", "err", err)
	}
}

// titleFixes are the corrections that concern films and shows.
func titleFixes(all []store.Regroup) []store.Regroup {
	return slices.DeleteFunc(slices.Clone(all), func(r store.Regroup) bool { return strings.HasPrefix(string(r.Source), "live:") })
}
