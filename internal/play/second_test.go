package play

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
)

func (l *fakeLive) Tight() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.tight
}

func (l *fakeLive) Channels() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []string
	for ch := range l.spans {
		out = append(out, ch)
	}
	return out
}

func (f *fakeRecs) List(model.Viewer) []api.Recording {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []api.Recording
	for _, r := range f.all {
		out = append(out, r)
	}
	return out
}

// On says who is on a screen, going by who is online.
func (h *fakeHub) On(screen string) (model.Viewer, bool) {
	for _, v := range h.Online() {
		if v.Screen == screen {
			return v, true
		}
	}
	return model.Viewer{}, false
}

func with(s *api.Session) func(*api.PlayRequest) {
	return func(r *api.PlayRequest) { r.Beside = s.ID }
}
func replace(s *api.Session) func(*api.PlayRequest) {
	return func(r *api.PlayRequest) { r.Replace = s.ID }
}
func private(r *api.PlayRequest)  { r.Private = true }
func external(r *api.PlayRequest) { r.External = true }

// refused presses play and expects a sentence and no sheet.
func (h *home) refused(who model.Viewer, code, key string, opt ...func(*api.PlayRequest)) {
	h.t.Helper()
	s, c, err := h.press(who, key, opt...)
	no, ok := errors.AsType[*Problem](err)
	if s != nil || c != nil || !ok || no.Code != code {
		h.t.Fatalf("%s plays %s: want %s, got %+v %+v %v", who.Name, key, code, s, c, err)
	}
}

// on are the sessions of a screen that go on.
func (h *home) on(screen string) (keys []string) {
	h.p.mu.Lock()
	defer h.p.mu.Unlock()
	for _, s := range h.p.pictures(screen, nil) {
		keys = append(keys, s.item.key)
	}
	slices.Sort(keys)
	return keys
}

// alive beats every session of a screen for a while.
func (h *home) alive(who model.Viewer, d time.Duration, ss ...*api.Session) {
	h.t.Helper()
	for range int(d / (5 * time.Second)) {
		time.Sleep(5 * time.Second)
		for _, s := range ss {
			h.beat(who, s, api.Beat{Pos: float64(time.Now().Unix()), State: "playing", Played: 5})
		}
	}
}

func (h *home) recorded(id int64, channel string) string {
	h.under(func() {
		if h.recs.all == nil {
			h.recs.all = map[int64]api.Recording{}
		}
		h.recs.all[id] = api.Recording{ID: id, Channel: channel, State: "done", Start: time.Now().Add(-2 * time.Hour).Unix(), Stop: time.Now().Add(-time.Hour).Unix(),
			Card: api.Card{Key: recordingKey(api.Recording{ID: id}), Kind: "recording", Title: "Quiz Night"}}
	})
	return recordingKey(api.Recording{ID: id})
}

func (h *home) here(sources ...model.SourceID) {
	for _, src := range sources {
		h.films.set(src, func(s *model.FilmStatus) { s.Complete = true })
	}
}

