package catalog

import (
	"bytes"
	"compress/flate"
	"context"
	"encoding/binary"
	"encoding/gob"
	"errors"
	"fmt"
	"io"
	"slices"
	"sync"
	"time"

	"github.com/Exploitacious/tallylamp/internal/curate"
	"github.com/Exploitacious/tallylamp/internal/guide"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// The catalog is saved in parts, because the live rows change every few minutes
// and the films a few times a day. A name carries the version of its format: a
// part this build does not know is as good as none.
type part string

const (
	partLive   part = "live/1"
	partGuide  part = "guide/2" // the provider's
	partExtra  part = "extra/1" // the extra guides, and which channel follows what in them
	partTitles part = "titles/4"
	partRows   part = "rows/1" // the film and show rows themselves, for building again
)

type savedLive struct {
	Rows    liveRows
	Out     curate.Output // without titles and without what can be told from the rest
	Numbers map[string]int
	Read    time.Time
	Zone    string // days and event keys were made in it
}

type savedTitles struct {
	Collections []curate.Collection
	Health      curate.Health
	Read        time.Time
	Fixes       []store.Regroup
	Languages   []string
	// Numbers are the titles' TMDB numbers by key. They ride here because the titles have a format
	// of their own, which an older build's saved part must still be read by.
	Numbers map[string]string
}

// save writes one part. read is when its list was read.
func (c *Catalog) save(ctx context.Context, p part, read time.Time) error {
	var body []byte
	var err error
	switch p {
	case partLive:
		o := curate.Output{Channels: c.last.Channels, Dividers: c.last.Dividers, Events: c.last.Events, Teams: c.last.Teams, Markets: c.last.Markets,
			Aliases: c.last.Aliases, Health: c.last.Health}
		body, err = pack(savedLive{Rows: c.live, Out: o, Numbers: c.last.Next.Numbers, Read: read, Zone: c.Current().Settings.Zone.String()})
	case partGuide:
		var raw []byte
		if raw, err = c.own.MarshalBinary(); err == nil {
			stamp := binary.BigEndian.AppendUint64(nil, uint64(read.Unix()))
			body, err = deflate(append(stamp, raw...))
		}
	case partExtra:
		body, err = packExtra(c.extra)
	case partTitles:
		head := savedTitles{Collections: c.last.Collections, Health: c.last.Health, Read: read, Fixes: c.fixes, Languages: c.Current().Settings.Languages,
			Numbers: map[string]string{}}
		for i := range c.last.Titles {
			if t := &c.last.Titles[i]; t.TMDB != "" {
				head.Numbers[t.Key] = t.TMDB
			}
		}
		body, err = packAll(head, c.last.Titles, packTitles)
	}
	if err != nil {
		return fmt.Errorf("catalog: saving %s: %w", p, err)
	}
	return c.cfg.Store.SavePart(ctx, string(p), body)
}

func (c *Catalog) saveTitles(ctx context.Context, rows *titleRows, read time.Time) error {
	head := [2][]model.RawCategory{rows.FilmCategories, rows.SeriesCategories}
	films, err := packAll(head, rows.Films, packGob)
	if err != nil {
		return fmt.Errorf("catalog: saving rows: %w", err)
	}
	series, err := packAll(0, rows.Series, packGob)
	if err != nil {
		return fmt.Errorf("catalog: saving rows: %w", err)
	}
	body := binary.BigEndian.AppendUint64(make([]byte, 0, 8+len(films)+len(series)), uint64(len(films)))
	if err := c.cfg.Store.SavePart(ctx, string(partRows), append(append(body, films...), series...)); err != nil {
		return err
	}
	return c.save(ctx, partTitles, read)
}

// loadRows reads the film and show rows back.
func (c *Catalog) loadRows(ctx context.Context) (*titleRows, error) {
	body, _, err := c.cfg.Store.LoadPart(ctx, string(partRows))
	if err != nil {
		return nil, err
	}
	if len(body) < 8 || binary.BigEndian.Uint64(body) > uint64(len(body)-8) {
		return nil, errDamaged
	}
	n := binary.BigEndian.Uint64(body)
	var out titleRows
	head, films, err := unpackAll[[2][]model.RawCategory](body[8:8+n], unpackGob[model.RawFilm])
	if err != nil {
		return nil, err
	}
	_, series, err := unpackAll[int](body[8+n:], unpackGob[model.RawSeries])
	if err != nil {
		return nil, err
	}
	out.FilmCategories, out.SeriesCategories, out.Films, out.Series = head[0], head[1], films, series
	return &out, nil
}

// restore reads the saved catalog and publishes it. The channels come first, then
// the guide and the films side by side.
func (c *Catalog) restore(ctx context.Context, set Settings) {
	began := time.Now()
	load := func(p part) []byte {
		body, _, err := c.cfg.Store.LoadPart(ctx, string(p))
		if err != nil {
			if !errors.Is(err, store.ErrNotFound) {
				c.log.Warn("catalog: a saved part was not read", "part", p, "err", err)
			}
			return nil
		}
		return body
	}
	bad := func(p part, err error) {
		c.log.Warn("catalog: a saved part is not usable, it will be read again", "part", p, "err", err)
	}
	var live savedLive
	body := load(partLive)
	if body == nil {
		return
	}
	if err := unpack(body, &live); err != nil {
		bad(partLive, err)
		return
	}
	var g *guide.Guide
	var guideRead time.Time
	var head savedTitles
	var titles []model.Title
	var wg sync.WaitGroup
	wg.Go(func() {
		body := load(partGuide)
		if body == nil {
			return
		}
		raw, err := inflate(body)
		if err == nil && len(raw) < 8 {
			err = errDamaged
		}
		read := &guide.Guide{}
		if err == nil {
			err = read.UnmarshalBinary(raw[8:])
		}
		if err != nil {
			bad(partGuide, err)
			return
		}
		g, guideRead = read, time.Unix(int64(binary.BigEndian.Uint64(raw)), 0)
	})
	wg.Go(func() {
		body := load(partTitles)
		if body == nil {
			return
		}
		h, list, err := unpackAll[savedTitles](body, unpackTitles)
		if err != nil {
			bad(partTitles, err)
			return
		}
		head, titles = h, list
		for i := range titles {
			titles[i].TMDB = h.Numbers[titles[i].Key]
		}
	})
	wg.Go(func() {
		body := load(partExtra)
		if body == nil {
			return
		}
		set, err := unpackExtra(body)
		if err != nil {
			bad(partExtra, err)
			return
		}
		c.extra = set
	})
	wg.Wait()
	c.own = g

	out := live.Out
	out.Titles, out.Collections = titles, head.Collections
	h, f := &out.Health, &head.Health
	h.FilmRows, h.Films, h.SeriesRows, h.Shows, h.NoLanguage, h.UnknownGenres = f.FilmRows, f.Films, f.SeriesRows, f.Shows, f.NoLanguage, f.UnknownGenres
	out.Rows = rowsOf(&out)
	events := map[model.SourceID]string{}
	for i := range out.Events {
		for _, feed := range out.Events[i].Feeds {
			events[feed.Source] = out.Events[i].Key
		}
	}
	out.Next = curate.Previous{Aliases: out.Aliases, Rows: out.Rows, Events: events, Numbers: live.Numbers, Health: out.Health}
	c.live, c.last, c.fixes, c.built = live.Rows, &out, head.Fixes, live.Read
	c.decided = &out.Next // also when the films were not saved in a form this build reads: the channels keep their numbers
	c.mu.Lock()
	note := func(l feed, read time.Time) {
		if !read.IsZero() {
			pause := c.every(l)
			if l == guideList {
				pause = guidePause(g, read, pause)
			}
			c.reads[l].good, c.reads[l].due = read, read.Add(pause)
		}
	}
	note(liveList, live.Read)
	note(guideList, guideRead)
	note(titleList, head.Read)
	c.reads[liveList].hash = hashOf(live.Rows)
	c.first = head.Read.IsZero()
	c.mu.Unlock()
	c.publish(&source{out: &out, live: c.live}, newTitles(&out, c.now()), set, Change{Live: true, Guide: g != nil, Titles: titles != nil})
	// The ids of the artwork were saved with it. Telling the image service where all
	// of it lives takes longer than reading the catalog, so that happens behind the
	// first answers; what is asked for before is looked up one by one (FindArt).
	go c.Reregister()
	// The household may have changed its mind while the server was away.
	if head.Languages != nil && !slices.Equal(head.Languages, set.Languages) || live.Zone != set.Zone.String() {
		c.rebuild = true
	}
	// Saved by a build that did not know what is spoken on a channel. The part keeps its name all
	// the same: the numbers of the channels are in it.
	if len(out.Channels) > 0 && !slices.ContainsFunc(out.Channels, func(x model.Channel) bool { return x.Lang != "" }) {
		c.rebuild = true
	}
	c.log.Info("catalog: the saved lists are back", "channels", len(out.Channels), "titles", len(titles), "took", time.Since(began).Round(time.Millisecond))
}

// ---- encoding ----

var errDamaged = errors.New("catalog: the saved part is damaged")

func deflate(raw []byte) ([]byte, error) {
	var b bytes.Buffer
	w, err := flate.NewWriter(&b, flate.BestSpeed)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(raw); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func inflate(body []byte) ([]byte, error) {
	r := flate.NewReader(bytes.NewReader(body))
	raw, err := io.ReadAll(r)
	return raw, errors.Join(err, r.Close())
}

func pack(v any) ([]byte, error) {
	var b bytes.Buffer
	w, err := flate.NewWriter(&b, flate.BestSpeed)
	if err != nil {
		return nil, err
	}
	if err := gob.NewEncoder(w).Encode(v); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func unpack(body []byte, v any) error {
	r := flate.NewReader(bytes.NewReader(body))
	return errors.Join(gob.NewDecoder(r).Decode(v), r.Close())
}

func packGob[T any](list []T) ([]byte, error) { return pack(list) }

func unpackGob[T any](body []byte) (list []T, err error) {
	err = unpack(body, &list)
	return list, err
}

// pieces is how many a long list is cut into, so that every core can help read it
// back.
const pieces = 16

// packAll writes a head and a long list in pieces, each with its length in front.
func packAll[H, T any](head H, list []T, write func([]T) ([]byte, error)) ([]byte, error) {
	out := make([][]byte, pieces+1)
	errs := make([]error, pieces+1)
	var wg sync.WaitGroup
	wg.Go(func() { out[0], errs[0] = pack(&head) })
	for i := range pieces {
		wg.Go(func() { out[i+1], errs[i+1] = write(list[len(list)*i/pieces : len(list)*(i+1)/pieces]) })
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	var b []byte
	for _, p := range out {
		b = append(binary.BigEndian.AppendUint64(b, uint64(len(p))), p...)
	}
	return b, nil
}

func unpackAll[H, T any](body []byte, read func([]byte) ([]T, error)) (head H, list []T, err error) {
	var in [][]byte
	for len(body) >= 8 {
		n := binary.BigEndian.Uint64(body)
		if n > uint64(len(body)-8) {
			return head, nil, errDamaged
		}
		in = append(in, body[8:8+n])
		body = body[8+n:]
	}
	if len(in) != pieces+1 || len(body) != 0 {
		return head, nil, errDamaged
	}
	var got [pieces][]T
	errs := make([]error, pieces+1)
	var wg sync.WaitGroup
	wg.Go(func() { errs[pieces] = unpack(in[0], &head) })
	for i := range pieces {
		wg.Go(func() { got[i], errs[i] = read(in[i+1]) })
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return head, nil, err
	}
	n := 0
	for i := range got {
		n += len(got[i])
	}
	list = make([]T, 0, n)
	for i := range got {
		list = append(list, got[i]...)
	}
	return head, list, nil
}
