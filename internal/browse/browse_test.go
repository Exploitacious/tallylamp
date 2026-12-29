package browse

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/catalog"
	"github.com/Exploitacious/tallylamp/internal/catalog/catalogtest"
	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
)

var ctx = context.Background()

// Wednesday, half past seven in the evening in New York.
var evening = time.Date(2026, 12, 23, 19, 30, 0, 0, time.FixedZone("EST", -5*3600))

// house is a playing side made of what a test puts in it.
type house struct {
	line     *api.Line
	films    []model.FilmStatus
	recs     []api.Recording
	reel     map[string][]model.Stretch
	measured map[model.SourceID]model.Quality
	open     string // what plays here behind a PIN
}

func (h *house) Line(model.Viewer) *api.Line             { return h.line }
func (h *house) Limits() (int, int64)                    { return 0, 0 }
func (h *house) Films() []model.FilmStatus               { return h.films }
func (h *house) Recordings(model.Viewer) []api.Recording { return h.recs }
func (h *house) OpenHere(model.Viewer) string            { return h.open }
func (h *house) Reel(c string) []model.Stretch           { return h.reel[c] }
func (h *house) Film(s model.SourceID) (f model.FilmStatus) {
	for _, x := range h.films {
		if x.Source == s {
			f = x
		}
	}
	return f
}
func (h *house) Measured(s model.SourceID) (model.Quality, bool) {
	q, ok := h.measured[s]
	return q, ok
}

type world struct {
	t   *testing.T
	st  *store.Store
	e   *catalogtest.Engine
	h   *house
	b   *Browse
	at  time.Time
	sam model.Viewer
}

// cuts is the table of film lengths of this world, in minutes: nothing but what a test about lengths lists.
var cuts = map[string]int{"Copper Meridian": 83, "Tin Harbor": 48}

// newWorld is a small house; more adds to what its provider lists.
func newWorld(t *testing.T, more ...func(e *catalogtest.Engine)) *world {
	t.Helper()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "lamp.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.Setup(ctx, "hash", store.Profile{ID: "sam", Name: "Sam", Kind: store.Adult, Color: "news"}, store.Source{}); err != nil {
		t.Fatal(err)
	}
	w := &world{t: t, st: st, e: catalogtest.New(), h: &house{reel: map[string][]model.Stretch{}, measured: map[model.SourceID]model.Quality{}}, at: evening,
		sam: model.Viewer{Profile: "sam", Name: "Sam", Screen: "here", Adult: true}}
	e := w.e
	e.Channel("USA | NEWS", "US - CNN HD", 2)                     // 1
	e.Channel("USA | SPORTS", "US - ESPN FHD", 0)                 // 2
	e.Channel("USA | NBC", "US - NBC 8 PORTLAND OR (KGW) FHD", 0) // 3
	e.Channel("USA | KIDS", "US - DISNEY CHANNEL HD", 0)          // 4
	e.Channel("USA | ESPN PLUS", "US - ESPN+ 001 : NEW JERSEY DEVILS @ NEW YORK RANGERS DEC 23 – 7:00 PM ET / DEC 24 – 12:00 AM UK", 0)
	e.Channel("USA | ESPN PLUS", "US - ESPN+ 002 : HOCKEY – BRUINS @ SABRES DEC 23 – 8:30 PM ET / DEC 24 – 1:30 AM UK", 0)
	e.Channel("USA | ESPN PLUS", "US - ESPN+ 003 : NFL TOTAL ACCESS DEC 23 – 7:00 PM ET / DEC 24 – 12:00 AM UK", 0)
	e.Channel("USA | ESPN PLUS", "US - ESPN+ 004 : HOCKEY – KINGS @ DUCKS DEC 26 – 9:00 PM ET / DEC 27 – 2:00 AM UK", 0)
	e.Program(1, "Evening Watch", w.at.Add(-30*time.Minute), w.at.Add(30*time.Minute))
	e.Program(1, "Late Watch", w.at.Add(30*time.Minute), w.at.Add(90*time.Minute))
	e.Program(3, "The Lantern", w.at.Add(2*time.Hour), w.at.Add(4*time.Hour))
	e.Program(4, "Harbor Pups", w.at.Add(-10*time.Minute), w.at.Add(20*time.Minute))
	e.Movie("VOD | EN - DRAMA", "EN - The Lantern - 1978", 1978, 8, w.at.AddDate(0, 0, -9))
	e.Movie("VOD | FR - DRAME", "FR - The Lantern - 1978", 1978, 8, w.at.AddDate(0, 0, -9))
	e.Movie("VOD | EN - KIDS & FAMILY", "EN - Harbor Pups at Sea - 2026", 2026, 7, w.at.AddDate(0, 0, -1))
	for i := range 40 {
		e.Movie("VOD | EN - DRAMA", fmt.Sprintf("EN - Bridge of Oslo %d - 2026", i+100), 2026, 7.5, w.at.AddDate(0, 0, -2))
	}
	e.Show("SERIES | EN - DRAMA", "EN - Harbor Lights", "Drama", 3, 2)
	e.Show("SERIES | EN - DRAMA", "EN - Ninth Floor", "Drama", 2)
	for _, add := range more {
		add(e)
	}

	zone, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	cat, err := catalog.Open(ctx, catalog.Config{Store: st, Log: slog.New(slog.DiscardHandler), Now: func() time.Time { return evening }, Settings: func(context.Context) (catalog.Settings, error) {
		return catalog.Settings{Languages: []string{"en"}, Countries: []string{"US"}, Market: "Portland OR", Zone: zone}, nil
	}, Minutes: func(_ model.TitleKind, _ int, names ...string) (int, int) { return cuts[names[0]], cuts[names[0]] }})
	if err != nil {
		t.Fatal(err)
	}
	cat.Connect(e)
	run, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { cat.Run(run); close(done) }()
	t.Cleanup(func() { stop(); <-done })
	for end := time.Now().Add(20 * time.Second); cat.Status().State != "ready"; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("the catalog never came: %+v", cat.Status())
		}
	}
	for _, show := range []string{"s:harbor-lights-2020", "s:ninth-floor-2020"} {
		if _, err := cat.Episodes(ctx, show); err != nil {
			t.Fatal(err)
		}
	}
	if w.b, err = New(Config{Catalog: cat, Store: st, Log: slog.New(slog.DiscardHandler), House: w.h, Now: func() time.Time { return w.at }}); err != nil {
		t.Fatal(err)
	}
	return w
}

