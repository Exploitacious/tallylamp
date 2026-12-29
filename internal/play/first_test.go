package play

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// These are the cases of docs/LINE.md, "A screen that comes first".

// The living room's TV was left on Sam's profile, as a TV is, and the other app of shield() runs on the
// same box. The one in the bedroom is on a child's.
var (
	tv  = model.Viewer{Profile: "p1", Name: "Sam", Screen: "tv", Where: "Living room TV", Adult: true, First: true, Addr: "192.0.2.7"}
	bed = model.Viewer{Profile: "p2", Name: "Mila", Screen: "bed", Where: "Bedroom TV", First: true, Addr: "192.0.2.8"}
)

func withTVs(t *testing.T, fn func(h *home)) {
	t.Helper()
	inHome(t, func(h *home) {
		h.hub.mu.Lock()
		h.hub.online = append(h.hub.online, tv, bed)
		h.hub.mu.Unlock()
		fn(h)
	})
}

// unasked is a request nobody pressed for: the screen woke up.
func unasked(r *api.PlayRequest) { r.Again = true }

func confirms(c *api.Conflict) []string {
	var out []string
	for _, o := range c.Options {
		if o.Confirm != "" {
			out = append(out, o.ID+"|"+o.Confirm)
		}
	}
	return out
}

func TestTheFirstScreenGetsTheLine(t *testing.T) {
	withTVs(t, func(h *home) {
		s := h.play(sam, espn)
		at := h.watch(sam, s, 0, 10*time.Second)
		began := time.Now()
		h.play(tv, cnn)
		if d := time.Since(began); d > 2*time.Second {
			t.Errorf("after %v", d)
		}
		if h.open("desk") != nil {
			t.Error("Sam was asked")
		}
		st := stopped(t, h, "desk")
		if st == nil || st.Title != "Living room TV switched to CNN" || !st.Saved || len(st.Options) != 2 {
			t.Fatalf("Sam was told %+v", st)
		}
		too, back := st.Options[0], st.Options[1]
		if too.ID != "join" || too.Label != "Watch CNN too" || too.Target.Key != cnn {
			t.Errorf("%+v", too)
		}
		if back.ID != "switch" || back.Label != "Switch back" || back.Note != "Stops Living room TV; their place is kept" || !back.Stops ||
			back.Confirm != "Stop the living room TV now" || back.Target.Key != espn || back.Target.Start != int64(at) {
			t.Errorf("%+v to %+v", back, back.Target)
		}
		if h.place(sam, espn).Pos == 0 {
			t.Error("the place was not kept")
		}
		h.play(sam, espn, choose(back.ID)) // that sentence named the TV
	})
	withTVs(t, func(h *home) {
		h.hide(cnn)
		h.watch(mila, h.play(mila, espn), 0, 5*time.Second)
		h.play(tv, cnn)
		if st := stopped(t, h, "ipad"); st == nil || st.Title != "Living room TV switched to something else" || len(st.Options) != 0 {
			t.Errorf("Mila was told %+v", st)
		}
	})
}

func TestTheFirstScreenJoins(t *testing.T) {
	withTVs(t, func(h *home) {
		h.play(mila, espn)
		if s := h.play(tv, espn); !s.Joined || h.opens("live:espn0") != 1 {
			t.Errorf("%+v", s)
		}
	})
	// Another feed of the channel is only just being opened.
	withTVs(t, func(h *home) {
		h.under(func() { h.live.shy = true })
		h.play(sam, espn, func(r *api.PlayRequest) { r.Target.Source = "live:espn1" })
		h.play(tv, espn)
		if h.opens("live:espn0") != 0 || h.opens("live:espn1") != 1 || stopped(t, h, "desk") != nil {
			t.Error("took the line for a channel that was on")
		}
	})
}

