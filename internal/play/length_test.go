package play

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// The fake catalog tells how long films and their copies run.
func (c *fakeCatalog) Seconds(x *model.Copy) int {
	if f := c.facts[x.Source]; f != nil {
		return f.Seconds
	}
	return 0
}

func (c *fakeCatalog) Cuts(t *model.Title) (least, most int) { return c.cuts[t.Key], c.cuts[t.Key] }

func (c *fakeCatalog) AskLengths(_ context.Context, t *model.Title, _ []string, _ time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.asked = append(c.asked, t.Key)
	for src, sec := range c.answers {
		f := seen(720, "")
		if c.facts[src] != nil {
			*f = *c.facts[src]
		}
		f.Seconds = sec
		c.facts[src] = f
	}
}

// heatIs makes Heat a film of so many minutes by the table, 0 for none, with copies such as "movie:1 en 116": the number
// is what the provider says it runs, 0 for nothing. The first has the best picture. The headers say what the provider does.
func heatIs(h *home, table int, list ...string) {
	film := h.cat.titles[heat]
	film.Copies = nil
	h.cat.facts, h.cat.cuts, h.films.bad, h.films.long = map[model.SourceID]*model.Facts{}, map[string]int{heat: table}, map[model.SourceID]error{}, map[model.SourceID]int{}
	for i, x := range list {
		part := strings.Fields(x)
		src := model.SourceID(part[0])
		film.Copies = append(film.Copies, model.Copy{Source: src, Lang: part[1], Ext: "mkv", Rank: i})
		f := seen(1080-360*min(i, 1), part[1])
		if part[2] != "0" {
			d, err := time.ParseDuration(part[2] + "m")
			if err != nil {
				h.t.Fatal(err)
			}
			f.Seconds, h.films.long[src] = int(d.Seconds()), int(d.Minutes())
		}
		h.cat.facts[src] = f
	}
	h.cat.titles[heat] = film
}

func (h *home) plays(want model.SourceID, opt ...func(*api.PlayRequest)) *api.Session {
	h.t.Helper()
	s := h.play(sam, heat, opt...)
	if s.Source != want {
		h.t.Errorf("plays %s, want %s", s.Source, want)
	}
	return s
}

func (h *home) hasOpened(want ...model.SourceID) {
	h.t.Helper()
	if got := h.openedFilms(); !slices.Equal(got, want) {
		h.t.Errorf("opened %v, want %v", got, want)
	}
}

func pressed(o api.ConflictOption) func(*api.PlayRequest) {
	return func(r *api.PlayRequest) { r.Choice, r.Target = o.ID, *o.Target }
}

const anyway = "anyway|Play it anyway"

// A wrong file can be any movie. A child is not offered it, and does not get it by choosing that version either.
func TestAChildGetsNoOtherMovie(t *testing.T) {
	refused := func(h *home, opt ...func(*api.PlayRequest)) {
		h.t.Helper()
		_, c, err := h.press(mila, heat, opt...)
		if no, ok := errors.AsType[*Problem](err); !ok || c != nil || no.Message != "This may be another movie. An adult can play it." {
			h.t.Errorf("%+v, %v", c, err)
		}
	}
	from := func(src model.SourceID) func(*api.PlayRequest) {
		return func(r *api.PlayRequest) { r.Target.Source = src }
	}
	t.Run("the only one", func(t *testing.T) {
		inHome(t, func(h *home) {
			heatIs(h, 48, "movie:other en 128")
			refused(h)
			refused(h, from("movie:other"))
			refused(h, from("movie:other"), choose(chooseAnyway))
			h.hasOpened()
			if h.store.picked != "" {
				t.Errorf("picked %q", h.store.picked)
			}
		})
	})
	t.Run("one that only its header tells", func(t *testing.T) {
		inHome(t, func(h *home) {
			heatIs(h, 48, "movie:other en 0")
			h.films.long["movie:other"] = 128
			refused(h)
			refused(h, from("movie:other"))
		})
	})
	t.Run("choosing it from the versions says who can play it, though another is left", func(t *testing.T) {
		inHome(t, func(h *home) {
			heatIs(h, 48, "movie:other en 128", "movie:fr fr 48")
			refused(h, from("movie:other"))
			h.hasOpened()
		})
	})
	t.Run("one that was picked before does not count", func(t *testing.T) {
		inHome(t, func(h *home) {
			// In another language: had it counted, only copies in that one would play without asking.
			heatIs(h, 48, "movie:other fr 128", "movie:right en 48")
			h.store.picked = "movie:other"
			if s := h.play(mila, heat); s.Source != "movie:right" {
				t.Errorf("plays %s", s.Source)
			}
		})
	})
	t.Run("the movie in another language is offered, and nothing else", func(t *testing.T) {
		inHome(t, func(h *home) {
			heatIs(h, 48, "movie:other en 128", "movie:fr fr 48")
			expect(t, h.sheet(mila, heat), "This may be another movie", "This version of Heat runs 2 hours 8 minutes, but the movie is 48 minutes long. One other version, in French.", "copy-1|Play in French")
		})
	})
	t.Run("nor beside one that failed", func(t *testing.T) {
		inHome(t, func(h *home) {
			heatIs(h, 83, "movie:other en 116", "movie:right en 83")
			gone(h, "movie:right")
			expect(t, h.sheet(mila, heat), "Heat is temporarily unavailable.", "", "again|Try again")
		})
	})
}

