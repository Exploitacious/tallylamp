package api

// First run, signing in, pairing, profiles and preferences.

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/auth"
	"github.com/Exploitacious/tallylamp/internal/config"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// HouseSetting is the store setting that holds the household's House answers
// (without its source, which is kept apart).
const HouseSetting = "house"

func (s *Server) accountRoutes() {
	s.Handle("GET /api/boot", s.getBoot)
	s.Handle("GET /api/health", s.health)
	s.Handle("GET /api/app/tallylamp.apk", s.getApp)
	s.Handle("POST /api/setup/test", s.setupTest)
	s.Handle("POST /api/setup", s.setup)
	s.Handle("POST /api/signin", s.signIn)
	s.Handle("POST /api/signout", s.signOut)
	s.Handle("POST /api/pair", s.pairStart)
	s.Handle("GET /api/pair/{secret}", s.pairPoll)
	s.Handle("POST /api/pair/approve", s.pairApprove)
	s.Handle("POST /api/profile", s.selectProfile)
	s.Handle("POST /api/profiles", s.saveProfile)
	s.Handle("PUT /api/profiles/{id}", s.saveProfile)
	s.Handle("DELETE /api/profiles/{id}", s.deleteProfile)
	s.Handle("GET /api/prefs", s.getPrefs)
	s.Handle("PUT /api/prefs", s.putPrefs)
	s.Handle("GET /api/stream", s.stream)
}

// ---- boot ----

func apiProfile(p store.Profile) Profile {
	return Profile{ID: p.ID, Name: p.Name, Kind: p.Kind, Color: p.Color, HasPIN: p.PINHash != "", Sees: p.Sees}
}

func (s *Server) boot(ctx context.Context, who Who, withHome bool) (Boot, error) {
	b := Boot{Name: "Tallylamp", Build: s.web.build, State: "signed-out", Away: who.Away, Now: s.now().Unix(), Demo: s.demo,
		Catalog: Catalog{State: "empty"}, API: APILevel, OldestApp: OldestApp, App: s.appOffer()}
	done, err := s.auth.SetUp(ctx)
	if err != nil {
		return b, err
	}
	switch {
	case !done:
		b.State = "setup"
		return b, nil
	case !who.SignedIn():
		return b, nil
	}
	profiles, err := s.st.Profiles(ctx)
	if err != nil {
		return b, err
	}
	for _, p := range profiles {
		b.Profiles = append(b.Profiles, apiProfile(p))
	}
	d := who.Screen
	b.Screen = &Screen{ID: d.ID, Name: d.Name, Kind: d.Kind, Trust: d.Trust, First: d.First, Private: d.Private && who.Adult(), This: true, Online: s.hub.Online(d.ID)}
	if s.parts.Catalog != nil {
		b.Catalog = s.parts.Catalog.Status()
	}
	if s.parts.Zone != nil {
		b.Zone = s.parts.Zone()
	}
	if s.parts.Features != nil {
		b.Features = s.parts.Features()
		if !who.Adult() {
			b.Features.EngineAdmin = ""
		}
	}
	if b.Locks, err = s.lockState(ctx, who); err != nil {
		return b, err
	}
	if who.Closed {
		b.State = "closed"
		return b, nil
	}
	if who.Profile == nil {
		b.State = "pick-profile"
		return b, nil
	}
	b.State = "ready"
	p := apiProfile(*who.Profile)
	b.Profile = &p
	prefs, err := s.prefs(ctx, who.Profile.ID)
	if err != nil {
		return b, err
	}
	b.Prefs = &prefs
	if b.Recent, err = s.recent(ctx, who); err != nil {
		return b, err
	}
	if s.parts.Line != nil {
		b.Line = s.parts.Line.Line(who.Viewer())
	}
	if withHome && s.parts.Home != nil {
		// The first screen still opens without it; the app then asks for
		// /api/home itself and shows what is wrong there.
		home, err := s.parts.Home.Home(ctx, who)
		if err != nil {
			s.log.Warn("home not ready for boot", "err", err)
		}
		b.Home = home
	}
	return b, nil
}

