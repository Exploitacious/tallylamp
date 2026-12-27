package trakt

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/store"
	"github.com/Exploitacious/tallylamp/internal/trakt/trakttest"
)

// shelf is a house with the films and episodes a test names, and one grown-up in it.
type shelf struct {
	items map[string]Item
	index Index
}

func (h shelf) Item(_ context.Context, key string) (Item, bool, bool) {
	it, ok := h.items[key]
	return it, false, ok
}
func (h shelf) Titles(context.Context) Index                       { return h.index }
func (h shelf) Person(context.Context, string) (bool, bool, error) { return true, true, nil }
func (h shelf) Changed(string)                                     {}

// bench is a service against the stand-in, gone through by hand: nothing runs by itself.
type bench struct {
	t     *testing.T
	s     *Service
	st    *store.Store
	f     *trakttest.Fake
	lib   shelf
	log   *bytes.Buffer
	now   time.Time
	asked func(*http.Request) // called before the stand-in answers
}

const sam = "sam"

func newBench(t *testing.T) *bench {
	t.Helper()
	b := &bench{t: t, f: trakttest.New(), log: &bytes.Buffer{}, now: time.Now(),
		lib: shelf{items: map[string]Item{}, index: Index{Films: map[int]Title{}, Shows: map[int]Title{}}}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if b.asked != nil {
			b.asked(r)
		}
		b.f.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "lamp.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	err = st.Setup(t.Context(), "hash", store.Profile{ID: sam, Name: "Sam", Kind: store.Adult, Color: "news"}, store.Source{URL: "http://engine", Username: "u", Password: "p"})
	if err != nil {
		t.Fatal(err)
	}
	c, err := New("Tallylamp vtest", srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	b.st = st
	b.s = NewService(st, c, b.lib, func(context.Context) (App, bool, error) { return App{ClientID: trakttest.ClientID}, true, nil },
		slog.New(slog.NewTextHandler(b.log, nil)))
	b.s.now = func() time.Time { return b.now }
	return b
}

// signIn connects the account of whoever the stand-in says types codes now.
func (b *bench) signIn() {
	b.t.Helper()
	ctx, app := b.t.Context(), App{ClientID: trakttest.ClientID}
	code, err := b.s.client.DeviceCode(ctx, app)
	if err != nil {
		b.t.Fatal(err)
	}
	b.f.Approve(code.User)
	tok, err := b.s.client.DeviceToken(ctx, app, code.Device)
	if err != nil {
		b.t.Fatal(err)
	}
	g := &signing{code: code, cancel: func() {}}
	b.s.signs[sam] = g
	if err := b.s.signedIn(ctx, sam, app, g, tok); err != nil {
		b.t.Fatal(err)
	}
}

// finished queues something watched an hour ago.
func (b *bench) finished(key string, it Item) {
	b.t.Helper()
	b.lib.items[key] = it
	if err := b.s.Watched(b.t.Context(), sam, key, b.now.Add(-time.Hour)); err != nil {
		b.t.Fatal(err)
	}
}

func (b *bench) account() store.TraktAccount {
	b.t.Helper()
	a, ok, err := b.st.TraktAccount(b.t.Context(), sam)
	if err != nil || !ok {
		b.t.Fatal("no account", err)
	}
	return a
}

// round is one of the service's, after that much time.
func (b *bench) round(later time.Duration) {
	b.now = b.now.Add(later)
	b.s.account(b.t.Context(), sam)
}

func (b *bench) told(tmdb int) (n int) {
	for _, p := range b.f.State().History {
		if p.TMDB == tmdb {
			n++
		}
	}
	return n
}

// Trakt answers "done" and names under not_found what it could not place.
func TestWhatTraktDoesNotKnowIsNotLost(t *testing.T) {
	b := newBench(t)
	b.signIn()
	b.finished("m:known", Item{TMDB: 1})
	b.finished("m:unknown", Item{TMDB: 2})
	b.f.Lack(trakttest.Play{TMDB: 2})
	b.round(0)
	if b.told(1) != 1 || b.told(2) != 0 {
		t.Fatalf("%+v", b.f.State().History)
	}
	b.f.Know()
	b.round(25 * time.Hour)
	if b.told(2) != 1 || b.told(1) != 1 {
		t.Fatalf("what Trakt did not know did not reach it later: %+v", b.f.State().History)
	}
}

func TestAnAnswerThatCannotBeReadKeepsWhatWaits(t *testing.T) {
	b := newBench(t)
	b.signIn()
	b.finished("m:one", Item{TMDB: 1})
	b.f.Garble(true)
	b.round(0)
	if n, err := b.st.TraktWaiting(t.Context(), sam); err != nil || n != 1 {
		t.Fatalf("%d waiting %v", n, err)
	}
	b.f.Garble(false)
	b.round(2 * time.Hour)
	if b.told(1) != 1 {
		t.Fatalf("%+v", b.f.State().History)
	}
}

// An answer may fail every time it is given. What Trakt already has, also from such an answer, still leaves the queue.
func TestWhatTraktHasIsNotHeldByAnAnswerThatFails(t *testing.T) {
	b := newBench(t)
	b.signIn()
	b.f.Watched(trakttest.Play{TMDB: 1})
	b.finished("m:had", Item{TMDB: 1})
	b.finished("m:new", Item{TMDB: 2})
	b.f.Garble(true)
	b.round(0)
	if n, err := b.st.TraktWaiting(t.Context(), sam); err != nil || n != 1 {
		t.Fatalf("%d waiting %v", n, err)
	}
}

func TestAnotherAccountGetsNothingOfTheOneBefore(t *testing.T) {
	for _, c := range []struct {
		name, first, next string
		same              bool
	}{
		{"the same one", "first-viewer", "first-viewer", true},
		{"another one", "first-viewer", "second-viewer", false},
		{"one that does not say", "first-viewer", "", false},
		{"after one that did not say", "", "second-viewer", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := newBench(t)
			b.f.SignsIn(c.first)
			b.signIn()
			on := true
			if err := b.s.Set(t.Context(), sam, &on, &on); err != nil {
				t.Fatal(err)
			}
			if _, err := b.st.TickFromTrakt(t.Context(), sam, []store.TraktTick{{Key: "m:seen", Item: "m:9", At: b.now}}); err != nil {
				t.Fatal(err)
			}
			if err := b.st.MarkSeen(t.Context(), sam, "m:seen", false, store.Snap{}); err != nil {
				t.Fatal(err)
			}
			b.finished("m:one", Item{TMDB: 1})
			old := b.account()
			b.f.SignsIn(c.next)
			b.signIn()
			a := b.account()
			if a.Access == old.Access || a.Name != c.next {
				t.Fatalf("the new sign-in is not there: %+v", a)
			}
			waiting, err := b.st.TraktWaiting(t.Context(), sam)
			if err != nil {
				t.Fatal(err)
			}
			// What was brought in once is brought in again only when its record is gone.
			again, err := b.st.TickFromTrakt(t.Context(), sam, []store.TraktTick{{Key: "m:other", Item: "m:9", At: b.now}})
			if err != nil {
				t.Fatal(err)
			}
			revoked := b.f.State().Revoked
			if c.same {
				if waiting != 1 || again != 0 || !a.Playing || !a.Watchlist || revoked != 0 {
					t.Fatalf("the same account lost something: waiting %d, again %d, %+v, revoked %d", waiting, again, a, revoked)
				}
				return
			}
			if waiting != 0 || again != 1 || a.Playing || a.Watchlist || revoked != 1 {
				t.Fatalf("kept from the account before: waiting %d, brought in again %d, playing %v, watchlist %v, revoked %d", waiting, again, a.Playing, a.Watchlist, revoked)
			}
		})
	}
}

func TestAWatchlistTurnedOnDuringAPullIsReadAtOnce(t *testing.T) {
	b := newBench(t)
	b.lib.index.Films[7] = Title{Key: "m:wanted", Snap: func() store.Snap { return store.Snap{} }}
	b.f.Want(7, false)
	b.signIn()
	turned := false
	b.asked = func(r *http.Request) {
		if r.URL.Path == "/sync/watched/movies" && !turned {
			turned = true
			on := true
			if err := b.s.Set(context.WithoutCancel(r.Context()), sam, nil, &on); err != nil {
				t.Error(err)
			}
		}
	}
	b.round(0)
	if !turned {
		t.Fatal("no pull")
	}
	b.round(time.Minute)
	list, err := b.st.Watchlist(t.Context(), sam)
	if err != nil || len(list) != 1 {
		t.Fatalf("the watchlist waits for something to change at Trakt: %v %v", list, err)
	}
}

// What Trakt does not know is told once a day for seven days and then given up, with one line that has
// its numbers and nothing about a person. It holds nothing else up, not even a whole batch of it.
func TestWhatTraktDoesNotKnowIsTriedDailyForAWeek(t *testing.T) {
	b := newBench(t)
	b.signIn()
	for n := range batch {
		b.finished("m:lost-"+strconv.Itoa(n), Item{TMDB: 1000 + n})
		b.f.Lack(trakttest.Play{TMDB: 1000 + n})
	}
	b.finished("s:lost/3/4", Item{Episode: true, TMDB: 50, Season: 3, Number: 4})
	b.f.Lack(trakttest.Play{TMDB: 50, Episode: true, Season: 3, Number: 4})
	b.finished("m:known", Item{TMDB: 1})
	sends := 0
	b.asked = func(r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/sync/history" {
			sends++
		}
	}
	b.round(0)
	state := func() State {
		t.Helper()
		st, err := b.s.State(t.Context(), sam)
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	if st := state(); b.told(1) != 1 || st.Waiting != 0 || st.Unknown != batch+1 || st.Problem != "" {
		t.Fatalf("told %d, %+v", b.told(1), st)
	}
	first := sends
	b.round(23 * time.Hour)
	if sends != first {
		t.Fatal("told again within the day")
	}
	b.round(2 * time.Hour)
	if sends != first+2 {
		t.Fatalf("not told again the next day: %d after %d", sends, first)
	}
	for range retries - 2 {
		b.round(25 * time.Hour)
	}
	if st := state(); st.Unknown != batch+1 || strings.Contains(b.log.String(), "given up") {
		t.Fatalf("given up before the week is over: %+v", st)
	}
	b.round(25 * time.Hour)
	if st := state(); st.Unknown != 0 || st.Waiting != 0 {
		t.Fatalf("still there after a week: %+v", st)
	}
	var lines []string
	for line := range strings.Lines(b.log.String()) {
		if strings.Contains(line, "tmdb=50 ") {
			lines = append(lines, line)
		}
	}
	if len(lines) != 1 || !strings.HasSuffix(strings.TrimSpace(lines[0]), `msg="trakt: given up on what Trakt does not know" tmdb=50 season=3 episode=4`) {
		t.Fatalf("%q", lines)
	}
	sends = 0
	b.round(48 * time.Hour)
	if sends != 0 {
		t.Fatal("told after it was given up")
	}
}
