// Package browse is the catalog as one person sees it: cards with their marks,
// Home, the guide, games, the walls and pages of films and shows, search and what
// they keep. Everything is answered from the current catalog snapshot and the
// store, never from the engine.
package browse

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/catalog"
	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/img"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
	"github.com/Exploitacious/tallylamp/internal/taste"
)

// House is what the playing side of the server knows and a page shows. All of it
// is answered from memory.
type House interface {
	// Line is the lamp as this person may see it.
	Line(who model.Viewer) *api.Line
	// Films lists every film and episode with bytes on the disk, last watched first.
	Films() []model.FilmStatus
	// Film is one of them; zero when nothing of it is here.
	Film(src model.SourceID) model.FilmStatus
	// Recordings lists those this person may see, running and coming ones first.
	Recordings(who model.Viewer) []api.Recording
	// Reel is what the disk holds of a channel, newest stretch first.
	Reel(channel string) []model.Stretch
	// Measured is what playing a source really showed.
	Measured(src model.SourceID) (model.Quality, bool)
	// Limits are what a screen outside the house may use, in kbit/s (0: no limit), and what the
	// provider has sent lately, in bytes per second (0: not known).
	Limits() (awayKbps int, speed int64)
}

// opener is a House that knows what plays on a screen that was let in there with a PIN: its key, or "".
type opener interface {
	OpenHere(who model.Viewer) string
}

// Config is what New needs.
type Config struct {
	Catalog *catalog.Catalog
	Store   *store.Store
	Log     *slog.Logger
	Images  func() *img.Service // nil: no artwork
	House   House               // nil: nothing plays, nothing is in the house
	Now     func() time.Time    // nil: the clock
}

// Browse answers. All methods are safe for concurrent use.
type Browse struct {
	cat    *catalog.Catalog
	st     *store.Store
	log    *slog.Logger
	images func() *img.Service
	house  House
	now    func() time.Time

	mu     sync.Mutex
	people map[string]*person
	picks  map[pickKey]*picks

	games   []trait // of the events of gamesOf
	gamesOf *catalog.Live
}

// New returns a Browse over a catalog.
func New(c Config) (*Browse, error) {
	if c.Catalog == nil || c.Store == nil || c.Log == nil {
		return nil, errors.New("browse: a catalog, a store and a log are required")
	}
	b := &Browse{cat: c.Catalog, st: c.Store, log: c.Log, images: c.Images, house: c.House, now: c.Now,
		people: map[string]*person{}, picks: map[pickKey]*picks{}}
	if b.images == nil {
		b.images = func() *img.Service { return nil }
	}
	if b.house == nil {
		b.house = nobody{}
	}
	if b.now == nil {
		b.now = time.Now
	}
	return b, nil
}

// Meet sets the playing side when it is made after this one. Call it before the
// first request.
func (b *Browse) Meet(h House) { b.house = h }

// nobody is a house without a playing side.
type nobody struct{}

func (nobody) Line(model.Viewer) *api.Line                   { return nil }
func (nobody) Films() []model.FilmStatus                     { return nil }
func (nobody) Film(model.SourceID) model.FilmStatus          { return model.FilmStatus{} }
func (nobody) Recordings(model.Viewer) []api.Recording       { return nil }
func (nobody) Reel(string) []model.Stretch                   { return nil }
func (nobody) Limits() (int, int64)                          { return 0, 0 }
func (nobody) Measured(model.SourceID) (model.Quality, bool) { return model.Quality{}, false }

// ---- people ----

// person is what somebody decided, held in memory until they decide something
// else. It never changes once it is built, except for the parts behind once.
type person struct {
	id        string
	rev       uint64
	reach     catalog.Reach
	prefs     api.Prefs
	wish      copies.Wish // the same, as copies are chosen by
	favorites []store.Item
	fav       map[string]bool
	own       map[string]bool // channels in their favorites and lists
	watchlist []store.Item
	listed    map[string]bool
	saved     map[string]bool  // the programs on their list, by channel@start
	hidden    map[string]bool  // channels
	groups    map[string]bool  // hidden provider groups
	aside     map[string]int64 // shows not to offer, since when
	follows   []store.Item
	followed  map[string]bool
	reminders []store.Reminder
	lists     []store.List
	marks     store.Marks
	recent    []string            // the channels they watched last, newest first
	sorts     map[string]string   // of the guide's lists, by scope
	hand      map[string][]string // and the order they made by hand
	watched   []store.Watched     // the last few months, newest first
	watchedAt time.Time
	judged    []store.Verdict // what they said about films and shows, newest first
	verdicts  map[string]bool // the same by key; true: not for them
	sat       map[string]bool // films and shows they gave a quarter of an hour

	mu   sync.Mutex
	seen map[*catalog.Wall]catalog.Bits
	secs map[string]float64 // watched per channel key; nil until the guide is sorted by it

	shown   map[string][]int32 // the lists of channels as they see them (view.scope)
	shownOf *catalog.Snapshot
	handAt  map[string][]int32 // where the channels are that they put in order (view.handMade)
	handOf  *catalog.Snapshot

	taste   *taste.Profile
	tasteOf *taste.Index
	kept    map[*catalog.Wall]catalog.Bits

	guesses   map[int]guess // by place in Titles.All, of the taste guessesOf
	guessesOf *taste.Profile
}