func TestTheFirstScreenAndAMovieComingIn(t *testing.T) {
	withTVs(t, func(h *home) {
		s := h.play(mila, dune)
		h.under(func() { h.films.ahead["movie:2"] = 400 })
		h.watch(mila, s, 0, 10*time.Second)
		h.play(tv, espn)
		h.watch(mila, s, 10, 30*time.Second)
		if st := stopped(t, h, "ipad"); st != nil || h.open("ipad") != nil {
			t.Errorf("Mila was bothered: %+v", st)
		}
	})
	withTVs(t, func(h *home) { // little ahead: no question, and the movie plays on from what is here
		s := h.play(mila, dune)
		h.films.set("movie:2", func(f *model.FilmStatus) { f.ETA = time.Now().Add(3 * time.Minute) })
		h.play(tv, espn)
		h.watch(mila, s, 0, 5*time.Second)
		synctest.Wait()
		q := h.open("ipad")
		if q == nil || q.Title != "The rest of Dune is waiting for ESPN to finish." || len(q.Options) != 2 || q.Options[0].ID != "ask" {
			t.Fatalf("prompt %+v", q)
		}
		_ = h.p.Answer(mila, q.ID, "ask")
		synctest.Wait()
		if q = h.open("tv"); q == nil || q.Title != "Mila wants to watch Dune" || q.Default != "keep" {
			t.Errorf("prompt %+v", q)
		}
	})
}

func TestTheFirstScreenAndARecording(t *testing.T) {
	half := time.Date(2000, 1, 1, 7, 32, 0, 0, time.UTC)
	withTVs(t, func(h *home) { // an ordinary one gives way
		defer h.record(abc, "Jeopardy", half)()
		expect(t, h.sheet(tv, cnn, unasked), "Recording Jeopardy until 7:32 AM", "CNN has to wait until then.", "from-start|Watch from beginning", "live|Watch live",
			"stop-recording|Stop recording", "switch|Switch to CNN|Recording will resume when you stop watching", "notify|Notify me when it ends")
		h.play(tv, cnn)
	})
	withTVs(t, func(h *home) { // a must-have one is the one thing the screen is asked about
		defer h.record(abc, "Jeopardy", half)()
		h.line.Recording("live:abc0", &model.LineRecording{Title: "Jeopardy", Until: half, Must: true})
		expect(t, h.sheet(tv, cnn), "Recording Jeopardy until 7:32 AM", "CNN has to wait until then.", "from-start|Watch from beginning", "live|Watch live",
			"stop-recording|Stop recording", "notify|Notify me when it ends")
		expect(t, h.sheet(bed, cnn), "Recording Jeopardy until 7:32 AM", "CNN has to wait until then.", "from-start|Watch from beginning", "live|Watch live", "notify|Notify me when it ends")
		h.play(tv, cnn, choose("stop-recording"))
	})
}

// Somebody else wants what a screen that comes first has: join, ask, or a grown-up's two presses.
func TestWantingTheLineOfAFirstScreen(t *testing.T) {
	stops := "switch|Switch now|Stops Living room TV; their place is kept"
	withTVs(t, func(h *home) {
		s := h.play(tv, espn)
		h.watch(tv, s, 0, 10*time.Second)
		// It goes by Sam's profile, and nobody knows that it is Sam who sits there.
		c := h.sheet(sam, cnn)
		expect(t, c, "Living room TV is watching ESPN", "", "join|Join stream", "ask|Ask to switch", stops)
		if got := confirms(c); !slices.Equal(got, []string{"switch|Stop the living room TV now"}) {
			t.Errorf("the second press says %q", got)
		}
		expect(t, h.sheet(ada, cnn), "Sam is watching ESPN on Living room TV", "", "join|Join stream", "ask|Ask to switch", stops)
		expect(t, h.sheet(mila, cnn, choose("switch")), "Sam is watching ESPN on Living room TV", "", "join|Join stream", "ask|Ask to switch")

		ask := func(say string) *api.Conflict {
			go func() {
				synctest.Wait()
				q := h.open("tv")
				if q == nil || q.Title != "Sam wants to watch CNN" || q.Default != "keep" || q.Deadline != time.Now().Add(20*time.Second).Unix() {
					t.Errorf("prompt %+v", q)
					return
				}
				if say != "" {
					_ = h.p.Answer(tv, q.ID, say)
					return
				}
				h.watch(tv, s, 0, 15*time.Second)
			}()
			_, c, err := h.press(sam, cnn, choose("ask"))
			if err != nil {
				t.Fatal(err)
			}
			return c
		}
		expect(t, ask(""), "Living room TV is still watching.", "", "join|Join stream", stops, "notify|Notify me when available")
		h.watch(tv, s, 0, 20*time.Second)
		expect(t, h.sheet(sam, cnn), "Living room TV is watching ESPN", "Living room TV didn't respond. Wait before asking again.", "join|Join stream", stops, "notify|Notify me when available")
		h.watch(tv, s, 0, 5*time.Minute)
		if c := ask("let"); c != nil {
			t.Fatalf("they were let, and got %+v", c)
		}
		if st := stopped(t, h, "tv"); st == nil || st.Title != "Sam switched to CNN" || len(st.Options) != 0 {
			t.Errorf("the TV was told %+v", st)
		}
		// Letting somebody have it is no taking: it is theirs again for a press.
		h.play(tv, espn)
	})
}

