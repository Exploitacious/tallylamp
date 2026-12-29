package play

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/line"
	"github.com/Exploitacious/tallylamp/internal/model"
)

var (
	sam  = model.Viewer{Profile: "p1", Name: "Sam", Screen: "desk", Where: "Desk", Adult: true}
	mila = model.Viewer{Profile: "p2", Name: "Mila", Screen: "ipad", Where: "Kitchen iPad"}
	ada  = model.Viewer{Profile: "p3", Name: "Ada", Screen: "sofa", Where: "Sofa", Adult: true}
)

// home is a whole house around a Player: a real line, and fakes for the rest.
// untouched is when a house that chose nothing asks "Still watching?".
const untouched = api.DefaultStillHours * time.Hour

type home struct {
	t     *testing.T
	p     *Player
	line  *line.Line
	cat   *fakeCatalog
	store *fakeStore
	live  *fakeLive
	films *fakeFilms
	recs  *fakeRecs
	hub   *fakeHub
	tv    *fakeEngine
}

func inHome(t *testing.T, fn func(h *home)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		h := &home{t: t, tv: &fakeEngine{}, store: newStore(), recs: &fakeRecs{}, hub: &fakeHub{online: []model.Viewer{sam, mila, ada}}}
		h.line = line.New(h.tv, nil)
		h.cat = newCatalog()
		h.cat.store = h.store
		h.live = &fakeLive{bad: map[model.SourceID]error{}, spans: map[string][]model.Stretch{}, late: map[model.SourceID]time.Duration{}, slow: map[model.SourceID]time.Duration{}, opens: map[model.SourceID]int{}}
		h.live.up = h.line.Gate(trickle{live: h.live})
		h.films = &fakeFilms{status: map[model.SourceID]model.FilmStatus{}, ahead: map[model.SourceID]float64{}}
		h.p = New(Deps{Line: h.line, Catalog: h.cat, Store: h.store, Live: h.live, Films: h.films, Recordings: h.recs, Hub: h.hub},
			Options{Zone: func() *time.Location { return time.UTC }})
		ctx, stop := context.WithCancel(t.Context())
		var wg sync.WaitGroup
		wg.Go(func() { h.p.Run(ctx) })
		done := h.line.Care()
		defer func() {
			done()
			stop()
			wg.Wait()
			h.live.wait()
			h.films.wait()
			h.line.Close()
		}()
		fn(h)
	})
}

// play presses play and expects a session.
func (h *home) play(who model.Viewer, key string, opt ...func(*api.PlayRequest)) *api.Session {
	h.t.Helper()
	s, c, err := h.press(who, key, opt...)
	if err != nil || c != nil {
		h.t.Fatalf("%s plays %s: %+v, %v", who.Name, key, c, err)
	}
	return s
}

// sheet presses play and expects the sheet.
func (h *home) sheet(who model.Viewer, key string, opt ...func(*api.PlayRequest)) *api.Conflict {
	h.t.Helper()
	s, c, err := h.press(who, key, opt...)
	if err != nil || c == nil {
		h.t.Fatalf("%s plays %s: want a sheet, got %+v, %v", who.Name, key, s, err)
	}
	return c
}

func (h *home) press(who model.Viewer, key string, opt ...func(*api.PlayRequest)) (*api.Session, *api.Conflict, error) {
	req := api.PlayRequest{Target: api.Target{Key: key}, Caps: api.Caps{MaxHeight: 1080}}
	for _, o := range opt {
		o(&req)
	}
	return h.p.Play(h.t.Context(), who, false, req)
}

func choose(id string) func(*api.PlayRequest) { return func(r *api.PlayRequest) { r.Choice = id } }
func from(start int64) func(*api.PlayRequest) {
	return func(r *api.PlayRequest) { r.Target.Start = start }
}
func second(at float64) func(*api.PlayRequest) {
	return func(r *api.PlayRequest) { r.Target.At = &at }
}

func (h *home) beat(who model.Viewer, s *api.Session, b api.Beat) api.BeatReply {
	h.t.Helper()
	r, err := h.p.Beat(h.t.Context(), who, s.ID, b)
	if err != nil {
		h.t.Fatal(err)
	}
	return r
}