// A second picture leaves the first one on, shows what is in the house, and takes the line from nobody.
func TestASecondPicture(t *testing.T) {
	inHome(t, func(h *home) {
		rec := h.recorded(1, "c:us:cnn")
		first := h.play(sam, "c:us:espn")
		second := h.play(sam, rec, with(first))
		if got := h.on("desk"); !slices.Equal(got, []string{"c:us:espn", rec}) {
			t.Fatalf("on: %v", got)
		}
		// What would need the line says so, and offers to stop nothing, whatever is pressed.
		for _, choice := range []string{"", "switch", "start-now", "ask", "after", "notify"} {
			h.refused(sam, "needs_line", "c:us:cnn", with(first), choose(choice))
		}
		h.refused(sam, "needs_line", "m:dune-2021", with(first))
		h.alive(sam, 30*time.Second, first, second)
		if use := h.line.Status().Use; use.Channel != "c:us:espn" || len(use.Viewers) != 1 {
			t.Fatalf("the line is %+v", use)
		}
		// A film whose copy is here needs nothing.
		h.here("movie:9")
		third := h.play(sam, "m:heat-1995", with(second))
		// The same channel again joins it: nothing more comes in.
		fourth := h.play(sam, "c:us:espn", with(first))
		if !fourth.Joined || len(fourth.With) != 0 || h.opens("live:espn0") != 1 {
			t.Errorf("joined %v, with %v, opened %d times", fourth.Joined, fourth.With, h.opens("live:espn0"))
		}
		h.refused(sam, "pictures_full", rec, with(first))
		// Anybody else is told of one screen, not of four.
		if l := h.p.LineFor(ada); len(l.Viewers) != 1 || l.Say != "Desk: ESPN" {
			t.Errorf("the lamp: %+v", l)
		}
		// An ordinary press ends every picture, as it always has.
		last := h.play(sam, rec)
		if got := h.on("desk"); !slices.Equal(got, []string{rec}) || h.p.of(sam, third.ID) != nil {
			t.Errorf("on: %v after %s", got, last.ID)
		}
	})
}

// The first picture changes channel, or goes, while the second lives off the same feed.
func TestTheFeedAPictureLivesOff(t *testing.T) {
	inHome(t, func(h *home) {
		first := h.play(sam, "c:us:espn")
		second := h.play(sam, "c:us:espn", with(first))
		// The second one brought nothing in, so it may not change what comes in.
		h.refused(sam, "needs_line", "c:us:cnn", with(first), replace(second))
		if got := h.on("desk"); len(got) != 2 {
			t.Fatalf("a refused change took a picture away: %v", got)
		}
		third := h.play(sam, "c:us:cnn", with(second), replace(first))
		h.alive(sam, 20*time.Second, second, third)
		// The second one stays, with what is on the disk, and is told why nothing more comes.
		if got := h.on("desk"); !slices.Equal(got, []string{"c:us:cnn", "c:us:espn"}) {
			t.Fatalf("on: %v, %+v", got, h.p.whyStopped("desk", second.ID))
		}
		if n := got[api.Notice](h.hub, "desk"); len(n) == 0 || !strings.HasPrefix(n[len(n)-1].Say, "The live stream for ESPN ended.") {
			t.Errorf("notices %+v", n)
		}
		if use := h.line.Status().Use; use.Channel != "c:us:cnn" {
			t.Errorf("the line is %+v", use)
		}
	})
	inHome(t, func(h *home) {
		first := h.play(sam, "c:us:espn")
		second := h.play(sam, "c:us:espn", with(first))
		h.p.Stop(sam, first.ID)
		h.alive(sam, 30*time.Second, second)
		if use := h.line.Status().Use; use.Channel != "c:us:espn" {
			t.Fatalf("the line is %+v", use)
		}
		// It is now what brings that in: another one may not take it, and it may change it itself.
		h.refused(sam, "needs_line", "c:us:cnn", with(second))
		h.play(sam, "c:us:cnn", with(second), replace(second))
		if use := h.line.Status().Use; use.Channel != "c:us:cnn" {
			t.Errorf("the line is %+v", use)
		}
	})
}

