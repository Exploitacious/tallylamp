package store

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

var ctx = context.Background()

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }
func (c *clock) advance(d time.Duration) time.Time {
	c.t = c.t.Add(d)
	return c.t
}
func ok(t *testing.T, err error) { t.Helper(); must(t, err == nil, "unexpected error: %v", err) }
func got[T any](v T, err error) func(*testing.T) T {
	return func(t *testing.T) T { t.Helper(); ok(t, err); return v }
}
func must(t *testing.T, cond bool, format string, args ...any) {
	t.Helper()
	if !cond {
		t.Fatalf(format, args...)
	}
}

func open(t *testing.T) (*Store, *clock) {
	t.Helper()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "lamp.db"))
	ok(t, err)
	t.Cleanup(func() { ok(t, s.Close()) })
	c := &clock{time.Unix(1_800_000_000, 0)}
	s.now = c.now
	ok(t, s.Setup(ctx, "hash", Profile{ID: "sam", Name: "Sam", Kind: Adult, Color: "news"}, Source{URL: "http://engine", Username: "u", Password: "p"}))
	return s, c
}

func keys(items []Item) []string {
	var out []string
	for _, i := range items {
		out = append(out, i.Key)
	}
	return out
}

func TestMigrationsFromEmptyThenReopenAndRefuseNewer(t *testing.T) {
	path := filepath.Join(t.TempDir(), "with space?#100%", "x.db")
	ok(t, os.MkdirAll(filepath.Dir(path), 0o700))
	s, err := Open(ctx, path)
	ok(t, err)
	var mode string
	ok(t, s.w.QueryRow("PRAGMA journal_mode").Scan(&mode))
	must(t, mode == "wal", "journal mode %q", mode)
	ok(t, s.SetSetting(ctx, "house", map[string]int{"reelHours": 6}))
	// The reader pool must not be able to write.
	_, err = s.r.Exec("DELETE FROM settings")
	must(t, err != nil, "the read pool accepted a write")
	ok(t, s.Close())

	info, err := os.Stat(path)
	ok(t, err)
	must(t, info.Mode().Perm() == 0o600, "database mode %v", info.Mode().Perm())
	must(t, info.Size() > 0, "SQLite wrote to some other file than the one asked for")

	s, err = Open(ctx, path)
	ok(t, err)
	var house map[string]int
	found, err := s.Setting(ctx, "house", &house)
	ok(t, err)
	must(t, found && house["reelHours"] == 6, "setting lost across reopen: %v", house)
	_, err = s.w.Exec("PRAGMA user_version = 99")
	ok(t, err)
	ok(t, s.Close())

	_, err = Open(ctx, path)
	must(t, err != nil && strings.Contains(err.Error(), "newer"), "a newer schema was opened: %v", err)
}

func TestSetupOnce(t *testing.T) {
	s, _ := open(t)
	err := s.Setup(ctx, "other", Profile{ID: "x", Name: "X", Kind: Adult, Color: "news"}, Source{URL: "http://other"})
	must(t, errors.Is(err, ErrAlreadySetUp), "second setup: %v", err)
	src, found, err := s.Source(ctx)
	ok(t, err)
	must(t, found && src.URL == "http://engine", "the second setup changed the source: %+v", src)
}

func TestFavoriteOrder(t *testing.T) {
	s, _ := open(t)
	for _, k := range []string{"c:us:a", "c:us:b", "c:us:c", "c:us:d"} {
		ok(t, s.AddFavorite(ctx, "sam", k, Snap{Title: k}))
	}
	ok(t, s.AddFavorite(ctx, "sam", "c:us:a", Snap{})) // again: keeps place and title
	// A stale screen orders only what it knows and names a key that is gone.
	ok(t, s.OrderFavorites(ctx, "sam", []string{"c:us:c", "c:us:gone", "c:us:a"}))
	items := got(s.Favorites(ctx, "sam"))(t)
	want := []string{"c:us:c", "c:us:a", "c:us:b", "c:us:d"}
	must(t, slices.Equal(keys(items), want), "order %v", keys(items))
	must(t, items[1].Snap.Title == "c:us:a", "an empty snapshot replaced the title: %+v", items[1])
	ok(t, s.AddFavorite(ctx, "sam", "c:us:e", Snap{}))
	must(t, keys(got(s.Favorites(ctx, "sam"))(t))[4] == "c:us:e", "a new favorite goes last")
}

