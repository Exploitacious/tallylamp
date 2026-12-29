package app

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/opensubtitles"
	"github.com/Exploitacious/tallylamp/internal/play"
	"github.com/Exploitacious/tallylamp/internal/store"
	"github.com/Exploitacious/tallylamp/internal/text"
	"github.com/Exploitacious/tallylamp/internal/trakt"
)

// The two services a house can use, both off until a grown-up enters its key: OpenSubtitles
// (subtitles.go) and Trakt. What leaves the house for each is written where a household reads it, under
// Settings, Online services, and in docs/INTEGRATIONS.md.

type services struct {
	a      *App
	st     *store.Store
	online *opensubtitles.Client
	trakt  *trakt.Service

	// ctx ends the looking for subtitles that nobody waits for.
	ctx        context.Context
	stop       context.CancelFunc
	background sync.WaitGroup
	fetching   sync.Mutex

	mu      sync.Mutex
	offers  map[string]offer     // what was last offered, by title and file
	tried   map[string]time.Time // fetched by itself, by title and language
	problem string               // what OpenSubtitles last said was wrong
}

type offer struct {
	opensubtitles.Result
	at time.Time
}

func newServices(a *App) (*services, error) {
	agent := "Tallylamp v" + strings.TrimPrefix(a.cfg.Version, "v")
	s := &services{a: a, st: a.cfg.Store, offers: map[string]offer{}, tried: map[string]time.Time{}}
	s.ctx, s.stop = context.WithCancel(context.Background())
	var err error
	if s.online, err = opensubtitles.New(agent, a.cfg.Services.SubtitlesURL); err != nil {
		return nil, err
	}
	client, err := trakt.New(agent, a.cfg.Services.TraktURL)
	if err != nil {
		return nil, err
	}
	s.trakt = trakt.NewService(a.cfg.Store, client, library{s}, s.traktApp, a.cfg.Log)
	return s, nil
}

// close waits for what runs in the background. The Trakt service ends with App.Run's context.
func (s *services) close() {
	s.stop()
	s.background.Wait()
}

func (s *services) subtitleSetting(ctx context.Context) (store.SubtitleService, error) {
	var v store.SubtitleService
	_, err := s.st.Setting(ctx, store.SubtitleServiceSetting, &v)
	return v, err
}

func (s *services) account(ctx context.Context) (opensubtitles.Account, error) {
	v, err := s.subtitleSetting(ctx)
	return opensubtitles.Account{Key: v.Key, Username: v.Username, Password: v.Password}, err
}

func (s *services) traktApp(ctx context.Context) (trakt.App, bool, error) {
	var v store.TraktApp
	_, err := s.st.Setting(ctx, store.TraktSetting, &v)
	return trakt.App{ClientID: v.ClientID, ClientSecret: v.ClientSecret}, v.ClientID != "", err
}

var errNoService = &api.Fail{Status: http.StatusConflict, Code: "not_set_up", Message: "OpenSubtitles isn't set up. An adult can set it up in Settings under Online services."}

func sayOnline(err error) (status int, code, message string) {
	switch {
	case errors.Is(err, opensubtitles.ErrKey):
		return http.StatusBadGateway, "service_key", "OpenSubtitles rejected the household's API key. An adult can check it in Settings under Online services."
	case errors.Is(err, opensubtitles.ErrLogin):
		return http.StatusBadGateway, "service_login", "OpenSubtitles rejected the username or password. An adult can check them in Settings under Online services."
	case errors.Is(err, opensubtitles.ErrQuota):
		return http.StatusTooManyRequests, "quota", "Today's OpenSubtitles download limit is used up."
	case errors.Is(err, opensubtitles.ErrSlow):
		return http.StatusTooManyRequests, "slow_down", "OpenSubtitles is busy. Try again shortly."
	case errors.Is(err, opensubtitles.ErrGone):
		return http.StatusNotFound, "not_found", "OpenSubtitles doesn't have that file anymore. Choose another."
	}
	return http.StatusBadGateway, "service_away", "OpenSubtitles can't be reached right now. Try again later."
}

