package browse

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/catalog/catalogtest"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
)

func TestWhichShowingsMakeAnEvening(t *testing.T) {
	const now = 1_800_000_000 // on a quarter of an hour
	at := func(what string, kind int, channel int32, from, to int, fits float64) showing {
		return showing{what: what, channel: channel, start: now + int64(from)*60, stop: now + int64(to)*60, kind: kind, fits: fits, like: what}
	}
	over := func(s showing) showing { s.back = true; return s }
	like := func(s showing, x string) showing { s.like = x; return s }
	// Three that are always there, so that there is a row.
	rest := []showing{at("x", aFilm, 91, 30, 120, 0.5), at("y", aShow, 92, 30, 60, 0.45), at("z", aGame, 93, 30, 120, 0.4)}
	for _, c := range []struct {
		name  string
		all   []showing
		after int // minutes
		want  string
	}{
		{"too few to be a row", rest, 0, ""},
		{"what fits best comes first", append(rest, at("a", aFilm, 1, 30, 150, 0.7)), 0, "a@30 x@30 y@30 z@30"},
		{"soon beats half over", append(rest, at("half", aShow, 1, -28, 32, 0.9), at("soon", aShow, 2, 15, 75, 0.9)), 0, "soon@15 half@-28 x@30 z@30 y@30"},
		{"soon beats late in the evening", append(rest, at("late", aFilm, 1, 270, 390, 0.8), at("soon", aShow, 2, 15, 75, 0.6)), 0, "soon@15 x@30 y@30 z@30 late@270"},
		{"what they asked for comes first at any hour before bed", append(rest, at("team", aGame, 1, 90, 240, fitsAsked)), 0, "team@90 x@30 y@30 z@30"},
		{"a film that began 40 minutes ago is over for whoever missed it", append(rest, at("film", aFilm, 1, -40, 80, 0.9)), 0, ""},
		{"unless it can be started over", append(rest, over(at("film", aFilm, 1, -40, 80, 0.9))), 0, "film@-40 x@30 y@30 z@30"},
		{"a game can be joined", append(rest, at("game", aGame, 1, -60, 90, 0.9)), 0, "game@-60 x@30 y@30 z@30"},
		{"nothing for its last minutes", append(rest, at("end", aGame, 1, -100, 9, 0.9)), 0, ""},
		{"one showing of a thing, the best", append(rest, at("a", aShow, 1, -25, 35, 0.7), at("a", aShow, 2, 35, 95, 0.7), at("a", aShow, 3, 240, 300, 0.7)), 0, "a@35 x@30 y@30 z@30"},
		{"of equals the first", append(rest, at("a", aShow, 2, 30, 95, 0.7), at("a", aShow, 1, 15, 75, 0.7)), 0, "a@15 x@30 y@30 z@30"},
		{"two from a channel", append(rest, at("a", aFilm, 1, 0, 90, 0.9), at("b", aShow, 1, 90, 120, 0.8), at("c", aGame, 1, 120, 180, 0.8)), 0, "a@0 b@90 x@30 y@30 z@30"},
		{"two of the news", append(rest, at("n1", aNews, 1, 0, 30, 0.9), at("n2", aNews, 2, 0, 30, 0.9), at("n3", aNews, 3, 0, 30, 0.9)), 0, "n1@0 n2@0 x@30 y@30 z@30"},
		{"three for one reason", append(rest, like(at("a", aFilm, 1, 0, 90, 0.9), "q"), like(at("b", aFilm, 2, 0, 90, 0.9), "q"), like(at("c", aFilm, 3, 0, 90, 0.9), "q"), like(at("d", aFilm, 4, 0, 90, 0.9), "q")), 0, "a@0 b@0 c@0 y@30 z@30 x@30"},
		{"kinds take turns when they fit alike", []showing{at("a", aFilm, 1, 0, 90, 0.6), at("b", aFilm, 2, 0, 90, 0.59), at("c", aShow, 3, 0, 60, 0.58), at("d", aGame, 4, 0, 90, 0.57)}, 0, "a@0 c@0 d@0 b@0"},
		{"a show that runs all evening is no news", append(rest, at("rerun", aShow, 1, 0, 30, 0.5), at("rerun", aShow, 1, 30, 60, 0.5), at("rerun", aShow, 1, 60, 90, 0.5), at("rerun", aShow, 1, 90, 120, 0.5), at("rerun", aShow, 1, 120, 150, 0.5), at("rerun", aShow, 1, 150, 180, 0.5)), 0, "x@30 y@30 z@30 rerun@0"},
		{"and it holds still for a quarter of an hour", append(rest, at("half", aShow, 1, -10, 90, 0.36), at("soon", aShow, 2, 65, 105, 0.36)), 0, "x@30 y@30 z@30 half@-10 soon@65"},
		{"to its last minute", append(rest, at("half", aShow, 1, -10, 90, 0.36), at("soon", aShow, 2, 65, 105, 0.36)), 14, "x@30 y@30 z@30 half@-10 soon@65"},
	} {
		var got []string
		for _, i := range dealEvening(now+int64(c.after)*60, slices.Clone(c.all)) {
			s := c.all[i]
			got = append(got, fmt.Sprintf("%s@%d", s.what, (s.start-now)/60))
		}
		if s := strings.Join(got, " "); s != c.want {
			t.Errorf("%s: %q, want %q", c.name, s, c.want)
		}
	}
}

