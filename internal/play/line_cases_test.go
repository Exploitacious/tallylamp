package play

import (
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// These are the cases of docs/LINE.md, in its order.

const (
	espn = "c:us:espn"
	cnn  = "c:us:cnn"
	abc  = "c:us:abc"
	dune = "m:dune-2021"
	heat = "m:heat-1995"
	lamp = "s:the-lamp-2024"
)

func options(c *api.Conflict) []string {
	var out []string
	for _, o := range c.Options {
		s := o.ID + "|" + o.Label
		if o.Note != "" {
			s += "|" + o.Note
		}
		out = append(out, s)
	}
	return out
}

func expect(t *testing.T, c *api.Conflict, title, body string, opts ...string) {
	t.Helper()
	if c.Title != title || c.Body != body {
		t.Errorf("sheet says %q / %q, want %q / %q", c.Title, c.Body, title, body)
	}
	if !slices.Equal(options(c), opts) {
		t.Errorf("options %q, want %q", options(c), opts)
	}
	// Every sheet says what plays right now, but for a question about which version to play: the film is here.
	which := c.Title == sayMayBeAnother || strings.Contains(c.Title, " is in ") || strings.Contains(c.Title, "its audio is")
	if says := slices.ContainsFunc(c.Free, func(c api.Card) bool { return c.Key == "m:already-here-2001" }); len(opts) > 0 && says == which {
		t.Errorf("%q says what plays right now: %v", c.Title, says)
	}
	for _, o := range c.Options {
		if o.ID == "join" && (o.Target == nil || !o.Primary) {
			t.Error("joining has to come first and say what it plays")
		}
	}
}

func notices(h *home, screen string) []string {
	var out []string
	for _, n := range got[api.Notice](h.hub, screen) {
		out = append(out, n.Say)
	}
	return out
}

func stopped(t *testing.T, h *home, screen string) *api.Stopped {
	t.Helper()
	synctest.Wait()
	time.Sleep(1500 * time.Millisecond)
	s := got[api.Stopped](h.hub, screen)
	if len(s) == 0 {
		return nil
	}
	return &s[len(s)-1]
}

func TestSameChannelJoins(t *testing.T) {
	inHome(t, func(h *home) {
		h.play(mila, espn)
		s := h.play(sam, espn)
		if !s.Joined || len(s.With) != 1 || h.opens("live:espn0") != 1 {
			t.Errorf("not joined: %+v", s)
		}
		if n := notices(h, "desk"); !slices.Equal(n, []string{"Joined Kitchen iPad on ESPN"}) {
			t.Errorf("notices %q", n)
		}
	})
}

func TestJoinsTheVariantAnotherAppHasOn(t *testing.T) {
	inHome(t, func(h *home) {
		h.tvIsOn("live:espn1", espn, "ESPN")
		h.play(sam, espn)
		if h.opens("live:espn1") != 1 {
			t.Error("opened another variant than the one that is on")
		}
		if n := notices(h, "desk"); !slices.Equal(n, []string{"Joined the living room TV on ESPN"}) {
			t.Errorf("notices %q", n)
		}
	})
}

func TestJoinsWhenTheTVComesOnUnseen(t *testing.T) {
	inHome(t, func(h *home) {
		h.line.Look(h.t.Context())
		h.tv.set(shield("live:espn1", espn, "ESPN")) // the player's view still says nobody is on
		time.Sleep(10 * time.Second)
		h.line.Look(h.t.Context())
		h.play(sam, espn)
		if h.opens("live:espn1") != 1 {
			t.Error("opened another variant than the one that is on")
		}
	})
}

func TestAnotherAppHasIt(t *testing.T) {
	inHome(t, func(h *home) {
		h.tvIsOn("live:espn1", espn, "ESPN")
		expect(t, h.sheet(sam, cnn), "Living room TV is watching ESPN", "Tallylamp plays one stream from your provider at a time.",
			"join|Watch ESPN too", "switch|Switch to CNN|Stops the living room TV", "notify|Notify me when available")
		expect(t, h.sheet(mila, cnn), "Living room TV is watching ESPN", "Tallylamp plays one stream from your provider at a time.",
			"join|Watch ESPN too", "notify|Notify me when available")
		if c := h.sheet(mila, cnn, choose("switch")); c.Title != "Living room TV is watching ESPN" {
			t.Errorf("a kid took it: %+v", c)
		}
		h.hide(espn)
		if c := h.sheet(mila, cnn); c.Title != "Living room TV is watching something" || c.Options[0].ID == "join" || c.Holder.Card != nil {
			t.Errorf("a kid heard what is on: %+v", c)
		}

		c := h.sheet(sam, cnn, choose("notify"))
		expect(t, c, "We'll notify you when the living room TV ends.", "")
		h.tv.set()
		time.Sleep(10 * time.Second)
		n := got[api.Notice](h.hub, "desk")
		if len(n) != 1 || n[0].Action == nil || n[0].Action.Target.Key != cnn {
			t.Errorf("nobody told Sam that it is free: %+v", n)
		}
	})
}

// A cartoon on the TV: named as people name it, with its picture, and a word before it is ended.
func TestAShowOnTheTV(t *testing.T) {
	inHome(t, func(h *home) {
		on := shield("", "", "The Lamp S1 E2")
		on.Sharable, on.Key = false, lamp+"/1/2"
		h.under(func() { h.cat.kids = map[string]bool{lamp + "/1/2": true} })
		h.tv.set(on)
		h.line.Look(h.t.Context())
		c := h.sheet(sam, cnn)
		expect(t, c, "The Lamp S1 E2 is on the living room TV", "A child may be watching. Tallylamp plays one stream from your provider at a time.",
			"switch|Switch to CNN|Stops the children's show on the living room TV", "notify|Notify me when available")
		if c.Holder.Card == nil || c.Holder.Card.Key != on.Key || c.Holder.Card.Sub != "S1 E2" || c.Holder.Say != "Living room TV: The Lamp S1 E2" {
			t.Errorf("the lamp %+v, %+v", c.Holder, c.Holder.Card)
		}
		// Mila hears the same without being told about little ones.
		expect(t, h.sheet(mila, cnn), "The Lamp S1 E2 is on the living room TV", "Tallylamp plays one stream from your provider at a time.", "notify|Notify me when available")
		h.hide(on.Key)
		if c := h.sheet(mila, cnn); c.Title != "Living room TV is watching something" || c.Holder.Card != nil {
			t.Errorf("a kid heard what is on: %+v", c)
		}
		// A film that is in no list still has its name.
		on.Key, on.Title = "", "The Lighthouse"
		h.tv.set(on)
		h.line.Look(h.t.Context())
		if l := h.p.LineFor(sam); l.Card == nil || l.Card.Title != "The Lighthouse" {
			t.Errorf("the lamp %+v", l)
		}
		on.Idle = true
		h.tv.set(on)
		h.line.Look(h.t.Context())
		if l := h.p.LineFor(sam); l.State != "free" || l.Say != sayFree {
			t.Errorf("left on, and the lamp says %+v", l)
		}
		h.play(mila, cnn) // no question
	})
}

func TestSwitchingFromAnotherApp(t *testing.T) {
	inHome(t, func(h *home) {
		h.tvIsOn("live:espn1", espn, "ESPN")
		// Nothing is stopped by a choice nobody was shown.
		h.sheet(sam, cnn, choose("switch"))
		h.play(sam, cnn, choose("switch"))
	})
}

func TestConfirmingOneThingDoesNotStopAnother(t *testing.T) {
	inHome(t, func(h *home) {
		s := h.play(mila, espn)
		h.sheet(sam, cnn) // "Stops Kitchen iPad"
		h.p.Stop(mila, s.ID)
		h.play(ada, abc)
		if c := h.sheet(sam, cnn, choose("switch")); c.Title != "Ada is watching ABC on Sofa" {
			t.Errorf("%+v", c)
		}
		h.play(sam, cnn, choose("switch"))
	})
}

func TestAskingSomebodyHere(t *testing.T) {
	start := func(h *home) *api.Session {
		now := time.Now().Unix()
		h.under(func() { h.cat.programs[espn] = []model.Program{{Start: now - 60, Stop: now + 3600, Title: "Bake Off"}} })
		s := h.play(mila, espn)
		h.watch(mila, s, 0, 10*time.Second)
		expect(t, h.sheet(sam, cnn), "Mila is watching Bake Off on Kitchen iPad", "",
			"join|Join stream", "ask|Ask to switch", "switch|Switch now|Stops Kitchen iPad; their place is kept")
		return s
	}
	ask := func(h *home, during func(*api.Prompt)) (*api.Session, *api.Conflict) {
		go func() {
			synctest.Wait()
			q := h.open("ipad")
			if q == nil || q.Title != "Sam wants to watch CNN" || q.Default != "keep" || q.Deadline != time.Now().Add(20*time.Second).Unix() {
				t.Errorf("prompt %+v", q)
				return
			}
			during(q)
		}()
		s, c, err := h.press(sam, cnn, choose("ask"))
		if err != nil {
			t.Fatal(err)
		}
		return s, c
	}
	still := []string{"join|Join stream", "switch|Switch now|Stops Kitchen iPad; their place is kept", "notify|Notify me when available"}

	t.Run("yes", func(t *testing.T) {
		inHome(t, func(h *home) {
			start(h)
			s, c := ask(h, func(q *api.Prompt) {
				if err := h.p.Answer(sam, q.ID, "let"); err == nil {
					t.Error("Sam answered Mila's question")
				}
				if err := h.p.Answer(mila, q.ID, "let"); err != nil {
					t.Error(err)
				}
			})
			if s == nil {
				t.Fatalf("sheet %+v", c)
			}
			st := stopped(t, h, "ipad")
			if st == nil || st.Title != "Sam switched to CNN" || st.Resume.Play.Start == 0 {
				t.Errorf("Mila was told %+v", st)
			}
		})
	})
	t.Run("no", func(t *testing.T) {
		inHome(t, func(h *home) {
			start(h)
			_, c := ask(h, func(q *api.Prompt) { _ = h.p.Answer(mila, q.ID, "keep") })
			expect(t, c, "Mila is still watching.", "", still...)
		})
	})
	t.Run("no answer", func(t *testing.T) {
		inHome(t, func(h *home) {
			s := start(h)
			began := time.Now()
			_, c := ask(h, func(*api.Prompt) { h.watch(mila, s, 0, 15*time.Second) })
			expect(t, c, "Mila is still watching.", "", still...)
			if d := time.Since(began); d != 20*time.Second {
				t.Errorf("asked for %v", d)
			}
			if h.open("ipad") != nil {
				t.Error("the question is still on her screen")
			}
		})
	})
	t.Run("switch now", func(t *testing.T) {
		inHome(t, func(h *home) {
			start(h)
			h.play(sam, cnn, choose("switch"))
			if st := stopped(t, h, "ipad"); st == nil || !st.Saved {
				t.Errorf("Mila was told %+v", st)
			}
			if h.place(mila, espn).Pos == 0 {
				t.Error("her place was not kept")
			}
		})
	})
	t.Run("a kid may ask but not take", func(t *testing.T) {
		inHome(t, func(h *home) {
			h.play(sam, espn)
			expect(t, h.sheet(mila, cnn, choose("switch")), "Sam is watching ESPN on Desk", "", "join|Join stream", "ask|Ask to switch")
		})
	})
	t.Run("a no is not asked again", func(t *testing.T) {
		inHome(t, func(h *home) {
			s := h.play(sam, espn)
			again := func() *api.Conflict { return h.sheet(mila, cnn, choose("ask")) }
			go func() { time.Sleep(time.Second); _ = h.p.Answer(sam, h.open("desk").ID, "keep") }()
			expect(t, again(), "Sam is still watching.", "", "join|Join stream", "notify|Notify me when available")
			began := time.Now()
			rest := []string{"join|Join stream", "notify|Notify me when available"}
			expect(t, h.sheet(mila, cnn), "Sam is watching ESPN on Desk", "Sam declined the switch.", rest...)
			expect(t, again(), "Sam is watching ESPN on Desk", "Sam declined the switch.", rest...) // the button of an older sheet
			if h.open("desk") != nil || time.Since(began) != 0 {
				t.Error("Sam was asked again")
			}
			expect(t, h.sheet(ada, cnn), "Sam is watching ESPN on Desk", "", "join|Join stream", "ask|Ask to switch", "switch|Switch now|Stops Desk; their place is kept")
			h.watch(sam, s, 0, 5*time.Minute+5*time.Second)
			expect(t, h.sheet(mila, cnn), "Sam is watching ESPN on Desk", "", "join|Join stream", "ask|Ask to switch")
		})
	})
	t.Run("everybody has to agree", func(t *testing.T) {
		inHome(t, func(h *home) {
			start(h)
			h.play(ada, espn)
			_, c := ask(h, func(q *api.Prompt) { _ = h.p.Answer(mila, q.ID, "let") })
			if c == nil || c.Title != "Ada is still watching." {
				t.Errorf("sheet %+v", c)
			}
		})
	})
	t.Run("somebody joins while she thinks", func(t *testing.T) {
		inHome(t, func(h *home) {
			start(h)
			_, c := ask(h, func(q *api.Prompt) {
				h.play(ada, espn)
				_ = h.p.Answer(mila, q.ID, "let")
			})
			if c == nil || c.Title != "Mila and Ada are watching Bake Off" {
				t.Errorf("sheet %+v", c)
			}
		})
	})
	t.Run("a recording starts while she thinks", func(t *testing.T) {
		inHome(t, func(h *home) {
			start(h)
			stop := make(chan func(), 1)
			_, c := ask(h, func(*api.Prompt) {
				stop <- h.record(abc, "Jeopardy", time.Date(2000, 1, 1, 7, 32, 0, 0, time.UTC))
			})
			defer func() { (<-stop)() }()
			if c == nil || c.Title != "Recording Jeopardy until 7:32 AM" {
				t.Errorf("sheet %+v", c)
			}
			if u := h.line.Status().Use; u.Use != model.UseRecording {
				t.Errorf("the recording lost the line: %+v", u)
			}
		})
	})
	t.Run("the asker gives up", func(t *testing.T) {
		inHome(t, func(h *home) {
			start(h)
			ctx, cancel := withTimeout(h.t, 5*time.Second)
			defer cancel()
			if _, _, err := h.p.Play(ctx, sam, false, api.PlayRequest{Target: api.Target{Key: cnn}, Choice: "ask"}); err == nil {
				t.Error("no error")
			}
			synctest.Wait()
			if h.open("ipad") != nil {
				t.Error("the question outlived the asker")
			}
		})
	})
}

func TestYourOwnOtherScreen(t *testing.T) {
	inHome(t, func(h *home) {
		phone := mila
		phone.Screen, phone.Where = "phone", "Phone"
		h.play(mila, espn)
		expect(t, h.sheet(phone, cnn), "You're watching ESPN on Kitchen iPad", "",
			"join|Join stream", "switch|Switch now|Stops Kitchen iPad; your place is kept")
		h.play(phone, cnn, choose("switch"))
	})
}

// A screen that was paused long ago gives way without a question, when what goes on
// meanwhile can be had later. Without an archive it would be lost, so it is asked for.
func TestLongPausedScreenGivesWay(t *testing.T) {
	inHome(t, func(h *home) {
		s := h.play(mila, abc)
		at := h.watch(mila, s, 0, 10*time.Second)
		h.paused(mila, s, at, 2*time.Minute)
		h.sheet(sam, cnn)
		h.paused(mila, s, at, time.Minute)
		h.play(sam, cnn)
		st := stopped(t, h, "ipad")
		if st == nil || st.Title != "Sam switched to CNN" || !st.Saved || st.Resume.Play.Start != int64(at) {
			t.Errorf("Mila was told %+v", st)
		}
	})
	inHome(t, func(h *home) {
		s := h.play(mila, espn)
		h.paused(mila, s, h.watch(mila, s, 0, 10*time.Second), 10*time.Minute)
		if c := h.sheet(sam, cnn); c.Title != "Mila is watching ESPN on Kitchen iPad" {
			t.Errorf("sheet %+v", c)
		}
	})
}

// A child hears who took the line, never what a grown-up put on, and is not left in front of
// an empty player. Nobody reads their own name.
func TestWhatEachOneIsTold(t *testing.T) {
	inHome(t, func(h *home) {
		h.hide(cnn)
		h.play(mila, espn)
		var asked *api.Prompt
		out := make(chan *api.Conflict, 1)
		go func() { _, c, _ := h.press(sam, cnn, choose("ask")); out <- c }()
		time.Sleep(time.Second)
		if asked = h.open("ipad"); asked == nil || asked.Title != "Sam wants to watch something else" {
			t.Fatalf("Mila was asked %+v", asked)
		}
		_ = h.p.Answer(mila, asked.ID, "keep")
		<-out
		h.sheet(sam, cnn)
		h.play(sam, cnn, choose("switch"))
		if st := stopped(t, h, "ipad"); st == nil || st.Title != "Sam switched to something else" {
			t.Errorf("Mila was told %+v", st)
		}
		// She asks for it back, and Sam keeps it.
		go func() { _, c, _ := h.press(mila, espn, choose("ask")); out <- c }()
		time.Sleep(time.Second)
		_ = h.p.Answer(sam, h.open("desk").ID, "keep")
		expect(t, <-out, "Sam is still watching.", "", "notify|Notify me when available")
	})
	inHome(t, func(h *home) {
		phone := sam
		phone.Screen, phone.Where = "phone", "Sam's phone"
		h.under(func() { h.hub.online = append(h.hub.online, phone) })
		h.watch(phone, h.play(phone, espn), 0, 5*time.Second)
		h.sheet(sam, cnn)
		h.play(sam, cnn, choose("switch"))
		if st := stopped(t, h, "phone"); st == nil || st.Title != "You switched to CNN on Desk" {
			t.Errorf("Sam's phone says %+v", st)
		}
	})
}

// docs/LINE.md rule 5, as the screen sees it. The engine has ended our stream for the
// TV, and there are two things to do about it.
func TestTheTVTakesTheLine(t *testing.T) {
	inHome(t, func(h *home) {
		engine := &theirs{ended: make(chan struct{})}
		h.under(func() { h.live.up, h.live.late["live:cnn0"] = h.line.Gate(engine), time.Second })
		s := h.play(sam, cnn)
		at := h.watch(sam, s, 0, 10*time.Second)
		h.tv.set(shield("live:espn1", espn, "ESPN"))
		close(engine.ended)
		time.Sleep(2 * time.Second)
		st := stopped(t, h, "desk")
		if st == nil || st.Title != "Living room TV switched to ESPN" || !st.Saved {
			t.Fatalf("Sam was told %+v", st)
		}
		if len(st.Options) != 2 {
			t.Fatalf("options %+v", st.Options)
		}
		too, back := st.Options[0], st.Options[1]
		if too.ID != "join" || too.Label != "Watch ESPN too" || too.Target.Key != espn {
			t.Errorf("%+v", too)
		}
		if back.ID != "switch" || back.Label != "Switch back" || back.Note != "Stops the living room TV" || !back.Stops || back.Target.Key != cnn || back.Target.Start != int64(at) {
			t.Errorf("%+v to %+v", back, back.Target)
		}
		// One press takes it back: that sentence named the TV and what it shows.
		h.play(sam, cnn, choose(back.ID))
	})
}

func TestFilmComingIn(t *testing.T) {
	t.Run("minutes ahead: nobody is asked", func(t *testing.T) {
		inHome(t, func(h *home) {
			s := h.play(mila, dune)
			h.under(func() { h.films.ahead["movie:2"] = 400 })
			h.watch(mila, s, 0, 10*time.Second)
			h.play(sam, espn)
			h.watch(mila, s, 10, 30*time.Second)
			if st := stopped(t, h, "ipad"); st != nil || h.open("ipad") != nil {
				t.Errorf("Mila was bothered: %+v", st)
			}
		})
	})
	t.Run("little ahead", func(t *testing.T) {
		inHome(t, func(h *home) {
			s := h.play(mila, dune)
			h.films.set("movie:2", func(f *model.FilmStatus) { f.ETA = time.Now().Add(3 * time.Minute) })
			expect(t, h.sheet(sam, espn), "Dune is still saving to the server for Mila, about 3 minutes left", "",
				"after|Start after saving", "start-now|Start now|Mila's movie may pause")
			expect(t, h.sheet(ada, espn, choose("after")), "ESPN will start when Dune finishes saving, in about 3 minutes.", "")

			h.play(sam, espn, choose("start-now"))
			h.watch(mila, s, 0, 5*time.Second)
			// Mila reaches the end of what is here.
			synctest.Wait()
			q := h.open("ipad")
			if q == nil || q.Title != "The rest of Dune is waiting for ESPN to finish." || len(q.Options) != 2 {
				t.Fatalf("prompt %+v", q)
			}
			_ = h.p.Answer(mila, q.ID, "ask")
			synctest.Wait()
			if q = h.open("desk"); q == nil || q.Title != "Mila wants to watch Dune" {
				t.Fatalf("prompt %+v", q)
			}
			_ = h.p.Answer(sam, q.ID, "let")
			time.Sleep(5 * time.Second)
			if st := h.line.Status(); st.Use.Source != "movie:2" {
				t.Errorf("the film did not get the line back: %+v", st.Use)
			}
			if st := stopped(t, h, "desk"); st == nil || st.Title != "Mila switched to Dune" {
				t.Errorf("Sam was told %+v", st)
			}
		})
	})
	t.Run("start when it's in", func(t *testing.T) {
		inHome(t, func(h *home) {
			s := h.play(mila, dune)
			h.sheet(sam, espn, choose("after"))
			h.watch(mila, s, 0, 20*time.Second)
			if h.open("desk") != nil {
				t.Fatal("too early")
			}
			h.p.Stop(mila, s.ID)
			time.Sleep(5 * time.Second)
			q := h.open("desk")
			if q == nil || q.Default != "play" || q.Options[0].Play.Key != espn {
				t.Errorf("prompt %+v", q)
			}
		})
	})
}

func TestFilmWhileYouWatchLive(t *testing.T) {
	inHome(t, func(h *home) {
		s := h.play(sam, espn)
		h.watch(sam, s, 0, 10*time.Second)
		if f := h.play(sam, dune, replace(s)); f.Mode != "file" { // a screen names what it opens something in place of
			t.Errorf("%+v", f)
		}
		if st := stopped(t, h, "desk"); st != nil {
			t.Errorf("Sam was told about their own change: %+v", st)
		}
	})
}

func TestFilmWhileSomebodyWatchesLive(t *testing.T) {
	inHome(t, func(h *home) {
		h.play(mila, espn)
		h.films.set("movie:2", func(f *model.FilmStatus) { f.Total = 4 * 60 * 3_500_000 })
		expect(t, h.sheet(sam, dune), "Dune needs about 4 minutes to save to the server.", "",
			"after|Save to server later", "start-now|Start now|Pauses ESPN for Mila")
		h.sheet(sam, dune, choose("after"))
		if !slices.Equal(h.fetched(), []model.SourceID{"movie:2"}) {
			t.Errorf("fetched %v", h.fetched())
		}
		h.films.set("movie:2", func(f *model.FilmStatus) { f.Complete = true })
		time.Sleep(3 * time.Second)
		if n := notices(h, "desk"); !slices.Equal(n, []string{"Dune is saved on the server."}) {
			t.Errorf("notices %q", n)
		}
		if s := h.play(sam, dune); !slices.Contains([]string{"file"}, s.Mode) || h.line.Status().Use.Source != "live:espn0" {
			t.Error("a film in the house needed the line")
		}
	})
}

func TestRecordingIsRunning(t *testing.T) {
	inHome(t, func(h *home) {
		stop := h.record(abc, "Jeopardy", time.Date(2000, 1, 1, 7, 32, 0, 0, time.UTC))
		expect(t, h.sheet(sam, cnn), "Recording Jeopardy until 7:32 AM", "CNN has to wait until then.", "from-start|Watch from beginning",
			"live|Watch live", "stop-recording|Stop recording", "notify|Notify me when it ends")
		if c := h.sheet(mila, cnn); slices.Contains(options(c), "stop-recording|Stop recording") {
			t.Error("a kid was offered to stop a recording")
		}
		if l := h.p.LineFor(sam); l.Say != "Recording Jeopardy" {
			t.Errorf("the lamp says %q", l.Say)
		} else if l.Stops != "Stops recording Jeopardy; what is recorded so far is kept" {
			t.Errorf("stopping it %q", l.Stops)
		}
		// Watching it, then leaving, does not stop it.
		s := h.play(sam, abc)
		h.watch(sam, s, 0, 10*time.Second)
		h.sheet(sam, cnn)
		h.play(sam, cnn, choose("stop-recording"))
		stop()
	})
}

func TestProviderTrouble(t *testing.T) {
	t.Run("refuses though it looked free", func(t *testing.T) {
		inHome(t, func(h *home) {
			h.breaks(model.ErrLineBusy, "live:cnn0")
			expect(t, h.sheet(sam, cnn), "The provider connection is busy. Tallylamp can't identify the other stream.", "", "again|Try again")
			if h.opens("live:cnn1") != 0 {
				t.Error("tried another variant on a busy line")
			}
		})
	})
	t.Run("and then it can be seen", func(t *testing.T) {
		inHome(t, func(h *home) {
			h.breaks(model.ErrLineBusy, "live:cnn0")
			h.line.Look(h.t.Context())
			h.tv.set(shield("live:espn1", espn, "ESPN"))
			if c := h.sheet(sam, cnn); c.Title != "Living room TV is watching ESPN" {
				t.Errorf("%+v", c)
			}
		})
	})
	t.Run("is down", func(t *testing.T) {
		inHome(t, func(h *home) {
			h.breaks(model.ErrUnavailable, "live:cnn0", "live:cnn1", "live:cnn2")
			h.play(sam, cnn)
			time.Sleep(5 * time.Second) // everybody is asked twice, in case it was only a moment
			st := got[api.Stage](h.hub, "desk")
			last := st[len(st)-1]
			if last.Stage != "failed" || last.Trouble == nil {
				t.Fatalf("stages %+v", st)
			}
			expect(t, last.Trouble, "Can't reach the provider. Try again in a moment.", "", "again|Try again")
			if n := h.opens("live:cnn0") + h.opens("live:cnn1") + h.opens("live:cnn2"); n != 6 {
				t.Errorf("asked %d times", n)
			}
		})
	})
	t.Run("says nothing", func(t *testing.T) {
		inHome(t, func(h *home) {
			h.breaks(errHang, "live:cnn0", "live:cnn1", "live:cnn2")
			s := h.play(sam, cnn) // handed out: the browser is waiting for the first picture
			time.Sleep(tuneLimit)
			st := got[api.Stage](h.hub, "desk")
			last := st[len(st)-1]
			if last.Stage != "failed" || last.Trouble == nil || last.Trouble.Title != "Can't reach the provider. Try again in a moment." {
				t.Errorf("stages %+v", st)
			}
			if last.Ms > tuneLimit.Milliseconds()+200 {
				t.Errorf("took %d ms", last.Ms)
			}
			for _, say := range []string{sayWaiting, slowProvider, sayBackup, sayStillNothing} {
				if !slices.ContainsFunc(st, func(s api.Stage) bool { return s.Say == say }) {
					t.Errorf("nobody said %q: %+v", say, st)
				}
			}
			if h.beat(sam, s, api.Beat{State: "buffering"}).OK {
				t.Error("the session is still there")
			}
			// That may have been us: next time the first one gets longer.
			h.under(func() { clear(h.live.bad); h.live.slow["live:cnn0"] = 13 * time.Second })
			h.play(sam, cnn)
			time.Sleep(14 * time.Second)
			if h.opens("live:cnn0") != 2 || h.opens("live:cnn1") != 1 {
				t.Error("no more patience than before")
			}
		})
	})
	t.Run("bytes come, the picture takes its time", func(t *testing.T) {
		inHome(t, func(h *home) {
			h.under(func() { h.live.late["live:cnn0"] = unknownTry + 5*time.Second })
			s := h.play(sam, cnn)
			time.Sleep(unknownTry + 2*time.Second)
			h.watch(sam, s, 0, time.Minute) // also long after the last deadline would have been
			if h.opens("live:cnn1") != 0 {
				t.Error("gave up on a channel that was coming in")
			}
			var steps []string
			for _, st := range got[api.Stage](h.hub, "desk") {
				steps = append(steps, st.Stage)
			}
			if !slices.Equal(slices.Compact(steps), []string{"line", "opening", "bytes", "picture"}) {
				t.Errorf("stages %v", steps)
			}
		})
	})
	t.Run("one variant is broken", func(t *testing.T) {
		inHome(t, func(h *home) {
			h.breaks(model.ErrGone, "live:cnn0")
			s := h.play(sam, cnn)
			time.Sleep(5 * time.Second)
			if h.opens("live:cnn1") != 1 || !h.beat(sam, s, api.Beat{State: "playing"}).OK {
				t.Error("no fallback")
			}
			h.p.Stop(sam, s.ID)
			h.play(sam, cnn)
			if h.opens("live:cnn0") != 1 {
				t.Error("the broken one was tried first again")
			}
			// A variant somebody picked is what they get, or a sentence.
			h.breaks(model.ErrGone, "live:cnn2")
			c := h.sheet(sam, cnn, func(r *api.PlayRequest) { r.Target.Source = "live:cnn2" })
			if c.Title != "CNN is temporarily unavailable." {
				t.Errorf("%+v", c)
			}
		})
	})
}

// A source this screen cannot be given is not a broken one: the next is tried without a word against
// it, and somebody who picked it is told why and offered the others.
func TestASourceThisScreenCannotShow(t *testing.T) {
	const why = "This channel is 4K HDR HEVC, which this device can't play, and the server is too slow to convert it."
	inHome(t, func(h *home) {
		h.under(func() { h.live.cannot = map[model.SourceID]string{"live:cnn0": why} })
		s := h.play(sam, cnn)
		time.Sleep(5 * time.Second)
		if h.opens("live:cnn0") != 1 || h.opens("live:cnn1") != 1 || !h.beat(sam, s, api.Beat{State: "playing"}).OK {
			t.Error("no fallback")
		}
		h.p.Stop(sam, s.ID)
		if h.p.failed("live:cnn0") {
			t.Error("the source is held to be broken")
		}
		c := h.sheet(sam, cnn, func(r *api.PlayRequest) { r.Target.Source = "live:cnn0" })
		if c.Title != why || len(c.Options) != 2 || c.Options[0].ID != "other" || c.Options[0].Target == nil || c.Options[0].Target.Source != "" || c.Options[1].ID != "again" {
			t.Errorf("%+v", c)
		}
		h.under(func() { h.live.cannot["live:cnn1"], h.live.cannot["live:cnn2"] = why, why })
		if c := h.sheet(sam, cnn, func(*api.PlayRequest) {}); c.Title != why {
			t.Errorf("with no other: %q", c.Title)
		}
	})
}

// A slow engine is not a broken source. Whatever it takes, up to the limit, there is a
// picture, and the house gets better at waiting for it.
func TestSlowEngine(t *testing.T) {
	all := []model.SourceID{"live:cnn0", "live:cnn1", "live:cnn2"}
	slow := func(h *home, d time.Duration) {
		h.under(func() {
			for _, s := range all {
				h.live.slow[s] = d
			}
		})
	}
	// tune plays CNN and says when the picture came and how many sources it took.
	tune := func(h *home) (took time.Duration, sources int) {
		h.t.Helper()
		before := 0
		for _, s := range all {
			before += h.opens(s)
		}
		began := time.Now()
		s := h.play(sam, cnn)
		for !h.beat(sam, s, api.Beat{State: "buffering"}).OK || h.opened(s.ID) == false {
			if time.Since(began) > tuneLimit+comesFor {
				h.t.Fatalf("no picture after %v", time.Since(began))
			}
			time.Sleep(100 * time.Millisecond)
		}
		took = time.Since(began)
		for _, s := range all {
			sources += h.opens(s)
		}
		h.p.Stop(sam, s.ID)
		time.Sleep(time.Second)
		return took, sources - before
	}
	t.Run("from the first day", func(t *testing.T) {
		inHome(t, func(h *home) {
			slow(h, 8*time.Second)
			if d, n := tune(h); n != 1 || d > 9*time.Second {
				t.Errorf("%v, %d sources", d, n)
			}
			slow(h, 14*time.Second) // a bad moment of an engine known to be slow
			if d, n := tune(h); n != 1 || d > 15*time.Second {
				t.Errorf("%v, %d sources", d, n)
			}
		})
	})
	t.Run("that used to be quick", func(t *testing.T) {
		inHome(t, func(h *home) {
			slow(h, time.Second)
			for range 5 {
				tune(h)
			}
			slow(h, 9*time.Second)
			if d, _ := tune(h); d > tuneLimit {
				t.Errorf("no picture for %v", d)
			}
			for range 3 {
				tune(h)
			}
			if d, n := tune(h); n != 1 || d > 10*time.Second {
				t.Errorf("it has not learned: %v, %d sources", d, n)
			}
			// A restart does not forget.
			var kept map[string]pace
			if ok, err := h.store.Setting(t.Context(), paceName, &kept); !ok || err != nil || kept["live"].Usual < 4 {
				t.Errorf("kept %+v, %v", kept, err)
			}
		})
	})
	t.Run("one broken source on a quick engine", func(t *testing.T) {
		inHome(t, func(h *home) {
			slow(h, time.Second)
			for range 3 {
				tune(h)
			}
			h.breaks(errHang, "live:cnn0")
			if d, n := tune(h); n != 2 || d > leastTry+2*time.Second {
				t.Errorf("%v, %d sources", d, n)
			}
			h.breaks(nil, "live:cnn0")
			if _, n := tune(h); n != 1 || h.opens("live:cnn1") != 2 {
				t.Error("the silent one was tried first again")
			}
		})
	})
	t.Run("just taken from the TV", func(t *testing.T) {
		inHome(t, func(h *home) {
			slow(h, time.Second)
			for range 3 {
				tune(h)
			}
			slow(h, 11*time.Second)
			h.tvIsOn("live:espn1", espn, "ESPN")
			h.sheet(sam, cnn)
			s := h.play(sam, cnn, choose("switch"))
			time.Sleep(12 * time.Second)
			if !h.opened(s.ID) || h.opens("live:cnn1") != 0 {
				t.Error("gave up on it while the engine was still ending the TV's stream")
			}
			if st := got[api.Stage](h.hub, "desk"); !slices.ContainsFunc(st, func(s api.Stage) bool { return s.Say == "Taking over from the living room TV" }) {
				t.Errorf("stages %+v", st)
			}
		})
	})
	t.Run("just started", func(t *testing.T) {
		inHome(t, func(h *home) {
			slow(h, time.Second)
			for range 3 {
				tune(h)
			}
			h.under(func() { h.tv.err = model.ErrUnavailable })
			time.Sleep(time.Minute)
			h.under(func() { h.tv.err = nil })
			time.Sleep(time.Minute)
			slow(h, 12*time.Second)
			if d, n := tune(h); n != 1 {
				t.Errorf("%v, %d sources", d, n)
			}
			st := got[api.Stage](h.hub, "desk")
			if !slices.ContainsFunc(st, func(s api.Stage) bool { return s.Say == sayWaking }) {
				t.Error("nobody said why")
			}
			// It is the server's engine that was away. Naming the provider sends somebody to the wrong one.
			if !strings.HasPrefix(sayWaking, "Your server ") {
				t.Errorf("who has only just started: %q", sayWaking)
			}
		})
	})
	t.Run("away for a moment", func(t *testing.T) {
		inHome(t, func(h *home) {
			h.breaks(model.ErrUnavailable, all...)
			time.AfterFunc(2*time.Second, func() { h.under(func() { clear(h.live.bad) }) })
			s := h.play(sam, cnn)
			time.Sleep(5 * time.Second)
			if !h.opened(s.ID) || h.opens("live:cnn0") != 2 {
				t.Error("it was not asked once more")
			}
		})
	})
}

// opened says whether a session has its picture.
func (h *home) opened(id string) bool {
	h.p.mu.Lock()
	defer h.p.mu.Unlock()
	s := h.p.sessions[id]
	return s != nil && s.open && s.trouble == nil
}

func TestScreenThatGoesAway(t *testing.T) {
	inHome(t, func(h *home) {
		s := h.play(mila, espn)
		h.watch(mila, s, 0, time.Minute)
		time.Sleep(idleAfter - 2*time.Second)
		if h.p.Playing("ipad") == nil {
			t.Error("gone too soon")
		}
		time.Sleep(4 * time.Second)
		if h.p.Playing("ipad") != nil || h.line.Status().Grant != "" {
			t.Error("a screen that went away still has the line")
		}
	})
}

// Stop is pressed in the moment the answer is on its way: the screen has no id to stop, only the name it asked with.
func TestStoppedByTheNameItWasAskedFor(t *testing.T) {
	inHome(t, func(h *home) {
		s, _, err := h.p.Play(h.t.Context(), sam, false, api.PlayRequest{Target: api.Target{Key: cnn}, Ask: "mine"})
		if err != nil || s == nil {
			t.Fatalf("no session: %v", err)
		}
		h.p.Stop(mila, "mine")
		h.p.Stop(sam, "")
		if h.p.Playing(sam.Screen) == nil {
			t.Fatal("another screen's word ended it, or none at all")
		}
		h.p.Stop(sam, "mine")
		time.Sleep(time.Second)
		if h.p.Playing(sam.Screen) != nil || h.line.Status().Grant != "" {
			t.Error("it still has the line")
		}
	})
}

func TestStillThere(t *testing.T) {
	const pos = 1000
	paused := func(h *home) *api.Session {
		s := h.play(mila, espn)
		time.Sleep(time.Second) // for the first picture
		h.paused(mila, s, pos, askPaused+5*time.Second)
		if q := h.open("ipad"); q == nil || q.Title != "Still watching? ESPN stops in 1 minute." || q.Options[0].Label != "Keep watching" {
			t.Fatalf("prompt %+v", q)
		}
		return s
	}
	t.Run("nobody answers", func(t *testing.T) {
		inHome(t, func(h *home) {
			s := paused(h)
			h.paused(mila, s, pos, 50*time.Second)
			if h.p.Playing("ipad") == nil {
				t.Fatal("stopped before the minute was over")
			}
			time.Sleep(10 * time.Second)
			if st := stopped(t, h, "ipad"); st == nil || st.Title != "ESPN stopped" {
				t.Errorf("%+v", st)
			}
		})
	})
	t.Run("keep it", func(t *testing.T) {
		inHome(t, func(h *home) {
			s := paused(h)
			if err := h.p.Answer(mila, h.open("ipad").ID, "keep"); err != nil {
				t.Fatal(err)
			}
			h.paused(mila, s, pos, 2*time.Minute)
			if h.p.Playing("ipad") == nil {
				t.Error("stopped anyway")
			}
		})
	})
	t.Run("not while somebody else watches", func(t *testing.T) {
		inHome(t, func(h *home) {
			s, o := h.play(mila, espn), h.play(sam, espn)
			for range int(askPaused/(5*time.Second)) + 5 {
				time.Sleep(5 * time.Second)
				h.beat(mila, s, api.Beat{Pos: 1, State: "paused"})
				h.beat(sam, o, api.Beat{Pos: float64(time.Now().Unix()), State: "playing", Played: 5})
			}
			if h.open("ipad") != nil {
				t.Error("asked although the channel stays on")
			}
		})
	})
	t.Run("four hours without a touch", func(t *testing.T) {
		inHome(t, func(h *home) {
			s := h.play(mila, espn)
			h.watch(mila, s, 0, untouched-10*time.Minute)
			h.beat(mila, s, api.Beat{Pos: float64(time.Now().Unix()), State: "playing", Touch: true})
			h.watch(mila, s, 0, time.Hour)
			if h.open("ipad") != nil {
				t.Fatal("asked although somebody was there")
			}
			h.watch(mila, s, 0, untouched-time.Hour+5*time.Second)
			if q := h.open("ipad"); q == nil || q.Title != "Still watching?" || q.Options[0].Label != "Yes" {
				t.Fatalf("prompt %+v", q)
			}
			h.watch(mila, s, 0, touchFor-10*time.Second)
			time.Sleep(12 * time.Second)
			if st := stopped(t, h, "ipad"); st == nil {
				t.Error("still playing to an empty room")
			}
		})
	})
}

func TestRecordingIsDue(t *testing.T) {
	due := func(must bool) Due {
		start := time.Now().Add(10 * time.Minute)
		return Due{Title: "Jeopardy", Channel: abc, On: "ABC", Start: start, By: start.Add(-time.Minute), Must: must}
	}
	type result struct {
		v  Verdict
		by []string
	}
	ask := func(h *home, d Due) chan result {
		out := make(chan result, 1)
		go func() { v, by := h.p.AskAboutRecording(h.t.Context(), d); out <- result{v, by} }()
		synctest.Wait()
		return out
	}
	t.Run("a screen here", func(t *testing.T) {
		for option, want := range map[string]Verdict{"switch": Record, "skip": Skip, "": NoAnswer} {
			inHome(t, func(h *home) {
				h.play(mila, espn)
				out := ask(h, due(false))
				q := h.open("ipad")
				if q == nil || q.Title != "Jeopardy records at 12:10 AM on ABC. You're watching ESPN." ||
					q.Options[0].Label != "Switch to ABC at 12:10 AM" || q.Options[1].Label != "Skip the recording" || q.Default != "skip" {
					t.Fatalf("prompt %+v", q)
				}
				if option != "" {
					_ = h.p.Answer(mila, q.ID, option)
				}
				if r := <-out; r.v != want {
					t.Errorf("%q: verdict %+v", option, r)
				}
			})
		}
	})
	t.Run("another app, and every screen is closed: a message brings a grown-up", func(t *testing.T) {
		inHome(t, func(h *home) {
			h.under(func() { h.hub.online, h.hub.away = nil, 1 })
			h.tvIsOn("live:espn1", espn, "ESPN")
			out := ask(h, due(true))
			if m := got[string](h.hub, "away"); len(m) != 1 || m[0] != "Jeopardy records at 12:10 AM, but the living room TV is streaming. Open Tallylamp to decide." {
				t.Errorf("sent %q", m)
			}
			if q := h.p.PromptsFor(mila); len(q) != 0 {
				t.Errorf("a kid came and was asked: %+v", q)
			}
			q := h.p.PromptsFor(ada)
			if len(q) != 1 {
				t.Fatalf("Ada came, and there is nothing to answer: %+v", q)
			}
			if err := h.p.Answer(ada, q[0].ID, "record"); err != nil {
				t.Fatal(err)
			}
			if r := <-out; r.v != Record {
				t.Errorf("verdict %+v", r)
			}
		})
	})
	t.Run("another app: the adults are asked", func(t *testing.T) {
		inHome(t, func(h *home) {
			h.tvIsOn("live:espn1", espn, "ESPN")
			out := ask(h, due(true))
			if h.open("ipad") != nil {
				t.Error("a kid was asked")
			}
			q := h.open("desk")
			if q == nil || q.Title != "Jeopardy records at 12:10 AM, but the living room TV is streaming." || q.Options[0].Note != "Stops the living room TV" || q.Default != "skip" {
				t.Fatalf("prompt %+v", q)
			}
			if err := h.p.Answer(ada, q.ID, "record"); err != nil {
				t.Fatal(err)
			}
			if r := <-out; r.v != Record || !slices.Equal(r.by, []string{"sofa"}) {
				t.Errorf("verdict %+v", r)
			}
			synctest.Wait()
			if h.open("desk") != nil {
				t.Error("the question stayed on the other adult's screen")
			}
		})
	})
}

// A channel that the provider lets go of was ended by nobody: a screen may look by itself whether it is back. One that
// somebody turned off stays off.
func TestAChannelTheProviderDropped(t *testing.T) {
	inHome(t, func(h *home) {
		s := h.play(mila, espn)
		h.watch(mila, s, 0, time.Minute)
		h.under(func() { h.live.shy = true })
		time.Sleep(10 * time.Second)
		if got := stopped(t, h, mila.Screen); got == nil || !got.Lost || !strings.HasPrefix(got.Title, "The provider stopped sending") {
			t.Errorf("%+v", got)
		}
	})
	inHome(t, func(h *home) {
		s := h.play(mila, espn)
		h.watch(mila, s, 0, time.Minute)
		if err := h.p.StopLine(t.Context(), sam, ""); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if got := stopped(t, h, mila.Screen); got == nil || got.Lost {
			t.Errorf("%+v", got)
		}
	})
}
