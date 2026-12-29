package catalog

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/origin"
)

// How long films and their copies run, for telling which copy is the film at all (copies/length.go).

const (
	lengthJobs = detailBurst // questions at once when somebody is waiting to press play
	lengthMost = 24          // copies of one film that are asked about
)

// Cuts is the shortest and the longest length that the table has for a film, in minutes; zeros when
// it has none.
func (c *Catalog) Cuts(t *model.Title) (least, most int) {
	table := c.cfg.Minutes
	if table == nil {
		table = origin.Minutes
	}
	return table(t.Kind, t.Year, append([]string{t.Name}, t.Aliases...)...)
}

// Seconds is how long a copy runs by what looked at it last, also where nothing else is known of it;
// 0 when nobody knows.
func (c *Catalog) Seconds(x *model.Copy) int {
	c.formats.mu.RLock()
	defer c.formats.mu.RUnlock()
	if f := c.formats.of[x.Source]; f != nil {
		return f.Seconds
	}
	return 0
}

// Lengths is what a film should run, and how the length of each of its copies goes with that, in
// their order.
func (c *Catalog) Lengths(t *model.Title) copies.Length {
	secs := make([]int, len(t.Copies))
	for i := range t.Copies {
		secs[i] = c.Seconds(&t.Copies[i])
	}
	least, most := c.Cuts(t)
	return copies.LengthOf(secs, least, most)
}

// measured is the facts of a record, also of one that says how long the file runs and nothing else.
func measured(info model.RawFilmInfo) *model.Facts {
	if info.Facts == nil && info.RuntimeSec > 0 {
		return &model.Facts{From: model.FromProvider, Seconds: info.RuntimeSec}
	}
	return info.Facts
}

// AskLengths asks for the records of the copies of a film whose length nobody knows, those in one of
// these languages first. It asks for records, never for a stream. With no time to wait it is a page that
// asks, which takes its turn behind whoever is waiting for something: opening page after page must not
// use up what may be asked of the provider. A press asks for them at once and waits a short while for the
// answers. What comes later is kept for the next time. An engine that makes one film of the copies it is
// asked about is not asked: the file says it when it is opened.
func (c *Catalog) AskLengths(ctx context.Context, t *model.Title, languages []string, wait time.Duration) {
	if t.Kind != model.Film || c.joins() {
		return
	}
	theirs := func(x model.Copy) int {
		if x.Lang == "" || slices.Contains(languages, x.Lang) {
			return 0
		}
		return 1
	}
	list := slices.SortedStableFunc(slices.Values(t.Copies), func(a, b model.Copy) int { return cmp.Compare(theirs(a), theirs(b)) })
	var unknown []model.SourceID
	for _, x := range list[:min(len(list), lengthMost)] {
		if c.Seconds(&x) == 0 {
			unknown = append(unknown, x.Source)
		}
	}
	d := &c.details
	var coming, mine []model.SourceID
	d.mu.Lock()
	for _, src := range unknown {
		until, rests := d.resting[string(src)]
		switch {
		case d.looking[src]: // somebody has asked already
			coming = append(coming, src)
		case d.timed[src] || rests && c.now().Before(until):
		default:
			mine = append(mine, src)
		}
	}
	if wait <= 0 {
		for _, src := range slices.Backward(mine) { // the queue takes the newest first
			if it := (look{t.Key, src}); !slices.Contains(d.later, it) {
				d.later = append(d.later, it)
			}
		}
		if n := len(d.later) - detailQueue; n > 0 {
			d.later = slices.Delete(d.later, 0, n)
		}
		d.pump()
		d.mu.Unlock()
		return
	}
	for _, src := range mine {
		d.looking[src] = true
		d.lookingAt[t.Key]++
		d.later = slices.DeleteFunc(d.later, func(l look) bool { return l.src == src })
	}
	d.mu.Unlock()
	coming = append(coming, mine...)
	// Few enough at once that a page somebody opens meanwhile does not wait long for its turn.
	jobs := make(chan model.SourceID, len(mine))
	for _, src := range mine {
		jobs <- src
	}
	close(jobs)
	for range min(len(mine), lengthJobs) {
		go func() {
			for src := range jobs {
				d.howLong(t.Key, src)
			}
		}()
	}
	if len(coming) == 0 {
		return
	}
	over := time.NewTimer(wait)
	defer over.Stop()
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for {
		d.mu.Lock()
		left := slices.ContainsFunc(coming, func(src model.SourceID) bool { return d.looking[src] })
		d.mu.Unlock()
		if !left {
			return
		}
		select {
		case <-tick.C:
		case <-over.C:
			return
		case <-ctx.Done():
			return
		}
	}
}

// howLong asks about one copy that was marked as being looked at.
func (d *details) howLong(key string, src model.SourceID) {
	ctx, cancel := context.WithTimeout(context.Background(), detailLimit)
	defer cancel()
	err := d.lookOnce(ctx, src)
	d.mu.Lock()
	delete(d.looking, src)
	if d.lookingAt[key]--; d.lookingAt[key] <= 0 {
		delete(d.lookingAt, key)
	}
	if err != nil {
		d.resting[string(src)] = d.c.now().Add(troubleRest)
	}
	d.mu.Unlock()
	if err != nil {
		d.c.log.Debug("catalog: the engine told nothing about a copy", "err", err)
	}
	d.c.cfg.Detailed(key)
}
