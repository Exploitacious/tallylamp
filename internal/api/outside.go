package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Exploitacious/tallylamp/internal/push"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// This file is the house towards the outside of its own app: notifications on screens where
// Tallylamp is closed, and the two routes other programs of the house may call with a key
// an adult made for them (docs/INTEGRATIONS.md).

func (s *Server) outsideRoutes() {
	s.Handle("GET /api/push", s.getPush)
	s.Handle("PUT /api/push", s.putPush)
	s.Handle("DELETE /api/push", s.deletePush)
	s.Handle("GET /api/tokens", s.getTokens)
	s.Handle("POST /api/tokens", s.postToken)
	s.Handle("DELETE /api/tokens/{id}", s.deleteToken)
	s.Handle("GET /api/state", s.getState)
	s.Handle("POST /api/do", s.postDo)
}

// ---- notifications ----

func (s *Server) getPush(w http.ResponseWriter, r *http.Request, who Who) error {
	out := PushState{}
	if s.parts.Push != nil && who.Adult() && who.Screen.Trust != store.TrustKid {
		var err error
		if out.On, err = s.parts.Push.On(r.Context(), who.Screen.ID); err != nil {
			return err
		}
		out.Key = s.parts.Push.Key()
	}
	return WriteJSON(w, r, http.StatusOK, out)
}

func (s *Server) putPush(w http.ResponseWriter, r *http.Request, who Who) error {
	var in PushRequest
	if err := ReadJSON(w, r, &in); err != nil {
		return err
	}
	if s.parts.Push == nil {
		return fail(http.StatusNotImplemented, "not_built", "This version of Tallylamp can't do that yet.")
	}
	err := s.parts.Push.Keep(r.Context(), store.Push{Screen: who.Screen.ID, Profile: who.Profile.ID, Endpoint: in.Endpoint, Key: in.Key, Auth: in.Auth})
	switch {
	case errors.Is(err, push.ErrAddress):
		return badRequest("Tallylamp doesn't support this browser's notification service.")
	case errors.Is(err, push.ErrKid):
		return fail(http.StatusForbidden, "kid_screen", "Notifications are off on a child's device.")
	case err != nil:
		return err
	}
	NoContent(w)
	return nil
}

func (s *Server) deletePush(w http.ResponseWriter, r *http.Request, who Who) error {
	if s.parts.Push != nil {
		if err := s.parts.Push.Forget(r.Context(), who.Screen.ID); err != nil {
			return err
		}
	}
	NoContent(w)
	return nil
}

// ---- keys for other programs ----

const (
	tokenMark  = "lamp_"
	mostTokens = 30
	aMinute    = 120 // requests one key may make in a minute
)

func (s *Server) getTokens(w http.ResponseWriter, r *http.Request, _ Who) error {
	list, err := s.st.Tokens(r.Context())
	if err != nil {
		return err
	}
	out := []AccessToken{}
	for _, t := range list {
		out = append(out, wireToken(t))
	}
	return WriteJSON(w, r, http.StatusOK, out)
}

func wireToken(t store.Token) AccessToken {
	return AccessToken{ID: t.ID, Name: t.Name, Scope: t.Scope, Created: t.Created, LastUsed: t.LastUsed}
}

func (s *Server) postToken(w http.ResponseWriter, r *http.Request, who Who) error {
	var in AccessToken
	if err := ReadJSON(w, r, &in); err != nil {
		return err
	}
	in.Name = strings.TrimSpace(in.Name)
	switch {
	case in.Name == "" || utf8.RuneCountInString(in.Name) > 40:
		return badRequest("Enter a name for the API key, such as Home Assistant.")
	case in.Scope != "read" && in.Scope != "control":
		return badRequest("Choose Read only or Read and control.")
	}
	had, err := s.st.Tokens(r.Context())
	if err != nil {
		return err
	}
	if len(had) >= mostTokens {
		return badRequest("API key limit reached. Revoke a key first.")
	}
	raw := make([]byte, 40)
	rand.Read(raw) // never fails; see crypto/rand
	t := store.Token{ID: base64.RawURLEncoding.EncodeToString(raw[:8]), Name: in.Name, Scope: in.Scope, Profile: who.Profile.ID, Created: s.now().Unix()}
	secret := tokenMark + base64.RawURLEncoding.EncodeToString(raw[8:])
	hash := sha256.Sum256([]byte(secret))
	if err := s.st.AddToken(r.Context(), t, hash[:]); err != nil {
		return err
	}
	out := wireToken(t)
	out.Secret = secret // this once: only its hash is kept
	w.Header().Set("Cache-Control", "no-store")
	return WriteJSON(w, r, http.StatusCreated, out)
}