// place saves a place somebody has just chosen on a screen.
func place(s *Store, t *testing.T, key, screen string, pos float64, at time.Time) Saved {
	t.Helper()
	return got(s.SaveProgress(ctx, "sam", Progress{Key: key, Pos: pos, Dur: 3600, Screen: screen, Place: screen, Updated: at, Acted: at, Fresh: true, Snap: Snap{Title: "Dune"}}))(t)
}

// goesOn is a screen that reports where it is, where the last thing done on purpose was at acted.
func goesOn(s *Store, t *testing.T, key, screen string, pos float64, at, acted time.Time) Saved {
	t.Helper()
	return got(s.SaveProgress(ctx, "sam", Progress{Key: key, Pos: pos, Screen: screen, Place: screen, Updated: at, Acted: acted}))(t)
}

func pos(t *testing.T, s *Store, key string) float64 {
	t.Helper()
	return got(s.Progress(ctx, "sam", key))(t).Pos
}

// T2: a place is never lost.
func TestProgressRules(t *testing.T) {
	s, c := open(t)
	const k = "m:dune-2021"

	ipad := c.now()
	must(t, place(s, t, k, "ipad", 600, ipad).Saved, "first write ignored")
	must(t, !place(s, t, k, "tv", 100, c.now().Add(-time.Second)).Saved, "an older write was taken")
	must(t, pos(t, s, k) == 600, "older write moved the place")

	// Somebody goes on at the TV. The iPad that was left behind reports in, moves, and is closed.
	c.advance(time.Minute)
	tv := c.now()
	must(t, place(s, t, k, "tv", 1500, tv).Saved, "the other screen's write was lost")
	c.advance(5 * time.Second)
	for _, at := range []float64{600, 605} {
		got := goesOn(s, t, k, "ipad", at, c.now(), ipad)
		must(t, !got.Saved && got.Later, "a screen nobody touched moved the place: %+v", got)
	}
	must(t, pos(t, s, k) == 1500, "place moved to %v", pos(t, s, k))
	must(t, goesOn(s, t, k, "tv", 1505, c.now(), tv).Saved, "the TV cannot go on")
	// Once somebody does something there, it counts again.
	c.advance(time.Second)
	must(t, place(s, t, k, "ipad", 610, c.now()).Saved, "a rewind on the iPad was ignored")

	// Opening and closing at once keeps the place; going back to the start on purpose does not.
	c.advance(time.Minute)
	must(t, !place(s, t, k, "phone", 4, c.now()).Saved, "a 4 s start replaced a real place")
	must(t, pos(t, s, k) == 610, "place lost: %v", pos(t, s, k))
	got(s.SaveProgress(ctx, "sam", Progress{Key: k, Pos: 19, Screen: "phone", Updated: c.now(), Acted: c.now(), Meant: true}))(t)
	p := got(s.Progress(ctx, "sam", k))(t)
	must(t, p.Pos == 19 && p.Holds(), "a place near the start that was chosen: %+v", p)
	// An unknown duration later must not erase the known one.
	must(t, p.Dur == 3600 && p.Snap.Title == "Dune", "duration or title lost: %+v", p)

	// The credits: counted as watched, off Continue, and a rewatch may restart.
	end := Progress{Key: k, Pos: 3400, Dur: 3600, Finished: true, Screen: "tv", Updated: c.now().Add(time.Second), Acted: c.now().Add(time.Second)}
	saved := got(s.SaveProgress(ctx, "sam", end))(t)
	must(t, saved.Saved && saved.Finished, "not counted as watched: %+v", saved)
	must(t, len(got(s.Continue(ctx, "sam", 10))(t)) == 0, "a finished film is still on Continue")
	must(t, got(s.SeenMarks(ctx, "sam"))(t).Seen(k, time.Time{}), "finished film is not marked watched")
	c.advance(time.Hour)
	must(t, place(s, t, k, "tv", 10, c.now()).Saved, "a rewatch from the start was refused")

	_, err := s.SaveProgress(ctx, "sam", Progress{Key: k, Pos: -1, Dur: 100})
	must(t, err != nil, "accepted position -1")
}

