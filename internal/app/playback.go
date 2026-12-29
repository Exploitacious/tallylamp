package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/auth"
	"github.com/Exploitacious/tallylamp/internal/config"
	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/engine/dispatcharr"
	"github.com/Exploitacious/tallylamp/internal/film"
	"github.com/Exploitacious/tallylamp/internal/keep"
	"github.com/Exploitacious/tallylamp/internal/line"
	"github.com/Exploitacious/tallylamp/internal/live"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/play"
	"github.com/Exploitacious/tallylamp/internal/push"
	"github.com/Exploitacious/tallylamp/internal/store"
	"github.com/Exploitacious/tallylamp/internal/upstream"
)

// PlaybackCatalog is what playing needs from the catalog half. Everything answers
// from the current snapshot.
type PlaybackCatalog interface {
	play.Catalog
	play.Guardian
	// Item is a key with the rows behind it, for what is saved about it.
	Item(key string, restricted bool) (api.Item, bool)
	// Find is the key of the channel, film, show or episode a source belongs to.
	Find(src model.SourceID) (key string, ok bool)
	rows
	// Listings is Programs with everything the guide tells about each.
	Listings(channel string, from, to time.Time) []model.Program
	// FindShows looks for a show by its name in the guide.
	FindShows(who model.Viewer, q string) api.SeriesFind
	// Named is what a film or an episode another app plays is called here, and its key
	// when it is in the lists.
	Named(dispatcharr.Listed) (title, key string)
	// Learn takes in what the header of a copy says.
	Learn(ctx context.Context, src model.SourceID, f model.Facts)
}

// PlaybackConfig is what NewPlayback needs. All but the last group is required.
type PlaybackConfig struct {
	Store    *store.Store
	Hub      *api.Hub
	Catalog  PlaybackCatalog
	Media    string // directory for the reel, films and recordings
	BasePath string

	Log      *slog.Logger
	FFmpeg   string          // "ffmpeg" when empty; it does not have to exist
	GPU      string          // render node; empty: none
	Dial     upstream.Config // deadlines, for tests; the address and login are the household's
	Provider config.Provider
	Typed    *typed        // the addresses adults typed; nil: a list of its own
	Push     *push.Service // for screens where the app is closed; nil: they are not told
	Auth     *auth.Service // shuts again what a PIN had opened; nil: that waits for its time

	ArchiveLag time.Duration // for tests; see keep.Options
	StillAfter time.Duration // for tests; see play.Options.TestStillAfter

	Subtitles play.Subtitles // nil: the house keeps none
	Watcher   play.Watcher   // nil: nobody counts what was watched
}

// Playback is the playing half of the server.
type Playback struct {
	settled atomic.Pointer[map[string]bool] // addresses of devices that have a name, or need none
	c       PlaybackConfig
	log     *slog.Logger
	room    *engineRoom
	line    *line.Line
	reel    *reel
	film    *film.Store
	keep    *keep.Keeper
	play    *play.Player

	facts  *facts
	house  atomic.Pointer[api.House]
	closed func() error
	stop   context.CancelFunc

	othersSeen atomic.Bool // another app has been on the line, now or some day
	ctx        context.Context
}

// NewPlayback opens the directories and gets everything ready. Nothing contacts the
// engine before SetSource. Call Run, and Close after it has returned.
func NewPlayback(ctx context.Context, c PlaybackConfig) (*Playback, error) {
	if c.Log == nil {
		c.Log = slog.New(slog.DiscardHandler)
	}
	if c.FFmpeg == "" {
		c.FFmpeg = "ffmpeg"
	}
	if c.Typed == nil {
		var err error
		if c.Typed, err = newTyped(ctx, c.Store, c.Log); err != nil {
			return nil, err
		}
	}
	p := &Playback{c: c, log: c.Log, room: &engineRoom{log: c.Log, dial: c.Dial, info: c.Provider, rows: c.Catalog, homes: c.Typed}}
	p.ctx, p.stop = context.WithCancel(context.Background())
	p.closed = sync.OnceValue(p.close)
	h, err := ReadHouse(ctx, c.Store)
	if err != nil {
		return nil, err
	}
	p.house.Store(&h)
	for _, dir := range []string{"reel", "film", "keep"} {
		if err := os.MkdirAll(filepath.Join(c.Media, dir), 0o700); err != nil {
			return nil, fmt.Errorf("app: making the media directory: %w", err)
		}
	}
	p.line = line.New(nil, c.Log)
	p.line.Background(p.mayFetch)
	gate := p.line.Gate(p.room)
	if err := p.open(ctx, gate, h); err != nil {
		return nil, errors.Join(err, p.Close())
	}
	return p, nil
}