// watch plays on for a while, with a beat every 5 s.
func (h *home) watch(who model.Viewer, s *api.Session, from float64, d time.Duration) float64 {
	h.t.Helper()
	for range int(d / (5 * time.Second)) {
		time.Sleep(5 * time.Second)
		if s.Live != nil {
			from = float64(time.Now().Unix())
		} else {
			from += 5
		}
		if !h.beat(who, s, api.Beat{Pos: from, State: "playing", Played: 5}).OK {
			h.t.Fatal("the session ended while somebody was watching")
		}
	}
	return from
}

// paused sends beats from a paused screen.
func (h *home) paused(who model.Viewer, s *api.Session, pos float64, d time.Duration) {
	h.t.Helper()
	h.beat(who, s, api.Beat{Pos: pos, State: "paused"})
	for range int(d / (5 * time.Second)) {
		time.Sleep(5 * time.Second)
		h.beat(who, s, api.Beat{Pos: pos, State: "paused"})
	}
}

// under changes or reads a fake while the player is running.
func (h *home) under(fn func()) {
	for _, mu := range []*sync.Mutex{&h.cat.mu, &h.store.mu, &h.live.mu, &h.films.mu, &h.recs.mu, &h.tv.mu, &h.hub.mu} {
		mu.Lock()
		defer mu.Unlock()
	}
	fn()
}

func (h *home) hide(keys ...string) {
	h.under(func() {
		for _, k := range keys {
			h.cat.hidden[k] = true
		}
	})
}

func (h *home) breaks(err error, sources ...model.SourceID) {
	h.under(func() {
		for _, s := range sources {
			h.live.bad[s] = err
		}
	})
}

func (h *home) opens(src model.SourceID) (n int) {
	h.under(func() { n = h.live.opens[src] })
	return n
}

func (h *home) fetched() (out []model.SourceID) {
	h.under(func() { out = slices.Clone(h.films.fetched) })
	return out
}

// ---- hub ----

type sent struct {
	screen, event string
	data          any
}

type fakeHub struct {
	mu     sync.Mutex
	online []model.Viewer
	log    []sent
	away   int // grown-ups' screens where the app is closed
}

func (h *fakeHub) CallAdults(_ context.Context, say func(string) (string, string), _ time.Time) int {
	title, body := say("")
	h.Send("away", "push", title+" "+body)
	return h.away
}

func (h *fakeHub) Send(screen, event string, data any) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.log = append(h.log, sent{screen, event, data})
}

func (h *fakeHub) Online() []model.Viewer {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.online)
}

// got collects the events of one type a screen received.
func got[T any](h *fakeHub, screen string) []T {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []T
	for _, s := range h.log {
		if d, ok := s.data.(T); ok && s.screen == screen {
			out = append(out, d)
		}
	}
	return out
}

// open is the prompt a screen shows right now.
func (h *home) open(screen string) *api.Prompt {
	ps := h.p.Prompts(screen)
	if len(ps) == 0 {
		return nil
	}
	return &ps[0]
}

// ---- catalog ----

type fakeCatalog struct {
	mu       sync.Mutex
	channels map[string]model.Channel
	events   map[string]model.Event
	titles   map[string]model.Title
	episodes map[string][]model.Episode
	programs map[string][]model.Program
	hidden   map[string]bool // from kids
	locked   map[string]bool
	store    *fakeStore
	kids     map[string]bool // made for them
	facts    map[model.SourceID]*model.Facts
	kept     map[model.SourceID]model.SourceID // rows with another number
	house    []api.Card                        // what InHouse lists, when set
	grownUps map[string][]model.Stretch        // by channel: when what is on is not for a child
	cuts     map[string]int                    // by title: the minutes the table of lengths has
	answers  map[model.SourceID]int            // seconds: what asking about lengths finds out
	asked    []string                          // the titles whose lengths were asked about
}

func (c *fakeCatalog) Kept(src model.SourceID) model.SourceID {
	if to, ok := c.kept[src]; ok {
		return to
	}
	return src
}

func (c *fakeCatalog) ForKids(key string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.kids[key]
}

