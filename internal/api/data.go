package api

// Taking the household's choices out as a backup file, and putting them back.

import (
	"bytes"
	"errors"
	"net/http"
	"time"

	"github.com/Exploitacious/tallylamp/internal/store"
)

const (
	maxImport  = 64 << 20
	importWait = 2 * time.Minute
)

func (s *Server) dataRoutes() {
	s.Handle("GET /api/export", s.exportData)
	s.Handle("POST /api/import", s.importData)
}

func (s *Server) exportData(w http.ResponseWriter, r *http.Request, who Who) error {
	if err := s.keeper(who); err != nil { // it names what was watched and recorded
		return err
	}
	// Whole before the first byte goes out: half a file would look like one.
	var body bytes.Buffer
	if err := s.st.Export(r.Context(), &body); err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Disposition", `attachment; filename="tallylamp-`+s.now().Format(time.DateOnly)+`.json"`)
	WriteBody(w, r, http.StatusOK, "application/json; charset=utf-8", body.Bytes())
	return nil
}

func (s *Server) importData(w http.ResponseWriter, r *http.Request, who Who) error {
	if err := s.keeper(who); err != nil {
		return err
	}
	rc := http.NewResponseController(w)
	if err := rc.SetReadDeadline(time.Now().Add(importWait)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return err
	}
	err := s.st.Import(r.Context(), http.MaxBytesReader(w, r.Body, maxImport))
	if derr := rc.SetReadDeadline(time.Time{}); derr != nil && !errors.Is(derr, http.ErrNotSupported) {
		return errors.Join(err, derr)
	}
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &tooBig):
		return fail(http.StatusRequestEntityTooLarge, "too_big", "This file is too large to be a Tallylamp backup. Nothing changed.")
	case errors.Is(err, store.ErrImportPIN):
		return fail(http.StatusConflict, "locks_need_pin", "This file would leave PIN protection on without an adult PIN. Turn off PIN protection first or choose another file. Nothing changed.")
	case errors.Is(err, store.ErrNotExport):
		s.log.Info("import refused", "err", err)
		return fail(http.StatusUnprocessableEntity, "not_an_export",
			"This isn't a Tallylamp backup this version can read, or it has no adult profile. Nothing changed.")
	case err != nil:
		return err
	}
	// Everybody is new: screens ask who is watching, and the curator has other corrections to follow.
	if err := s.retarget(r.Context()); err != nil {
		return err
	}
	if s.parts.Imported != nil {
		if err := s.parts.Imported(r.Context()); err != nil {
			return err
		}
	}
	if s.parts.Regrouped != nil {
		s.parts.Regrouped()
	}
	s.hub.Broadcast("changed", Changed{What: "all"})
	NoContent(w)
	return nil
}