func TestFiller(t *testing.T) {
	for title, want := range map[string]bool{
		"Paid Programming": true, "Paid Program: Shark Mops": true, "To Be Announced": true, "Sign Off": true, "Sign-Off": true, "Teleshopping": true, "Movie": true, "Local Programming": true,
		"No Information Available": true, "News": true, "": true,
		"The Movie Critic": false, "The Newsroom": false, "Evening News": false, "Survival of the Paid": false, "Programmed": false, "Show Boat": false,
	} {
		if filler(title) != want {
			t.Errorf("%q: filler is %v", title, !want)
		}
	}
}

// evenings is a house where a lot is on: films and shows that are in the library, on channels of its own.
func evenings(t *testing.T, more ...func(e *catalogtest.Engine)) *world {
	return newWorld(t, func(e *catalogtest.Engine) {
		for i, n := range []string{"HBO", "SHOWTIME", "STARZ", "AMC", "FX", "TNT", "TBS", "USA NETWORK", "BRAVO"} { // 9 to 17
			e.Channel("USA | ENTERTAINMENT", "US - "+n+" HD", 0)
			e.Movie("VOD | EN - CRIME", fmt.Sprintf("EN - Cold Case File %d - 2015", i), 2015, 8, evening.AddDate(0, -1, 0))
		}
		e.Show("SERIES | EN - REALITY", "EN - Raft Island", "Reality", 3)
		movie := `<category>Movie</category>`
		e.Entry(9, "Cold Case File 0", movie, evening.Add(-40*time.Minute), evening.Add(80*time.Minute))
		e.Entry(10, "Cold Case File 1", movie, evening.Add(30*time.Minute), evening.Add(150*time.Minute))
		e.Entry(11, "Cold Case File 2", movie, evening.Add(-5*time.Minute), evening.Add(100*time.Minute))
		e.Entry(12, "Cold Case File 3", movie, evening.Add(90*time.Minute), evening.Add(200*time.Minute))
		e.Entry(13, "Cold Case File 5", movie, evening.Add(45*time.Minute), evening.Add(180*time.Minute))
		e.Entry(17, "Cold Case File 6", movie, evening.Add(45*time.Minute), evening.Add(180*time.Minute))
		e.Entry(14, "Raft Island", "", evening.Add(30*time.Minute), evening.Add(150*time.Minute)) // a long one
		e.Entry(15, "Paid Programming", "", evening.Add(-30*time.Minute), evening.Add(60*time.Minute))
		e.Entry(16, "Something Nobody Knows", "", evening, evening.Add(60*time.Minute))
		for _, add := range more {
			add(e)
		}
	})
}

