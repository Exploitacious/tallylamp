package auth

import (
	"net/http"
	"net/netip"
	"slices"
	"strings"
)

// Client is where a request comes from, seen through trusted proxies only.
type Client struct {
	Addr   netip.Addr
	Secure bool   // the browser used https
	Host   string // the name the browser asked for
	Passed bool   // a proxy nobody named passed it on, so Addr is that proxy's
}

func contains(list []netip.Prefix, a netip.Addr) bool {
	return slices.ContainsFunc(list, func(p netip.Prefix) bool { return p.Contains(a) })
}

func lastValue(h http.Header, name string) string {
	all := h.Values(name)
	if len(all) == 0 {
		return ""
	}
	parts := strings.Split(all[len(all)-1], ",")
	return strings.TrimSpace(parts[len(parts)-1])
}

// Client reads the peer, and the forwarded headers only when the peer is a
// trusted proxy.
func (s *Service) Client(r *http.Request) Client {
	c := Client{Secure: r.TLS != nil, Host: r.Host}
	if ap, err := netip.ParseAddrPort(r.RemoteAddr); err == nil {
		c.Addr = ap.Addr().Unmap().WithZone("")
	}
	if !contains(s.proxies, c.Addr) {
		s.proxy.passedOn(c.Addr, r.Header)
		c.Passed = forwarded(r.Header)
		return c
	}
	// The nearest hop is last; walk back past our own proxies.
	chain := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(chain) - 1; i >= 0; i-- {
		a, err := netip.ParseAddr(strings.TrimSpace(chain[i]))
		if err != nil {
			break
		}
		c.Addr = a.Unmap().WithZone("")
		if !contains(s.proxies, c.Addr) {
			break
		}
	}
	if p := lastValue(r.Header, "X-Forwarded-Proto"); p != "" {
		c.Secure = strings.EqualFold(p, "https")
	}
	if h := lastValue(r.Header, "X-Forwarded-Host"); h != "" {
		c.Host = h
	}
	return c
}

// Tailscale's ranges. The IPv6 one sits inside the private fc00::/7.
var tailnet = []netip.Prefix{netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("fd7a:115c:a1e0::/48")}

// LocalAddr reports an address only reachable from the house or the tailnet.
func LocalAddr(a netip.Addr) bool {
	a = a.Unmap()
	return a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast() || contains(tailnet, a)
}

// Away reports whether an address is outside the house: not in the configured
// house networks, or, with none configured, not a private address. The tailnet
// counts as away unless the household lists it.
func (s *Service) Away(a netip.Addr) bool {
	switch {
	case a.IsLoopback():
		return false
	case len(s.house) > 0:
		return !contains(s.house, a)
	case contains(tailnet, a):
		return true
	}
	return !a.IsPrivate() && !a.IsLinkLocalUnicast()
}