// Reach is how far a profile sees into the catalog.
func Reach(kind, sees string) catalog.Reach {
	switch {
	case kind == store.Adult:
		return catalog.Everyone
	case sees == store.SeesFamily:
		return catalog.Family
	}
	return catalog.Kids
}

// historyAge is how long the copy of somebody's history may lag behind: it only
// tells what they usually watch, and playing adds to it every few seconds.
const historyAge = 10 * time.Minute

// person reads what a profile decided, from memory when nothing changed.
func (b *Browse) person(ctx context.Context, id string) (*person, error) {
	rev := b.st.Rev(id) // before reading: a change while we read is then seen next time
	b.mu.Lock()
	p := b.people[id]
	b.mu.Unlock()
	if p != nil && p.rev == rev && b.now().Sub(p.watchedAt) < historyAge {
		return p, nil
	}
	pr, err := b.st.Profile(ctx, id)
	if err != nil {
		return nil, err
	}
	old := p
	p = &person{id: id, rev: rev, reach: Reach(pr.Kind, pr.Sees), fav: map[string]bool{}, own: map[string]bool{}, listed: map[string]bool{}, saved: map[string]bool{}, hidden: map[string]bool{},
		groups: map[string]bool{}, aside: map[string]int64{}, followed: map[string]bool{}, seen: map[*catalog.Wall]catalog.Bits{}, kept: map[*catalog.Wall]catalog.Bits{}, watchedAt: b.now()}
	var hidden []store.Item
	for _, read := range []func() error{
		func() (err error) { p.prefs, err = api.ReadPrefs(ctx, b.st, id); p.wish = p.prefs.Wish(); return },
		func() (err error) { p.favorites, err = b.st.Favorites(ctx, id); return },
		func() (err error) { p.watchlist, err = b.st.Watchlist(ctx, id); return },
		func() error {
			all, err := b.st.SavedPrograms(ctx, id)
			for _, x := range all {
				p.saved[savedKey(x.Channel, x.Start)] = true
			}
			return err
		},
		func() (err error) { hidden, err = b.st.Hidden(ctx, id); return },
		func() (err error) { p.follows, err = b.st.Follows(ctx, id); return },
		func() (err error) { p.reminders, err = b.st.Reminders(ctx, id); return },
		func() (err error) { p.judged, err = b.st.Verdicts(ctx, id); return },
		func() (err error) { p.lists, err = b.st.Lists(ctx, id); return },
		func() (err error) { p.marks, err = b.st.SeenMarks(ctx, id); return },
		func() (err error) { p.recent, err = b.st.RecentChannels(ctx, id, recentShown); return },
		func() (err error) { p.sorts, p.hand, err = b.st.Sorts(ctx, id); return },
		func() (err error) {
			if old != nil && old.rev == rev {
				p.watched = nil
			}
			p.watched, _, err = b.st.History(ctx, id, 0, 400)
			return
		},
	} {
		if err := read(); err != nil {
			return nil, fmt.Errorf("browse: reading what a person saved: %w", err)
		}
	}
	if old != nil && old.rev == rev && slices.EqualFunc(old.watched, p.watched, func(a, b store.Watched) bool { return a.ID == b.ID && a.Secs == b.Secs }) {
		old.mu.Lock() // nothing they did since says anything new about what they like
		p.taste, p.tasteOf, p.guesses, p.guessesOf = old.taste, old.tasteOf, maps.Clone(old.guesses), old.guessesOf
		old.mu.Unlock()
	}
	p.verdicts, p.sat = map[string]bool{}, map[string]bool{}
	for _, it := range p.judged {
		p.verdicts[it.Key] = it.Less
	}
	gave := map[string]float64{}
	for _, w := range p.watched {
		root, _ := catalog.Root(b.st.Resolve(w.Key))
		if gave[root] += w.Secs; gave[root] >= 15*60 {
			p.sat[root] = true
		}
	}
	for _, it := range p.favorites {
		p.fav[it.Key], p.own[it.Key] = true, true
	}
	for i := range p.lists {
		for _, it := range p.lists[i].Items {
			p.own[it.Key] = true
		}
	}
	for _, it := range p.watchlist {
		p.listed[it.Key] = true
	}
	for _, it := range p.follows {
		p.followed[it.Key] = true
	}
	for _, it := range hidden {
		switch kind, rest, _ := strings.Cut(it.Key, ":"); kind + ":" {
		case "group:":
			p.groups[rest] = true
		case store.SetAside:
			p.aside[rest] = it.Added
		default:
			p.hidden[it.Key] = true
		}
	}
	b.mu.Lock()
	b.people[id] = p
	b.mu.Unlock()
	return p, nil
}

