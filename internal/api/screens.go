package api

// What the app on a screen keeps for that screen. It is the app's: the server holds it, hands
// it back, and copies it to another screen when a grown-up asks.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/Exploitacious/tallylamp/internal/store"
)

const (
	maxScreenConfig = 64 << 10
	// The body of a write is the settings and a few words around them, and whoever sends them
	// may indent them.
	maxScreenBody = 4 * maxScreenConfig
)

var (
	errOtherScreen = fail(http.StatusForbidden, "other_screen", "Ask a grown-up: only they can see or change another screen's settings.")
	errNoScreen    = fail(http.StatusNotFound, "not_found", "That screen isn't here.")
)

func (s *Server) screenRoutes() {
	s.Handle("GET /api/screens/configs", s.listScreenSetups)
	s.Handle("GET /api/screens/{id}/config", s.getScreenConfig)
	s.Handle("PUT /api/screens/{id}/config", s.putScreenConfig)
	s.Handle("DELETE /api/screens/{id}/config", s.deleteScreenConfig)
}

// mayConfigure: a screen its own settings, a grown-up those of any screen.
func mayConfigure(who Who, screen string) error {
	if screen != who.Screen.ID && !who.Adult() {
		return errOtherScreen
	}
	return nil
}

func (s *Server) listScreenSetups(w http.ResponseWriter, r *http.Request, who Who) error {
	all, err := s.st.ScreenConfigs(r.Context())
	if err != nil {
		return err
	}
	out := []ScreenSetup{}
	for _, c := range all {
		out = append(out, ScreenSetup{ID: c.Screen, Name: c.Name, Kind: c.Kind, Updated: c.Updated, Gone: c.Gone, This: c.Screen == who.Screen.ID})
	}
	return WriteJSON(w, r, http.StatusOK, out)
}

// configOf is a screen's settings, empty ones for a screen that is signed in and never saved any.
func (s *Server) configOf(ctx context.Context, screen string) (ScreenConfig, error) {
	c, err := s.st.ScreenConfig(ctx, screen)
	if errors.Is(err, store.ErrNotFound) {
		if _, err := s.st.Device(ctx, screen); errors.Is(err, store.ErrNotFound) {
			return ScreenConfig{}, errNoScreen
		} else if err != nil {
			return ScreenConfig{}, err
		}
		return ScreenConfig{Config: json.RawMessage("{}")}, nil
	}
	if err != nil {
		return ScreenConfig{}, err
	}
	return ScreenConfig{Rev: c.Rev, Config: json.RawMessage(c.Body), Updated: c.Updated}, nil
}

func (s *Server) getScreenConfig(w http.ResponseWriter, r *http.Request, who Who) error {
	id := r.PathValue("id")
	if err := mayConfigure(who, id); err != nil {
		return err
	}
	c, err := s.configOf(r.Context(), id)
	if err != nil {
		return err
	}
	return WriteJSON(w, r, http.StatusOK, c)
}

// object is the settings in their shortest spelling, when they are a JSON object that fits.
func object(raw json.RawMessage) (string, error) {
	var b bytes.Buffer
	if err := json.Compact(&b, raw); err != nil || b.Len() == 0 || b.Bytes()[0] != '{' {
		return "", badRequest("A screen's settings are a JSON object.")
	}
	if b.Len() > maxScreenConfig {
		return "", fail(http.StatusRequestEntityTooLarge, "too_big", "A screen's settings can be 64 KB at most.")
	}
	return b.String(), nil
}

func (s *Server) putScreenConfig(w http.ResponseWriter, r *http.Request, who Who) error {
	ctx, id := r.Context(), r.PathValue("id")
	if err := mayConfigure(who, id); err != nil {
		return err
	}
	var in ScreenConfigWrite
	if err := readJSON(w, r, &in, maxScreenBody); err != nil {
		return err
	}
	if (in.Config == nil) == (in.From == "") {
		return badRequest("Send either the settings or the screen to copy them from.")
	}
	d, err := s.st.Device(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return errNoScreen
	} else if err != nil {
		return err
	}
	if in.From != "" {
		if err := mayConfigure(who, in.From); err != nil {
			return err
		}
		from, err := s.configOf(ctx, in.From)
		if err != nil {
			return err
		}
		in.Config = from.Config
	}
	body, err := object(in.Config)
	if err != nil {
		return err
	}
	c, err := s.st.SaveScreenConfig(ctx, store.ScreenConfig{Screen: d.ID, Name: d.Name, Kind: d.Kind, Body: body}, in.Rev)
	if errors.Is(err, store.ErrStale) {
		return fail(http.StatusConflict, "changed", "Somebody else changed these settings in the meantime. Load them again.")
	}
	if err != nil {
		return err
	}
	s.configChanged(who, d.ID)
	return WriteJSON(w, r, http.StatusOK, ScreenConfig{Rev: c.Rev, Config: json.RawMessage(c.Body), Updated: c.Updated})
}

func (s *Server) deleteScreenConfig(w http.ResponseWriter, r *http.Request, who Who) error {
	id := r.PathValue("id")
	if err := mayConfigure(who, id); err != nil {
		return err
	}
	if err := s.st.DeleteScreenConfig(r.Context(), id); err != nil {
		return err
	}
	s.configChanged(who, id)
	NoContent(w)
	return nil
}

// configChanged tells a screen that somebody else changed its settings.
func (s *Server) configChanged(who Who, screen string) {
	if screen != who.Screen.ID {
		s.hub.ToScreen(screen, "changed", Changed{What: "config"})
	}
}
