package auth

import (
	"context"
	"net/http"
	"net/netip"
	"time"

	"github.com/Exploitacious/tallylamp/internal/store"
)

// A TV signs in by showing a short code that an adult approves on a screen that
// is already in. Pending codes live in memory: they last five minutes.
const (
	PairLife    = 5 * time.Minute
	codeLength  = 6
	pairsMax    = 30
	pairsPerNet = 3
)

type pair struct {
	code, name, kind string
	from             netip.Prefix
	expires          time.Time
	approved         bool
	first            bool // whoever let it in said that it always comes first
}

// PairState values.
const (
	PairWaiting  = "waiting"
	PairApproved = "approved"
	PairExpired  = "expired"
)

func (s *Service) prunePairs() {
	now := s.now()
	for secret, p := range s.pairs {
		if !now.Before(p.expires) {
			delete(s.pairs, secret)
		}
	}
}

// makeRoom ends the oldest waiting code of the address that has most of them, so that one guest
// can't hold them all. When everybody has only one, nobody is thrown out for the next.
func (s *Service) makeRoom() {
	waiting := map[netip.Prefix]int{}
	for _, p := range s.pairs {
		if !p.approved {
			waiting[p.from]++
		}
	}
	goes := ""
	for secret, p := range s.pairs {
		if n := waiting[p.from]; p.approved || n < 2 {
			continue
		} else if had := s.pairs[goes]; had == nil || n > waiting[had.from] || n == waiting[had.from] && p.expires.Before(had.expires) {
			goes = secret
		}
	}
	delete(s.pairs, goes)
}

// PairStart opens a pairing and returns the code to show and the secret the new
// screen polls with.
func (s *Service) PairStart(ctx context.Context, addr netip.Addr, name, kind string) (shown, secret string, expires time.Time, err error) {
	if ok, err := s.SetUp(ctx); err != nil {
		return "", "", expires, err
	} else if !ok {
		return "", "", expires, refuse(http.StatusConflict, "not_set_up", "Finish setting up Tallylamp before pairing a device.")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prunePairs()
	from, same := bucket(addr), 0
	taken := map[string]bool{}
	for _, p := range s.pairs {
		taken[p.code] = true
		if p.from == from {
			same++
		}
	}
	if same < pairsPerNet && len(s.pairs) >= pairsMax {
		s.makeRoom()
	}
	if len(s.pairs) >= pairsMax || same >= pairsPerNet {
		return "", "", expires, refuse(http.StatusTooManyRequests, "too_many_codes", "Too many active pairing codes. Try again in a few minutes.")
	}
	for shown = code(letters, codeLength); taken[shown]; {
		shown = code(letters, codeLength)
	}
	secret = code("abcdefghijklmnopqrstuvwxyz234567", 40)
	expires = s.now().Add(PairLife)
	s.pairs[secret] = &pair{code: shown, name: cleanName(name, 40), kind: kind, from: from, expires: expires}
	return shown, secret, expires, nil
}

// PairApprove lets the screen showing this code in, and says whether it always comes first on the
// line. The caller is an adult.
func (s *Service) PairApprove(entered string, first bool) error {
	want := normalizeCode(entered)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prunePairs()
	for _, p := range s.pairs {
		if p.code == want && !p.approved {
			p.approved, p.first = true, first
			return nil
		}
	}
	return refuse(http.StatusNotFound, "no_such_code", "That pairing code is wrong or has expired. Check the new device's code or get a new one.")
}

// PairPoll reports a pairing. The first poll after approval gets the session
// token, once.
func (s *Service) PairPoll(ctx context.Context, secret string) (state, token string, d store.Device, err error) {
	s.mu.Lock()
	s.prunePairs()
	p := s.pairs[secret]
	switch {
	case p == nil:
		s.mu.Unlock()
		return PairExpired, "", d, nil
	case !p.approved:
		s.mu.Unlock()
		return PairWaiting, "", d, nil
	}
	delete(s.pairs, secret) // single use, whatever happens next
	s.mu.Unlock()
	token, d, err = s.newScreen(ctx, p.name, p.kind, p.first)
	if err != nil {
		return "", "", d, err
	}
	return PairApproved, token, d, nil
}