func newCatalog() *fakeCatalog {
	ch := func(key, name string, n int) model.Channel {
		c := model.Channel{Key: key, Name: name}
		for i := range n {
			c.Variants = append(c.Variants, model.Variant{Source: model.SourceID(fmt.Sprintf("live:%s%d", strings.ToLower(name), i)), Label: "HD", Rank: i})
		}
		return c
	}
	abc := ch("c:us:abc", "ABC", 1)
	abc.Variants[0].Catchup = 3
	show := model.Title{Key: "s:the-lamp-2024", Kind: model.Show, Name: "The Lamp"}
	var eps []model.Episode
	for _, n := range [][2]int{{0, 1}, {1, 1}, {1, 2}, {1, 10}, {2, 1}} {
		eps = append(eps, model.Episode{
			Key: fmt.Sprintf("%s/%d/%d", show.Key, n[0], n[1]), Season: n[0], Number: n[1],
			Copies: []model.Copy{{Source: model.SourceID(fmt.Sprintf("episode:%d%02d", n[0], n[1])), Ext: "mkv", Lang: "en"}},
		})
	}
	return &fakeCatalog{
		channels: map[string]model.Channel{"c:us:espn": ch("c:us:espn", "ESPN", 2), "c:us:cnn": ch("c:us:cnn", "CNN", 3), "c:us:abc": abc},
		events: map[string]model.Event{"e:20000101:devils-rangers": {
			Key: "e:20000101:devils-rangers", Title: "Devils at Rangers",
			Feeds: []model.Feed{{Channel: "c:us:espn-plus-136", Source: "live:slot136", Label: "ESPN+ 136"}},
		}},
		titles: map[string]model.Title{
			"m:dune-2021": {Key: "m:dune-2021", Kind: model.Film, Name: "Dune", RuntimeMin: 150, Copies: []model.Copy{
				{Source: "movie:1", Lang: "fr", Ext: "mkv"}, {Source: "movie:2", Lang: "en", Ext: "mkv", Rank: 1},
			}},
			"m:heat-1995": {Key: "m:heat-1995", Kind: model.Film, Name: "Heat", RuntimeMin: 170, Copies: []model.Copy{{Source: "movie:9", Lang: "en", Ext: "mp4"}}},
			show.Key:      show,
		},
		episodes: map[string][]model.Episode{show.Key: eps},
		programs: map[string][]model.Program{},
		hidden:   map[string]bool{},
		locked:   map[string]bool{},
	}
}

func (c *fakeCatalog) Channel(k string) (model.Channel, bool) { x, ok := c.channels[k]; return x, ok }
func (c *fakeCatalog) Event(k string) (model.Event, bool)     { x, ok := c.events[k]; return x, ok }
func (c *fakeCatalog) Title(k string) (model.Title, bool)     { x, ok := c.titles[k]; return x, ok }
func (c *fakeCatalog) Facts(x *model.Copy) *model.Facts       { return c.facts[x.Source] }

func (c *fakeCatalog) Episodes(_ context.Context, k string) ([]model.Episode, error) {
	x, ok := c.episodes[k]
	if !ok {
		return nil, ErrNotFound
	}
	return x, nil
}

// NextUp goes by what is finished and nothing else; the real rule is browse's.
func (c *fakeCatalog) NextUp(_ context.Context, profile, _ string, eps []model.Episode) (string, error) {
	for _, e := range eps {
		if p, _, _ := c.store.Place(context.Background(), profile, e.Key); e.Season > 0 && !p.Done {
			return e.Key, nil
		}
	}
	return eps[0].Key, nil
}
func (c *fakeCatalog) Programs(ch string, from, to time.Time) []model.Program {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []model.Program
	for _, p := range c.programs[ch] {
		if p.Stop > from.Unix() && p.Start < to.Unix() {
			out = append(out, p)
		}
	}
	return out
}

// OpenAt and Suits make it a Guardian: everything is for everybody but what grownUps says.
func (c *fakeCatalog) OpenAt(profile, ch string, at time.Time) (bool, time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, s := range c.grownUps[ch] {
		if profile == mila.Profile && !at.Before(s.From) && at.Before(s.To) {
			return false, s.To
		}
	}
	return true, time.Time{}
}
func (c *fakeCatalog) Suits(string, model.Program) bool { return true }
func (c *fakeCatalog) Around(string) (string, string)   { return "c:us:abc", "c:us:cnn" }
func (c *fakeCatalog) Allowed(profile, key string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return profile != mila.Profile || !c.hidden[key]
}
func (c *fakeCatalog) Shut(who model.Viewer, key string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return who.Shut && c.locked[key] && key != who.Opened
}
func (c *fakeCatalog) Card(_, key string) (api.Card, bool) {
	if strings.Count(key, "/") == 2 {
		return api.Card{Key: key, Kind: "episode"}, true
	}
	return api.Card{Key: key, On: &api.OnAir{Title: "On " + key}}, true
}
func (c *fakeCatalog) InHouse(string, int) []api.Card {
	if c.house != nil {
		return c.house
	}
	return []api.Card{{Key: "m:already-here-2001"}}
}

