package api

import (
	"sync"
	"time"

	"github.com/Exploitacious/tallylamp/internal/auth"
)

// boxes remembers which screens have come from which address, to know whether an address stands for one
// device. That matters for a TV that runs our app and another one: whoever goes from one to the other
// is asked nothing (docs/LINE.md, "A screen that comes first"), and somebody else's TV must never be taken
// for it. Behind a container's network or a proxy a whole house can have one address.
type boxes struct {
	mu   sync.Mutex
	seen map[string]map[string]time.Time // by address, then by screen
}

const (
	boxFor  = 24 * time.Hour // a screen that has not come from there for so long has moved
	boxMost = 1000
)

// near is the address of a device in the house, "" when it is somebody's in between.
func near(c auth.Client) string {
	if c.Passed || c.Addr.IsLoopback() || !auth.LocalAddr(c.Addr) {
		return ""
	}
	return c.Addr.Unmap().String()
}

// of is the address of a screen when it names that one device, else "".
func (b *boxes) of(c auth.Client, screen string, now time.Time) string {
	addr := near(c)
	if screen == "" || addr == "" {
		return ""
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.seen == nil || len(b.seen) >= boxMost {
		b.seen = map[string]map[string]time.Time{}
	}
	here := b.seen[addr]
	if here == nil {
		here = map[string]time.Time{}
		b.seen[addr] = here
	}
	here[screen] = now
	for id, at := range here {
		if now.Sub(at) >= boxFor {
			delete(here, id)
		}
	}
	if len(here) > 1 {
		return ""
	}
	return addr
}

// gone: a screen has signed out.
func (b *boxes) gone(screen string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for addr, here := range b.seen {
		if delete(here, screen); len(here) == 0 {
			delete(b.seen, addr)
		}
	}
}
