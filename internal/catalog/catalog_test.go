package catalog

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/catalog/catalogtest"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/neterr"
	"github.com/Exploitacious/tallylamp/internal/netguard"
	"github.com/Exploitacious/tallylamp/internal/search"
	"github.com/Exploitacious/tallylamp/internal/store"
)

var ctx = context.Background()

type world struct {
	t   *testing.T
	st  *store.Store
	e   *catalogtest.Engine
	set Settings
	at  time.Time
	c   *Catalog
	got chan string // titles whose details arrived
}

func newWorld(t *testing.T) *world {
	t.Helper()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "lamp.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.Setup(ctx, "hash", store.Profile{ID: "sam", Name: "Sam", Kind: store.Adult, Color: "news"}, store.Source{}); err != nil {
		t.Fatal(err)
	}
	w := &world{t: t, st: st, e: catalogtest.New(), at: time.Date(2026, 12, 23, 20, 0, 0, 0, time.UTC), got: make(chan string, 100),
		set: Settings{Languages: []string{"en"}, Countries: []string{"US"}, Zone: time.UTC}}
	for i := range 60 {
		w.e.Channel("USA | NEWS", fmt.Sprintf("US - HARBOR NEWS %d HD", i+100), 0)
		w.e.Movie("VOD | EN - DRAMA", fmt.Sprintf("EN - The Lantern of Oslo %d - 2020", i+100), 2020, 7, w.at.AddDate(0, 0, -3))
	}
	w.e.Movie("VOD | FR - COMÉDIE", "FR - La Lanterne - 2021", 2021, 7, w.at)
	w.e.Movie("VOD | EN - NETFLIX MOVIES 4K", "EN - The Lantern of Oslo 100 - 2020 [4K] [MULTI-SUB]", 2020, 7, w.at)
	w.e.Show("SERIES | EN - DRAMA", "EN - Harbor Lights", "Drama", 3, 2)
	w.e.Program(1, "Evening Watch", w.at.Add(-time.Hour), w.at.Add(time.Hour))
	w.open()
	return w
}

// open starts a catalog on the store, as after a restart.
func (w *world) open() {
	w.t.Helper()
	var err error
	w.c, err = Open(ctx, Config{Store: w.st, Log: slog.New(slog.DiscardHandler), Settings: func(context.Context) (Settings, error) { return w.set, nil },
		Detailed: func(key string) { w.got <- key }, Now: func() time.Time { return w.at }})
	if err != nil {
		w.t.Fatal(err)
	}
}

// read reads one list as Run would.
func (w *world) read(f feed) { w.c.read(ctx, w.e, f) }

func (w *world) all() {
	w.c.Connect(w.e)
	w.read(liveList)
	w.read(guideList) // the first time this brings in everything
}

func (w *world) status(state, says string) {
	w.t.Helper()
	if s := w.c.Status(); s.State != state || !strings.Contains(s.Problem, says) {
		w.t.Fatalf("status %q %q, want %q %q", s.State, s.Problem, state, says)
	}
}

func TestFirstRunIsUsefulEarlyAndWholeLater(t *testing.T) {
	w := newWorld(t)
	w.status("empty", "")
	w.c.Connect(w.e)
	w.read(liveList)
	if s := w.c.Current(); len(s.Live.Channels) != 60 || len(s.Titles.All) != 0 {
		t.Fatalf("after the channels: %d channels, %d titles", len(s.Live.Channels), len(s.Titles.All))
	}
	w.status("loading", "")
	var seen []int
	w.c.cfg.Changed = func(ch Change) {
		if ch.Titles {
			seen = append(seen, len(w.c.Current().Titles.All))
			if s := w.c.Current(); s.Titles.Partial == (len(s.Titles.All) == 62) {
				t.Errorf("%d titles, partial %v", len(s.Titles.All), s.Titles.Partial)
			}
		}
	}
	w.read(guideList)
	if len(seen) < 2 || seen[0] != 61 || seen[len(seen)-1] != 62 { // English first, then the French one too
		t.Fatalf("titles as they came: %v", seen)
	}
	w.status("ready", "")
	if p := w.c.Current().Programs("c:us:harbor-news-100", w.at, w.at.Add(time.Minute)); len(p) != 1 || p[0].Title != "Evening Watch" {
		t.Fatalf("programs: %v", p)
	}
}