func (w *world) likesCrime() {
	for i := 5; i < 8; i++ {
		w.ok(w.st.AddWatch(ctx, "sam", fmt.Sprintf("m:cold-case-file-%d-2015", i), store.Snap{Title: "x"}))
	}
}

// told are the cards of the row as somebody reads them.
func told(h *api.Home) string {
	r := shelf(h, onForYou)
	if r == nil {
		return "no row"
	}
	var out []string
	for _, c := range r.Cards {
		s := c.Title + " (" + c.Why + ")"
		if c.On != nil {
			s = "*" + s
		}
		out = append(out, s)
	}
	slices.Sort(out)
	return strings.Join(out, ", ")
}

func TestOnForYou(t *testing.T) {
	w := evenings(t)
	if got := told(w.home()); got != "no row" {
		t.Errorf("somebody nobody knows gets %s", got)
	}
	w.likesCrime()
	w.ok(w.st.AddWatched(ctx, "sam", store.Watched{Key: "s:raft-island-2020/1/1", At: evening.Add(-24 * time.Hour).Unix(), Secs: 2400, Screen: "here"}))
	w.ok(w.st.AddWatch(ctx, "sam", "m:cold-case-file-0-2015", store.Snap{Title: "x"})) // it began 40 minutes ago
	h := w.home()
	got := told(h)
	for _, part := range []string{"Cold Case File 1 (", "*Cold Case File 2 (", "Cold Case File 6 (On your watchlist)", "Raft Island (You watch this)"} {
		if !strings.Contains(got, part) {
			t.Errorf("the evening lacks %q: %s", part, got)
		}
	}
	for _, part := range []string{"File 0 (", "Paid", "Nobody", "()"} {
		if strings.Contains(got, part) {
			t.Errorf("the evening has %q: %s", part, got)
		}
	}
	r := shelf(h, onForYou)
	if r.Title != "On for you tonight" || r.Cards[0].Title != "Raft Island" || r.Cards[0].Play != nil || r.Cards[0].Starts != evening.Add(30*time.Minute).Unix() {
		t.Errorf("%s begins with %+v", r.Title, r.Cards[0])
	}
	// A card says when it is over, so that it can stay until then, and which title it is, so that a "no" to that takes it.
	if c := r.Cards[0]; c.Ends != evening.Add(150*time.Minute).Unix() || c.About != "s:raft-island-2020" {
		t.Errorf("it ends at %d and is about %q", c.Ends, c.About)
	}

	// The reel has the film that began a while ago.
	w.h.reel["c:us:hbo"] = []model.Stretch{{From: evening.Add(-time.Hour), To: evening}}
	i := slices.IndexFunc(shelf(w.home(), onForYou).Cards, func(c api.Card) bool { return c.Title == "Cold Case File 0" })
	if i < 0 {
		t.Fatalf("what can be started over is not there: %s", told(w.home()))
	}
	if c := shelf(w.home(), onForYou).Cards[i]; !strings.HasPrefix(c.Why, "From the beginning. ") || c.Play == nil || c.Play.Start != evening.Add(-40*time.Minute).Unix() {
		t.Errorf("it says %q and plays %+v", c.Why, c.Play)
	}

	// A scrap of its beginning is not the film: somebody passed the channel, and pressing would show those minutes and no more.
	for name, s := range map[string]model.Stretch{
		"two minutes of its start":        {From: evening.Add(-41 * time.Minute), To: evening.Add(-38 * time.Minute)},
		"a reel that began after it did":  {From: evening.Add(-39 * time.Minute), To: evening},
		"a reel that stopped a while ago": {From: evening.Add(-time.Hour), To: evening.Add(-time.Minute)},
	} {
		w.h.reel["c:us:hbo"] = []model.Stretch{s}
		if got := told(w.home()); strings.Contains(got, "File 0 (") {
			t.Errorf("with %s: %s", name, got)
		}
	}
	clear(w.h.reel)

	// What they say no to, hide and leave out.
	w.ok(w.st.Judge(ctx, "sam", "s:raft-island-2020", true, store.Snap{})) // also when a long broadcast is no show by its length
	w.ok(w.st.Hide(ctx, "sam", "c:us:showtime", store.Snap{}))
	if got = told(w.home()); strings.Contains(got, "Raft") || strings.Contains(got, "File 1") || !strings.Contains(got, "File 2") {
		t.Errorf("not for them, or hidden: %s", got)
	}
	w.prefer(w.sam, func(p *api.Prefs) { p.Without = []string{"crime"} })
	if got = told(w.home()); got != "no row" {
		t.Errorf("without crime there is %s", got)
	}
	// By day it is called otherwise, and what is on tonight is too far away.
	w.prefer(w.sam, func(p *api.Prefs) { p.Without = nil })
	w.ok(w.st.Unhide(ctx, "sam", "c:us:showtime"))
	w.at = evening.Add(-4 * time.Hour)
	if r = shelf(w.home(), onForYou); r == nil || r.Title != "On for you today" {
		t.Errorf("in the afternoon: %+v", r)
	}
	w.at = evening.Add(-11 * time.Hour)
	if got = told(w.home()); got != "no row" {
		t.Errorf("in the morning: %s", got)
	}
}

