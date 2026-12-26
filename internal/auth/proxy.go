package auth

import (
	"net/http"
	"net/netip"
	"sync"
)

// watchProxy notices a proxy that nobody told us about. Wrong passwords are counted by address,
// and behind such a proxy everybody has the same one: one person's typing slows the whole
// house down, and nobody is ever seen to be away from home.
type watchProxy struct {
	mu   sync.Mutex
	told map[netip.Addr]bool
	Warn func(addr netip.Addr) // called once for each
}

// UnknownProxy sets who is told about a machine that passes requests on without being in the
// list of trusted proxies.
func (s *Service) UnknownProxy(warn func(addr netip.Addr)) {
	s.proxy.mu.Lock()
	defer s.proxy.mu.Unlock()
	s.proxy.Warn = warn
}

func forwarded(h http.Header) bool {
	return h.Get("X-Forwarded-For") != "" || h.Get("X-Forwarded-Host") != ""
}

// passedOn looks at a request from an address that is not a trusted proxy. Browsers never send
// these headers by themselves. A public address may say anything, so only one of the
// house, where proxies are, is worth a word.
func (w *watchProxy) passedOn(addr netip.Addr, h http.Header) {
	if !forwarded(h) || !LocalAddr(addr) {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.Warn == nil || w.told[addr] || len(w.told) > 20 {
		return
	}
	if w.told == nil {
		w.told = map[netip.Addr]bool{}
	}
	w.told[addr] = true
	w.Warn(addr)
}
