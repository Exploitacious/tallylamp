package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Exploitacious/tallylamp/internal/apk"
	"github.com/Exploitacious/tallylamp/internal/auth"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/push"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// ---- what other packages supply ----

// Item is a catalog entry as one kind of viewer may see it.
type Item struct {
	Card Card
	// Sources are the engine rows behind the key, kept with what people save so
	// it survives a rename. For an episode include the show's "series:" rows.
	Sources []model.SourceID
}

// CatalogView is the read model, as the people routes see it.
type CatalogView interface {
	Status() Catalog
	// Item looks a key up (channel, film, show, episode, event, team, recording).
	// sees is Who.Sees: with a kid's reach it is false for what they may not see. It
	// is also false for a key nothing goes by.
	Item(key, sees string) (Item, bool)
}

// LineView describes the line for one viewer; it redacts what they may not see.
type LineView interface {
	Line(v model.Viewer) *Line
	// LineNow is Line for whoever asks without a screen that listens: it looks who is on
	// first, for a moment, when nobody has lately.
	LineNow(ctx context.Context, v model.Viewer) *Line
}

// HomeView builds the first screen.
type HomeView interface {
	Home(ctx context.Context, who Who) (*Home, error)
}

// PlayingView says what a screen is playing.
type PlayingView interface {
	Playing(screen string) *Card
}

// SourceTester tries an engine connection and counts what it lists. Errors
// wrap the model.Err... upstream errors.
type SourceTester interface {
	Test(ctx context.Context, src store.Source) (Catalog, error)
}

// Parts are what the rest of the program plugs in. Any may be nil.
type Parts struct {
	Catalog  CatalogView
	Programs ProgramView
	// Secrets are words that are taken out of what a screen writes down, beside what the store holds:
	// the provider's own login and address.
	Secrets  func() []string
	Line     LineView
	Home     HomeView
	Playing  PlayingView
	Source   SourceTester
	Features func() Features
	// Zone is the household's time zone by name (Boot.Zone).
	Zone func() string
	// OnStream adds events a screen should get as it connects, such as a
	// prompt still waiting for it.
	OnStream func(who Who) []Message
	// SourceChanged is called after the engine connection is first saved.
	SourceChanged func(store.Source)
	// Regrouped is called after an adult corrects the curator.
	Regrouped func()
	// Locked reports whether the house locked anything, and Shut whether a channel, a game or a
	// recording is locked and closed on the viewer's screen.
	Locked func() bool
	Shut   func(v model.Viewer, key string) bool
	// Imported is called after everything people decided was replaced by a file.
	Imported func(ctx context.Context) error
	// Importing is called when such a file has arrived, before any of it is taken in. It refuses with a sentence while
	// something would be lost, and else holds still whatever keeps a part of the household in memory, until done is
	// called with whether the file was taken in. done is always to be called.
	Importing func(ctx context.Context) (done func(ctx context.Context, replaced bool) error, err error)
	// Push tells screens things while Tallylamp is closed on them; nil: nobody is told.
	Push PushService
	// Expires is when the provider subscription ends; zero when nobody has said.
	Expires func() time.Time
	// Find is the key of what somebody most likely means by a name.
	Find func(ctx context.Context, who Who, text string) (key string, ok bool)
	// OnNow is the program on a channel at a moment.
	OnNow func(channel string, at int64) (title string, start, stop int64, ok bool)
	// ScreenGone is called when a screen's sign-in ends, so that what it was
	// playing ends with it.
	ScreenGone func(screen string)
	// PasswordSetBy names what sets the household password at every start, "" when it is the
	// household that does: then it can be changed in the settings.
	PasswordSetBy string
}

// PushService is *push.Service.
type PushService interface {
	Key() string
	On(ctx context.Context, screen string) (bool, error)
	Keep(ctx context.Context, p store.Push) error
	Forget(ctx context.Context, screen string) error
	ToProfile(ctx context.Context, profile string, n push.Note) int
}

