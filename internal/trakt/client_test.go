package trakt

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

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

// not_found names films, whole shows, and a show once more for each season or episode that is not there.
func TestAHistoryNamesWhatItDidNotTake(t *testing.T) {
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
	film := func(n int) Play { return Play{Item{TMDB: n}, time.Now()} }
	episode := func(show, season, number int) Play {
		return Play{Item{Episode: true, TMDB: show, Season: season, Number: number}, time.Now()}
	}
	// A film and a show may carry the same number.
	sent := []Play{film(7), film(8), episode(7, 1, 1), episode(7, 1, 2), episode(7, 2, 1), episode(7, 2, 2), episode(9, 0, 1), episode(9, 1, 1)}
	f.Lack(trakttest.Play{TMDB: 8})
	f.Lack(trakttest.Play{TMDB: 7, Episode: true, Season: 1, Number: 2})
	f.Lack(trakttest.Play{TMDB: 7, Episode: true, Season: 2})
	f.Lack(trakttest.Play{TMDB: 9})
	got, err := c.AddHistory(ctx, app, tok.Access, sent)
	if err != nil {
		t.Fatal(err)
	}
	want := []Item{sent[1].Item, sent[3].Item, sent[4].Item, sent[5].Item, sent[6].Item, sent[7].Item}
	less := func(a, b Item) int {
		return cmp.Or(a.TMDB-b.TMDB, a.Season-b.Season, a.Number-b.Number)
	}
	slices.SortFunc(got, less)
	slices.SortFunc(want, less)
	if !slices.Equal(got, want) {
		t.Fatalf("not taken: %+v, want %+v", got, want)
	}
}

func TestAHistoryAnswerThatDoesNotSay(t *testing.T) {
	for name, answer := range map[string]string{
		"a page":                   "<html></html>",
		"nothing about it":         "{}",
		"a film that was not sent": `{"not_found":{"movies":[{"ids":{"tmdb":2}}]}}`,
		"one without its number":   `{"not_found":{"movies":[{"ids":{"trakt":5}}]}}`,
		"another episode":          `{"not_found":{"episodes":[{"ids":{"tmdb":1},"seasons":[{"number":1,"episodes":[{"number":1}]}]}]}}`,
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(answer))
		}))
		c, err := New("Tallylamp vtest", srv.URL)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := c.AddHistory(t.Context(), App{}, "a", []Play{{Item{TMDB: 1}, time.Now()}}); !errors.Is(err, ErrAway) {
			t.Errorf("%s: %v %v", name, got, err)
		}
		srv.Close()
	}
}
