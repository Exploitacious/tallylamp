package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/Exploitacious/tallylamp/internal/netguard"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// typed remembers of the addresses adults typed whether they led into the house's own network
// then (netguard.Home). It is kept over a restart: otherwise a name that has moved into the house
// since would only have to wait for one. Everything that goes to an address shares its answer.
type typed struct {
	st  *store.Store
	log *slog.Logger

	mu     sync.Mutex
	inside map[string]bool // by the hash of the address: the export of the settings names no server
	homes  map[string]*netguard.Home
}

const typedSetting = "typed"

func newTyped(ctx context.Context, st *store.Store, log *slog.Logger) (*typed, error) {
	t := &typed{st: st, log: log, inside: map[string]bool{}, homes: map[string]*netguard.Home{}}
	if _, err := st.Setting(ctx, typedSetting, &t.inside); err != nil {
		return nil, fmt.Errorf("app: reading what is known of the addresses: %w", err)
	}
	return t, nil
}

// imported takes in what a file knows of addresses that this house does not. What it has seen itself stays: an
// address that has moved into the house since must not be forgotten for a file.
func (t *typed) imported(ctx context.Context) error {
	theirs := map[string]bool{}
	if _, err := t.st.Setting(ctx, typedSetting, &theirs); err != nil {
		return fmt.Errorf("app: reading what is known of the addresses: %w", err)
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	for key, inside := range theirs {
		if _, known := t.inside[key]; known {
			continue
		}
		t.inside[key] = inside
		if h := t.homes[key]; h != nil {
			h.Trust(inside)
		}
	}
	if len(t.inside) == 0 {
		return nil
	}
	if err := t.st.SetSetting(ctx, typedSetting, t.inside); err != nil {
		return fmt.Errorf("app: keeping what is known of the addresses: %w", err)
	}
	return nil
}

// at is the address of a URL somebody typed; nil when it is none, which whoever connects to it says.
func (t *typed) at(addr string) *netguard.Home {
	u, err := url.Parse(addr)
	if err != nil || u.Host == "" {
		return nil
	}
	sum := sha256.Sum256([]byte(netguard.HostPort(u)))
	key := hex.EncodeToString(sum[:12])
	t.mu.Lock()
	defer t.mu.Unlock()
	h := t.homes[key]
	if h == nil {
		h = netguard.Typed(u, func(inside bool) { t.found(key, inside) })
		if inside, ok := t.inside[key]; ok {
			h.Trust(inside)
		}
		t.homes[key] = h
	}
	return h
}

// again forgets the answer for an address that an adult types once more.
func (t *typed) again(addr string) {
	if h := t.at(addr); h != nil {
		h.Again()
	}
}

func (t *typed) found(key string, inside bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.inside[key] = inside
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := t.st.SetSetting(ctx, typedSetting, t.inside); err != nil {
		t.log.Warn("app: keeping what is known of an address", "err", err) // it is asked again after a restart
	}
}

// itself is a client that asks one address and follows it nowhere else.
func itself(home *netguard.Home) *http.Client {
	c := netguard.New(home)
	follow := c.CheckRedirect
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if !home.Is(req.URL) {
			return http.ErrUseLastResponse
		}
		return follow(req, via)
	}
	return c
}