func (s *Server) deleteToken(w http.ResponseWriter, r *http.Request, _ Who) error {
	if err := s.st.DeleteToken(r.Context(), r.PathValue("id")); err != nil {
		return err
	}
	NoContent(w)
	return nil
}

// tokens counts what each key asks for.
type tokens struct {
	mu   sync.Mutex
	used map[string]*usage
}

type usage struct {
	from  time.Time
	n     int
	noted time.Time
}

// take counts one request: ok is false when there were too many, note is true when it is
// time to write down that the key is in use.
func (t *tokens) take(id string, now time.Time) (ok, note bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.used == nil {
		t.used = map[string]*usage{}
	}
	u := t.used[id]
	if u == nil {
		u = &usage{}
		t.used[id] = u
	}
	if now.Sub(u.from) >= time.Minute {
		u.from, u.n = now, 0
	}
	u.n++
	if note = now.Sub(u.noted) >= time.Minute; note {
		u.noted = now
	}
	return u.n <= aMinute, note
}

var errNeedToken = fail(http.StatusUnauthorized, "token_needed", "This needs an API key. An adult can create one in Settings under Integrations.")

// identifyProgram reads the key of another program. A session cookie counts for nothing
// here, so no web page can use one that a browser happens to have.
func (s *Server) identifyProgram(r *http.Request, who Who) (Who, error) {
	secret, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || !strings.HasPrefix(secret, tokenMark) || len(secret) > 100 {
		return who, errNeedToken
	}
	hash := sha256.Sum256([]byte(secret))
	t, err := s.st.TokenByHash(r.Context(), hash[:])
	if errors.Is(err, store.ErrNotFound) {
		// Nobody guesses 32 random bytes, but whoever tries gets slower and slower.
		if err := s.auth.WrongKey(who.Client.Addr); err != nil {
			return who, err
		}
		return who, errNeedToken
	}
	if err != nil {
		return who, err
	}
	ok, note := s.tokens.take(t.ID, s.now())
	if !ok {
		return who, fail(http.StatusTooManyRequests, "too_many", "Too many requests with this API key. Send at most 2 a second.")
	}
	if note {
		if err := s.st.TokenUsed(r.Context(), t.ID); err != nil {
			s.log.Warn("api: when a key was used last was not saved", "err", err)
		}
	}
	p, err := s.st.Profile(r.Context(), t.Profile)
	if err != nil {
		return who, err
	}
	who.Token, who.Profile = &t, &p
	who.Shut = true // nobody knows who looks at what it shows
	return who, nil
}

// ---- what is on, for other programs ----

func (s *Server) getState(w http.ResponseWriter, r *http.Request, who Who) error {
	out, err := s.houseState(r.Context(), who)
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	return WriteJSON(w, r, http.StatusOK, out)
}

func (s *Server) houseState(ctx context.Context, who Who) (HouseState, error) {
	out := HouseState{Line: "unknown", Screens: []StateScreen{}}
	if s.parts.Line != nil {
		if l := s.parts.Line.LineNow(ctx, who.Viewer()); l != nil {
			out.Line, out.Say, out.Where, out.Since, out.Recording = l.State, l.Say, l.Where, l.Since, l.Use == "recording"
			for _, v := range l.Viewers {
				if v.Name != "" && !v.External {
					out.Who = append(out.Who, v.Name)
				}
			}
			if l.State == "busy" && l.Card != nil {
				out.On = stateCard(l.Card)
			}
			if l.Next != nil {
				out.Next = &StateRecording{Title: l.Next.Card.Title, Channel: l.Next.Name, Start: l.Next.Start, Stop: l.Next.Stop}
			}
		}
	}
	list, err := s.screens(ctx, who)
	if err != nil {
		return out, err
	}
	for _, d := range list {
		out.Screens = append(out.Screens, StateScreen{ID: d.ID, Name: d.Name, Online: d.Online, Playing: stateCard(d.Playing)})
	}
	return out, nil
}