func TestWayBackToAFormerPlace(t *testing.T) {
	s, c := open(t)
	const k = "m:dune-2021"
	before := func() float64 {
		at, err := s.Before(ctx, "sam", k)
		if errors.Is(err, ErrNotFound) {
			return -1
		}
		ok(t, err)
		return at.Pos
	}
	place(s, t, k, "sofa", 1500, c.now())
	must(t, before() == -1, "a way back to nowhere")
	c.advance(time.Hour)
	place(s, t, k, "desk", 1530, c.now())
	must(t, before() == -1, "half a minute is not a long way")

	// Another screen takes it far away; then one act on the same screen does.
	c.advance(time.Hour)
	phone := c.now()
	place(s, t, k, "phone", 100, phone)
	must(t, before() == 1530, "back to %v", before())
	at := got(s.Before(ctx, "sam", k))(t)
	must(t, at.Place == "desk" && at.At.Equal(phone.Add(-time.Hour)), "where that was: %+v", at)
	goesOn(s, t, k, "phone", 100+9*60, c.advance(9*time.Minute), phone)
	must(t, before() == 1530, "gone after nine minutes")
	goesOn(s, t, k, "phone", 100+11*60, c.advance(2*time.Minute), phone)
	must(t, before() == -1, "offered to somebody who has settled")
	got(s.SaveProgress(ctx, "sam", Progress{Key: k, Pos: 3590, Dur: 3600, Finished: true, Screen: "phone", Updated: c.now(), Acted: c.now(),
		Left: &Spot{Pos: 760, Dur: 3600, Place: "phone", At: c.now()}}))(t)
	must(t, before() == 760, "the end by accident: back to %v", before())

	// A screen that could not save where it was.
	c.advance(time.Minute)
	ok(t, s.Leave(ctx, "sam", k, Spot{Pos: 2000, Dur: 3600, Place: "sofa", At: c.now()}))
	must(t, before() == 2000, "back to %v", before())
	for i := range 9 {
		ok(t, s.Leave(ctx, "sam", k, Spot{Pos: float64(500 * i), Dur: 9000, At: c.advance(time.Second)}))
	}
	var n int
	ok(t, s.r.QueryRow("SELECT count(*) FROM places").Scan(&n))
	must(t, n == spotsKept, "%d kept", n)

	// Marked as watched by accident: one press away. Removed on purpose: gone.
	place(s, t, k, "desk", 1200, c.advance(time.Hour))
	c.advance(time.Second)
	ok(t, s.MarkSeen(ctx, "sam", k, true, Snap{}))
	must(t, before() == 1200, "back to %v", before())
	ok(t, s.RemoveProgress(ctx, "sam", k))
	must(t, before() == -1, "a removed title remembers")
}

func TestContinueIsNewestFirstAndRemovable(t *testing.T) {
	s, c := open(t)
	for _, k := range []string{"m:a", "s:show-2000/1/1", "s:show-2000/1/2"} {
		c.advance(time.Minute)
		place(s, t, k, "tv", 100, c.now())
	}
	place(s, t, "m:barely", "tv", 0.5, c.now())
	list := got(s.Continue(ctx, "sam", 10))(t)
	must(t, len(list) == 3 && list[0].Key == "s:show-2000/1/2" && list[2].Key == "m:a", "order: %+v", list)
	byKey := got(s.ProgressOf(ctx, "sam", []string{"m:a", "m:none"}))(t)
	must(t, len(byKey) == 1 && byKey["m:a"].Pos == 100, "ProgressOf: %+v", byKey)
	ok(t, s.RemoveProgress(ctx, "sam", "s:show-2000")) // the whole show
	must(t, len(got(s.Continue(ctx, "sam", 10))(t)) == 1, "removing a show left episodes")
	must(t, len(got(s.Recent(ctx, "sam", 10))(t)) == 2 && len(got(s.ProgressUnder(ctx, "sam", "s:show-2000"))(t)) == 0, "a removed show is still somewhere")
	// A screen that was left open must not bring a removed place back.
	must(t, !goesOn(s, t, "s:show-2000/1/2", "tv", 160, c.now().Add(time.Second), c.now().Add(-time.Minute)).Saved, "a removed place came back")
}

func TestSeenMarksNarrowestWinsAndNewEpisodesStayNew(t *testing.T) {
	s, c := open(t)
	old, later := c.now().Add(-time.Hour), c.now().Add(time.Hour)
	ok(t, s.MarkSeen(ctx, "sam", "s:x/1/1", false, Snap{}))
	place(s, t, "s:x/1/2", "tv", 100, c.now())
	ok(t, s.MarkSeen(ctx, "sam", "s:x", true, Snap{}))
	must(t, len(got(s.Continue(ctx, "sam", 10))(t)) == 0, "watched show still on Continue")
	m := got(s.SeenMarks(ctx, "sam"))(t)
	must(t, m.Seen("s:x/1/1", old) && m.Seen("s:x/2/9", old), "show mark does not cover its episodes")
	must(t, !m.Seen("s:x/3/1", later), "an episode that arrived later counts as watched")
	ok(t, s.MarkSeen(ctx, "sam", "s:x/1/1", false, Snap{}))
	ok(t, s.MarkSeen(ctx, "sam", "s:x/2", false, Snap{}))
	m = got(s.SeenMarks(ctx, "sam"))(t)
	must(t, !m.Seen("s:x/1/1", old) && !m.Seen("s:x/2/9", old) && m.Seen("s:x/1/2", old), "narrow marks do not win: %v", m)
}