// ---- store ----

type fakeStore struct {
	mu       sync.Mutex
	prefs    api.Prefs
	clock24  map[string]bool  // profiles that read a 24-hour clock, beside what prefs says
	places   map[string]Place // profile and key
	saves    int
	sittings map[string]Sitting
	measured map[model.SourceID]model.Quality
	tracks   map[string]api.TracksChoice
	settings map[string]string
	picked   model.SourceID // for everything
	apart    []Spot         // the places of other versions, as the real store keeps them
	screens  []string       // "screen channel", as they were kept
	// meet, when set, is called by name before some reads and writes, for a test that holds one up or counts them.
	meet func(call string)
}

func (s *fakeStore) at(call string) {
	s.mu.Lock()
	meet := s.meet
	s.mu.Unlock()
	if meet != nil {
		meet(call)
	}
}

func (s *fakeStore) Setting(_ context.Context, name string, v any) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.settings[name]
	if !ok {
		return false, nil
	}
	return true, json.Unmarshal([]byte(b), v)
}

func (s *fakeStore) SetSetting(_ context.Context, name string, v any) error {
	b, err := json.Marshal(v)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.settings[name] = string(b)
	return err
}

func newStore() *fakeStore {
	return &fakeStore{
		prefs: api.Prefs{Languages: []string{"en"}, StillHours: api.DefaultStillHours}, places: map[string]Place{}, sittings: map[string]Sitting{},
		measured: map[model.SourceID]model.Quality{}, tracks: map[string]api.TracksChoice{}, settings: map[string]string{},
	}
}

func (s *fakeStore) Picked(context.Context, string, string) (model.SourceID, error) {
	return s.picked, nil
}

func (s *fakeStore) SavePicked(_ context.Context, _, _ string, src model.SourceID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.picked = src
	return nil
}

func (s *fakeStore) Tracks(_ context.Context, profile, key string) (api.TracksChoice, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tracks[profile+key], nil
}

func (s *fakeStore) SaveTracks(_ context.Context, profile, key string, c api.TracksChoice) error {
	s.at("tracks")
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tracks[profile+key] = c
	return nil
}

func (s *fakeStore) SaveScreenChannel(_ context.Context, screen, channel string, _ time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.screens = append(s.screens, screen+" "+channel)
	return nil
}
func (s *fakeStore) Prefs(_ context.Context, profile string) (api.Prefs, error) {
	s.at("prefs")
	p := s.prefs
	p.Clock24 = p.Clock24 || s.clock24[profile]
	return p, nil
}
func (s *fakeStore) Place(_ context.Context, profile, key string) (Place, bool, error) {
	s.at("read place")
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.places[profile+key]
	return p, ok, nil
}
func (s *fakeStore) SavePlace(_ context.Context, profile string, p Place) (bool, error) {
	s.at("place")
	s.mu.Lock()
	defer s.mu.Unlock()
	if old, ok := s.places[profile+p.Key]; ok && !old.Done && copies.OtherLength(old.Dur, p.Dur) {
		s.apart = append(slices.DeleteFunc(s.apart, func(x Spot) bool { return !copies.OtherLength(x.Dur, p.Dur) }),
			Spot{Pos: old.Pos, Dur: old.Dur, Where: old.Where, At: old.Updated})
	}
	s.places[profile+p.Key] = p
	s.saves++
	return false, nil
}
func (s *fakeStore) KeptApart(context.Context, string, string) ([]Spot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.apart), nil
}
func (s *fakeStore) Measure(_ context.Context, key string, dur float64, seen func(float64) bool) (moved []string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for at, pl := range s.places {
		if pl.Key == key && pl.Dur != dur {
			pl.Pos, pl.Dur, pl.Done = min(pl.Pos, dur), dur, pl.Done || seen(pl.Pos)
			s.places[at], moved = pl, append(moved, strings.TrimSuffix(at, key))
		}
	}
	return moved, nil
}
func (s *fakeStore) Leave(context.Context, string, string, Spot) error { return nil }
func (s *fakeStore) Before(context.Context, string, string) (Spot, bool, error) {
	return Spot{}, false, nil
}
func (s *fakeStore) SaveSitting(_ context.Context, _ string, x Sitting) error {
	s.at("history")
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sittings[x.ID] = x
	return nil
}
func (s *fakeStore) Measured(src model.SourceID) (model.Quality, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	q, ok := s.measured[src]
	return q, ok
}
func (s *fakeStore) SaveMeasured(_ context.Context, src model.SourceID, q model.Quality) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.measured[src] = q
	return nil
}

