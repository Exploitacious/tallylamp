package catalog

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/curate"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// An engine that has joined the entries of two files keeps one number for both and hands out the first of
// them, whichever was meant (docs/DISPATCHARR.md, "Which file plays"). So a row's file is named with the
// provider's own number, which stays over the engine's refreshes. It is found by the name the row is listed
// under, and kept beside the row.

const (
	fileFresh = 5 * time.Minute  // what the engine said about a row's file stands this long
	fileAway  = 10 * time.Second // and only this long where the file is under another row's number: a refresh takes it from there
	fileWait  = time.Second      // for its answer, and once more for looking elsewhere: then it plays as before
	fileSlow  = 5 * time.Second  // the same for a question about a file, which nobody waits to see
	fileRest  = time.Minute      // and so long after it could not say
	fileLooks = 8                // other rows looked into for a file that is not under its own number
)

// Filer may be implemented by the Lister: the files the engine holds under the number of a film, or of an
// episode of the show in row show, what plays unnamed first. model.ErrGone: it has nothing under the number.
type Filer interface {
	Files(ctx context.Context, src, show model.SourceID) ([]model.File, error)
}

// fileRow is what the file of a row is told by.
type fileRow struct {
	at      model.SourceID // the row as it is kept
	name    string         // as listed; "" when nobody knows
	ext     string
	year    int
	show    model.SourceID // of an episode: the show's row it came with
	stream  int            // the provider's number, kept since it was told
	episode bool
	others  []model.Copy // the other rows of the same film or episode
}

type said struct {
	which  model.Which
	until  time.Time
	silent bool // the engine could not say
}

// File says how to open the file that a row means. When the engine cannot say, it is the row's own number,
// as before. model.ErrGone: the engine has other files under it, and this one nowhere.
func (c *Catalog) File(ctx context.Context, src model.SourceID) (model.Which, error) {
	return c.file(ctx, src, fileWait)
}

// AboutFile is File for a question about the file rather than an opening of it. Nobody waits to see it, so
// the engine gets the time it takes: a slow list of files must not cost a page what there is to know.
func (c *Catalog) AboutFile(ctx context.Context, src model.SourceID) (model.Which, error) {
	return c.file(ctx, src, fileSlow)
}

// HeldFile is for a copy in the house that is of the file with the number here: it says what such a copy of
// the row has to be of (model.Which.Of). One of the very file that was kept needs no asking.
func (c *Catalog) HeldFile(ctx context.Context, src model.SourceID, here int) int {
	if here > 0 && c.fileRow(ctx, src).stream == here {
		return here
	}
	w, err := c.File(ctx, src)
	if err != nil {
		return model.UnsureFile // the engine has other files where it was, so this copy may be of one of those
	}
	return w.Of()
}