func TestAVersionOfAnotherLengthNeverStartsByItself(t *testing.T) {
	const far = "Runs 1 hour 56 minutes instead of 1 hour 23 minutes: probably another movie"
	t.Run("not first, though its picture is better", func(t *testing.T) {
		inHome(t, func(h *home) {
			heatIs(h, 83, "movie:other en 116", "movie:right en 83")
			s := h.plays("movie:right")
			h.hasOpened("movie:right")
			if len(s.Variants) != 2 || s.Variants[1].Source != "movie:other" || !s.Variants[1].Odd || !strings.HasPrefix(s.Variants[1].Here, far) || s.Variants[0].Odd || !s.Variants[0].Best {
				t.Errorf("the versions %+v", s.Variants)
			}
			if s.Duration != 83*60 {
				t.Errorf("it runs %v", s.Duration)
			}
			// The TV app's row has room for the sentence only when nothing stands before or beside it.
			if x := s.Variants[1]; x.Line != "" || x.Size != "" || s.Variants[0].Line == "" || s.Variants[0].Size == "" || s.Line != s.Variants[0].Line {
				t.Errorf("the rows %q %q and %q %q", x.Line, x.Size, s.Variants[0].Line, s.Variants[0].Size)
			}
		})
	})
	t.Run("nor after the right one failed, nor after Try again", func(t *testing.T) {
		inHome(t, func(h *home) {
			heatIs(h, 83, "movie:other en 116", "movie:right en 83")
			gone(h, "movie:right")
			for _, how := range []string{"", "again", ""} {
				c := h.sheet(sam, heat, choose(how))
				expect(t, c, "Heat is temporarily unavailable.", "One more version may be another movie: it runs 1 hour 56 minutes, but the movie is 1 hour 23 minutes long.", "again|Try again", anyway)
			}
			h.hasOpened("movie:right", "movie:right", "movie:right")
		})
	})
	t.Run("nor is it offered as a copy in another language", func(t *testing.T) {
		inHome(t, func(h *home) {
			heatIs(h, 83, "movie:fr fr 116", "movie:right en 83", "movie:de de 83")
			gone(h, "movie:right")
			expect(t, h.sheet(sam, heat), "Heat is temporarily unavailable in English.",
				"One other version, in German. One more version may be another movie: it runs 1 hour 56 minutes, but the movie is 1 hour 23 minutes long.", "again|Try again", "copy-1|Play in German", anyway)
		})
	})
	t.Run("most copies agree, without the table", func(t *testing.T) {
		inHome(t, func(h *home) {
			heatIs(h, 0, "movie:other en 111", "movie:2 en 78", "movie:3 en 75")
			h.plays("movie:2")
		})
	})
	t.Run("the only one: they are asked, and what they press for plays from then on", func(t *testing.T) {
		inHome(t, func(h *home) {
			heatIs(h, 48, "movie:other en 128")
			c := h.sheet(sam, heat)
			expect(t, c, "This may be another movie", "The only version of Heat runs 2 hours 8 minutes, but the movie is 48 minutes long.", anyway)
			if !c.Options[0].Primary || h.store.picked != "" {
				t.Errorf("%+v, picked %q", c.Options[0], h.store.picked)
			}
			h.hasOpened()
			if _, err := h.p.Bring(t.Context(), sam, heat, "movie:other"); !errors.Is(err, errMayBeAnother) || len(h.films.fetched) > 0 {
				t.Errorf("fetched ahead: %v %v", h.films.fetched, err)
			}
			h.plays("movie:other", pressed(c.Options[0]))
			if h.store.picked != "movie:other" {
				t.Fatalf("picked %q", h.store.picked)
			}
			h.plays("movie:other") // a picked one plays without a question
			if _, err := h.p.Bring(t.Context(), sam, heat, "movie:other"); err != nil || len(h.films.fetched) != 1 {
				t.Errorf("the picked one is not fetched: %v %v", h.films.fetched, err)
			}
		})
	})
	// Nothing of it, also not in what a screen is sent and does not draw, and no holder whose change would ask again.
	nobody := func(h *home, c *api.Conflict) {
		h.t.Helper()
		if c.ID != "" || !reflect.DeepEqual(c.Holder, api.Line{State: c.Holder.State}) {
			h.t.Errorf("%q: %+v", c.ID, c.Holder)
		}
	}
	t.Run("what somebody else watches meanwhile has no place in the question", func(t *testing.T) {
		inHome(t, func(h *home) {
			heatIs(h, 48, "movie:other en 128")
			h.play(mila, espn)
			c := h.sheet(sam, heat)
			expect(t, c, "This may be another movie", "The only version of Heat runs 2 hours 8 minutes, but the movie is 48 minutes long.", anyway)
			nobody(h, c)
		})
	})
	t.Run("nor what is recorded", func(t *testing.T) {
		inHome(t, func(h *home) {
			heatIs(h, 48, "movie:other en 128")
			defer h.record(abc, "Jeopardy", time.Now().Add(20*time.Minute))()
			nobody(h, h.sheet(sam, heat))
		})
	})
	t.Run("a private screen plays it and writes nothing down", func(t *testing.T) {
		inHome(t, func(h *home) {
			heatIs(h, 48, "movie:other en 128")
			c := h.sheet(sam, heat)
			h.plays("movie:other", pressed(c.Options[0]), func(r *api.PlayRequest) { r.Private = true })
			if h.store.picked != "" {
				t.Errorf("picked %q", h.store.picked)
			}
		})
	})
	t.Run("the only one in their language: the other language is offered beside it", func(t *testing.T) {
		inHome(t, func(h *home) {
			heatIs(h, 48, "movie:other en 128", "movie:fr fr 48")
			c := h.sheet(sam, heat)
			// The movie itself comes first and is the big button.
			expect(t, c, "This may be another movie", "This version of Heat runs 2 hours 8 minutes, but the movie is 48 minutes long. One other version, in French.", "copy-1|Play in French", anyway)
			if !c.Options[0].Primary || c.Options[1].Primary {
				t.Errorf("%+v", c.Options)
			}
			h.hasOpened()
			h.plays("movie:fr", pressed(c.Options[0]))
		})
	})
	t.Run("a piece of the movie", func(t *testing.T) {
		inHome(t, func(h *home) {
			heatIs(h, 0, "movie:piece en 5", "movie:whole en 100")
			h.plays("movie:whole")
		})
		inHome(t, func(h *home) {
			heatIs(h, 100, "movie:piece en 5", "movie:whole en 100")
			gone(h, "movie:whole")
			expect(t, h.sheet(sam, heat), "Heat is temporarily unavailable.",
				"One more version may not be the whole movie: it runs 5 minutes, but the movie is 1 hour 40 minutes long.", "again|Try again", anyway)
		})
	})
	t.Run("the right one turns out to be in another language: the other is still no way round asking", func(t *testing.T) {
		inHome(t, func(h *home) {
			heatIs(h, 83, "movie:other en 116", "movie:right en 83")
			h.films.speak = map[model.SourceID][]string{"movie:right": {"fr"}}
			expect(t, h.sheet(sam, heat), "Heat is labeled English, but its audio is French.",
				"One more version may be another movie: it runs 1 hour 56 minutes, but the movie is 1 hour 23 minutes long.", "copy-1|Play in French", anyway)
		})
	})
	t.Run("a second picture does not ask", func(t *testing.T) {
		inHome(t, func(h *home) {
			heatIs(h, 48, "movie:other en 128")
			s := h.play(sam, "c:us:espn")
			_, _, err := h.press(sam, heat, func(r *api.PlayRequest) { r.Beside = s.ID })
			if !errors.Is(err, errNotBeside) {
				t.Errorf("%v", err)
			}
		})
	})
}

