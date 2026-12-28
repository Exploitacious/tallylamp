package api

// Taking the household's choices out as a backup file, and putting them back.

import (
	"bytes"
	"context"
	"errors"
	"io"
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
	// All of it first: what keeps the household in memory is not held still while a large file is on its way.
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxImport))
	if derr := rc.SetReadDeadline(time.Time{}); derr != nil && !errors.Is(derr, http.ErrNotSupported) {
		return errors.Join(err, derr)
	}
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &tooBig):
		return fail(http.StatusRequestEntityTooLarge, "too_big", "This file is too large to be a Tallylamp backup. Nothing changed.")
	case err != nil:
		return err
	}
	done := func(context.Context, bool) error { return nil }
	if s.parts.Importing != nil {
		if done, err = s.parts.Importing(r.Context()); err != nil {
			return err
		}
	}
	// The file is here whole, and from here a client that stops listening changes nothing. One that left just after the
	// commit would have Import report an error for a file that is in, and leave the server with the household before.
	ctx := context.WithoutCancel(r.Context())
	err = s.st.Import(ctx, bytes.NewReader(body))
	if err != nil {
		err = errors.Join(err, done(ctx, false))
	}
	switch {
	case errors.Is(err, store.ErrImportPIN):
		return fail(http.StatusConflict, "locks_need_pin", "This file would leave PIN protection on without an adult PIN. Turn off PIN protection first or choose another file. Nothing changed.")
	case errors.Is(err, store.ErrNotExport):
		s.log.Info("import refused", "err", err)
		return fail(http.StatusUnprocessableEntity, "not_an_export",
			"This isn't a Tallylamp backup this version can read, or it has no adult profile. Nothing changed.")
	case err != nil:
		return err
	}
	// Everybody is new: screens ask who is watching, and the curator has other corrections to follow. The file is in, so
	// every part is told, whatever becomes of another one.
	err = s.retarget(ctx)
	if s.parts.Imported != nil {
		err = errors.Join(err, s.parts.Imported(ctx))
	}
	if s.parts.Regrouped != nil {
		s.parts.Regrouped()
	}
	err = errors.Join(err, done(ctx, true))
	s.hub.Broadcast("changed", Changed{What: "all"})
	if err != nil {
		return err
	}
	NoContent(w)
	return nil
}
