// Package catalog keeps the household's catalog: it reads the engine's lists on a
// schedule, has the curator make channels, games, films and shows of them, joins
// the guide and the search index, and publishes the result as one immutable
// Snapshot that every request is answered from.
//
// Readers never wait for a refresh and never see half of one. A list that cannot
// be read, or comes back suspiciously short, changes nothing: the last good one
// stays, and Status says so in a sentence. A copy of the snapshot is kept in the
// store, so a restart answers at once.
package catalog

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Exploitacious/tallylamp/internal/curate"
	"github.com/Exploitacious/tallylamp/internal/guide"
	"github.com/Exploitacious/tallylamp/internal/img"
	"github.com/Exploitacious/tallylamp/internal/listings"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// Config is what Open needs.
type Config struct {
	Store *store.Store
	Log   *slog.Logger
	// Images gives artwork its ids; nil leaves artwork out.
	Images func() *img.Service
	// Settings reads the household's choices. It is asked before every build.
	Settings func(context.Context) (Settings, error)
	// Changed is called after a new snapshot is out and after Status changes. It
	// must not block.
	Changed func(Change)
	// Prepare gets a new snapshot before anybody else sees it, to make what the first
	// request would otherwise wait for. After an empty catalog it comes afterwards.
	Prepare func(*Snapshot)
	// Detailed is called when what the engine knows about one title has arrived.
	Detailed func(key string)
	// Calm says that nobody watches or records anything right now. Nil: titles are asked
	// about only when somebody opens them.
	Calm func() bool
	// Joins says that the engine makes one film of several copies when it is asked about
	// them. Then only one copy of a film is ever asked about, and only when somebody opens it.
	Joins func() bool
	// Moved is called when rows of the lists go by other numbers, from the old one to the new:
	// whoever keeps something by the number takes it along. It must not call the catalog.
	Moved func(map[model.SourceID]model.SourceID)
	// Wanted are the keys of titles people keep and watch, what matters most first.
	Wanted func(context.Context) ([]string, error)
	// Minutes is how long a film runs, the shortest and the longest cut; zeros when nobody knows. Nil:
	// the table that comes along (origin.Minutes).
	Minutes func(kind model.TitleKind, year int, names ...string) (least, most int)

	// How often the lists are read. Zero is the default.
	LiveEvery   time.Duration // 5 min: slot names carry the games
	GuideEvery  time.Duration // 4 h
	TitlesEvery time.Duration // 6 h

	Now func() time.Time // nil: the clock
}

// Change says what a new snapshot brought.
type Change struct {
	Snapshot bool // there is a new one
	Live     bool // channels or games moved
	Guide    bool // listings moved
	Titles   bool // films or shows moved
	Edits    bool // the house changed its channels or groups
}

// Catalog is the service. All methods are safe for concurrent use.
type Catalog struct {
	cfg Config
	log *slog.Logger
	now func() time.Time

	current atomic.Pointer[Snapshot]
	details details
	filler  filler
	formats formats
	numbers numbers
	told    atomic.Bool // the image service knows where every picture lives

	kick  chan struct{} // something is due earlier than planned
	stale chan struct{} // the search goes by an older snapshot's index

	// pub is held while a snapshot takes the place of another, and while the house's changes are
	// read: a reading of the lists and a change that come together both count (publish).
	pub   sync.Mutex
	edits atomic.Pointer[Edits]

	mu       sync.Mutex
	lister   model.Lister
	wait     chan struct{} // closed when the lister changes
	reads    [lists]read
	stage    string // what a first run is doing
	first    bool   // no complete catalog yet
	rebuild  bool   // settings or corrections changed
	renumber bool   // and the lineup is a new one
	health   curate.Health
	version  int64
	pending  *listings.Set // extra guides Run has not put to use yet

	// Only Run touches these.
	live    liveRows
	own     *guide.Guide     // the provider's
	extra   *listings.Set    // what the extra guides have
	last    *curate.Output   // the last run, for its titles and names
	decided *curate.Previous // what the last whole one gave names and numbers to; also what was saved of one
	fixes   []store.Regroup  // the corrections its titles were made with
	built   time.Time
}

// feed is one of the engine's lists.
type feed int

const (
	liveList feed = iota
	guideList
	titleList
	lists
)

// read is how reading a list has gone.
type read struct {
	good    time.Time // the last whole reading; zero: never
	due     time.Time // when to read it next
	fails   int       // in a row
	short   int       // times in a row it came back much shorter than before
	problem string    // a sentence, while the last attempt failed
	hash    uint64    // of the last whole reading
}

