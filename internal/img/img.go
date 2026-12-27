// Package img serves artwork by id. The catalog registers where each picture
// lives; a browser only ever sees the id, so it cannot ask us to fetch
// anything. A picture is fetched once, resized to the widths the app shows and
// kept on disk under a byte budget.
//
// Encoding is JPEG for photographs and PNG for logos and anything with
// transparency, both from the standard library. WebP would save about a quarter
// on posters that are already small on a home network, and there is no lossy
// encoder for it without cgo or an embedded wasm runtime.
package img

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/Exploitacious/tallylamp/internal/netguard"
)

// Kind says how a picture is treated.
type Kind byte

// Kinds of artwork.
const (
	Logo     Kind = 'l' // trimmed of empty borders; lightness and transparency reported
	Poster   Kind = 'p' // tone color reported
	Backdrop Kind = 'b'
	Still    Kind = 's'
)

// Widths are the sizes a browser may ask for. A source narrower than the asked
// width is not enlarged.
var Widths = []int{96, 160, 240, 360, 500, 780, 1280}

// Meta is what is known about a picture once it has been fetched.
type Meta struct {
	Width  int     `json:"w"` // of the source, after trimming
	Height int     `json:"h"`
	Light  float32 `json:"light"`           // 0 black to 1 white, over the visible pixels
	Clear  bool    `json:"clear,omitempty"` // partly transparent: the plate shows through
	Rev    int     `json:"v,omitempty"`     // 1: Dark and Pale were measured too
	Dark   float32 `json:"dark,omitempty"`  // how much of what can be seen is nearly black, and
	Pale   float32 `json:"pale,omitempty"`  // nearly white: either is lost on glass like itself
	Tone   string  `json:"tone"`            // "#33413d"; for an opaque logo, its own background
}

// Config is where to keep pictures and whom to trust.
type Config struct {
	Dir    string
	Budget int64 // bytes on disk, 1 GiB
	// Engine is the engine's address. Artwork there is fetched although it is
	// on a private network; relative references resolve against it.
	Engine    string
	Home      *netguard.Home // the same address; nil: it is asked for itself whether it is private
	UserAgent string
	Timeout   time.Duration // one fetch, 15 s
	Jobs      int           // pictures resized at once, half the cores (2 to 8)
	Fetches   int           // downloads at once, 12
	Log       *slog.Logger
	// Find is asked about an id nobody registered; nil or false: it is unknown.
	Find func(id string) (kind Kind, ref string, ok bool)
	// Own is asked for a picture that somebody gave a channel (Take); nil: there are none.
	Own func(id string) (body []byte, ok bool)
}

type key [12]byte

type entry struct {
	ref  string
	kind Kind
}

// Service is safe for concurrent use.
type Service struct {
	cfg    Config
	engine *url.URL // nil when none
	client *http.Client
	cache  *cache
	log    *slog.Logger

	ctx    context.Context // ends when Close is called
	cancel context.CancelFunc
	work   sync.WaitGroup
	// Downloads wait on other people's servers and resizing on our cores, so
	// each has its own queue.
	fetches chan struct{}
	renders chan struct{}

	mu       sync.RWMutex
	refs     map[key]entry
	meta     map[string]Meta
	metaFile *os.File
	missing  map[string]time.Time // id to when it may be tried again

	variants flight[picture]
	sources  flight[source]
}

// Open prepares the cache directory and reads what is already known.
func Open(cfg Config) (*Service, error) {
	if cfg.Dir == "" {
		return nil, errors.New("img: no cache directory")
	}
	if cfg.Budget <= 0 {
		cfg.Budget = 1 << 30
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 15 * time.Second
	}
	if cfg.Jobs <= 0 {
		cfg.Jobs = max(2, min(8, runtime.GOMAXPROCS(0)/2))
	}
	if cfg.Fetches <= 0 {
		cfg.Fetches = 12
	}
	if cfg.UserAgent == "" {
		cfg.UserAgent = "Tallylamp"
	}
	s := &Service{
		cfg:     cfg,
		log:     cfg.Log,
		renders: make(chan struct{}, cfg.Jobs),
		fetches: make(chan struct{}, cfg.Fetches),
		refs:    map[key]entry{},
		meta:    map[string]Meta{},
		missing: map[string]time.Time{},
	}
	if s.log == nil {
		s.log = slog.New(slog.DiscardHandler)
	}
	if cfg.Engine != "" {
		u, err := url.Parse(cfg.Engine)
		// The parse error quotes its input, so it is replaced, not wrapped.
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return nil, errors.New("img: the engine address must be an http or https URL")
		}
		s.engine = u
	}
	var err error
	if s.cache, err = openCache(cfg.Dir, cfg.Budget, s.log); err != nil {
		return nil, fmt.Errorf("img: opening the cache: %w", err)
	}
	if err := s.loadMeta(filepath.Join(cfg.Dir, "meta.log")); err != nil {
		return nil, fmt.Errorf("img: reading what is known about the cache: %w", err)
	}
	if s.engine != nil && cfg.Home == nil {
		cfg.Home = netguard.Typed(s.engine, nil)
	}
	s.client = netguard.New(cfg.Home)
	s.ctx, s.cancel = context.WithCancel(context.Background())
	return s, nil
}