func (w *world) ok(err error) {
	w.t.Helper()
	if err != nil {
		w.t.Fatal(err)
	}
}

// watch leaves a place, ago before now.
func (w *world) watch(key string, part float64, ago time.Duration) {
	w.t.Helper()
	_, err := w.st.SaveProgress(ctx, "sam", store.Progress{Key: key, Pos: part * 2700, Dur: 2700, Finished: part > 0.9, Updated: w.at.Add(-ago), Place: "Kitchen iPad", Snap: store.Snap{Title: key}})
	w.ok(err)
}

func (w *world) home() *api.Home {
	w.t.Helper()
	h, err := w.b.Home(ctx, w.sam)
	w.ok(err)
	return h
}

func row(h *api.Home, id string) []string {
	var out []string
	for _, r := range h.Rows {
		if r.ID == id {
			for _, c := range r.Cards {
				out = append(out, c.Key)
			}
		}
	}
	return out
}

func lead(h *api.Home) string {
	if h.Lead == nil {
		return "nothing"
	}
	return h.Lead.Reason + " | " + h.Lead.Action + " | " + h.Lead.Card.Key
}

// What Home offers first, as an evening goes on.
func TestTheLead(t *testing.T) {
	w := newWorld(t)
	expect := func(want string) {
		t.Helper()
		if got := lead(w.home()); got != want {
			t.Errorf("lead %q, want %q", got, want)
		}
	}
	if got := lead(w.home()); !strings.HasPrefix(got, "New in English | Play | ") {
		t.Errorf("somebody new: %q", got)
	}
	w.ok(w.st.AddFavorite(ctx, "sam", "c:us:cnn", store.Snap{Title: "CNN"}))
	expect("On now | Watch CNN | c:us:cnn")
	w.watch("s:harbor-lights-2020/1/2", 0.5, 20*24*time.Hour)
	expect("Continue | Resume | s:harbor-lights-2020/1/2")
	// ESPN every evening at this hour is a habit, stronger than something left weeks ago.
	for d := range 6 {
		w.ok(w.st.AddWatched(ctx, "sam", store.Watched{Key: "c:us:espn", At: w.at.AddDate(0, 0, -d-1).Unix(), Secs: 3000, Screen: fmt.Sprint(d), Snap: store.Snap{Kind: "channel"}}))
	}
	w.ok(w.st.AddFavorite(ctx, "sam", "c:us:espn", store.Snap{Title: "ESPN"}))
	expect("Usually on at this hour | Watch ESPN | c:us:espn")
	w.at = w.at.Add(-8 * time.Hour) // before noon it is no habit
	w.watch("s:harbor-lights-2020/1/2", 0.5, 20*24*time.Hour)
	expect("Continue | Resume | s:harbor-lights-2020/1/2")
	w.at = evening
	w.watch("m:the-lantern-1978", 0.4, 20*time.Hour)
	expect("Continue | Resume | m:the-lantern-1978")
	if l := w.home().Lead; l.Left != "27 minutes left" {
		t.Errorf("left: %q", l.Left)
	}
	w.watch("s:ninth-floor-2020/1/1", 0.99, time.Hour)
	expect("Next episode | Play S1 E2 | s:ninth-floor-2020/1/2")
	w.ok(w.st.Follow(ctx, "sam", "t:nhl:new-york-rangers", store.Snap{}))
	expect("Your team is on | Watch | e:20261223:devils-rangers")
	w.h.line = &api.Line{State: "busy", Where: "Living room TV", Card: &api.Card{Key: "c:us:cnn", Kind: "channel", Title: "CNN"}, Join: &api.Target{Key: "c:us:cnn"}}
	expect("On in the living room | Join | c:us:cnn")
	// What is being recorded is on no screen, and the reason is still a sentence.
	w.h.line.Where, w.h.line.Use = "", model.UseRecording
	expect("Recording now | Join | c:us:cnn")
	w.h.line.Use = model.UseLive
	expect("On now | Join | c:us:cnn")
	w.h.line.Mine = true
	expect("Your team is on | Watch | e:20261223:devils-rangers")
}