func (h *home) place(who model.Viewer, key string) Place {
	p, _, _ := h.store.Place(h.t.Context(), who.Profile, key)
	return p
}

// ---- live ----

// fakeLive is a reel with one ingest. It gives its grant back when it is revoked
// or when the last reader leaves, like the real one.
type fakeLive struct {
	mu     sync.Mutex
	cur    *ingest
	bad    map[model.SourceID]error         // instead of a picture; errHang for none at all
	late   map[model.SourceID]time.Duration // bytes at once, but a picture only then
	slow   map[model.SourceID]time.Duration // no bytes before that, and then a picture
	up     model.Opener
	cannot map[model.SourceID]string // comes in, and this screen cannot be given it: why
	remade map[model.SourceID]bool   // its picture has to be converted, which only the first of it shows
	known  bool                      // or, for readers from now on, at once, a second before their first picture
	spans  map[string][]model.Stretch
	opens  map[model.SourceID]int
	shy    bool           // what is on is not on the air yet: it is only being opened
	tight  bool           // the disk is nearly full
	kept   [][2]time.Time // what readers were kept to, in the order of it
	wg     sync.WaitGroup
}

var errHang = errors.New("hang")

type ingest struct {
	src     model.SourceID
	channel string
	began   time.Time
	readers int
	ready   chan struct{}
	over    chan struct{}
	err     error
}

// trickle is a provider that sends bytes and nothing to look at, after a while when it is slow.
type trickle struct {
	model.Opener
	live *fakeLive
}

func (t trickle) OpenLive(ctx context.Context, src model.SourceID) (io.ReadCloser, error) {
	t.live.mu.Lock()
	wait := t.live.slow[src]
	if errors.Is(t.live.bad[src], errHang) {
		wait = time.Hour
	}
	t.live.mu.Unlock()
	return io.NopCloser(io.MultiReader(&late{ctx, wait}, strings.NewReader("bytes"))), nil
}

// late is a silence.
type late struct {
	ctx  context.Context
	wait time.Duration
}

func (l *late) Read([]byte) (int, error) {
	sleep(l.ctx, l.wait)
	if l.ctx.Err() != nil {
		return 0, l.ctx.Err()
	}
	return 0, io.EOF
}

// theirs is an engine that ends our stream when the TV app wants something.
type theirs struct {
	model.Opener
	ended chan struct{}
}

func (o *theirs) AsTV() model.Opener { return o }

func (o *theirs) OpenLive(ctx context.Context, _ model.SourceID) (io.ReadCloser, error) {
	r, w := io.Pipe()
	go func() {
		_, _ = w.Write([]byte("bytes"))
		select {
		case <-o.ended:
			w.CloseWithError(io.ErrUnexpectedEOF)
		case <-ctx.Done():
			w.CloseWithError(ctx.Err())
		}
	}()
	return r, nil
}

func (l *fakeLive) wait() { l.wg.Wait() }

func (l *fakeLive) OnAir() (model.SourceID, string, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.cur == nil || l.shy {
		return "", "", false
	}
	return l.cur.src, l.cur.channel, true
}

func (l *fakeLive) Span(ch string) []model.Stretch {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.spans[ch]
}

func (l *fakeLive) Join(_ context.Context, src model.SourceID, ch string, g func() (model.Grant, error)) (model.LiveReader, error) {
	l.mu.Lock()
	if c := l.cur; c != nil && c.src == src {
		c.readers++
		l.mu.Unlock()
		return &reader{live: l, in: c}, nil
	}
	l.mu.Unlock()
	return l.ingest(src, ch, g)
}