// Close stops fetches in progress and waits for them.
func (s *Service) Close() error {
	s.mu.Lock()
	s.cancel()
	s.mu.Unlock()
	s.work.Wait()
	s.client.CloseIdleConnections()
	return s.metaFile.Close()
}

// Register returns the id a picture is served under, the same for the same
// reference and kind across restarts, or "" when the reference cannot be used.
func (s *Service) Register(kind Kind, ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" || len(ref) > 4096 {
		return ""
	}
	u, err := url.Parse(ref)
	if err != nil {
		return ""
	}
	if !u.IsAbs() && u.Host == "" && s.engine != nil && strings.HasPrefix(ref, "/") {
		u = s.engine.ResolveReference(u)
		ref = u.String()
	}
	// A reference carrying a password is not sent anywhere.
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return ""
	}
	sum := sha256.Sum256([]byte(string(rune(kind)) + "\x00" + ref))
	k := key(sum[:12])
	s.mu.Lock()
	s.refs[k] = entry{ref: ref, kind: kind}
	s.mu.Unlock()
	return hex.EncodeToString(k[:])
}

// Meta returns what is known about these ids. A picture nobody has asked for
// yet is absent.
func (s *Service) Meta(ids []string) map[string]Meta {
	out := make(map[string]Meta, len(ids))
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, id := range ids {
		if m, ok := s.meta[id]; ok {
			out[id] = m
		}
	}
	return out
}

// About is Meta for one picture.
func (s *Service) About(id string) (Meta, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	m, ok := s.meta[id]
	return m, ok
}

func (s *Service) lookup(id string) (entry, bool) {
	var k key
	if len(id) != 2*len(k) {
		return entry{}, false
	}
	if _, err := hex.Decode(k[:], []byte(id)); err != nil {
		return entry{}, false
	}
	s.mu.RLock()
	e, ok := s.refs[k]
	s.mu.RUnlock()
	if !ok && s.cfg.Find != nil {
		// What comes back must make this very id, so nothing can be passed off as it.
		if kind, ref, found := s.cfg.Find(id); found && s.Register(kind, ref) == id {
			s.mu.RLock()
			e, ok = s.refs[k]
			s.mu.RUnlock()
		}
	}
	return e, ok
}

// loadMeta reads the append-only record, last line per id winning, and
// rewrites it when most of it is history.
func (s *Service) loadMeta(path string) error {
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	lines, unreadable := 0, false
	for line := range bytes.Lines(data) {
		lines++
		id, raw, ok := bytes.Cut(bytes.TrimSuffix(line, []byte("\n")), []byte(" "))
		var m Meta
		if !ok || !validID(string(id)) || json.Unmarshal(raw, &m) != nil {
			unreadable = true // a write cut off by a crash
			continue
		}
		s.meta[string(id)] = m
	}
	if unreadable || (lines > 1000 && lines > 2*len(s.meta)) {
		var out bytes.Buffer
		for id, m := range s.meta {
			if err := writeLine(&out, id, m); err != nil {
				return err
			}
		}
		if err := writeAtomic(path, out.Bytes()); err != nil {
			return err
		}
	}
	s.metaFile, err = os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	return err
}

func writeLine(b *bytes.Buffer, id string, m Meta) error {
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	b.WriteString(id)
	b.WriteByte(' ')
	b.Write(raw)
	b.WriteByte('\n')
	return nil
}

func (s *Service) remember(id string, m Meta) {
	var line bytes.Buffer
	err := writeLine(&line, id, m)
	s.mu.Lock()
	defer s.mu.Unlock()
	if old, ok := s.meta[id]; ok && old == m {
		return
	}
	s.meta[id] = m
	if err == nil {
		_, err = s.metaFile.Write(line.Bytes())
	}
	if err != nil {
		s.log.Warn("img: what was learned about a picture was not saved", "id", id, "error", err)
	}
}

func validID(id string) bool {
	if len(id) != 24 {
		return false
	}
	for i := range len(id) {
		if c := id[i]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