// Nothing stands on Home twice, whatever somebody has under way.
func TestHomeShowsNothingTwice(t *testing.T) {
	w := newWorld(t)
	w.watch("m:the-lantern-1978", 0.4, time.Hour)
	w.watch("s:harbor-lights-2020/1/1", 0.99, 2*time.Hour)
	w.watch("s:ninth-floor-2020/1/1", 0.3, 3*time.Hour)
	for _, k := range []string{"m:the-lantern-1978", "s:ninth-floor-2020", "m:harbor-pups-at-sea-2026"} {
		w.ok(w.st.AddWatch(ctx, "sam", k, store.Snap{Title: k}))
	}
	w.h.films = []model.FilmStatus{{Source: "movie:4", Complete: true}, {Source: "movie:1", Complete: true}, {Source: "movie:5", Have: 5, Total: 9}}
	h := w.home()
	if got := row(h, "continue"); !slices.Equal(got, []string{"s:harbor-lights-2020/1/2", "s:ninth-floor-2020/1/1"}) {
		t.Errorf("continue: %v", got)
	}
	// An episode says whether its show is on the watchlist: the player's button is about the show.
	for _, c := range shelf(h, "continue").Cards {
		if want := strings.HasPrefix(c.Key, "s:ninth-floor-2020/"); c.Listed != want {
			t.Errorf("%s is on the watchlist: %v", c.Key, c.Listed)
		}
	}
	if got := row(h, "in-house"); len(got) != 1 {
		t.Errorf("in the house: %v", got)
	}
	if got := row(h, "watchlist"); !slices.Equal(got, []string{"m:harbor-pups-at-sea-2026"}) {
		t.Errorf("watchlist: %v", got)
	}
	seen := map[string]string{}
	if h.Lead != nil {
		seen[h.Lead.Card.Key] = "the lead"
	}
	for _, r := range h.Rows {
		for _, c := range r.Cards {
			key, _ := catalog.Root(c.Key)
			if at, ok := seen[key]; ok && r.ID != "favorites" {
				t.Errorf("%s is in %s and in %s", key, at, r.ID)
			}
			seen[key] = r.ID
		}
	}
	// Their own order, and a row they don't want.
	prefs, err := api.ReadPrefs(ctx, w.st, "sam")
	w.ok(err)
	prefs.HomeRows = []string{"new-films", "-tonight"}
	w.ok(w.st.SetPrefs(ctx, "sam", prefs))
	if h = w.home(); h.Rows[0].ID != "new-films" || row(h, "tonight") != nil {
		t.Errorf("rows in the order they chose: %v first", h.Rows[0].ID)
	}
}

