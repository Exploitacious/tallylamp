package catalog

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Exploitacious/tallylamp/internal/curate"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// People's choices go by the names of things, but what a copy was found to hold, which copy
// somebody picked, an adult's corrections and the file on the disk are kept by the number of its
// row, and an engine can give a row another one. Dispatcharr does it to a film whose copies it
// had joined and lists apart again (docs/DISPATCHARR.md, "Copies of a film"). So every reading of
// the lists looks for the rows that are gone among those that are new, by what stays the same: the
// listed name, the year and the kind of file. And when the engine says of a row that there is none, it
// is looked for at once, and the lists are read again as soon as that disturbs nobody.
//
// A name alone says little: in a real list of 51,387 shows 446 rows share theirs with another show, and
// every one of them has another year. So a row that the lists have already is never taken for one
// that is gone, nor one of another year. Where that leaves a doubt the row stays gone: a film that
// does not play is better than the wrong one, with somebody's place and file under it.

const (
	againSoon = 5 * time.Second  // one row that is gone is seldom the only one
	againRest = 30 * time.Minute // between two readings for this reason
	againLook = 20 * time.Second // how often it is looked whether the house is quiet
	deadFor   = 12 * time.Hour   // a row that is still gone after a reading is no reason for another one

	lostFor  = 60 * 24 * time.Hour // how long a row that is in no list may come back
	lostMost = 20_000

	partLost part = "lost/2"
)

// Finder may be implemented by the Lister: the films or shows the engine has under a listed name
// now, none being no error.
type Finder interface {
	Find(ctx context.Context, kind model.TitleKind, name string) ([]model.ListedRow, error)
}

var errNoFinder = errors.New("catalog: this engine cannot be asked where a row is")

type numbers struct {
	mu    sync.RWMutex
	now   map[model.SourceID]model.SourceID // rows that go by another number since the server started
	dead  map[model.SourceID]time.Time      // what the engine did not know, and when it was asked
	since time.Time                         // the lists are behind the engine since then; zero: they are not
	last  time.Time                         // when they were last read again for that

	said map[model.SourceID]said // which file a row means, as the engine last told (files.go)
}

// Now is the number a row goes by today: the one it was asked for with, unless the row was
// given another one since the server started.
func (c *Catalog) Now(src model.SourceID) model.SourceID {
	c.numbers.mu.RLock()
	defer c.numbers.mu.RUnlock()
	if to, ok := c.numbers.now[src]; ok {
		return to
	}
	return src
}

// Kept is the number that what is kept about a row goes by: the one in the lists, which can be
// behind the engine, and for a row that is in them under another number by now that one.
func (c *Catalog) Kept(src model.SourceID) model.SourceID {
	if _, ok := c.Current().KeyOf(src); ok {
		return src
	}
	return c.Now(src)
}

// Again is for a row that the engine no longer knows under the number it was asked for with. It
// says under which one the engine has the same row, if that can be told, and has the lists read
// again soon.
func (c *Catalog) Again(ctx context.Context, src, tried model.SourceID) (model.SourceID, bool) {
	if now := c.Now(src); now != tried {
		return now, true
	}
	now, err := c.find(ctx, src, tried)
	switch {
	case err == nil && now == tried:
		return "", false // the lists are right: it has the row, and no file behind it
	case err != nil:
		c.log.Debug("catalog: a row that is gone was not found again", "source", src, "err", err)
		c.outdated(src)
		return "", false
	}
	c.log.Info("catalog: a row goes by another number", "source", src, "now", now)
	c.outdated(src)
	c.numbers.add(map[model.SourceID]model.SourceID{src: now}) // what is kept by the number moves with the next reading
	return now, true
}

func (n *numbers) add(moves map[model.SourceID]model.SourceID) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.now == nil {
		n.now = map[model.SourceID]model.SourceID{}
	}
	for from, to := range n.now {
		if next, ok := moves[to]; ok {
			n.now[from] = next
		}
	}
	for from, to := range moves {
		n.now[from] = to
	}
	for _, to := range moves {
		delete(n.now, to) // it goes by its own number again
	}
	clear(n.said) // what was said goes by the numbers
}