// Taking the mark off a show starts it over; on one episode it says nothing about its place.
func TestStartingAShowOver(t *testing.T) {
	s, c := open(t)
	place(s, t, "s:x/1/5", "tv", 400, c.now())
	place(s, t, "s:x/2/1", "tv", 200, c.now())
	ok(t, s.MarkSeen(ctx, "sam", "s:x/1/5", false, Snap{}))
	must(t, len(got(s.Continue(ctx, "sam", 10))(t)) > 0, "the place of one episode went with its mark")
	ok(t, s.MarkSeen(ctx, "sam", "s:x/2", false, Snap{}))
	left := got(s.ProgressUnder(ctx, "sam", "s:x"))(t)
	must(t, len(left) == 1 && left[0].Key == "s:x/1/5", "a season started over: %+v", left)
	ok(t, s.MarkSeen(ctx, "sam", "s:x", false, Snap{}))
	must(t, len(got(s.Continue(ctx, "sam", 10))(t)) == 0, "a show that starts over is offered in the middle")
}

func TestAliasRewritesEverythingAndKeepsTheNewestPlace(t *testing.T) {
	s, c := open(t)
	ok(t, s.AddFavorite(ctx, "sam", "c:us:old", Snap{Title: "Old"}))
	ok(t, s.AddWatch(ctx, "sam", "s:old-2001", Snap{Title: "Show"}))
	place(s, t, "s:old-2001/1/1", "tv", 500, c.now())
	c.advance(time.Minute)
	place(s, t, "s:new-2001/1/1", "tv", 900, c.now()) // already watched further under the new name
	place(s, t, "s:old-2001/1/2", "tv", 300, c.now())
	ok(t, s.MarkSeen(ctx, "sam", "s:old-2001/2", true, Snap{}))
	ok(t, s.AddWatched(ctx, "sam", Watched{Key: "c:us:old", Secs: 90}))
	listID := got(s.SaveList(ctx, "sam", 0, "News", []Item{{Key: "c:us:old"}, {Key: "c:us:b"}}))(t)
	// The other way round: the place under the old name is the newer one.
	place(s, t, "s:new-2001/1/3", "tv", 100, c.now())
	c.advance(time.Minute)
	place(s, t, "s:old-2001/1/3", "tv", 700, c.now())
	got(s.SaveSeriesRule(ctx, SeriesRule{Channel: "c:us:old", Title: "News", Span: 2700}))(t)
	ok(t, s.ChooseGuide(ctx, "c:us:old", GuideChoice{"us", "old.example"}, Snap{Title: "Old"}))

	ok(t, s.AddAliases(ctx, map[string]string{"c:us:old": "c:us:new", "s:old-2001": "s:new-2001"}))

	must(t, s.Resolve("s:old-2001/4/4") == "s:new-2001/4/4", "episode alias: %s", s.Resolve("s:old-2001/4/4"))
	must(t, keys(got(s.Favorites(ctx, "sam"))(t))[0] == "c:us:new", "favorite not moved")
	must(t, got(s.GuideChoices(ctx))(t)["c:us:new"].Channel == "old.example", "the chosen guide was not moved")
	must(t, keys(got(s.Watchlist(ctx, "sam"))(t))[0] == "s:new-2001", "watchlist not moved")
	must(t, pos(t, s, "s:new-2001/1/1") == 900, "the older place replaced the newer one: %v", pos(t, s, "s:new-2001/1/1"))
	must(t, pos(t, s, "s:old-2001/1/2") == 300, "old key no longer finds its place")
	must(t, pos(t, s, "s:new-2001/1/3") == 700, "the newer place under the old name was lost: %v", pos(t, s, "s:new-2001/1/3"))
	must(t, len(got(s.Continue(ctx, "sam", 10))(t)) == 3, "a duplicate place survived")
	must(t, got(s.SeriesRules(ctx))(t)[0].Channel == "c:us:new", "series rule not moved")
	must(t, got(s.SeriesRules(ctx))(t)[0].Span == 2700, "a rule by the clock forgot for how long")
	must(t, got(s.SeenMarks(ctx, "sam"))(t).Seen("s:new-2001/2/1", time.Time{}), "season mark not moved")
	h, _, err := s.History(ctx, "sam", 0, 10)
	ok(t, err)
	must(t, h[0].Key == "c:us:new", "history not moved: %+v", h[0])
	lists := got(s.Lists(ctx, "sam"))(t)
	must(t, lists[0].ID == listID && slices.Equal(keys(lists[0].Items), []string{"c:us:new", "c:us:b"}), "list not moved: %+v", lists)

	// Writing with the old key lands on the new row; a rename chain collapses.
	ok(t, s.RemoveFavorite(ctx, "sam", "c:us:old"))
	must(t, len(got(s.Favorites(ctx, "sam"))(t)) == 0, "old key did not remove the favorite")
	ok(t, s.AddAliases(ctx, map[string]string{"c:us:new": "c:us:newer"}))
	must(t, s.Resolve("c:us:old") == "c:us:newer", "chain: %s", s.Resolve("c:us:old"))
	ok(t, s.AddAliases(ctx, map[string]string{"c:us:newer": "c:us:old"})) // renamed back
	must(t, s.Resolve("c:us:old") == "c:us:old" && s.Resolve("c:us:new") == "c:us:old", "rename back loops: %s %s", s.Resolve("c:us:old"), s.Resolve("c:us:new"))
}

