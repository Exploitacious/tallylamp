package app

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/cmd/fakepanel/panel"
	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/auth"
	"github.com/Exploitacious/tallylamp/internal/config"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
	"github.com/Exploitacious/tallylamp/internal/upstream"
)

// These tests run the real server over real connections: the synthetic provider on
// one side, screens that sign in and fetch media like a browser on the other.

const (
	sourceUser = "demo"
	sourcePass = "demo"
	adminKey   = "canary-admin-key"
)

type lockedLog struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

type house struct {
	t       testing.TB
	panel   *panel.Panel
	where   string // the engine's address, mostly the panel's own
	panelAt string // the panel's, when a real engine is in front of it
	web     *httptest.Server
	app     *App
	cat     shelf
	st      *store.Store
	au      *auth.Service
	p       *Playback
	log     *lockedLog
	dir     string
	sam     store.Profile
	mila    store.Profile
	down    func()

	engine     config.Engine   // from the environment
	itself     config.Provider // the same
	dial       upstream.Config
	keepSource bool            // a restart finds what was saved
	online     config.Services // stand-ins for the online services
	lengths    config.Lengths  // and for the table of film lengths
}

// setting changes how a house is built.
type setting struct {
	panel   panel.Config
	source  store.Source // instead of the panel: a real engine
	dir     string       // from an earlier run
	noTV    bool         // the TV's login is not set
	noAdmin bool
	dial    upstream.Config

	provider config.Provider // its own login; the panel's address unless it has one

	wrap func(http.Handler) http.Handler // stands in front of the panel, to see what is asked of it

	online config.Services

	lengths config.Lengths
}

func newHouse(t testing.TB, change ...func(*setting)) *house {
	t.Helper()
	s := setting{panel: panel.Config{Fast: true, AdminKey: adminKey, ShareLive: true, LimitOutside: true}, dir: t.TempDir(),
		// The films are invented: how long they run is stated, in the place of the table of real ones.
		lengths: config.Lengths{"the tin meridian": {2, 2}, "small hours in vell": {2, 2}}}
	for _, c := range change {
		c(&s)
	}
	h := &house{t: t, log: &lockedLog{}, dir: s.dir}
	src := s.source
	if src.URL == "" {
		var err error
		if h.panel, err = panel.New(s.panel); err != nil {
			t.Fatal(err)
		}
		if err := h.panel.MakeMedia(t.Context()); err != nil {
			t.Fatal(err)
		}
		front := h.panel.Handler()
		if s.wrap != nil {
			front = s.wrap(front)
		}
		provider := httptest.NewServer(front)
		t.Cleanup(provider.Close)
		h.where = provider.URL
		src = store.Source{URL: provider.URL, Username: sourceUser, Password: sourcePass, AdminKey: s.panel.AdminKey, TVUsername: "tv", TVPassword: "tv"}
	}
	if s.noTV {
		src.TVUsername, src.TVPassword = "", ""
	}
	if s.noAdmin {
		src.AdminKey = ""
	}
	h.dial, h.online, h.lengths = s.dial, s.online, s.lengths
	if h.itself = s.provider; h.itself.Username != "" && h.itself.URL == "" {
		h.itself.URL = h.where
	}
	h.start(src, s.dial)
	return h
}