// hides reports whether a person does not want to see a channel in lists. One in
// several provider groups goes only when they hid all of them.
func (p *person) hides(c *model.Channel) bool {
	if p.hidden[c.Key] {
		return true
	}
	if len(p.groups) == 0 || len(c.Groups) == 0 {
		return false
	}
	for _, g := range c.Groups {
		if !p.groups[g] {
			return false
		}
	}
	return true
}

// keptOn lists what of a wall is theirs already: saved, watched or marked. Its language hides
// none of it.
func (p *person) keptOn(w *catalog.Wall, s *catalog.Snapshot) catalog.Bits {
	p.mu.Lock()
	defer p.mu.Unlock()
	if b, ok := p.kept[w]; ok {
		return b
	}
	b := catalog.NewBits(len(w.Titles))
	keep := func(key string) {
		root, _ := catalog.Root(s.Resolve(key))
		if i, ok := s.TitleAt(root); ok && i >= w.First && i < w.First+len(w.Titles) {
			b.Set(i - w.First)
		}
	}
	for _, it := range p.watchlist {
		keep(it.Key)
	}
	for key := range p.marks {
		keep(key)
	}
	for key := range p.verdicts {
		keep(key)
	}
	for i := range p.watched {
		keep(p.watched[i].Key)
	}
	if len(p.kept) > 2 { // walls of older snapshots
		clear(p.kept)
	}
	p.kept[w] = b
	return b
}

// seenOn lists what they have watched of a wall, for the "unseen" filter.
func (p *person) seenOn(w *catalog.Wall, s *catalog.Snapshot) catalog.Bits {
	p.mu.Lock()
	defer p.mu.Unlock()
	if b, ok := p.seen[w]; ok {
		return b
	}
	b := catalog.NewBits(len(w.Titles))
	for key, m := range p.marks {
		if i, ok := s.TitleAt(key); ok && m.Seen && i >= w.First && i < w.First+len(w.Titles) {
			b.Set(i - w.First)
		}
	}
	if len(p.seen) > 2 { // walls of older snapshots
		clear(p.seen)
	}
	p.seen[w] = b
	return b
}

// ---- one request ----

// view is one answer being made: a snapshot, a person and a moment, so that
// everything on a page agrees.
type view struct {
	b   *Browse
	s   *catalog.Snapshot
	p   *person
	who model.Viewer
	im  *img.Service
	at  time.Time
	now int64

	known      map[*catalog.Wall]*catalog.Formats
	here       map[string]bool // keys of what is whole on the disk; built when first asked
	recordings []api.Recording // those they may see; read when first asked
}

func (b *Browse) view(ctx context.Context, who model.Viewer) (*view, error) {
	p, err := b.person(ctx, who.Profile)
	if err != nil {
		return nil, err
	}
	// A PIN for one channel is good for two minutes, and what it was for plays on. Whoever watches it reads what it is, in every
	// list. That is for reading alone: what is asked to be done with it goes by the PIN (Shut).
	if o, ok := b.house.(opener); ok && who.Shut && who.Opened == "" {
		who.Opened = o.OpenHere(who)
	}
	at := b.now()
	return &view{b: b, s: b.cat.Current(), p: p, who: who, im: b.images(), at: at, now: at.Unix()}, nil
}

