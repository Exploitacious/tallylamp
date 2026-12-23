// Package netguard keeps requests out of the house that somebody outside of it had a say
// in: artwork in a provider's list, a guide on a stranger's server, the engine's lists and
// streams, which redirect wherever the provider likes. The check sits in the dialer, so it
// sees the address that is really connected to, after name resolution and on every redirect.
package netguard

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

const maxRedirects = 4

// What New's client refuses. Both reach the caller through errors.Is.
var (
	ErrPrivate  = errors.New("that address is not public")
	ErrRedirect = errors.New("redirect refused")
)

// Ranges that are not the public internet, beyond what netip names: "this"
// network, carrier NAT and tailnets, protocol and documentation blocks,
// benchmarking, reserved space, and the IPv6 forms that carry an IPv4 address
// inside them.
var reserved = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001::/32"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
}

var globalV6 = netip.MustParsePrefix("2000::/3")

// Public reports whether an address belongs to the public internet.
func Public(a netip.Addr) bool {
	a = a.Unmap().WithZone("")
	if !a.IsValid() || !a.IsGlobalUnicast() || a.IsPrivate() || (a.Is6() && !globalV6.Contains(a)) {
		return false
	}
	for _, p := range reserved {
		if p.Contains(a) {
			return false
		}
	}
	return true
}

// HostPort is a URL's address with its port written out.
func HostPort(u *url.URL) string {
	port := u.Port()
	if port == "" {
		port = "80"
		if u.Scheme == "https" {
			port = "443"
		}
	}
	return net.JoinHostPort(strings.ToLower(u.Hostname()), port)
}

// lookupLimit is how long finding an address may take.
const lookupLimit = 5 * time.Second

// Inside reports whether a name or an address leads into the house's own network.
func Inside(ctx context.Context, host string) (bool, error) {
	if a, err := netip.ParseAddr(host); err == nil {
		return !Public(a), nil
	}
	ctx, cancel := context.WithTimeout(ctx, lookupLimit)
	defer cancel()
	list, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	return slices.ContainsFunc(list, func(a netip.Addr) bool { return !Public(a) }), err
}

// Home is an address an adult typed, which may lead into the house's own network. Whether it
// does is asked once, at the first connection after they typed it, and what it says is what
// that adult trusted: a name that was public that day is never followed into the house later,
// whatever its server says by then. Safe for concurrent use; a nil Home is no address.
type Home struct {
	host, port string
	found      func(inside bool)

	mu            sync.Mutex
	known, inside bool
}

// Typed is an address nobody has connected to yet. found, which may be nil, is told what the
// first connection finds out.
func Typed(u *url.URL, found func(inside bool)) *Home {
	host, port, _ := net.SplitHostPort(HostPort(u)) // made of the two a moment ago
	return &Home{host: host, port: port, found: found}
}

// Trust sets the answer that was found out before.
func (h *Home) Trust(inside bool) *Home {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.known, h.inside = true, inside
	return h
}

// Again has the next connection ask anew: an adult has typed the address again.
func (h *Home) Again() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.known = false
}

// Is reports whether a request goes to this address: the same name and port, or from http
// to https at the same name.
func (h *Home) Is(u *url.URL) bool {
	host, port, _ := net.SplitHostPort(HostPort(u))
	return h.is(host, port)
}

func (h *Home) is(host, port string) bool {
	return h != nil && strings.EqualFold(host, h.host) && (port == h.port || port == "443" && h.port == "80")
}

// Inside reports whether the address leads into the house.
func (h *Home) Inside(ctx context.Context) (bool, error) {
	if h == nil {
		return false, nil
	}
	inside, asked, err := h.ask(ctx)
	if asked && h.found != nil {
		h.found(inside)
	}
	return inside, err
}

func (h *Home) ask(ctx context.Context) (inside, asked bool, err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.known {
		return h.inside, false, nil
	}
	if inside, err = Inside(ctx, h.host); err != nil {
		return false, false, err
	}
	h.known, h.inside = true, inside
	return inside, true, nil
}

// Dial connects to public addresses, and to this one wherever it leads when it led into the
// house on the day it was typed.
func (h *Home) Dial(d net.Dialer) func(ctx context.Context, network, address string) (net.Conn, error) {
	guarded := d
	guarded.Control = func(_, address string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(address)
		if err != nil || !Public(ap.Addr()) {
			return ErrPrivate
		}
		return nil
	}
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		if host, port, err := net.SplitHostPort(address); err == nil && h.is(host, port) {
			inside, err := h.Inside(ctx)
			if err != nil {
				return nil, err
			}
			if inside {
				return d.DialContext(ctx, network, address)
			}
		}
		return guarded.DialContext(ctx, network, address)
	}
}

// New returns a client that connects to public addresses and to home, the one address on
// the house's own network somebody trusted; nil trusts none. No proxy: one would do the
// connecting out of the check's sight.
func New(home *Home) *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Proxy = nil
	t.MaxResponseHeaderBytes = 32 << 10
	t.MaxIdleConnsPerHost = 8
	t.DialContext = home.Dial(net.Dialer{Timeout: 5 * time.Second})
	return &http.Client{
		Transport: t,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			switch {
			case len(via) > maxRedirects,
				req.URL.Scheme != "http" && req.URL.Scheme != "https",
				req.URL.User != nil,
				// Only what started at the trusted address may end there.
				home.Is(req.URL) && !home.Is(via[0].URL):
				return ErrRedirect
			}
			req.Header.Del("Referer")
			return nil
		},
	}
}
