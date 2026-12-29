// Package app puts the server together: it gives each package what it needs from the
// others, answers the routes that need more than the store, and starts and stops
// everything in the right order.
//
// Files that begin with catalog hold one half: lists, artwork and browsing. Files that
// begin with playback hold the other: everything between POST /api/play and pixels.
package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/auth"
	"github.com/Exploitacious/tallylamp/internal/config"
	"github.com/Exploitacious/tallylamp/internal/listings"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/push"
	"github.com/Exploitacious/tallylamp/internal/recognize"
	"github.com/Exploitacious/tallylamp/internal/store"
	"github.com/Exploitacious/tallylamp/internal/upstream"
)

// Config is what the server is told from outside.
type Config struct {
	Store *store.Store
	Auth  *auth.Service
	Log   *slog.Logger

	DataDir  string // artwork, exports
	AppDir   string // the TV app to give; "": none
	MediaDir string // reel, films, recordings
	Web      fs.FS  // the built web app; nil: none

	BasePath  string
	PublicURL *url.URL
	Hosts     []string
	Version   string
	Demo      bool
	// PasswordSet: the environment sets the household password at every start.
	PasswordSet bool
	Engine      config.Engine   // what the environment says about the engine; it wins over what is saved
	Provider    config.Provider // for questions about files only
	Services    config.Services // stand-ins for the online services, for tests
	Lengths     config.Lengths  // and for the table of film lengths, by name

	FFmpeg     string           // "ffmpeg" when empty
	Ear        recognize.Tools  // what films are listened to with; without them they are not
	GPU        string           // render node; empty: none
	Dial       upstream.Config  // deadlines, for tests; the address and login are the household's
	ArchiveLag time.Duration    // for tests: how long after its end the provider's archive has a program
	StillAfter time.Duration    // for tests: see config.Config.TestStillAfter
	Now        func() time.Time // for tests: the clock the lists and pages go by; nil: the clock
}

// App is the server. Make it with New, serve it, call Run, and Close it when Run has
// returned.
type App struct {
	Catalog  *Catalog
	Playback *Playback

	cfg    Config
	hub    *api.Hub
	push   *push.Service
	srv    *api.Server
	guides *listings.Service // program guides beside the provider's
	homes  *typed            // the addresses adults typed
	saving sync.Mutex        // the household's settings
	ear    atomic.Pointer[string]
	online *services // subtitles and Trakt
}

// New opens everything that is on the disk. When it returns, the server answers from
// the catalog that was there when it stopped; the engine is not contacted before Run.
func New(ctx context.Context, cfg Config) (_ *App, err error) {
	for _, dir := range []string{cfg.DataDir, cfg.MediaDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("Can't create %s: %w", dir, err)
		}
	}
	homes, err := newTyped(ctx, cfg.Store, cfg.Log)
	if err != nil {
		return nil, err
	}
	a := &App{cfg: cfg, hub: api.NewHub(cfg.Log), homes: homes}
	defer func() {
		if err != nil {
			err = errors.Join(err, a.Close())
		}
	}()
	a.Catalog, err = NewCatalog(ctx, CatalogConfig{
		Store: cfg.Store, Log: cfg.Log, Hub: a.hub, Typed: homes, ImageDir: filepath.Join(cfg.DataDir, "img"),
		GuideChanged: func(ctx context.Context) { // not before Run
			a.guides.Wake()
			a.Playback.GuideChanged(ctx)
		},
		Calm:    func() bool { return a.Playback.Calm() }, // neither
		Joins:   func() bool { return a.Playback.Joins() },
		Moved:   func(moves map[model.SourceID]model.SourceID) { a.Playback.Moved(moves) },
		Minutes: standIn(cfg.Lengths),
		Now:     cfg.Now,
	})
	if err != nil {
		return a, err
	}
	if err := a.openGuides(); err != nil {
		return a, err
	}
	if a.push, err = push.New(ctx, cfg.Store, push.Options{Online: a.hub.Online, Log: cfg.Log}); err != nil {
		return a, err
	}
	if a.online, err = newServices(a); err != nil {
		return a, err
	}
	a.Playback, err = NewPlayback(ctx, PlaybackConfig{
		Subtitles: a.online, Watcher: a.online,
		Store: cfg.Store, Hub: a.hub, Catalog: a.Catalog.Playable(), Media: cfg.MediaDir, BasePath: cfg.BasePath,
		Log: cfg.Log, FFmpeg: cfg.FFmpeg, GPU: cfg.GPU, Dial: cfg.Dial, Provider: cfg.Provider, Typed: homes, Push: a.push, Auth: cfg.Auth, ArchiveLag: cfg.ArchiveLag, StillAfter: cfg.StillAfter,
	})
	if err != nil {
		return a, err
	}
	parts := a.Playback.Parts()
	a.Catalog.Parts(&parts)
	a.Catalog.Meet(a.Playback, parts.Line)
	parts.Importing = a.importing
	parts.Push = a.push
	parts.Secrets = func() []string { // what a screen's log must not repeat, beside what the store holds
		p := cfg.Provider
		out := []string{p.URL, p.Username, p.Password}
		for _, v := range cfg.Engine.Vars() {
			out = append(out, v.Value)
		}
		return out
	}
	parts.Find = func(ctx context.Context, who api.Who, text string) (string, bool) {
		return a.Catalog.Browse.Called(ctx, who.Viewer(), text)
	}
	parts.OnNow = func(channel string, at int64) (title string, start, stop int64, ok bool) {
		for _, p := range a.Catalog.Playable().Programs(channel, time.Unix(at, 0), time.Unix(at+1, 0)) {
			return p.Title, p.Start, p.Stop, true
		}
		return "", 0, 0, false
	}
	if cfg.PasswordSet {
		parts.PasswordSetBy = "TALLYLAMP_PASSWORD"
	}
	parts.SourceChanged = func(src store.Source) {
		if err := a.adopt(context.WithoutCancel(ctx), src); err != nil {
			cfg.Log.Error("app: connecting to the engine", "err", err) // the form checked it
		}
	}
	a.srv, err = api.New(api.Config{
		Store: cfg.Store, Auth: cfg.Auth, Log: cfg.Log, Events: a.hub, Web: cfg.Web, BasePath: cfg.BasePath, PublicURL: cfg.PublicURL,
		Hosts: cfg.Hosts, Version: cfg.Version, Demo: cfg.Demo, Parts: parts, AppDir: cfg.AppDir,
	})
	if err != nil {
		return a, err
	}
	a.Catalog.Browse.Routes(a.srv)
	a.Playback.Routes(a.srv)
	a.srv.Handle("GET /api/house", a.getHouse)
	a.srv.Handle("PUT /api/house", a.putHouse)
	a.srv.Handle("POST /api/house/refresh", a.refresh)
	a.guideRoutes()
	a.editRoutes()
	a.online.routes(a.srv)
	if missing := a.srv.Missing(); len(missing) > 0 {
		return a, fmt.Errorf("app: nothing answers %v", missing)
	}
	src, ok, err := cfg.Store.Source(ctx)
	if err != nil {
		return a, fmt.Errorf("app: reading the source: %w", err)
	}
	if ok {
		if err := a.adopt(ctx, src); err != nil {
			return a, err
		}
	}
	return a, nil
}