// may reports whether this person may see and play a key. A locked channel is seen, with nothing
// about what is on; a game is what is on, so one that is on locked channels alone is not.
func (v *view) may(key string) bool {
	return v.s.Allows(v.p.reach, key) && !(strings.HasPrefix(key, "e:") && v.shutKey(key))
}

// forAdults reports whether something is for adults only. Home, games and numbers
// leave it out for everybody: it is there when it is asked for by its own name.
func (v *view) forAdults(key string) bool {
	return !v.s.Allows(catalog.Family, key) && v.s.Has(rootOf(key))
}

func rootOf(key string) string {
	root, _ := catalog.Root(key)
	return root
}

// zone is the household's.
func (v *view) zone() *time.Location { return v.s.Settings.Zone }

// speaks reports whether a title belongs in this person's lists by its language: it has a copy
// in one of theirs, and it is not left out by what they want to follow.
func (v *view) speaks(t *model.Title) bool {
	langs := v.p.prefs.Languages
	if len(t.Langs) > 0 && !slices.ContainsFunc(copies.Tongues(t), func(l string) bool { return copies.Understood(l, langs) }) {
		return false
	}
	w, _ := v.wall(t.Kind)
	i, ok := v.s.TitleAt(t.Key)
	return !ok || !v.leaves(w).Has(i-w.First)
}

// Prefs.Follow: what lists leave out.
const (
	followSpoken = "spoken" // what is not spoken in a language of theirs, dubbed or not
	followAll    = "all"    // nothing
)

// leaves are the titles of a wall that this person's lists leave out because they could not
// follow them. What nobody knows about is never one of them.
func (v *view) leaves(w *catalog.Wall) catalog.Bits {
	switch v.p.prefs.Follow {
	case followAll:
		return nil
	case followSpoken:
		return v.formats(w).Foreign
	}
	return v.formats(w).Lost
}

// doubts reports whether nobody can say that this person could follow a title. It is in the lists
// all the same, but a shelf is a promise.
func (v *view) doubts(t *model.Title) bool {
	if v.p.prefs.Follow == followAll {
		return false
	}
	w, _ := v.wall(t.Kind)
	i, ok := v.s.TitleAt(t.Key)
	return ok && v.formats(w).Doubt.Has(i-w.First)
}

// strange reports whether a channel is in a language this person does not follow. Subtitles are
// no help: channels hardly have them.
func (v *view) strange(c *model.Channel) bool {
	return c.Lang != "" && v.p.prefs.Follow != followAll && !copies.Understood(c.Lang, v.p.prefs.Languages)
}

// speech is what somebody gets of a title. eps are its episodes, when they are known: what the
// file of one says holds for the row it came with.
func (v *view) speech(t *model.Title, eps []model.Episode) copies.Speech {
	return copies.Follow(t, func(c *model.Copy) *model.Facts {
		for i := range eps {
			for k := range eps[i].Copies {
				if x := &eps[i].Copies[k]; x.Of == c.Source {
					if f := v.b.cat.EpisodeFacts(x); f.Whole() {
						return f
					}
				}
			}
		}
		return v.b.cat.Facts(c.Source)
	}, v.p.prefs.Languages)
}

// inHouse reports whether something plays without the line.
func (v *view) inHouse(key string) bool {
	if v.here == nil {
		v.here = map[string]bool{}
		for _, f := range v.b.house.Films() {
			if f.Complete {
				if key, ok := v.keyOf(f.Source); ok && !v.notTheFilm(context.Background(), f.Source, key) {
					v.here[key] = true
				}
			}
		}
	}
	return v.here[key]
}

// keyOf names what a source on the disk is: a film, or an episode of a show whose
// details have been read.
func (v *view) keyOf(src model.SourceID) (string, bool) {
	if key, ok := v.b.cat.EpisodeKey(src); ok {
		return key, true
	}
	return v.s.KeyOf(src)
}

// ---- answers that are refusals ----

func gone(what string) error {
	return &api.Fail{Status: http.StatusNotFound, Code: "not_found", Message: what + " no longer exists."}
}

func tooMuch(message string) error {
	return &api.Fail{Status: http.StatusUnprocessableEntity, Code: "too_large", Message: message}
}

// shutAt refuses something on a channel that is locked, with the key a PIN is to be typed for.
func shutAt(key string) error {
	return &api.Fail{Status: http.StatusForbidden, Code: "locked", Message: "Enter an adult PIN to unlock this.", Key: key}
}

func bad(message string) error {
	return &api.Fail{Status: http.StatusBadRequest, Code: "bad_request", Message: message}
}
