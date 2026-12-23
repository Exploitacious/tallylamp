package guide

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"hash/maphash"
	"io"
	"slices"
	"strings"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// Limits far above any real guide, so a broken or hostile one ends in an error.
const (
	maxChannels = 200_000
	maxHeld     = 256 << 20 // of memory; every station of the United States for a week, 563,000 programs, takes 87 MB
	maxDescs    = maxHeld / 2
	maxTitle    = 300
	maxDesc     = 4000
	maxArt      = 1000
	maxNames    = 6        // of one channel
	maxPeople   = 12       // of one program
	maxGuessed  = 6 * 3600 // longest end we will make up
)

// credited are the people of a program somebody may look for it by. XMLTV lists them in
// no order that can be relied on.
var credited = map[string]bool{"presenter": true, "host": true, "commentator": true, "guest": true, "actor": true, "narrator": true}

// What everything that is kept takes beside its letters: a program, a string or a
// channel, its place in the lists and maps of the builder, and what those have spare.
const (
	progCost    = 136
	stringCost  = 64
	channelCost = 256
)

// ErrNotGuide is a document that is something else than XMLTV.
var ErrNotGuide = errors.New("guide: not an XMLTV document")

var errTooMuch = fmt.Errorf("more than any guide has: %w", model.ErrTooLarge)

// Named is a channel as a document introduces it.
type Named struct {
	ID    string
	Names []string
}

// Options say what of a document to keep. A guide of thousands of stations is read past
// the ones nobody has, at the speed of unpacking it.
type Options struct {
	// Want is told the channels when the first program comes, and says whose programs to
	// keep. Nil keeps all.
	Want func([]Named) map[string]bool
	// Only is the answer to Want when it is known before; it takes its place.
	Only map[string]bool
	// From and To bound what is kept, when they are set.
	From, To int64

	most int // for tests: bytes of memory instead of maxHeld
}

type builder struct {
	s       *scanner
	o       Options
	only    map[string]bool // nil: everything
	asked   bool            // Want has answered
	ids     map[string]int
	chans   []*channel
	named   []Named
	strings map[string]string
	folds   map[string]string // title to fold(title)
	descs   strings.Builder
	spans   []span // where each description lies in descs; index 0 is "none"
	seen    map[uint64]uint32
	seed    maphash.Seed
	held    int // bytes of memory all of this takes
	stats   Stats

	// the element being read
	cur      *channel
	naming   int // into named, -1 outside a channel
	item     prog
	itemOK   bool
	first    bool // marked as a premiere without a word about it: only not shown before
	general  bool // a category says that it is entertainment
	docs     bool // and one that it may be a documentary
	rank     int  // how much the rating taken so far is worth
	system   ratingSystem
	number   string // the episode numbering being read
	credits  bool   // inside the list of people
	cast     []byte
	people   int // in cast
	desc     []byte
	text     []byte
	describe map[*channel][]uint32 // descriptions of each channel's programs, until finish
}

type span struct{ off, n uint32 }

// Parse reads a whole XMLTV document. A truncated or foreign document is an
// error, so that a bad fetch never replaces a good guide.
func Parse(ctx context.Context, r io.Reader) (*Guide, error) {
	g, _, err := Read(ctx, r, Options{})
	return g, err
}

// Read is Parse for a part of a document. It also returns every channel the document
// names, with or without programs.
func Read(ctx context.Context, r io.Reader, o Options) (*Guide, []Named, error) {
	b := &builder{
		s: newScanner(r), o: o, only: o.Only, asked: o.Want == nil || o.Only != nil,
		ids:      map[string]int{},
		strings:  map[string]string{},
		folds:    map[string]string{},
		spans:    make([]span, 1),
		seen:     map[uint64]uint32{},
		seed:     maphash.MakeSeed(),
		naming:   -1,
		describe: map[*channel][]uint32{},
	}
	if err := b.read(ctx); err != nil {
		if errors.Is(err, ErrNotGuide) {
			return nil, nil, err
		}
		return nil, nil, fmt.Errorf("guide: after %d bytes: %w", b.s.read, err)
	}
	return b.finish(), b.named, nil
}