// Where somebody is in a show, however they got there.
func TestWhatComesNext(t *testing.T) {
	const show = "s:harbor-lights-2020"
	at := func(w *world) string {
		p, err := w.b.Title(ctx, w.sam, show, copies.Ask{})
		w.ok(err)
		s := "nothing"
		if p.Resume != nil {
			s = strings.TrimPrefix(p.Resume.Key, show+"/")
			if p.Resume.Progress != nil {
				s += fmt.Sprintf(" at %.0f", p.Resume.Progress.Pos)
			}
		}
		lib, err := w.b.Library(ctx, w.sam)
		w.ok(err)
		if len(lib.Shows) > 0 {
			s += ", going on with " + lib.Shows[0].Sub
		}
		return s
	}
	mark := func(key string, seen bool) func(*world) {
		return func(w *world) { w.ok(w.st.MarkSeen(ctx, "sam", key, seen, store.Snap{})) }
	}
	watched := func(key string, part float64, ago time.Duration) func(*world) {
		return func(w *world) { w.watch(show+"/"+key, part, ago) }
	}
	for name, c := range map[string]struct {
		do   []func(*world)
		want string
	}{
		"never watched":           {nil, "1/1"},
		"in the middle":           {[]func(*world){watched("1/2", 0.5, time.Hour)}, "1/2 at 1350, going on with S1 E2, Part 2 of 1"},
		"finished one":            {[]func(*world){watched("1/2", 0.95, time.Hour)}, "1/3, going on with S1 E3, Part 3 of 1"},
		"across seasons":          {[]func(*world){watched("1/1", 0.95, 3*time.Hour), watched("1/2", 0.95, 2*time.Hour), watched("1/3", 0.95, time.Hour)}, "2/1, going on with S2 E1, Part 1 of 2"},
		"the newest place counts": {[]func(*world){watched("2/1", 0.5, 9*time.Hour), watched("1/2", 0.5, time.Hour)}, "1/2 at 1350, going on with S1 E2, Part 2 of 1"},
		"skips what was seen":     {[]func(*world){watched("1/1", 0.95, time.Hour), mark(show+"/1/2", true)}, "1/3, going on with S1 E3, Part 3 of 1"},
		"marked up to here":       {[]func(*world){mark(show+"/1/1", true), mark(show+"/1/2", true)}, "1/3, going on with S1 E3, Part 3 of 1"},
		"all of it seen":          {[]func(*world){mark(show, true)}, "1/1"},
		"the last one finished":   {[]func(*world){mark(show, true), watched("2/2", 0.95, 0)}, "1/1"},
		"taken off Continue":      {[]func(*world){watched("1/1", 0.95, time.Hour), func(w *world) { w.ok(w.st.RemoveProgress(ctx, "sam", show+"/1/2")) }}, "1/2"},
		"back at its very start":  {[]func(*world){watched("1/1", 0.0002, time.Hour)}, "1/1"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.at = time.Now() // marks are stamped with the clock
			for _, do := range c.do {
				do(w)
			}
			if got := at(w); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestGamesByTheHour(t *testing.T) {
	w := newWorld(t)
	w.ok(w.st.Follow(ctx, "sam", "t:nhl:buffalo-sabres", store.Snap{}))
	say := func(when, sport string) string {
		e, err := w.b.Events(ctx, w.sam, when, sport, "")
		w.ok(err)
		s := fmt.Sprintf("%d/%d/%d", e.Counts.Now, e.Counts.Today, e.Counts.Week)
		for _, x := range e.Events {
			s += " " + strings.SplitN(x.Key, ":", 3)[2] + "=" + x.State
		}
		return s
	}
	for _, c := range []struct {
		at          time.Time
		when, sport string
		want        string
	}{
		{evening, "now", "", "2/3/4 devils-rangers=live nfl-total-access=live"},
		{evening, "today", "", "2/3/4 bruins-sabres=soon devils-rangers=live nfl-total-access=live"},
		{evening, "today", "hockey", "2/3/4 bruins-sabres=soon devils-rangers=live"},
		{evening, "week", "", "2/3/4 bruins-sabres=soon devils-rangers=live nfl-total-access=live ducks-kings=later"},
		{evening.Add(-5 * time.Hour), "now", "", "0/3/4"},
		{evening.Add(2 * time.Hour), "today", "hockey", "2/2/3 bruins-sabres=live devils-rangers=live"},
		{evening.Add(6 * time.Hour), "today", "", "0/0/1"},
		{time.Date(2026, 12, 24, 1, 0, 0, 0, evening.Location()), "today", "", "0/0/1"}, // one in the morning is still last night
	} {
		w.at = c.at
		if got := say(c.when, c.sport); got != c.want {
			t.Errorf("%s %s at %s: %s, want %s", c.when, c.sport, c.at.Format("Mon 15:04"), got, c.want)
		}
	}
	if _, err := w.b.Events(ctx, w.sam, "someday", "", ""); err == nil {
		t.Error("a tab that does not exist")
	}
}

func TestTheGuideWindow(t *testing.T) {
	w := newWorld(t)
	rows := func(ask GuideAsk) string {
		g, err := w.b.Guide(ctx, w.sam, ask)
		if err != nil {
			return err.Error()
		}
		s := fmt.Sprint(g.Total)
		for i, c := range g.Channels {
			s += " " + c.Key[5:]
			for _, p := range g.Rows[i] {
				s += "/" + p.Title
			}
		}
		return s
	}
	for _, c := range []struct {
		ask  GuideAsk
		want string
	}{
		{GuideAsk{}, "4 kgw/The Lantern cnn/Evening Watch/Late Watch espn disney-channel/Harbor Pups"},
		{GuideAsk{Offset: 1, Limit: 1, Hours: 0.5}, "4 cnn/Evening Watch"},
		{GuideAsk{Offset: 99}, "4"},
		{GuideAsk{Words: "late watch"}, "1 cnn/Evening Watch/Late Watch"},
		{GuideAsk{Words: "late", From: evening.Add(3 * time.Hour).Unix()}, "0"},
		{GuideAsk{Words: "kgw"}, "1 kgw/The Lantern"},
		{GuideAsk{Scope: "group:USA | ESPN PLUS", Limit: 1}, "4 espn-plus-1/Devils at Rangers"},
		{GuideAsk{Scope: "nowhere"}, "api: not_found"},
	} {
		if got := rows(c.ask); got != c.want {
			t.Errorf("%+v:\n got %s\nwant %s", c.ask, got, c.want)
		}
	}
	w.ok(w.st.Hide(ctx, "sam", "c:us:espn", store.Snap{}))
	w.ok(w.st.Hide(ctx, "sam", "group:USA | NEWS", store.Snap{}))
	if got := rows(GuideAsk{Hours: 0.5}); got != "2 kgw disney-channel/Harbor Pups" {
		t.Errorf("after hiding: %s", got)
	}
	if got := rows(GuideAsk{Scope: "hidden", Hours: 0.5}); got != "2 cnn/Evening Watch espn" {
		t.Errorf("hidden: %s", got)
	}
	// Search still finds a hidden channel when everything is asked for (T5).
	for all, want := range map[bool]bool{false: false, true: true} {
		r, err := w.b.Search(ctx, w.sam, "espn", all)
		w.ok(err)
		found := slices.ContainsFunc(r.Groups, func(g api.ResultGroup) bool {
			return slices.ContainsFunc(g.Cards, func(c api.Card) bool { return c.Key == "c:us:espn" })
		})
		if found != want {
			t.Errorf("all=%v: hidden channel found %v", all, found)
		}
	}
}

// What a button offers depends on the hour, the archive, the reel and what is
// planned already.
func TestProgramActions(t *testing.T) {
	w := newWorld(t)
	acts := func(channel string, start time.Time) string {
		p, err := w.b.Program(ctx, w.sam, channel, start.Unix())
		w.ok(err)
		var s []string
		for _, a := range p.Actions {
			s = append(s, a.ID)
		}
		return strings.Join(s, " ")
	}
	on, next, film := w.at.Add(-30*time.Minute), w.at.Add(30*time.Minute), w.at.Add(2*time.Hour)
	expect := func(got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	expect(acts("c:us:cnn", on), "watch start-over record record-series")
	expect(acts("c:us:disney-channel", w.at.Add(-10*time.Minute)), "watch record record-series")
	w.h.reel["c:us:disney-channel"] = []model.Stretch{{From: w.at.Add(-time.Hour), To: w.at}}
	expect(acts("c:us:disney-channel", w.at.Add(-10*time.Minute)), "watch start-over record record-series")
	expect(acts("c:us:cnn", next), "record record-series remind")
	w.ok(w.st.SetReminder(ctx, store.Reminder{Profile: "sam", Key: fmt.Sprintf("c:us:cnn@%d", next.Unix()), Channel: "c:us:cnn", Title: "Late Watch", Start: next.Unix()}))
	w.h.recs = []api.Recording{{ID: 4, Card: api.Card{Key: "r:4"}, Channel: "c:us:cnn", Start: next.Unix(), Stop: next.Add(time.Hour).Unix(), State: "scheduled", Series: 2}}
	expect(acts("c:us:cnn", next), "cancel-record cancel-remind")
	w.at = w.at.Add(3 * time.Hour)
	expect(acts("c:us:cnn", next), "catchup")
	expect(acts("c:us:disney-channel", evening.Add(-10*time.Minute)), "catchup") // the reel still has it
	clear(w.h.reel)
	expect(acts("c:us:disney-channel", evening.Add(-10*time.Minute)), "")
	w.at = evening
	p, err := w.b.Program(ctx, w.sam, "c:us:kgw", film.Unix())
	w.ok(err)
	if p.Title == nil || p.Title.Key != "m:the-lantern-1978" || p.Desc != "About The Lantern." {
		t.Errorf("in the library: %+v", p.Title)
	}
	page, err := w.b.Title(ctx, w.sam, "m:the-lantern-1978", copies.Ask{})
	w.ok(err)
	if len(page.OnTV) != 1 || page.OnTV[0].Starts != film.Unix() || page.OnTV[0].Sub != "NBC 8 Portland" {
		t.Errorf("on TV: %+v", page.OnTV)
	}
}

func TestCopiesInPlainWords(t *testing.T) {
	w := newWorld(t)
	const lantern = "m:the-lantern-1978"
	see := func(ask copies.Ask) *api.TitlePage {
		p, err := w.b.Title(ctx, w.sam, lantern, ask)
		w.ok(err)
		return p
	}
	p := see(copies.Ask{})
	if len(p.Copies) != 2 || p.Copies[0].Label != "English" || p.Copies[0].Spec != "" || !p.Copies[0].Best || p.Copies[0].Facts != nil || p.Copies[1].Label != "French" {
		t.Errorf("before anybody looked: %+v", p.Copies)
	}
	w.b.cat.Learn(ctx, "movie:1", model.Facts{From: model.FromProvider, Video: "hevc", Depth: 10, Width: 3840, Height: 1600, Range: model.RangeHDR10, Audio: []model.Sound{{Codec: "ac3", Channels: 6, Lang: "en"}}})
	w.h.films = []model.FilmStatus{{Source: "movie:2", Complete: true}}
	p = see(copies.Ask{Caps: copies.Screen{MSE: true}})
	if p.Line != "4K HDR, 5.1" || p.Copies[0].Way != "changed" || p.Copies[0].Here != "Converted to 1080p without HDR" || p.Copies[0].Why == "" || !p.Copies[1].InHouse {
		t.Errorf("on a screen without HEVC: %q %+v", p.Line, p.Copies)
	}
	if c := p.Card; !slices.Equal(c.Badges, []string{"4K", "HDR"}) {
		t.Errorf("marks %v", c.Badges)
	}
	page, err := w.b.Wall(ctx, w.sam, WallAsk{Kind: model.Film, HDR: true})
	w.ok(err)
	if page.Total != 1 || page.Cards[0].Key != lantern || page.Known != 1 || page.Of < 2 {
		t.Errorf("films in HDR: %d of %d, known %d", page.Total, page.Of, page.Known)
	}
	for q, want := range map[string]int{"lantern hdr": 1, "hdr": 1, "5.1 lantern": 1, "4k hdr": 1, "harbor hdr": 0} {
		r, err := w.b.Search(ctx, w.sam, q, false)
		w.ok(err)
		n := 0
		for _, g := range r.Groups {
			n += len(g.Cards)
		}
		if n != want {
			t.Errorf("%q finds %d, want %d", q, n, want)
		}
	}
	// A choice stays, and only for the one who made it.
	w.ok(w.b.Pick(ctx, w.sam, lantern, "movie:2"))
	if p = see(copies.Ask{}); p.Copies[0].Source != "movie:2" || !p.Copies[0].Picked {
		t.Errorf("after choosing: %+v", p.Copies[0])
	}
	if err := w.b.Pick(ctx, w.sam, lantern, "movie:99"); err == nil {
		t.Error("a copy of something else was accepted")
	}
	w.ok(w.b.Pick(ctx, w.sam, lantern, ""))
	if p = see(copies.Ask{}); p.Copies[0].Source != "movie:1" {
		t.Errorf("after going back: %+v", p.Copies[0])
	}
}

// shelf finds a row by its id.
func shelf(h *api.Home, id string) *api.Row {
	for i := range h.Rows {
		if h.Rows[i].ID == id {
			return &h.Rows[i]
		}
	}
	return nil
}

func TestVerdictsAndGenresLeftOut(t *testing.T) {
	w := newWorld(t)
	home := func() *api.Home {
		h, err := w.b.Home(ctx, w.sam)
		w.ok(err)
		return h
	}
	on := func(h *api.Home, key string) bool {
		return slices.ContainsFunc(h.Rows, func(r api.Row) bool {
			return slices.ContainsFunc(r.Cards, func(c api.Card) bool { return c.Key == key })
		})
	}
	if !home().Ask {
		t.Error("nothing is known, and Home does not ask")
	}
	if shelf(home(), "picked") != nil {
		t.Error("picks for somebody nobody knows anything about")
	}
	key := shelf(home(), "new-films").Cards[0].Key
	w.ok(w.st.Judge(ctx, "sam", key, true, store.Snap{Title: "x"}))
	if on(home(), key) {
		t.Errorf("%s is not for them and still on Home", key)
	}
	taste, err := w.b.Taste(ctx, w.sam)
	w.ok(err)
	if len(taste.Less) != 1 || taste.Less[0].Key != key || taste.Less[0].Taste != "less" {
		t.Errorf("their verdicts: %+v", taste.Less)
	}
	page, err := w.b.Title(ctx, w.sam, key, copies.Ask{})
	w.ok(err)
	if page.Card.Taste != "less" {
		t.Error("the page of a title does not say what they said about it")
	}
	w.ok(w.st.Unjudge(ctx, "sam", key))
	if !on(home(), key) {
		t.Error("taken back, and it did not come back")
	}
	for i := range 5 {
		w.ok(w.st.Judge(ctx, "sam", fmt.Sprintf("m:bridge-of-oslo-%d-2026", 100+i), false, store.Snap{}))
	}
	picked := shelf(home(), "picked")
	if home().Ask {
		t.Error("five verdicts, and Home still asks what they like")
	}
	if picked == nil || picked.Title != "Picked for Sam" {
		t.Fatalf("five verdicts and no picks: %+v", picked)
	}
	w.ok(w.st.SetPrefs(ctx, "sam", map[string]any{"without": []string{"drama"}}))
	if h := home(); shelf(h, "picked") != nil || shelf(h, "genre-drama") != nil {
		t.Error("dramas are left out and there is a shelf of them")
	}
}

// A game's mark says what became of its recording: one that lost its time to another is not promised.
func TestAGameSaysWhatBecameOfItsRecording(t *testing.T) {
	w := newWorld(t)
	game := func() api.EventCard {
		e, err := w.b.Events(ctx, w.sam, "today", "hockey", "")
		w.ok(err)
		for _, x := range e.Events {
			if strings.Contains(x.Key, "bruins-sabres") {
				return x
			}
		}
		t.Fatalf("no game: %+v", e.Events)
		return api.EventCard{}
	}
	if g := game(); g.Record || g.RecordState != "" {
		t.Fatalf("nothing is recorded: %v %q", g.Record, g.RecordState)
	}
	begins, ends := game().Begins, game().Ends
	for _, c := range []struct {
		state, clash string
		since        int64
		want         string
	}{
		{state: "scheduled", want: "scheduled"},
		{state: "scheduled", clash: "Overlaps Late Watch at 8:30 PM", want: "conflict"},
		{state: "waiting", want: "waiting"},
		{state: "recording", want: "waiting"}, // nothing of it is coming in yet
		{state: "recording", since: begins, want: "recording"},
	} {
		title := game().Title
		w.h.recs = []api.Recording{{Card: api.Card{Title: title}, Start: begins, Stop: ends, State: c.state, Clash: c.clash, Since: c.since}}
		if g := game(); !g.Record || g.RecordState != c.want {
			t.Errorf("%s %q %d: %v %q, want %q", c.state, c.clash, c.since, g.Record, g.RecordState, c.want)
		}
	}
}

// Two games on one channel, one after the other: the recording of the first runs into the second, and is not its own.
func TestAGameIsNotMarkedByItsNeighborsRecording(t *testing.T) {
	w := newWorld(t, func(e *catalogtest.Engine) {
		e.Channel("USA | ESPN PLUS", "US - ESPN+ 006 : HOCKEY – OTTERS @ HERONS", 0)
	})
	var all []api.EventCard
	for _, when := range []string{"today", "week"} {
		e, err := w.b.Events(ctx, w.sam, when, "", "")
		w.ok(err)
		all = append(all, e.Events...)
	}
	i := slices.IndexFunc(all, func(e api.EventCard) bool { return e.Begins > 0 })
	j := slices.IndexFunc(all, func(e api.EventCard) bool { return i >= 0 && e.Begins > 0 && e.Key != all[i].Key })
	if j < 0 {
		t.Fatalf("the test needs two games with a time: %+v", all)
	}
	mine, other := all[i], all[j]
	marked := func(event string) bool {
		w.h.recs = []api.Recording{{Event: event, Channel: mine.Feeds[0].Channel, Card: api.Card{Title: mine.Title}, Start: mine.Begins, Stop: mine.Ends, State: "scheduled"}}
		for _, when := range []string{"today", "week"} {
			e, err := w.b.Events(ctx, w.sam, when, "", "")
			w.ok(err)
			for _, x := range e.Events {
				if x.Key == mine.Key {
					return x.Record
				}
			}
		}
		t.Fatal("the game is gone")
		return false
	}
	if marked(other.Key) {
		t.Error("marked by the recording of another game")
	}
	for _, event := range []string{"", mine.Key, "e:20200101:called-otherwise-then"} {
		if !marked(event) {
			t.Errorf("not marked by its own, which says %q", event)
		}
	}
}

// Nothing but the game itself says that the recording of one without a time is its own: the hours are those of whoever asked.
func TestAGameWithNoTimeKnowsItsRecording(t *testing.T) {
	w := newWorld(t, func(e *catalogtest.Engine) {
		e.Channel("USA | ESPN PLUS", "US - ESPN+ 005 : HOCKEY – OTTERS @ HERONS", 0)
	})
	game := func() api.EventCard {
		e, err := w.b.Events(ctx, w.sam, "undated", "", "")
		w.ok(err)
		for _, x := range e.Events {
			if strings.Contains(x.Key, "otters") {
				return x
			}
		}
		t.Fatalf("no game: %+v", e.Events)
		return api.EventCard{}
	}
	g, now := game(), w.at.Unix()
	if g.Begins != 0 || g.Record {
		t.Fatalf("%+v", g)
	}
	w.h.recs = []api.Recording{{Event: "e:another", Channel: g.Feeds[0].Channel, Card: api.Card{Title: g.Title}, Start: now, Stop: now + 3600, State: "scheduled"}}
	if game().Record {
		t.Error("marked by the recording of another game")
	}
	w.h.recs[0].Event = g.Key
	if x := game(); !x.Record || x.RecordState != "scheduled" {
		t.Errorf("its own recording: %v %q", x.Record, x.RecordState)
	}
}

// A stretch booked by hand is not the program around it: the sheet goes on offering "Record" and names what a cancel would
// take away, so does a booking of more than the program, and a game is not marked by it.
func TestAStretchIsNotTheProgram(t *testing.T) {
	w := newWorld(t)
	next := w.at.Add(30 * time.Minute)
	p, err := w.b.Program(ctx, w.sam, "c:us:cnn", next.Unix())
	w.ok(err)
	start, stop := p.Program.Start, p.Program.Stop
	book := func(title string, from, to int64, state string, of ...bool) []api.Action {
		w.h.recs = []api.Recording{{ID: 4, Card: api.Card{Key: "r:4", Title: title}, Channel: "c:us:cnn", Start: from, Stop: to, State: state, OfProgram: len(of) > 0}}
		p, err := w.b.Program(ctx, w.sam, "c:us:cnn", next.Unix())
		w.ok(err)
		return slices.DeleteFunc(p.Actions, func(a api.Action) bool { return !strings.HasSuffix(a.ID, "record") })
	}
	words := func(all []api.Action) string {
		var s []string
		for _, a := range all {
			s = append(s, strings.TrimSpace(a.Label+" "+a.Note))
		}
		return strings.Join(s, ", ")
	}
	clock := func(t int64) string { return time.Unix(t, 0).In(evening.Location()).Format("3:04") }
	half := func(t int64) string { return time.Unix(t, 0).In(evening.Location()).Format("PM") }
	at := func(from, to int64) string {
		if half(from) == half(to) {
			return clock(from) + " to " + clock(to) + " " + half(to)
		}
		return clock(from) + " " + half(from) + " to " + clock(to) + " " + half(to)
	}
	for name, c := range map[string]struct {
		got  []api.Action
		want string
	}{
		"its own":               {book(p.Program.Title, start, stop, "scheduled"), "Cancel recording"},
		"its end by hand":       {book("Last bit", stop-300, stop, "scheduled"), "Record, Cancel “Last bit” " + at(stop-300, stop)},
		"its end, running":      {book("Last bit", stop-300, stop, "recording"), "Record, Stop and delete “Last bit” " + at(stop-300, stop)},
		"more than it, by hand": {book("All night", start-3600, stop+3600, "scheduled"), "Cancel “All night” " + at(start-3600, stop+3600)},
		"the program before it": {book("Before", start-3600, start, "scheduled"), "Record"},
		// Hours somebody chose are a stretch of it, whatever they are called; "Record" pressed late is its own.
		"its end by hand, named after it": {book(p.Program.Title, stop-300, stop, "scheduled"), "Record, Cancel “" + p.Program.Title + "” " + at(stop-300, stop)},
		"asked for as it, begun late":     {book(p.Program.Title, stop-300, stop, "scheduled", true), "Cancel recording"},
	} {
		if got := words(c.got); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestAGameIsNotMarkedByAStretchOfIt(t *testing.T) {
	w := newWorld(t)
	game := func() api.EventCard {
		e, err := w.b.Events(ctx, w.sam, "today", "hockey", "")
		w.ok(err)
		i := slices.IndexFunc(e.Events, func(x api.EventCard) bool { return strings.Contains(x.Key, "bruins-sabres") })
		if i < 0 {
			t.Fatalf("no game: %+v", e.Events)
		}
		return e.Events[i]
	}
	g := game()
	w.h.recs = []api.Recording{{Channel: g.Feeds[0].Channel, Card: api.Card{Title: "Last fifteen minutes"}, Start: g.Ends - 900, Stop: g.Ends, State: "scheduled"}}
	if x := game(); x.Record || x.RecordState != "" {
		t.Errorf("a stretch of it: %v %q", x.Record, x.RecordState)
	}
	late := api.Recording{Channel: g.Feeds[0].Channel, Card: api.Card{Title: g.Title}, Start: g.Ends - 900, Stop: g.Ends, State: "scheduled"}
	w.h.recs = []api.Recording{late}
	if x := game(); x.Record {
		t.Error("hours somebody chose and named after the game keep only those")
	}
	late.OfProgram = true
	w.h.recs = []api.Recording{late}
	if x := game(); !x.Record {
		t.Error("asked for as the program of that name, it is the game's also where it began late")
	}
	w.h.recs = []api.Recording{{Channel: g.Feeds[0].Channel, Card: api.Card{Title: "All evening"}, Start: g.Begins - 900, Stop: g.Ends + 900, State: "scheduled"}}
	if x := game(); !x.Record {
		t.Error("a booking around it keeps it")
	}
}

// What was recorded of a stretch is not played as the program: from history the archive or nothing is.
func TestAStretchDoesNotReplayAsTheProgram(t *testing.T) {
	w := newWorld(t)
	begun := w.at.Add(-30 * time.Minute)
	p, err := w.b.Program(ctx, w.sam, "c:us:disney-channel", w.at.Add(-10*time.Minute).Unix())
	w.ok(err)
	start, stop := p.Program.Start, p.Program.Stop
	w.at = w.at.Add(24 * time.Hour)
	row := store.Watched{Key: "c:us:disney-channel", At: begun.Add(20 * time.Minute).Unix()}
	row.Secs = float64(row.At - start)
	replay := func(title string, from, to int64) api.Replay {
		w.h.recs = []api.Recording{{ID: 4, Card: api.Card{Key: "r:4", Title: title, Play: &api.Target{Key: "r:4"}}, Channel: "c:us:disney-channel", Start: from, Stop: to, State: "done"}}
		out, err := w.b.Replays(ctx, w.sam, []store.Watched{row})
		w.ok(err)
		return out[0]
	}
	if r := replay("Its last two thirds", stop-(stop-start)*2/3, stop); r.Playable {
		t.Errorf("a stretch of it: %+v", r)
	}
	if r := replay(p.Program.Title, start, stop-(stop-start)/3); !r.Playable {
		t.Error("its own recording, stopped early, is what there is of it")
	}
	if r := replay(p.Program.Title, stop-(stop-start)/3, stop); r.Playable {
		t.Errorf("its last third by hand, named after it: %+v", r)
	}
}