// Whatever goes wrong with a list, the last good one stays and people are told.
func TestABrokenListChangesNothing(t *testing.T) {
	w := newWorld(t)
	w.all()
	before := w.c.Current()
	for name, c := range map[string]struct {
		feed feed
		harm func()
		says string
	}{
		"channels refused":   {liveList, func() { w.e.Fail["live"] = model.ErrDenied }, "refused the login"},
		"channels break off": {liveList, func() { w.e.Cut["live"] = 40 }, "isn't answering"},
		"channels lead home": {liveList, func() {
			w.e.Fail["live"] = &neterr.Error{Op: "test", Kind: model.ErrUnavailable, Cause: netguard.ErrPrivate}
		}, "in your own network"},
		"channels mostly gone": {liveList, func() { w.e.Live = w.e.Live[:20] }, "only a small part"},
		"channels without end": {liveList, func() { w.e.Live = make([]model.RawLive, mostChannels+1) }, "larger channel list than this server can hold"},
		"films without end": {titleList, func() {
			page := strings.Repeat("a page of a book ", 1<<20) // the same one each time: only counted
			for range mostHeld()/int64(len(page)) + 1 {
				w.e.Films_ = append(w.e.Films_, model.RawFilm{ID: 1, Plot: page})
			}
		}, "larger movie list than this server can hold"},
		"films break off":          {titleList, func() { w.e.Cut["films"] = 59 }, "isn't answering"},
		"films gone":               {titleList, func() { w.e.Films_ = nil }, "only a small part"},
		"the guide is a web page":  {guideList, func() { w.e.XMLTV = "<html><body>Sign in</body></html>" }, "couldn't be read"},
		"the guide has no end":     {guideList, func() { w.e.XMLTV = `<tv><channel id="` + strings.Repeat("a", 2<<20) + `"></tv>` }, "larger guide than this server can hold"},
		"the guide breaks off":     {guideList, func() { w.e.XMLTV = w.e.XMLTV[:len(w.e.XMLTV)-20] }, "couldn't be read"},
		"the guide doesn't answer": {guideList, func() { w.e.Fail["guide"] = model.ErrUnavailable }, "isn't answering"},
	} {
		t.Run(name, func(t *testing.T) {
			live, films, guide := w.e.Live, w.e.Films_, w.e.XMLTV
			w.at = w.at.Add(time.Hour)
			c.harm()
			w.read(c.feed)
			w.t = t
			w.status("stale", c.says)
			w.status("stale", "ago")
			if w.c.Current() != before {
				t.Error("a new snapshot was made of it")
			}
			w.e.Edit(func() {
				w.e.Live, w.e.Films_, w.e.XMLTV = live, films, guide
				clear(w.e.Fail)
				clear(w.e.Cut)
			})
			w.read(c.feed)
			w.status("ready", "")
			before = w.c.Current()
		})
	}
}

// A list that stays short is the truth after a while, and at once for an adult who
// asks for it.
func TestAShortListIsBelievedInTheEnd(t *testing.T) {
	w := newWorld(t)
	w.all()
	w.e.Live = w.e.Live[:20]
	for range believe - 1 {
		w.read(liveList)
		if n := len(w.c.Current().Live.Channels); n != 60 {
			t.Fatalf("believed too early: %d channels", n)
		}
	}
	w.read(liveList)
	if n := len(w.c.Current().Live.Channels); n != 20 {
		t.Fatalf("never believed: %d channels", n)
	}
	w.e.Films_ = w.e.Films_[:3]
	w.read(titleList)
	w.c.Refresh()
	w.read(titleList)
	if n := len(w.c.Current().Titles.Films.Titles); n != 3 {
		t.Fatalf("asked for and not believed: %d films", n)
	}
}