func (l *fakeLive) ingest(src model.SourceID, ch string, g func() (model.Grant, error)) (model.LiveReader, error) {
	grant, err := g()
	if err != nil {
		return nil, err
	}
	c := &ingest{src: src, channel: ch, began: time.Now(), readers: 1, ready: make(chan struct{}), over: make(chan struct{})}
	l.mu.Lock()
	l.cur = c
	l.opens[src]++
	bad, late, slow := l.bad[src], l.late[src], l.slow[src]
	l.mu.Unlock()
	l.wg.Go(func() {
		first := time.After(2 * time.Second)
		if late > 0 {
			first = time.After(late)
			if rc, err := l.up.OpenLive(context.Background(), src); err == nil {
				_, _ = rc.Read(make([]byte, 1))
				l.wg.Go(func() { // as an ingest does: it reads, or it would not know when it ends, and opens it again
					for err == nil {
						_, _ = io.Copy(io.Discard, rc)
						select {
						case <-grant.Revoked():
							return
						case <-c.over:
							return
						case <-time.After(100 * time.Millisecond):
							rc, err = l.up.OpenLive(context.Background(), src)
						}
					}
				})
			}
		}
		if bad != nil && !errors.Is(bad, errHang) {
			first = time.After(300 * time.Millisecond)
		} else if bad != nil || slow > 0 {
			came := make(chan time.Time, 1)
			first = came
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			l.wg.Go(func() {
				rc, err := l.up.OpenLive(ctx, src)
				if err != nil {
					return
				}
				if n, _ := rc.Read(make([]byte, 1)); n > 0 {
					came <- time.Now()
				}
			})
		}
		for run := true; run; {
			select {
			case <-first:
				if bad != nil {
					grant.Release() // before anybody hears of it, as an ingest does
				}
				c.err = bad
				close(c.ready)
				first = nil
				run = bad == nil
			case <-grant.Revoked():
				run = false
			case <-c.over:
				run = false
			}
		}
		l.mu.Lock()
		if l.cur == c {
			l.cur = nil
		}
		l.mu.Unlock()
		grant.Release()
	})
	return &reader{live: l, in: c}, nil
}

func (l *fakeLive) Replay(_ context.Context, ch string, from, to time.Time) (model.LiveReader, error) {
	c := &ingest{channel: ch, began: from, ready: make(chan struct{}), over: make(chan struct{})}
	close(c.ready)
	return &reader{live: l, in: c, disk: true, to: to}, nil
}

func (l *fakeLive) Catchup(_ context.Context, src model.SourceID, ch string, _, _ time.Time, g func() (model.Grant, error)) (model.LiveReader, error) {
	return l.ingest(src, ch, g)
}

func (l *fakeLive) Fit(r model.LiveReader, _ View) model.LiveReader {
	src := r.(*reader).in.src
	if say := l.cannot[src]; say != "" {
		return refusing{r, say}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.remade[src] {
		f := &remade{LiveReader: r}
		if l.known {
			f.came.Store(true)
			f.late = time.Second
		}
		return f
	}
	return r
}

// remade is a channel that this screen gets converted, and that says so once it has a picture.
type remade struct {
	model.LiveReader
	model.LiveScreen // what nothing here asks for
	came             atomic.Bool
	late             time.Duration
}

func (r *remade) Playlist(ctx context.Context, w io.Writer) error {
	err := r.LiveReader.Playlist(ctx, w)
	if err == nil {
		sleep(ctx, r.late)
		r.came.Store(true)
	}
	return err
}

func (r *remade) Path() string {
	if r.came.Load() {
		return "converted"
	}
	return "as is"
}
func (r *remade) Rate() float64         { return 60 }
func (r *remade) Tracks() []model.Track { return nil }

// refusing is a source that comes in and that this screen cannot be given.
type refusing struct {
	model.LiveReader
	say string
}

func (r refusing) Playlist(context.Context, io.Writer) error {
	return &Problem{http.StatusUnprocessableEntity, CannotShow, r.say}
}

type reader struct {
	live *fakeLive
	in   *ingest
	disk bool
	to   time.Time
	once sync.Once
}

// Within notes what a reader was kept to.
func (r *reader) Within(from, to time.Time) {
	if r.live == nil {
		return
	}
	r.live.mu.Lock()
	defer r.live.mu.Unlock()
	r.live.kept = append(r.live.kept, [2]time.Time{from, to})
}

func (r *reader) Playlist(ctx context.Context, w io.Writer) error {
	select {
	case <-r.in.ready:
	case <-ctx.Done():
		return ctx.Err()
	}
	if r.in.err != nil {
		return r.in.err
	}
	_, err := io.WriteString(w, "#EXTM3U\n"+string(r.in.src))
	return err
}

func (r *reader) Segment(_ context.Context, name string) (io.ReadSeekCloser, error) {
	switch name {
	case "1.ts":
	case "7.ts":
		return nil, ErrBehind
	case "8.ts":
		return nil, errors.New("something else")
	default:
		return nil, fs.ErrNotExist
	}
	return nopCloser{strings.NewReader("segment")}, nil
}

type nopCloser struct{ io.ReadSeeker }

func (nopCloser) Close() error { return nil }

func (r *reader) Window() (time.Time, time.Time) {
	if r.disk {
		return r.in.began, r.to
	}
	return r.in.began, time.Now()
}

func (r *reader) Quality() model.Quality {
	return model.Quality{Height: 720, FPS: 60, Video: "h264", Measured: true}
}

func (r *reader) Close() {
	r.once.Do(func() {
		if r.disk {
			return
		}
		r.live.mu.Lock()
		defer r.live.mu.Unlock()
		if r.in.readers--; r.in.readers == 0 {
			if r.live.cur == r.in {
				r.live.cur = nil
			}
			close(r.in.over)
		}
	})
}

// ---- films ----

// fakeFilms fetches as long as it has the line and asks again while it doesn't.
type fakeFilms struct {
	closing func() // called as a film is closed, when set
	opening func() // and as one is being opened
	mu      sync.Mutex
	status  map[model.SourceID]model.FilmStatus
	ahead   map[model.SourceID]float64
	fetched []model.SourceID
	called  []model.SourceID // back, before they came
	opened  []model.SourceID
	bad     map[model.SourceID]error
	speak   map[model.SourceID][]string // what their headers say; English when nothing is set
	credits float64
	remade  map[model.SourceID]bool // their picture has to be converted
	long    map[model.SourceID]int  // minutes their headers say; 100 when nothing is set
	wg      sync.WaitGroup
}

func (f *fakeFilms) wait() { f.wg.Wait() }

func (f *fakeFilms) set(src model.SourceID, fn func(*model.FilmStatus)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	s := f.status[src]
	fn(&s)
	f.status[src] = s
}

func (f *fakeFilms) Status(src model.SourceID) model.FilmStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.status[src]
}