// Config is what New needs.
type Config struct {
	Store     *store.Store
	Auth      *auth.Service
	Log       *slog.Logger
	Events    *Hub  // nil: New makes one
	Web       fs.FS // the built web app; nil: none
	BasePath  string
	PublicURL *url.URL
	Hosts     []string
	Version   string
	Demo      bool
	Parts     Parts
	AppDir    string // the folder with the TV app to give; "": none
}

// Who is asking.
type Who struct {
	Screen  store.Device   // zero when not signed in
	Profile *store.Profile // nil until somebody is picked
	Client  auth.Client
	Away    bool         // from outside the house network
	Token   *store.Token // another program with a key; Profile is then whoever made it
	Box     string       // the address of the screen, when it names that one device
	Near    string       // the same also when several screens have it

	// Locks (locks.go): what the house locked is closed to them, but for one channel; a PIN has
	// opened the settings; the app waits for one, and Profile is nil.
	Shut   bool
	Opened string
	Door   bool
	Closed bool
}

// SignedIn reports a signed-in screen.
func (w Who) SignedIn() bool { return w.Screen.ID != "" }

// Adult reports that an adult is picked. Anyone else gets the restricted view.
func (w Who) Adult() bool { return w.Profile != nil && w.Profile.Kind == store.Adult }

// Sees is how far the catalog is open to this viewer: "" for an adult, else a kid's
// reach. Somebody without a profile gets the narrowest.
func (w Who) Sees() string {
	switch {
	case w.Adult():
		return ""
	case w.Profile != nil && w.Profile.Sees == store.SeesFamily:
		return store.SeesFamily
	}
	return store.SeesKids
}

// Viewer is Who as the other packages name people.
func (w Who) Viewer() model.Viewer {
	v := model.Viewer{Screen: w.Screen.ID, Where: w.Screen.Name, Adult: w.Adult(), First: w.Screen.First, Addr: w.Box, Near: w.Near, Shut: w.Shut, Opened: w.Opened,
		Private: w.Screen.Private && w.Adult()}
	if w.Profile != nil {
		v.Profile, v.Name = w.Profile.ID, w.Profile.Name
	}
	return v
}

// Handler serves one route. The policy has already been applied. It either
// writes the answer and returns nil, or returns an error and writes nothing.
type Handler func(w http.ResponseWriter, r *http.Request, who Who) error

// ---- server ----

const (
	requestLimit = 30 * time.Second
	// playLimit is longer because pressing play can mean asking another person first.
	playLimit = time.Minute
)

// Server is the HTTP front: policy, security and routing around the handlers.
type Server struct {
	tokens  tokens // of other programs
	boxes   boxes
	st      *store.Store
	auth    *auth.Service
	log     *slog.Logger
	hub     *Hub
	parts   Parts
	base    string
	public  *url.URL
	hosts   []string
	version string
	demo    bool
	web     *webApp
	apps    *apk.Shelf
	now     func() time.Time

	mux      *http.ServeMux
	handler  http.Handler
	handlers map[string]Handler

	prefsMu sync.Mutex           // one change of preferences at a time (layPrefs)
	presses map[pressKey]pressed // and which press set what, for a while; guarded by it
}