// recent is what this screen watched lately, last first. What the catalog no longer knows, or
// this person may not see, is left out.
func (s *Server) recent(ctx context.Context, who Who) ([]Card, error) {
	if s.parts.Catalog == nil {
		return nil, nil
	}
	keys, err := s.st.ScreenChannels(ctx, who.Screen.ID)
	if err != nil {
		return nil, err
	}
	var out []Card
	for _, key := range keys {
		if item, ok := s.parts.Catalog.Item(s.st.Resolve(key), who.Sees()); ok {
			if s.shut(who, item.Card.Key) {
				item.Card = Veil(item.Card)
			}
			out = append(out, item.Card)
		}
	}
	cards := make([]*Card, len(out))
	for i := range out {
		cards[i] = &out[i]
	}
	return out, s.markCards(ctx, who, cards)
}

func (s *Server) writeBoot(w http.ResponseWriter, r *http.Request, who Who, withHome bool) error {
	b, err := s.boot(r.Context(), who, withHome)
	if err != nil {
		return err
	}
	return WriteJSON(w, r, http.StatusOK, b)
}

func (s *Server) getBoot(w http.ResponseWriter, r *http.Request, who Who) error {
	if r.URL.Query().Get("start") == "1" {
		if err := s.started(r.Context(), &who); err != nil {
			return err
		}
	}
	return s.writeBoot(w, r, who, r.URL.Query().Get("with") == "home")
}

func (s *Server) health(w http.ResponseWriter, r *http.Request, _ Who) error {
	if _, err := s.auth.SetUp(r.Context()); err != nil {
		s.log.Error("health: database", "err", err)
		return WriteJSON(w, r, http.StatusServiceUnavailable, Health{Version: s.version})
	}
	return WriteJSON(w, r, http.StatusOK, Health{OK: true, Version: s.version})
}

// ---- the TV app ----

func (s *Server) appOffer() *AppOffer {
	info, ok := s.apps.Offer()
	if !ok {
		return nil
	}
	return &AppOffer{VersionCode: info.VersionCode, VersionName: info.VersionName, Size: info.Size, SHA256: info.SHA256}
}

// getApp gives the TV app: the file somebody copied into the app folder.
func (s *Server) getApp(w http.ResponseWriter, r *http.Request, _ Who) error {
	f, info, ok := s.apps.Open()
	if !ok {
		return fail(http.StatusNotFound, "no_app", "The TV app isn't available on this server.")
	}
	defer f.Close()
	h := w.Header()
	h.Set("Content-Type", "application/vnd.android.package-archive")
	h.Set("Content-Disposition", `attachment; filename="tallylamp.apk"`)
	h.Set("ETag", `"`+info.SHA256+`"`)
	h.Set("Cache-Control", "private, no-cache")
	http.ServeContent(w, r, "", info.Modified, f) // ranges, so that a broken download goes on
	return nil
}

// ---- first run ----

const maxSetting = 500

// SourceOf checks a provider connection as somebody typed it.
func SourceOf(in SourceSettings) (store.Source, error) {
	src := store.Source{
		URL: strings.TrimRight(strings.TrimSpace(in.URL), "/"), Username: strings.TrimSpace(in.Username), Password: in.Password,
		AdminURL: strings.TrimRight(strings.TrimSpace(in.AdminURL), "/"), AdminKey: strings.TrimSpace(in.AdminKey),
		TVUsername: strings.TrimSpace(in.TVUsername), TVPassword: in.TVPassword,
	}
	for _, v := range []string{src.URL, src.Username, src.Password, src.AdminURL, src.AdminKey, src.TVUsername, src.TVPassword} {
		if len(v) > maxSetting {
			return src, badRequest("Shorten the connection details and try again.")
		}
	}
	if _, err := config.HTTPURL(src.URL); err != nil {
		return src, badRequest("Provider URL " + err.Error())
	}
	if src.AdminURL != "" {
		if _, err := config.HTTPURL(src.AdminURL); err != nil {
			return src, badRequest("Provider admin URL " + err.Error())
		}
	}
	return src, nil
}