func (f *fakeFilms) Ahead(src model.SourceID, _ float64) float64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.ahead[src]
}

func (f *fakeFilms) Fetch(_ context.Context, src model.SourceID, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fetched = append(f.fetched, src)
	return nil
}

func (f *fakeFilms) Unfetch(src model.SourceID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.called = append(f.called, src)
	return nil
}

func (f *fakeFilms) Open(ctx context.Context, ask FilmAsk) (Film, error) {
	f.mu.Lock()
	f.opened = append(f.opened, ask.Source)
	opening := f.opening
	f.mu.Unlock()
	if opening != nil {
		opening()
	}
	if err := f.bad[ask.Source]; err != nil {
		return nil, err
	}
	film := &fakeFilm{over: make(chan struct{}), credits: f.credits, from: ask.From, speaks: []string{"en"}, remade: f.remade[ask.Source], minutes: cmp.Or(f.long[ask.Source], 100), closing: f.closing}
	if l, ok := f.speak[ask.Source]; ok {
		film.speaks = l
	}
	if f.Status(ask.Source).Complete {
		return film, nil
	}
	g, err := ask.Grant(model.PriPerson)
	if err != nil {
		return nil, err
	}
	f.wg.Go(func() {
		for {
			f.set(ask.Source, func(s *model.FilmStatus) { s.Fetching = g != nil })
			if g != nil {
				select {
				case <-g.Revoked():
				case <-film.over:
					g.Release()
					return
				}
				g.Release()
				g = nil
				continue
			}
			select {
			case <-time.After(2 * time.Second):
				if next, err := ask.Grant(model.PriPerson); err == nil {
					g = next
				}
			case <-film.over:
				return
			}
		}
	})
	return film, nil
}

type fakeFilm struct {
	closing func()
	over    chan struct{}
	once    sync.Once
	credits float64
	from    float64
	speaks  []string
	remade  bool
	minutes int
}

