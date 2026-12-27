package auth

import (
	"math"
	"net/http"
	"net/netip"
	"sync"
	"time"
)

// ---- guessing ----

const (
	freeTries = 5
	maxWait   = 15 * time.Minute
	forget    = time.Hour
	maxSeen   = 10_000
)

type attempts struct {
	fails int
	until time.Time
	last  time.Time
	busy  bool
}

// throttle slows password and token guessing per address: a few free tries,
// then a wait that doubles. One try at a time per address, so a burst can't
// outrun the count.
type throttle struct {
	mu   sync.Mutex
	now  func() time.Time
	seen map[netip.Prefix]*attempts
}

// bucket groups an IPv6 /64, which one device can rotate through.
func bucket(a netip.Addr) netip.Prefix {
	bits := a.BitLen()
	if a.Is6() {
		bits = 64
	}
	p, _ := a.Prefix(bits) // the zero Addr gives the zero Prefix, one shared bucket
	return p
}

func slow(wait time.Duration) *Error {
	e := refuse(http.StatusTooManyRequests, "slow_down", "Too many attempts. Wait a moment and try again.")
	e.RetryAfter = time.Duration(math.Ceil(wait.Seconds())) * time.Second
	return e
}

// A try ends right (the count is cleared), wrong (it grows) or unjudged: we
// failed before comparing, which must neither punish nor clear, or a caller
// could wipe their count by hanging up.
type verdict int

const (
	right verdict = iota
	wrong
	unjudged
)

// begin claims a try; call release with how it ended.
func (t *throttle) begin(addr netip.Addr) (release func(verdict), err error) {
	k := bucket(addr)
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	a := t.seen[k]
	if a != nil && !a.busy && now.Sub(a.last) > forget {
		a = nil
	}
	if a == nil {
		if t.seen == nil {
			t.seen = map[netip.Prefix]*attempts{}
		}
		if len(t.seen) >= maxSeen {
			for key, old := range t.seen {
				if !old.busy && now.Sub(old.last) > time.Minute {
					delete(t.seen, key)
				}
			}
			if len(t.seen) >= maxSeen {
				return nil, slow(time.Minute)
			}
		}
		a = &attempts{}
		t.seen[k] = a
	}
	if a.busy {
		return nil, slow(time.Second)
	}
	if now.Before(a.until) {
		return nil, slow(a.until.Sub(now))
	}
	a.busy, a.last = true, now
	return func(v verdict) {
		t.mu.Lock()
		defer t.mu.Unlock()
		a.busy, a.last = false, t.now()
		switch v {
		case right:
			delete(t.seen, k)
			return
		case unjudged:
			return
		}
		a.fails++
		if over := a.fails - freeTries; over >= 0 {
			a.until = a.last.Add(min(time.Second<<min(over, 20), maxWait))
		}
	}, nil
}

// WrongKey counts a key that belongs to nobody against the address it came from, like a
// wrong password.
func (s *Service) WrongKey(addr netip.Addr) error {
	release, err := s.keys.begin(addr)
	if err != nil {
		return err
	}
	release(wrong)
	return nil
}