// A second picture takes the line from nobody else either, and when somebody takes it from this screen,
// what does not need it stays.
func TestASecondPictureAndOthers(t *testing.T) {
	inHome(t, func(h *home) {
		rec := h.recorded(1, "c:us:abc")
		theirs := h.play(mila, "c:us:cnn")
		first := h.play(sam, rec)
		h.refused(sam, "needs_line", "c:us:espn", with(first))
		if h.p.of(mila, theirs.ID) == nil || h.line.Status().Use.Channel != "c:us:cnn" {
			t.Fatal("somebody else lost their picture")
		}
		// What somebody else has on is joined.
		second := h.play(sam, "c:us:cnn", with(first))
		if !second.Joined {
			t.Error("it did not join")
		}
	})
	// Another screen takes the line: the live picture ends, the recording stays.
	inHome(t, func(h *home) {
		rec := h.recorded(1, "c:us:abc")
		first := h.play(sam, "c:us:espn")
		second := h.play(sam, rec, with(first))
		h.alive(sam, 5*time.Second, first, second)
		h.sheet(ada, "c:us:cnn")
		h.play(ada, "c:us:cnn", choose("switch"))
		h.alive(sam, 20*time.Second, second)
		if got := h.on("desk"); !slices.Equal(got, []string{rec}) {
			t.Errorf("on: %v", got)
		}
		if why := h.p.whyStopped("desk", first.ID); why == nil || !strings.HasPrefix(why.Title, "Ada switched to CNN") {
			t.Errorf("stopped %+v", why)
		}
	})
}

// On a screen that comes first a second picture is still a second picture, and a child's is bound like any.
func TestSecondPicturesOfAChildAndOfAFirstScreen(t *testing.T) {
	inHome(t, func(h *home) {
		tv := ada
		tv.First = true
		rec := h.recorded(1, "c:us:abc")
		h.play(sam, "c:us:cnn")
		first := h.play(tv, rec)
		h.refused(tv, "needs_line", "c:us:espn", with(first))
		if h.line.Status().Use.Channel != "c:us:cnn" {
			t.Fatal("a second picture took the line")
		}
		h.hide("c:us:espn")
		mine := h.play(mila, rec)
		if _, _, err := h.press(mila, "c:us:espn", with(mine)); !errors.Is(err, errNotAllowed) {
			t.Errorf("a child got %v", err)
		}
		if _, _, err := h.press(mila, "c:us:cnn", private); !errors.Is(err, errKidPrivate) {
			t.Errorf("a child watched privately: %v", err)
		}
	})
}

// "Still watching?" is one question a screen, and a screen that goes silent loses all of its pictures.
func TestStillWatchingIsAskedOnce(t *testing.T) {
	inHome(t, func(h *home) {
		rec := h.recorded(1, "c:us:abc")
		h.here("movie:9")
		first := h.play(sam, "c:us:espn")
		second := h.play(sam, "m:heat-1995", with(first))
		third := h.play(sam, rec, with(first))
		h.alive(sam, untouched-time.Minute, first, second, third)
		h.beat(sam, third, api.Beat{Pos: 1, State: "playing", Touch: true}) // one press anywhere counts for all
		h.alive(sam, untouched-time.Minute, first, second, third)
		if h.open("desk") != nil {
			t.Fatal("asked too soon")
		}
		h.alive(sam, 2*time.Minute, first, second, third)
		asked := h.p.Prompts("desk")
		if len(asked) != 1 || asked[0].Title != "Still watching?" {
			t.Fatalf("asked %+v", asked)
		}
		if err := h.p.Answer(sam, asked[0].ID, "keep"); err != nil {
			t.Fatal(err)
		}
		h.alive(sam, untouched+time.Minute, first, second, third)
		if len(got[api.Prompt](h.hub, "desk")) != 2 {
			t.Errorf("asked %+v", got[api.Prompt](h.hub, "desk"))
		}
		time.Sleep(3 * time.Minute) // nobody answers, and nothing beats
		synctest.Wait()
		if got := h.on("desk"); len(got) != 0 || h.open("desk") != nil {
			t.Errorf("on: %v", got)
		}
		if h.line.Status().Grant != "" {
			time.Sleep(30 * time.Second)
			if st := h.line.Status(); st.Grant != "" {
				t.Errorf("the line is held: %+v", st.Use)
			}
		}
	})
}