// After a restart the same answers come from the store, without the engine.
func TestRestartAnswersFromTheStore(t *testing.T) {
	w := newWorld(t)
	w.e.Movie("VOD | EN - DRAMA", "EN - Parasite - 2019", 2019, 8, w.at) // the table of languages knows it
	w.all()
	a, numbers := w.c.Current(), w.c.last.Next.Numbers
	w.at = w.at.Add(time.Second)
	w.open()
	b := w.c.Current()
	if len(b.Live.Channels) != 60 || len(b.Titles.All) != 63 {
		t.Fatalf("%d channels, %d titles", len(b.Live.Channels), len(b.Titles.All))
	}
	for name, pair := range map[string][2]any{
		"channels": {a.Live.Channels, b.Live.Channels}, "events": {len(a.Live.Events), len(b.Live.Events)}, "rows": {a.rows, b.rows}, "numbers": {numbers, w.c.last.Next.Numbers},
		"programs": {a.Programs("c:us:harbor-news-100", w.at, w.at.Add(time.Hour)), b.Programs("c:us:harbor-news-100", w.at, w.at.Add(time.Hour))},
	} {
		if !reflect.DeepEqual(pair[0], pair[1]) {
			t.Errorf("%s differ after a restart", name)
		}
	}
	for i := range a.Titles.All {
		x, y := a.Titles.All[i], b.Titles.All[i]
		if !x.Added.Equal(y.Added) || !x.Updated.Equal(y.Updated) {
			t.Fatalf("%s: times differ", x.Key)
		}
		x.Added, x.Updated, y.Added, y.Updated = time.Time{}, time.Time{}, time.Time{}, time.Time{}
		if !reflect.DeepEqual(x, y) {
			t.Fatalf("%+v\nbecame %+v", x, y)
		}
	}
	if x, ok := b.Title("m:parasite-2019"); !ok || x.Orig != "ko" {
		t.Errorf("a Korean film came back as %+v", x)
	}
	w.status("ready", "")
	if b.Version <= a.Version {
		t.Error("a restart must not reuse a version")
	}
	// Channels saved by a build that did not know their languages are made again from their rows.
	if w.c.rebuild {
		t.Error("nothing changed, and all of it is made again")
	}
	for i := range w.c.last.Channels {
		w.c.last.Channels[i].Lang = ""
	}
	if err := w.c.save(ctx, partLive, w.at); err != nil {
		t.Fatal(err)
	}
	if w.open(); !w.c.rebuild {
		t.Error("channels without a language stay so")
	}
	// Damaged parts are read again, never an error.
	for _, p := range []part{partTitles, partGuide, partLive} {
		if err := w.st.SavePart(ctx, string(p), []byte("junk")); err != nil {
			t.Fatal(err)
		}
		w.open()
	}
	w.status("empty", "")
}

// A new build may keep the films in another form and has to read them again. The numbers people
// type on a remote are kept with the channels.
func TestNumbersOutliveTitlesThatAreReadAgain(t *testing.T) {
	w := newWorld(t)
	w.all()
	w.e.Channel("USA | NEWS", "US - CNN HD", 0) // comes later, so it stands behind the others
	w.at = w.at.Add(time.Hour)
	w.read(liveList)
	numbers := func() map[string]int {
		out := map[string]int{}
		for _, c := range w.c.Current().Live.Channels {
			out[c.Key] = c.Number
		}
		return out
	}
	before := numbers()
	if before["c:us:cnn"] < 60 {
		t.Fatalf("the test shows nothing: CNN has %d", before["c:us:cnn"])
	}
	if err := w.st.SavePart(ctx, string(partTitles), []byte("of another build")); err != nil {
		t.Fatal(err)
	}
	w.open()
	w.all()
	if after := numbers(); !reflect.DeepEqual(before, after) {
		t.Errorf("CNN was %d and is %d", before["c:us:cnn"], after["c:us:cnn"])
	}
}

