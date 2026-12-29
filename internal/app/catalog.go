package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/browse"
	"github.com/Exploitacious/tallylamp/internal/catalog"
	"github.com/Exploitacious/tallylamp/internal/img"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// CatalogConfig is what NewCatalog needs.
type CatalogConfig struct {
	Store    *store.Store
	Log      *slog.Logger
	Hub      *api.Hub // nil: nobody is told
	Typed    *typed   // the addresses adults typed; nil: a list of its own
	ImageDir string   // "": no artwork
	// ImageBudget is bytes of artwork kept on disk; 0 is the image service's own.
	ImageBudget int64
	// House is the playing side; nil until there is one.
	House browse.House
	// GuideChanged is called after new listings or games are out, for the recorder.
	GuideChanged func(ctx context.Context)
	// Calm says that nobody watches or records; nil: titles are asked about only when opened.
	Calm func() bool
	// Joins says that the engine makes one film of the copies it is asked about.
	Joins func() bool
	// Moved is told when rows of the lists go by other numbers.
	Moved func(map[model.SourceID]model.SourceID)
	// Minutes is how long a film runs; nil: the table that comes along.
	Minutes func(kind model.TitleKind, year int, names ...string) (least, most int)
	Now     func() time.Time // nil: the clock
}

// Catalog is the catalog side of the server.
type Catalog struct {
	*catalog.Catalog
	Browse *browse.Browse

	cfg    CatalogConfig
	images atomic.Pointer[img.Service]
	engine string        // whose artwork images may fetch
	moved  chan struct{} // the guide or the games changed
}

// memoryLimit is where the garbage collector stops being lazy. Reading everything a
// large provider lists makes several times the garbage of what is kept, and the
// budget is 700 MB for the whole server (docs/PERFORMANCE.md). GOMEMLIMIT overrides it.
const memoryLimit = 560 << 20

// NewCatalog opens the saved catalog. It answers at once with what was there when
// the server stopped.
func NewCatalog(ctx context.Context, cfg CatalogConfig) (*Catalog, error) {
	if os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(memoryLimit)
	}
	if cfg.Typed == nil {
		var err error
		if cfg.Typed, err = newTyped(ctx, cfg.Store, cfg.Log); err != nil {
			return nil, err
		}
	}
	c := &Catalog{cfg: cfg, moved: make(chan struct{}, 1)}
	if err := c.openImages(ctx, ""); err != nil {
		return nil, err
	}
	var err error
	c.Catalog, err = catalog.Open(ctx, catalog.Config{
		Store: cfg.Store, Log: cfg.Log, Images: c.images.Load, Settings: catalogSettings(cfg.Store),
		Changed: c.changed, Prepare: c.prepare, Detailed: c.detailed, Calm: cfg.Calm, Joins: cfg.Joins, Moved: cfg.Moved, Wanted: func(ctx context.Context) ([]string, error) { return c.Browse.Wanted(ctx) }, Now: cfg.Now,
		Minutes: cfg.Minutes,
	})
	if err != nil {
		return nil, err
	}
	c.Browse, err = browse.New(browse.Config{Catalog: c.Catalog, Store: cfg.Store, Log: cfg.Log, Images: c.images.Load, House: cfg.House, Now: cfg.Now})
	return c, err
}

// openImages starts the artwork service for an engine: its address is the only
// private one that artwork is fetched from. Without one it takes the saved engine's.
func (c *Catalog) openImages(ctx context.Context, engine string) error {
	if c.cfg.ImageDir == "" {
		return nil
	}
	if engine == "" {
		src, _, err := c.cfg.Store.Source(ctx)
		if err != nil {
			return fmt.Errorf("app: reading the engine connection: %w", err)
		}
		engine = src.URL
	}
	old := c.images.Load()
	if old != nil && engine == c.engine {
		return nil
	}
	next, err := img.Open(img.Config{Dir: c.cfg.ImageDir, Budget: c.cfg.ImageBudget, Engine: engine, Home: c.cfg.Typed.at(engine), Log: c.cfg.Log, Find: c.findArt, Own: c.ownPicture})
	if err != nil {
		return err
	}
	c.engine = engine
	c.images.Store(next)
	if old != nil {
		return old.Close()
	}
	return nil
}

func (c *Catalog) findArt(id string) (img.Kind, string, bool) {
	if c.Catalog == nil {
		return 0, "", false // still opening
	}
	return c.FindArt(id)
}

// ownPicture is a picture somebody gave a channel.
func (c *Catalog) ownPicture(id string) ([]byte, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), readsLimit)
	defer cancel()
	body, err := c.cfg.Store.Picture(ctx, id)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		c.cfg.Log.Warn("catalog: a channel's own picture was not read", "err", err)
	}
	return body, err == nil
}

// Connect points the catalog at an engine: after the first setup, when the
// connection changes, and at every start.
func (c *Catalog) Connect(ctx context.Context, engine string, lister model.Lister) error {
	if err := c.openImages(ctx, engine); err != nil {
		return err
	}
	go c.Reregister()
	c.Catalog.Connect(lister)
	return nil
}

