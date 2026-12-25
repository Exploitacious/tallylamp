package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/Exploitacious/tallylamp/internal/catalog"
	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// The lists label a film "English" that was made in Korea and say nothing about its sound and its
// subtitles. Often it has both, and sometimes neither. Only the file knows. So at night, when nobody
// watches, the house opens such films one after another, reads the header and closes them again. It
// takes the line for a few seconds each time, asks for it as the least of all, and loses it to
// whoever wants to watch.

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
)

// glances is the job. Everything it needs from the house is a function, so that a night can be
// played in a test.
type glances struct {
	now    func() time.Time
	zone   func() *time.Location
	on     func() bool // the household lets it learn (House.Details)
	calm   func() bool
	next   func(tried map[model.SourceID]bool) (catalog.Doubt, bool)
	glance func(context.Context, catalog.Doubt) error
	saved  func(night string, n int) // n this night so far
	log    *slog.Logger

	night string
	done  int
	fails int
	since time.Time               // calm since then; zero: it is not
	tried map[model.SourceID]bool // this night
}

// step looks at one film, or finds out why not now, and says when to come back.
func (g *glances) step(ctx context.Context) time.Duration {
	now := g.now().In(g.zone())
	if !g.on() || now.Hour() < glanceFrom || now.Hour() >= glanceUntil {
		g.since = time.Time{}
		return glanceLook
	}
	if night := now.Format(time.DateOnly); night != g.night {
		g.night, g.done, g.fails, g.tried = night, 0, 0, nil
	}
	if g.tried == nil {
		g.tried, g.fails = map[model.SourceID]bool{}, 0
	}
	switch {
	case g.done >= glanceMost || g.fails >= glanceTired:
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
	d, ok := g.next(g.tried)
	if !ok {
		return glanceLook
	}
	g.tried[d.Row] = true
	ctx, cancel := context.WithTimeout(ctx, glanceLimit)
	defer cancel()
	err := g.glance(ctx, d)
	g.done++
	g.saved(g.night, g.done)
	busy, taken := errors.AsType[*model.Busy](err)
	switch {
	case err == nil:
		g.fails = 0
	case taken:
		g.log.Debug("app: somebody else has the line, the look into a film waits", "known", !busy.Unknown)
		delete(g.tried, d.Row)
		g.since = time.Time{}
	case errors.Is(err, model.ErrGone), errors.Is(err, catalog.ErrUnknown):
	default:
		g.fails++
		g.log.Info("app: a film could not be looked into", "source", d.Row, "err", err)
	}
	return glancePace
}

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
	var kept struct {
		Night string
		Done  int
	}
	if _, err := a.cfg.Store.Setting(ctx, glancesName, &kept); err != nil {
		a.cfg.Log.Warn("app: how many films were looked into tonight was not read", "err", err)
	}
	g := &glances{
		now: time.Now, zone: func() *time.Location { return a.Catalog.Current().Settings.Zone },
		on:   func() bool { return a.Catalog.Current().Settings.Details },
		calm: a.Playback.Calm, next: a.Catalog.Doubtful, glance: a.glance, log: a.cfg.Log, night: kept.Night, done: kept.Done,
		saved: func(night string, n int) {
			kept.Night, kept.Done = night, n
			if err := a.cfg.Store.SetSetting(ctx, glancesName, kept); err != nil && ctx.Err() == nil {
				a.cfg.Log.Warn("app: how many films were looked into tonight was not saved", "err", err)
			}
		},
	}
	g.run(ctx)
}

// glance looks into one. For a show that is the first episode of the row, which speaks for the
// others as far as sound and subtitles go.
func (a *App) glance(ctx context.Context, d catalog.Doubt) error {
	src, ext := d.Row, d.Ext
	if d.Show {
		eps, err := a.Catalog.Episodes(ctx, d.Key)
		if err != nil {
			return err
		}
		src = ""
		for i := range eps {
			for _, c := range eps[i].Copies {
				if src == "" && c.Of == d.Row && eps[i].Season > 0 {
					src, ext = c.Source, c.Ext
				}
			}
		}
		if src == "" {
			return model.ErrGone
		}
	}
	info, err := a.Playback.film.Glance(ctx, src, ext, func(model.Priority) (model.Grant, error) { return a.Playback.fetchGrant(ctx, src) })
	if err != nil {
		return err
	}
	f := copies.Of(info)
	a.Catalog.Learn(ctx, src, f)
	if d.Show {
		f.Bytes, f.Seconds = 0, 0 // those are the episode's own
		a.Catalog.Learn(ctx, d.Row, f)
	}
	return nil
}
