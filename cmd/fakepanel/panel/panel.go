// Package panel is a synthetic Xtream Codes server: the catalog, guide, media
// and artwork of a provider with one connection, plus controls to make it
// misbehave. Other packages' tests can run it in process with New and Handler.
//
// Controls (POST unless noted; all answer JSON):
//
//	GET  /_panel/state    connections, counters (opens, overlaps, violations, refusals), log
//	GET  /_panel/         the same as a page
//	GET  /_panel/play     ?src=/movie/...  a bare player on the panel's origin
//	POST /_panel/reset    clear counters, log, holds, faults, renames and lost episodes
//	POST /_panel/hold     ?source=live:ID&name=&seconds=&queue=1  an outside app takes the line;
//	                      still=SECONDS: it was sent all it wanted that long ago; over=1: only the stats still list it
//	POST /_panel/release  ?id=  end a hold (no id: all holds); ?all=1 cuts every connection
//	POST /_panel/fail     ?source=live:ID|movie:ID|episode:ID|api|guide|*&mode=refuse|stall|drop|slow|404|denied|error|freeze|radio|twin|off
//	                      with times=, after= (drop, freeze), bytes= (file drop), rate= (slow)
//	POST /_panel/rename   ?source=live:ID&name=  (no name: a new game in an event slot; reset=1)
//	POST /_panel/lose     ?series=ID&season=&episode=  take an episode out of every copy of a show (0 and 0: all are back)
//	POST /_panel/renumber ?source=movie:ID|series:ID  every copy of it is listed under a new number, the old ones are gone
//	POST /_panel/program  ?source=live:ID&title=&start=UNIX&stop=UNIX  the guide says that this is on then, whatever it
//	                      said before; with sub=, desc=, host=, episode=, aired=YYYYMMDD, new=1, repeat=1
//	POST /_panel/config   ?firstByteMs=&movieFirstByteMs=&burstMs=&trickleMs=&movieRate=&cap=&busyWaitMs=&graceMs=&releaseMs=
//
// It is a development tool. Its control endpoints take no credential, so it
// must never listen on an untrusted network.
package panel

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Exploitacious/tallylamp/cmd/fakepanel/catalog"
	"github.com/Exploitacious/tallylamp/cmd/fakepanel/media"
)

// Timing is how fast the panel answers.
type Timing struct {
	FirstByte      time.Duration // live and catch-up
	MovieFirstByte time.Duration
	Burst          time.Duration // media sent at once when a live stream opens
	Trickle        time.Duration // for so long after that it comes slower than it plays (media.Trickle)
	MovieRate      int64         // bytes per second for films; 0 = unlimited
	Cap            int64         // bytes per second for every stream; 0 = unlimited
	BusyWait       time.Duration // how long a request waits for the line before 503
	Grace          time.Duration // how long an overlap may last before it is a violation
	// Release is how long a connection goes on counting after its client has hung up.
	// Dispatcharr notices when its next write fails, and refuses everybody until then: a film
	// at once, a channel after BusyWait.
	Release time.Duration
}

// Defaults imitate a real provider behind Dispatcharr.
func Defaults() Timing {
	return Timing{
		FirstByte: 2300 * time.Millisecond, MovieFirstByte: 700 * time.Millisecond,
		Burst: 15 * time.Second, MovieRate: 4_000_000,
		BusyWait: 3 * time.Second, Grace: 500 * time.Millisecond, Release: time.Second,
	}
}

// FastTiming is for tests.
func FastTiming() Timing {
	return Timing{
		FirstByte: 50 * time.Millisecond, MovieFirstByte: 20 * time.Millisecond,
		Burst: 6 * time.Second, MovieRate: 50_000_000,
		BusyWait: time.Second, Grace: 500 * time.Millisecond,
	}
}

// Config is how to run a panel.
type Config struct {
	Catalog catalog.Options
	Dir     string // cache of generated media and art
	FFmpeg  string // "" = ffmpeg on the PATH
	Fast    bool   // short, small film files
	Timing  Timing // zero value = Defaults, or FastTiming with Fast

	User, Password string // the account under test; "demo"/"demo"
	OutsideUser    string // another app on the same line; "tv"/"tv"
	OutsidePass    string

	// AdminKey turns on the Dispatcharr-shaped admin endpoints.
	AdminKey string
	// ShareLive lets a live request ride another account's stream of the same
	// channel, as Dispatcharr does.
	ShareLive bool
	// LimitOutside gives the outside account a limit of one stream, the way
	// Dispatcharr's user limits work: whatever it opens ends what it had, whoever
	// opened that.
	LimitOutside bool

	// What the account says of the subscription: the days that are left of it (0: three months), and the
	// connections it allows (0: as many as the line has, which is what holds whatever is said here).
	ExpiresIn   int
	Connections int

	Log *slog.Logger
}

// Panel is a running synthetic provider.
type Panel struct {
	joins   joins // as Dispatcharr does with the copies of a film it is asked about
	numbers numbers
	cfg     Config
	cat     *catalog.Catalog
	gen     *media.Generator
	reels   []media.Reel
	line    *line
	log     *slog.Logger
	book    logbook

	mu      sync.Mutex
	timing  Timing
	faults  map[string]*Fault
	renames map[int]string                         // channel id to row name
	changes map[*catalog.Brand][]catalog.Programme // of the guide, by /_panel/program
	lost    map[string]bool                        // episodes taken out of the lists, see lostKey
	renamed int
	serial  int

	huge    sync.Once // the one large picture of an awkward provider
	hugePNG []byte
}