// New builds the server with every route that needs only the store. Add the
// rest with Handle before serving.
func New(c Config) (*Server, error) {
	if c.Store == nil || c.Auth == nil || c.Log == nil {
		return nil, errors.New("api: store, auth and log are required")
	}
	if c.BasePath == "" {
		c.BasePath = "/"
	}
	if c.Events == nil {
		c.Events = NewHub(c.Log)
	}
	web, err := loadWeb(c.Web, c.BasePath, c.Version)
	if err != nil {
		return nil, err
	}
	s := &Server{
		st: c.Store, auth: c.Auth, log: c.Log, hub: c.Events, parts: c.Parts,
		base: c.BasePath, public: c.PublicURL, hosts: c.Hosts, version: c.Version, demo: c.Demo,
		web: web, apps: apk.NewShelf(c.AppDir, c.Log), now: time.Now, mux: http.NewServeMux(), handlers: map[string]Handler{},
	}
	for _, rule := range Routes {
		s.mux.Handle(rule.Pattern, s.route(rule))
	}
	// Unknown API, media and image addresses are errors, not pages of the app.
	// One pattern per method: a bare prefix would conflict with "GET /".
	nothing := func(w http.ResponseWriter, r *http.Request) {
		writeError(w, r, s.log, "unknown", fail(http.StatusNotFound, "no_such_route", "There is nothing at that address."))
	}
	for _, prefix := range []string{"/api/", "/m/", "/img/"} {
		for _, method := range []string{"GET", "POST", "PUT", "PATCH", "DELETE"} {
			s.mux.HandleFunc(method+" "+prefix, nothing)
		}
	}
	s.handler = s.mux
	if s.base != "/" {
		s.handler = http.StripPrefix(strings.TrimSuffix(s.base, "/"), s.mux)
	}

	s.Handle("GET /", s.serveWeb)
	s.accountRoutes()
	s.libraryRoutes()
	s.houseRoutes()
	s.screenRoutes()
	s.householdRoutes()
	s.dataRoutes()
	s.outsideRoutes()
	s.lockRoutes()
	s.logRoutes()
	return s, nil
}

// gone ends what belongs to a sign-in that is over: its event streams and what it
// was playing.
func (s *Server) gone(screen string) {
	s.hub.Drop(screen)
	s.boxes.gone(screen)
	if s.parts.ScreenGone != nil {
		s.parts.ScreenGone(screen)
	}
}

// Events is the hub, for packages that tell screens things.
func (s *Server) Events() *Hub { return s.hub }

// Handle attaches a handler to a pattern from Routes. Call it before serving;
// an unknown or twice-used pattern is a programming error and panics.
func (s *Server) Handle(pattern string, h Handler) {
	if !slices.ContainsFunc(Routes, func(r Rule) bool { return r.Pattern == pattern }) {
		panic("api: route not in the policy table: " + pattern)
	}
	if s.handlers[pattern] != nil {
		panic("api: route handled twice: " + pattern)
	}
	s.handlers[pattern] = h
}

// Missing lists routes nothing handles yet. They answer 501.
func (s *Server) Missing() []string {
	var out []string
	for _, r := range Routes {
		if s.handlers[r.Pattern] == nil {
			out = append(out, r.Pattern)
		}
	}
	return out
}

func requestID() string {
	b := make([]byte, 6)
	rand.Read(b) // never fails
	return hex.EncodeToString(b)
}

// ServeHTTP applies what every request gets: an id, security headers, the Host
// allow-list and the base path.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	client := s.auth.Client(r)
	h := w.Header()
	h.Set("X-Request-Id", requestID())
	securityHeaders(h, client.Secure)
	defer func() {
		if p := recover(); p != nil {
			if p == http.ErrAbortHandler {
				panic(p)
			}
			s.log.Error("panic serving request", "request", h.Get("X-Request-Id"), "panic", fmt.Sprint(p), "stack", string(debug.Stack()))
			writeError(w, r, s.log, "panic", fail(http.StatusInternalServerError, "internal", "Something went wrong on the server. Try again."))
		}
	}()
	if !s.hostAllowed(client.Host) {
		writeError(w, r, s.log, "host", fail(http.StatusMisdirectedRequest, "unknown_host",
			"Tallylamp doesn't answer to that address. Add it with TALLYLAMP_HOSTS or TALLYLAMP_PUBLIC_URL."))
		return
	}
	if s.base != "/" && r.URL.Path+"/" == s.base {
		http.Redirect(w, r, s.base, http.StatusPermanentRedirect)
		return
	}
	s.handler.ServeHTTP(w, r)
}