func onlineFail(err error, q opensubtitles.Quota) error {
	var f *api.Fail
	if errors.As(err, &f) || errors.Is(err, context.Canceled) {
		return err
	}
	status, code, message := sayOnline(err)
	if code == "quota" && !q.Reset.IsZero() {
		if in := time.Until(q.Reset).Round(time.Hour); in >= time.Hour {
			message += " The limit resets in about " + text.Length(60*int(in.Hours())) + "."
		} else {
			message += " The limit resets within an hour."
		}
	}
	return &api.Fail{Status: status, Code: code, Message: message}
}

// noteOnline remembers what was last wrong, for the settings page.
func (s *services) noteOnline(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case err == nil:
		s.problem = ""
	case errors.Is(err, opensubtitles.ErrKey), errors.Is(err, opensubtitles.ErrLogin):
		_, _, s.problem = sayOnline(err)
	}
}

func left(q opensubtitles.Quota) (*int, int, int64) {
	if !q.Known {
		return nil, q.Allowed, 0
	}
	n := q.Left
	reset := int64(0)
	if !q.Reset.IsZero() {
		reset = q.Reset.Unix()
	}
	return &n, q.Allowed, reset
}

// ---- play.Watcher ----

var _ play.Watcher = (*services)(nil)

// Watched tells Trakt, for somebody who connected it, what a grown-up finished.
func (s *services) Watched(ctx context.Context, who model.Viewer, key string) {
	if !who.Adult || who.Profile == "" {
		return
	}
	if err := s.trakt.Watched(context.WithoutCancel(ctx), who.Profile, key, time.Now()); err != nil {
		s.a.cfg.Log.Error("trakt: noting what was watched", "err", err)
	}
}

// Playing passes on what plays, for somebody who asked for that.
func (s *services) Playing(who model.Viewer, key, state string, percent float64) {
	if who.Adult && who.Profile != "" {
		s.trakt.Playing(who.Profile, key, state, percent)
	}
}

// ---- trakt.Library ----

type library struct{ s *services }

var _ trakt.Library = library{}

// Item is what a film or an episode is to Trakt: the number of the film or of the show, and for an
// episode its season and number. Without a number it is not named.
func (h library) Item(ctx context.Context, key string) (trakt.Item, bool, bool) {
	at, ok := h.s.titleOf(key)
	if !ok {
		return trakt.Item{}, false, false
	}
	t := at.t
	if d, ok := h.s.a.Catalog.Detail(ctx, at.root); ok {
		t = d.Over(t)
	}
	n, err := strconv.Atoi(t.TMDB)
	if err != nil || n <= 0 {
		h.s.a.Catalog.Ask(ctx, at.root) // the engine may know; the next round asks again
		return trakt.Item{}, t.Adult, false
	}
	return trakt.Item{Episode: at.show, TMDB: n, Season: at.season, Number: at.episode}, t.Adult, true
}

// Titles are the films and shows that carry a number. Where two carry the same, the better known one.
func (h library) Titles(ctx context.Context) trakt.Index {
	out := trakt.Index{Films: map[int]trakt.Title{}, Shows: map[int]trakt.Title{}}
	now := h.s.a.Catalog.Current()
	for i := range now.Titles.All {
		t := &now.Titles.All[i]
		n, err := strconv.Atoi(t.TMDB)
		if err != nil || n <= 0 {
			continue
		}
		into := out.Films
		if t.Kind == model.Show {
			into = out.Shows
		}
		if _, ok := into[n]; !ok {
			key := t.Key
			into[n] = trakt.Title{Key: key, Adult: t.Adult, Snap: func() store.Snap { return h.s.snapOf(key, key) }}
		}
	}
	return out
}