// Fifteen minutes can be chosen, by the person or for the screen, beside the hours.
func TestStillWatchingInMinutes(t *testing.T) {
	for name, set := range map[string]func(h *home) func(*api.PlayRequest){
		"the screen's": func(*home) func(*api.PlayRequest) {
			return func(r *api.PlayRequest) { r.Still, r.StillMinutes = new(4), new(15) }
		},
		"the person's": func(h *home) func(*api.PlayRequest) {
			h.under(func() { h.store.prefs.StillMinutes = 15 })
			return func(*api.PlayRequest) {}
		},
	} {
		inHome(t, func(h *home) {
			s := h.play(sam, "c:us:espn", set(h))
			h.alive(sam, 14*time.Minute, s)
			if h.open("desk") != nil {
				t.Fatalf("%s: asked too soon", name)
			}
			h.alive(sam, 2*time.Minute, s)
			if h.open("desk") == nil {
				t.Errorf("%s: not asked after 15 minutes", name)
			}
		})
	}
	inHome(t, func(h *home) { // hours from an app that knows no minutes count before the person's minutes
		h.under(func() { h.store.prefs.StillMinutes = 15 })
		s := h.play(sam, "c:us:espn", func(r *api.PlayRequest) { r.Still = new(1) })
		h.alive(sam, 30*time.Minute, s)
		if h.open("desk") != nil {
			t.Error("asked before the hour")
		}
	})
}

// Nothing of what is watched privately is written down, and others read that something is on.
func TestWatchingPrivately(t *testing.T) {
	inHome(t, func(h *home) {
		s := h.play(sam, "c:us:espn", private)
		if !s.Private || !strings.HasPrefix(s.ID, "p.") {
			t.Fatalf("session %+v", s)
		}
		h.alive(sam, 5*time.Minute, s)
		h.beat(sam, s, api.Beat{Pos: float64(time.Now().Unix()), State: "playing", Chose: &api.TracksChoice{Audio: "fr"}})
		film := h.play(sam, "m:heat-1995", private, replace(s))
		h.watch(sam, film, 600, 3*time.Minute)
		h.beat(sam, film, api.Beat{Pos: 900, State: "paused", Act: "seek"})
		h.p.Stop(sam, film.ID)
		// A beat that was held up until the session was over, also after a restart.
		if _, err := h.p.Beat(t.Context(), sam, film.ID, api.Beat{Pos: 1000, State: "playing", Act: "seek", Key: "m:heat-1995"}); err != nil {
			t.Fatal(err)
		}
		h.under(func() {
			if len(h.store.places) != 0 || len(h.store.sittings) != 0 || len(h.store.screens) != 0 || len(h.store.tracks) != 0 {
				t.Errorf("written: places %v, history %v, channels %v, tracks %v", h.store.places, h.store.sittings, h.store.screens, h.store.tracks)
			}
		})
	})
	inHome(t, func(h *home) {
		h.under(func() {
			h.cat.programs["c:us:espn"] = []model.Program{{Start: time.Now().Unix() - 60, Stop: time.Now().Unix() + 3600, Title: "Cup Final"}}
		})
		s := h.play(sam, "c:us:espn", private)
		h.alive(sam, 10*time.Second, s)
		says := func(v any) string {
			b := jsonOf(t, v)
			for _, word := range []string{"ESPN", "c:us:espn", "Cup Final"} {
				if strings.Contains(b, word) {
					return word
				}
			}
			return ""
		}
		lamp := h.p.LineFor(ada)
		if w := says(lamp); w != "" || lamp.Say != "Desk: something" || lamp.Join != nil || lamp.Card != nil {
			t.Errorf("the lamp says %q: %+v", w, lamp)
		}
		if h.p.Playing("desk") != nil {
			t.Error("the list of screens names it")
		}
		sheet := h.sheet(ada, "c:us:cnn")
		if w := says(sheet); w != "" || sheet.Title != "Sam is watching something on Desk" || !slices.ContainsFunc(sheet.Options, func(o api.ConflictOption) bool { return o.ID == "switch" }) {
			t.Errorf("the sheet says %q: %+v", w, sheet)
		}
		if mine := h.p.LineFor(sam); mine.Card == nil || !mine.Mine {
			t.Errorf("its own screen reads %+v", mine)
		}
		h.play(ada, "c:us:cnn", choose("switch")) // a grown-up can still end it
		h.alive(sam, 10*time.Second)
		if why := h.p.whyStopped("desk", s.ID); why == nil {
			t.Fatal("it was not ended")
		}
	})
	inHome(t, func(h *home) { // beside somebody who watches the same openly, a private screen is not said to be on it
		h.play(ada, "c:us:espn")
		h.play(sam, "c:us:espn", private)
		synctest.Wait()
		for _, who := range []model.Viewer{ada, mila} {
			l := h.p.LineFor(who)
			if strings.Contains(jsonOf(t, l), "Desk") || strings.Contains(jsonOf(t, l), `"Sam`) {
				t.Errorf("%s reads %+v", who.Name, l)
			}
		}
		// A switch turned on while something plays counts from then on.
		h.p.Private("sofa", true)
		if l := h.p.LineFor(mila); l.Say != "Sofa: something" {
			t.Errorf("after the switch: %+v", l)
		}
	})
}

