package app

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/store"
)

// What an address said on the day it was typed holds over a restart: the name of a provider that
// leads into the house since then is refused, until an adult types it once more.
func TestWhatAnAddressMeantIsKept(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "lamp.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	start := func() *typed {
		t.Helper()
		s, err := newTyped(ctx, st, slog.New(slog.DiscardHandler))
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	const addr = "http://localhost:9191" // a name, and it leads here
	first := start()
	if in, err := first.at(addr).Inside(ctx); err != nil || !in {
		t.Fatalf("on the day it is typed: %v %v", in, err)
	}
	if first.at("http://LOCALHOST:9191/x") != first.at(addr) || first.at("http://localhost:9192") == first.at(addr) || first.at("::") != nil {
		t.Error("an address is a name and a port")
	}
	for key := range first.inside { // as if it had led outside that day
		first.found(key, false)
	}
	again := start()
	if in, err := again.at(addr).Inside(ctx); err != nil || in {
		t.Errorf("after a restart: %v %v", in, err)
	}
	again.again(addr)
	if in, err := again.at(addr).Inside(ctx); err != nil || !in {
		t.Errorf("typed again: %v %v", in, err)
	}
	if in, err := start().at(addr).Inside(ctx); err != nil || !in {
		t.Errorf("and after another restart: %v %v", in, err)
	}
}

// Finding out what kind of engine it is asks the engine and nobody it points to.
func TestAskingWhatItIsStaysThere(t *testing.T) {
	var asked atomic.Int32
	device := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { asked.Add(1) }))
	defer device.Close()
	engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/core/version/" {
			http.Redirect(w, r, device.URL+"/cgi-bin/reboot", http.StatusFound)
		}
	}))
	defer engine.Close()
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "lamp.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	homes, err := newTyped(ctx, st, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	c := &connection{src: store.Source{URL: engine.URL}, home: homes.at(engine.URL)}
	c.kind(ctx)
	if asked.Load() != 0 {
		t.Error("a device in the house was asked")
	}
}
