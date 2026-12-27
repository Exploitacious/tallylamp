package trakt

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/trakt/trakttest"
)

func TestSignInByCodeAndItsRefusals(t *testing.T) {
	f := trakttest.New()
	srv := httptest.NewServer(f)
	defer srv.Close()
	c, err := New("Tallylamp vtest", srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	app := App{ClientID: trakttest.ClientID}
	if _, err := c.DeviceCode(ctx, App{ClientID: "somebody else's"}); !errors.Is(err, ErrKey) {
		t.Fatalf("a wrong app: %v", err)
	}
	code, err := c.DeviceCode(ctx, app)
	if err != nil || code.URL != "https://auth.trakt.tv/activate" {
		t.Fatalf("%+v %v", code, err)
	}
	if _, err := c.DeviceToken(ctx, app, code.Device); !errors.Is(err, ErrPending) {
		t.Fatalf("nobody typed it: %v", err)
	}
	f.Deny(code.User)
	if _, err := c.DeviceToken(ctx, app, code.Device); !errors.Is(err, ErrDenied) {
		t.Fatalf("no: %v", err)
	}
	code, err = c.DeviceCode(ctx, app)
	if err != nil {
		t.Fatal(err)
	}
	f.Approve(code.User)
	tok, err := c.DeviceToken(ctx, app, code.Device)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.DeviceToken(ctx, app, code.Device); !errors.Is(err, ErrExpired) {
		t.Fatalf("used twice: %v", err)
	}
	// A refresh token is good once.
	next, err := c.Refresh(ctx, app, tok.Refresh)
	if err != nil || next.Access == tok.Access {
		t.Fatal(err)
	}
	if _, err := c.Refresh(ctx, app, tok.Refresh); !errors.Is(err, ErrRevoked) {
		t.Fatalf("the spent one: %v", err)
	}
	f.Busy(10)
	if _, err := c.Changes(ctx, app, next.Access); !errors.Is(err, ErrSlow) {
		t.Fatalf("busy: %v", err)
	}
	f.Busy(0)
	f.SignOutAll()
	if _, err := c.Changes(ctx, app, next.Access); !errors.Is(err, ErrRevoked) {
		t.Fatalf("taken back there: %v", err)
	}
}

func TestWatchedEpisodesAsksForSeasonProgress(t *testing.T) {
	f := trakttest.New()
	srv := httptest.NewServer(f)
	defer srv.Close()
	c, err := New("Tallylamp vtest", srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	app := App{ClientID: trakttest.ClientID}
	code, err := c.DeviceCode(ctx, app)
	if err != nil {
		t.Fatal(err)
	}
	f.Approve(code.User)
	tok, err := c.DeviceToken(ctx, app, code.Device)
	if err != nil {
		t.Fatal(err)
	}
	f.Watched(trakttest.Play{Episode: true, TMDB: 321, Season: 2, Number: 3})
	got, err := c.WatchedEpisodes(ctx, app, tok.Access)
	want := Item{Episode: true, TMDB: 321, Season: 2, Number: 3}
	if err != nil || len(got) != 1 || got[0].Item != want || got[0].At.IsZero() {
		t.Fatalf("episode missing from watched history: %v %v", got, err)
	}
}

// The stand-in gives two a page.
func TestAWatchlistIsReadToItsEnd(t *testing.T) {
	f := trakttest.New()
	srv := httptest.NewServer(f)
	defer srv.Close()
	c, err := New("Tallylamp vtest", srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	app := App{ClientID: trakttest.ClientID}
	code, err := c.DeviceCode(ctx, app)
	if err != nil {
		t.Fatal(err)
	}
	f.Approve(code.User)
	tok, err := c.DeviceToken(ctx, app, code.Device)
	if err != nil {
		t.Fatal(err)
	}
	for n := range 5 {
		f.Want(100+n, false)
	}
	got, err := c.Watchlist(ctx, app, tok.Access, false)
	if err != nil || len(got) != 5 {
		t.Fatalf("%v %v", got, err)
	}
}

// The address a person is told to open, and is shown as a code to scan, is Trakt's own and nobody else's.
func TestOnlyTraktsOwnAddressIsShown(t *testing.T) {
	for address, ok := range map[string]bool{
		"https://trakt.tv/activate":            true,
		"https://auth.trakt.tv/activate":       true,
		"https://evil.example?x=.trakt.tv":     false,
		"https://evil.example#.trakt.tv":       false,
		"https://evil.example/trakt.tv":        false,
		"https://trakt.tv@evil.example":        false,
		"https://user@trakt.tv/activate":       false,
		"https://eviltrakt.tv/activate":        false,
		"https://evil.example\\.trakt.tv/go":   false,
		"http://trakt.tv/activate":             false,
		"https://trakt.tv.evil.example/pin":    false,
		"https://auth.trakt.tv:443/activate?a": true,
	} {
		if got := trusted(address); got != ok {
			t.Errorf("%s: %v", address, got)
		}
	}
}