// Another app gets an address, sends no beats, and keeps it while it fetches.
func TestAnotherAppPlaysIt(t *testing.T) {
	inHome(t, func(h *home) {
		s := h.play(sam, "c:us:espn", external)
		if !s.External || !strings.HasPrefix(s.URL, "/m/") {
			t.Fatalf("session %+v", s)
		}
		for range 10 {
			time.Sleep(time.Minute)
			if code := h.get(s.URL); code != 200 {
				t.Fatalf("after %v: %d", time.Minute, code)
			}
		}
		if h.open("desk") != nil {
			t.Error("asked a screen that cannot answer")
		}
		time.Sleep(liveUnfetched + 5*time.Second)
		synctest.Wait()
		if code := h.get(s.URL); code != 410 {
			t.Errorf("the address still answers: %d", code)
		}
		time.Sleep(30 * time.Second)
		if st := h.line.Status(); st.Grant != "" {
			t.Errorf("the line is held: %+v", st.Use)
		}
	})
	inHome(t, func(h *home) { // somebody else picks themselves on the screen: it is over
		s := h.play(sam, "c:us:espn", external)
		time.Sleep(20 * time.Second)
		h.hub.mu.Lock()
		h.hub.online = []model.Viewer{{Profile: mila.Profile, Name: mila.Name, Screen: sam.Screen, Where: sam.Where}, ada}
		h.hub.mu.Unlock()
		time.Sleep(10 * time.Second)
		synctest.Wait()
		if code := h.get(s.URL); code != 410 {
			t.Errorf("the address still answers: %d", code)
		}
	})
	inHome(t, func(h *home) { // a child's channel stops where what is on stops being for them
		open := true
		h.under(func() { h.cat.hidden["grown-up"] = false })
		s := h.play(mila, "c:us:espn", external)
		if code := h.get(s.URL); code != 200 {
			t.Fatal(code)
		}
		h.hide("c:us:espn")
		open = false
		time.Sleep(10 * time.Second)
		synctest.Wait()
		if code := h.get(s.URL); code != 410 || open {
			t.Errorf("the address still answers: %d", code)
		}
	})
	inHome(t, func(h *home) { // and the next press on the screen ends it
		s := h.play(sam, "c:us:espn", external)
		h.play(sam, "c:us:cnn")
		if code := h.get(s.URL); code != 410 {
			t.Errorf("the address still answers: %d", code)
		}
	})
}

