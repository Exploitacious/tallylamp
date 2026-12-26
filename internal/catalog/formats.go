package catalog

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// What the copies of films and shows really hold is learned a few titles at a time, so it
// is kept beside the snapshots, which are made of the lists: by source, in memory and in the
// store. The walls ask for it as sets of places, made anew now and then.

type formats struct {
	mu   sync.RWMutex
	of   map[model.SourceID]*model.Facts
	rev  uint64
	sets map[formatKey]*Formats
}

type formatKey struct {
	wall  *Wall
	langs string
	text  string
}

// Formats says which titles of a wall have what, in a copy that people of certain languages
// understand, and which of them those people cannot follow. For 4K and for subtitles the label counts until something better is known.
type Formats struct {
	Known    Bits // something is known about a copy
	UHD      Bits
	HDR      Bits
	Surround Bits
	Subs     Bits // subtitles in the language that was asked for, or several, as labelled
	Lost     Bits // they have neither sound nor subtitles in it that they understand: copies.Lost
	Doubt    Bits // nobody can say whether they have: copies.Doubtful
	Foreign  Bits // another language is spoken in it, with subtitles or without

	rev uint64
	at  time.Time
}

// Facts is what is known about a copy; nil when nothing is.
func (c *Catalog) Facts(src model.SourceID) *model.Facts {
	c.formats.mu.RLock()
	defer c.formats.mu.RUnlock()
	return told(c.formats.of[src])
}

// told is f, unless the provider was asked and had nothing to say.
func told(f *model.Facts) *model.Facts {
	if f != nil && f.Video == "" && len(f.Audio) == 0 {
		return nil
	}
	return f
}

// asked says whether anybody has looked at a copy yet, whatever came of it.
func (c *Catalog) asked(src model.SourceID) bool {
	c.formats.mu.RLock()
	defer c.formats.mu.RUnlock()
	return c.formats.of[src] != nil
}

// EpisodeFacts is the same for a copy of an episode, which came with its show. What the house
// heard and saw in the first episode of its row holds for the others too, where their own files
// name no language.
func (c *Catalog) EpisodeFacts(x *model.Copy) *model.Facts {
	f := c.Facts(x.Source)
	if f == nil {
		f = x.Facts
	}
	if x.Of == "" || f != nil && (f.Ear != nil || slices.ContainsFunc(f.Audio, func(a model.Sound) bool { return a.Lang != "" })) {
		return f
	}
	row := c.Facts(x.Of)
	if row == nil || row.Ear == nil {
		return f
	}
	var out model.Facts // of nothing but the ear, when nothing else is known of the episode
	if f != nil {
		out = *f
	}
	out.Ear = row.Ear
	return &out
}

// Learn takes in what somebody found out about a copy. The file's own header beats the
// provider's word.
func (c *Catalog) Learn(ctx context.Context, src model.SourceID, now model.Facts) {
	src = c.Kept(src)
	c.formats.mu.Lock()
	next := copies.Merge(c.formats.of[src], now)
	c.formats.of[src] = &next
	c.formats.rev++
	c.formats.mu.Unlock()
	if err := c.cfg.Store.SaveFacts(ctx, src, &next); err != nil && ctx.Err() == nil {
		c.log.Error("catalog: what a copy holds was not saved", "err", err) // it is in memory, and asked for again after a restart
	}
}

// Hear takes in what listening to a copy and looking at it found. It is kept beside what the
// file's header says, so there is nothing to hang it on before that was read.
func (c *Catalog) Hear(ctx context.Context, src model.SourceID, heard model.Ear) {
	src = c.Kept(src)
	c.formats.mu.Lock()
	old := c.formats.of[src]
	if !old.Whole() {
		c.formats.mu.Unlock()
		return
	}
	next := *old
	next.Ear = &heard
	c.formats.of[src] = &next
	c.formats.rev++
	c.formats.mu.Unlock()
	if err := c.cfg.Store.SaveFacts(ctx, src, &next); err != nil && ctx.Err() == nil {
		c.log.Error("catalog: what was heard in a copy was not saved", "err", err)
	}
}

func (c *Catalog) recallFacts(ctx context.Context) {
	c.formats.of, c.formats.sets = map[model.SourceID]*model.Facts{}, map[formatKey]*Formats{}
	of, err := c.cfg.Store.Facts(ctx)
	if err != nil {
		c.log.Warn("catalog: what the copies hold was not read", "err", err)
		return
	}
	c.formats.of = of
}