func (c *Catalog) file(ctx context.Context, src model.SourceID, wait time.Duration) (model.Which, error) {
	n := &c.numbers
	n.mu.RLock()
	last, ok := n.said[src]
	n.mu.RUnlock()
	// That it did not answer in a second says nothing to whoever can wait longer.
	if ok && c.now().Before(last.until) && (!last.silent || wait == fileWait) {
		last.which.Before = true
		return last.which, nil
	}
	c.mu.Lock()
	l, can := c.lister.(Filer)
	c.mu.Unlock()
	as := model.Which{At: c.Now(src)}
	if !can {
		return as, nil
	}
	r := c.fileRow(ctx, src)
	as.Stream = r.stream
	if r.name == "" || r.episode && r.show == "" {
		as.Unsure = r.stream == 0
		return as, nil
	}
	ask, cancel := context.WithTimeout(ctx, wait)
	files, err := l.Files(ask, as.At, r.show)
	cancel()
	gone := errors.Is(err, model.ErrGone)
	if err != nil && !gone {
		if errors.Is(err, errors.ErrUnsupported) {
			return as, nil // it never says: what it hands out is taken for the row's, as before there was this to ask
		}
		as.Unsure = r.stream == 0
		if ctx.Err() == nil {
			c.log.Debug("catalog: the engine did not say which files it has", "err", err)
			c.say(src, said{which: as, silent: true}, fileRest)
		}
		return as, nil
	}
	found := as
	stream, sure := pick(files, &r)
	if stream == 0 && len(files) == 1 && files[0].Name == "" {
		stream, sure = files[0].Stream, true // the only one there is, and nothing to tell it by
	}
	if stream == 0 {
		if w, s, ok := c.elsewhere(ctx, l, &r, as.At, wait); ok {
			found, stream, sure = w, w.Stream, s
			if _, listed := c.Current().KeyOf(w.At); !listed && !r.episode {
				c.outdated(src)
				if gone {
					c.log.Info("catalog: a row goes by another number", "source", src, "now", w.At)
					n.add(map[model.SourceID]model.SourceID{src: w.At}) // as Again does
				}
			}
		} else {
			switch {
			case gone:
				return as, nil // the opening says it is not there
			case r.stream > 0 && len(files) > 0:
				c.outdated(src)
				return as, fmt.Errorf("catalog: the engine has other files under this number: %w", model.ErrGone)
			case len(files) == 1:
				found.Stream = files[0].Stream // the only one there is, and not sure enough to keep
			default:
				found.Stream, found.Other, found.Unsure = 0, len(files) > 1, len(files) > 1
			}
		}
	} else {
		found.Other = files[0].Stream != stream
	}
	if stream > 0 {
		found.Stream, found.Unsure = stream, !sure // two files of one name: the first plays, and whose it is stays open
		if sure && stream != r.stream {
			if err := c.cfg.Store.KeepFile(ctx, r.at, r.name, stream); err != nil && ctx.Err() == nil {
				c.log.Error("catalog: which file a row means was not saved", "err", err)
			}
		}
	}
	stands := fileFresh
	if found.At != r.at {
		stands = fileAway // named there after the engine took the file back, the first of that entry plays instead
	}
	c.say(src, said{which: found}, stands)
	return found, nil
}

// say keeps an answer about a row's file for a while.
func (c *Catalog) say(src model.SourceID, answer said, stands time.Duration) {
	n := &c.numbers
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.said == nil || len(n.said) > 1000 {
		n.said = map[model.SourceID]said{}
	}
	answer.until = c.now().Add(stands)
	n.said[src] = answer
}

// FileAgain is for a file that the engine did not have where File said. What was said is asked anew, and
// failing that the row is looked for by its name (Again).
func (c *Catalog) FileAgain(ctx context.Context, src model.SourceID, tried model.Which) (model.Which, bool) {
	c.numbers.mu.Lock()
	delete(c.numbers.said, src)
	c.numbers.mu.Unlock()
	if tried.Before {
		if w, err := c.File(ctx, src); err == nil && (w.At != tried.At || w.Stream != tried.Stream) {
			return w, true
		}
	}
	if _, ok := c.Again(ctx, src, tried.At); !ok {
		return model.Which{}, false
	}
	w, err := c.File(ctx, src)
	return w, err == nil
}

// pick is the row's file among those under one number: by the provider's number, else by the name the row is
// listed under, with the kind of file between two of one name. 0: none of them is it. sure: worth keeping.
func pick(files []model.File, r *fileRow) (stream int, sure bool) {
	if r.stream > 0 && slices.ContainsFunc(files, func(f model.File) bool { return f.Stream == r.stream }) {
		return r.stream, true
	}
	// The lists can have the language behind the name, which the file's own name has not.
	tagged := func(name string) bool {
		rest, ok := strings.CutPrefix(r.name, name+" ")
		rest = strings.TrimLeft(rest, " ") // the engine's own name can end in a blank, which the file's lost
		return ok && len(rest) == len("[EN]") && rest[0] == '[' && rest[3] == ']'
	}
	for _, is := range []func(string) bool{func(name string) bool { return name == r.name }, tagged} {
		var named []model.File
		for _, f := range files {
			if f.Name != "" && is(f.Name) {
				named = append(named, f)
			}
		}
		if alike := slices.DeleteFunc(slices.Clone(named), func(f model.File) bool { return f.Ext != r.ext }); len(alike) > 0 {
			named = alike
		}
		if len(named) > 0 {
			return named[0].Stream, len(named) == 1
		}
	}
	return 0, false
}

