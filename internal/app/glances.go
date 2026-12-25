package app

import (
	"context"
	"errors"
	"log/slog"
	"maps"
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

	// How long one that could not be read is left alone. Without that the same few would stand first
	// in line every night, and the job would never get past them.
	glanceSoon = 4 * 24 * time.Hour  // the provider had trouble, which may have been its own
	glanceLate = 45 * 24 * time.Hour // the file is gone, or is no film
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

	at    glanced
	fails int
	since time.Time // calm since then; zero: it is not
}

// glanced is what the job remembers over a restart.
type glanced struct {
	Night string
	Done  int                      // that night
	Leave map[model.SourceID]int64 // rows that could not be read: not before then
}

// step looks at one film, or finds out why not now, and says when to come back.
func (g *glances) step(ctx context.Context) time.Duration {
	now := g.now().In(g.zone())
	if !g.on() || now.Hour() < glanceFrom || now.Hour() >= glanceUntil {
		g.since = time.Time{}
		return glanceLook
	}
	if night := now.Format(time.DateOnly); night != g.at.Night {
		g.at.Night, g.at.Done, g.fails = night, 0, 0
		maps.DeleteFunc(g.at.Leave, func(_ model.SourceID, until int64) bool { return until <= now.Unix() })
	}
	switch {
	case g.at.Done >= glanceMost || g.fails >= glanceTired:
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
	d, ok := g.next(func(row model.SourceID) bool { return g.at.Leave[row] > now.Unix() })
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
	g.at.Done++
	if g.at.Leave == nil {
		g.at.Leave = map[model.SourceID]int64{}
	}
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
		calm: a.Playback.Calm, next: a.Catalog.Doubtful, glance: a.glance, log: a.cfg.Log,
		saved: func(at glanced) {
			if err := a.cfg.Store.SetSetting(ctx, glancesName, at); err != nil && ctx.Err() == nil {
				a.cfg.Log.Warn("app: which films were looked into was not saved", "err", err)
			}
		},
	}
	if _, err := a.cfg.Store.Setting(ctx, glancesName, &g.at); err != nil {
		a.cfg.Log.Warn("app: which films were looked into was not read", "err", err)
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
	info, err := a.Playback.Glance(ctx, src, ext)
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