const (
	formatsFor = 30 * time.Second // how old a set may be while more is learned
	fewCopies  = 3                // what is asked about ahead of time
	fewTitles  = 5000             // a wall this small is looked through at once
)

// Formats is what is known about a wall for people of these languages who want subtitles in
// text. It may lag behind what was just learned.
func (c *Catalog) Formats(w *Wall, langs []string, text string) *Formats {
	key := formatKey{w, strings.Join(langs, ","), text}
	f := &c.formats
	f.mu.RLock()
	got, rev := f.sets[key], f.rev
	f.mu.RUnlock()
	if got != nil && (got.rev == rev || len(w.Titles) > fewTitles && c.now().Sub(got.at) < formatsFor) {
		return got
	}
	if got != nil && len(w.Titles) > fewTitles {
		f.mu.Lock()
		if f.sets[key] == got { // one goes and looks, the others take what there is
			old := *got
			old.at = c.now()
			f.sets[key] = &old
			go c.look(key, langs)
		}
		f.mu.Unlock()
		return got
	}
	return c.look(key, langs)
}

func (c *Catalog) look(key formatKey, langs []string) *Formats {
	f, w := &c.formats, key.wall
	n := len(w.Titles)
	out := &Formats{Known: NewBits(n), UHD: NewBits(n), HDR: NewBits(n), Surround: NewBits(n), Subs: NewBits(n), Lost: NewBits(n), Doubt: NewBits(n), Foreign: NewBits(n), at: c.now()}
	known := func(x *model.Copy) *model.Facts { return told(f.of[x.Source]) }
	f.mu.RLock()
	out.rev = f.rev
	for i := range w.Titles {
		if s := copies.Follow(&w.Titles[i], known, langs); s.Foreign() {
			out.Foreign.Set(i)
			switch s.Grasp {
			case copies.Lost:
				out.Lost.Set(i)
			case copies.Doubtful:
				out.Doubt.Set(i)
			}
		}
		for k := range w.Titles[i].Copies {
			x := &w.Titles[i].Copies[k]
			facts := told(f.of[x.Source])
			if x.Lang != "" && !slices.Contains(langs, x.Lang) && (facts == nil || !slices.ContainsFunc(facts.Audio, func(a model.Sound) bool { return slices.Contains(langs, a.Lang) })) {
				continue
			}
			if facts == nil {
				if len(x.Tags) > 0 && slices.Contains(x.Tags, copies.TagUHD) {
					out.UHD.Set(i)
				}
			} else {
				out.Known.Set(i)
				if p := copies.Picture(facts); p == copies.UHD || p == copies.Unknown && slices.Contains(x.Tags, copies.TagUHD) {
					out.UHD.Set(i)
				}
				if facts.HDR() {
					out.HDR.Set(i)
				}
				if facts.Channels() >= 6 {
					out.Surround.Set(i)
				}
			}
			if copies.HasText(facts, x.Tags, key.text) {
				out.Subs.Set(i)
			}
		}
	}
	f.mu.RUnlock()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.sets) > 24 { // of walls and people that are gone
		clear(f.sets)
	}
	f.sets[key] = out
	return out
}

// likely are the copies of a title somebody of this house would play: those in its languages
// and those without one, what is labelled 4K first, then the others when there is room for more
// than a few. known leaves out what is known already.
func (c *Catalog) likely(t *model.Title, most int, known bool) []model.Copy {
	langs := c.Current().Settings.Languages
	var uhd, rest, foreign []model.Copy
	for _, x := range t.Copies {
		if known && c.asked(x.Source) {
			continue
		}
		if x.Lang != "" && !slices.Contains(langs, x.Lang) {
			foreign = append(foreign, x)
			continue
		}
		if slices.Contains(x.Tags, copies.TagUHD) {
			uhd = append(uhd, x)
		} else {
			rest = append(rest, x)
		}
	}
	// One without the label comes second: it is what a screen that cannot show 4K plays.
	if len(uhd) > 1 && len(rest) > 0 {
		uhd = slices.Insert(uhd, 1, rest[0])
		rest = rest[1:]
	}
	out := append(uhd, rest...)
	if most > fewCopies || len(uhd)+len(rest) == 0 && !slices.ContainsFunc(t.Copies, func(x model.Copy) bool { return x.Lang == "" || slices.Contains(langs, x.Lang) }) {
		out = append(out, foreign...)
	}
	return out[:min(len(out), most)]
}
