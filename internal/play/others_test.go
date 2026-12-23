package play

import (
	"cmp"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// One film as a provider lists it: the best copies are in English, one that says so speaks French, and
// the rest are for other houses. Seen at home: the English ones were gone, and the film went on
// through four languages until one gave a picture.
func manyCopies(h *home) {
	lang := func(l string, tags ...string) model.Copy {
		n := len(h.cat.titles[heat].Copies)
		return model.Copy{Source: model.SourceID([]string{"movie:uhd", "movie:hd", "movie:sq", "movie:bg", "movie:mislabelled"}[n]), Lang: l, Tags: tags, Ext: "mkv", Rank: n}
	}
	film := h.cat.titles[heat]
	film.Copies = nil
	h.cat.titles[heat] = film
	for _, x := range [][]string{{"en", "4K"}, {"en"}, {"sq"}, {"bg"}, {"en"}} {
		film.Copies = append(film.Copies, lang(x[0], x[1:]...))
		h.cat.titles[heat] = film
	}
	h.cat.facts = map[model.SourceID]*model.Facts{"movie:mislabelled": {From: model.FromProvider, Video: "h264", Width: 1920, Height: 1080, Audio: []model.Sound{{Codec: "aac", Channels: 2, Lang: "fr"}}}}
	h.store.prefs.Languages = []string{"en"}
	h.films.bad = map[model.SourceID]error{}
}

func gone(h *home, sources ...model.SourceID) {
	for _, s := range sources {
		h.films.bad[s] = model.ErrGone
	}
}

func (h *home) openedFilms() (out []model.SourceID) {
	h.under(func() { out = slices.Clone(h.films.opened) })
	return out
}

func TestOnlyCopiesInALanguageTheyUnderstandPlayByThemselves(t *testing.T) {
	const title, body = "Heat isn't coming through in English right now.", "Three more copies, in French, Albanian and Bulgarian."
	offers := []string{"again|Try again", "copy-1|Play it in French", "copy-2|Play it in Albanian", "copy-3|Play it in Bulgarian"}
	t.Run("the next one in their language", func(t *testing.T) {
		inHome(t, func(h *home) {
			manyCopies(h)
			gone(h, "movie:hd") // what this screen plays as it is comes first
			if s := h.play(sam, heat); s.Source != "movie:uhd" || len(s.Variants) != 5 {
				t.Errorf("plays %s of %d copies", s.Source, len(s.Variants))
			}
		})
	})
	t.Run("then they are asked, and one press plays another", func(t *testing.T) {
		inHome(t, func(h *home) {
			manyCopies(h)
			gone(h, "movie:uhd", "movie:hd")
			for range 2 { // also when both have just failed, which moves them to the end of their language only
				c := h.sheet(sam, heat)
				expect(t, c, title, body, offers...)
				if o := c.Options[1]; o.Target == nil || o.Target.Source != "movie:mislabelled" || o.Primary {
					t.Errorf("the French one: %+v", o)
				}
			}
			if seen := h.openedFilms(); !slices.Equal(seen, []model.SourceID{"movie:hd", "movie:uhd", "movie:hd", "movie:uhd"}) && !slices.Equal(seen, []model.SourceID{"movie:hd", "movie:uhd", "movie:uhd", "movie:hd"}) {
				t.Errorf("tried %v", seen)
			}
			c := h.sheet(sam, heat)
			s := h.play(sam, heat, choose("copy-3"), func(r *api.PlayRequest) { r.Target = *c.Options[3].Target })
			if s.Source != "movie:bg" {
				t.Errorf("plays %s", s.Source)
			}
		})
	})
	t.Run("a copy without a language is no surprise", func(t *testing.T) {
		inHome(t, func(h *home) {
			manyCopies(h)
			h.cat.titles[heat].Copies[3].Lang = ""
			gone(h, "movie:uhd", "movie:hd")
			if s := h.play(sam, heat); s.Source != "movie:bg" {
				t.Errorf("plays %s", s.Source)
			}
		})
	})
	t.Run("nor is the sound they chose for it", func(t *testing.T) {
		inHome(t, func(h *home) {
			manyCopies(h)
			h.store.tracks[sam.Profile+heat] = api.TracksChoice{Audio: "bg"}
			gone(h, "movie:uhd", "movie:hd")
			if s := h.play(sam, heat); s.Source != "movie:bg" {
				t.Errorf("plays %s", s.Source)
			}
		})
	})
	t.Run("nothing in their language: the best of the others, and that language only", func(t *testing.T) {
		inHome(t, func(h *home) {
			manyCopies(h)
			h.store.prefs.Languages = []string{"ja"}
			h.cat.titles[heat].Copies[4].Lang = "bg"
			h.cat.facts = nil
			gone(h, "movie:uhd", "movie:hd")
			expect(t, h.sheet(sam, heat), title, "Three more copies, in Albanian and Bulgarian.", "again|Try again", "copy-1|Play it in Albanian", "copy-2|Play it in Bulgarian")
		})
	})
	t.Run("the one they picked", func(t *testing.T) {
		inHome(t, func(h *home) {
			manyCopies(h)
			gone(h, "movie:uhd")
			c := h.sheet(sam, heat, func(r *api.PlayRequest) { r.Target.Source = "movie:uhd" })
			expect(t, c, "Heat isn't coming through right now.", "Four more copies, in English, French, Albanian and Bulgarian.",
				"again|Try again", "copy-1|Play another one in English", "copy-2|Play it in French", "copy-3|Play it in Albanian")
		})
	})
	t.Run("one they picked in another language, and it is gone", func(t *testing.T) {
		inHome(t, func(h *home) {
			copiesOf(h, "movie:en en", "movie:de de", "movie:de2 de", "movie:fr fr")
			h.store.picked = "movie:de"
			gone(h, "movie:de")
			if s := h.play(sam, heat); s.Source != "movie:de2" {
				t.Errorf("plays %s, not the other German one", s.Source)
			}
			gone(h, "movie:de2")
			for range 2 { // the second time it is known to have failed
				expect(t, h.sheet(sam, heat), "Heat isn't coming through in German right now.", "Two more copies, in English and French.",
					"again|Try again", "copy-1|Play it in English", "copy-2|Play it in French")
			}
			if seen := h.openedFilms(); slices.Contains(seen, "movie:en") {
				t.Errorf("tried %v", seen)
			}
		})
	})
	t.Run("the provider is down: other copies are no help", func(t *testing.T) {
		inHome(t, func(h *home) {
			manyCopies(h)
			for _, x := range h.cat.titles[heat].Copies {
				h.films.bad[x.Source] = errors.Join(model.ErrUnavailable)
			}
			expect(t, h.sheet(sam, heat), "The provider isn't answering.", "", "again|Try again")
		})
	})
	t.Run("an episode", func(t *testing.T) {
		inHome(t, func(h *home) {
			manyCopies(h)
			ep := &h.cat.episodes[lamp][1]
			ep.Copies = append(ep.Copies, model.Copy{Source: "episode:fr", Lang: "fr", Ext: "mkv", Rank: 1})
			gone(h, ep.Copies[0].Source)
			expect(t, h.sheet(sam, ep.Key), "The Lamp isn't coming through in English right now.", "One more copy, in French.", "again|Try again", "copy-1|Play it in French")
		})
	})
	t.Run("a page from before the lists were read again", func(t *testing.T) {
		inHome(t, func(h *home) {
			manyCopies(h)
			h.cat.kept = map[model.SourceID]model.SourceID{"movie:old": "movie:bg"}
			if s := h.play(sam, heat, func(r *api.PlayRequest) { r.Target.Source = "movie:old" }); s.Source != "movie:bg" {
				t.Errorf("plays %s", s.Source)
			}
		})
	})
}

// copiesOf makes a film of these copies: "movie:1 en", best first.
func copiesOf(h *home, list ...string) {
	film := h.cat.titles[heat]
	film.Copies = nil
	for i, x := range list {
		src, lang, _ := strings.Cut(x, " ")
		film.Copies = append(film.Copies, model.Copy{Source: model.SourceID(src), Lang: lang, Ext: "mkv", Rank: i})
	}
	h.cat.titles[heat] = film
	h.cat.facts, h.films.bad, h.films.speak = map[model.SourceID]*model.Facts{}, map[model.SourceID]error{}, map[model.SourceID][]string{}
}

func seen(height int, lang string) *model.Facts {
	return &model.Facts{From: model.FromProvider, Video: "h264", Width: height * 16 / 9, Height: height, Audio: []model.Sound{{Codec: "aac", Channels: 2, Lang: lang}}}
}

// Seen in a review: a film with nothing in the person's language. The French copy failed, stood behind
// the Bulgarian one from then on, and "Try again" played Bulgarian.
func TestTryAgainKeepsTheLanguageTheyStartedIn(t *testing.T) {
	const title, body = "Heat isn't coming through in French right now.", "One more copy, in Bulgarian."
	offers := []string{"again|Try again", "copy-1|Play it in Bulgarian"}
	for name, c := range map[string]struct {
		before func(h *home)
		title  string
		learnt func(h *home) // between the first press and the second
	}{
		"as labelled": {before: func(h *home) { copiesOf(h, "movie:fr fr", "movie:bg bg") }},
		"labelled English and known to be French": {before: func(h *home) {
			copiesOf(h, "movie:fr en", "movie:bg bg")
			h.cat.facts["movie:fr"] = seen(1080, "fr")
		}},
		"the other one is found to be better meanwhile": {before: func(h *home) { copiesOf(h, "movie:fr fr", "movie:bg bg") },
			learnt: func(h *home) { h.cat.facts["movie:fr"], h.cat.facts["movie:bg"] = seen(360, "fr"), seen(1080, "bg") }},
		"it is found to be French meanwhile": {before: func(h *home) { copiesOf(h, "movie:fr en", "movie:bg bg") }, title: "Heat isn't coming through in English right now.",
			learnt: func(h *home) { h.cat.facts["movie:fr"] = seen(1080, "fr") }},
		"it has another number meanwhile": {before: func(h *home) { copiesOf(h, "movie:fr fr", "movie:bg bg") },
			learnt: func(h *home) {
				h.cat.titles[heat].Copies[0].Source, h.cat.kept = "movie:fr2", map[model.SourceID]model.SourceID{"movie:fr": "movie:fr2"}
				gone(h, "movie:fr2")
			}},
	} {
		t.Run(name, func(t *testing.T) {
			inHome(t, func(h *home) {
				c.before(h)
				gone(h, "movie:fr")
				expect(t, h.sheet(sam, heat), cmp.Or(c.title, title), body, offers...)
				if c.learnt != nil {
					h.under(func() { c.learnt(h) })
				}
				expect(t, h.sheet(sam, heat, choose("again")), title, body, offers...)
				last := h.sheet(sam, heat) // Play, on its page
				expect(t, last, title, body, offers...)
				if seen := h.openedFilms(); slices.Contains(seen, "movie:bg") {
					t.Errorf("tried %v", seen)
				}
				if s := h.play(sam, heat, choose("copy-1"), func(r *api.PlayRequest) { r.Target = *last.Options[1].Target }); s.Source != "movie:bg" {
					t.Errorf("plays %s", s.Source)
				}
				if s := h.play(sam, heat); s.Source != "movie:bg" { // which is what they started with now
					t.Errorf("then plays %s", s.Source)
				}
			})
		})
	}
	t.Run("what they pick for it comes first all the same", func(t *testing.T) {
		inHome(t, func(h *home) {
			copiesOf(h, "movie:fr fr", "movie:bg bg")
			gone(h, "movie:fr")
			h.sheet(sam, heat)
			h.under(func() { h.store.picked = "movie:bg" })
			if s := h.play(sam, heat); s.Source != "movie:bg" {
				t.Errorf("plays %s", s.Source)
			}
		})
	})
	t.Run("the next episode comes from the same row", func(t *testing.T) {
		inHome(t, func(h *home) {
			eps := h.cat.episodes[lamp]
			for i := range eps {
				n := string(eps[i].Copies[0].Source)
				eps[i].Copies = []model.Copy{{Source: model.SourceID(n + "1"), Of: "series:fr", Lang: "fr", Ext: "mkv"}, {Source: model.SourceID(n + "2"), Of: "series:bg", Lang: "bg", Ext: "mkv", Rank: 1}}
			}
			h.cat.facts = map[model.SourceID]*model.Facts{eps[2].Copies[0].Source: seen(360, "fr"), eps[2].Copies[1].Source: seen(1080, "bg")}
			for _, e := range eps[1:3] {
				if s := h.play(sam, e.Key); s.Source != e.Copies[0].Source {
					t.Errorf("%s plays %s", e.Key, s.Source)
				}
			}
		})
	})
}

// A label promises English, and only the header of the file, read when it is opened, says that it is
// French. Nobody hears that by surprise.
func TestAHeaderInAnotherLanguage(t *testing.T) {
	opened := func(h *home, want ...model.SourceID) {
		t.Helper()
		if got := h.openedFilms(); !slices.Equal(got, want) {
			h.t.Errorf("opened %v, want %v", got, want)
		}
	}
	french := func(h *home, sources ...model.SourceID) {
		for _, s := range sources {
			h.films.speak[s] = []string{"fr"}
		}
	}
	plays := func(h *home, want model.SourceID, opt ...func(*api.PlayRequest)) *api.Session {
		h.t.Helper()
		s := h.play(sam, heat, opt...)
		if s.Source != want {
			h.t.Errorf("plays %s, want %s", s.Source, want)
		}
		return s
	}
	for name, run := range map[string]func(h *home){
		"the next one that may be English": func(h *home) {
			copiesOf(h, "movie:1 en", "movie:2 en", "movie:3 en", "movie:4 bg")
			gone(h, "movie:1")
			french(h, "movie:2")
			s := plays(h, "movie:3")
			opened(h, "movie:1", "movie:2", "movie:3")
			var labels []string
			for _, v := range s.Variants {
				labels = append(labels, v.Label)
			}
			if want := []string{"English", "English", "French, labelled English", "Bulgarian"}; !slices.Equal(labels, want) {
				h.t.Errorf("the copies are %q", labels)
			}
			if h.p.failed("movie:2") {
				h.t.Error("the French one is held to be broken")
			}
		},
		"none is left: what it is, and a way to play it": func(h *home) {
			copiesOf(h, "movie:1 en", "movie:2 en", "movie:3 bg")
			french(h, "movie:1", "movie:2")
			c := h.sheet(sam, heat)
			expect(h.t, c, "Heat is labelled English, but its sound is French.", "One more copy, in Bulgarian.", "copy-1|Play it in French", "copy-2|Play it in Bulgarian")
			opened(h, "movie:1", "movie:2")
			plays(h, "movie:1", choose("copy-1"), func(r *api.PlayRequest) { r.Target = *c.Options[0].Target })
		},
		"in two languages": func(h *home) {
			copiesOf(h, "movie:1 en", "movie:2 en")
			french(h, "movie:1")
			h.films.speak["movie:2"] = []string{"de", "it"}
			expect(h.t, h.sheet(sam, heat), "Heat is labelled English, but its sound is French or German.", "", "copy-1|Play it in French", "copy-2|Play it in German")
		},
		"beside one that fails": func(h *home) {
			copiesOf(h, "movie:1 en", "movie:2 en")
			gone(h, "movie:2")
			french(h, "movie:1")
			expect(h.t, h.sheet(sam, heat), "Heat isn't coming through in English right now.", "One more copy, in French.", "again|Try again", "copy-1|Play it in French")
		},
		"after one that said nothing": func(h *home) {
			copiesOf(h, "movie:1 en", "movie:2 en")
			h.films.bad["movie:1"] = model.ErrUnavailable // the provider is there: it has just sent the other one
			french(h, "movie:2")
			expect(h.t, h.sheet(sam, heat), "Heat isn't coming through in English right now.", "One more copy, in French.", "again|Try again", "copy-1|Play it in French")
		},
		"a label that says nothing": func(h *home) {
			copiesOf(h, "movie:1", "movie:2 bg")
			french(h, "movie:1")
			expect(h.t, h.sheet(sam, heat), "Heat is in French.", "One more copy, in Bulgarian.", "copy-1|Play it in French", "copy-2|Play it in Bulgarian")
		},
		"the only copy plays": func(h *home) {
			copiesOf(h, "movie:1 en")
			french(h, "movie:1")
			plays(h, "movie:1")
		},
		"so does one that was known to be French": func(h *home) {
			copiesOf(h, "movie:1 en", "movie:2 bg")
			french(h, "movie:1")
			h.cat.facts["movie:1"] = seen(1080, "fr")
			plays(h, "movie:1")
			opened(h, "movie:1")
		},
		"one they asked for": func(h *home) {
			copiesOf(h, "movie:1 en", "movie:2 en")
			french(h, "movie:2")
			plays(h, "movie:2", func(r *api.PlayRequest) { r.Target.Source = "movie:2" })
			opened(h, "movie:2")
		},
		"one they picked for this film": func(h *home) {
			copiesOf(h, "movie:1 en", "movie:2 en")
			french(h, "movie:2")
			h.store.picked = "movie:2"
			plays(h, "movie:2")
			opened(h, "movie:2")
		},
		"the sound they chose for this film": func(h *home) {
			copiesOf(h, "movie:1 en", "movie:2 en")
			french(h, "movie:1")
			h.store.tracks[sam.Profile+heat] = api.TracksChoice{Audio: "fr"}
			plays(h, "movie:1")
		},
		"English is its second track": func(h *home) {
			copiesOf(h, "movie:1 en", "movie:2 en")
			h.films.speak["movie:1"] = []string{"fr", "en"}
			plays(h, "movie:1")
			opened(h, "movie:1")
		},
		"a track that doesn't say what it is in may be it": func(h *home) {
			copiesOf(h, "movie:1 en", "movie:2 en")
			h.films.speak["movie:1"] = []string{"fr", ""}
			plays(h, "movie:1")
			opened(h, "movie:1")
		},
	} {
		t.Run(name, func(t *testing.T) { inHome(t, run) })
	}
}