// Open reads the saved catalog back. It returns quickly and never fails for a
// damaged copy, which only means that everything is read again.
func Open(ctx context.Context, cfg Config) (*Catalog, error) {
	if cfg.Store == nil || cfg.Log == nil || cfg.Settings == nil {
		return nil, errors.New("catalog: a store, a log and settings are required")
	}
	if cfg.Images == nil {
		cfg.Images = func() *img.Service { return nil }
	}
	if cfg.Changed == nil {
		cfg.Changed = func(Change) {}
	}
	if cfg.Prepare == nil {
		cfg.Prepare = func(*Snapshot) {}
	}
	if cfg.Detailed == nil {
		cfg.Detailed = func(string) {}
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	c := &Catalog{cfg: cfg, log: cfg.Log, now: cfg.Now, kick: make(chan struct{}, 1), stale: make(chan struct{}, 1), wait: make(chan struct{}), first: true}
	c.details.init(c)
	c.recallFacts(ctx)
	set, err := cfg.Settings(ctx)
	if err != nil {
		return nil, fmt.Errorf("catalog: reading the household's settings: %w", err)
	}
	edits, err := readEdits(ctx, cfg.Store)
	if err != nil {
		return nil, err
	}
	c.edits.Store(edits)
	none := &curate.Output{}
	c.current.Store(c.make(0, &source{out: none}, newTitles(none, c.now()), set, nil, nil, nil, edits))
	c.restore(ctx, set)
	return c, nil
}

// Current is the snapshot to answer from. It is never nil; before the first
// reading it is empty.
func (c *Catalog) Current() *Snapshot { return c.current.Load() }

// Connect sets the engine to read, or takes it away with nil. A different engine
// is read at once; the catalog of the old one stays until the new one has
// answered.
func (c *Catalog) Connect(l model.Lister) {
	c.mu.Lock()
	c.lister = l
	close(c.wait)
	c.wait = make(chan struct{})
	for i := range c.reads {
		r := &c.reads[i]
		r.fails, r.problem, r.short = 0, "", 0
	}
	c.mu.Unlock()
	c.numbers.mu.Lock()
	clear(c.numbers.said) // another engine, other files
	c.numbers.mu.Unlock()
	c.nudge()
}

// Refresh reads every list again now. A list that came back short before is
// believed this time: somebody is asking for what the engine has.
func (c *Catalog) Refresh() {
	c.mu.Lock()
	for i := range c.reads {
		r := &c.reads[i]
		r.due, r.hash = time.Time{}, 0
		if r.short > 0 {
			r.short = believe
		}
	}
	c.mu.Unlock()
	c.nudge()
}

// Rebuild makes the catalog again from what was already read: after a change of
// the household's settings or of a correction.
func (c *Catalog) Rebuild() {
	c.mu.Lock()
	c.rebuild = true
	c.mu.Unlock()
	c.nudge()
}

func (c *Catalog) nudge() {
	select {
	case c.kick <- struct{}{}:
	default:
	}
}

// ---- status ----

// Status says how fresh the lists are.
type Status struct {
	State   string // "empty", "loading", "ready", "stale"
	Stage   string // while loading
	Problem string // a sentence
	Live    time.Time
	Guide   time.Time
	Titles  time.Time
	Health  curate.Health
}

// Status reports on the lists.
func (c *Catalog) Status() Status {
	s := c.current.Load()
	now := c.now()
	c.mu.Lock()
	defer c.mu.Unlock()
	out := Status{State: "ready", Stage: c.stage, Health: c.health, Live: c.reads[liveList].good, Guide: c.reads[guideList].good, Titles: c.reads[titleList].good}
	what := [lists]string{liveList: "channels", guideList: "guide", titleList: "movies and shows"}
	for i := range c.reads {
		r := &c.reads[i]
		if r.problem == "" {
			continue
		}
		out.State, out.Problem = "stale", r.problem
		if r.good.IsZero() {
			break
		}
		is := "are"
		if feed(i) == guideList {
			is = "is"
		}
		out.Problem += fmt.Sprintf(" The %s you see %s from %s ago.", what[i], is, ago(now.Sub(r.good)))
		break
	}
	switch {
	case len(s.Live.Channels) == 0 && len(s.Titles.All) == 0 && (out.Problem != "" || c.lister == nil):
		out.State = "empty"
	case c.first && out.Problem == "":
		out.State = "loading"
	}
	return out
}

// ago words an age: "3 hours".
func ago(d time.Duration) string {
	n, unit := int(d.Minutes()), "minute"
	switch {
	case d >= 48*time.Hour:
		n, unit = int(d.Hours()/24), "day"
	case d >= time.Hour:
		n, unit = int(d.Hours()+0.5), "hour"
	}
	if n = max(n, 1); n != 1 {
		unit += "s"
	}
	return fmt.Sprintf("%d %s", n, unit)
}

func (c *Catalog) setStage(s string) {
	c.mu.Lock()
	same := c.stage == s
	c.stage = s
	c.mu.Unlock()
	if !same {
		c.cfg.Changed(Change{})
	}
}

// ---- building ----

// build runs the curator over what was read and publishes the result. titles is
// nil when only the live rows moved.
func (c *Catalog) build(ctx context.Context, titles *titleRows, partial bool, ch Change) error {
	set, err := c.cfg.Settings(ctx)
	if err != nil {
		return fmt.Errorf("catalog: reading the household's settings: %w", err)
	}
	var moves map[model.SourceID]model.SourceID
	if titles != nil && !partial {
		if moves, err = c.follow(ctx, titles); err != nil { // before the corrections are read: they go by the row
			return err
		}
	}
	fixes, err := c.cfg.Store.Regroups(ctx)
	if err != nil {
		return fmt.Errorf("catalog: reading corrections: %w", err)
	}
	old := c.current.Load()
	in := curate.Input{
		Live: c.live.Rows, LiveCategories: c.live.Categories, Now: c.now(), Zone: set.Zone,
		Settings: curate.Settings{Languages: set.Languages, Countries: set.Countries, Market: set.Market},
	}
	for _, f := range fixes {
		in.Regroups = append(in.Regroups, curate.Regroup{Source: f.Source, Key: f.Key})
	}
	if c.decided != nil {
		in.Previous = c.decided
		if len(moves) > 0 { // the last snapshot has the same map, so it is not changed
			next := *in.Previous
			next.Rows = maps.Clone(next.Rows)
			for from, to := range moves {
				next.Rows[to] = next.Rows[from]
			}
			in.Previous = &next
		}
	}
	c.mu.Lock()
	if c.renumber && in.Previous != nil {
		next := *in.Previous
		next.Numbers = nil // another country or city is another lineup
		in.Previous = &next
	}
	c.renumber = false
	c.mu.Unlock()
	switch {
	case titles != nil:
		in.Films, in.FilmCategories, in.Series, in.SeriesCategories = titles.Films, titles.FilmCategories, titles.Series, titles.SeriesCategories
	case c.last != nil:
		in.Titles = c.last
	}
	out := curate.Run(in)
	for _, w := range out.Health.Warnings {
		c.log.Warn("catalog: the lists changed a lot", "what", w)
	}
	keep := old.Titles
	if titles != nil {
		c.overlay(ctx, out.Titles)
		c.registerTitles(out.Titles)
		keep = newTitles(&out, c.now())
		keep.Partial = partial
		c.fixes = titleFixes(fixes)
	}
	c.registerChannels(out.Channels)
	c.last = &out
	if !keep.Partial {
		c.decided = &out.Next
	}
	c.built = c.now()
	c.publish(&source{out: &out, live: c.live, had: old.Live.groups()}, keep, set, ch)
	c.pub.Lock()
	c.remember(ctx, c.current.Load())
	c.pub.Unlock()
	c.mu.Lock()
	whole := !keep.Partial && (titles != nil || !c.reads[titleList].good.IsZero())
	c.mu.Unlock()
	if !whole {
		return nil // half a catalog decides nothing about what people saved
	}
	moved, err := c.cfg.Store.Reconcile(ctx, c.current.Load())
	if err != nil {
		return fmt.Errorf("catalog: following saved keys: %w", err)
	}
	if moved > 0 {
		c.log.Info("catalog: saved keys followed a rename", "keys", moved)
		return c.Edited(ctx) // what the house decided may be among them
	}
	return nil
}

// publish makes a snapshot the current one. Its index is built first, so nobody
// waits for it, except when there was nothing to search before.
func (c *Catalog) publish(from *source, titles *Titles, set Settings, ch Change) {
	c.mu.Lock()
	c.health = from.out.Health
	c.mu.Unlock()
	hurry := len(c.current.Load().Live.Channels) == 0
	for {
		edits := c.edits.Load()
		s := c.snapshot(from, titles, set, c.own, c.extra, c.current.Load().shows, edits)
		warm := func() {
			s.warm()
			c.cfg.Prepare(s)
		}
		if !hurry {
			warm()
		}
		c.pub.Lock()
		if c.edits.Load() != edits { // somebody changed a channel meanwhile, and has been told so
			c.pub.Unlock()
			continue
		}
		c.current.Store(s)
		c.pub.Unlock()
		ch.Snapshot = true
		c.cfg.Changed(ch)
		if hurry {
			warm()
		}
		return
	}
}

func (s *Snapshot) warm() {
	s.Guide.Prepare()
	s.finder.Load().warm()
}

// republish publishes the same rows with other listings.
func (c *Catalog) republish(ch Change) {
	out := c.last
	if out == nil {
		out = &curate.Output{}
	}
	old := c.current.Load()
	c.publish(&source{out: out, live: c.live, had: old.from.had}, old.Titles, old.Settings, ch)
}

func (c *Catalog) registerChannels(list []model.Channel) {
	im := c.cfg.Images()
	if im == nil {
		return
	}
	parallel(len(list), func(i int) { list[i].LogoID = im.Register(img.Logo, list[i].LogoRef) })
}

func (c *Catalog) registerTitles(list []model.Title) {
	im := c.cfg.Images()
	if im == nil {
		return
	}
	parallel(len(list), func(i int) {
		t := &list[i]
		t.PosterID, t.BackdropID = im.Register(img.Poster, t.PosterRef), im.Register(img.Backdrop, t.BackdropRef)
	})
}

// Reregister tells a new image service where the artwork of the current catalog
// lives. The ids stay the same: they are made from the references.
func (c *Catalog) Reregister() {
	im, s := c.cfg.Images(), c.current.Load()
	if im == nil {
		return
	}
	c.told.Store(false)
	parallel(len(s.Live.Plain), func(i int) { im.Register(img.Logo, s.Live.Plain[i].LogoRef) }) // the others are among them
	parallel(len(s.Titles.All), func(i int) {
		im.Register(img.Poster, s.Titles.All[i].PosterRef)
		im.Register(img.Backdrop, s.Titles.All[i].BackdropRef)
	})
	c.details.forget()
	c.told.Store(true)
}

// FindArt says where a picture of the current catalog lives, by its id. It looks
// through everything, for the moment after a start in which the image service has
// not been told yet.
func (c *Catalog) FindArt(id string) (kind img.Kind, ref string, ok bool) {
	if c.told.Load() {
		return 0, "", false // then it is of another catalog, or made up
	}
	s := c.current.Load()
	for i := range s.Live.Plain {
		if x := &s.Live.Plain[i]; x.LogoID == id {
			return img.Logo, x.LogoRef, true
		}
	}
	for i := range s.Titles.All {
		switch x := &s.Titles.All[i]; id {
		case x.PosterID:
			return img.Poster, x.PosterRef, true
		case x.BackdropID:
			return img.Backdrop, x.BackdropRef, true
		}
	}
	return 0, "", false
}

// parallel runs fn for each of n items on every core.
func parallel(n int, fn func(i int)) {
	const workers, step = 8, 128
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(workers, 1+n/step) {
		wg.Go(func() {
			for {
				from := int(next.Add(step)) - step
				if from >= n {
					return
				}
				for i := from; i < min(from+step, n); i++ {
					fn(i)
				}
			}
		})
	}
	wg.Wait()
}

// settle returns memory after a large build: the raw rows are several times the
// size of what is kept of them.
func settle() { debug.FreeOSMemory() }

// rowsOf lists every row and the key it belongs to, from a saved catalog.
func rowsOf(out *curate.Output) map[model.SourceID]string {
	rows := make(map[model.SourceID]string, 3*len(out.Channels)+2*len(out.Titles))
	for _, chans := range [][]model.Channel{out.Channels, out.Dividers} {
		for i := range chans {
			for _, v := range chans[i].Variants {
				rows[v.Source] = chans[i].Key
			}
		}
	}
	for i := range out.Titles {
		for _, x := range out.Titles[i].Copies {
			rows[x.Source] = out.Titles[i].Key
		}
	}
	return rows
}

// Languages the titles come in and countries the channels come from, with how
// many of each, for the settings page.
func (s *Snapshot) Found() (languages, countries []Count) {
	n := map[string]int{}
	for i := range s.Titles.All {
		for _, l := range s.Titles.All[i].Langs {
			n[l]++
		}
	}
	for l, k := range n {
		languages = append(languages, Count{ID: l, Name: LanguageName(l), N: k})
	}
	for _, sc := range s.Live.Scopes {
		if sc.Kind == "country" {
			countries = append(countries, Count{ID: strings.ToUpper(strings.TrimPrefix(sc.ID, "country:")), Name: sc.Name, N: len(sc.Channels)})
		}
	}
	by := func(a, b Count) int { return b.N - a.N }
	slices.SortStableFunc(languages, func(a, b Count) int { return strings.Compare(a.ID, b.ID) })
	slices.SortStableFunc(languages, by)
	slices.SortStableFunc(countries, by)
	return languages, countries
}

// LanguageName is a language as people call it.
func LanguageName(code string) string { return text.LangName(code) }
