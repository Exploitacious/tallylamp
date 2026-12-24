// Package guide holds program listings: a streaming XMLTV parser, the compact,
// per-channel structure the screens are answered from, and the merging of two sets of
// listings into one. A Guide never changes after it was made, so any number of readers
// may use it while the next one is built; the caller swaps the pointer. A nil Guide is
// an empty one.
//
// Times are unix seconds. Channels are named by an id: the XMLTV id in a guide that was
// read, whatever the caller chose in one that was merged.
package guide

import (
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// prog is one program as stored. Strings are shared: between airings, and with the
// guide a merged one was made from.
type prog struct {
	start, stop int64
	title, sub  string
	desc, art   string
	cast        string
	aired       int32 // days since 1970; 0 is unknown
	season      uint16
	episode     uint16
	year        uint16
	hue         uint8 // into hues
	flags       uint8
	rating      uint8 // into ratings
}

// channel is one channel's listings, in order and without overlaps.
type channel struct {
	id    string
	name  string // display name
	fold  string // fold(name)
	bare  string // bareName(name)
	progs []prog
}

type ref struct {
	c *channel
	i int
}

func (r ref) start() int64 { return r.c.progs[r.i].start }

// Stats says what a parse kept and what it had to do.
type Stats struct {
	Channels     int // with at least one program
	Programs     int // that were read
	Kept         int // that had passed, from the guide before
	Placeholders int // filler blocks dropped
	Dropped      int // unreadable or duplicated
	Repaired     int // end times corrected
	Late         int // programs left out because their channel was named after them
	From, To     int64
	Reach        int64 // where the listings of half of the channels are over
}

// Guide is a set of listings.
type Guide struct {
	byID  map[string]*channel
	ids   []string // sorted
	stats Stats

	once    sync.Once
	airings map[string][]ref // by folded title; see titles
}

// Airing is a program on a channel.
type Airing struct {
	ID      string // channel id
	Program model.Program
}

var hues = [...]model.Hue{"", model.HueGeneral, model.HueKids, model.HueDocs, model.HueSport, model.HueFilm, model.HueNews, model.HueMusic}

func hueIndex(h model.Hue) uint8 { return uint8(max(0, slices.Index(hues[:], h))) }

// model is a program as lists show it.
func (p *prog) model() model.Program {
	r := &ratings[p.rating]
	return model.Program{Start: p.start, Stop: p.stop, Title: p.title, Sub: p.sub, Code: p.code(), Hue: hues[p.hue], Flags: p.flags, Rating: r.label, Age: r.age}
}

// whole is a program with everything that is known about it.
func (p *prog) whole() model.Program {
	m := p.model()
	m.Desc, m.Year, m.Art, m.Cast = p.desc, int(p.year), p.art, p.cast
	if p.aired != 0 {
		m.Aired = time.Unix(int64(p.aired)*86400, 0).UTC().Format(time.DateOnly)
	}
	return m
}

func (p *prog) code() string {
	switch {
	case p.season > 0 && p.episode > 0:
		return "S" + strconv.Itoa(int(p.season)) + " E" + strconv.Itoa(int(p.episode))
	case p.episode > 0:
		return "E" + strconv.Itoa(int(p.episode))
	}
	return ""
}

// Stats reports on the listings.
func (g *Guide) Stats() Stats {
	if g == nil {
		return Stats{}
	}
	return g.stats
}

func (g *Guide) progs(id string) []prog {
	if g == nil {
		return nil
	}
	if c := g.byID[id]; c != nil {
		return c.progs
	}
	return nil
}

// Best picks, of the ids a channel's variants carry, the one with the most
// programs; "" when none has any.
func (g *Guide) Best(ids []string) string {
	best, n := "", 0
	for _, id := range ids {
		if m := len(g.progs(id)); m > n {
			best, n = id, m
		}
	}
	return best
}

// Span is from when to when there are listings for a channel; zeros when there are none.
func (g *Guide) Span(id string) (from, to int64) {
	p := g.progs(id)
	if len(p) == 0 {
		return 0, 0
	}
	return p[0].start, p[len(p)-1].stop
}

// from is the index of the first program still running after t. Programs do
// not overlap, so their ends are in order too.
func from(p []prog, t int64) int {
	return sort.Search(len(p), func(i int) bool { return p[i].stop > t })
}

// overlap returns the programs that touch [start, stop).
func overlap(p []prog, start, stop int64) []prog {
	i := from(p, start)
	j := i
	for j < len(p) && p[j].start < stop {
		j++
	}
	return p[i:j]
}

// Window returns, for each id, the programs that touch [start, stop). Rows are
// never nil; an unknown id gives an empty row. What a list does not show is left out.
func (g *Guide) Window(ids []string, start, stop int64) [][]model.Program {
	var found [64][]prog
	parts := found[:0]
	total := 0
	for _, id := range ids {
		p := overlap(g.progs(id), start, stop)
		parts = append(parts, p)
		total += len(p)
	}
	all := make([]model.Program, 0, total)
	rows := make([][]model.Program, len(ids))
	for k, p := range parts {
		at := len(all)
		for i := range p {
			all = append(all, p[i].model())
		}
		rows[k] = all[at:len(all):len(all)]
	}
	return rows
}

// Schedule is Window for one channel.
func (g *Guide) Schedule(id string, start, stop int64) []model.Program {
	return g.Window([]string{id}, start, stop)[0]
}

// Listings is Schedule with everything that is known about each program.
func (g *Guide) Listings(id string, start, stop int64) []model.Program {
	p := overlap(g.progs(id), start, stop)
	out := make([]model.Program, len(p))
	for i := range p {
		out[i] = p[i].whole()
	}
	return out
}

// NowNext returns what is on at t and what follows; nil where the guide has
// nothing.
func (g *Guide) NowNext(id string, t int64) (now, next *model.Program) {
	p := g.progs(id)
	i := from(p, t)
	if i < len(p) && p[i].start <= t {
		m := p[i].model()
		now = &m
		i++
	}
	if i < len(p) {
		m := p[i].model()
		next = &m
	}
	return now, next
}

// Program returns the program running on id at t (usually its start), with
// everything that is known about it.
func (g *Guide) Program(id string, t int64) (model.Program, bool) {
	p := g.progs(id)
	i := from(p, t)
	if i >= len(p) || p[i].start > t {
		return model.Program{}, false
	}
	return p[i].whole(), true
}

// Each calls fn for every program touching [start, stop), channel by channel in
// time order, until fn returns false. It is how search reads the guide.
func (g *Guide) Each(start, stop int64, fn func(id string, p model.Program) bool) {
	if g == nil {
		return
	}
	for _, id := range g.ids {
		p := overlap(g.progs(id), start, stop)
		for i := range p {
			if !fn(id, p[i].model()) {
				return
			}
		}
	}
}

// Games calls fn for every sports broadcast on a channel that touches [start, stop),
// with everything that is known about it.
func (g *Guide) Games(id string, start, stop int64, fn func(p model.Program)) {
	p := overlap(g.progs(id), start, stop)
	for i := range p {
		if p[i].flags&model.FlagSport != 0 {
			fn(p[i].whole())
		}
	}
}

// Prepare makes the index by title, which the first question about one would otherwise
// wait for: a tenth of a second for a large guide.
func (g *Guide) Prepare() {
	if g == nil {
		return
	}
	g.once.Do(func() {
		at := map[string][]ref{}
		folds := map[string]string{}
		for _, id := range g.ids {
			c := g.byID[id]
			for i := range c.progs {
				title := c.progs[i].title
				key, ok := folds[title]
				if !ok {
					key = fold(title)
					folds[title] = key
				}
				at[key] = append(at[key], ref{c, i})
			}
		}
		for _, refs := range at {
			slices.SortStableFunc(refs, func(x, y ref) int { return int(x.start() - y.start()) })
		}
		g.airings = at
	})
}

// Airings returns up to limit showings of a title that have not ended by
// after, soonest first. Titles match on letters and digits, ignoring case.
func (g *Guide) Airings(title string, after int64, limit int) []Airing {
	key := fold(title)
	if g == nil || key == "" || limit <= 0 {
		return nil
	}
	g.Prepare()
	var out []Airing
	for _, r := range g.airings[key] {
		p := &r.c.progs[r.i]
		if p.stop > after {
			out = append(out, Airing{ID: r.c.id, Program: p.whole()})
			if len(out) == limit {
				break
			}
		}
	}
	return slices.Clip(out)
}

// newGuide puts channels together and counts what they hold.
func newGuide(chans []*channel, stats Stats) *Guide {
	g := &Guide{byID: make(map[string]*channel, len(chans)), stats: stats}
	s := &g.stats
	s.Channels, s.Programs, s.From, s.To, s.Reach = 0, 0, 0, 0, 0
	var ends []int64
	for _, c := range chans {
		n := len(c.progs)
		if n == 0 || g.byID[c.id] != nil {
			continue
		}
		g.byID[c.id] = c
		g.ids = append(g.ids, c.id)
		s.Programs += n
		if s.From == 0 || c.progs[0].start < s.From {
			s.From = c.progs[0].start
		}
		end := c.progs[n-1].stop
		s.To = max(s.To, end)
		ends = append(ends, end)
	}
	slices.Sort(g.ids)
	s.Channels = len(g.ids)
	s.Programs = max(0, s.Programs-s.Kept) // what was read: what passed says nothing about the last reading
	if len(ends) > 0 {
		slices.Sort(ends)
		s.Reach = ends[len(ends)/2]
	}
	return g
}

// Find calls fn for every showing that ends after a moment of a title that holds this name, spelled in any
// case and with any punctuation.
func (g *Guide) Find(name string, after int64, fn func(id string, p model.Program)) {
	key := fold(name)
	if g == nil || key == "" {
		return
	}
	g.Prepare()
	for title, refs := range g.airings {
		if !strings.Contains(title, key) {
			continue
		}
		for _, r := range refs {
			if p := &r.c.progs[r.i]; p.stop > after {
				fn(r.c.id, p.whole())
			}
		}
	}
}