// Depths: <tv> is 1, <channel> and <programme> are 2, their fields 3, a rating's
// value 4.
func (b *builder) read(ctx context.Context) error {
	var (
		t       token
		depth   int
		root    bool
		parent  string // "channel" or "programme" while inside one
		capture string // field whose text is being collected
		at      int    // the depth it is at
		most    = cmp.Or(b.o.most, maxHeld)
	)
	for n := 0; ; n++ {
		if n&0xfff == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		if b.held > most {
			return errTooMuch
		}
		if err := b.s.next(&t); err != nil {
			return err
		}
		switch t.kind {
		case tokEOF:
			switch {
			case !root:
				return ErrNotGuide
			case depth != 0:
				return io.ErrUnexpectedEOF
			}
			return nil
		case tokText, tokCDATA:
			if capture != "" && depth == at && len(b.text) < 4*maxDesc {
				b.text = b.s.appendText(b.text, t.data, t.kind == tokCDATA)
			}
		case tokStart:
			depth++
			switch depth {
			case 1:
				if root || string(t.name) != "tv" {
					return ErrNotGuide
				}
				root = true
			case 2:
				switch string(t.name) {
				case "programme":
					parent = "programme"
					if !b.startProgramme(t.attrs) && !t.empty {
						if err := b.s.skipPast("</programme>"); err != nil {
							return err
						}
						depth, parent = 1, ""
						continue
					}
				case "channel":
					parent = "channel"
					if err := b.startChannel(t.attrs); err != nil {
						return err
					}
				default:
					parent = ""
				}
			case 3:
				b.text = b.text[:0]
				capture, at = b.field(parent, t.name, t.attrs), 3
			case 4:
				if b.credits && b.people < maxPeople && credited[string(t.name)] {
					b.text = b.text[:0]
					capture, at = "credit", 4
				}
				if parent == "programme" && b.system.known && string(t.name) == "value" {
					b.text = b.text[:0]
					capture, at = "rating", 4
				}
			}
			if !t.empty {
				continue
			}
			fallthrough
		case tokEnd:
			switch {
			case capture != "" && depth == at:
				b.keep(capture)
				capture = ""
			case depth == 2 && parent == "programme":
				b.endProgramme()
				parent = ""
			case depth == 2:
				parent, b.cur, b.naming = "", nil, -1
			}
			if depth == 3 {
				b.system, b.credits = ratingSystem{}, false
			}
			if depth--; depth < 0 {
				return ErrNotGuide
			}
		}
	}
}

// channel returns the channel with this raw XMLTV id, creating it.
func (b *builder) channel(raw []byte) (*channel, error) {
	b.text = b.s.appendText(b.text[:0], raw, false)
	if i, ok := b.ids[string(b.text)]; ok {
		return b.chans[i], nil
	}
	if len(b.chans) >= maxChannels {
		return nil, errTooMuch
	}
	c := &channel{id: string(b.text)}
	b.held += channelCost + len(c.id)
	b.ids[c.id] = len(b.chans)
	b.chans = append(b.chans, c)
	return c, nil
}

func (b *builder) startChannel(attrs []byte) error {
	b.cur, b.naming = nil, -1
	id := attr(attrs, "id")
	if len(id) == 0 {
		return nil
	}
	c, err := b.channel(id)
	if err != nil {
		return err
	}
	b.cur, b.naming = c, len(b.named)
	b.named = append(b.named, Named{ID: c.id})
	b.held += stringCost
	return nil
}

// startProgramme reads the head of a program and reports whether the rest is worth
// reading.
func (b *builder) startProgramme(attrs []byte) bool {
	b.item, b.desc, b.itemOK, b.first, b.general, b.docs, b.rank, b.cur = prog{}, b.desc[:0], false, false, false, false, 0, nil
	b.cast, b.people, b.credits = b.cast[:0], 0, false
	if !b.asked {
		b.only, b.asked = b.o.Want(b.named), true
	}
	start, ok := parseTime(attr(attrs, "start"))
	id := attr(attrs, "channel")
	if !ok || len(id) == 0 {
		b.stats.Dropped++
		return false
	}
	stop, ok := parseTime(attr(attrs, "stop"))
	if !ok {
		stop = 0 // repaired from the next program
	}
	if b.o.To != 0 && start >= b.o.To || b.o.From != 0 && stop != 0 && stop <= b.o.From {
		return false
	}
	c, err := b.channel(id)
	if err != nil {
		b.stats.Dropped++
		return false
	}
	if b.only != nil && !b.only[c.id] {
		if c.name == "" {
			b.stats.Late++
		}
		return false
	}
	b.cur, b.item.start, b.item.stop, b.itemOK = c, start, stop, true
	return true
}