func (p *Playback) open(ctx context.Context, gate model.Opener, h api.House) error {
	kept, err := newDrawer(filepath.Join(p.c.Media, "keep"))
	if err != nil {
		return err
	}
	facts, err := newFacts(ctx, p.c.Store, p.c.Catalog, p.log)
	if err != nil {
		return err
	}
	p.facts = facts
	ffmpeg := p.c.FFmpeg
	if !works(ffmpeg) {
		p.log.Warn("ffmpeg is not here: channels and films a screen can't decode won't play")
		ffmpeg = ""
	}
	lv, err := live.New(live.Config{
		Root: filepath.Join(p.c.Media, "reel"), Open: gate, FFmpeg: ffmpeg, GPU: p.c.GPU, Log: p.log,
		Hours: time.Duration(h.ReelHours) * time.Hour, Bytes: int64(h.ReelGB) * GB,
		OnQuality: func(src model.SourceID, _ string, q model.Quality) { facts.measured(src, q) },
	})
	if err != nil {
		return err
	}
	p.reel = &reel{Reel: lv, kept: kept, away: func() int { return p.house.Load().AwayKbps }, log: p.log}
	p.reel.hold()
	if p.film, err = film.New(film.Options{
		Dir: filepath.Join(p.c.Media, "film"), Budget: int64(h.FilmGB) * GB, Upstream: gate, Background: p.fetchGrant,
		OnInfo: func(src model.SourceID, i model.FilmInfo) { p.c.Catalog.Learn(p.ctx, src, copies.Of(i)) },
		Which:  p.c.Catalog.HeldFile, FFmpeg: p.c.FFmpeg, Render: p.c.GPU, Log: p.log,
	}); err != nil {
		return err
	}
	if p.keep, err = keep.New(ctx, keep.Deps{Line: p.line, Reel: p.reel, Guide: p.c.Catalog, Store: recordings{p.c.Store}},
		keep.Options{Zone: p.zone, Pads: p.pads, Age: p.age, ArchiveLag: p.c.ArchiveLag, Log: p.log, Changed: func() { p.c.Hub.Broadcast("changed", api.Changed{What: "recordings"}) }, Clock24: func(profile string) bool {
			asked, done := context.WithTimeout(p.ctx, storeWait)
			defer done()
			return p.clock24(asked, model.Viewer{Profile: profile})
		}}); err != nil {
		return err
	}
	p.play = play.New(play.Deps{
		Line: p.line, Catalog: p.c.Catalog, Store: facts, Live: p.reel, Films: films{p.film, func() int { return p.house.Load().AwayKbps }},
		Recordings: p.keep, Hub: hub{p.c.Hub, p.c.Store, p.log, p.c.Push}, Subtitles: p.c.Subtitles, Watcher: p.c.Watcher,
	}, play.Options{Unnamed: p.unnamed, TestStillAfter: p.c.StillAfter, Base: p.c.BasePath, Zone: p.zone, Log: p.log, AwayKbps: func() int { return p.house.Load().AwayKbps }})
	p.keep.Meet(p.play)
	return nil
}

// Run plays, records and watches the line until ctx ends. Every place is saved when
// it returns.
func (p *Playback) Run(ctx context.Context) {
	defer p.stop()
	var wg sync.WaitGroup
	for _, run := range []func(context.Context){p.play.Run, p.keep.Run, p.room.run, p.room.askProvider, p.room.askEnds, p.logLine, p.careForScreens} {
		wg.Go(func() { run(ctx) })
	}
	wg.Wait()
}

// Close gives the line back and finishes the files. Reads that still wait for bytes
// end. The second call does nothing.
func (p *Playback) Close() error { return p.closed() }

func (p *Playback) close() error {
	p.stop()
	var err error
	if p.film != nil {
		err = p.film.Close()
	}
	if p.reel != nil {
		p.reel.Close()
	}
	p.line.Close()
	return err
}