// The own profile of a child on the TV is no reason to end what the living room watches from the tablet.
func TestAKidCannotStopAFirstScreen(t *testing.T) {
	withTVs(t, func(h *home) {
		h.play(bed, espn)
		expect(t, h.sheet(mila, cnn, choose("switch")), "Bedroom TV is watching ESPN", "", "join|Join stream", "ask|Ask to switch")
	})
}

// A confirmation is good for what its sentence said. The TV got the line in between, and was not in it.
func TestConfirmingDoesNotStopATVThatCameOn(t *testing.T) {
	withTVs(t, func(h *home) {
		h.play(mila, espn)
		h.sheet(sam, cnn) // "Stops Kitchen iPad"
		h.play(tv, abc)
		if c := h.sheet(sam, cnn, choose("switch")); c.Title != "Living room TV is watching ABC" {
			t.Errorf("%+v", c)
		}
	})
	withTVs(t, func(h *home) { // and while the line is only changing hands
		h.play(mila, espn)
		h.sheet(sam, cnn)
		g, err := h.line.Claim(h.t.Context(), model.Claim{Use: model.UseLive, Source: "live:x", Title: "X", Priority: model.PriPerson, Who: ada, Take: true})
		if err != nil {
			t.Fatal(err)
		}
		h.p.show("desk", h.line.Status().Use) // the sheet named Ada, who does not let go at once
		got := make(chan model.Grant, 1)
		go func() {
			g, _ := h.line.Claim(h.t.Context(), model.Claim{Use: model.UseLive, Source: "live:y", Title: "Y", Priority: model.PriPerson, Who: tv, First: true, Pressed: time.Now()})
			got <- g
		}()
		synctest.Wait()
		if h.p.confirmed("desk") {
			t.Error("good for the TV that is just getting the line, whom it never named")
		}
		g.Release()
		if g = <-got; g == nil {
			t.Fatal("the TV did not get it")
		}
		g.Release()
	})
}

// taking puts the TV on ESPN and Sam on CNN over it, with a program that ends in half an hour.
func taking(t *testing.T, h *home) *api.Session {
	t.Helper()
	now := time.Now()
	h.under(func() {
		h.cat.programs[cnn] = []model.Program{
			{Start: now.Unix(), Stop: now.Add(30 * time.Minute).Unix(), Title: "News at Nine"},
			{Start: now.Add(30 * time.Minute).Unix(), Stop: now.Add(90 * time.Minute).Unix(), Title: "Late Desk"},
		}
	})
	h.watch(tv, h.play(tv, espn), 0, 5*time.Second)
	h.sheet(sam, cnn)
	s := h.play(sam, cnn, choose("switch"))
	h.watch(sam, s, 0, 10*time.Second)
	if st := stopped(t, h, "tv"); st == nil || st.Title != "Sam switched to CNN" || !st.Saved {
		t.Fatalf("the TV was told %+v", st)
	}
	return s
}