// elsewhere looks for a file that is not under its row's number: under those of the other rows of its film or
// episode, and for a film under those the engine lists by its name. Entries of one film get joined, and are
// there again under new numbers after a refresh.
func (c *Catalog) elsewhere(ctx context.Context, l Filer, r *fileRow, not model.SourceID, wait time.Duration) (w model.Which, sure, ok bool) {
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	try := func(at, show model.SourceID, another bool) bool {
		if at == not || ctx.Err() != nil {
			return false
		}
		files, err := l.Files(ctx, at, show)
		if err != nil {
			return false
		}
		stream, s := pick(files, r)
		// Another row's entry of one file has that row's own, which can be named like this one: episodes are,
		// "Pilot" and the like. There a name alone says nothing, nor where the row's number is known.
		if stream == 0 || another && len(files) < 2 && stream != r.stream && (r.episode || r.stream > 0) {
			return false
		}
		w, sure = model.Which{At: at, Stream: stream}, s
		return true
	}
	for _, x := range r.others[:min(len(r.others), fileLooks)] {
		if try(c.Now(x.Source), c.Now(x.Of), true) {
			return w, sure, true
		}
	}
	f, can := l.(Finder)
	if !can || r.episode {
		return w, false, false
	}
	rows, err := f.Find(ctx, model.Film, r.name)
	if err != nil {
		return w, false, false
	}
	for _, x := range rows {
		// A name alone is taken only with the same year, as in find. Another year's movie of the name only
		// for the very number of the file.
		same := curate.PlausibleYear(x.Year, c.now()) == r.year
		if (same || r.stream > 0) && try(model.SourceID("movie:"+strconv.Itoa(x.ID)), "", false) && (same || w.Stream == r.stream) {
			return w, sure, true
		}
	}
	return model.Which{}, false, false
}

// fileRow reads what is known about a row: from the lists, or for a show's episode from what was last
// told about the show, and from what was kept for one that is in neither.
func (c *Catalog) fileRow(ctx context.Context, src model.SourceID) fileRow {
	r := fileRow{at: c.Kept(src), episode: strings.HasPrefix(string(src), "episode:")}
	var copies []model.Copy
	if r.episode {
		key, ok := c.EpisodeKey(src)
		if !ok {
			key, ok = c.EpisodeKey(r.at)
		}
		if ok {
			root, rest := Root(c.Current().Resolve(key))
			if d, ok := c.Detail(ctx, root); ok {
				for _, e := range d.Episodes {
					if e.Key == root+rest {
						copies = e.Copies
					}
				}
			}
		}
	} else {
		if _, ok := c.Current().KeyOf(r.at); !ok {
			r.at = c.listedAs(r.at)
		}
		if key, ok := c.Current().KeyOf(r.at); ok {
			if t, ok := c.Current().Title(key); ok {
				copies = t.Copies
			}
		}
	}
	for _, x := range copies {
		if x.Source == r.at || x.Source == src {
			r.name, r.ext, r.year = x.RawName, x.Ext, x.Year
			if x.Of != "" {
				r.show = c.Now(x.Of)
			}
		} else {
			r.others = append(r.others, x)
		}
	}
	name, stream, err := c.cfg.Store.KeptFile(ctx, r.at)
	switch {
	case err == nil && (r.name == "" || r.name == name): // a row that was renamed may mean another file
		r.name, r.stream = name, stream
	case err != nil && !errors.Is(err, store.ErrNotFound) && ctx.Err() == nil:
		c.log.Warn("catalog: which file a row means was not read", "err", err)
	}
	return r
}

// listedAs is the row of the lists that has been given this number since they were read.
func (c *Catalog) listedAs(src model.SourceID) model.SourceID {
	c.numbers.mu.RLock()
	defer c.numbers.mu.RUnlock()
	for from, to := range c.numbers.now {
		if to == src {
			return from
		}
	}
	return src
}