func (h *house) start(src store.Source, dial upstream.Config) {
	t := h.t
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	log := slog.New(slog.NewTextHandler(h.log, &slog.HandlerOptions{Level: slog.LevelDebug}))
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var err error
	h.st, err = store.Open(ctx, filepath.Join(h.dir, "tallylamp.db"))
	check(err)
	h.au = auth.New(h.st, auth.Options{})
	if done, err := h.au.SetUp(ctx); err != nil {
		t.Fatal(err)
	} else if !done {
		first, err := h.au.Setup(ctx, "a-household-password", "Sam", src)
		check(err)
		pin := "2468"
		_, err = h.au.SaveProfile(ctx, first.ID, auth.ProfileEdit{Name: first.Name, Kind: first.Kind, Color: first.Color, PIN: &pin})
		check(err)
		_, err = h.au.SaveProfile(ctx, "", auth.ProfileEdit{Name: "Mila", Kind: store.Kid, Color: "kids"})
		check(err)
	}
	if !h.keepSource {
		check(h.st.SetSource(ctx, src)) // a restart finds the panel somewhere else
	}
	profiles, err := h.st.Profiles(ctx)
	check(err)
	for _, p := range profiles {
		if p.Kind == store.Kid {
			h.mila = p
		} else {
			h.sam = p
		}
	}
	h.app, err = New(ctx, Config{Store: h.st, Auth: h.au, Log: log, DataDir: h.dir, MediaDir: filepath.Join(h.dir, "media"), BasePath: "/", Version: "test", Dial: dial, ArchiveLag: 46 * time.Second, Engine: h.engine, Provider: h.itself, Services: h.online, Lengths: h.lengths})
	check(err)
	h.p, h.cat = h.app.Playback, shelf{h.app.Catalog}
	h.web = httptest.NewServer(h.app)
	var run sync.WaitGroup
	run.Go(func() { h.app.Run(ctx) })
	h.until(30*time.Second, "the catalog", func() bool {
		s := h.app.Catalog.Status()
		return s.State == "ready" && s.Films > 0 && s.Guide > 0
	})
	if src.TVUsername != "" && src.AdminKey != "" {
		h.until(10*time.Second, "the TV rule to be known", func() bool { return h.p.room.AsTV() != nil })
	}
	h.down = sync.OnceFunc(func() {
		cancel()
		run.Wait()
		h.web.CloseClientConnections()
		h.web.Close()
		if err := h.app.Close(); err != nil {
			t.Errorf("closing: %v", err)
		}
		if err := h.st.Close(); err != nil {
			t.Errorf("closing the store: %v", err)
		}
	})
	t.Cleanup(h.down)
}

func (h *house) until(limit time.Duration, what string, ok func() bool) {
	h.t.Helper()
	for end := time.Now().Add(limit); !ok(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			h.t.Fatalf("waited %v for %s", limit, what)
		}
	}
}

// noTwo fails the test when we ever had two connections at the provider.
func (h *house) noTwo() {
	h.t.Helper()
	if c := h.panel.Counters(); c.Violations != 0 {
		h.t.Errorf("%d times a second connection to the provider:\n%s", c.Violations, h.story())
	}
}

func (h *house) story() string {
	var b strings.Builder
	for _, e := range h.panel.Events() {
		fmt.Fprintf(&b, "%s %-9s %-10s %s as %s for %s\n", e.At.Format("05.000"), e.Event, e.Source, e.Holder, e.Account, e.Client)
	}
	return b.String()
}

// ---- a screen ----

type screen struct {
	h      *house
	name   string
	client *http.Client

	mu     sync.Mutex
	events []event
	seq    int
}

type event struct {
	name string
	data json.RawMessage
}

// signIn is a browser that signs in, picks somebody and listens for events.
func (h *house) signIn(name string, who store.Profile) *screen {
	h.t.Helper()
	return h.signInOn(store.TrustPersonal, name, who)
}

func (h *house) signInOn(trust, name string, who store.Profile) *screen {
	h.t.Helper()
	s := &screen{h: h, name: name, client: &http.Client{Timeout: 90 * time.Second}}
	token, _, err := h.au.NewSession(context.Background(), name, "desktop", trust, who.ID)
	if err != nil {
		h.t.Fatal(err)
	}
	s.client.Transport = cookied{token, http.DefaultTransport.(*http.Transport).Clone()}
	s.listen()
	return s
}

type cookied struct {
	token string
	to    *http.Transport
}

func (c cookied) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.AddCookie(&http.Cookie{Name: auth.CookieName, Value: c.token})
	if r.Method != http.MethodGet {
		r.Header.Set("Origin", r.URL.Scheme+"://"+r.URL.Host)
		r.Header.Set("Content-Type", "application/json")
	}
	return c.to.RoundTrip(r)
}

