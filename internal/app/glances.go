package app

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"maps"
	"time"

	"github.com/Exploitacious/tallylamp/internal/catalog"
	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/film"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/recognize"
)

// The lists label a film "English" that was made in Korea and say nothing about its sound and its
// subtitles. Often it has both, and sometimes neither. Only the file knows. So at night, when nobody
// watches, the house opens such films one after another, reads the header and closes them again. It
// takes the line for a few seconds each time, asks for it as the least of all, and loses it to
// whoever wants to watch. Where the file names no language, the same job listens (ears.go), of two
// titles as well known only after the glances.

const (
	glanceFrom  = 1 // o'clock at home
	glanceUntil = 7
	glanceMost  = 400              // a night
	glancePace  = 25 * time.Second // between two
	glanceCalm  = 10 * time.Minute // nobody has watched for this long
	glanceLook  = time.Minute      // how often it looks whether it may
	glanceLimit = 40 * time.Second // for one
	glanceTired = 5                // failures in a row, and the provider is left alone until tomorrow
	glancesName = "glances"

	// How long one that could not be read is left alone. Without that the same few would stand first
	// in line every night, and the job would never get past them.
	glanceSoon = 4 * 24 * time.Hour  // the provider had trouble, which may have been its own
	glanceLate = 45 * 24 * time.Hour // the file is gone, or is no film

	listenMost  = 80               // a night
	listenPace  = 2 * time.Minute  // between two
	listenLimit = 10 * time.Minute // for one, with the recognizer
	listenTired = 3                // failures of the recognizer in a row, and listening is off until the next start

	// What could not be made out stays unknown this long.
	listenAgain = 180 * 24 * time.Hour

	// The provider says that every connection is in use: somebody the line cannot see has the
	// account, which says nothing about the file. It is left this long, so that a file that is
	// always answered so does not hold up the job.
	busyAgain = time.Hour
)

// glances is the job. Everything it needs from the house is a function, so that a night can be
// played in a test.
type glances struct {
	now    func() time.Time
	zone   func() *time.Location
	on     func() bool // the household lets it learn (House.Details)
	calm   func() bool
	next   func(leave func(model.SourceID) bool) (catalog.Doubt, bool)
	glance func(context.Context, catalog.Doubt) error
	saved  func(glanced)
	log    *slog.Logger

	// Listening, where the server can: nameless is the next title that only that can tell about,
	// and listen does it (listener.listen). deaf is told why it stops.
	nameless func(leave func(model.SourceID) bool) (catalog.Doubt, bool)
	listen   func(context.Context, catalog.Doubt, func(context.Context) (context.Context, context.CancelFunc, bool)) error
	deaf     func(error)

	at       glanced
	fails    int
	since    time.Time // calm since then; zero: it is not
	after    time.Time // the next listen not before this
	earFails int
	off      bool // listening, until the next start
}

// glanced is what the job remembers over a restart.
type glanced struct {
	Night string
	Done  int                      // that night
	Leave map[model.SourceID]int64 // rows that could not be read: not before then

	Listens int                      // that night
	Heard   map[model.SourceID]int64 // rows that were listened to: not before then
}