// WithSaved fills in the secrets that were left out. The app never holds saved ones,
// so an empty one means "the saved one", but only for the same address and login:
// otherwise testing a new address would send the saved password to it.
func WithSaved(src, saved store.Source) store.Source {
	if src.URL != saved.URL {
		return src
	}
	if src.Password == "" && src.Username == saved.Username {
		src.Password = saved.Password
	}
	if src.AdminKey == "" && src.AdminURL == saved.AdminURL {
		src.AdminKey = saved.AdminKey
	}
	if src.TVPassword == "" && src.TVUsername == saved.TVUsername {
		src.TVPassword = saved.TVPassword
	}
	return src
}

func (s *Server) setupTest(w http.ResponseWriter, r *http.Request, _ Who) error {
	var in SourceSettings
	if err := ReadJSON(w, r, &in); err != nil {
		return err
	}
	src, err := SourceOf(in)
	if err != nil {
		return err
	}
	saved, ok, err := s.st.Source(r.Context())
	if err != nil {
		return err
	}
	if ok {
		src = WithSaved(src, saved)
	}
	if src.Username == "" || src.Password == "" {
		return badRequest("Enter the provider username and password.")
	}
	if s.parts.Source == nil {
		return fail(http.StatusNotImplemented, "not_built", "This version of Tallylamp can't test a connection yet.")
	}
	counts, err := s.parts.Source.Test(r.Context(), src)
	if err != nil {
		return s.upstreamFail(err)
	}
	return WriteJSON(w, r, http.StatusOK, counts)
}

// upstreamFail turns a provider error into a sentence. The error itself may
// carry the address with its login, so it is neither sent nor logged.
func (s *Server) upstreamFail(err error) *Fail {
	switch {
	case errors.Is(err, model.ErrDenied):
		return fail(http.StatusBadGateway, "engine_denied", "The provider rejected the username or password. Check both and try again.")
	case errors.Is(err, model.ErrLineBusy):
		return fail(http.StatusBadGateway, "engine_busy", "All provider connections are busy. Try again in a minute.")
	case errors.Is(err, model.ErrGone):
		return fail(http.StatusBadGateway, "engine_wrong_address", "This URL doesn't point to an Xtream service. Check your provider URL.")
	case errors.Is(err, model.ErrTooLarge):
		return fail(http.StatusBadGateway, "engine_too_large", "The provider catalog is too large for this server.")
	case errors.Is(err, model.ErrUnavailable), errors.Is(err, context.DeadlineExceeded):
		return fail(http.StatusBadGateway, "engine_unreachable", "Can't reach the provider. Check the URL and make sure the service is running.")
	}
	s.log.Warn("engine test failed with an unclassified error")
	return fail(http.StatusBadGateway, "engine_failed", "Unexpected response from the provider. Check the URL.")
}

// enter signs this browser in: it replaces the session it had, sets the cookie
// and answers with Boot.
func (s *Server) enter(w http.ResponseWriter, r *http.Request, who Who, token string, d store.Device) error {
	if who.SignedIn() {
		if err := s.auth.SignOut(r.Context(), who.Screen.ID); err != nil {
			return err
		}
		s.gone(who.Screen.ID)
	}
	s.setCookie(w, who.Client, token)
	s.hub.Broadcast("changed", Changed{What: "screens"})
	now := Who{Screen: d, Client: who.Client, Away: who.Away}
	if d.Profile != "" {
		p, err := s.st.Profile(r.Context(), d.Profile)
		if err != nil {
			return err
		}
		now.Profile = &p
	}
	s.known(&now)
	return s.writeBoot(w, r, now, false)
}