func stateCard(c *Card) *StateCard {
	if c == nil {
		return nil
	}
	out := &StateCard{Key: c.Key, Kind: c.Kind, Title: c.Title, Sub: c.Sub}
	if c.On != nil {
		out.Program, out.Stop = c.On.Title, c.On.Stop
	}
	return out
}

// postDo is what another program may ask for: play something on a screen, stop a screen,
// record. It goes through the same handlers as the app's own buttons.
func (s *Server) postDo(w http.ResponseWriter, r *http.Request, who Who) error {
	if who.Token == nil || who.Token.Scope != "control" {
		return fail(http.StatusForbidden, "read_only", "This API key is read only. Create one with Read and control.")
	}
	var in Do
	if err := ReadJSON(w, r, &in); err != nil {
		return err
	}
	who.Screen.Name = who.Token.Name // what a screen is told about who sent it
	key := in.Key
	if key == "" && in.Find != "" && s.parts.Find != nil {
		var ok bool
		if key, ok = s.parts.Find(r.Context(), who, in.Find); !ok {
			return fail(http.StatusNotFound, "not_found", "Nothing by that name was found.")
		}
	}
	switch in.Do {
	case "play", "pause", "stop":
		screen, err := s.screenCalled(r.Context(), in.Screen)
		if err != nil {
			return err
		}
		c := Command{Do: in.Do}
		if in.Do == "play" && key != "" {
			c.Target = &Target{Key: key, Start: in.Start}
		} else if in.Do == "play" {
			return badRequest("Send key or find to choose what to play.")
		}
		r.SetPathValue("id", screen)
		return s.pass(w, r, who, "POST /api/screens/{id}/command", c)
	case "record":
		if key == "" {
			return badRequest("Send key or find to choose the channel to record.")
		}
		req := RecordRequest{Channel: key, Start: in.Start, Stop: in.Stop, Title: in.Title}
		if s.parts.OnNow != nil && (req.Stop == 0 || req.Title == "") {
			at := in.Start
			if at == 0 {
				at = s.now().Unix()
			}
			title, start, stop, ok := s.parts.OnNow(key, at)
			if !ok {
				return badRequest("The guide has no program there. Send start, stop and title.")
			}
			req = RecordRequest{Channel: key, Start: start, Stop: stop, Title: title, FromReel: true}
		}
		return s.pass(w, r, who, "POST /api/recordings", req)
	}
	return badRequest("Choose play, pause, stop or record.")
}

// pass hands a request on to one of the app's own handlers.
func (s *Server) pass(w http.ResponseWriter, r *http.Request, who Who, pattern string, body any) error {
	h := s.handlers[pattern]
	if h == nil {
		return fail(http.StatusNotImplemented, "not_built", "This version of Tallylamp can't do that yet.")
	}
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	r.Body, r.ContentLength = io.NopCloser(bytes.NewReader(b)), int64(len(b))
	return h(w, r, who)
}

// screenCalled finds a screen by its id or its name.
func (s *Server) screenCalled(ctx context.Context, name string) (string, error) {
	all, err := s.st.Devices(ctx)
	if err != nil {
		return "", err
	}
	found := ""
	for _, d := range all {
		if d.ID == name {
			return d.ID, nil
		}
		if name != "" && strings.EqualFold(d.Name, name) {
			// Of two with one name, the one that is open.
			if found == "" || s.hub.Online(d.ID) {
				found = d.ID
			}
		}
	}
	if found == "" {
		return "", fail(http.StatusNotFound, "no_screen", "No device has that name.")
	}
	return found, nil
}
