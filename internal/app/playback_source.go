package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/config"
	"github.com/Exploitacious/tallylamp/internal/engine/dispatcharr"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/netguard"
	"github.com/Exploitacious/tallylamp/internal/store"
	"github.com/Exploitacious/tallylamp/internal/upstream"
)

const (
	tvAgain = time.Hour        // how often the settings the TV rule rests on are looked at
	tvSoon  = 30 * time.Second // and after the engine did not answer
	tvLimit = 10 * time.Second
)

// engineRoom is the connection to the engine. Everything that opens media goes
// through it, so changing it changes where the next thing comes from.
type engineRoom struct {
	log   *slog.Logger
	dial  upstream.Config
	info  config.Provider
	rows  rows
	homes *typed
	now   atomic.Pointer[connection]
}

// rows knows where the engine has the files of films and episodes (catalog/files.go).
type rows interface {
	File(ctx context.Context, src model.SourceID) (model.Which, error)
	AboutFile(ctx context.Context, src model.SourceID) (model.Which, error)
	HeldFile(ctx context.Context, src model.SourceID, here int) int
	FileAgain(ctx context.Context, src model.SourceID, tried model.Which) (model.Which, bool)
}

// findLimit is how long somebody who wants to see a film waits for its new number.
const findLimit = 8 * time.Second

var _ model.HouseOpener = (*engineRoom)(nil)

// connection is one set of settings, connected.
type connection struct {
	src     store.Source
	home    *netguard.Home // the engine's address
	own     *upstream.Client
	tv      *upstream.Client    // the same server with the TV app's login; nil without one
	engine  *dispatcharr.Engine // nil without a key
	changed chan struct{}       // closed when another one has taken its place

	provider *upstream.Client // asked about files, never for a stream; nil without its login
	keyless  bool             // its login is set, and of no use without the engine's key
	plain    atomic.Bool      // not Dispatcharr
	login    login            // what the provider makes of its own login

	payer   *upstream.Client // the provider's own login, whatever the engine: asked when the subscription ends
	ends    atomic.Int64     // when the subscription ends, unix; 0 while nobody said
	allowed atomic.Int32     // connections the subscription allows, from the same answer
	endsDue time.Time        // when to ask again; only askEnds touches it

	tvWorks   atomic.Bool
	tvProblem atomic.Pointer[string]
}

func (r *engineRoom) connect(src store.Source, name func(model.SourceID) (string, string), film func(dispatcharr.Listed) (string, string)) (*connection, error) {
	home := r.homes.at(src.URL)
	client := func(user, pass string) (*upstream.Client, error) {
		cfg := r.dial
		cfg.URL, cfg.Home, cfg.Username, cfg.Password, cfg.UserAgent = src.URL, home, user, pass, upstream.DefaultUserAgent
		return upstream.New(cfg)
	}
	c := &connection{src: src, home: home, changed: make(chan struct{})}
	var err error
	if c.own, err = client(src.Username, src.Password); err != nil {
		return nil, err
	}
	if src.AdminKey != "" {
		url := src.AdminURL
		if url == "" {
			url = src.URL
		}
		if c.engine, err = dispatcharr.New(dispatcharr.Config{
			URL: url, APIKey: src.AdminKey, UserAgent: upstream.DefaultUserAgent, TV: src.TVUsername, Resolve: name, Film: film,
			Active: func(ctx context.Context) (int, error) {
				a, err := c.own.Account(ctx)
				return a.Active, err
			},
		}); err != nil {
			return nil, err
		}
	}
	// The provider's own login is an extra, for what is in the files and for when the
	// subscription ends. One that is set only in part is said so and left unused: it never
	// keeps the TV off.
	at := r.info
	switch missing := unset(at); len(missing) {
	case 0:
		cfg := r.dial
		cfg.URL, cfg.Home, cfg.Username, cfg.Password, cfg.UserAgent = at.URL, r.homes.at(at.URL), at.Username, at.Password, upstream.DefaultUserAgent
		if c.payer, err = upstream.New(cfg); err != nil {
			r.log.Warn("the provider's own login is not used", "err", err)
		}
	case 3: // not set up at all
	default:
		r.log.Warn("the provider's own login is set only in part, and is not used", "missing", strings.Join(missing, ", "))
	}
	// Behind Dispatcharr the provider's numbers are known only with its key.
	c.keyless = c.payer != nil && c.engine == nil
	if c.engine != nil {
		c.provider = c.payer
	}
	if src.TVUsername != "" && src.TVPassword != "" {
		if c.tv, err = client(src.TVUsername, src.TVPassword); err != nil {
			return nil, err
		}
		c.say("Not checked yet.")
	} else {
		c.say(noTV(src))
	}
	if last := r.now.Swap(c); last != nil {
		close(last.changed)
	}
	return c, nil
}

