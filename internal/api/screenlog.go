package api

// Logs that screens leave with the house (ScreenLogRequest). A screen writes its own, a grown-up reads,
// downloads and deletes them on the screens page. They are scrubbed as they arrive, never logged by the
// server, never exported and never sent anywhere.

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Exploitacious/tallylamp/internal/store"
)

const (
	maxLogText  = 256 << 10
	maxLogBody  = 2 << 20 // a log with its lines escaped, and some over: the end of it is kept
	maxLogAbout = 200
)

var errNoLog = fail(http.StatusNotFound, "not_found", "That log isn't here anymore.")

func (s *Server) logRoutes() {
	s.Handle("POST /api/screens/{id}/logs", s.leaveLog)
	s.Handle("GET /api/logs", s.listLogs)
	s.Handle("GET /api/logs/{id}", s.readLog)
	s.Handle("DELETE /api/logs/{id}", s.deleteLog)
}

// secrets are the words the house itself knows to be private: the engine's logins and addresses, and the
// names this house goes by.
func (s *Server) secrets(r *http.Request) ([]string, error) {
	src, _, err := s.st.Source(r.Context())
	if err != nil {
		return nil, err
	}
	out := []string{src.Password, src.AdminKey, src.TVPassword, src.Username, src.TVUsername}
	addresses := []string{src.URL, src.AdminURL}
	if s.public != nil {
		addresses = append(addresses, s.public.String())
	}
	if s.parts.Secrets != nil {
		out = append(out, s.parts.Secrets()...)
		addresses = append(addresses, s.parts.Secrets()...)
	}
	for _, a := range addresses {
		if u, err := url.Parse(a); err == nil && u.Host != "" {
			out = append(out, u.Host, u.Hostname())
		}
	}
	return append(out, s.hosts...), nil
}

// plain is text as it is kept: lines and tabs, no other control characters.
func plain(text string) string {
	return strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && unicode.IsControl(r) {
			return -1
		}
		return r
	}, text)
}

// tail is the end of a text, from the beginning of a line where there is one.
func tail(text string, most int) string {
	if len(text) <= most {
		return text
	}
	text = text[len(text)-most:]
	for len(text) > 0 && !utf8.RuneStart(text[0]) {
		text = text[1:]
	}
	if i := strings.IndexByte(text, '\n'); i >= 0 && i < len(text)/8 {
		text = text[i+1:]
	}
	return text
}

func (s *Server) leaveLog(w http.ResponseWriter, r *http.Request, who Who) error {
	if r.PathValue("id") != who.Screen.ID {
		return fail(http.StatusForbidden, "other_screen", "A screen leaves its own log and no other.")
	}
	var in ScreenLogRequest
	if err := readJSON(w, r, &in, maxLogBody); err != nil {
		return err
	}
	if strings.TrimSpace(in.Text) == "" {
		return badRequest("There is nothing in that log.")
	}
	secrets, err := s.secrets(r)
	if err != nil {
		return err
	}
	// Scrubbed whole and then cut: a cut through an address would leave a piece nobody recognizes as one.
	body := tail(scrub(plain(in.Text), secrets), maxLogText)
	about := []rune(strings.Join(strings.Fields(scrub(plain(in.About), secrets)), " "))
	about = about[:min(len(about), maxLogAbout)]
	l := store.ScreenLog{Screen: who.Screen.ID, Name: who.Screen.Name, About: string(about), Body: body}
	id, err := s.st.AddScreenLog(r.Context(), l)
	if err != nil {
		return err
	}
	return WriteJSON(w, r, http.StatusCreated, ScreenLog{ID: id, Screen: l.Screen, Name: l.Name, At: s.now().Unix(), About: l.About, Size: len(l.Body)})
}

func (s *Server) listLogs(w http.ResponseWriter, r *http.Request, who Who) error {
	if err := s.keeper(who); err != nil { // what an app wrote down may name what is locked
		return err
	}
	all, err := s.st.ScreenLogs(r.Context())
	if err != nil {
		return err
	}
	out := []ScreenLog{}
	for _, l := range all {
		out = append(out, ScreenLog{ID: l.ID, Screen: l.Screen, Name: l.Name, At: l.At, About: l.About, Size: l.Size})
	}
	return WriteJSON(w, r, http.StatusOK, out)
}

func logID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, errNoLog
	}
	return id, nil
}

func (s *Server) readLog(w http.ResponseWriter, r *http.Request, who Who) error {
	if err := s.keeper(who); err != nil {
		return err
	}
	id, err := logID(r)
	if err != nil {
		return err
	}
	l, err := s.st.ScreenLog(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		return errNoLog
	} else if err != nil {
		return err
	}
	w.Header().Set("Content-Disposition", `attachment; filename="tallylamp-log-`+strconv.FormatInt(id, 10)+`.txt"`)
	WriteBody(w, r, http.StatusOK, "text/plain; charset=utf-8", []byte(l.Body))
	return nil
}

func (s *Server) deleteLog(w http.ResponseWriter, r *http.Request, _ Who) error {
	id, err := logID(r)
	if err != nil {
		return err
	}
	if err := s.st.DeleteScreenLog(r.Context(), id); errors.Is(err, store.ErrNotFound) {
		return errNoLog
	} else if err != nil {
		return err
	}
	NoContent(w)
	return nil
}