type index struct {
	has   map[string]bool
	keyOf map[model.SourceID]string
}

func (i index) Has(k string) bool                     { return i.has[k] }
func (i index) KeyOf(s model.SourceID) (string, bool) { k, ok := i.keyOf[s]; return k, ok }

func TestReconcileFollowsSourcesAndFlagsSplits(t *testing.T) {
	s, c := open(t)
	src := func(ids ...model.SourceID) Snap { return Snap{Title: "T", Sources: ids} }
	ok(t, s.AddFavorite(ctx, "sam", "c:us:renamed", src("live:1", "live:2")))
	ok(t, s.AddFavorite(ctx, "sam", "c:us:split", src("live:3", "live:4")))
	ok(t, s.AddFavorite(ctx, "sam", "c:us:gone", src("live:9")))
	got(s.SaveProgress(ctx, "sam", Progress{Key: "s:show/1/1", Pos: 100, Dur: 1000, Updated: c.now(), Snap: src("series:7", "episode:70")}))(t)

	idx := index{
		has:   map[string]bool{"c:us:new": true, "c:us:a": true, "c:us:b": true, "s:show-2020": true},
		keyOf: map[model.SourceID]string{"live:1": "c:us:new", "live:2": "c:us:new", "live:3": "c:us:a", "live:4": "c:us:b", "series:7": "s:show-2020"},
	}
	n := got(s.Reconcile(ctx, idx))(t)
	must(t, n == 2, "moved %d keys", n)
	k := keys(got(s.Favorites(ctx, "sam"))(t))
	must(t, slices.Equal(k, []string{"c:us:new", "c:us:split", "c:us:gone"}), "favorites %v", k)
	must(t, pos(t, s, "s:show-2020/1/1") == 100, "episode place did not follow its show")
	look := got(s.NeedsLook(ctx))(t)
	must(t, len(look) == 1 && look[0].Key == "c:us:split", "needs a look: %+v", look)

	// The old name comes back and the new one stays: no redirect any more.
	idx.has["c:us:renamed"] = true
	got(s.Reconcile(ctx, idx))(t)
	must(t, s.Resolve("c:us:renamed") == "c:us:renamed", "a live key still redirects")
}

func TestHistorySittingsAndPaging(t *testing.T) {
	s, c := open(t)
	add := func(key string, secs float64) {
		ok(t, s.AddWatched(ctx, "sam", Watched{Key: key, Secs: secs, Screen: "tv", Snap: Snap{Kind: "channel"}}))
	}
	add("c:us:zap", 5) // too short to list
	add("c:us:a", 20)
	c.advance(time.Minute)
	add("c:us:a", 20) // same sitting
	c.advance(time.Hour)
	add("c:us:a", 40) // a new one
	add("c:us:b", 40) // the same second
	h, more, err := s.History(ctx, "sam", 0, 1)
	ok(t, err)
	must(t, len(h) == 2 && more, "a page split entries of one second: %+v more=%v", h, more)
	h, more, err = s.History(ctx, "sam", h[1].At, 10)
	ok(t, err)
	must(t, len(h) == 1 && !more && h[0].Secs == 40, "older page: %+v", h)
	last := got(s.LastWatched(ctx, "sam", "channel"))(t)
	must(t, last.Key == "c:us:b", "last channel %s", last.Key)
}