func (c *Catalog) find(ctx context.Context, src, tried model.SourceID) (model.SourceID, error) {
	if strings.HasPrefix(string(src), "episode:") {
		return c.findEpisode(ctx, src, tried)
	}
	s := c.Current()
	x, ok := s.row(src)
	if !ok {
		if x, ok = s.row(tried); !ok {
			return "", ErrUnknown
		}
	}
	c.mu.Lock()
	f, ok := c.lister.(Finder)
	c.mu.Unlock()
	if !ok {
		return "", errNoFinder
	}
	kind, prefix := model.Film, "movie:"
	if strings.HasPrefix(string(src), "series:") {
		kind, prefix = model.Show, "series:"
	}
	rows, err := f.Find(ctx, kind, x.RawName)
	if err != nil {
		return "", err
	}
	var found []model.SourceID
	for _, r := range rows {
		to := model.SourceID(prefix + strconv.Itoa(r.ID))
		if to == tried {
			return tried, nil
		}
		if _, other := s.KeyOf(to); !other && curate.PlausibleYear(r.Year, c.now()) == x.Year {
			found = append(found, to)
		}
	}
	if len(found) != 1 {
		return "", fmt.Errorf("catalog: %d of %d rows of that name could be it: %w", len(found), len(rows), model.ErrGone)
	}
	return found[0], nil
}