// A game of theirs leads the row, and is on no other.
func TestAGameStandsOnceOnHome(t *testing.T) {
	w := evenings(t)
	w.likesCrime()
	w.ok(w.st.Follow(ctx, "sam", "t:nhl:buffalo-sabres", store.Snap{}))
	const game = "e:20261223:bruins-sabres"
	count := func() (n int) {
		for _, r := range w.home().Rows {
			for _, c := range r.Cards {
				n += btoi(c.Key == game)
			}
		}
		return n
	}
	first := func() api.Card { return shelf(w.home(), onForYou).Cards[0] }
	if c := first(); c.Key != game || c.Why != "Your team" || count() != 1 || len(row(w.home(), "tonight")) == 0 {
		t.Errorf("first is %s (%s), the game is there %d times; tonight has %v", c.Title, c.Why, count(), row(w.home(), "tonight"))
	}
	// Without the row, the game is where it was.
	w.prefer(w.sam, func(p *api.Prefs) { p.HomeRows = []string{"-" + onForYou} })
	if got := told(w.home()); got != "no row" || !slices.Contains(row(w.home(), "tonight"), game) {
		t.Errorf("they took the row away: %s, and tonight has %v", got, row(w.home(), "tonight"))
	}
	w.prefer(w.sam, func(p *api.Prefs) { p.HomeRows = []string{onForYou} })
	if h := w.home(); h.Rows[0].ID != onForYou {
		t.Errorf("they want it first, and first is %s", h.Rows[0].ID)
	}
	// Once it is on it leads the page.
	w.at = evening.Add(65 * time.Minute)
	if h := w.home(); h.Lead.Card.Key != game || count() != 0 {
		t.Errorf("the lead is %s, and the game is there %d times more", h.Lead.Card.Key, count())
	}
}