func TestTakenFromAFirstScreenOfOurs(t *testing.T) {
	withTVs(t, func(h *home) {
		s := taking(t, h)
		if on := h.p.LineFor(ada).Taken; on == nil || on.Waiting || !on.Back || on.Say != "Playback on the living room TV was interrupted." || on.Note != sayHasNotAsked {
			t.Fatalf("Ada sees %+v", on)
		}
		h.watch(sam, s, 0, 5*time.Minute)
		// It wakes up by itself: that is nobody waiting.
		h.sheet(tv, espn, unasked)
		if on := h.p.LineFor(ada).Taken; on.Waiting {
			t.Errorf("Ada sees %+v", on)
		}
		// Somebody presses there.
		expect(t, h.sheet(tv, espn), "Sam is watching News at Nine on Desk", "Another device is using this connection until News at Nine ends.",
			"join|Join stream", "ask|Ask to switch", "switch|Switch now|Stops Desk; their place is kept")
		if on := h.p.LineFor(ada).Taken; !on.Waiting || on.Say != "Living room TV is waiting" || on.Note != "Someone on that device wants to start a stream." {
			t.Errorf("Ada sees %+v", on)
		}
		h.watch(sam, s, 0, 5*time.Second)
		var told []api.Notice
		for _, n := range got[api.Notice](h.hub, "desk") {
			if n.Action != nil && n.Action.ID == "give-back" {
				told = append(told, n)
			}
		}
		if len(told) != 1 || told[0].Say != "Living room TV is waiting to stream." {
			t.Errorf("Sam was told %+v", told)
		}
		b, err := h.p.GiveBack(ada, h.p.LineFor(ada).Holder)
		if err != nil || b.Say != "Living room TV can stream again." {
			t.Fatalf("%+v, %v", b, err)
		}
		if st := stopped(t, h, "desk"); st == nil || st.Title != "Ada returned the connection to the living room TV" {
			t.Errorf("Sam was told %+v", st)
		}
		n := append([]api.Notice{{}}, got[api.Notice](h.hub, "tv")...)
		if last := n[len(n)-1]; last.Say != "Ada released the connection. ESPN can start now." || last.Action == nil || last.Action.Target.Key != espn {
			t.Errorf("the TV was told %+v", last)
		}
		h.play(tv, espn)
	})
}

// The program is over that it was taken for. Whoever watches on is asked when somebody waits there,
// and without an answer the TV has it. When nobody waits nothing is said, and it is the TV's for a press.
func TestTheProgramItWasTakenForIsOver(t *testing.T) {
	withTVs(t, func(h *home) {
		s := taking(t, h)
		h.watch(sam, s, 0, 25*time.Minute)
		if c := h.sheet(tv, espn, choose("notify")); c.Title != "We'll notify you when News at Nine ends." {
			t.Errorf("%+v", c)
		}
		h.watch(sam, s, 0, 4*time.Minute)
		if on := h.p.LineFor(ada).Taken; !on.Waiting {
			t.Error("they said that they wait")
		}
		h.watch(sam, s, 0, time.Minute)
		q := h.open("desk")
		if q == nil || q.Title != "News at Nine is over. Living room TV is waiting to stream." || q.Default != "back" {
			t.Fatalf("asked %+v", q)
		}
		h.watch(sam, s, 0, 40*time.Second)
		time.Sleep(20 * time.Second)
		if st := stopped(t, h, "desk"); st == nil || st.Title != "Tallylamp returned the connection to the living room TV" {
			t.Errorf("Sam was told %+v", st)
		}
		if n := notices(h, "tv"); len(n) == 0 || n[len(n)-1] != "Tallylamp released the connection. ESPN can start now." {
			t.Errorf("the TV was told %q", n)
		}
	})
	withTVs(t, func(h *home) {
		s := taking(t, h)
		h.sheet(tv, espn)
		h.watch(sam, s, 0, 32*time.Minute)
		if q := h.open("desk"); q != nil || h.line.Status().Taken != nil || h.line.Status().Grant == "" {
			t.Fatalf("asked %+v, %+v", q, h.line.Status())
		}
		h.play(tv, espn)
		if st := stopped(t, h, "desk"); st == nil || st.Title != "Living room TV switched to ESPN" {
			t.Errorf("Sam was told %+v", st)
		}
	})
}