// field handles a direct child of a channel or programme and returns its name
// when its text is wanted.
func (b *builder) field(parent string, name, attrs []byte) string {
	switch parent {
	case "channel":
		if string(name) == "display-name" && b.naming >= 0 && len(b.named[b.naming].Names) < maxNames {
			return "display-name"
		}
	case "programme":
		switch string(name) {
		case "title":
			if b.item.title == "" {
				return "title"
			}
		case "sub-title":
			if b.item.sub == "" {
				return "sub-title"
			}
		case "desc":
			if len(b.desc) == 0 {
				return "desc"
			}
		case "category":
			return "category"
		case "date":
			return "date"
		case "credits":
			b.credits = true
		case "episode-num":
			b.number = string(attr(attrs, "system"))
			return "episode-num"
		case "icon":
			if src := attr(attrs, "src"); b.item.art == "" && len(src) > 0 && len(src) <= maxArt {
				b.text = b.s.appendText(b.text[:0], src, false)
				b.item.art = b.intern(b.text)
			}
		case "rating":
			b.system = systemOf(string(attr(attrs, "system")))
		case "new":
			b.item.flags |= model.FlagNew
		case "live":
			b.item.flags |= model.FlagLive
		case "previously-shown":
			b.item.flags |= model.FlagRepeat
			if day, ok := parseDay(attr(attrs, "start")); ok {
				b.item.aired = day
			}
		case "premiere":
			b.first = true
			return "premiere"
		}
	}
	return ""
}

// keep stores the text just collected for a field.
func (b *builder) keep(field string) {
	text := bytes.TrimSpace(b.text)
	switch field {
	case "display-name":
		if len(text) == 0 {
			return
		}
		name := string(cut(text, maxTitle))
		n := &b.named[b.naming]
		n.Names = append(n.Names, name)
		b.held += stringCost + len(name)
		if b.cur.name == "" {
			b.cur.name = name
		}
	case "title":
		title, flags := stripMarks(cut(text, maxTitle))
		b.item.title = b.intern(title)
		b.item.flags |= flags
	case "sub-title":
		b.item.sub = b.intern(cut(text, maxTitle))
	case "desc":
		b.desc = append(b.desc[:0], cut(text, maxDesc)...)
	case "category":
		b.category(string(text))
	case "premiere":
		if len(text) > 0 {
			b.item.flags |= model.FlagPremiere
		}
	case "date":
		if day, ok := parseDay(text); ok {
			if b.item.aired == 0 {
				b.item.aired = day
			}
		}
		if len(text) >= 4 {
			if y := number(text[:4]); y >= 1880 && y <= 2200 {
				b.item.year = uint16(y)
			}
		}
	case "credit":
		if len(text) == 0 || len(text) > maxTitle {
			return
		}
		if b.people++; len(b.cast) > 0 {
			b.cast = append(b.cast, ", "...)
		}
		b.cast = append(b.cast, text...)
	case "episode-num":
		if season, episode := episodeOf(b.number, string(text)); episode > 0 && b.item.episode == 0 {
			b.item.season, b.item.episode = season, episode
		}
	case "rating":
		if i, rank := ratingOf(b.system, string(text)); rank > b.rank {
			b.item.rating, b.rank = i, rank
		}
	}
}

// category takes one category in. The first one with a color decides, except that a
// film for children is for children and that a vague one gives way.
func (b *builder) category(c string) {
	k := categoryOf(c)
	b.item.flags |= k.flags
	b.general = b.general || k.general
	b.docs = b.docs || k.docs
	if h := hues[b.item.hue]; k.hue != "" && (h == "" || h == model.HueFilm && k.hue == model.HueKids) {
		b.item.hue = hueIndex(k.hue)
	}
	if k.adult {
		b.item.rating, b.rank = adultsOnly, 1<<10 // over any rating it carries
	}
}

// cut shortens text to max bytes without splitting a rune.
func cut(text []byte, max int) []byte {
	if len(text) <= max {
		return text
	}
	for max > 0 && text[max]&0xc0 == 0x80 {
		max--
	}
	return text[:max]
}

func (b *builder) intern(text []byte) string {
	if s, ok := b.strings[string(text)]; ok {
		return s
	}
	s := string(text)
	b.strings[s] = s
	b.held += stringCost + len(s)
	return s
}

