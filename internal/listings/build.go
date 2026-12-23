package listings

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/Exploitacious/tallylamp/internal/guide"
)

// horizon is how far ahead listings are kept, and past how far back.
const (
	horizon = 7 * 24 * time.Hour
	past    = 24 * time.Hour
)

// small is a guide that is read whole.
const small = 1000

// source is a guide on the disk.
type source struct {
	id, country string
	open        func() (io.ReadCloser, error)
}

// Set is what the extra guides give a catalog. It never changes once it is made.
type Set struct {
	Guide   *guide.Guide             // the programs of every channel that is followed, by Match.Ref
	Matches map[string]Match         // by channel key
	Named   map[string][]guide.Named // every channel of every guide, by source
	Reach   map[string]int64         // where a source's listings are over
	Key     uint64                   // of everything it was made from
	Files   string                   // of the guides' files among that
	Broken  map[string]error         // sources that could not be read
}

// Ref is what a matched channel goes by in Set.Guide.
func (m *Match) Ref() string { return m.Guide + "/" + m.ID }

// build reads the guides from the disk and matches the catalog's channels with them. Only
// the programs of possible matches are ever in memory, and only those of the real ones
// stay there. A guide that cannot be read is left out and named in Broken.
func build(ctx context.Context, sources []source, chans []Channel, own *guide.Guide, chosen map[string]Choice, now time.Time) (*Set, error) {
	set := &Set{Matches: map[string]Match{}, Named: map[string][]guide.Named{}, Reach: map[string]int64{}, Broken: map[string]error{}}
	var docs []*doc
	order := map[string]int{}
	for i, src := range sources {
		d, err := src.read(ctx, chans, chosen, now)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			set.Broken[src.id] = err
			continue
		}
		order[src.id] = i
		docs = append(docs, d)
		set.Named[src.id], set.Reach[src.id] = d.named, d.shows.Stats().Reach
	}
	m := matcher{own: own, docs: docs, compare: guide.NewComparer(), marks: learnNetworks(chans, docs)}
	var picks []guide.Pick
	picked := map[string]bool{}
	for i := range chans {
		c := &chans[i]
		if i%64 == 0 && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		found, ok := m.decide(c, chosen, order)
		if !ok {
			continue
		}
		set.Matches[c.Key] = found
		if ref := found.Ref(); !picked[ref] {
			picked[ref] = true
			k := slices.IndexFunc(docs, func(d *doc) bool { return d.source == found.Guide })
			picks = append(picks, guide.Pick{ID: ref, From: docs[k].shows, Of: found.ID})
		}
	}
	set.Guide = guide.Gather(picks)
	return set, nil
}

// decide is a person's choice where there is one, and the matcher's otherwise.
func (m *matcher) decide(c *Channel, chosen map[string]Choice, order map[string]int) (Match, bool) {
	ch, ok := chosen[c.Key]
	if !ok {
		return m.match(c, order)
	}
	for _, d := range m.docs {
		if s := d.byID[ch.ID]; ch.ID != "" && d.source == ch.Guide && s != nil {
			a := m.compare.Compare(m.own, c.Own, d.shows, s.id, 0)
			return Match{Guide: d.source, ID: s.id, Name: s.name, Why: ByChoice, Programs: a.Programs, Agree: a.Ratio()}, true
		}
	}
	return Match{}, false // none, or its guide is off for now
}

// read takes from one guide the programs of every channel that may be one of ours.
func (src source) read(ctx context.Context, chans []Channel, chosen map[string]Choice, now time.Time) (*doc, error) {
	var d *doc
	want := func(named []guide.Named) map[string]bool {
		d = newDoc(src.id, src.country, named)
		if len(named) <= small {
			return nil // all of it: another channel's listings turn up where nobody looks for them
		}
		ids := map[string]bool{}
		for i := range chans {
			for _, x := range candidates(&chans[i], []*doc{d}) {
				ids[x.id] = true
			}
		}
		for _, c := range chosen {
			if c.Guide == src.id && c.ID != "" {
				ids[c.ID] = true
			}
		}
		return ids
	}
	from := now.Add(-past)
	for i := range chans {
		if back := now.AddDate(0, 0, -min(chans[i].Days, 7)); back.Before(from) {
			from = back
		}
	}
	// Of a guide with a whole country's stations, only the ones that may be ours.
	o := guide.Options{Want: want, From: from.Unix(), To: now.Add(horizon).Unix()}
	g, named, err := src.pass(ctx, o)
	if err != nil {
		return nil, err
	}
	if g.Stats().Late > 0 || d == nil { // it names its channels after their programs
		o.Only = want(named)
		if g, _, err = src.pass(ctx, o); err != nil {
			return nil, err
		}
	}
	if len(named) == 0 {
		return nil, errEmpty
	}
	d.shows = g
	return d, nil
}

var errEmpty = errors.New("listings: the guide names no channels")

func (src source) pass(ctx context.Context, o guide.Options) (g *guide.Guide, named []guide.Named, err error) {
	f, err := src.open()
	if err != nil {
		return nil, nil, fmt.Errorf("listings: opening a guide: %w", err)
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	return guide.Read(ctx, f, o)
}