// What nobody knew before is in the header of the file, which is left like one in another language.
func TestAHeaderThatSaysItIsAnotherMovie(t *testing.T) {
	t.Run("the next one is tried", func(t *testing.T) {
		inHome(t, func(h *home) {
			heatIs(h, 83, "movie:1 en 0", "movie:2 en 83")
			h.films.long["movie:1"] = 116
			s := h.plays("movie:2")
			h.hasOpened("movie:1", "movie:2")
			if len(s.Variants) != 2 || s.Variants[1].Source != "movie:1" || !s.Variants[1].Odd {
				t.Errorf("the versions %+v", s.Variants)
			}
			if h.p.failed("movie:1") {
				t.Error("it is held to be broken")
			}
		})
	})
	t.Run("and the right one fails: nobody says the provider is down", func(t *testing.T) {
		inHome(t, func(h *home) {
			heatIs(h, 83, "movie:1 en 0", "movie:2 en 83")
			h.films.long["movie:1"] = 116
			h.films.bad["movie:2"] = model.ErrUnavailable
			expect(t, h.sheet(sam, heat), "Heat is temporarily unavailable.", "One more version may be another movie: it runs 1 hour 56 minutes, but the movie is 1 hour 23 minutes long.", "again|Try again", anyway)
		})
	})
	t.Run("the only one: they are asked", func(t *testing.T) {
		inHome(t, func(h *home) {
			heatIs(h, 83, "movie:1 en 0")
			h.films.long["movie:1"] = 116
			c := h.sheet(sam, heat)
			expect(t, c, "This may be another movie", "The only version of Heat runs 1 hour 56 minutes, but the movie is 1 hour 23 minutes long.", anyway)
			h.plays("movie:1", pressed(c.Options[0]))
		})
	})
	t.Run("a picked one plays", func(t *testing.T) {
		inHome(t, func(h *home) {
			heatIs(h, 83, "movie:1 en 0", "movie:2 en 83")
			h.films.long["movie:1"], h.store.picked = 116, "movie:1"
			h.plays("movie:1")
		})
	})
}