func (h library) Person(ctx context.Context, profile string) (there, adult bool, err error) {
	p, err := h.s.st.Profile(ctx, profile)
	if errors.Is(err, store.ErrNotFound) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	return true, p.Kind == store.Adult, nil
}

// Changed has a person's screens read their marks and watchlist again.
func (h library) Changed(profile string) {
	h.s.a.hub.ToProfile(profile, "", "changed", api.Changed{What: "seen"})
	h.s.a.hub.ToProfile(profile, "", "changed", api.Changed{What: "watchlist"})
}

// ---- routes ----

func (s *services) routes(srv *api.Server) {
	srv.Handle("GET /api/titles/{key}/subtitles", s.listSubtitles)
	srv.Handle("POST /api/titles/{key}/subtitles", s.addSubtitle)
	srv.Handle("GET /api/titles/{key}/subtitles/find", s.findSubtitles)
	srv.Handle("POST /api/titles/{key}/subtitles/find", s.fetchSubtitle)
	srv.Handle("GET /api/subtitles/{id}/text", s.subtitleText)
	srv.Handle("PUT /api/subtitles/{id}", s.editSubtitle)
	srv.Handle("DELETE /api/subtitles/{id}", s.deleteSubtitle)

	srv.Handle("GET /api/services", s.getServices)
	srv.Handle("PUT /api/services/opensubtitles", s.putOnline)
	srv.Handle("DELETE /api/services/opensubtitles", s.dropOnline)
	srv.Handle("PUT /api/services/trakt", s.putTraktApp)
	srv.Handle("DELETE /api/services/trakt", s.dropTraktApp)
	srv.Handle("GET /api/trakt", s.getTrakt)
	srv.Handle("PUT /api/trakt", s.putTrakt)
	srv.Handle("DELETE /api/trakt", s.dropTrakt)
	srv.Handle("POST /api/trakt/connect", s.connectTrakt)
	srv.Handle("DELETE /api/trakt/connect", s.cancelTrakt)
	srv.Handle("POST /api/trakt/sync", s.syncTrakt)
}

func (s *services) readServices(ctx context.Context) (api.Services, error) {
	var out api.Services
	v, err := s.subtitleSetting(ctx)
	if err != nil {
		return out, err
	}
	a := opensubtitles.Account{Key: v.Key}
	out.Subtitles = api.SubtitleService{On: a.Ready(), HasKey: v.Key != "", Username: v.Username, HasPassword: v.Password != "", Auto: v.Auto}
	out.Subtitles.Left, out.Subtitles.Allowed, out.Subtitles.Reset = left(s.online.Quota())
	s.mu.Lock()
	out.Subtitles.Problem = s.problem
	s.mu.Unlock()
	app, on, err := s.traktApp(ctx)
	if err != nil {
		return out, err
	}
	out.Trakt = api.TraktHouse{On: on, ClientID: app.ClientID, HasSecret: app.ClientSecret != "", People: []string{}}
	accounts, err := s.st.TraktAccounts(ctx)
	if err != nil {
		return out, err
	}
	for _, x := range accounts {
		if p, err := s.st.Profile(ctx, x.Profile); err == nil {
			out.Trakt.People = append(out.Trakt.People, p.Name)
		} else if !errors.Is(err, store.ErrNotFound) {
			return out, err
		}
	}
	slices.Sort(out.Trakt.People)
	return out, nil
}

func (s *services) answerServices(w http.ResponseWriter, r *http.Request) error {
	out, err := s.readServices(r.Context())
	if err != nil {
		return err
	}
	return api.WriteJSON(w, r, http.StatusOK, out)
}

func (s *services) getServices(w http.ResponseWriter, r *http.Request, _ api.Who) error {
	return s.answerServices(w, r)
}

// entered is a key or a login as typed: trimmed, of a length that makes sense, on one line.
func entered(v string, most int) (string, bool) {
	v = strings.TrimSpace(v)
	return v, len(v) <= most && !strings.ContainsAny(v, "\r\n\x00")
}