func (s *screen) listen() {
	ctx, cancel := context.WithCancel(context.Background())
	s.h.t.Cleanup(cancel)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, s.h.web.URL+"/api/stream", nil)
	res, err := s.client.Transport.RoundTrip(req)
	if err != nil {
		s.h.t.Fatal(err)
	}
	ready := make(chan struct{})
	first := sync.OnceFunc(func() { close(ready) })
	go func() {
		defer res.Body.Close()
		var name string
		sc := bufio.NewScanner(res.Body)
		sc.Buffer(nil, 1<<20)
		for sc.Scan() {
			if v, ok := strings.CutPrefix(sc.Text(), "event: "); ok {
				name = v
			}
			if v, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
				s.mu.Lock()
				s.events = append(s.events, event{name, json.RawMessage(v)})
				s.mu.Unlock()
				first()
			}
		}
	}()
	<-ready
}

// heard returns the events of one name since the test began.
func heard[T any](s *screen, name string) []T {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []T
	for _, e := range s.events {
		if e.name == name {
			var v T
			if err := json.Unmarshal(e.data, &v); err != nil {
				s.h.t.Errorf("event %s: %v", name, err)
			}
			out = append(out, v)
		}
	}
	return out
}

func (s *screen) call(method, path string, in, out any) (int, []byte, error) {
	var body io.Reader
	if method != http.MethodGet {
		b, err := json.Marshal(in)
		if err != nil {
			return 0, nil, err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, s.h.web.URL+path, body)
	if err != nil {
		return 0, nil, err
	}
	res, err := s.client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		return res.StatusCode, b, err
	}
	s.h.noSecrets(method+" "+path, b)
	if out != nil && res.StatusCode < 300 {
		err = json.Unmarshal(b, out)
	}
	return res.StatusCode, b, err
}

func (s *screen) do(method, path string, in, out any, want int) {
	s.h.t.Helper()
	code, b, err := s.call(method, path, in, out)
	if err != nil || code != want {
		s.h.t.Fatalf("%s: %s %s: %d %s, %v", s.name, method, path, code, b, err)
	}
}

// T3: nothing that leaves the server names the engine or its logins.
func (h *house) noSecrets(where string, b []byte) {
	if strings.HasPrefix(where, "GET /api/house") || strings.HasPrefix(where, "PUT /api/house") {
		return // an adult's settings show the address, without the passwords
	}
	for _, s := range []string{h.where, strings.TrimPrefix(h.where, "http://"), adminKey, sourceUser + "/" + sourcePass, "tv/tv"} {
		if s != "" && bytes.Contains(b, []byte(s)) {
			h.t.Errorf("%s says %q: %.300s", where, s, b)
		}
	}
}

// pressed is what came of pressing play.
type pressed struct {
	at       time.Time
	Session  api.Session
	Conflict *api.Conflict
	code     int
	body     string
}

func (s *screen) press(req api.PlayRequest) (pressed, error) {
	if req.Quality == "" {
		req.Quality = "auto"
	}
	if reflect.DeepEqual(req.Caps, api.Caps{}) {
		req.Caps = api.Caps{MSE: true, MaxHeight: 1080}
	}
	s.seq = 0
	out := pressed{at: time.Now()}
	code, b, err := s.call(http.MethodPost, "/api/play", req, nil)
	if err != nil {
		return out, err
	}
	out.code, out.body = code, string(b)
	switch code {
	case http.StatusOK:
		err = json.Unmarshal(b, &out.Session)
	case http.StatusConflict:
		out.Conflict = &api.Conflict{}
		err = json.Unmarshal(b, out.Conflict)
	}
	return out, err
}

func (s *screen) play(key string, opt ...func(*api.PlayRequest)) pressed {
	s.h.t.Helper()
	req := api.PlayRequest{Target: api.Target{Key: key}}
	for _, o := range opt {
		o(&req)
	}
	p, err := s.press(req)
	if err != nil || p.code != http.StatusOK {
		s.h.t.Fatalf("%s plays %s: %d %s, %v\n%s", s.name, key, p.code, p.body, err, s.h.tail())
	}
	return p
}

