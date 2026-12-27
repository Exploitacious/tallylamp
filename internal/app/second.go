package app

// What the TV app and the web app ask about a second picture, watching privately and another app
// that plays (docs/API.md).

import (
	"context"
	"errors"
	"net/http"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/play"
	"github.com/Exploitacious/tallylamp/internal/store"
)

var (
	_ play.Screens = hub{}
)

func (p *Playback) secondRoutes(s *api.Server) {
	s.Handle("GET /api/play/{id}/beside", func(w http.ResponseWriter, r *http.Request, who api.Who) error {
		out, err := p.play.Beside(r.Context(), who.Viewer(), r.PathValue("id"))
		if err != nil {
			return said(err)
		}
		return api.WriteJSON(w, r, http.StatusOK, out)
	})
	s.Handle("PUT /api/private", p.private)
}

// private turns watching privately on or off for the screen that asks. On is a grown-up's choice. Off is anybody's: the
// app on a shared screen ends it at its next start, whoever is on it by then.
func (p *Playback) private(w http.ResponseWriter, r *http.Request, who api.Who) error {
	var in api.PrivateRequest
	if err := api.ReadJSON(w, r, &in); err != nil {
		return err
	}
	if in.On && !who.Adult() {
		return &api.Fail{Status: http.StatusForbidden, Code: "adult_needed", Message: "Only an adult can do this. Switch to an adult profile first."}
	}
	err := p.c.Store.SetDevicePrivate(r.Context(), who.Screen.ID, in.On)
	if errors.Is(err, store.ErrNotFound) {
		return &api.Fail{Status: http.StatusForbidden, Code: "kid_screen", Message: "Private viewing isn't available on a child's device."}
	}
	if err != nil {
		return err
	}
	p.play.Private(who.Screen.ID, in.On)
	p.c.Hub.ToScreen(who.Screen.ID, "changed", api.Changed{What: "screens"})
	api.NoContent(w)
	return nil
}

// reachable makes the addresses of a session complete for another app, which knows nothing of the page
// this one was asked from: the very address the screen reaches this server at.
func reachable(s *api.Session, who api.Who) {
	if s == nil || !s.External {
		return
	}
	origin := "http://" + who.Client.Host
	if who.Client.Secure {
		origin = "https://" + who.Client.Host
	}
	s.URL = origin + s.URL
	for i := range s.Text {
		if s.Text[i].URL != "" {
			s.Text[i].URL = origin + s.Text[i].URL
		}
	}
}

// On implements play.Screens: who is on a screen now, whether or not the app is open there.
func (h hub) On(screen string) (model.Viewer, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), storeWait)
	defer cancel()
	d, err := h.st.Device(ctx, screen)
	if err != nil || d.Profile == "" {
		if err != nil {
			h.missing(err)
		}
		return model.Viewer{}, false
	}
	p, err := h.st.Profile(ctx, d.Profile)
	if err != nil {
		h.missing(err)
		return model.Viewer{}, false
	}
	return h.viewer(d, p, p.Kind == store.Adult), true
}