// New builds the catalog and prepares the media cache.
func New(cfg Config) (*Panel, error) {
	if cfg.User == "" {
		cfg.User, cfg.Password = "demo", "demo"
	}
	if cfg.OutsideUser == "" {
		cfg.OutsideUser, cfg.OutsidePass = "tv", "tv"
	}
	if cfg.Timing == (Timing{}) {
		cfg.Timing = Defaults()
		if cfg.Fast {
			cfg.Timing = FastTiming()
		}
	}
	if cfg.Dir == "" {
		base, err := os.UserCacheDir()
		if err != nil {
			return nil, fmt.Errorf("find a cache directory: %w", err)
		}
		cfg.Dir = filepath.Join(base, "tallylamp", "fakepanel")
	}
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	cat, err := catalog.Build(cfg.Catalog)
	if err != nil {
		return nil, fmt.Errorf("build catalog: %w", err)
	}
	gen, err := media.New(cfg.FFmpeg, cfg.Dir, cfg.Fast)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(cfg.Dir, "art"), 0o755); err != nil {
		return nil, fmt.Errorf("create art cache: %w", err)
	}
	p := &Panel{
		cfg: cfg, cat: cat, gen: gen, reels: media.Reels(cfg.Fast),
		line: newLine(1, cfg.User), log: cfg.Log, timing: cfg.Timing,
		faults: map[string]*Fault{}, renames: map[int]string{}, changes: map[*catalog.Brand][]catalog.Programme{}, lost: map[string]bool{},
	}
	if cfg.LimitOutside {
		p.line.limited = cfg.OutsideUser
	}
	return p, nil
}

// Catalog is the generated world the panel serves.
func (p *Panel) Catalog() *catalog.Catalog { return p.cat }

// MakeMedia makes every film file that is not in the cache yet, which takes minutes the
// first time. Without it each is made when somebody first plays it.
func (p *Panel) MakeMedia(ctx context.Context) error {
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	var all sync.WaitGroup
	for _, r := range p.reels {
		all.Go(func() {
			if _, err := p.gen.Path(ctx, r); err != nil {
				stop(fmt.Errorf("make film file %d: %w", r.ID, err))
			}
		})
	}
	all.Wait()
	return context.Cause(ctx)
}

// Counters are the line's counts since start or the last reset.
func (p *Panel) Counters() Counters {
	_, c, _ := p.line.snapshot()
	return c
}

// Active lists the open connections.
func (p *Panel) Active() []Conn {
	a, _, _ := p.line.snapshot()
	return a
}

// Events is the line's log.
func (p *Panel) Events() []Event {
	_, _, l := p.line.snapshot()
	return l
}

// Handler serves the whole panel.
func (p *Panel) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/player_api.php", p.playerAPI)
	mux.HandleFunc("GET /xmltv.php", p.xmltv)
	mux.HandleFunc("GET /another/guide.xml", p.another) // by somebody else than the provider, without an account
	mux.HandleFunc("GET /get.php", p.playlist)
	mux.HandleFunc("GET /live/{user}/{pass}/{file}", p.live)
	mux.HandleFunc("GET /movie/{user}/{pass}/{file}", p.movie)
	mux.HandleFunc("GET /series/{user}/{pass}/{file}", p.episode)
	mux.HandleFunc("GET /timeshift/{user}/{pass}/{minutes}/{start}/{file}", p.timeshift)
	mux.HandleFunc("GET /streaming/timeshift.php", p.timeshiftQuery)

	mux.HandleFunc("GET /api/channels/logos/{id}/cache/", p.logoImage)
	mux.HandleFunc("GET /api/vod/vodlogos/{id}/cache/", p.vodLogoImage)
	mux.HandleFunc("GET /api/vod/movies/{id}/image/", p.movieImage)
	mux.HandleFunc("GET /api/vod/series/{id}/image/", p.seriesImage)
	mux.HandleFunc("GET /api/vod/episodes/{id}/image/", p.episodeImage)

	p.adminRoutes(mux)
	p.controlRoutes(mux)
	serviceRoutes(mux)
	return mux
}

// account checks a username and password.
func (p *Panel) account(user, pass string) (string, bool) {
	for _, a := range [][2]string{{p.cfg.User, p.cfg.Password}, {p.cfg.OutsideUser, p.cfg.OutsidePass}, {providerUser, providerUser}} {
		u := subtle.ConstantTimeCompare([]byte(user), []byte(a[0]))
		s := subtle.ConstantTimeCompare([]byte(pass), []byte(a[1]))
		if u&s == 1 {
			return a[0], true
		}
	}
	return "", false
}

func (p *Panel) times() Timing {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.timing
}

// name is a channel's row name now, with any rename.
func (p *Panel) name(ch *catalog.Channel) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if n, ok := p.renames[ch.ID]; ok {
		return n
	}
	return ch.Name
}

// programmes is a channel's guide with what the controls have changed in it.
func (p *Panel) programmes(ch *catalog.Channel, from, to time.Time, fn func(catalog.Programme)) {
	p.mu.Lock()
	over := slices.Clone(p.changes[ch.Brand])
	p.mu.Unlock()
	if len(over) == 0 {
		p.cat.Programmes(ch, p.name(ch), from, to, fn)
		return
	}
	var all []catalog.Programme
	p.cat.Programmes(ch, p.name(ch), from, to, func(e catalog.Programme) { all = append(all, e) })
	for _, e := range catalog.Lay(all, over) {
		if e.Stop.After(from) && e.Start.Before(to) {
			fn(e)
		}
	}
}

func (p *Panel) nextID(prefix string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.serial++
	return fmt.Sprintf("%s_%d_%d", prefix, time.Now().UnixMilli(), p.serial)
}

// base is the address the caller used to reach us, for links in answers.
func base(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

var errCut = errors.New("the connection was cut")