// importing holds still everything that keeps a part of what people decided in memory, while a file replaces it, and
// then has it read again (api.Parts.Importing). The catalog's own part is api.Parts.Imported and Regrouped.
func (a *App) importing(ctx context.Context) (func(context.Context, bool) error, error) {
	a.saving.Lock() // a page of settings that is being saved would write what it read of the household before
	playback, err := a.Playback.importing(ctx)
	if err != nil {
		a.saving.Unlock()
		return nil, err
	}
	return func(ctx context.Context, replaced bool) error {
		defer a.saving.Unlock()
		err := playback(ctx, replaced)
		if replaced {
			err = errors.Join(err, a.homes.imported(ctx))
			a.guides.Rematch() // the guides and the choices of them are the file's
		}
		return err
	}, nil
}

// adopt connects to the saved engine with what the environment says laid over it. That is
// kept, so that a line taken out of the environment leaves things as they were, to be changed
// in Settings.
func (a *App) adopt(ctx context.Context, saved store.Source) error {
	src, from := overlaid(saved, a.cfg.Engine)
	if len(from) > 0 {
		a.cfg.Log.Info("the engine's settings from the environment are used, and can't be changed in Settings", "set", strings.Join(from, ", "))
	}
	if src != saved {
		if err := a.cfg.Store.SetSource(ctx, src); err != nil {
			return err
		}
	}
	return a.connect(ctx, src)
}

// overlaid is a saved connection with what is set in the environment over it, and the names
// of that. A password belongs to its user name: a saved one is not sent to go with another.
func overlaid(saved store.Source, env config.Engine) (src store.Source, from []string) {
	src = saved
	for _, v := range env.Vars() {
		if v.Value != "" {
			from = append(from, v.Name)
		}
	}
	set := func(to *string, v string) bool {
		if v == "" || v == *to {
			return false
		}
		*to = v
		return true
	}
	if set(&src.TVUsername, env.TVUsername) {
		src.TVPassword = ""
	}
	set(&src.URL, env.URL)
	set(&src.Username, env.Username)
	set(&src.Password, env.Password)
	set(&src.AdminURL, env.AdminURL)
	set(&src.AdminKey, env.AdminKey)
	set(&src.TVPassword, env.TVPassword)
	return src, from
}

// connect points both halves at an engine: at every start, after the first setup and
// when an adult changes it.
func (a *App) connect(ctx context.Context, src store.Source) error {
	if err := a.Playback.SetSource(src); err != nil {
		return err
	}
	list, _ := a.Playback.Lister()
	return a.Catalog.Connect(ctx, src.URL, list)
}

// ServeHTTP answers every request.
func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) { a.srv.ServeHTTP(w, r) }

// Run does everything that is not an answer, until ctx ends. When it returns, every
// place is saved, the provider's connection is given back, and what screens were still
// waiting for has ended.
func (a *App) Run(ctx context.Context) {
	var wg sync.WaitGroup
	for _, run := range []func(context.Context){
		a.srv.Run, a.Playback.Run, a.Catalog.Run, a.guides.Run, a.lookIntoFilms, a.sweepSaved, a.online.trakt.Run,
		func(ctx context.Context) {
			a.cfg.Store.Maintain(ctx, filepath.Join(a.cfg.DataDir, "export"), a.cfg.Log)
		},
	} {
		wg.Go(func() { run(ctx) })
	}
	wg.Wait()
	if err := a.Playback.Close(); err != nil {
		a.cfg.Log.Error("app: closing what was playing", "err", err)
	}
	a.hub.Close()
	a.push.Close()
}

// Close finishes the files. Call it when nothing is served any more.
func (a *App) Close() error {
	var err error
	if a.online != nil {
		a.online.close()
	}
	if a.Playback != nil {
		err = a.Playback.Close()
	}
	if a.Catalog != nil {
		err = errors.Join(err, a.Catalog.Close())
	}
	return err
}
