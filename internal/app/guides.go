package app

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/listings"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// openGuides starts what keeps the extra program guides, from what the catalog remembers
// of them.
func (a *App) openGuides() (err error) {
	a.guides, err = listings.New(listings.Config{
		Store: a.cfg.Store, Log: a.cfg.Log, Dir: filepath.Join(a.cfg.DataDir, "guides"), Agent: "Tallylamp/" + a.cfg.Version,
		Catalog: a.Catalog.Matchable, Ready: a.Catalog.TakeExtra,
		Changed: func() { a.hub.ToAdults("changed", api.Changed{What: "guides"}) },
	}, a.Catalog.Extra())
	return err
}

func (a *App) guideRoutes() {
	a.srv.Handle("GET /api/guides", a.getGuides)
	a.srv.Handle("POST /api/guides", a.addGuide)
	a.srv.Handle("PUT /api/guides/{id}", a.editGuide)
	a.srv.Handle("DELETE /api/guides/{id}", func(w http.ResponseWriter, r *http.Request, who api.Who) error {
		return a.guidesAfter(w, r, who, a.guides.Remove(r.Context(), r.PathValue("id")))
	})
	a.srv.Handle("POST /api/guides/{id}/check", func(w http.ResponseWriter, r *http.Request, who api.Who) error {
		return a.guidesAfter(w, r, who, a.guides.Check(r.Context(), r.PathValue("id")))
	})
	a.srv.Handle("GET /api/channels/{key}/guide", a.guideOptions)
	a.srv.Handle("PUT /api/channels/{key}/guide", a.chooseGuide)
	a.srv.Handle("DELETE /api/channels/{key}/guide", a.chooseGuide)
}

// refused turns a refusal of the guides into an answer with its words.
func refused(err error) error {
	var no *listings.Refusal
	switch {
	case errors.As(err, &no):
		return bad(no.Say)
	case errors.Is(err, store.ErrNotFound):
		return &api.Fail{Status: http.StatusNotFound, Code: "not_found", Message: "That guide isn't here anymore."}
	}
	return err
}

func (a *App) readGuides(ctx context.Context) (*api.Guides, error) {
	h, err := ReadHouse(ctx, a.cfg.Store)
	if err != nil {
		return nil, err
	}
	list, err := a.guides.Guides(ctx)
	if err != nil {
		return nil, err
	}
	own := a.Catalog.Matchable().Own.Stats()
	out := &api.Guides{Sources: []api.GuideSource{}, Offers: []api.GuideOffer{}, Own: own.Reach, OwnChannels: own.Channels}
	have := map[string]bool{}
	for i := range list {
		g := &list[i]
		have[g.Preset] = true
		out.Sources = append(out.Sources, api.GuideSource{ID: g.ID, Name: g.Name, Host: g.Host, Country: g.Country, On: g.On, Busy: g.Busy && g.On, Fetched: g.Fetched, Next: g.Due,
			Channels: g.Channels, Until: g.Reach, Problem: g.Problem})
	}
	ours := map[string]bool{}
	for _, c := range h.Countries {
		ours[c] = true
	}
	for _, p := range listings.Presets(h.Countries) {
		if !have[p.ID] {
			out.Offers = append(out.Offers, api.GuideOffer{ID: p.ID, Name: p.Name, Note: p.Note, Host: p.Host(), Country: p.Country, MB: p.MB, Ours: ours[p.Country]})
		}
	}
	return out, nil
}

func (a *App) getGuides(w http.ResponseWriter, r *http.Request, _ api.Who) error {
	out, err := a.readGuides(r.Context())
	if err != nil {
		return err
	}
	return api.WriteJSON(w, r, http.StatusOK, out)
}

// guidesAfter answers a change with what there is now.
func (a *App) guidesAfter(w http.ResponseWriter, r *http.Request, who api.Who, err error) error {
	if err != nil {
		return refused(err)
	}
	return a.getGuides(w, r, who)
}

func (a *App) addGuide(w http.ResponseWriter, r *http.Request, who api.Who) error {
	var in api.GuideRequest
	if err := api.ReadJSON(w, r, &in); err != nil {
		return err
	}
	name := ""
	if in.Name != nil {
		name = *in.Name
	}
	return a.guidesAfter(w, r, who, a.guides.Add(r.Context(), in.Offer, name, in.Address))
}

func (a *App) editGuide(w http.ResponseWriter, r *http.Request, who api.Who) error {
	var in api.GuideRequest
	if err := api.ReadJSON(w, r, &in); err != nil {
		return err
	}
	return a.guidesAfter(w, r, who, a.guides.Edit(r.Context(), r.PathValue("id"), in.Name, in.On))
}

// ---- one channel ----

func (a *App) guideOptions(w http.ResponseWriter, r *http.Request, _ api.Who) error {
	key := a.Catalog.Playable().resolve(r.PathValue("key"))
	c, ok := a.Catalog.Current().Matchable(key)
	if !ok {
		return &api.Fail{Status: http.StatusNotFound, Code: "not_found", Message: "That channel isn't here anymore."}
	}
	q := r.URL.Query().Get("q")
	if len(q) > 200 {
		return bad("That is a lot to search for. Try a few words.")
	}
	list, err := a.guides.Guides(r.Context())
	if err != nil {
		return err
	}
	names := map[string]string{}
	for i := range list {
		names[list[i].ID] = list[i].Name
	}
	out := []api.GuideOption{}
	for _, o := range a.guides.Options(&c, q) {
		out = append(out, api.GuideOption{Guide: o.Guide, From: names[o.Guide], ID: o.ID, Channel: o.Name, Likely: o.Likely})
	}
	return api.WriteJSON(w, r, http.StatusOK, out)
}

func (a *App) chooseGuide(w http.ResponseWriter, r *http.Request, _ api.Who) error {
	key := a.Catalog.Playable().resolve(r.PathValue("key"))
	c, ok := a.Catalog.Current().Channel(key)
	if !ok {
		return &api.Fail{Status: http.StatusNotFound, Code: "not_found", Message: "That channel isn't here anymore."}
	}
	var err error
	if r.Method == http.MethodDelete {
		err = a.guides.Forget(r.Context(), key)
	} else {
		var in api.GuideChoice
		if err := api.ReadJSON(w, r, &in); err != nil {
			return err
		}
		snap := store.Snap{Kind: "channel", Title: c.Name}
		for _, v := range c.Variants {
			snap.Sources = append(snap.Sources, v.Source)
		}
		err = a.guides.Choose(r.Context(), key, listings.Choice{Guide: in.Guide, ID: in.ID}, snap)
	}
	if err != nil {
		return refused(err)
	}
	api.NoContent(w)
	return nil
}