// step looks at one film, or finds out why not now, and says when to come back.
func (g *glances) step(ctx context.Context) time.Duration {
	now := g.now().In(g.zone())
	if !g.on() || !atNight(now) {
		g.since = time.Time{}
		return glanceLook
	}
	if night := now.Format(time.DateOnly); night != g.at.Night {
		g.at.Night, g.at.Done, g.at.Listens, g.fails = night, 0, 0, 0
		past := func(_ model.SourceID, until int64) bool { return until <= now.Unix() }
		maps.DeleteFunc(g.at.Leave, past)
		maps.DeleteFunc(g.at.Heard, past)
	}
	switch {
	case g.fails >= glanceTired:
		return glanceLook
	case !g.calm():
		g.since = time.Time{}
		return glanceLook
	case g.since.IsZero():
		g.since = now
		return glanceLook
	case now.Sub(g.since) < glanceCalm:
		return glanceLook
	}
	var d catalog.Doubt
	ok := false
	if g.at.Done < glanceMost {
		d, ok = g.next(func(row model.SourceID) bool { return g.at.Leave[row] > now.Unix() })
	}
	if g.nameless != nil && !g.off && g.at.Listens < listenMost && !now.Before(g.after) {
		x, yes := g.nameless(func(row model.SourceID) bool { return g.at.Heard[row] > now.Unix() })
		if yes && (!ok || x.Fame > d.Fame) { // of two as well known, the glance first
			return g.hear(ctx, x, now)
		}
	}
	if !ok {
		return glanceLook
	}
	ctx, cancel := context.WithTimeout(ctx, glanceLimit)
	defer cancel()
	err := g.glance(ctx, d)
	if ctx.Err() == context.Canceled {
		return 0 // the server stops
	}
	if _, taken := errors.AsType[*model.Busy](err); taken {
		g.since = time.Time{}
		return glanceLook
	}
	if g.at.Leave == nil {
		g.at.Leave = map[model.SourceID]int64{}
	}
	if errors.Is(err, model.ErrLineBusy) {
		g.since = time.Time{}
		g.at.Leave[d.Row] = now.Add(busyAgain).Unix()
		g.saved(g.at)
		return glanceLook
	}
	g.at.Done++
	switch {
	case err == nil:
		g.fails = 0
		// It is known now. Should what was learned say no more than before, it is not asked again soon.
		g.at.Leave[d.Row] = now.Add(glanceLate).Unix()
	case errors.Is(err, model.ErrUnavailable), errors.Is(err, model.ErrDenied), errors.Is(err, context.DeadlineExceeded):
		g.fails++
		g.at.Leave[d.Row] = now.Add(glanceSoon).Unix()
		g.log.Info("app: a film could not be looked into", "source", d.Row, "err", err)
	default: // it is about this one file
		g.at.Leave[d.Row] = now.Add(glanceLate).Unix()
		g.log.Debug("app: there is nothing to see in a film", "source", d.Row, "err", err)
	}
	g.saved(g.at)
	return glancePace
}

// hear listens to one title.
func (g *glances) hear(ctx context.Context, d catalog.Doubt, now time.Time) time.Duration {
	if g.at.Heard == nil {
		g.at.Heard = map[model.SourceID]int64{}
	}
	mark := func(long time.Duration) { g.at.Heard[d.Row] = now.Add(long).Unix() }
	// Should the server die in the middle of it, this one is not the first again.
	g.at.Listens++
	mark(glanceSoon)
	g.saved(g.at)

	ctx, cancel := context.WithTimeout(ctx, listenLimit)
	defer cancel()
	err := g.listen(ctx, d, g.take)
	if ctx.Err() == context.Canceled {
		return 0 // the server stops
	}
	g.after = g.now().Add(listenPace)
	_, taken := errors.AsType[*model.Busy](err)
	switch {
	case err == nil:
		g.fails, g.earFails = 0, 0
		mark(listenAgain) // known now, or as unknown as before
	case taken || errors.Is(err, errLater):
		delete(g.at.Heard, d.Row)
		g.since = time.Time{}
	case errors.Is(err, model.ErrLineBusy):
		mark(busyAgain)
		g.since = time.Time{}
	case errors.Is(err, film.ErrInUse): // somebody has it: the mark above leaves it a few days
	case errors.Is(err, recognize.ErrCannot) || errors.Is(err, recognize.ErrMissing):
		delete(g.at.Heard, d.Row)
		g.stopListening(err)
	case errors.Is(err, recognize.ErrFailed):
		if g.earFails++; g.earFails >= listenTired {
			g.stopListening(err)
		}
		g.log.Info("app: a film could not be listened to", "source", d.Row, "err", err)
	case errors.Is(err, context.DeadlineExceeded) && !atNight(g.now().In(g.zone())):
		delete(g.at.Heard, d.Row) // cut off by the morning
	case errors.Is(err, model.ErrUnavailable), errors.Is(err, model.ErrDenied), errors.Is(err, context.DeadlineExceeded):
		g.fails++
		g.log.Info("app: a film could not be listened to", "source", d.Row, "err", err)
	default: // it is about this one file
		mark(glanceLate)
		g.log.Debug("app: there is nothing to hear in a film", "source", d.Row, "err", err)
	}
	g.saved(g.at)
	return glancePace
}