// Calm says that nobody watches or records anything, here or in another app: a good moment
// to ask the engine about something that can wait.
func (p *Playback) Calm() bool {
	if _, on := p.keep.Running(); on || p.play.Watching() {
		return false
	}
	st := p.line.Status()
	if st.Sees && st.State == model.LineUnknown { // nobody has looked for a while
		ctx, cancel := context.WithTimeout(p.ctx, 5*time.Second)
		p.line.Look(ctx)
		cancel()
		st = p.line.Status()
	}
	return st.State == model.LineFree || !st.Sees && st.Use.Use == ""
}

// SetSource connects to another engine, or to the same one with other logins. What
// plays now goes on until it needs something.
func (p *Playback) SetSource(src store.Source) error {
	c, err := p.room.connect(src, p.name, p.c.Catalog.Named)
	if err != nil {
		return err
	}
	p.line.SetEngine(c.watcher())
	p.nameDevices(p.ctx)
	return nil
}

// name is what a live source is called, for streams other apps have open.
func (p *Playback) name(src model.SourceID) (title, channel string) {
	key, ok := p.c.Catalog.Find(src)
	if !ok {
		return "", ""
	}
	ch, ok := p.c.Catalog.Channel(key)
	if !ok {
		return "", ""
	}
	return ch.Name, ch.Key
}

// GuideChanged matches series and moved games against the guide as it is now. Call it
// after each refresh of the catalog.
func (p *Playback) GuideChanged(ctx context.Context) { p.keep.GuideChanged(ctx) }

// Lister reads the lists of the engine that is connected; ok is false before there is
// one. It changes with SetSource, so take it anew for each sync.
func (p *Playback) Lister() (model.Lister, bool) {
	c := p.room.now.Load()
	if c == nil {
		return nil, false
	}
	return lister{c.own, c, p.c.Catalog}, true
}

// Films lists what is in the house, at least in part, most recently watched first.
func (p *Playback) Films() []model.FilmStatus { return p.film.List() }

// FilmStatus is how much of one film is here.
func (p *Playback) FilmStatus(src model.SourceID) model.FilmStatus { return p.film.Status(src) }

// OnReel are the stretches of a channel that are on the disk.
func (p *Playback) OnReel(channel string) []model.Stretch { return p.reel.Span(channel) }

// Recordings are those this person may see.
func (p *Playback) Recordings(who model.Viewer) []api.Recording { return p.keep.List(who) }

// Moved follows films and episodes that the engine has under other numbers now.
func (p *Playback) Moved(moves map[model.SourceID]model.SourceID) {
	p.film.Move(moves)
	p.facts.moved(moves)
}

// Measured is what playing a source really showed.
func (p *Playback) Measured(src model.SourceID) (model.Quality, bool) {
	return p.facts.Measured(src)
}

// OpenHere is what plays on somebody's screen behind a lock that a PIN has opened there.
func (p *Playback) OpenHere(who model.Viewer) string { return p.play.OpenHere(who) }

// Limits are what a screen outside the house may use, and what the provider has sent lately.
func (p *Playback) Limits() (awayKbps int, speed int64) {
	return p.house.Load().AwayKbps, p.play.Speed()
}

// ---- the household's settings ----

// GB is what disks are sold and shown in.
const GB = 1_000_000_000

// settings takes what an adult saved.
func (p *Playback) settings(ctx context.Context, h api.House) {
	p.house.Store(&h)
	p.reel.SetLimits(time.Duration(h.ReelHours)*time.Hour, int64(h.ReelGB)*GB)
	p.film.SetBudget(int64(h.FilmGB) * GB)
	p.nameDevices(ctx)
	p.keep.Reconsider(ctx) // the list says at once what goes when
}

// age is after how many days the house lets single recordings go, and since when.
func (p *Playback) age() (days int, since time.Time) {
	h := p.house.Load()
	if h.RecordDays <= 0 {
		return 0, time.Time{}
	}
	return h.RecordDays, time.Unix(h.RecordSince, 0)
}

func (p *Playback) zone() *time.Location { return zoneOf(p.house.Load()) }

// pads is how much earlier a recording begins and how much longer it goes on.
func (p *Playback) pads() (before, after time.Duration) {
	h := p.house.Load()
	return time.Duration(h.PadStart) * time.Minute, time.Duration(h.PadStop) * time.Minute
}

// disk is what is on it and what is left.
func (p *Playback) disk() (api.Disk, error) {
	d := api.Disk{ReelBytes: p.reel.Usage(), FilmBytes: p.film.Bytes(), KeepBytes: p.reel.kept.Bytes()}
	if p.reel.Tight() {
		d.Short = "Server storage is almost full. You can rewind less live TV than usual."
	}
	var err error
	d.FreeBytes, err = p.reel.Room()
	return d, err
}