// The provider lists programs from now on. What has been on stays, over readings and restarts:
// as long as the archive of the channel reaches, or a day.
func TestWhatHasBeenOnStays(t *testing.T) {
	w := newWorld(t)
	w.e.Channel("AM | USA | NEWS", "US - TIDE TV HD", 3) // the 61st
	began := w.at
	list := func() { // a day from now on, an hour each, on a channel with an archive and one without
		w.e.XMLTV = "<tv></tv>"
		for i := range 24 {
			from := w.at.Truncate(time.Hour).Add(time.Duration(i) * time.Hour)
			w.e.Program(61, "Tide "+from.Format("Jan 2 15h"), from, from.Add(time.Hour))
			w.e.Program(1, "Harbor "+from.Format("Jan 2 15h"), from, from.Add(time.Hour))
		}
	}
	list()
	w.all()
	for range 25 { // every four hours for four days
		w.at = w.at.Add(4 * time.Hour)
		list()
		w.read(guideList)
		w.status("ready", "")
	}
	check := func(when string) {
		t.Helper()
		for channel, back := range map[string]time.Duration{"c:us:tide-tv": 72 * time.Hour, "c:us:harbor-news-100": 24 * time.Hour} {
			p := w.c.Current().Programs(channel, began, w.at)
			if n := int(back / time.Hour); len(p) < n || len(p) > n+4 || !strings.HasSuffix(p[0].Title, time.Unix(p[0].Start, 0).UTC().Format("Jan 2 15h")) {
				t.Errorf("%s: %s has %d programs that are over, want about %d", when, channel, len(p), n)
			}
		}
	}
	check("after four days")
	w.open()
	check("after a restart")
	w.at = w.at.Add(4 * time.Hour)
	list()
	w.c.Connect(w.e)
	w.read(guideList)
	check("after the next reading")
}

// Settings and corrections apply without asking the engine for anything.
func TestRebuildingAsksTheEngineForNothing(t *testing.T) {
	w := newWorld(t)
	w.all()
	w.open()
	calls := w.e.Calls("films") + w.e.Calls("live")
	french := func() int { i, _ := w.c.Current().TitleAt("m:la-lanterne-2021"); return i }
	before := french()
	w.set.Languages = []string{"fr"}
	w.c.remake(ctx)
	if after := french(); after >= before {
		t.Errorf("a French house, and the French film went from %d to %d", before, after)
	}
	film := w.c.Current().Titles.Films.Titles[5]
	if err := w.st.SetRegroup(ctx, store.Regroup{Source: "movie:61", Verb: "join", Key: film.Key}); err != nil {
		t.Fatal(err)
	}
	w.c.remake(ctx)
	if x, ok := w.c.Current().Title(film.Key); !ok || len(x.Copies) != len(film.Copies)+1 {
		t.Errorf("the correction did nothing: %+v", x)
	}
	if n := w.e.Calls("films") + w.e.Calls("live"); n != calls {
		t.Errorf("%d more calls to the engine", n-calls)
	}
}

func TestSavedKeysFollowARename(t *testing.T) {
	w := newWorld(t)
	w.all()
	src := []model.SourceID{"live:7"}
	if err := w.st.AddFavorite(ctx, "sam", "c:us:harbor-news-106", store.Snap{Title: "Harbor News 106", Sources: src}); err != nil {
		t.Fatal(err)
	}
	w.e.Live[6].Name = "US - ORCHARD TELEVISION HD"
	w.read(liveList)
	fav, err := w.st.Favorites(ctx, "sam")
	if err != nil || len(fav) != 1 || fav[0].Key != "c:us:orchard-television" {
		t.Fatalf("favorites %+v %v", fav, err)
	}
}

func TestDetailsAreAskedForOnceAndPolitely(t *testing.T) {
	w := newWorld(t)
	w.all()
	show := "s:harbor-lights-2020"
	w.e.Wait = make(chan struct{})
	for range 2 {
		if !w.c.Ask(ctx, show) {
			t.Fatal("nothing is on its way")
		}
	}
	for i := range 4 {
		w.c.Ask(ctx, fmt.Sprintf("m:the-lantern-of-oslo-%d-2020", 110+i))
	}
	type answer struct {
		eps []model.Episode
		err error
	}
	eps := make(chan answer)
	go func() {
		list, err := w.c.Episodes(ctx, show)
		eps <- answer{list, err}
	}()
	time.Sleep(20 * time.Millisecond)
	close(w.e.Wait)
	if a := <-eps; a.err != nil || len(a.eps) != 5 || a.eps[4].Key != show+"/2/2" || a.eps[0].Name != "Part 1 of 1" {
		t.Fatalf("episodes %+v %v", a.eps, a.err)
	}
	for range 5 {
		<-w.got
	}
	if n, most := w.e.Calls("info"), w.e.MostAtOnce(); n != 5 || most > detailJobs {
		t.Errorf("%d calls, %d at once", n, most)
	}
	if key, ok := w.c.EpisodeKey("episode:10102"); !ok || key != show+"/2/2" {
		t.Errorf("episode row: %q %v", key, ok)
	}
	// Known, also after a restart, until it is old.
	w.open()
	if _, err := w.c.Episodes(ctx, show); err != nil || w.e.Calls("info") != 5 {
		t.Errorf("asked again: %v", err)
	}
	w.c.Connect(w.e)
	w.at = w.at.Add(showFresh + time.Hour)
	if _, err := w.c.Episodes(ctx, show); err != nil { // the old list at once, the new one behind it
		t.Fatal(err)
	}
	<-w.got
	if n := w.e.Calls("info"); n != 6 {
		t.Errorf("an old answer was not refreshed: %d calls", n)
	}
}