// A stretch of the past says what comes before and after it, up to where live is.
func TestOnThroughTheArchive(t *testing.T) {
	inHome(t, func(h *home) {
		start := time.Now().Add(-20 * time.Hour).Truncate(time.Hour)
		h.under(func() {
			h.cat.programs["c:us:abc"] = []model.Program{{Start: start.Unix(), Stop: start.Add(time.Hour).Unix(), Title: "First"}}
		})
		s := h.play(sam, "c:us:abc", from(start.Unix()))
		h.alive(sam, 5*time.Second, s) // it has a picture
		l := s.Live
		if l.After == nil || l.After.Live || l.After.Target.Start != start.Add(time.Hour).Unix() || l.After.Target.Stop != start.Add(7*time.Hour).Unix() || l.After.At != l.After.Target.Start {
			t.Fatalf("after %+v", l.After)
		}
		if l.Before == nil || l.Before.Target.Stop != start.Unix() || l.Before.Target.Start != start.Add(-stepBack).Unix() || l.Before.At != start.Unix() {
			t.Fatalf("before %+v", l.Before)
		}
		// Ready before this one is over: beside it, which gives up its connection for it and plays out what it has.
		next := h.play(sam, "c:us:abc", with(s), func(r *api.PlayRequest) { r.Target = l.After.Target })
		h.alive(sam, 10*time.Second, s, next)
		h.p.Stop(sam, s.ID)
		h.alive(sam, 10*time.Second, next)
		if next.Kind != "catchup" || h.p.of(sam, next.ID) == nil {
			t.Errorf("next %+v, stopped %+v", next, h.p.whyStopped("desk", next.ID))
		}
		// The last stretch goes on as the channel is now.
		last := h.play(sam, "c:us:abc", from(time.Now().Add(-5*time.Minute).Unix()), func(r *api.PlayRequest) { r.Target.Stop = time.Now().Add(-time.Minute).Unix() })
		if a := last.Live.After; a == nil || !a.Live || a.Target.Start != 0 {
			t.Errorf("after the last one %+v", a)
		}
	})
}

// A second picture of another stretch is no handover: it takes nothing.
func TestOnlyTheNextStretchGetsTheConnection(t *testing.T) {
	inHome(t, func(h *home) {
		first := h.play(sam, "c:us:abc")
		h.refused(sam, "needs_line", "c:us:abc", with(first), from(time.Now().Add(-5*time.Hour).Unix()))
	})
}

// When the disk makes the reel shorter, a screen is told once.
func TestNoRoomIsSaidOnce(t *testing.T) {
	inHome(t, func(h *home) {
		s := h.play(sam, "c:us:espn")
		if s.Live.Room != "" {
			t.Fatal("said with room enough")
		}
		h.alive(sam, 5*time.Second, s)
		h.under(func() { h.live.tight = true })
		r := h.beat(sam, s, api.Beat{Pos: float64(time.Now().Unix()), State: "playing"})
		if r.Live.Room != sayNoRoom {
			t.Errorf("beat %+v", r)
		}
		if r := h.beat(sam, s, api.Beat{Pos: float64(time.Now().Unix()), State: "playing"}); r.Live.Room != "" {
			t.Error("said twice")
		}
		if again := h.play(sam, "c:us:cnn", replace(s)); again.Live.Room != "" {
			t.Error("said again with the next channel")
		}
		if other := h.play(ada, "c:us:cnn"); other.Live.Room != sayNoRoom {
			t.Error("another screen has not heard it")
		}
	})
}

// Two pictures are not converted at once, and it is the first one that keeps its own.
func TestOneConversionBesideAnother(t *testing.T) {
	inHome(t, func(h *home) {
		h.here("movie:9", "movie:2")
		h.under(func() { h.films.remade = map[model.SourceID]bool{"movie:9": true, "movie:2": true} })
		first := h.play(sam, "m:heat-1995")
		h.refused(sam, "cannot_convert_both", "m:dune-2021", with(first))
		plain := h.play(sam, "c:us:espn", replace(first))
		second := h.play(sam, "m:dune-2021", with(plain)) // one is converted, beside one that is not
		_ = second
	})
	inHome(t, func(h *home) {
		h.here("movie:9", "movie:2")
		h.under(func() { h.films.remade = map[model.SourceID]bool{"movie:9": true, "movie:2": true} })
		first := h.play(sam, "c:us:espn")
		second := h.play(sam, "m:dune-2021", with(first))
		h.play(sam, "m:heat-1995", replace(first)) // the first one needs it after all
		synctest.Wait()
		if h.p.of(sam, second.ID) != nil {
			t.Error("the second picture goes on converting")
		}
		if n := h.p.whyStopped("desk", second.ID); n == nil || !strings.HasPrefix(n.Title, "The server is already converting a video.") {
			t.Errorf("stopped %+v", n)
		}
	})
}