// Close stops artwork. Call it after everything that serves requests has stopped.
func (c *Catalog) Close() error {
	if im := c.images.Load(); im != nil {
		return im.Close()
	}
	return nil
}

const watchEvery = 3 * time.Hour

// Run keeps the catalog fresh until ctx ends.
func (c *Catalog) Run(ctx context.Context) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.Catalog.Run(ctx)
	}()
	tick := time.NewTicker(watchEvery)
	defer tick.Stop()
	first := time.After(2 * time.Minute) // the lists come before new episodes
	var logos sync.Once
	var warm sync.WaitGroup
	defer warm.Wait()
	for {
		select {
		case <-ctx.Done():
			<-done
			return
		case <-c.moved:
			if c.cfg.GuideChanged != nil {
				c.cfg.GuideChanged(ctx)
			}
			logos.Do(func() { warm.Go(func() { c.warmLogos(ctx) }) })
			continue
		case <-first:
		case <-tick.C:
		}
		shows, err := c.Browse.Watching(ctx)
		if err != nil {
			if ctx.Err() == nil {
				c.cfg.Log.Warn("catalog: reading which shows are watched", "err", err)
			}
			continue
		}
		c.KeepCurrent(ctx, shows)
	}
}

// warmLogos gets the logos of the everyday lineup before somebody looks at it: a few
// hundred, once, in the background.
func (c *Catalog) warmLogos(ctx context.Context) {
	im, s := c.images.Load(), c.Current()
	lineup, ok := s.Scope("mine")
	if im == nil || !ok {
		return
	}
	ids := make([]string, 0, len(lineup))
	for _, i := range lineup {
		ids = append(ids, s.Live.Channels[i].LogoID)
	}
	im.Warm(ctx, ids, logoWidth)
}

// logoWidth is the size most places ask for (web/src/lib/api/client.ts WIDTHS).
const logoWidth = 160

func (c *Catalog) prepare(s *catalog.Snapshot) {
	if c.Browse == nil {
		return // still opening
	}
	ctx, cancel := context.WithTimeout(context.Background(), readsLimit)
	defer cancel()
	if err := c.Browse.Prepare(ctx, s); err != nil {
		c.cfg.Log.Warn("catalog: the first shelves were not made ahead", "err", err)
	}
}

func (c *Catalog) changed(ch catalog.Change) {
	if ch.Live || ch.Guide {
		select {
		case c.moved <- struct{}{}:
		default:
		}
	}
	if c.cfg.Hub != nil && c.Catalog != nil { // nil while the saved one is being opened
		c.cfg.Hub.Broadcast("catalog", c.Status())
	}
}

// titleArrived is the "title" event: details are here, ask again.
type titleArrived struct {
	Key string `json:"key"`
}

func (c *Catalog) detailed(key string) {
	if c.cfg.Hub == nil {
		return
	}
	// Only to people who may know the title exists.
	for _, l := range c.cfg.Hub.Listening() {
		if l.Profile != "" && c.Browse.Allowed(context.Background(), l.Profile, key) {
			c.cfg.Hub.ToScreen(l.Screen, "title", titleArrived{key})
		}
	}
}

// Parts plugs the catalog side into the server.
func (c *Catalog) Parts(p *api.Parts) {
	p.Catalog, p.Home, p.Regrouped = catalogView{c}, homeView{c}, c.Rebuild
	p.Programs = c.Browse
	p.Locked, p.Shut, p.Imported = func() bool { return c.Current().Live.Locks() }, c.Browse.Shut, c.Edited
}

// ---- status ----

// Status is the state of the lists as the app shows it.
func (c *Catalog) Status() api.Catalog {
	s, now := c.Catalog.Status(), c.Current()
	h := &s.Health
	out := api.Catalog{State: s.State, Stage: s.Stage, Problem: s.Problem, Films: len(now.Titles.Films.Titles), Shows: len(now.Titles.Shows.Titles),
		Channels: h.Linear + h.Local + h.Loops + h.Teams, Events: h.Events - h.StaleEvents, RawRows: h.LiveRows + h.FilmRows + h.SeriesRows,
		Work: &api.Work{LiveRows: h.LiveRows, FilmRows: h.FilmRows, ShowRows: h.SeriesRows, Dividers: h.Dividers, EmptySlots: h.EmptySlots, Loops: h.Loops}}
	if f := c.Filling(); f.State != "" {
		out.Details = &api.DetailsWork{State: f.State, Known: f.Known, Of: f.Of, Today: f.Today, Most: f.Most}
	}
	if !s.Live.IsZero() {
		out.Updated = s.Live.Unix()
	}
	if !s.Guide.IsZero() {
		out.Guide = s.Guide.Unix()
	}
	return out
}

type catalogView struct{ c *Catalog }

func (v catalogView) Status() api.Catalog { return v.c.Status() }

func (v catalogView) Item(key, sees string) (api.Item, bool) { return v.c.Browse.Item(key, sees) }

type homeView struct{ c *Catalog }

func (v homeView) Home(ctx context.Context, who api.Who) (*api.Home, error) {
	return v.c.Browse.Home(ctx, who.Viewer())
}