// What follows a game that may take longer than anybody thought is not the game.
func TestWhatIsTheGame(t *testing.T) {
	e := &model.Event{Start: evening, Stop: evening.Add(3 * time.Hour)}
	for name, c := range map[string]struct {
		after, long time.Duration
		flags       uint8
		want        bool
	}{
		"the game":                         {0, 3 * time.Hour, 0, true},
		"the game with a few words before": {-10 * time.Minute, 3 * time.Hour, 0, true},
		"the show after it":                {150 * time.Minute, time.Hour, 0, false},
		"sport while it is on":             {150 * time.Minute, time.Hour, model.FlagSport, true},
		"sport after it":                   {180 * time.Minute, time.Hour, model.FlagSport, false},
		"the show before it":               {-time.Hour, time.Hour, 0, false},
	} {
		p := &model.Program{Start: evening.Add(c.after).Unix(), Stop: evening.Add(c.after + c.long).Unix(), Flags: c.flags}
		if got := isGame(p, e); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// A kid gets what the guide and the library allow, on the channels they have (T4).
func TestOnForAKid(t *testing.T) {
	w := newWorld(t, func(e *catalogtest.Engine) {
		for i, n := range []string{"NICKELODEON", "CARTOON NETWORK", "NICK JR", "DISNEY JUNIOR", "DISNEY XD", "HBO"} { // 9 to 14
			e.Channel("USA | KIDS", "US - "+n+" HD", 0)
			e.Movie("VOD | EN - KIDS & FAMILY", fmt.Sprintf("EN - Puppy Town %d - 2015", i), 2015, 8, evening.AddDate(0, -1, 0))
		}
		for i := range 4 {
			e.Entry(9+i, fmt.Sprintf("Puppy Town %d", i), `<category>Movie</category>`, evening.Add(time.Duration(i)*20*time.Minute), evening.Add(150*time.Minute))
		}
		e.Entry(13, "Puppy Town 4", `<category>Movie</category><rating system="VCHIP"><value>TV-MA</value></rating>`, evening, evening.Add(120*time.Minute))
		e.Entry(14, "Puppy Town 5", `<category>Movie</category>`, evening, evening.Add(120*time.Minute)) // on a channel that is not for them
	})
	theo := w.kid()
	for _, k := range []string{"m:puppy-town-0-2015", "m:puppy-town-1-2015", "m:puppy-town-2-2015", "m:puppy-town-3-2015", "m:puppy-town-4-2015", "m:puppy-town-5-2015"} {
		w.ok(w.st.AddWatch(ctx, "theo", k, store.Snap{Title: "x"}))
	}
	w.ok(w.st.AddFavorite(ctx, "theo", "c:us:hbo", store.Snap{}))
	h, err := w.b.Home(ctx, theo)
	w.ok(err)
	const why = " (On your watchlist)"
	if got, want := told(h), "*Puppy Town 0"+why+", Puppy Town 1"+why+", Puppy Town 2"+why+", Puppy Town 3"+why; got != want {
		t.Errorf("a kid gets %s\nwant %s", got, want)
	}
}

// What is under way is where it is gone on with, and not here a second time.
func TestWhatIsUnderWayIsNotOffered(t *testing.T) {
	w := evenings(t, func(e *catalogtest.Engine) {
		e.Entry(12, "Raft Island", `<episode-num system="onscreen">S1 E2</episode-num>`, evening, evening.Add(60*time.Minute))
	})
	w.likesCrime()
	for i := 1; i < 4; i++ {
		w.ok(w.st.AddWatch(ctx, "sam", fmt.Sprintf("m:cold-case-file-%d-2015", i), store.Snap{Title: "x"}))
	}
	w.ok(w.st.AddWatch(ctx, "sam", "m:cold-case-file-6-2015", store.Snap{Title: "x"}))
	w.ok(w.st.AddWatched(ctx, "sam", store.Watched{Key: "s:raft-island-2020/1/1", At: evening.Add(-24 * time.Hour).Unix(), Secs: 2400, Screen: "here"}))
	w.watch("m:cold-case-file-1-2015", 0.4, 20*time.Hour) // leads the page
	w.watch("m:cold-case-file-3-2015", 0.4, 30*time.Hour) // waits in Continue watching
	w.watch("s:raft-island-2020/1/2", 0.4, 31*time.Hour)  // and so does an episode that is on tonight
	h := w.home()
	got := told(h)
	if h.Lead.Card.Key != "m:cold-case-file-1-2015" || !slices.Contains(row(h, "continue"), "m:cold-case-file-3-2015") {
		t.Fatalf("the lead is %s and Continue watching has %v", h.Lead.Card.Key, row(h, "continue"))
	}
	if !strings.Contains(got, "File 2 (") || strings.Contains(got, "File 1 (") || strings.Contains(got, "File 3 (") {
		t.Errorf("the evening has %s", got)
	}
	// The show is still theirs: what is offered is another showing than the episode that waits.
	r := shelf(h, onForYou)
	if i := slices.IndexFunc(r.Cards, func(c api.Card) bool { return c.Title == "Raft Island" }); i < 0 || r.Cards[i].Key != "c:us:tnt" {
		t.Errorf("Raft Island is on TNT: %s", got)
	}
}

// A double episode is too long to be taken for its show by its length, and is that show all the same.
func TestAShowStandsOnce(t *testing.T) {
	islands := []string{"Rope Island", "Reef Island", "Sand Island"}
	w := evenings(t, func(e *catalogtest.Engine) {
		for _, n := range islands {
			e.Show("SERIES | EN - REALITY", "EN - "+n, "Reality", 1)
		}
		e.Entry(12, "Raft Island", "", evening, evening.Add(60*time.Minute)) // an ordinary one, beside the long one
	})
	for _, n := range islands {
		w.ok(w.st.AddWatch(ctx, "sam", "s:"+strings.ReplaceAll(strings.ToLower(n), " ", "-")+"-2020", store.Snap{Title: n}))
	}
	for i := range 3 {
		w.ok(w.st.AddWatch(ctx, "sam", fmt.Sprintf("m:cold-case-file-%d-2015", i+1), store.Snap{Title: "x"}))
	}
	if got := told(w.home()); !strings.Contains(got, "Raft Island (Like ") {
		t.Fatalf("the ordinary one is not there by taste: %s", got)
	}
	long := evening.Add(30 * time.Minute).Unix()
	w.ok(w.st.SetReminder(ctx, store.Reminder{Profile: "sam", Key: fmt.Sprintf("c:us:tnt@%d", long), Channel: "c:us:tnt", Title: "Raft Island", Start: long}))
	if got := told(w.home()); strings.Count(got, "Raft Island") != 1 || !strings.Contains(got, "Raft Island (You asked for a reminder)") {
		t.Errorf("with a reminder on the long one: %s", got)
	}
}

// What the guide dates from before a show began is another show of that name.
func TestAnOlderShowIsAnother(t *testing.T) {
	w := evenings(t, func(e *catalogtest.Engine) {
		e.Entry(12, "Raft Island", `<date>1961</date>`, evening, evening.Add(60*time.Minute))                          // by its name
		e.Entry(13, "The Ninth Floor", `<date>1961</date>`, evening.Add(-10*time.Minute), evening.Add(40*time.Minute)) // by the library's reading of it
		e.Entry(16, "Harbor Lights", `<date>2024</date>`, evening.Add(60*time.Minute), evening.Add(120*time.Minute))   // an episode of this one
	})
	w.likesCrime()
	for _, k := range []string{"s:raft-island-2020", "s:ninth-floor-2020", "s:harbor-lights-2020"} {
		w.ok(w.st.AddWatched(ctx, "sam", store.Watched{Key: k + "/1/1", At: evening.Add(-24 * time.Hour).Unix(), Secs: 2400, Screen: "here"}))
	}
	for i := 1; i < 5; i++ {
		w.ok(w.st.AddWatch(ctx, "sam", fmt.Sprintf("m:cold-case-file-%d-2015", i), store.Snap{Title: "x"}))
	}
	h := w.home()
	got := told(h)
	if strings.Contains(got, "Ninth Floor") || !strings.Contains(got, "Harbor Lights (You watch this)") {
		t.Errorf("the evening has %s", got)
	}
	r := shelf(h, onForYou)
	if i := slices.IndexFunc(r.Cards, func(c api.Card) bool { return c.Title == "Raft Island" }); i < 0 || r.Cards[i].Key != "c:us:tnt" {
		t.Errorf("Raft Island of this century is on TNT: %s", got)
	}
}

// A reminder set in the guide names the channel and the hour. Where a game is on there, it is a reminder for the game.
func TestAGameAskedForInTheGuide(t *testing.T) {
	start := evening.Add(time.Hour)
	w := evenings(t, func(e *catalogtest.Engine) {
		e.Entry(2, "NHL Hockey", `<sub-title>Boston Bruins at Buffalo Sabres</sub-title><category>Sports event</category><live/>`, start, start.Add(3*time.Hour))
	})
	w.likesCrime()
	for i := 1; i < 5; i++ {
		w.ok(w.st.AddWatch(ctx, "sam", fmt.Sprintf("m:cold-case-file-%d-2015", i), store.Snap{Title: "x"}))
	}
	const game = "e:20261223:bruins-sabres"
	why := func() string {
		for _, c := range shelf(w.home(), onForYou).Cards {
			if c.Key == game {
				return c.Why
			}
		}
		return ""
	}
	if got := why(); got != "" {
		t.Fatalf("before anybody asked: %s", got)
	}
	const on = "c:us:espn" // as the guide keeps it: the channel and the hour, not the game
	w.ok(w.st.SetReminder(ctx, store.Reminder{Profile: "sam", Key: fmt.Sprintf("%s@%d", on, start.Unix()), Channel: on, Title: "NHL Hockey", Start: start.Unix()}))
	if got := why(); got != "You asked for a reminder" {
		t.Errorf("asked for on %s, the game says %q", on, got)
	}
}

// What the taste may say for what it chose.
func TestWhatCanBeSaid(t *testing.T) {
	film := func(genres ...string) *model.Title { return &model.Title{Kind: model.Film, Genres: genres} }
	liked := []string{"thriller", "science-fiction"}
	for name, c := range map[string]struct {
		t, like *model.Title
		fits    float64
		want    string
	}{
		"of one kind":                     {film("Action", "Crime"), film("Crime", "Drama"), 0.5, "like"},
		"only drama in common":            {film("Drama", "Comedy"), film("Drama", "Crime"), 0.5, ""},
		"classics, both":                  {film("Classic", "Western"), film("Classic", "Horror"), 0.5, ""},
		"common only further down":        {film("Comedy", "Romance", "Crime"), film("Horror", "Crime"), 0.5, ""},
		"further down in the liked one":   {film("Crime"), film("Comedy", "Romance", "Crime"), 0.5, ""},
		"a show is not like a film":       {film("Crime"), &model.Title{Kind: model.Show, Genres: []string{"Crime"}}, 0.5, ""},
		"then the kind of story":          {film("Drama", "Thriller"), film("Drama", "Horror"), 0.5, "thriller"},
		"a comedy with a bit of the kind": {film("Comedy", "Science Fiction"), nil, 0.5, ""},
		"too little for the kind alone":   {film("Thriller"), nil, fitsPlain - 0.05, ""},
	} {
		like, kind := because(c.t, c.like, c.fits, liked)
		got := kind
		if like != nil {
			got = "like"
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// Half of everything is a drama: that two films are is no reason to name one for the other.
func TestADramaIsLikeNoOther(t *testing.T) {
	w := evenings(t, func(e *catalogtest.Engine) {
		for i := range 4 {
			e.Movie("VOD | EN - DRAMA", fmt.Sprintf("EN - Quiet Harbor %d - 2015", i), 2015, 8, evening.AddDate(0, -1, 0))
		}
		e.Entry(12, "Quiet Harbor 3", `<category>Movie</category>`, evening, evening.Add(80*time.Minute))
	})
	w.likesCrime()
	for i := range 3 {
		w.ok(w.st.AddWatch(ctx, "sam", fmt.Sprintf("m:quiet-harbor-%d-2015", i), store.Snap{Title: "x"}))
	}
	if got := told(w.home()); got == "no row" || strings.Contains(got, "Quiet Harbor 3 (") {
		t.Errorf("the evening has %s", got)
	}
}