// unset names what of the provider's own login is not set.
func unset(p config.Provider) (names []string) {
	for _, v := range []struct{ name, value string }{
		{"TALLYLAMP_PROVIDER_URL", p.URL}, {"TALLYLAMP_PROVIDER_USERNAME", p.Username}, {"TALLYLAMP_PROVIDER_PASSWORD", p.Password},
	} {
		if v.value == "" {
			names = append(names, v.name)
		}
	}
	return names
}

func (c *connection) say(problem string) { c.tvProblem.Store(&problem) }

// noTV is what is missing of the TV app's login.
func noTV(src store.Source) string {
	switch {
	case src.TVUsername == "" && src.TVPassword == "":
		return "The TV app's own user name and password are not set."
	case src.TVPassword == "":
		return "The password that goes with the TV app's user name is not set."
	}
	return "The user name that goes with the TV app's password is not set."
}

// watcher is the engine as the line wants it: nil, not a nil pointer, when it cannot
// tell us anything.
func (c *connection) watcher() model.Engine {
	if c.engine == nil {
		return nil
	}
	return c.engine
}

// checkTV finds out whether the TV rule holds (docs/DISPATCHARR.md). What was known
// stands while the engine does not answer.
func (c *connection) checkTV(ctx context.Context) error {
	if c.tv == nil {
		return nil
	}
	problem, err := c.tvIs(ctx)
	if err != nil {
		if !c.tvWorks.Load() {
			c.say("The engine didn't say whether this works. It is asked again.")
		}
		return err
	}
	c.say(problem)
	c.tvWorks.Store(problem == "")
	return nil
}

func (c *connection) tvIs(ctx context.Context) (problem string, err error) {
	if c.engine == nil {
		return "This needs the engine's admin key too: without it Tallylamp can't see when the TV is on.", nil
	}
	if c.src.TVUsername == c.src.Username {
		return "The TV needs a user of its own, not the one Tallylamp signs in with.", nil
	}
	ctx, cancel := context.WithTimeout(ctx, tvLimit)
	defer cancel()
	if problem, err = c.engine.TVReady(ctx, c.src.TVUsername); err != nil || problem != "" {
		return problem, err
	}
	if _, err := c.tv.Account(ctx); errors.Is(err, model.ErrDenied) {
		return "The engine refused the TV's user name or password.", nil
	} else if err != nil {
		return "", err
	}
	return "", nil
}

// run keeps looking at the settings the TV rule rests on, and says in the log whether it is on.
func (r *engineRoom) run(ctx context.Context) {
	said := "nothing yet"
	for ctx.Err() == nil {
		wait := tvSoon
		var changed <-chan struct{}
		if c := r.now.Load(); c != nil {
			changed = c.changed
			c.kind(ctx)
			if err := c.checkTV(ctx); err == nil {
				wait = tvAgain
			}
			switch now := *c.tvProblem.Load(); {
			case now == said:
			case c.tvWorks.Load():
				r.log.Info("the TV rule is on: the TV gets the line when it asks")
				said = now
			default:
				r.log.Warn("the TV rule is off: a TV app waits while somebody here has the line", "missing", now)
				said = now
			}
		}
		t := time.NewTimer(wait)
		select {
		case <-t.C:
		case <-changed:
		case <-ctx.Done():
		}
		t.Stop()
	}
}

// AsTV implements model.HouseOpener.
func (r *engineRoom) AsTV() model.Opener {
	c := r.now.Load()
	if c == nil || c.tv == nil || !c.tvWorks.Load() {
		return nil
	}
	return tvDoor{c.tv, r}
}

// tvDoor opens in the TV app's name.
type tvDoor struct {
	*upstream.Client
	r *engineRoom
}

func (d tvDoor) OpenFilm(ctx context.Context, id model.SourceID, ext string, from int64) (*model.Range, error) {
	return d.r.openFilm(ctx, d.Client, id, ext, from)
}