func (f *fakeFilm) Info() model.FilmInfo {
	i := model.FilmInfo{Container: "mp4", Seconds: float64(f.minutes) * 60, Tracks: []model.Track{{ID: 1, Kind: "video"}}}
	for n, l := range f.speaks {
		i.Tracks = append(i.Tracks, model.Track{ID: 2 + n, Kind: "audio", Lang: l})
	}
	return i
}
func (f *fakeFilm) Mode() string { return "file" }
func (f *fakeFilm) Path() string {
	if f.remade {
		return "converted"
	}
	return "as is"
}
func (f *fakeFilm) Text() []api.TextTrack {
	return []api.TextTrack{{Track: model.Track{ID: 3, Kind: "text"}, URL: "text/3.vtt"}}
}
func (f *fakeFilm) Credits() float64 { return f.credits }
func (f *fakeFilm) Rest(bool)        {}
func (f *fakeFilm) Close() {
	if f.closing != nil {
		f.closing()
	}
	f.once.Do(func() { close(f.over) })
}
func (f *fakeFilm) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ServeFile(w, r, "mp4", strings.NewReader("film at "+r.URL.Path))
}

// ---- recordings, engine ----

type fakeRecs struct {
	mu      sync.Mutex
	running *api.Recording
	all     map[int64]api.Recording
	hidden  map[int64]bool // from a child, by the recorder's own rule
	stop    func()
	next    *api.Recording
	lengths map[int64]float64 // of those that are over
}

func (f *fakeRecs) May(who model.Viewer, id int64) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return who.Adult || !f.hidden[id]
}

func (f *fakeRecs) Recording(_ context.Context, id int64) (api.Recording, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.all[id]
	if !ok {
		return api.Recording{}, ErrNotFound
	}
	return r, nil
}
func (f *fakeRecs) Open(context.Context, int64) (model.LiveReader, error) {
	c := &ingest{began: time.Now(), ready: make(chan struct{})}
	close(c.ready)
	return &reader{in: c, disk: true, to: time.Now()}, nil
}
func (f *fakeRecs) Running() (api.Recording, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.running == nil {
		return api.Recording{}, false
	}
	return *f.running, true
}
func (f *fakeRecs) Heard(who model.Viewer) (api.Recording, bool) {
	r, ok := f.Running()
	return r, ok && f.May(who, r.ID)
}
func (f *fakeRecs) Length(_ context.Context, id int64) (float64, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	secs, ok := f.lengths[id]
	return secs, ok
}
func (f *fakeRecs) Upcoming() (api.Recording, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.next == nil {
		return api.Recording{}, false
	}
	return *f.next, true
}
func (f *fakeRecs) StopRunning(context.Context) error {
	f.mu.Lock()
	f.running = nil
	stop := f.stop
	f.mu.Unlock()
	stop()
	return nil
}

type fakeEngine struct {
	mu    sync.Mutex
	uses  []model.ExternalUse
	err   error
	stops int
}

func (e *fakeEngine) set(uses ...model.ExternalUse) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.uses = uses
}
func (e *fakeEngine) Name() string { return "fake" }
func (e *fakeEngine) InUse(context.Context) ([]model.ExternalUse, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.uses), e.err
}
func (e *fakeEngine) Stop(context.Context, string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.stops++
	e.uses = nil
	return nil
}

// tvIsOn puts the living room TV on a channel, and lets the line see it.
func (h *home) tvIsOn(src model.SourceID, channel, title string) {
	h.tv.set(shield(src, channel, title))
	h.line.Look(h.t.Context())
}

func shield(src model.SourceID, channel, title string) model.ExternalUse {
	return model.ExternalUse{ID: "x", Source: src, Channel: channel, Title: title, Client: "Living room TV", Addr: "192.0.2.7",
		Started: time.Now(), Sharable: true}
}

// record puts a recording on a channel, the way the recorder does.
func (h *home) record(channel, title string, until time.Time) (stop func()) {
	src := h.cat.channels[channel].Variants[0].Source
	r, err := h.live.Join(h.t.Context(), src, channel, func() (model.Grant, error) {
		return h.line.Claim(h.t.Context(), model.Claim{Use: model.UseRecording, Source: src, Channel: channel, Key: channel, Title: h.cat.channels[channel].Name,
			Recording: &model.LineRecording{Title: title, Until: until}, Priority: model.PriRecording, Take: true, Reason: "A must-have recording."})
	})
	if err != nil {
		h.t.Fatal(err)
	}
	h.under(func() {
		h.recs.running = &api.Recording{ID: 7, Channel: channel, State: "recording", Card: api.Card{Key: "r:7", Kind: "recording", Title: title}, Until: until.Unix()}
		h.recs.stop = func() {
			h.line.Recording(src, nil)
			r.Close()
		}
	})
	return r.Close
}

func withTimeout(t *testing.T, d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(t.Context(), d)
}
