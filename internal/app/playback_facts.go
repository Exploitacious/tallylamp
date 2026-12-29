package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/Exploitacious/tallylamp/internal/engine/dispatcharr"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/upstream"
)

// lister reads the engine's lists, and asks about films where that does no harm: at the provider itself
// when the house has its login, else at the engine (internal/engine/dispatcharr, films.go).
type lister struct {
	*upstream.Client
	c    *connection
	rows rows // says which file a row means: what is told here is kept for that row
}

// Files is catalog.Filer. Only Dispatcharr's API, with its key, says which files are under a number.
func (l lister) Files(ctx context.Context, src, show model.SourceID) ([]model.File, error) {
	if l.c.engine == nil {
		return nil, errNoSearch
	}
	return l.c.engine.Files(ctx, src, show)
}

func (l lister) FilmInfo(ctx context.Context, id int) (model.RawFilmInfo, error) {
	var which model.Which
	var err error
	entry := model.SourceID("movie:" + strconv.Itoa(id))
	if l.c.engine != nil {
		which, err = l.rows.AboutFile(ctx, entry) // before the engine is asked, which can join entries
	}
	if l.c.provider == nil {
		info, ferr := l.Client.FilmInfo(ctx, id)
		// The engine answers for the file it would hand out, which need not be the row's.
		if l.c.engine != nil && (err != nil || which.Unsure || which.Other || which.At != entry) {
			info.Facts, info.RuntimeSec = nil, 0
		}
		return info, ferr
	}
	if l.c.engine != nil {
		switch {
		case err != nil:
			return model.RawFilmInfo{}, err
		case which.Stream == 0 || which.Unsure:
			return model.RawFilmInfo{}, errNoFile
		}
		id = which.Stream
	}
	if l.c.login.now() == loginRefused { // a wrong password is not tried once for every copy
		return model.RawFilmInfo{}, errRefused
	}
	info, err := l.c.provider.FilmInfo(ctx, id)
	l.c.login.film(err)
	return info, err
}

// Find is catalog.Finder. Only an engine with a key to its API can be asked by name.
func (l lister) Find(ctx context.Context, kind model.TitleKind, name string) ([]model.ListedRow, error) {
	if l.c.engine == nil {
		return nil, errNoSearch
	}
	return l.c.engine.Find(ctx, kind == model.Show, name)
}

var (
	errNoSearch = fmt.Errorf("app: the engine has no key to be asked with: %w", errors.ErrUnsupported)
	errNoFile   = fmt.Errorf("app: the engine did not say which file a movie is: %w", model.ErrUnavailable)
)

// joins: this engine makes one film of the copies it is asked about, and there is no way around it.
// It is taken to be one until it is known.
func (c *connection) joins() bool { return c.provider == nil && !c.plain.Load() }

// kind finds out whether the engine is Dispatcharr. One with a key to its API is.
func (c *connection) kind(ctx context.Context) {
	if c.engine != nil || c.plain.Load() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	client := itself(c.home)
	defer client.CloseIdleConnections()
	if is, err := dispatcharr.Is(ctx, client, c.src.URL); err == nil && !is {
		c.plain.Store(true)
	}
}

// files says where the details of files come from: api.SourceSettings.Files. With the provider's own
// login that goes by what the provider has said to it, not by its being set.
func (c *connection) files() string {
	switch {
	case c.provider != nil:
		return c.login.now()
	case c.keyless:
		return "key"
	case c.joins():
		return "one"
	}
	return "engine"
}

// ---- the provider's own login ----

// What the provider makes of its own login, in the words of api.SourceSettings.Files.
const (
	loginUnasked = "unasked"
	loginWorks   = "provider"
	loginRefused = "refused"
	loginSilent  = "silent"
)

var errRefused = fmt.Errorf("app: the provider refused its own login: %w", model.ErrDenied)

// How long an answer about the login stands before the provider is asked again. One that locks out
// whoever keeps coming with a wrong password is not asked more often for that.
const (
	loginAgain = time.Hour
	loginSoon  = 2 * time.Minute // it did not answer, or something else went wrong
	loginLimit = 20 * time.Second
)

// login is what the provider makes of its own login. Whether it is refused only the question about the
// login itself decides: a film can be refused for reasons of its own.
type login struct {
	mu    sync.Mutex
	last  string
	doubt bool      // a question about a film was not answered since
	at    time.Time // when it was last asked about itself
}

func (l *login) now() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return cmp.Or(l.last, loginUnasked)
}

// film takes in how a question about a film went. That there is no such film, and that whoever
// asked has left, says nothing.
func (l *login) film(err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err == nil {
		l.last, l.doubt = loginWorks, false
	} else if errors.Is(err, model.ErrDenied) || errors.Is(err, model.ErrUnavailable) {
		l.doubt = true
	}
}

// due says whether to ask about the login itself.
func (l *login) due(now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	wait := loginAgain
	if l.last == loginSilent || l.doubt {
		wait = loginSoon
	}
	return l.at.IsZero() || now.Sub(l.at) >= wait
}

// checkLogin asks the provider about its own login when it is time to. It is a question like all that
// are asked with it: no stream, and nothing on the line.
func (c *connection) checkLogin(ctx context.Context, now time.Time) {
	if c.provider == nil || !c.login.due(now) {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, loginLimit)
	defer cancel()
	_, err := c.provider.Account(ctx)
	l := &c.login
	l.mu.Lock()
	defer l.mu.Unlock()
	l.at, l.doubt = now, false
	switch {
	case err == nil:
		l.last = loginWorks
	case errors.Is(err, model.ErrDenied):
		l.last = loginRefused
	case errors.Is(err, model.ErrUnavailable):
		l.last = loginSilent
	}
}

// askProvider keeps finding out whether the provider takes its own login, and says in the log when
// that changes.
func (r *engineRoom) askProvider(ctx context.Context) {
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	said := loginUnasked
	for {
		if c := r.now.Load(); c != nil && c.provider != nil {
			c.checkLogin(ctx, time.Now())
			if now := c.login.now(); now != said && ctx.Err() == nil {
				said = now
				switch now {
				case loginWorks:
					r.log.Info("the provider takes its own login: it says what is in every copy of a film")
				case loginRefused:
					r.log.Warn("the provider refused its own login, TALLYLAMP_PROVIDER_USERNAME and _PASSWORD: what is in a copy is known once it was played")
				case loginSilent:
					r.log.Warn("the provider doesn't answer questions about what is in its files; it is asked again")
				}
			}
		}
		select {
		case <-tick.C:
		case <-ctx.Done():
			return
		}
	}
}

// Joins is catalog.Config.Joins for the engine that is connected.
func (p *Playback) Joins() bool {
	c := p.room.now.Load()
	return c == nil || c.joins()
}