// openFilm opens the very file a row means: under the number the engine has it, which can be another than
// the lists', and named where that number holds several. One that is gone is looked for, once: the lists
// here can be hours behind the engine, and whoever wants to see it is to get this very copy, not another one.
func (r *engineRoom) openFilm(ctx context.Context, door *upstream.Client, id model.SourceID, ext string, from int64) (*model.Range, error) {
	which, err := r.rows.File(ctx, id)
	var rg *model.Range
	if err == nil {
		rg, err = openWhich(ctx, door, which, ext, from)
	}
	if !errors.Is(err, model.ErrGone) {
		return rg, err
	}
	look, cancel := context.WithTimeout(ctx, findLimit)
	now, ok := r.rows.FileAgain(look, id, which)
	cancel()
	if !ok {
		return nil, err
	}
	return openWhich(ctx, door, now, ext, from)
}

// openWhich opens a file so, and says which one came, for what the house keeps of it.
func openWhich(ctx context.Context, door *upstream.Client, which model.Which, ext string, from int64) (*model.Range, error) {
	rg, err := door.OpenFile(ctx, which.At, ext, from, which.Stream)
	if rg != nil {
		rg.File = which.Of()
	}
	return rg, err
}

// errNoSource: nobody has said yet where television comes from.
var errNoSource = errors.Join(errors.New("app: no source is set up"), model.ErrUnavailable)

func (r *engineRoom) OpenLive(ctx context.Context, id model.SourceID) (io.ReadCloser, error) {
	c := r.now.Load()
	if c == nil {
		return nil, errNoSource
	}
	return c.own.OpenLive(ctx, id)
}

func (r *engineRoom) OpenCatchup(ctx context.Context, id model.SourceID, start time.Time, dur time.Duration) (io.ReadCloser, error) {
	c := r.now.Load()
	if c == nil {
		return nil, errNoSource
	}
	return c.own.OpenCatchup(ctx, id, start, dur)
}

func (r *engineRoom) OpenFilm(ctx context.Context, id model.SourceID, ext string, from int64) (*model.Range, error) {
	c := r.now.Load()
	if c == nil {
		return nil, errNoSource
	}
	return r.openFilm(ctx, c.own, id, ext, from)
}

// countLimit is how long somebody waits to be told how many films there are. A large
// provider takes longer to list them, and the first reading counts them anyway.
const countLimit = 12 * time.Second

// Test implements api.SourceTester: it signs in, counts what is listed and looks at
// the extras. Errors carry no address. Films and shows stay 0 when counting them
// would take too long.
func (p *Playback) Test(ctx context.Context, src store.Source) (api.Catalog, error) {
	p.room.homes.again(src.URL)
	room := &engineRoom{log: p.log, dial: p.c.Dial, homes: p.room.homes}
	c, err := room.connect(src, nil, nil)
	if err != nil {
		return api.Catalog{}, err
	}
	if _, err := c.own.Account(ctx); err != nil {
		return api.Catalog{}, err
	}
	out := api.Catalog{State: "ready", Updated: time.Now().Unix()}
	var wg sync.WaitGroup
	count := func(n *int, list func(context.Context, *int) error) {
		wg.Go(func() {
			ctx, cancel := context.WithTimeout(ctx, countLimit)
			defer cancel()
			seen := 0
			if err := list(ctx, &seen); err == nil {
				*n = seen // half a count would be a wrong one
			}
		})
	}
	count(&out.Films, func(ctx context.Context, n *int) error {
		return c.own.Films(ctx, "", func(model.RawFilm) error { *n++; return nil })
	})
	count(&out.Shows, func(ctx context.Context, n *int) error {
		return c.own.Series(ctx, "", func(model.RawSeries) error { *n++; return nil })
	})
	err = c.own.LiveStreams(ctx, func(model.RawLive) error { out.Channels++; return nil })
	wg.Wait()
	if err != nil {
		return api.Catalog{}, err
	}
	out.RawRows = out.Channels + out.Films + out.Shows
	if c.engine != nil {
		if _, err := c.engine.InUse(ctx); errors.Is(err, model.ErrDenied) {
			out.Problem = "The engine refused the admin key."
		} else if err != nil {
			out.Problem = "The engine's admin address didn't answer."
		}
	}
	if out.Problem == "" && c.tv != nil {
		if out.Problem, err = c.tvIs(ctx); err != nil {
			out.Problem = "The engine didn't say whether the TV's login works."
		}
	}
	return out, nil
}

// works reports whether a program can be found.
func works(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}