func (s *Server) setup(w http.ResponseWriter, r *http.Request, who Who) error {
	var in SetupRequest
	if err := ReadJSON(w, r, &in); err != nil {
		return err
	}
	if err := s.auth.CheckSetupToken(who.Client.Addr, in.Token); err != nil {
		return err
	}
	src, err := SourceOf(in.Source)
	if err != nil {
		return err
	}
	if src.Username == "" || src.Password == "" {
		return badRequest("Enter the provider username and password.")
	}
	first, err := s.auth.Setup(r.Context(), in.Password, in.Profile, src)
	if err != nil {
		return err
	}
	if _, err := time.LoadLocation(in.Zone); err == nil && in.Zone != "" && in.Zone != "Local" {
		if err := s.st.SetSetting(r.Context(), HouseSetting, map[string]string{"zone": in.Zone}); err != nil {
			return err
		}
	}
	if s.parts.SourceChanged != nil {
		s.parts.SourceChanged(src)
	}
	kind := "desktop"
	if strings.Contains(r.UserAgent(), "Mobi") {
		kind = "phone"
	}
	// The person who set the house up is on their own screen.
	token, d, err := s.auth.NewSession(r.Context(), "", kind, store.TrustPersonal, first.ID)
	if err != nil {
		return err
	}
	return s.enter(w, r, who, token, d)
}

// ---- sign in and out ----

func (s *Server) signIn(w http.ResponseWriter, r *http.Request, who Who) error {
	var in SignInRequest
	if err := ReadJSON(w, r, &in); err != nil {
		return err
	}
	token, d, err := s.auth.SignIn(r.Context(), who.Client.Addr, in.Password, in.Screen, in.Kind)
	if err != nil {
		return err
	}
	return s.enter(w, r, who, token, d)
}

func (s *Server) signOut(w http.ResponseWriter, r *http.Request, who Who) error {
	if err := s.auth.SignOut(r.Context(), who.Screen.ID); err != nil {
		return err
	}
	s.gone(who.Screen.ID)
	s.setCookie(w, who.Client, "")
	s.hub.Broadcast("changed", Changed{What: "screens"})
	NoContent(w)
	return nil
}

// ---- pairing ----

func (s *Server) pairStart(w http.ResponseWriter, r *http.Request, who Who) error {
	var in SignInRequest
	if err := ReadJSON(w, r, &in); err != nil {
		return err
	}
	code, secret, expires, err := s.auth.PairStart(r.Context(), who.Client.Addr, in.Screen, in.Kind)
	if err != nil {
		return err
	}
	return WriteJSON(w, r, http.StatusOK, PairStart{Code: code, Secret: secret, Expires: expires.Unix()})
}

func (s *Server) pairPoll(w http.ResponseWriter, r *http.Request, who Who) error {
	state, token, _, err := s.auth.PairPoll(r.Context(), r.PathValue("secret"))
	if err != nil {
		return err
	}
	if state == auth.PairApproved {
		s.setCookie(w, who.Client, token)
		s.hub.Broadcast("changed", Changed{What: "screens"})
	}
	return WriteJSON(w, r, http.StatusOK, PairState{State: state})
}

func (s *Server) pairApprove(w http.ResponseWriter, r *http.Request, _ Who) error {
	var in PairApprove
	if err := ReadJSON(w, r, &in); err != nil {
		return err
	}
	if err := s.auth.PairApprove(in.Code, in.First); err != nil {
		return err
	}
	NoContent(w)
	return nil
}

// ---- profiles ----

func (s *Server) selectProfile(w http.ResponseWriter, r *http.Request, who Who) error {
	if who.Closed {
		return errClosed
	}
	var in SelectProfile
	if err := ReadJSON(w, r, &in); err != nil {
		return err
	}
	if err := s.auth.SelectProfile(r.Context(), who.Screen, in.ID, in.PIN); err != nil {
		return err
	}
	p, err := s.st.Profile(r.Context(), in.ID)
	if err != nil {
		return err
	}
	// What plays is the one before's: their place, and for a child perhaps nothing they may see.
	if who.Profile != nil && who.Profile.ID != p.ID && s.parts.ScreenGone != nil {
		s.parts.ScreenGone(who.Screen.ID)
	}
	if who.Screen, err = s.st.Device(r.Context(), who.Screen.ID); err != nil {
		return err
	}
	if err := s.pick(r.Context(), &who); err != nil {
		return err
	}
	s.hub.SetProfile(who.Screen.ID, p.ID, who.Adult())
	return s.writeBoot(w, r, who, false)
}