// It is told when the line is free, without having asked to be.
func TestTheTVIsToldWhenTheLineIsFree(t *testing.T) {
	withTVs(t, func(h *home) {
		s := taking(t, h)
		h.sheet(tv, espn)
		h.p.Stop(sam, s.ID)
		time.Sleep(10 * time.Second)
		if n := notices(h, "tv"); !slices.Equal(n, []string{"News at Nine is done. ESPN can start now."}) {
			t.Errorf("told %q", n)
		}
	})
}

// A grown-up in front of the TV may take it back like anybody, and then nothing is kept from it.
func TestTakingItBackAtTheTV(t *testing.T) {
	withTVs(t, func(h *home) {
		taking(t, h)
		if c := h.sheet(tv, espn); len(confirms(c)) != 0 {
			t.Errorf("a second press: %q", confirms(c))
		}
		h.play(tv, espn, choose("switch"))
		if on := h.p.LineFor(ada).Taken; on != nil {
			t.Errorf("Ada sees %+v", on)
		}
	})
}

// Nobody pressed anything: it woke up, or lost its session. It never takes a line that is in use.
func TestAFirstScreenThatWakesUp(t *testing.T) {
	withTVs(t, func(h *home) {
		h.play(tv, espn, unasked) // a free one it may have
	})
	withTVs(t, func(h *home) {
		s := h.play(mila, espn)
		h.watch(mila, s, 0, 5*time.Second)
		c := h.sheet(tv, cnn, unasked)
		expect(t, c, "Mila is watching ESPN on Kitchen iPad", "", "join|Join stream", "switch|Switch now|Stops Kitchen iPad; their place is kept")
		if c.Holder.Card == nil || c.Holder.Card.Key != espn || c.Holder.Join == nil {
			t.Errorf("it is not told what is on: %+v", c.Holder)
		}
		expect(t, h.sheet(bed, cnn, unasked), "Mila is watching ESPN on Kitchen iPad", "",
			"join|Join stream", "switch|Switch now|Stops Kitchen iPad; their place is kept")
		h.watch(mila, s, 0, 10*time.Second)
		if stopped(t, h, "ipad") != nil {
			t.Error("Mila was stopped by a TV that woke up")
		}
		h.play(bed, cnn, choose("switch")) // a press on it is a wish, a child's too
	})
	withTVs(t, func(h *home) { // the other app of the TV has not gone for one that woke up behind it
		h.tvIsOn("live:espn1", espn, "ESPN")
		expect(t, h.sheet(tv, cnn, unasked), "Living room TV is watching ESPN", "Tallylamp plays one stream from your provider at a time.",
			"join|Watch ESPN too", "switch|Switch to CNN|Stops the living room TV", "notify|Notify me when available")
	})
}

// A movie that went on by itself takes the line from nobody either, until somebody touches the remote.
func TestAMovieNobodyPressedFor(t *testing.T) {
	withTVs(t, func(h *home) {
		s := h.play(tv, dune, unasked)
		h.under(func() { h.films.ahead["movie:2"] = 400 })
		h.watch(tv, s, 0, 5*time.Second)
		h.play(sam, espn)
		h.watch(tv, s, 5, 20*time.Second)
		if u := h.line.Status().Use; u.Source != "live:espn0" {
			t.Fatalf("it took the line back by itself: %+v", u)
		}
		h.beat(tv, s, api.Beat{Pos: 30, State: "playing", Touch: true})
		time.Sleep(4 * time.Second)
		if u := h.line.Status().Use; u.Source != "movie:2" {
			t.Errorf("somebody is there, and it still waits for %+v", u)
		}
		if st := stopped(t, h, "desk"); st == nil || st.Title != "Living room TV switched to Dune" || len(st.Options) != 1 || st.Options[0].ID != "switch" {
			t.Errorf("Sam was told %+v", st)
		}
		// Once is enough: it keeps the line until all of it is here, instead of lending it for a few minutes again.
		h.watch(tv, s, 30, 10*time.Second)
		if c := h.sheet(sam, espn); c.Title != "Dune is still saving to the server for the living room TV" || !slices.Equal(confirms(c), []string{"start-now|Stop the living room TV now"}) {
			t.Errorf("%+v", c)
		}
	})
}