// tvProblem says what is missing for the TV to get the line when it asks; empty when
// it does.
func (p *Playback) tvProblem() string {
	if c := p.room.now.Load(); c != nil {
		return *c.tvProblem.Load()
	}
	return ""
}

// filesFrom says where the details of files come from; empty before there is an engine.
func (p *Playback) filesFrom() string {
	if c := p.room.now.Load(); c != nil {
		return c.files()
	}
	return ""
}

// importing is called before a file replaces everything people decided, and holds still what has a part of it in
// memory. The function it returns is called with whether the file was taken in, and reads it anew.
func (p *Playback) importing(ctx context.Context) (func(context.Context, bool) error, error) {
	recorder, err := p.keep.Replacing(ctx)
	if err != nil {
		return nil, said(err)
	}
	player := p.play.Replacing()
	return func(ctx context.Context, replaced bool) error {
		if !replaced {
			player(false)
			return recorder(ctx, false)
		}
		h, err := ReadHouse(ctx, p.c.Store)
		if err == nil {
			p.house.Store(&h) // before the recorder looks: the padding and the time zone are the file's
		}
		player(true) // before the recorder, so that nobody is reading what it may move
		err = errors.Join(err, recorder(ctx, true))
		if now := p.house.Load(); now != nil {
			p.settings(ctx, *now)
		}
		return err
	}, nil
}

// ---- background work ----

// mayFetch is docs/LINE.md rule 6: nothing is brought in for later while the TV could be
// left waiting for it, except in the hours the household sets. A household that wants no
// movies in advance still wants what it asked to have recorded.
func (p *Playback) mayFetch(now time.Time, c model.Claim) bool {
	h := p.house.Load()
	recording := c.Recording != nil
	switch {
	case h.FetchWhen == "never" && !recording:
		return false
	case h.FetchWhen != "hours" && p.room.AsTV() != nil:
		return true
	}
	hour, from, to := now.In(p.zone()).Hour(), h.FetchFrom, h.FetchTo
	if from < to {
		return hour >= from && hour < to
	}
	return hour >= from || hour < to // over midnight, or all day
}

// fetchGrant asks for the line for a film nobody is watching yet.
func (p *Playback) fetchGrant(ctx context.Context, src model.SourceID) (model.Grant, error) {
	return p.claimFor(ctx, src, false)
}

// Glance reads the header of a film, when nobody else wants the line.
func (p *Playback) Glance(ctx context.Context, src model.SourceID, ext string) (model.FilmInfo, error) {
	return p.film.Glance(ctx, src, ext, func(model.Priority) (model.Grant, error) { return p.claimFor(ctx, src, true) })
}

// Listen takes the sound and pictures of places of a film, when nobody else wants the line.
func (p *Playback) Listen(ctx context.Context, src model.SourceID, ext string, places []float64) (model.FilmInfo, []model.Sample, error) {
	return p.film.Listen(ctx, src, ext, places, func(model.Priority) (model.Grant, error) { return p.claimFor(ctx, src, true) })
}

// MayGlance says whether the household lets the house open films by itself.
func (p *Playback) MayGlance() bool { return p.house.Load().FetchWhen != "never" }

func (p *Playback) claimFor(ctx context.Context, src model.SourceID, glance bool) (model.Grant, error) {
	c := model.Claim{Use: model.UseFetch, Source: src, Title: "a movie", Priority: model.PriFetch, Glance: glance}
	if strings.HasPrefix(string(src), "episode:") {
		c.Title = "an episode"
	}
	if key, ok := p.c.Catalog.Find(src); ok {
		c.Key = key
		if item, ok := p.c.Catalog.Item(key, false); ok {
			c.Title = item.Card.Title
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return p.line.Claim(ctx, c)
}

// careForScreens keeps the view of other apps fresh while anybody looks at the lamp.
func (p *Playback) careForScreens(ctx context.Context) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	var done func()
	for {
		switch on := len(p.c.Hub.Listening()) > 0; {
		case on && done == nil:
			done = p.line.Care()
		case !on && done != nil:
			done()
			done = nil
		}
		select {
		case <-tick.C:
		case <-ctx.Done():
			if done != nil {
				done()
			}
			return
		}
	}
}
