package app

import (
	"context"
	"net/http"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/keep"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/play"
)

// This file is the routes about series: shows that are recorded again and again.

func (p *Playback) seriesRoutes(s *api.Server) {
	s.Handle("GET /api/series", func(w http.ResponseWriter, r *http.Request, who api.Who) error {
		me := who.Viewer()
		out := p.keep.Series(me, p.clock24(r.Context(), me))
		for i := range out {
			out[i].Card = p.channelCard(me, out[i].Channel)
		}
		return api.WriteJSON(w, r, http.StatusOK, out)
	})
	s.Handle("GET /api/series/find", p.findSeries)
	s.Handle("POST /api/series", p.withRule(func(ctx context.Context, me model.Viewer, _ *http.Request, q api.SeriesRule, h24 bool) (any, error) {
		return p.dressed(me)(p.keep.AddSeries(ctx, me, q, h24))
	}))
	s.Handle("POST /api/series/try", p.withRule(func(_ context.Context, me model.Viewer, _ *http.Request, q api.SeriesRule, h24 bool) (any, error) {
		return p.keep.TrySeries(me, q, h24)
	}))
	s.Handle("PUT /api/series/{id}", p.withRule(func(ctx context.Context, me model.Viewer, r *http.Request, q api.SeriesRule, h24 bool) (any, error) {
		id, err := number(r)
		if err != nil {
			return nil, err
		}
		return p.dressed(me)(p.keep.EditSeries(ctx, me, id, q, h24))
	}))
	s.Handle("DELETE /api/series/{id}", p.byID(func(ctx context.Context, id int64) error { return p.keep.RemoveRule(ctx, id) }))
	s.Handle("POST /api/series/{id}/record", func(w http.ResponseWriter, r *http.Request, who api.Who) error {
		id, err := number(r)
		if err != nil {
			return err
		}
		var in api.SeriesRecord
		if err := api.ReadJSON(w, r, &in); err != nil {
			return err
		}
		rec, err := p.keep.Anyway(r.Context(), who.Viewer(), id, in.Start)
		if err != nil {
			return said(err)
		}
		return api.WriteJSON(w, r, http.StatusOK, rec)
	})
	s.Handle("PUT /api/recordings/{id}/keep", func(w http.ResponseWriter, r *http.Request, who api.Who) error {
		id, err := number(r)
		if err != nil {
			return err
		}
		var in api.KeepRequest
		if err := api.ReadJSON(w, r, &in); err != nil {
			return err
		}
		rec, err := p.keep.Hold(r.Context(), who.Viewer(), id, in.Keep)
		if err != nil {
			return said(err)
		}
		return api.WriteJSON(w, r, http.StatusOK, rec)
	})
}

// withRule reads a rule and writes what do makes of it.
func (p *Playback) withRule(do func(context.Context, model.Viewer, *http.Request, api.SeriesRule, bool) (any, error)) api.Handler {
	return func(w http.ResponseWriter, r *http.Request, who api.Who) error {
		var in api.SeriesRule
		if err := api.ReadJSON(w, r, &in); err != nil {
			return err
		}
		me := who.Viewer()
		out, err := do(r.Context(), me, r, in, p.clock24(r.Context(), me))
		if err != nil {
			return said(err)
		}
		return api.WriteJSON(w, r, http.StatusOK, out)
	}
}

func (p *Playback) dressed(me model.Viewer) func(api.Series, error) (api.Series, error) {
	return func(s api.Series, err error) (api.Series, error) {
		if err == nil {
			s.Card = p.channelCard(me, s.Channel)
		}
		return s, err
	}
}

func (p *Playback) channelCard(me model.Viewer, channel string) api.Card {
	if c, ok := p.c.Catalog.Card(me.Profile, channel); ok {
		if w, watched := p.c.Catalog.(play.Warden); watched && w.Shut(me, channel) {
			c = api.Veil(c)
		}
		return c
	}
	return api.Card{Key: channel, Kind: "channel", Title: "A channel that is gone"}
}

// clock24 is how this person reads a clock. Without an answer it is the way most people here do.
func (p *Playback) clock24(ctx context.Context, me model.Viewer) bool {
	prefs, err := p.facts.Prefs(ctx, me.Profile)
	return err == nil && prefs.Clock24
}

// findSeries answers GET /api/series/find: shows of that name in the guide, one line for each channel, with
// what was typed taken apart. A show nobody has listed today is not found, and can be recorded all the
// same.
func (p *Playback) findSeries(w http.ResponseWriter, r *http.Request, who api.Who) error {
	me := who.Viewer()
	out := p.c.Catalog.FindShows(me, r.URL.Query().Get("q"))
	for i := range out.Shows {
		for _, x := range p.keep.Rules() {
			if x.Channel == out.Shows[i].Channel.Key && keep.SameShow(x.Title, out.Shows[i].Title) {
				out.Shows[i].Series = x.ID
			}
		}
	}
	return api.WriteJSON(w, r, http.StatusOK, out)
}