func (b *builder) folded(title string) string {
	f, ok := b.folds[title]
	if !ok {
		f = fold(title)
		b.folds[title] = f
		b.held += stringCost + len(f)
	}
	return f
}

func (b *builder) endProgramme() {
	c := b.cur
	b.cur = nil
	if !b.itemOK || c == nil {
		return
	}
	if c.fold == "" && c.name != "" {
		c.fold, c.bare = fold(c.name), bareName(c.name)
	}
	// Most of a guide can be filler. When the channel has already been named,
	// and the length is known, drop it before storing its description.
	if c.name != "" && b.item.stop > b.item.start &&
		placeholder(b.folded(b.item.title), c.fold, c.bare, b.item.stop-b.item.start) {
		b.stats.Placeholders++
		return
	}
	b.held += progCost
	if len(b.cast) > 0 {
		b.item.cast = b.intern(b.cast)
	}
	b.settle()
	c.progs = append(c.progs, b.item)
	b.describe[c] = append(b.describe[c], b.store(b.desc))
}

// settle decides what follows from several fields together.
func (b *builder) settle() {
	p := &b.item
	switch {
	case p.hue != 0:
	case b.docs:
		p.hue = hueIndex(model.HueDocs)
	case b.general:
		p.hue = hueIndex(model.HueGeneral)
	}
	// Some guides mark a first showing as a premiere and every other one as shown before.
	// News and games are always the first of their kind; saying so helps nobody.
	first := b.first || p.aired != 0 && int64(p.aired) == p.start/86400
	if first && p.flags&model.FlagRepeat == 0 && p.episode > 0 && p.flags&(model.FlagMovie|model.FlagSport) == 0 && hues[p.hue] != model.HueNews {
		p.flags |= model.FlagNew
		if b.first && p.episode == 1 {
			p.flags |= model.FlagPremiere // of a season
		}
	}
	if p.flags&model.FlagNew != 0 {
		p.flags &^= model.FlagRepeat
	}
}

// store puts a description into the arena once and returns its number.
func (b *builder) store(desc []byte) uint32 {
	if len(desc) == 0 || b.descs.Len()+len(desc) > maxDescs {
		return 0
	}
	h := maphash.Bytes(b.seed, desc)
	if i, ok := b.seen[h]; ok && b.at(i) == string(desc) {
		return i
	}
	i := uint32(len(b.spans))
	b.spans = append(b.spans, span{off: uint32(b.descs.Len()), n: uint32(len(desc))})
	b.descs.Write(desc)
	b.seen[h] = i
	b.held += stringCost + len(desc)
	return i
}

func (b *builder) at(i uint32) string {
	s := b.spans[i]
	return b.descs.String()[s.off : s.off+s.n]
}

// repair puts a channel's programs in order and makes their times make sense:
// no filler, one program per start, no overlaps, an end for each.
func (b *builder) repair(c *channel) {
	if c.fold == "" {
		c.fold, c.bare = fold(c.name), bareName(c.name)
	}
	slices.SortStableFunc(c.progs, func(x, y prog) int { return int(x.start - y.start) })
	out := c.progs[:0]
	for _, p := range c.progs {
		length := p.stop - p.start
		if placeholder(b.folded(p.title), c.fold, c.bare, length) {
			b.stats.Placeholders++
			continue
		}
		if n := len(out); n > 0 && out[n-1].start == p.start {
			if out[n-1].desc == "" && p.desc != "" {
				out[n-1] = p
			}
			b.stats.Dropped++
			continue
		}
		out = append(out, p)
	}
	for i := range out {
		p := &out[i]
		stop := p.stop
		last := i == len(out)-1
		switch {
		case stop <= p.start && !last: // no usable end: it runs to the next one
			stop = min(out[i+1].start, p.start+maxGuessed)
		case stop <= p.start:
			stop = p.start + 30*60
		}
		if !last {
			stop = min(stop, out[i+1].start)
		}
		stop = min(stop, p.start+24*3600)
		if stop != p.stop {
			p.stop = stop
			b.stats.Repaired++
		}
	}
	c.progs = slices.Clip(out)
}

func (b *builder) finish() *Guide {
	arena := strings.Clone(b.descs.String())
	for c, list := range b.describe {
		for i, d := range list {
			if s := b.spans[d]; d != 0 {
				c.progs[i].desc = arena[s.off : s.off+s.n]
			}
		}
	}
	for _, c := range b.chans {
		b.repair(c)
	}
	return newGuide(b.chans, b.stats)
}