func (g *glances) stopListening(why error) {
	g.off = true
	g.deaf(why)
}

// take says whether the line may be asked for now, and bounds how long it is kept: not past the
// end of the night.
func (g *glances) take(ctx context.Context) (context.Context, context.CancelFunc, bool) {
	now := g.now().In(g.zone())
	if !g.on() || !atNight(now) || !g.calm() {
		return nil, nil, false
	}
	morning := time.Date(now.Year(), now.Month(), now.Day(), glanceUntil, 0, 0, 0, now.Location())
	ctx, cancel := context.WithTimeout(ctx, min(morning.Sub(now), listenLine))
	return ctx, cancel, true
}

func atNight(at time.Time) bool { return at.Hour() >= glanceFrom && at.Hour() < glanceUntil }

func (g *glances) run(ctx context.Context) {
	for ctx.Err() == nil {
		t := time.NewTimer(g.step(ctx))
		select {
		case <-t.C:
		case <-ctx.Done():
		}
		t.Stop()
	}
}

// lookIntoFilms runs the job for this house until ctx ends.
func (a *App) lookIntoFilms(ctx context.Context) {
	g := &glances{
		now: time.Now, zone: func() *time.Location { return a.Catalog.Current().Settings.Zone },
		on:   func() bool { return a.Catalog.Current().Settings.Details && a.Playback.MayGlance() },
		calm: a.Playback.Calm, next: a.Catalog.Doubtful, glance: a.glance, log: a.cfg.Log, deaf: a.deaf,
		saved: func(at glanced) {
			if err := a.cfg.Store.SetSetting(ctx, glancesName, at); err != nil && ctx.Err() == nil {
				a.cfg.Log.Warn("app: which films were looked into was not saved", "err", err)
			}
		},
	}
	if _, err := a.cfg.Store.Setting(ctx, glancesName, &g.at); err != nil {
		a.cfg.Log.Warn("app: which films were looked into was not read", "err", err)
	}
	err := a.cfg.Ear.Check(ctx)
	if err == nil && !works(cmp.Or(a.cfg.FFmpeg, "ffmpeg")) { // without it nothing is taken out of a film
		err = recognize.ErrMissing
	}
	switch {
	case err == nil:
		g.nameless, g.listen = a.Catalog.Nameless, a.newListener(a.cfg.Ear).listen
	case ctx.Err() == nil:
		a.deaf(err)
	}
	g.run(ctx)
}

// glance looks into one.
func (a *App) glance(ctx context.Context, d catalog.Doubt) error {
	src, ext, err := a.first(ctx, d)
	if err != nil {
		return err
	}
	info, err := a.Playback.Glance(ctx, src, ext)
	if err != nil {
		return err
	}
	a.learned(ctx, d, src, copies.Of(info))
	return nil
}

// first is what is opened for a title: the film, or for a show the first episode of the row, which
// speaks for the others as far as sound and subtitles go.
func (a *App) first(ctx context.Context, d catalog.Doubt) (model.SourceID, string, error) {
	if !d.Show {
		return d.Row, d.Ext, nil
	}
	eps, err := a.Catalog.Episodes(ctx, d.Key)
	if err != nil {
		return "", "", err
	}
	for i := range eps {
		for _, c := range eps[i].Copies {
			if c.Of == d.Row && eps[i].Season > 0 {
				return c.Source, c.Ext, nil
			}
		}
	}
	return "", "", model.ErrGone
}

// learned keeps what a header says about what was opened, and for a show about its row too.
func (a *App) learned(ctx context.Context, d catalog.Doubt, src model.SourceID, f model.Facts) {
	a.Catalog.Learn(ctx, src, f)
	if d.Show {
		f.Bytes, f.Seconds = 0, 0 // those are the episode's own
		a.Catalog.Learn(ctx, d.Row, f)
	}
}