// retarget points open streams at what their screens are now on, after a
// profile changed kind or went away.
func (s *Server) retarget(ctx context.Context) error {
	devices, err := s.st.Devices(ctx)
	if err != nil {
		return err
	}
	profiles, err := s.st.Profiles(ctx)
	if err != nil {
		return err
	}
	for _, d := range devices {
		at := slices.IndexFunc(profiles, func(p store.Profile) bool { return p.ID == d.Profile })
		s.hub.SetProfile(d.ID, d.Profile, at >= 0 && profiles[at].Kind == store.Adult)
	}
	return nil
}

func (s *Server) profilesChanged(ctx context.Context) error {
	if err := s.retarget(ctx); err != nil {
		return err
	}
	s.hub.Broadcast("changed", Changed{What: "profiles"})
	return nil
}

func (s *Server) saveProfile(w http.ResponseWriter, r *http.Request, who Who) error {
	var in ProfileRequest
	if err := ReadJSON(w, r, &in); err != nil {
		return err
	}
	opens, err := s.opens(r.Context(), r.PathValue("id"), in)
	if err != nil {
		return err
	}
	if opens {
		if err := s.keeper(who); err != nil {
			return err
		}
	}
	p, err := s.auth.SaveProfile(r.Context(), r.PathValue("id"), auth.ProfileEdit{Name: in.Name, Kind: in.Kind, Color: in.Color, PIN: in.PIN, Sees: in.Sees})
	if err != nil {
		return err
	}
	if err := s.profilesChanged(r.Context()); err != nil {
		return err
	}
	return WriteJSON(w, r, http.StatusOK, apiProfile(p))
}

// opens reports whether a change of a profile could open what is locked: a new PIN is good for every lock, a grown-up
// on a screen of their own is asked for none, which goes for a child who is made one and for somebody new, and how much a child sees
// is their other lock. A name and a color open nothing.
func (s *Server) opens(ctx context.Context, id string, in ProfileRequest) (bool, error) {
	if in.PIN != nil || id == "" {
		return in.PIN != nil || in.Kind == store.Adult, nil
	}
	had, err := s.st.Profile(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil // SaveProfile has the words for it
	}
	return err == nil && (in.Kind != "" && in.Kind != had.Kind || in.Sees != "" && in.Sees != had.Sees), err
}

func (s *Server) deleteProfile(w http.ResponseWriter, r *http.Request, who Who) error {
	// Without a child in the house grown-ups need no PIN of their own to be picked.
	if err := s.keeper(who); err != nil {
		return err
	}
	if err := s.auth.DeleteProfile(r.Context(), r.PathValue("id")); err != nil {
		return err
	}
	if err := s.profilesChanged(r.Context()); err != nil {
		return err
	}
	NoContent(w)
	return nil
}

// ---- preferences ----

// StillMinutesSay refuses a time under an hour that is not one of the two there are.
const StillMinutesSay = "The inactivity timer can also be 15 or 30 minutes."

// StillHoursSay refuses a number of hours that the inactivity timer does not have.
const StillHoursSay = "Set the inactivity timer to 1 to 8 hours, or 0 for never."

// ReadPrefs is a profile's preferences over the household's and the usual ones.
func ReadPrefs(ctx context.Context, st *store.Store, profile string) (Prefs, error) {
	var house House
	if _, err := st.Setting(ctx, HouseSetting, &house); err != nil {
		return Prefs{}, err
	}
	p := Prefs{Theme: "dark", Density: "auto", Languages: house.Languages, Subtitles: "auto", SubtitlesWhen: "always", Picture: "best", Sound: "surround", SubtitleSize: 100, SubtitleBack: "box",
		AutoNext: true, SkipBack: 10, SkipAhead: 30, Follow: "read", StillHours: DefaultStillHours}
	if len(p.Languages) == 0 {
		p.Languages = []string{"en"}
	}
	_, err := st.Prefs(ctx, profile, &p)
	return p, err
}