func TestExportImportCarriesDecisionsAndNoSecrets(t *testing.T) {
	s, c := open(t)
	ok(t, s.AddFavorite(ctx, "sam", "c:us:a", Snap{Title: "A"}))
	place(s, t, "m:dune-2021", "tv", 1234.5, c.now())
	ok(t, s.SetPrefs(ctx, "sam", map[string]string{"theme": "dark"}))
	ok(t, s.AddAliases(ctx, map[string]string{"c:us:z": "c:us:a"}))
	ok(t, s.SetSetting(ctx, "house", map[string]int{"reelHours": 6}))
	ok(t, s.SetSource(ctx, Source{URL: "http://engine", Password: "enginesecret"}))
	ok(t, s.CreateDevice(ctx, Device{ID: "d", Name: "n", Kind: "tv", Trust: TrustShared, First: true}, []byte("tokenhash")))

	ok(t, s.SaveGuide(ctx, Guide{ID: "us", Preset: "us", Name: "US", On: true}))
	ok(t, s.SaveGuide(ctx, Guide{ID: "mine", Name: "Mine", URL: "http://nas/guide?password=guidesecret", On: true}))
	ok(t, s.ChooseGuide(ctx, "c:us:a", GuideChoice{"us", "a.us"}, Snap{}))

	ok(t, s.SetSetting(ctx, "push-key", "pushsecret"))

	var file bytes.Buffer
	ok(t, s.Export(ctx, &file))
	for _, secret := range []string{"enginesecret", "guidesecret", "tokenhash", `"hash"`, "pushsecret"} {
		must(t, !strings.Contains(file.String(), secret), "the export holds %q", secret)
	}

	to, _ := open(t)
	ok(t, to.SetSource(ctx, Source{URL: "http://mine"}))
	ok(t, to.SaveGuide(ctx, Guide{ID: "theirs", Name: "Theirs", URL: "http://theirs", On: true}))
	ok(t, to.AddFavorite(ctx, "sam", "c:us:other", Snap{}))
	ok(t, to.Import(ctx, bytes.NewReader(file.Bytes())))
	must(t, slices.Equal(keys(got(to.Favorites(ctx, "sam"))(t)), []string{"c:us:a"}), "favorites not replaced")
	must(t, pos(t, to, "m:dune-2021") == 1234.5, "place lost in import")
	must(t, to.Resolve("c:us:z") == "c:us:a", "aliases not loaded after import")
	guides := got(to.Guides(ctx))(t)
	must(t, len(guides) == 2 && guides[0].URL+guides[1].URL == "http://theirs" && got(to.GuideChoices(ctx))(t)["c:us:a"].Guide == "us", "guides after an import: %+v", guides)
	src, _, err := to.Source(ctx)
	ok(t, err)
	must(t, src.URL == "http://mine", "import touched the engine connection: %+v", src)

	// Which screen comes first belongs to that screen's sign-in: it is in no export, and stays where it is.
	must(t, len(got(to.Devices(ctx))(t)) == 0, "an import signed a screen in")
	ok(t, s.Import(ctx, bytes.NewReader(file.Bytes())))
	must(t, got(s.Device(ctx, "d"))(t).First, "an import took a screen's place away")
	ok(t, s.EditDevice(ctx, "d", "n", TrustShared, false))
	must(t, !got(s.Device(ctx, "d"))(t).First, "still first")
	must(t, s.EditDevice(ctx, "d", "n", TrustKid, true) != nil, "a kid's screen that comes first was stored")

	// A file from before the key was left out does not bring its own.
	ok(t, to.SetSetting(ctx, "push-key", "ours"))
	old := strings.Replace(file.String(), `"settings": [`, `"settings": [{"name": "push-key", "value": "\"theirs\""},`, 1)
	must(t, old != file.String(), "no settings in %s", old)
	for _, f := range []string{file.String(), old} {
		ok(t, to.Import(ctx, strings.NewReader(f)))
		var key string
		must(t, got(to.Setting(ctx, "push-key", &key))(t) && key == "ours", "the house's own push key after an import: %q", key)
	}

	// A bad file changes nothing.
	for _, bad := range []string{`{}`, `{"format":1,"tables":{}}`,
		`{"format":1,"tables":{"profiles":[{"id":"q","kind":"adult","name; DROP TABLE seen":1}]}}`} {
		err := to.Import(ctx, strings.NewReader(bad))
		must(t, err != nil, "accepted %s", bad)
		must(t, len(got(to.Favorites(ctx, "sam"))(t)) == 1, "a refused import deleted rows: %s", bad)
	}
}

