package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/config"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// What Settings says about the files goes by what the provider answered last, not by a login being set.
func TestTheProvidersLoginGoesByItsAnswers(t *testing.T) {
	const account, film = `{"user_info":{"auth":1,"status":"Active"},"server_info":{}}`, `{"info":{"video":{"codec_name":"h264","width":1920,"height":1080}},"movie_data":{"stream_id":70}}`
	var questions atomic.Int32
	var mood atomic.Value // "", "refuses", "is down", "refuses films"
	mood.Store("")
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		questions.Add(1)
		about := r.FormValue("action") != ""
		switch m := mood.Load(); {
		case m == "refuses" && about:
			w.WriteHeader(http.StatusUnauthorized)
		case m == "refuses": // panels say so in either way
			_, _ = io.WriteString(w, `{"user_info":{"auth":0}}`)
		case m == "is down":
			w.WriteHeader(http.StatusBadGateway)
		case m == "refuses films" && about:
			w.WriteHeader(http.StatusForbidden)
		case about:
			_, _ = io.WriteString(w, film)
		default:
			_, _ = io.WriteString(w, account)
		}
	}))
	defer provider.Close()
	engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `[{"id":90,"stream_id":"70"}]`)
	}))
	defer engine.Close()
	st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "lamp.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	homes, err := newTyped(t.Context(), st, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	room := &engineRoom{log: slog.New(slog.DiscardHandler), homes: homes, info: config.Provider{URL: provider.URL, Username: "house", Password: "mistyped"}}
	c, err := room.connect(store.Source{URL: engine.URL, Username: "lamp", Password: "lamp", AdminKey: "key"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Now()
	ask := func() error { _, err := lister{c.own, c, oneFile(70)}.FilmInfo(t.Context(), 7); return err }
	is := func(when, want string) {
		t.Helper()
		if got := c.files(); got != want {
			t.Errorf("%s: %q, want %q", when, got, want)
		}
	}
	is("before anybody asked", "unasked")
	mood.Store("refuses")
	c.checkLogin(t.Context(), at)
	is("a mistyped password", "refused")
	before := questions.Load()
	for range 8 {
		if err := ask(); !errors.Is(err, model.ErrDenied) {
			t.Errorf("about a film: %v", err)
		}
	}
	c.checkLogin(t.Context(), at.Add(loginAgain/2))
	if n := questions.Load() - before; n != 0 {
		t.Errorf("a refused login was tried %d times again", n)
	}
	mood.Store("")
	c.checkLogin(t.Context(), at.Add(loginAgain))
	is("it was let in after all", "provider")
	if err := ask(); err != nil {
		t.Error(err)
	}

	mood.Store("is down")
	at = at.Add(loginAgain + loginSoon)
	if ask() == nil {
		t.Error("an answer from a provider that is down")
	}
	is("one question without an answer", "provider")
	c.checkLogin(t.Context(), at)
	is("nor is there one about the login", "silent")
	mood.Store("")
	c.checkLogin(t.Context(), at.Add(time.Second))
	is("a second later", "silent")
	c.checkLogin(t.Context(), at.Add(loginSoon))
	is("two minutes later", "provider")
	mood.Store("is down")
	c.checkLogin(t.Context(), at.Add(2*loginAgain))
	mood.Store("")
	if err := ask(); err != nil {
		t.Error(err)
	}
	is("a film's answer is one too", "provider")

	mood.Store("refuses films")
	_ = ask()
	c.checkLogin(t.Context(), at.Add(3*loginAgain))
	is("the films are refused, the login is not", "provider")
}

// oneFile is rows where every row means the one file of this number.
type oneFile int

func (n oneFile) File(_ context.Context, src model.SourceID) (model.Which, error) {
	return model.Which{At: src, Stream: int(n)}, nil
}

func (n oneFile) AboutFile(ctx context.Context, src model.SourceID) (model.Which, error) {
	return n.File(ctx, src)
}

func (n oneFile) HeldFile(context.Context, model.SourceID, int) int { return int(n) }

func (oneFile) FileAgain(context.Context, model.SourceID, model.Which) (model.Which, bool) {
	return model.Which{}, false
}

// What nobody can say is the row's file is not asked about at the provider, and what the engine says of the
// file it would hand out is not taken for the row's.
func TestWhatNobodyCanNameIsNotTakenForTheRow(t *testing.T) {
	engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"info":{"duration_secs":100,"video":{"codec_name":"h264","width":1920,"height":1080}},"movie_data":{"stream_id":7}}`)
	}))
	defer engine.Close()
	st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "lamp.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	homes, err := newTyped(t.Context(), st, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	room := &engineRoom{log: slog.New(slog.DiscardHandler), homes: homes}
	c, err := room.connect(store.Source{URL: engine.URL, Username: "lamp", Password: "lamp", AdminKey: "key"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	l := lister{c.own, c, nameless(70)}
	if info, err := l.FilmInfo(t.Context(), 7); err != nil || info.Facts != nil || info.RuntimeSec != 0 {
		t.Errorf("of the engine: %+v, %v", info, err)
	}
	c.provider = c.own // any that would answer
	if info, err := l.FilmInfo(t.Context(), 7); !errors.Is(err, errNoFile) {
		t.Errorf("of the provider: %+v, %v", info, err)
	}
}

// nameless is rows where nobody can say which file a row means.
type nameless int

func (n nameless) File(_ context.Context, src model.SourceID) (model.Which, error) {
	return model.Which{At: src, Stream: int(n), Unsure: true}, nil
}

func (n nameless) AboutFile(ctx context.Context, src model.SourceID) (model.Which, error) {
	return n.File(ctx, src)
}

func (nameless) HeldFile(context.Context, model.SourceID, int) int { return model.UnsureFile }

func (nameless) FileAgain(context.Context, model.SourceID, model.Which) (model.Which, bool) {
	return model.Which{}, false
}

// The same in the whole house, as an adult reads it.
func TestSettingsSayThatTheProviderRefused(t *testing.T) {
	t.Parallel()
	h := newHouse(t, func(s *setting) { s.provider = config.Provider{Username: "provider", Password: "mistyped"} })
	sam := h.signIn("Desk", h.sam)
	var set api.House
	h.until(20*time.Second, "the provider's answer", func() bool {
		sam.do(http.MethodGet, "/api/house", nil, &set, http.StatusOK)
		return set.Source.Files != "unasked"
	})
	if set.Source.Files != "refused" || !strings.Contains(h.log.String(), "the provider refused its own login") {
		t.Errorf("settings say %q", set.Source.Files)
	}
	if strings.Contains(h.log.String(), "mistyped") {
		t.Error("the password is in the log")
	}
}