// One that was picked and sent for is another movie still once the pick is dropped: calling it off finds it.
func TestAVersionOfAnotherLengthCanBeCalledOff(t *testing.T) {
	inHome(t, func(h *home) {
		heatIs(h, 83, "movie:other en 116", "movie:right en 83")
		h.films.set("movie:other", func(s *model.FilmStatus) { s.Queued = true })
		if err := h.p.DontBring(t.Context(), sam, heat); err != nil || !slices.Equal(h.films.called, []model.SourceID{"movie:other"}) {
			t.Errorf("called off %v, %v", h.films.called, err)
		}
	})
}

// A version whose length only its header tells is listed with what is odd about it, also while it plays.
func TestWhatTheHeaderSaysIsOnTheVersionsRow(t *testing.T) {
	inHome(t, func(h *home) {
		heatIs(h, 83, "movie:1 en 0")
		h.films.long["movie:1"] = 95
		s := h.plays("movie:1")
		if len(s.Variants) != 1 || !s.Variants[0].Odd || !strings.HasPrefix(s.Variants[0].Here, "Runs 1 hour 35 minutes instead of 1 hour 23 minutes: a longer cut or another movie") {
			t.Errorf("the versions %+v", s.Variants)
		}
	})
}

func TestTheLengthsAreAskedForBeforeTheChoice(t *testing.T) {
	inHome(t, func(h *home) {
		heatIs(h, 83, "movie:other en 0", "movie:right en 0")
		h.cat.answers = map[model.SourceID]int{"movie:other": 116 * 60, "movie:right": 83 * 60}
		h.plays("movie:right") // and the other one was never opened
		h.hasOpened("movie:right")
		if !slices.Equal(h.cat.asked, []string{heat}) {
			t.Errorf("asked about %v", h.cat.asked)
		}
		h.cat.asked = nil
		h.plays("movie:other", func(r *api.PlayRequest) { r.Target.Source = "movie:other" }) // nothing to choose
		h.play(sam, lamp)
		if len(h.cat.asked) != 0 {
			t.Errorf("asked about %v", h.cat.asked)
		}
	})
}

