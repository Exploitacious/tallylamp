// Package upstream speaks the Xtream Codes API: the lists, the guide, the
// per-title calls and the three ways of opening media. It implements
// model.Lister and model.Opener.
//
// Xtream puts the username and password into every URL, so nothing in this
// package logs, and every error it returns is built from fixed words (see
// internal/neterr). No request ever carries an Authorization header, a cookie
// or a Referer: Dispatcharr forwards some of those to the provider.
package upstream

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // the server's zone must load in an image without zoneinfo

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/netguard"
)

var (
	_ model.Lister = (*Client)(nil)
	_ model.Opener = (*Client)(nil)
)

// DefaultUserAgent names our requests, which is also how the engine adapter
// recognizes our own streams on the line.
const DefaultUserAgent = "Tallylamp"

// Config is the engine connection and its deadlines. Zero durations take the
// defaults.
type Config struct {
	URL       string // "http://host:9191", a path prefix is kept
	Username  string
	Password  string
	UserAgent string
	Home      *netguard.Home // the same address; nil: it is asked for itself whether it is private

	Connect   time.Duration // dial and TLS handshake, 10 s
	FirstByte time.Duration // media: request to first byte of the body, 30 s
	Idle      time.Duration // media: longest silence inside a read, 20 s

	ListFirstByte time.Duration // lists and guide: the engine builds them first, 2 min
	ListIdle      time.Duration // lists and guide, 1 min
	ListTotal     time.Duration // lists, guide and title calls end to end, 15 min
}

// Client is safe for concurrent use. It does not limit media opens: the line
// does that, and only holders of a grant may call an Open method.
type Client struct {
	cfg   Config
	base  string // scheme, host and prefix without a trailing slash
	creds string // "user/pass", path escaped
	api   *http.Client
	media *http.Client

	mu       sync.Mutex
	zone     *time.Location
	sessions map[string]session // film URL to the session URL it redirected to
}

// New checks the settings. It does not contact the server.
func New(cfg Config) (*Client, error) {
	u, err := url.Parse(strings.TrimSpace(cfg.URL))
	// The parse error quotes its input, so it is replaced, not wrapped.
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("upstream: the server address must be a plain http or https URL")
	}
	if cfg.Username == "" || cfg.Password == "" {
		return nil, errors.New("upstream: a username and password are needed")
	}
	if cfg.UserAgent == "" {
		cfg.UserAgent = DefaultUserAgent
	}
	def := func(d *time.Duration, v time.Duration) {
		if *d <= 0 {
			*d = v
		}
	}
	def(&cfg.Connect, 10*time.Second)
	def(&cfg.FirstByte, 30*time.Second)
	def(&cfg.Idle, 20*time.Second)
	def(&cfg.ListFirstByte, 2*time.Minute)
	def(&cfg.ListIdle, time.Minute)
	def(&cfg.ListTotal, 15*time.Minute)

	home := cfg.Home
	if home == nil {
		home = netguard.Typed(u, nil)
	}
	transport := func() *http.Transport {
		t := http.DefaultTransport.(*http.Transport).Clone()
		t.Proxy = nil // see netguard.New
		t.DialContext = home.Dial(net.Dialer{Timeout: cfg.Connect, KeepAlive: 30 * time.Second})
		t.TLSHandshakeTimeout = cfg.Connect
		t.MaxResponseHeaderBytes = 64 << 10
		return t
	}
	api := transport()
	media := transport()
	// One connection per media request, closed with its body: a second request
	// must never find the first one still open. Ranges and compression do not mix.
	media.DisableKeepAlives = true
	media.DisableCompression = true
	media.ForceAttemptHTTP2 = false
	media.Protocols = new(http.Protocols)
	media.Protocols.SetHTTP1(true)
	// Whoever allowed the opening gets hold of its connections.
	dial := media.DialContext
	media.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		conn, err := dial(ctx, network, addr)
		if hold := model.HoldFrom(ctx); err == nil && hold != nil {
			return hold(conn)
		}
		return conn, err
	}

	return &Client{
		cfg:      cfg,
		base:     u.Scheme + "://" + u.Host + strings.TrimRight(u.EscapedPath(), "/"),
		creds:    url.PathEscape(cfg.Username) + "/" + url.PathEscape(cfg.Password),
		api:      &http.Client{Transport: api, CheckRedirect: checkRedirect(home)},
		media:    &http.Client{Transport: media, CheckRedirect: checkRedirect(home)},
		sessions: map[string]session{},
	}, nil
}

var (
	errRedirectLoop   = errors.New("too many redirects")
	errRedirectScheme = errors.New("redirect to something that is not http")
	errRedirectHome   = errors.New("redirect from outside into the house")
)

const maxRedirects = 5

// checkRedirect lets an answer send us on: an engine to itself, as Dispatcharr does with every
// film, and a provider to any public server. The dialer refuses everything in the house but the
// engine, and that is only ever sent to by itself.
func checkRedirect(home *netguard.Home) func(req *http.Request, via []*http.Request) error {
	return func(req *http.Request, via []*http.Request) error {
		if len(via) > maxRedirects {
			return errRedirectLoop
		}
		if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
			return errRedirectScheme
		}
		if home.Is(req.URL) && !home.Is(via[len(via)-1].URL) {
			if inside, err := home.Inside(req.Context()); err != nil || inside {
				return errRedirectHome
			}
		}
		// Go turns a name and password in the address into an Authorization header,
		// and fills Referer with the previous URL, password and all.
		req.URL.User = nil
		req.Header.Del("Referer")
		req.Header.Del("Authorization")
		req.Header.Del("Cookie")
		return nil
	}
}

func (c *Client) apiURL(script string, params url.Values) string {
	q := url.Values{"username": {c.cfg.Username}, "password": {c.cfg.Password}}
	for k, v := range params {
		q[k] = v
	}
	return c.base + "/" + script + "?" + q.Encode()
}

// sourceID reads "kind:123". Only digits reach a URL.
func sourceID(id model.SourceID, kinds ...string) (kind, num string, err error) {
	kind, num, ok := strings.Cut(string(id), ":")
	n, perr := strconv.ParseInt(num, 10, 64)
	if ok && perr == nil && n > 0 {
		for _, k := range kinds {
			if k == kind {
				return kind, strconv.FormatInt(n, 10), nil
			}
		}
	}
	return "", "", errors.New("upstream: not a " + strings.Join(kinds, " or ") + " source")
}

// alive is a context check for loops that do not otherwise block.
func alive(ctx context.Context, op string) error {
	if err := ctx.Err(); err != nil {
		return ctxError(op, err)
	}
	return nil
}
