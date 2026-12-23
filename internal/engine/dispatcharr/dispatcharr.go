// Package dispatcharr is the optional engine extra for Dispatcharr: who else
// is on the line, and stopping them. It uses the admin API, never for media.
//
// One thing shapes InUse. Dispatcharr's three stats builders (live, VOD and
// catch-up) catch their own errors and answer with an empty list, the same
// bytes as "nobody is watching". So an empty answer is only believed when a
// second, separate count (Config.Active) agrees, and every other doubt is an
// error: the line must never read an unknown as free.
package dispatcharr

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

var _ model.Engine = (*Engine)(nil)

// Config is the admin connection. Give an API key, or a username and password.
type Config struct {
	URL      string
	APIKey   string
	Username string
	Password string

	// UserAgent is what our own media requests are sent with.
	UserAgent string
	// Own are Xtream user names used by nothing but Tallylamp.
	Own []string
	// TV is the Xtream user name the TV app signs in with, when it is known. Its
	// streams are called TheTV until the household names the device.
	TV string
	// Active is the second opinion for an empty stats answer: the number of
	// open streams as the Xtream account call reports it. Without it an empty
	// answer is taken as it is.
	Active func(context.Context) (int, error)
	// Resolve gives the clean name and channel key of a source, "" when unknown.
	Resolve func(model.SourceID) (title, channel string)
	// Film says what a film or an episode another app plays is called here, and its key
	// when the catalog has it. Nil leaves the engine's own name.
	Film func(Listed) (title, key string)

	Timeout time.Duration // per request, 5 s
}

// Listed is a film or an episode as the engine names it: by its listed names alone.
type Listed struct {
	Name            string // of the film, or of the show and the episode in one
	Show            string // of the show, "" for a film
	Season, Episode int    // 0 when the engine does not know
}

// TheTV is what an unnamed device is called that signs in as the TV's user.
const TheTV = "The TV"

// Engine is safe for concurrent use.
type Engine struct {
	cfg  Config
	base string
	http *http.Client
	own  map[string]bool

	names atomic.Pointer[map[string]string]

	mu       sync.Mutex
	channels map[string]int    // channel uuid to id
	users    map[string]string // user id to name
	usersAt  time.Time         // last fetch of users
	now      func() time.Time

	book struct {
		sync.Mutex
		logbook
	}

	auth struct {
		sync.Mutex
		access, refresh string
		nextLogin       time.Time
	}
}

// New checks the settings. It does not contact the server.
func New(cfg Config) (*Engine, error) {
	u, err := url.Parse(strings.TrimSpace(cfg.URL))
	// The parse error quotes its input, so it is replaced, not wrapped.
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" {
		return nil, errors.New("dispatcharr: the server address must be a plain http or https URL")
	}
	if cfg.APIKey == "" && (cfg.Username == "" || cfg.Password == "") {
		return nil, errors.New("dispatcharr: an API key, or an admin name and password, is needed")
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 5 * time.Second
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil // as for the lists and streams (internal/netguard)
	transport.DialContext = (&net.Dialer{Timeout: cfg.Timeout}).DialContext
	e := &Engine{
		cfg:  cfg,
		base: u.Scheme + "://" + u.Host + strings.TrimRight(u.EscapedPath(), "/"),
		http: &http.Client{
			Transport: transport,
			// The API does not redirect, and Go would carry X-API-Key along.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		own:      map[string]bool{},
		channels: map[string]int{},
		users:    map[string]string{},
		now:      time.Now,
	}
	for _, name := range cfg.Own {
		e.own[name] = true
	}
	return e, nil
}

// Name implements model.Engine.
func (e *Engine) Name() string { return "dispatcharr" }

// SetNames replaces the household's names for other apps' devices, by address.
func (e *Engine) SetNames(byAddr map[string]string) {
	m := make(map[string]string, len(byAddr))
	for addr, name := range byAddr {
		m[canonical(addr)] = name
	}
	e.names.Store(&m)
}

func canonical(addr string) string {
	if a, err := netip.ParseAddr(strings.TrimSpace(addr)); err == nil {
		return a.Unmap().String()
	}
	return strings.TrimSpace(addr)
}