func (s *screen) sheet(key string, opt ...func(*api.PlayRequest)) *api.Conflict {
	s.h.t.Helper()
	req := api.PlayRequest{Target: api.Target{Key: key}}
	for _, o := range opt {
		o(&req)
	}
	p, err := s.press(req)
	if err != nil || p.Conflict == nil {
		s.h.t.Fatalf("%s plays %s: want a sheet, got %d %s, %v", s.name, key, p.code, p.body, err)
	}
	return p.Conflict
}

func (h *house) tail() string {
	lines := strings.Split(h.log.String(), "\n")
	return strings.Join(lines[max(0, len(lines)-25):], "\n")
}

func (s *screen) beat(id string, b api.Beat) api.BeatReply {
	s.h.t.Helper()
	s.seq++
	b.Seq = s.seq
	var out api.BeatReply
	s.do(http.MethodPost, "/api/play/"+id+"/beat", b, &out, http.StatusOK)
	return out
}

func (s *screen) stop(id string) {
	s.h.t.Helper()
	s.do(http.MethodDelete, "/api/play/"+id, struct{}{}, nil, http.StatusNoContent)
}

// ---- media, as a player fetches it ----

var errGone = errors.New("the session is over")

func (s *screen) get(ctx context.Context, path, rng string) ([]byte, http.Header, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.h.web.URL+path, nil)
	if err != nil {
		return nil, nil, err
	}
	if rng != "" {
		req.Header.Set("Range", rng)
	}
	res, err := s.client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	switch {
	case err != nil:
		return b, res.Header, err
	case res.StatusCode == http.StatusGone:
		return b, res.Header, errGone
	case res.StatusCode >= 300:
		return b, res.Header, fmt.Errorf("%d: %.200s", res.StatusCode, b)
	}
	return b, res.Header, nil
}

// player follows a session's playlists like hls.js, or its file like a video element.
type player struct {
	s     *screen
	p     pressed
	base  string
	media string // the media playlist
	names []string
	from  []float64 // when each begins, seconds
	init  string
	ended bool
	next  int // index of the next segment to fetch
}

func (s *screen) open(p pressed) *player {
	return &player{s: s, p: p, base: p.Session.URL[:strings.LastIndex(p.Session.URL, "/")+1]}
}

func (v *player) reload(ctx context.Context) error {
	if v.media == "" {
		b, _, err := v.s.get(ctx, v.p.Session.URL, "")
		if err != nil {
			return err
		}
		v.media = strings.TrimPrefix(v.p.Session.URL, v.base)
		if strings.Contains(string(b), "#EXT-X-STREAM-INF") {
			for line := range strings.Lines(string(b)) {
				if line = strings.TrimSpace(line); line != "" && line[0] != '#' {
					v.media = line
				}
			}
		} else {
			v.parse(string(b))
			return nil
		}
	}
	b, _, err := v.s.get(ctx, v.base+v.media, "")
	if err != nil {
		return err
	}
	v.parse(string(b))
	return nil
}

func (v *player) parse(text string) {
	v.names, v.from, v.init, v.ended = nil, nil, "", strings.Contains(text, "#EXT-X-ENDLIST")
	at, long := 0.0, 0.0
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if uri, ok := strings.CutPrefix(line, `#EXT-X-MAP:URI="`); ok {
			v.init = strings.TrimSuffix(uri, `"`)
		}
		if x, ok := strings.CutPrefix(line, "#EXTINF:"); ok {
			if n, err := strconv.ParseFloat(strings.TrimSuffix(x, ","), 64); err == nil {
				long = n
			}
		}
		if line != "" && line[0] != '#' {
			v.names, v.from = append(v.names, line), append(v.from, at)
			at += long
		}
	}
}