// The picker offers only what would play.
func TestWhatCanStandBeside(t *testing.T) {
	inHome(t, func(h *home) {
		rec := h.recorded(1, "c:us:abc")
		h.here("movie:9")
		h.under(func() {
			h.cat.house = []api.Card{{Key: "m:heat-1995", Kind: "film"}, {Key: "m:dune-2021", Kind: "film"}}
			h.live.spans["c:us:cnn"] = []model.Stretch{{From: time.Now().Add(-time.Hour), To: time.Now().Add(-30 * time.Minute)}}
		})
		theirs := h.play(mila, "c:us:espn")
		first := h.play(sam, rec)
		b, err := h.p.Beside(t.Context(), sam, first.ID)
		if err != nil {
			t.Fatal(err)
		}
		var have []string
		for _, r := range b.Rows {
			for _, c := range r.Cards {
				have = append(have, r.ID+" "+c.Play.Key)
				if _, sheet, err := h.press(sam, c.Play.Key, with(first), func(q *api.PlayRequest) { q.Target = *c.Play }); err != nil || sheet != nil {
					t.Errorf("%s is offered and refused: %+v %v", c.Play.Key, sheet, err)
				}
				h.play(sam, rec) // one picture again
				first = h.play(sam, rec)
			}
		}
		if want := []string{"on c:us:espn", "reel c:us:cnn", "films m:heat-1995"}; !slices.Equal(have, want) {
			t.Errorf("offered %v, want %v", have, want)
		}
		if len(b.Rows) > 0 && b.Rows[0].Title != "Streaming now" { // it need not be another device's
			t.Errorf("what comes in is headed %q", b.Rows[0].Title)
		}
		_ = theirs
		a := h.play(sam, rec, with(first))
		c := h.play(sam, rec, with(first))
		h.play(sam, rec, with(a))
		if b, err = h.p.Beside(t.Context(), sam, c.ID); err != nil || b.Full != sayFourPictures || len(b.Rows) != 0 {
			t.Errorf("full: %+v %v", b, err)
		}
		if _, err := h.p.Beside(context.Background(), ada, c.ID); !errors.Is(err, errGone) {
			t.Errorf("another screen's: %v", err)
		}
	})
}