func TestAFailedQuestionRestsAndTellsThePage(t *testing.T) {
	w := newWorld(t)
	w.all()
	w.e.Fail["info"] = model.ErrUnavailable
	key := w.c.Current().Titles.Films.Titles[0].Key
	w.c.Ask(ctx, key)
	if got := <-w.got; got != key {
		t.Fatalf("told about %q", got)
	}
	n := w.e.Calls("info")
	if w.c.Ask(ctx, key) || w.e.Calls("info") != n {
		t.Error("asked again at once")
	}
}

func TestTrailerLinksLeadOnlyToYouTube(t *testing.T) {
	const good = "https://www.youtube.com/watch?v=abcDEF12345"
	for in, want := range map[string]string{
		"abcDEF12345": good, "https://youtu.be/abcDEF12345": good, "http://www.youtube.com/watch?v=abcDEF12345&t=3": good, "https://www.youtube.com/embed/abcDEF12345": good,
		"": "", "https://evil.example/watch?v=abcDEF12345": "", "javascript:alert(1)": "", "https://youtube.com.evil.example/abcDEF12345": "", "https://user:pw@youtube.com/watch?v=abcDEF12345": "",
	} {
		if got := trailer(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

// New is what came out lately and people know, not what an import stamped today.
func TestNewestFirst(t *testing.T) {
	now := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	imported := now.AddDate(0, 0, -3)
	var all []model.Title
	add := func(name string, year int, rating float32, added time.Time, langs int) {
		x := model.Title{Key: "m:" + name, Kind: model.Film, Name: name, Year: year, Rating: rating, Added: added, PosterRef: "p", Langs: []string{"en", "fr", "de", "it", "es", "pt"}[:langs]}
		x.Copies = make([]model.Copy, langs)
		all = append(all, x)
	}
	add("known and of this year", 2026, 7.5, imported, 6)
	add("arrived today and liked", 2026, 8, now, 4)
	for i := range 300 {
		add(fmt.Sprintf("old %03d", i), 1990+i%30, 7, imported, 3)
	}
	add("old and arrived today", 1989, 7, now, 1)
	add("of this year and unrated", 2026, 0, imported, 1)
	var w Wall
	w.build(all, 0, make([]Reach, len(all)), now)
	at := map[string]int{}
	for i, k := range w.Order(ByNew) {
		at[all[k].Name] = i
	}
	if at["arrived today and liked"] != 0 || at["known and of this year"] != 1 || at["of this year and unrated"] != 2 || at["old and arrived today"] < 100 {
		t.Errorf("places: %v", map[string]int{"liked": at["arrived today and liked"], "known": at["known and of this year"], "unrated": at["of this year and unrated"], "old": at["old and arrived today"]})
	}
}

// The counts of a filter leave that filter out, and adult titles take asking for.
func TestWallCounts(t *testing.T) {
	titles := []model.Title{
		{Key: "m:a", Name: "The Harbor", Year: 1994, Genres: []string{"Drama"}, Langs: []string{"en"}, Rating: 8},
		{Key: "m:b", Name: "Bridge", Year: 1995, Genres: []string{"Comedy", "Drama"}, Langs: []string{"en", "fr"}, Rating: 6},
		{Key: "m:c", Name: "1917", Year: 2019, Genres: []string{"War"}, Langs: []string{"fr"}, Rating: 8, UHD: true},
		{Key: "m:d", Name: "Closed Doors", Year: 2019, Genres: []string{"Drama"}, Langs: []string{"en"}, Adult: true},
	}
	reach := make([]Reach, len(titles))
	for i := range titles {
		reach[i] = titleReach(&titles[i])
	}
	var w Wall
	w.build(titles, 0, reach, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	say := func(p Page) string {
		s := fmt.Sprint(p.Total, " ")
		for _, i := range p.Items {
			s += titles[i].Key[2:]
		}
		for _, l := range [][]Count{p.Genres, p.Decades, p.Langs} {
			s += " |"
			for _, c := range l {
				s += fmt.Sprintf(" %s%d", c.ID, c.N)
			}
		}
		for _, j := range p.Jumps {
			s += fmt.Sprintf(" %s@%d", j.Name, j.At)
		}
		return s
	}
	for want, f := range map[string]Filter{
		"3 cba | drama2 comedy1 war1 | 20101 19902 | en2 fr2 #@0 B@1 H@2": {Sort: ByName, Reach: Everyone, Limit: 9},
		"2 ab | drama2 comedy1 | 19902 | en2 fr1":                         {Sort: ByRating, Genre: "drama", Langs: []string{"en"}, Reach: Everyone, Limit: 9},
		"1 d | drama1 | 20101 | en1":                                      {Genre: "adult", Reach: Everyone, Limit: 9},
		"0  | drama2 comedy1 war1 | |":                                    {Genre: "adult", Reach: Family, Limit: 9},
	} {
		if got := say(w.Ask(f)); got != want {
			t.Errorf("%+v:\n got %s\nwant %s", f, got, want)
		}
	}
	if p := w.Ask(Filter{Sort: ByName, Offset: 1, Limit: 1, Reach: Everyone}); p.Total != 3 || len(p.Items) != 1 || p.Genres != nil {
		t.Errorf("second page: %+v", p)
	}
}

func TestReachIsAListOfWhatIsAllowed(t *testing.T) {
	for _, c := range []struct {
		name   string
		genres []string
		want   Reach
	}{
		{"Harbor Pups", []string{"Kids", "Animation"}, Kids}, {"Home for Winter", []string{"Family", "Comedy"}, Kids}, {"South Park: The Harbor", []string{"Animation", "Kids"}, Family},
		{"The Doll", []string{"Family", "Horror"}, Family}, {"Sketches", []string{"Animation", "Comedy"}, Family}, {"Blade School", []string{"Anime", "Family"}, Family}, {"Nameless", nil, Family},
	} {
		if got := titleReach(&model.Title{Name: c.name, Genres: c.genres}); got != c.want {
			t.Errorf("%s %v: reach %d, want %d", c.name, c.genres, got, c.want)
		}
	}
	if titleReach(&model.Title{Name: "Harbor Pups", Genres: []string{"Kids"}, Adult: true}) != Everyone {
		t.Error("adult is adult")
	}
	if channelReach(&model.Channel{Name: "Toons", Hue: model.HueKids}) != Kids || channelReach(&model.Channel{Name: "Adult Swim", Hue: model.HueKids}) != Family {
		t.Error("channels")
	}
}

// A search finds what is over for as long as its channel can play it, and no longer: the news of a week on
// channels that keep nothing would fill the index for nobody.
func TestTheIndexReachesAsFarBackAsAChannelKeeps(t *testing.T) {
	w := newWorld(t)
	w.at = time.Now() // the index goes by the clock of the house
	w.e.Edit(func() {
		w.e.Channel("USA | NEWS", "US - LANTERN MOVIES HD", 2)
		n := len(w.e.Live)
		w.e.Program(n, "Copper Kettle", w.at.Add(-31*time.Hour), w.at.Add(-30*time.Hour))
		w.e.Program(n, "Silver Spoon", w.at.Add(-61*time.Hour), w.at.Add(-60*time.Hour))
		w.e.Program(1, "Copper Ladle", w.at.Add(-31*time.Hour), w.at.Add(-30*time.Hour))
	})
	w.all()
	for q, want := range map[string]string{"copper kettle": "past", "silver spoon": "", "copper ladle": ""} {
		got := ""
		for _, g := range w.c.Current().Index().Query(q, search.Options{Now: w.at, Replay: func(string, int64, int64) bool { return true }}).Groups {
			if len(g.Hits) > 0 && strings.EqualFold(g.Hits[0].Title, q) {
				got = g.ID
			}
		}
		if got != want {
			t.Errorf("%s is in %q, want %q", q, got, want)
		}
	}
}