func TestAPlaceKeptInAVersionOfAnotherLength(t *testing.T) {
	kept := func(h *home, pos, dur float64) {
		h.store.places[sam.Profile+heat] = Place{Key: heat, Pos: pos, Dur: dur * 60, Where: "Desk", Updated: time.Now().Add(-time.Hour)}
	}
	t.Run("is not used, and is replaced once something was watched", func(t *testing.T) {
		inHome(t, func(h *home) {
			heatIs(h, 83, "movie:right en 83")
			kept(h, 2400, 116)
			s := h.plays("movie:right")
			if s.Start != 0 || s.Before != nil {
				t.Errorf("starts at %v, way back %+v", s.Start, s.Before)
			}
			h.watch(sam, s, 0, 5*time.Second)
			if got := h.place(sam, heat); got.Pos != 2400 {
				t.Errorf("a glance wrote over it: %+v", got)
			}
			h.watch(sam, s, 5, 40*time.Second)
			if got := h.place(sam, heat); got.Pos != 45 || got.Dur != 83*60 {
				t.Errorf("the place %+v", got)
			}
		})
	})
	t.Run("is not used when only the header tells", func(t *testing.T) {
		inHome(t, func(h *home) {
			heatIs(h, 0, "movie:1 en 0")
			h.films.long["movie:1"] = 83
			kept(h, 2400, 116)
			if s := h.plays("movie:1"); s.Start != 0 {
				t.Errorf("starts at %v", s.Start)
			}
		})
	})
	t.Run("is used when the length fits", func(t *testing.T) {
		inHome(t, func(h *home) {
			heatIs(h, 83, "movie:right en 83")
			kept(h, 2400, 85)
			if s := h.plays("movie:right"); s.Start != 2400 {
				t.Errorf("starts at %v", s.Start)
			}
		})
	})
	t.Run("half seen in the right version, another one is played: each has its place", func(t *testing.T) {
		inHome(t, func(h *home) {
			heatIs(h, 83, "movie:other en 116", "movie:right en 83")
			kept(h, 2400, 83)
			pick := func(r *api.PlayRequest) { r.Target.Source = "movie:other" }
			h.store.picked = "movie:other"
			s := h.plays("movie:other", pick)
			if s.Start != 0 {
				t.Errorf("starts at %v", s.Start)
			}
			h.watch(sam, s, 0, 2*time.Minute)
			h.p.Stop(sam, s.ID)
			if got := h.place(sam, heat); got.Pos != 120 || got.Dur != 116*60 {
				t.Errorf("the place in the one they picked %+v", got)
			}
			if s := h.plays("movie:other", pick); s.Start != 120 || s.Before != nil {
				t.Errorf("the picked one starts at %v, way back %+v", s.Start, s.Before)
			}
			h.store.picked = ""
			s = h.plays("movie:right")
			if s.Start != 2400 {
				t.Errorf("the right one starts at %v", s.Start)
			}
			h.watch(sam, s, 2400, time.Minute)
			h.p.Stop(sam, s.ID)
			if got := h.place(sam, heat); got.Pos != 2460 || got.Dur != 83*60 {
				t.Errorf("the place %+v", got)
			}
			if s := h.plays("movie:other", pick); s.Start != 120 {
				t.Errorf("and the other one starts at %v", s.Start)
			}
		})
	})
	t.Run("the picked one watched to its end counts as watched", func(t *testing.T) {
		inHome(t, func(h *home) {
			heatIs(h, 83, "movie:other en 116", "movie:right en 83")
			kept(h, 2400, 83)
			h.store.picked = "movie:other"
			s := h.plays("movie:other")
			h.watch(sam, s, 0, 40*time.Second)
			h.watch(sam, s, 116*60-60, 30*time.Second)
			h.beat(sam, s, api.Beat{Pos: 116 * 60, State: "ended"})
			if got := h.place(sam, heat); !got.Done || got.Dur != 116*60 {
				t.Errorf("the place %+v", got)
			}
		})
	})
	t.Run("a named moment is where it begins", func(t *testing.T) {
		inHome(t, func(h *home) {
			heatIs(h, 83, "movie:right en 83")
			kept(h, 2400, 116)
			if s := h.plays("movie:right", second(600)); s.Start != 600 {
				t.Errorf("starts at %v", s.Start)
			}
		})
	})
}