func (s *Server) prefs(ctx context.Context, profile string) (Prefs, error) {
	return ReadPrefs(ctx, s.st, profile)
}

func language(l string) bool {
	return len(l) >= 2 && len(l) <= 3 && !strings.ContainsFunc(l, func(r rune) bool { return r < 'a' || r > 'z' })
}

func checkPrefs(p Prefs) error {
	switch {
	case !slices.Contains([]string{"auto", "dark", "light", "black"}, p.Theme):
		return badRequest("Choose Use device theme, Dark, Light or Black.")
	case !slices.Contains([]string{"auto", "compact", "comfortable"}, p.Density):
		return badRequest("Choose Automatic, Compact or Comfortable spacing.")
	case len(p.Languages) > 20 || slices.ContainsFunc(p.Languages, func(l string) bool { return !language(l) }):
		return badRequest("Choose up to 20 languages. Use two or three lowercase letters for each language code.")
	case p.Subtitles != "off" && p.Subtitles != "auto" && !language(p.Subtitles):
		return badRequest("Choose Off, Automatic or a subtitle language.")
	case p.SubtitlesWhen != "always" && p.SubtitlesWhen != "foreign":
		return badRequest("Choose Always or Only for other languages.")
	case !slices.Contains([]string{"read", "spoken", "all"}, p.Follow):
		return badRequest("Choose Preferred audio or subtitles, Preferred audio only or All languages.")
	case len(p.Without) > 40 || slices.ContainsFunc(p.Without, func(g string) bool { return g == "" || len(g) > 60 }):
		return badRequest("Hide up to 40 genres. Each name must be 1 to 60 characters.")
	case p.Picture != "best" && p.Picture != "1080" && p.Picture != "save":
		return badRequest("Choose Best available, Up to 1080p or Data saver.")
	case p.Sound != "surround" && p.Sound != "always" && p.Sound != "stereo":
		return badRequest("Choose Automatic, Prefer surround or Stereo.")
	case p.SubtitleSize < 50 || p.SubtitleSize > 250:
		return badRequest("Choose a subtitle size from 50% to 250%.")
	case !slices.Contains([]string{"box", "solid", "none"}, p.SubtitleBack):
		return badRequest("Choose Translucent box, Solid black or Outline only.")
	case p.SkipBack < 5 || p.SkipBack > 120 || p.SkipAhead < 5 || p.SkipAhead > 600:
		return badRequest("Skip back must be 5 to 120 seconds. Skip forward must be 5 to 600 seconds.")
	case p.StillHours < 0 || p.StillHours > MaxStillHours:
		return badRequest(StillHoursSay)
	case p.StillMinutes != 0 && p.StillMinutes != 15 && p.StillMinutes != 30:
		return badRequest(StillMinutesSay)
	case !slices.Contains([]string{"", "ours", "name", "provider", "hand"}, p.GroupsBy):
		return badRequest("Choose a shared, default, alphabetical, provider or custom channel group order.")
	case len(p.Groups) > maxKeys || slices.ContainsFunc(p.Groups, func(g string) bool { return g == "" || len(g) > 300 }):
		return badRequest("Choose up to 2,000 channel groups.")
	case p.WatchedFrom < 0:
		return badRequest("Choose a valid date to start counting channel watch time.")
	case len(p.HomeRows) > 40 || slices.ContainsFunc(p.HomeRows, func(r string) bool { return len(r) > 80 }):
		return badRequest("Choose up to 40 rows for Home. Each row name can contain up to 80 characters.")
	}
	return nil
}

func (s *Server) getPrefs(w http.ResponseWriter, r *http.Request, who Who) error {
	p, err := s.prefs(r.Context(), who.Profile.ID)
	if err != nil {
		return err
	}
	return WriteJSON(w, r, http.StatusOK, p)
}