// Who let somebody else have the line is not to get it back a moment later, because the movie needs its rest.
func TestAMovieWhoseTVLetSomebodyWatch(t *testing.T) {
	withTVs(t, func(h *home) {
		s := h.play(tv, dune)
		h.watch(tv, s, 0, 5*time.Second)
		go func() { synctest.Wait(); _ = h.p.Answer(tv, h.open("tv").ID, "let") }()
		h.sheet(sam, espn)
		h.play(sam, espn, choose("ask"))
		h.watch(tv, s, 5, 15*time.Second)
		if u := h.line.Status().Use; u.Source != "live:espn0" {
			t.Fatalf("the TV took back what it had just given: %+v", u)
		}
		q := h.open("tv")
		if q == nil || q.Title != "The rest of Dune is waiting for ESPN to finish." || q.Options[0].Label != "Switch now" || q.Options[0].Note != "Stops Desk; their place is kept" {
			t.Fatalf("prompt %+v", q)
		}
		_ = h.p.Answer(tv, q.ID, q.Options[0].ID)
		h.watch(tv, s, 20, 5*time.Second)
		if u := h.line.Status().Use; u.Source != "movie:2" {
			t.Errorf("one press, and it still waits for %+v", u)
		}
	})
}

// Two movies on two such TVs. The newer wish has the line, and the other one waits for it instead of
// taking it back every two seconds.
func TestTwoMoviesOnTwoFirstScreens(t *testing.T) {
	withTVs(t, func(h *home) {
		a := h.play(tv, dune)
		h.watch(tv, a, 0, 5*time.Second)
		b := h.play(bed, heat)
		changes := len(h.line.Status().Ended)
		for range 12 {
			time.Sleep(5 * time.Second)
			h.beat(tv, a, api.Beat{Pos: 1, State: "playing", Played: 5})
			h.beat(bed, b, api.Beat{Pos: 1, State: "playing", Played: 5})
		}
		if st := h.line.Status(); st.Use.Source != "movie:9" || len(st.Ended) != changes {
			t.Errorf("%+v, %d changes of hands", st.Use, len(st.Ended)-changes)
		}
		// Pressing for it is a wish like any other.
		q := h.open("tv")
		if q == nil || q.Title != "The rest of Dune is waiting for Heat to finish." || q.Options[0].ID != "switch" {
			t.Fatalf("prompt %+v", q)
		}
		_ = h.p.Answer(tv, q.ID, "switch")
		time.Sleep(3 * time.Second)
		if st := h.line.Status(); st.Use.Source != "movie:2" {
			t.Errorf("pressed, and it still waits for %+v", st.Use)
		}
		b = h.play(bed, heat)
		changes = len(h.line.Status().Ended)
		// It has minutes in the house and lends the line. Its rest is no new wish.
		h.under(func() { h.films.ahead["movie:9"] = 400 })
		for range 4 {
			time.Sleep(5 * time.Second)
			h.beat(tv, a, api.Beat{Pos: 1, State: "playing", Played: 5})
			h.beat(bed, b, api.Beat{Pos: 1, State: "playing", Played: 5})
		}
		if st := h.line.Status(); st.Use.Source != "movie:2" || len(st.Ended) != changes+1 {
			t.Errorf("%+v, %d changes of hands", st.Use, len(st.Ended)-changes)
		}
	})
}

func TestTheNewestWishWins(t *testing.T) {
	withTVs(t, func(h *home) {
		h.play(tv, espn)
		time.Sleep(time.Second)
		h.play(bed, cnn)
		st := stopped(t, h, "tv")
		if st == nil || st.Title != "Bedroom TV switched to CNN" || len(st.Options) != 2 || st.Options[1].Label != "Switch back" || st.Options[1].Confirm != "" {
			t.Fatalf("the living room was told %+v", st)
		}
		h.play(tv, espn)
		if st = stopped(t, h, "bed"); st == nil || st.Title != "Living room TV switched to ESPN" || len(st.Options) != 2 {
			t.Errorf("the bedroom was told %+v", st)
		}
		if h.line.Status().Taken != nil {
			t.Error("between two of them there is nothing to hold on to")
		}
		h.play(bed, cnn, choose("switch"))
	})
}