func jsonOf(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// get asks for the playlist of a session as another app would, with nothing but the address.
func (h *home) get(url string) int {
	h.t.Helper()
	w := httptest.NewRecorder()
	h.p.ServeHTTP(w, httptest.NewRequest("GET", url, nil))
	return w.Code
}

// The picker does not say what somebody else watches privately.
func TestThePickerKeepsAPrivateChannelToItself(t *testing.T) {
	inHome(t, func(h *home) {
		rec := h.recorded(1, "c:us:abc")
		h.under(func() {
			h.live.spans["c:us:espn"] = []model.Stretch{{From: time.Now().Add(-time.Hour), To: time.Now()}}
		})
		theirs := h.play(ada, "c:us:espn", private)
		h.alive(ada, 5*time.Second, theirs)
		first := h.play(sam, rec)
		b, err := h.p.Beside(t.Context(), sam, first.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got := jsonOf(t, b); strings.Contains(got, "c:us:espn") {
			t.Errorf("offered: %s", got)
		}
	})
}

// The hours of what is on the disk are a sentence with two times of day, so they have the twin that keeps the moments.
func TestTheHoursThatCanPlayBesideKeepTheirMoments(t *testing.T) {
	inHome(t, func(h *home) {
		rec := h.recorded(1, "c:us:abc")
		from, to := time.Now().Add(-time.Hour), time.Now().Add(-30*time.Minute)
		h.under(func() { h.live.spans["c:us:cnn"] = []model.Stretch{{From: from, To: to}} })
		first := h.play(sam, rec)
		b, err := h.p.Beside(t.Context(), sam, first.ID)
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(b.Rows, func(r api.Row) bool { return r.ID == "reel" })
		if i < 0 {
			t.Fatalf("no earlier hours: %+v", b.Rows)
		}
		c := b.Rows[i].Cards[0]
		if want := Stamp(from) + " to " + Stamp(to); c.SubTimed != want {
			t.Errorf("moments %q, want %q", c.SubTimed, want)
		}
		zone := h.p.o.Zone()
		if want := Clock(from.In(zone), false) + " to " + Clock(to.In(zone), false); c.Sub != want {
			t.Errorf("hours %q, want %q", c.Sub, want)
		}
	})
}

// Stretches that are never dropped do not add up past the limit.
func TestStretchesDoNotPileUp(t *testing.T) {
	inHome(t, func(h *home) {
		rec := h.recorded(1, "c:us:cnn")
		first := h.play(sam, rec)
		s := h.play(sam, "c:us:abc", with(first), from(time.Now().Add(-40*time.Hour).Unix()))
		h.alive(sam, 5*time.Second, first, s)
		opened := 2
		for range 5 {
			next, sheet, err := h.press(sam, "c:us:abc", with(s), func(r *api.PlayRequest) { r.Target = s.Live.After.Target })
			if err != nil || sheet != nil {
				break
			}
			opened++
			s = next
			h.alive(sam, 5*time.Second, first, s)
		}
		if opened != mostPictures+1 || len(h.on("desk")) != mostPictures+1 {
			t.Errorf("%d opened, %v on", opened, h.on("desk"))
		}
	})
}

// A channel may show only with its first picture that it has to be converted, long after the screen has its
// session and a second picture has been let in.
func TestAConversionFoundAfterTheAnswer(t *testing.T) {
	inHome(t, func(h *home) {
		h.here("movie:2")
		h.under(func() {
			h.films.remade = map[model.SourceID]bool{"movie:2": true}
			h.live.late["live:espn0"] = 6 * time.Second
			h.live.remade = map[model.SourceID]bool{"live:espn0": true}
		})
		first := h.play(sam, "c:us:espn")
		second := h.play(sam, "m:dune-2021", with(first)) // nobody knows yet
		time.Sleep(10 * time.Second)
		synctest.Wait()
		if h.p.of(sam, second.ID) != nil {
			t.Error("two pictures are converted at once")
		}
		if h.p.of(sam, first.ID) == nil {
			t.Error("the first picture went")
		}
		if n := h.p.whyStopped("desk", second.ID); n == nil || !strings.HasPrefix(n.Title, "The server is already converting a video.") {
			t.Errorf("stopped %+v", n)
		}
	})
}

// The second picture may still be opening at that moment: its press gets the sentence.
func TestAConversionFoundWhileTheSecondOpens(t *testing.T) {
	inHome(t, func(h *home) {
		h.under(func() {
			h.live.late["live:espn0"] = 4 * time.Second
			h.live.remade = map[model.SourceID]bool{"live:espn0": true}
		})
		first := h.play(sam, "c:us:espn")   // answers after 1.5 s
		time.Sleep(1500 * time.Millisecond) // the picture comes 1 s from now
		h.under(func() { h.live.known = true })
		h.refused(sam, "cannot_convert_both", "c:us:espn", with(first))
		if h.p.of(sam, first.ID) == nil {
			t.Error("the first picture went")
		}
	})
}