func TestExportDayKeepsTwoWeeks(t *testing.T) {
	s, c := open(t)
	dir := filepath.Join(t.TempDir(), "export")
	for range exportsKept + 3 {
		path := got(s.ExportDay(ctx, dir))(t)
		info, err := os.Stat(path)
		ok(t, err)
		must(t, info.Mode().Perm() == 0o600, "export mode %v", info.Mode().Perm())
		c.advance(24 * time.Hour)
	}
	files := got(os.ReadDir(dir))(t)
	must(t, len(files) == exportsKept, "%d files kept", len(files))
}

func TestRemindersRecordingsAndLog(t *testing.T) {
	s, c := open(t)
	start := c.now().Add(20 * time.Minute).Unix()
	ok(t, s.SetReminder(ctx, Reminder{Profile: "sam", Key: "e:x", Channel: "c:us:a", Title: "Game", Start: start, Lead: 5}))
	must(t, len(got(s.DueReminders(ctx, c.now()))(t)) == 0, "due too early")
	due := got(s.DueReminders(ctx, c.now().Add(16*time.Minute)))(t)
	must(t, len(due) == 1, "not due: %v", due)
	ok(t, s.MarkReminderFired(ctx, "sam", "e:x"))
	must(t, len(got(s.DueReminders(ctx, c.now().Add(16*time.Minute)))(t)) == 0, "fired twice")

	id := got(s.SaveRecording(ctx, Recording{Profile: "sam", Channel: "c:us:a", Title: "News", Start: 10, Stop: 20, State: "scheduled"}))(t)
	r := got(s.Recording(ctx, id))(t)
	r.State = "done"
	got(s.SaveRecording(ctx, r))(t)
	must(t, got(s.Recording(ctx, id))(t).State == "done", "update lost")
	ok(t, s.DeleteRecording(ctx, id))
	_, err := s.Recording(ctx, id)
	must(t, errors.Is(err, ErrNotFound), "deleted recording: %v", err)
	must(t, errors.Is(s.DeleteRecording(ctx, id), ErrNotFound), "deleting nothing succeeded")

	got(s.LogLine(ctx, LineEntry{At: c.now().Add(-31 * 24 * time.Hour).Unix(), Who: "old"}))(t)
	entry := got(s.LogLine(ctx, LineEntry{Who: "Sam", What: "CNN", Why: "Sam switched"}))(t)
	ok(t, s.EndLine(ctx, entry, c.now().Unix()+60, "", ""))
	log := got(s.LineLog(ctx, 0, 10))(t)
	must(t, len(log) == 1 && log[0].Why == "Sam switched" && log[0].Until > 0, "log: %+v", log)

	ok(t, s.SaveOutcome(ctx, "live:1", true, 800))
	ok(t, s.SaveOutcome(ctx, "live:1", false, 0))
	o := got(s.Outcome(ctx, "live:1"))(t)
	must(t, o.Tries == 2 && o.Failures == 1 && o.Streak == 1 && o.PictureMS == 800, "outcome: %+v", o)
	ok(t, s.SaveQuality(ctx, "live:1", model.Quality{Height: 720}))
	must(t, got(s.Qualities(ctx))(t)["live:1"].Measured, "a stored measurement is not marked measured")

	ok(t, s.SavePart(ctx, "titles", []byte{1}))
	ok(t, s.SavePart(ctx, "titles", []byte{1, 2}))
	body, _, err := s.LoadPart(ctx, "titles")
	ok(t, err)
	must(t, len(body) == 2, "part %v", body)
}