const contentPolicy = "default-src 'none'; script-src 'self'; style-src 'self'; style-src-attr 'unsafe-inline'; " +
	"img-src 'self' data: blob:; font-src 'self'; media-src 'self' blob: data:; connect-src 'self'; worker-src 'self' blob:; " +
	"manifest-src 'self'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'"

func securityHeaders(h http.Header, secure bool) {
	h.Set("Content-Security-Policy", contentPolicy)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Permissions-Policy", "camera=(), geolocation=(), microphone=(), payment=(), usb=()")
	if secure { // browsers ignore it over http and complain
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
	}
}

// hostKey is a host[:port] in one spelling.
func hostKey(hostport string) string {
	h := strings.ToLower(hostport)
	h = strings.TrimSuffix(strings.TrimSuffix(h, ":443"), ":80")
	return strings.TrimSuffix(h, ".")
}

// Names nobody can register on the public internet, so a hostile web page
// can't point one at this server (DNS rebinding).
var localSuffixes = []string{".local", ".lan", ".home.arpa", ".internal", ".localhost"}

func (s *Server) hostAllowed(hostport string) bool {
	name := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		name = h
	}
	name = strings.TrimSuffix(strings.ToLower(strings.Trim(name, "[]")), ".")
	switch {
	case name == "":
		return false
	case s.public != nil && strings.EqualFold(name, s.public.Hostname()), slices.Contains(s.hosts, name):
		return true
	}
	if ip, err := netip.ParseAddr(name); err == nil {
		return auth.LocalAddr(ip)
	}
	if strings.Contains(name, ":") {
		return false
	}
	return !strings.Contains(name, ".") || slices.ContainsFunc(localSuffixes, func(x string) bool { return strings.HasSuffix(name, x) })
}

// sameOrigin guards a changing request against another site making the
// browser send it. Every current browser sends Origin on those.
func (s *Server) sameOrigin(r *http.Request, client auth.Client) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return r.Header.Get("Sec-Fetch-Site") == "same-origin"
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	return hostKey(u.Host) == hostKey(client.Host) ||
		(s.public != nil && u.Scheme == s.public.Scheme && hostKey(u.Host) == hostKey(s.public.Host))
}

// limitOf is how long a request to a route may take. Media and the stream of news go on for as long as somebody watches.
func limitOf(path string) (limit time.Duration, limited bool) {
	switch {
	case !strings.HasPrefix(path, "/api/"), path == "/api/stream", strings.HasPrefix(path, "/api/app/"): // the app is a large file
		return 0, false
	case path == "/api/play", strings.HasSuffix(path, "/seek"):
		return playLimit, true
	case path == "/api/import": // the time to arrive, and then the usual time to be read in
		return importWait + requestLimit, true
	}
	return requestLimit, true
}

// route wraps a handler in the policy for its rule.
func (s *Server) route(rule Rule) http.HandlerFunc {
	method, path, _ := strings.Cut(rule.Pattern, " ")
	limit, limited := limitOf(path)
	changes := method != http.MethodGet
	return func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		if limited {
			ctx, cancel := context.WithTimeout(r.Context(), limit)
			defer cancel()
			r = r.WithContext(ctx)
		}
		if q := r.URL.Query(); changes && (q.Has("press") || q.Has("after")) {
			r = r.WithContext(model.Pressed(r.Context(), q.Get("press"), q.Get("after")))
		}
		err := func() error {
			client := s.auth.Client(r)
			if changes {
				if rule.Level != NeedToken && !s.sameOrigin(r, client) {
					return fail(http.StatusForbidden, "cross_origin", "That request came from another site, so it was refused.")
				}
				if ct, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); r.ContentLength != 0 && (err != nil || ct != "application/json") {
					return fail(http.StatusUnsupportedMediaType, "not_json", "The app must send JSON.")
				}
			}
			who := Who{Client: client, Away: s.auth.Away(client.Addr)}
			var err error
			if rule.Level == NeedToken {
				who, err = s.identifyProgram(r, who)
			} else {
				who, err = s.identify(w, r, client)
			}
			if err != nil {
				return err
			}
			if err := s.permit(r, rule.Level, who); err != nil {
				return err
			}
			h := s.handlers[rule.Pattern]
			if h == nil {
				return fail(http.StatusNotImplemented, "not_built", "This version of Tallylamp can't do that yet.")
			}
			return h(w, r, who)
		}()
		if err != nil {
			writeError(w, r, s.log, rule.Pattern, err)
		}
		// The pattern, never the address: paths carry keys and secrets.
		s.log.Debug("request", "route", rule.Pattern, "request", w.Header().Get("X-Request-Id"), "ms", time.Since(start).Milliseconds())
	}
}