// findEpisode asks for the show anew: only that says what its episodes go by.
func (c *Catalog) findEpisode(ctx context.Context, src, tried model.SourceID) (model.SourceID, error) {
	key, ok := c.EpisodeKey(tried)
	if !ok {
		return "", ErrUnknown
	}
	root, rest := Root(c.Current().Resolve(key))
	f, err := c.details.fly(root, true)
	if err != nil {
		return "", err
	}
	select {
	case <-f.done:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	if f.err != nil {
		return "", f.err
	}
	if now := c.Now(src); now != tried {
		return now, nil
	}
	for _, e := range f.detail.Episodes {
		if e.Key == root+rest && slices.ContainsFunc(e.Copies, func(x model.Copy) bool { return x.Source == tried }) {
			return tried, nil
		}
	}
	return "", model.ErrGone
}

// row is the copy a row of the film and show lists became.
func (s *Snapshot) row(src model.SourceID) (model.Copy, bool) {
	if key, ok := s.KeyOf(src); ok {
		if t, ok := s.Title(key); ok {
			if i := slices.IndexFunc(t.Copies, func(x model.Copy) bool { return x.Source == src }); i >= 0 {
				return t.Copies[i], true
			}
		}
	}
	return model.Copy{}, false
}

// ---- reading the lists again ----

// outdated notes that the engine did not know a row of the lists.
func (c *Catalog) outdated(src model.SourceID) {
	n, now := &c.numbers, c.now()
	n.mu.Lock()
	if at, ok := n.dead[src]; ok && now.Sub(at) < deadFor {
		n.mu.Unlock()
		return
	}
	if n.dead == nil || len(n.dead) > 1000 {
		n.dead = map[model.SourceID]time.Time{}
	}
	n.dead[src] = now
	if n.since.IsZero() {
		n.since = now
	}
	n.mu.Unlock()
	c.nudge()
}

// again says whether the film and show lists are to be read now because they are behind the
// engine, or when to ask next; 0 for not at all. Reading a large list keeps the engine busy, and the
// same engine may be sending somebody's picture: it waits until nobody watches or records.
func (c *Catalog) again() (now bool, wait time.Duration) {
	n, at := &c.numbers, c.now()
	n.mu.RLock()
	since, last := n.since, n.last
	n.mu.RUnlock()
	if since.IsZero() {
		return false, 0
	}
	due := since.Add(againSoon)
	if rested := last.Add(againRest); !last.IsZero() && rested.After(due) {
		due = rested
	}
	if left := due.Sub(at); left > 0 {
		return false, left
	}
	if c.cfg.Calm != nil && !c.cfg.Calm() {
		return false, againLook
	}
	n.mu.Lock()
	n.since, n.last = time.Time{}, at
	n.mu.Unlock()
	c.mu.Lock()
	c.reads[titleList].due = time.Time{}
	c.mu.Unlock()
	return true, 0
}

// caughtUp: the lists were read, whatever for.
func (n *numbers) caughtUp() {
	n.mu.Lock()
	n.since = time.Time{}
	n.mu.Unlock()
}

// ---- following rows from one reading to the next ----

// rowName is what stays the same when a row gets another number.
type rowName struct {
	Kind, Name, Ext string
	Year            int
}

// lostRow is a row that is in no list any more. It may come back under another number: a film
// whose copies were joined does with the engine's next refresh.
type lostRow struct {
	Is     rowName
	Source model.SourceID
	At     time.Time
}

// follow finds the rows that have another number than at the last reading, and moves what is
// kept by it. Two rows of one name and year cannot be told apart, so they are left alone.
func (c *Catalog) follow(ctx context.Context, rows *titleRows) (map[model.SourceID]model.SourceID, error) {
	lost, err := c.lostRows(ctx)
	if err != nil {
		return nil, err
	}
	listed := make(map[int]struct{}, len(rows.Films)+len(rows.Series)) // by rowID: there are hundreds of thousands
	for i := range rows.Films {
		listed[rows.Films[i].ID] = struct{}{}
	}
	for i := range rows.Series {
		listed[-rows.Series[i].ID] = struct{}{}
	}
	in := func(set map[int]struct{}, id int) bool { _, ok := set[id]; return ok }
	c.numbers.mu.Lock()
	maps.DeleteFunc(c.numbers.now, func(from, _ model.SourceID) bool { return in(listed, rowID(from)) }) // the lists have the last word
	c.numbers.mu.Unlock()
	still := slices.DeleteFunc(slices.Clone(lost), func(r lostRow) bool { return in(listed, rowID(r.Source)) || c.now().Sub(r.At) > lostFor })
	had := map[int]struct{}{}
	if old := c.Current().Titles; !old.Partial {
		had = make(map[int]struct{}, len(listed))
		for i := range old.All {
			t := &old.All[i]
			for _, x := range t.Copies {
				id := rowID(x.Source)
				had[id] = struct{}{}
				if !in(listed, id) {
					still = append(still, lostRow{rowName{string(t.Kind), x.RawName, x.Ext, x.Year}, x.Source, c.now()})
				}
			}
		}
	}
	if len(still) == 0 && len(lost) == 0 {
		return nil, nil
	}
	fresh := map[rowName][]model.SourceID{}
	for i := range rows.Films {
		if x := &rows.Films[i]; !in(had, x.ID) {
			n := rowName{string(model.Film), x.Name, x.Ext, curate.PlausibleYear(x.Year, c.now())}
			fresh[n] = append(fresh[n], model.SourceID("movie:"+strconv.Itoa(x.ID)))
		}
	}
	for i := range rows.Series {
		if x := &rows.Series[i]; !in(had, -x.ID) {
			n := rowName{string(model.Show), x.Name, "", curate.ShowYear(x, c.now())}
			fresh[n] = append(fresh[n], model.SourceID("series:"+strconv.Itoa(x.ID)))
		}
	}
	alike := map[rowName]int{}
	for _, r := range still {
		alike[r.Is]++
	}
	moves := map[model.SourceID]model.SourceID{}
	still = slices.DeleteFunc(still, func(r lostRow) bool {
		to := fresh[r.Is]
		if len(to) != 1 || alike[r.Is] != 1 {
			return false
		}
		moves[r.Source] = to[0]
		return true
	})
	if err := c.move(ctx, moves); err != nil {
		return nil, err
	}
	if n := len(still) - lostMost; n > 0 {
		still = still[n:] // the latest are at the end
	}
	body, err := pack(still)
	if err == nil {
		err = c.cfg.Store.SavePart(ctx, string(partLost), body)
	}
	if err != nil {
		return nil, fmt.Errorf("catalog: keeping the rows that are gone: %w", err)
	}
	return moves, nil
}

func (c *Catalog) lostRows(ctx context.Context) ([]lostRow, error) {
	body, _, err := c.cfg.Store.LoadPart(ctx, string(partLost))
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("catalog: reading the rows that are gone: %w", err)
	}
	var out []lostRow
	if err := unpack(body, &out); err != nil {
		c.log.Warn("catalog: what is known about rows that are gone is damaged", "err", err) // it begins anew
		return nil, nil
	}
	return out, nil
}

