package api

// The house password, and the log of who had the line.

import (
	"net/http"
	"strconv"
	"strings"
)

func (s *Server) householdRoutes() {
	s.Handle("POST /api/house/password", s.changePassword)
	s.Handle("GET /api/line/log", s.lineLog)
	s.Handle("DELETE /api/line/log", s.clearLog)
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request, who Who) error {
	var in PasswordChange
	if err := ReadJSON(w, r, &in); err != nil {
		return err
	}
	if s.parts.PasswordSetBy != "" {
		return fail(http.StatusConflict, "set_outside", "The house password is set in the environment of the server ("+s.parts.PasswordSetBy+
			"). Change it there, and start Tallylamp again.")
	}
	if err := s.auth.ChangePassword(r.Context(), who.Client.Addr, in.Old, in.New); err != nil {
		return err
	}
	out := PasswordChanged{}
	if in.SignOut {
		gone, keys, err := s.st.DeleteOthers(r.Context(), who.Screen.ID)
		if err != nil {
			return err
		}
		for _, id := range gone {
			s.gone(id)
		}
		out.SignedOut, out.Keys = len(gone), keys
		s.hub.Broadcast("changed", Changed{What: "screens"})
	}
	s.log.Info("the household password was changed", "screens signed out", out.SignedOut, "keys taken back", out.Keys)
	return WriteJSON(w, r, http.StatusOK, out)
}

const logShown = 200

func (s *Server) lineLog(w http.ResponseWriter, r *http.Request, who Who) error {
	before := int64(0)
	if q := r.URL.Query().Get("before"); q != "" {
		var err error
		if before, err = strconv.ParseInt(q, 10, 64); err != nil || before <= 0 {
			return badRequest("Say before which entry.")
		}
	}
	rows, err := s.st.LineLog(r.Context(), before, logShown)
	if err != nil {
		return err
	}
	out := LineLog{Entries: []LineEntry{}}
	for _, e := range rows {
		if s.shut(who, e.Key) || s.shut(who, e.Channel) {
			e.What, e.Why = SayLocked, ""
		} else if e.Why != "" && s.shut(who, e.After) {
			by, _, _ := strings.Cut(e.Why, " switched to ") // app.whyEnded
			e.Why = by + " switched to something else"
		}
		out.Entries = append(out.Entries, LineEntry{ID: e.ID, At: e.At, Until: e.Until, Who: e.Who, Where: e.Where, What: e.What, Why: e.Why})
	}
	if len(rows) == logShown {
		out.More = rows[len(rows)-1].ID
	}
	return WriteJSON(w, r, http.StatusOK, out)
}

func (s *Server) clearLog(w http.ResponseWriter, r *http.Request, _ Who) error {
	if err := s.st.ClearLog(r.Context()); err != nil {
		return err
	}
	NoContent(w)
	return nil
}