// identify reads the session cookie. No or a dead session is not an error; the
// policy decides what a stranger may do.
func (s *Server) identify(w http.ResponseWriter, r *http.Request, client auth.Client) (Who, error) {
	who := Who{Client: client, Away: s.auth.Away(client.Addr)}
	cookie, err := r.Cookie(auth.CookieName)
	if errors.Is(err, http.ErrNoCookie) {
		return who, nil
	}
	if err != nil {
		return who, err
	}
	d, renew, err := s.auth.Session(r.Context(), cookie.Value)
	if errors.Is(err, auth.ErrSignedOut) {
		return who, nil
	}
	if err != nil {
		return who, err
	}
	who.Screen, who.Box, who.Near = d, s.boxes.of(client, d.ID, s.now()), near(client)
	if renew {
		s.setCookie(w, client, cookie.Value)
	}
	return who, s.pick(r.Context(), &who)
}

// pick reads who is on the screen, and what is open to them.
func (s *Server) pick(ctx context.Context, who *Who) error {
	who.Profile = nil
	if id := who.Screen.Profile; id != "" {
		p, err := s.st.Profile(ctx, id)
		switch {
		case errors.Is(err, store.ErrNotFound):
		case err != nil:
			return err
		default:
			who.Profile = &p
		}
	}
	s.known(who)
	return nil
}

func (s *Server) setCookie(w http.ResponseWriter, client auth.Client, token string) {
	http.SetCookie(w, auth.Cookie(token, s.base, client.Secure))
}

var (
	errNeedProfile = fail(http.StatusForbidden, "profile_needed", "Choose who's watching first.")
	errNeedAdult   = fail(http.StatusForbidden, "adult_needed", "Switch to an adult profile to do this.")
)

// permit applies a route's level.
func (s *Server) permit(r *http.Request, level Level, who Who) error {
	if level == NeedSetup || level == NeedSetupOrAdult {
		done, err := s.auth.SetUp(r.Context())
		if err != nil {
			return err
		}
		switch {
		case level == NeedSetup && done:
			return auth.ErrAlreadySetUp
		case level == NeedSetup:
			return nil // the handler checks the token in the body
		case !done:
			return s.auth.CheckSetupToken(who.Client.Addr, r.Header.Get("X-Setup-Token"))
		}
		level = NeedAdult
	}
	switch {
	case level == NeedNone:
		return nil
	case level == NeedToken:
		if who.Token == nil {
			return errNeedToken
		}
		return nil
	case !who.SignedIn():
		return auth.ErrSignedOut
	case who.Closed && r.Pattern != "POST /api/unlock":
		// A closed app waits for its PIN even for data belonging to the screen itself.
		return errClosed
	case level == NeedScreen:
		return nil
	case level == NeedNoKid && who.Profile == nil:
		return nil
	case level == NeedNoKid && !who.Adult():
		return errNeedAdult
	case who.Profile == nil:
		return errNeedProfile
	case (level == NeedAdult || level == NeedSettings) && !who.Adult():
		return errNeedAdult
	case level == NeedSettings && who.Screen.Locks.Settings && !who.Door:
		return ErrDoor
	}
	return nil
}