// rowID is the number of a film's row, that of a show's below zero, and 0 for all others.
func rowID(src model.SourceID) int {
	kind, rest, _ := strings.Cut(string(src), ":")
	id, _ := strconv.Atoi(rest) // the curator made it of a number
	switch kind {
	case "movie":
		return id
	case "series":
		return -id
	}
	return 0
}

// move takes everything that is kept by the number of a row to its new one.
func (c *Catalog) move(ctx context.Context, moves map[model.SourceID]model.SourceID) error {
	if len(moves) == 0 {
		return nil
	}
	if err := c.cfg.Store.Renumber(ctx, moves); err != nil {
		return fmt.Errorf("catalog: following rows with another number: %w", err)
	}
	c.numbers.add(moves)
	f := &c.formats
	f.mu.Lock()
	for from, to := range moves {
		if x, ok := f.of[from]; ok {
			if f.of[to] == nil { // else what is known about it already stays, as in the store
				f.of[to] = x
			}
			delete(f.of, from)
		}
	}
	f.rev++
	f.mu.Unlock()
	if err := c.moveShows(ctx, moves); err != nil {
		return err
	}
	if c.cfg.Moved != nil {
		c.cfg.Moved(moves)
	}
	c.log.Info("catalog: rows with another number were followed", "rows", len(moves))
	return nil
}

// moveShows tells the saved episodes of a show which row they came with.
func (c *Catalog) moveShows(ctx context.Context, moves map[model.SourceID]model.SourceID) error {
	keys := map[string]bool{}
	for from := range moves {
		if strings.HasPrefix(string(from), "series:") {
			if key, ok := c.Current().KeyOf(from); ok {
				keys[key] = true
			}
		}
	}
	if len(keys) == 0 {
		return nil
	}
	known, err := c.cfg.Store.TitlesKnown(ctx)
	if err != nil {
		return fmt.Errorf("catalog: reading which shows are known: %w", err)
	}
	for key := range keys {
		if _, ok := known[key]; !ok {
			continue
		}
		c.details.mu.Lock()
		if e := c.details.mem[key]; e != nil {
			c.details.order.Remove(e)
			delete(c.details.mem, key)
		}
		c.details.mu.Unlock()
		if d, ok := c.Detail(ctx, key); ok { // it is read with the new numbers
			if err := c.details.store(ctx, d); err != nil {
				return fmt.Errorf("catalog: keeping the episodes of a show: %w", err)
			}
		}
	}
	return nil
}

// moveEpisodes follows the episodes of a show from one answer to the next: the same episode
// of the same row, in the same kind of file.
func (c *Catalog) moveEpisodes(ctx context.Context, was, is *Detail) error {
	had, has := map[model.SourceID]bool{}, map[model.SourceID]bool{}
	for i := range was.Episodes {
		for _, x := range was.Episodes[i].Copies {
			had[x.Source] = true
		}
	}
	at := map[string][]model.Copy{}
	for i := range is.Episodes {
		at[is.Episodes[i].Key] = is.Episodes[i].Copies
		for _, x := range is.Episodes[i].Copies {
			has[x.Source] = true
		}
	}
	moves := map[model.SourceID]model.SourceID{}
	for i := range was.Episodes {
		for _, x := range was.Episodes[i].Copies {
			if has[x.Source] {
				continue
			}
			same := slices.DeleteFunc(slices.Clone(at[was.Episodes[i].Key]), func(y model.Copy) bool {
				return had[y.Source] || c.Now(x.Of) != c.Now(y.Of) || x.Ext != y.Ext
			})
			if len(same) == 1 {
				moves[x.Source] = same[0].Source
			}
		}
	}
	return c.move(ctx, moves)
}