func (s *services) putOnline(w http.ResponseWriter, r *http.Request, _ api.Who) error {
	var in api.SubtitleServiceEdit
	if err := api.ReadJSON(w, r, &in); err != nil {
		return err
	}
	ctx := r.Context()
	key, ok1 := entered(in.Key, 200)
	user, ok2 := entered(in.Username, 200)
	if !ok1 || !ok2 || len(in.Password) > 200 {
		return bad("That key or login is too long.")
	}
	s.a.saving.Lock()
	defer s.a.saving.Unlock()
	v, err := s.subtitleSetting(ctx)
	if err != nil {
		return err
	}
	old := v
	if key != "" {
		v.Key = key
	}
	if in.SignOut {
		v.Username, v.Password = "", ""
	}
	if user != "" && user != v.Username {
		v.Username, v.Password = user, "" // a password goes with its user name
	}
	if in.Password != "" {
		v.Password = in.Password
	}
	if in.Auto != nil {
		v.Auto = *in.Auto
	}
	if v.Username != "" && v.Password == "" {
		return bad("Enter the password for that username.")
	}
	a := opensubtitles.Account{Key: v.Key, Username: v.Username, Password: v.Password}
	changed := v.Key != old.Key || v.Username != old.Username || v.Password != old.Password
	if changed && !a.Ready() {
		return bad("Enter an API key.")
	}
	if err := s.st.SetSetting(ctx, store.SubtitleServiceSetting, v); err != nil {
		return err
	}
	if changed {
		s.online.Forget()
		s.mu.Lock()
		clear(s.tried)
		s.mu.Unlock()
		// Asked now, so that a wrong key or password is said while somebody is looking.
		_, err := s.online.Check(ctx, a)
		s.noteOnline(err)
		if err != nil {
			_, _, message := sayOnline(err)
			s.mu.Lock()
			s.problem = message
			s.mu.Unlock()
		}
	}
	return s.answerServices(w, r)
}

func (s *services) dropOnline(w http.ResponseWriter, r *http.Request, _ api.Who) error {
	if err := s.st.SetSetting(r.Context(), store.SubtitleServiceSetting, store.SubtitleService{}); err != nil {
		return err
	}
	s.online.Forget()
	s.mu.Lock()
	s.problem = ""
	clear(s.offers)
	s.mu.Unlock()
	return s.answerServices(w, r)
}

func (s *services) putTraktApp(w http.ResponseWriter, r *http.Request, _ api.Who) error {
	var in api.TraktHouseEdit
	if err := api.ReadJSON(w, r, &in); err != nil {
		return err
	}
	ctx := r.Context()
	var v store.TraktApp
	if _, err := s.st.Setting(ctx, store.TraktSetting, &v); err != nil {
		return err
	}
	id, ok := entered(in.ClientID, 200)
	if id == "" && in.ClientSecret != nil {
		id = v.ClientID // a new secret for the app there is
	}
	if !ok || id == "" || strings.ContainsAny(id, " \t") {
		return bad("Paste your Trakt app's client ID.")
	}
	replace := v.ClientID != "" && v.ClientID != id
	if replace {
		v.ClientSecret = ""
	}
	v.ClientID = id
	if in.ClientSecret != nil {
		secret, ok := entered(*in.ClientSecret, 200)
		if !ok {
			return bad("That client secret is too long.")
		}
		v.ClientSecret = secret
	}
	// Only a valid change of app may revoke sign-ins and discard queued watches.
	if replace {
		if err := s.trakt.DisconnectAll(ctx); err != nil {
			return err
		}
	}
	if err := s.st.SetSetting(ctx, store.TraktSetting, v); err != nil {
		return err
	}
	return s.answerServices(w, r)
}

func (s *services) dropTraktApp(w http.ResponseWriter, r *http.Request, _ api.Who) error {
	if err := s.trakt.DisconnectAll(r.Context()); err != nil {
		return err
	}
	if err := s.st.SetSetting(r.Context(), store.TraktSetting, store.TraktApp{}); err != nil {
		return err
	}
	return s.answerServices(w, r)
}