// first fetches what a player needs for its first picture.
func (v *player) first(ctx context.Context) ([]byte, error) {
	if v.p.Session.Mode == "file" {
		b, _, err := v.s.get(ctx, v.p.Session.URL, "bytes=0-65535")
		return b, err
	}
	if err := v.reload(ctx); err != nil {
		return nil, err
	}
	if len(v.names) == 0 {
		return nil, errors.New("an empty playlist")
	}
	var out []byte
	if v.init != "" {
		b, _, err := v.s.get(ctx, v.base+v.init, "")
		if err != nil {
			return nil, err
		}
		out = b
	}
	at := 0
	if v.p.Session.Live == nil && v.p.Session.Kind != "recording" {
		for i, from := range v.from {
			if from <= v.p.Session.Start {
				at = i
			}
		}
	} else if v.p.Session.Kind == "channel" || v.p.Session.Kind == "event" {
		at = max(0, len(v.names)-3)
	}
	b, _, err := v.s.get(ctx, v.base+v.names[at], "")
	v.next = at + 1
	return append(out, b...), err
}

// toFirst is the time from the press to the first playable piece.
func (s *screen) toFirst(p pressed) time.Duration {
	s.h.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second) // the server gives up before that, and says so
	defer cancel()
	b, err := s.open(p).first(ctx)
	if err != nil || len(b) == 0 {
		s.h.t.Fatalf("%s: the first piece of %s: %v\n%s", s.name, p.Session.Key, err, s.h.tail())
	}
	return time.Since(p.at)
}

// ---- the living room TV ----

// tvApp is an app like TiviMate on the same engine: it reads one stream, and when it
// is cut or refused it tries again after a second or more, for ever.
type tvApp struct {
	stop  context.CancelFunc
	done  chan struct{}
	mu    sync.Mutex
	began time.Time
	first time.Duration // to the first bytes, 0 before
	tries int
	cuts  int
	last  time.Time
}

func (h *house) tv(address string) *tvApp {
	ctx, cancel := context.WithCancel(context.Background())
	a := &tvApp{stop: cancel, done: make(chan struct{}), began: time.Now()}
	h.t.Cleanup(a.off)
	go func() {
		defer close(a.done)
		for ctx.Err() == nil {
			a.mu.Lock()
			a.tries++
			a.mu.Unlock()
			got := a.read(ctx, address)
			a.mu.Lock()
			if got && ctx.Err() == nil {
				a.cuts++
			}
			a.mu.Unlock()
			select {
			case <-time.After(time.Duration(1000+time.Now().UnixNano()%2000) * time.Millisecond):
			case <-ctx.Done():
			}
		}
	}()
	return a
}

func (a *tvApp) read(ctx context.Context, address string) (got bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return false
	}
	req.Header.Set("User-Agent", "TiviMate/5.1.6")
	client := http.Client{Transport: &http.Transport{DisableKeepAlives: true, DialContext: (&net.Dialer{}).DialContext}}
	res, err := client.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusPartialContent {
		return false
	}
	buf := make([]byte, 64<<10)
	for {
		n, err := res.Body.Read(buf)
		if n > 0 {
			got = true
			a.mu.Lock()
			if a.first == 0 {
				a.first = time.Since(a.began)
			}
			a.last = time.Now()
			a.mu.Unlock()
		}
		if err != nil {
			return got
		}
	}
}

func (a *tvApp) off() { a.stop(); <-a.done }

// still is how long it has had nothing.
func (a *tvApp) still() time.Duration {
	a.mu.Lock()
	defer a.mu.Unlock()
	return time.Since(a.last)
}

func (a *tvApp) state() (first time.Duration, tries, cuts int, on bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.first, a.tries, a.cuts, time.Since(a.last) < 3*time.Second
}

// address is where the TV app finds a source, with its own login.
func (h *house) address(src model.SourceID, ext string) string {
	kind, id, _ := strings.Cut(string(src), ":")
	base, user, pass := h.where, "tv", "tv"
	if v := os.Getenv("TALLYLAMP_LAB"); v != "" && h.panel == nil {
		c := h.p.room.now.Load().src
		base, user, pass = c.URL, c.TVUsername, c.TVPassword
	}
	dir := map[string]string{"live": "live", "movie": "movie", "episode": "series"}[kind]
	return base + "/" + dir + "/" + url.PathEscape(user) + "/" + url.PathEscape(pass) + "/" + id + "." + ext
}
