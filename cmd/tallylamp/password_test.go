package main

import (
	"bytes"
	"context"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/auth"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// A forgotten password is replaced on the server, while it runs.
func TestSetPassword(t *testing.T) {
	ctx, path := context.Background(), filepath.Join(t.TempDir(), "tallylamp.db")
	open := func() *store.Store {
		st, err := store.Open(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { st.Close() })
		return st
	}
	running := open()
	au := auth.New(running, auth.Options{Params: &auth.Params{Time: 1, Memory: 64, Threads: 1}})
	var said bytes.Buffer
	if err := setPassword(ctx, open(), strings.NewReader("correct horse battery\n"), &said); err == nil || !strings.Contains(err.Error(), "Finish setting up") {
		t.Errorf("before setup: %v", err)
	}
	if _, err := au.Setup(ctx, "the first one", "Sam", store.Source{}); err != nil {
		t.Fatal(err)
	}
	other := open()
	if err := setPassword(ctx, other, strings.NewReader("short\n"), &said); err == nil {
		t.Error("a short one was taken")
	}
	if err := setPassword(ctx, other, strings.NewReader("correct horse battery\r\n"), &said); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(said.String(), "correct horse battery") {
		t.Error("the password is in the output")
	}
	for pass, good := range map[string]bool{"correct horse battery": true, "the first one": false} {
		if _, _, err := au.SignIn(ctx, netip.MustParseAddr("192.0.2.1"), pass, "Desk", "desktop"); (err == nil) != good {
			t.Errorf("%q: %v", pass, err)
		}
	}
}