func (s *services) answerTrakt(w http.ResponseWriter, r *http.Request, who api.Who) error {
	ctx := r.Context()
	_, on, err := s.traktApp(ctx)
	if err != nil {
		return err
	}
	st, err := s.trakt.State(ctx, who.Profile.ID)
	if err != nil {
		return err
	}
	out := api.Trakt{Available: on, Connected: st.Connected, Name: st.Name, Playing: st.Playing, Watchlist: st.Watchlist, Waiting: st.Waiting, Unknown: st.Unknown, Problem: st.Problem}
	if !st.Synced.IsZero() {
		out.Synced = st.Synced.Unix()
	}
	if st.SignIn != nil {
		out.Code = &api.TraktCode{Code: st.SignIn.User, URL: st.SignIn.URL, Expires: st.SignIn.Expires.Unix()}
	}
	return api.WriteJSON(w, r, http.StatusOK, out)
}

func (s *services) getTrakt(w http.ResponseWriter, r *http.Request, who api.Who) error {
	return s.answerTrakt(w, r, who)
}

func traktFail(err error) error {
	switch {
	case errors.Is(err, trakt.ErrNoApp):
		return &api.Fail{Status: http.StatusConflict, Code: "not_set_up", Message: "Trakt isn't set up. An adult can set it up in Settings under Online services."}
	case errors.Is(err, trakt.ErrNotConnected):
		return &api.Fail{Status: http.StatusConflict, Code: "not_connected", Message: "No Trakt account is connected."}
	case errors.Is(err, trakt.ErrKey):
		return &api.Fail{Status: http.StatusBadGateway, Code: "service_key", Message: "Trakt rejected the household's app. An adult can check its client ID in Settings under Online services."}
	case errors.Is(err, trakt.ErrSlow):
		return &api.Fail{Status: http.StatusTooManyRequests, Code: "slow_down", Message: "Trakt is busy. Try again shortly."}
	case errors.Is(err, trakt.ErrAway), errors.Is(err, trakt.ErrFull), errors.Is(err, trakt.ErrLocked), errors.Is(err, trakt.ErrRevoked):
		return &api.Fail{Status: http.StatusBadGateway, Code: "service_away", Message: "Trakt can't be reached right now. Try again later."}
	}
	return err
}

func (s *services) connectTrakt(w http.ResponseWriter, r *http.Request, who api.Who) error {
	if _, err := s.trakt.Connect(r.Context(), who.Profile.ID); err != nil {
		return traktFail(err)
	}
	return s.answerTrakt(w, r, who)
}

func (s *services) cancelTrakt(w http.ResponseWriter, r *http.Request, who api.Who) error {
	s.trakt.Cancel(who.Profile.ID)
	return s.answerTrakt(w, r, who)
}

func (s *services) putTrakt(w http.ResponseWriter, r *http.Request, who api.Who) error {
	var in api.TraktEdit
	if err := api.ReadJSON(w, r, &in); err != nil {
		return err
	}
	if err := s.trakt.Set(r.Context(), who.Profile.ID, in.Playing, in.Watchlist); err != nil {
		return traktFail(err)
	}
	return s.answerTrakt(w, r, who)
}

func (s *services) dropTrakt(w http.ResponseWriter, r *http.Request, who api.Who) error {
	revoked, err := s.trakt.Disconnect(r.Context(), who.Profile.ID)
	if err != nil {
		return err
	}
	return api.WriteJSON(w, r, http.StatusOK, api.TraktGone{Revoked: revoked})
}

func (s *services) syncTrakt(w http.ResponseWriter, r *http.Request, who api.Who) error {
	if err := s.trakt.SyncNow(r.Context(), who.Profile.ID); err != nil {
		return traktFail(err)
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusAccepted)
	return nil
}