// pressKept is how long the number of a press counts against an older one. Saves overtake each other only within moments; held
// longer, a device whose clock was set back would have every change it makes after that ignored.
const pressKept = time.Minute

// pressKey is one preference of one person as one screen sets it.
type pressKey struct{ screen, profile, field string }

// pressed is the press that set it last, and when that got here.
type pressed struct {
	press int64
	at    time.Time
}

// layPrefs lays what was sent over what is kept, so a field left out stays as it was. One change at a time: a page that is closed
// sends what still waits while the save before it is on its way, and both laid over the old ones would lose the first. Either of the
// two can get here first, so a save may say which press it came from (`press`, ever growing on a device; older apps leave it out),
// and what a later press of the same screen has set is not set back.
// ponytail: one lock for every profile; one each if a household ever saves enough to wait for another's.
func (s *Server) layPrefs(ctx context.Context, screen, profile string, sent json.RawMessage) (had, p Prefs, err error) {
	var from struct{ Press int64 }
	var fields map[string]json.RawMessage
	if json.Unmarshal(sent, &fields) != nil || json.Unmarshal(sent, &from) != nil {
		return had, p, badRequest(sayUnread)
	}
	delete(fields, "press")
	s.prefsMu.Lock()
	defer s.prefsMu.Unlock()
	now := s.now()
	maps.DeleteFunc(s.presses, func(_ pressKey, was pressed) bool { return now.Sub(was.at) >= pressKept })
	_, minutes := fields["stillMinutes"]
	if from.Press > 0 {
		maps.DeleteFunc(fields, func(field string, _ json.RawMessage) bool {
			return from.Press < s.presses[pressKey{screen, profile, field}].press
		})
	}
	_, kept := fields["stillMinutes"]
	overtaken := minutes && !kept // a later press chose the minutes, or took them away
	rest, err := json.Marshal(fields)
	if err != nil {
		return had, p, err
	}
	if p, err = s.prefs(ctx, profile); err != nil {
		return had, p, err
	}
	had = p
	had.Groups = slices.Clone(p.Groups)
	if json.Unmarshal(rest, &p) != nil {
		return had, p, badRequest(sayUnread)
	}
	// Somebody who chose hours, on an app that knows only those, is not asked after minutes they chose before.
	if !overtaken && p.StillHours != had.StillHours && p.StillMinutes == had.StillMinutes {
		p.StillMinutes = 0
	}
	if err := checkPrefs(p); err != nil {
		return had, p, err
	}
	if err := s.st.SetPrefs(ctx, profile, p); err != nil {
		return had, p, err
	}
	if from.Press > 0 {
		if s.presses == nil {
			s.presses = map[pressKey]pressed{}
		}
		for field := range fields {
			s.presses[pressKey{screen, profile, field}] = pressed{from.Press, now}
		}
	}
	return had, p, nil
}

func (s *Server) putPrefs(w http.ResponseWriter, r *http.Request, who Who) error {
	// Taken in before the lock, so that a slow sender holds nobody up.
	var sent json.RawMessage
	if err := ReadJSON(w, r, &sent); err != nil {
		return err
	}
	had, p, err := s.layPrefs(r.Context(), who.Screen.ID, who.Profile.ID, sent)
	if err != nil {
		return err
	}
	s.changed(who, "prefs", "")
	if p.GroupsBy != had.GroupsBy || !slices.Equal(p.Groups, had.Groups) || p.FavsFirst != had.FavsFirst || p.WatchedFrom != had.WatchedFrom {
		s.changed(who, "channels", "") // the lists of the guide are others now
	}
	return WriteJSON(w, r, http.StatusOK, p)
}

// changed tells the profile's other screens that something of theirs moved.
func (s *Server) changed(who Who, what, key string) {
	s.hub.ToProfile(who.Profile.ID, who.Screen.ID, "changed", Changed{What: what, Key: key})
}