// doors notes in whose name each stream was opened.
type doors struct {
	model.Opener
	h     *home
	names *[]string
	tv    bool
}

func (d doors) AsTV() model.Opener { d.tv = true; return d }

func (d doors) OpenLive(ctx context.Context, _ model.SourceID) (io.ReadCloser, error) {
	d.h.under(func() { *d.names = append(*d.names, map[bool]string{true: "tv", false: "own"}[d.tv]) })
	return (&theirs{ended: make(chan struct{})}).OpenLive(ctx, "")
}

const quietFor = 6 * time.Second // as in internal/line

func TestTheOtherAppOnTheBoxOfTheTV(t *testing.T) {
	withTVs(t, func(h *home) {
		var names []string
		h.under(func() { h.live.up, h.live.late["live:cnn0"] = h.line.Gate(doors{h: h, names: &names}), time.Second })
		h.tvIsOn("live:espn1", espn, "ESPN")
		s := h.play(tv, cnn)
		h.watch(tv, s, 0, 20*time.Second)
		if h.tv.stops != 1 {
			t.Errorf("stopped %d times", h.tv.stops)
		}
		if l := h.p.LineFor(ada); l.Taken != nil {
			t.Errorf("Ada sees %+v", l.Taken)
		}
		// Somebody watches along, and the TV goes back to its other app. What is left is an ordinary stream.
		o := h.play(ada, cnn)
		h.p.Stop(tv, s.ID)
		h.watch(ada, o, 0, 10*time.Second)
		if h.line.Status().Grant == "" {
			t.Error("Ada lost the picture")
		}
		h.under(func() {
			if !slices.Equal(names, []string{"own", "tv"}) {
				t.Errorf("opened as %v", names)
			}
		})
	})
	withTVs(t, func(h *home) { // our app is gone without a word
		var names []string
		h.under(func() { h.live.up, h.live.late["live:cnn0"] = h.line.Gate(doors{h: h, names: &names}), time.Second })
		h.tvIsOn("live:espn1", espn, "ESPN")
		h.watch(tv, h.play(tv, cnn), 0, 20*time.Second)
		time.Sleep(awayAfter + quietFor + 2*time.Second)
		h.under(func() {
			if !slices.Equal(names, []string{"own", "tv"}) {
				t.Errorf("opened as %v while nobody is heard of", names)
			}
		})
	})
	withTVs(t, func(h *home) { // on the same channel the TV is not told that it has joined itself
		h.tvIsOn("live:espn1", espn, "ESPN")
		if s := h.play(tv, espn); len(s.With) != 0 || len(notices(h, "tv")) != 0 {
			t.Errorf("with %+v, told %q", s.With, notices(h, "tv"))
		}
	})
}

// An app somewhere else is somebody who cannot be asked. The sheet is the one question, and only for a grown-up.
func TestAnAppElsewhereIsStoppedByOnePress(t *testing.T) {
	withTVs(t, func(h *home) {
		on := shield("live:espn1", espn, "ESPN")
		on.Addr, on.Client = "192.0.2.99", "Guest room TV"
		h.tv.set(on)
		h.line.Look(h.t.Context())
		c := h.sheet(tv, cnn)
		expect(t, c, "Guest room TV is watching ESPN", "Tallylamp plays one stream from your provider at a time.",
			"join|Watch ESPN too", "switch|Switch to CNN|Stops the guest room TV", "notify|Notify me when available")
		if len(confirms(c)) != 0 {
			t.Errorf("and a second one: %q", confirms(c))
		}
		expect(t, h.sheet(bed, cnn, choose("switch")), "Guest room TV is watching ESPN", "Tallylamp plays one stream from your provider at a time.",
			"join|Watch ESPN too", "notify|Notify me when available")
		h.sheet(tv, cnn)
		h.play(tv, cnn, choose("switch"))
		if l := h.p.LineFor(ada); l.Taken == nil || l.Taken.Where != "Guest room TV" {
			t.Errorf("Ada sees %+v", l.Taken)
		}
	})
}