// Every screen writes its place every five seconds.
func BenchmarkSaveProgress(b *testing.B) {
	s, err := Open(ctx, filepath.Join(b.TempDir(), "bench.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer s.Close()
	if err := s.Setup(ctx, "hash", Profile{ID: "sam", Name: "Sam", Kind: Adult, Color: "news"}, Source{}); err != nil {
		b.Fatal(err)
	}
	p := Progress{Key: "m:dune-2021", Dur: 1e9, Screen: "tv", Place: "TV", Snap: Snap{Title: "Dune", Poster: "abcdef"}}
	for b.Loop() {
		p.Pos++
		p.Updated = time.Time{}
		if _, err := s.SaveProgress(ctx, "sam", p); err != nil {
			b.Fatal(err)
		}
	}
}

// A copy in memory is as good as its Rev: every write a person can see moves it.
func TestRevMovesWithEveryChoice(t *testing.T) {
	s, _ := open(t)
	p, other := "sam", "mila"
	ok(t, s.CreateProfile(ctx, Profile{ID: other, Name: "Mila", Kind: Kid, Color: "kids"}))
	var list int64
	for _, w := range []struct {
		name string
		do   func() error
	}{
		{"favorite", func() error { return s.AddFavorite(ctx, p, "c:us:a", Snap{}) }},
		{"order", func() error { return s.OrderFavorites(ctx, p, []string{"c:us:a"}) }},
		{"unfavorite", func() error { return s.RemoveFavorite(ctx, p, "c:us:a") }},
		{"watchlist", func() error { return s.AddWatch(ctx, p, "m:a", Snap{}) }},
		{"unwatchlist", func() error { return s.RemoveWatch(ctx, p, "m:a") }},
		{"hide", func() error { return s.Hide(ctx, p, "c:us:a", Snap{}) }},
		{"unhide", func() error { return s.Unhide(ctx, p, "c:us:a") }},
		{"follow", func() error { return s.Follow(ctx, p, "t:a", Snap{}) }},
		{"seen", func() error { return s.MarkSeen(ctx, p, "m:a", true, Snap{}) }},
		{"finished", func() error {
			_, err := s.SaveProgress(ctx, p, Progress{Key: "m:b", Pos: 99, Dur: 100, Finished: true})
			return err
		}},
		{"list", func() (err error) { list, err = s.SaveList(ctx, p, 0, "One", nil); return err }},
		{"unlist", func() error { _, err := s.DeleteList(ctx, p, list, ""); return err }},
		{"reminder", func() error {
			return s.SetReminder(ctx, Reminder{Profile: p, Key: "e:a", Channel: "c:us:a", Title: "A"})
		}},
		{"fired", func() error { return s.MarkReminderFired(ctx, p, "e:a") }},
		{"prefs", func() error { return s.SetPrefs(ctx, p, map[string]int{"a": 1}) }},
		{"history", func() error { return s.ClearHistory(ctx, p) }},
	} {
		before, beside := s.Rev(p), s.Rev(other)
		ok(t, w.do())
		must(t, s.Rev(p) != before, "%s: the copy would be stale", w.name)
		must(t, s.Rev(other) == beside, "%s: another person's copy was thrown away", w.name)
	}
	mine, theirs := s.Rev(p), s.Rev(other)
	ok(t, s.AddAliases(ctx, map[string]string{"c:us:old": "c:us:new"}))
	must(t, s.Rev(p) > mine && s.Rev(other) > theirs, "a rename went unnoticed")
}

// Taking a show out of "Continue watching" also takes away its next episode, and
// leaves what was watched watched.
func TestRemovedShowsAreSetAside(t *testing.T) {
	s, c := open(t)
	for key, pos := range map[string]float64{"s:harbor-2020/1/1": 99, "s:harbor-2020/1/2": 40, "m:dune-2021": 50} {
		c.advance(time.Second)
		got(s.SaveProgress(ctx, "sam", Progress{Key: key, Pos: pos, Dur: 100, Finished: pos == 99}))(t)
	}
	all := got(s.Recent(ctx, "sam", 10))(t)
	must(t, len(all) == 3 && !all[0].Updated.Before(all[2].Updated), "recent: %+v", all)
	must(t, len(got(s.Recent(ctx, "sam", 1))(t)) == 1, "the limit was ignored")
	ok(t, s.RemoveProgress(ctx, "sam", "s:harbor-2020/1/2"))
	ok(t, s.RemoveProgress(ctx, "sam", "m:dune-2021"))
	all = got(s.Recent(ctx, "sam", 10))(t)
	must(t, len(all) == 1 && all[0].Finished, "left: %+v", all)
	hidden := got(s.Hidden(ctx, "sam"))(t)
	must(t, len(hidden) == 1 && hidden[0].Key == SetAside+"s:harbor-2020" && hidden[0].Added == c.now().Unix(), "set aside: %+v", hidden)
}