func TestARecordingIsDueWhileAFirstScreenWatches(t *testing.T) {
	due := func(must bool) Due {
		start := time.Now().Add(10 * time.Minute)
		return Due{Title: "Jeopardy", Channel: abc, On: "ABC", Start: start, By: start.Add(-time.Minute), Must: must}
	}
	ask := func(h *home, must bool) chan Verdict {
		out := make(chan Verdict, 1)
		d := due(must)
		go func() { v, _ := h.p.AskAboutRecording(h.t.Context(), d); out <- v }()
		synctest.Wait()
		return out
	}
	withTVs(t, func(h *home) {
		h.play(tv, espn)
		out := ask(h, false)
		if h.open("tv") != nil || len(h.p.PromptsFor(tv)) != 0 {
			t.Error("the TV was asked about an ordinary recording")
		}
		q := h.open("desk")
		if q == nil || q.Title != "Jeopardy records at 12:10 AM, but the living room TV is streaming." || q.Options[0].Note != "Stops the living room TV" || q.Default != "skip" {
			t.Fatalf("prompt %+v", q)
		}
		// The desk changes profile while the question is open. A child there cannot
		// see it on reconnect or authorize stopping the TV with an old button.
		kid := mila
		kid.Screen = sam.Screen
		h.p.StopScreen(sam.Screen)
		if got := h.p.PromptsFor(kid); len(got) != 0 {
			t.Errorf("adult question on the child's profile: %+v", got)
		}
		if err := h.p.Answer(kid, q.ID, "record"); err != errNoPrompt {
			t.Errorf("child could stop the TV: %v", err)
		}
		_ = h.p.Answer(ada, q.ID, "record")
		if v := <-out; v != Record {
			t.Errorf("verdict %v", v)
		}
	})
	withTVs(t, func(h *home) {
		h.play(tv, espn)
		out := ask(h, true)
		q := h.open("tv")
		if q == nil || q.Title != "Jeopardy records at 12:10 AM on ABC. You're watching ESPN." || q.Default != "switch" || h.open("desk") != nil {
			t.Fatalf("prompt %+v", q)
		}
		kid := bed
		kid.Screen = tv.Screen
		h.p.StopScreen(tv.Screen)
		if got := h.p.PromptsFor(kid); len(got) != 0 {
			t.Errorf("the next profile saw the recording: %+v", got)
		}
		if err := h.p.Answer(kid, q.ID, "skip"); err != errNoPrompt {
			t.Errorf("the next profile could answer: %v", err)
		}
		_ = h.p.Answer(tv, q.ID, "skip")
		if v := <-out; v != Skip {
			t.Errorf("verdict %v", v)
		}
	})
	withTVs(t, func(h *home) {
		// A must-have recording with catch-up now asks even on a child's profile.
		h.hide(abc)
		h.play(bed, espn)
		d := due(true)
		moved := make(chan []string, 1)
		go func() {
			v, by := h.p.AskAboutRecording(h.t.Context(), d)
			if v != Record {
				t.Errorf("verdict %v", v)
			}
			moved <- by
		}()
		synctest.Wait()
		q := h.open(bed.Screen)
		if q == nil || q.Default != "record" || strings.Contains(fmt.Sprint(q), d.Title) || strings.Contains(fmt.Sprint(q), d.On) {
			t.Fatalf("a child must be asked without naming or switching to a hidden channel: %+v", q)
		}
		if err := h.p.Answer(bed, q.ID, "record"); err != nil {
			t.Fatal(err)
		}
		if by := <-moved; len(by) != 0 {
			t.Errorf("sent to a hidden channel: %v", by)
		}
	})
}

// Part of T3, for the addresses of our own screens.
func TestNoAddressOfAScreenLeaves(t *testing.T) {
	withTVs(t, func(h *home) {
		s := h.play(tv, espn)
		o := h.play(ada, espn)
		for name, v := range map[string]any{
			"session": s, "joined": o, "lamp": h.p.LineFor(sam), "sheet": h.sheet(sam, cnn), "events": h.hub.log, "own lamp": h.p.LineFor(tv),
		} {
			synctest.Wait()
			if out := fmt.Sprintf("%+v", v) + string(must(json.Marshal(v))); strings.Contains(out, "192.0.2") {
				t.Errorf("%s carries an address: %s", name, out)
			}
		}
	})
}
