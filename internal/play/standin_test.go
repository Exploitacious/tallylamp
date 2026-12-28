package play

import (
	"slices"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// savedWithoutSubtitles is a film whose saved version has none, beside one at the provider whose file is known
// to have them and has to be converted for this screen, in a house that always wants them.
func savedWithoutSubtitles(h *home) {
	film := h.cat.titles[heat]
	film.Copies = []model.Copy{
		{Source: "movie:9", Lang: "en", Ext: "mp4"},
		{Source: "movie:8", Lang: "en", Ext: "mkv", Tags: []string{"4K"}, Rank: 1},
	}
	h.cat.titles[heat] = film
	h.cat.facts = map[model.SourceID]*model.Facts{"movie:9": {
		From: model.FromFile, Video: "h264", Width: 1920, Height: 1080, Range: model.RangeSDR,
		Audio: []model.Sound{{Codec: "aac", Channels: 2, Lang: "en"}},
	}, "movie:8": {
		From: model.FromFile, Video: "hevc", Width: 3840, Height: 2160, Range: model.RangeSDR,
		Audio: []model.Sound{{Codec: "aac", Channels: 2, Lang: "en"}}, Text: []model.Words{{Lang: "en"}},
	}}
	h.store.prefs.Subtitles, h.store.prefs.SubtitlesWhen = "en", "always"
	h.films.bad = map[model.SourceID]error{}
	h.here("movie:9")
}

func TestASavedVersionStandsInWhileTheConnectionIsTaken(t *testing.T) {
	t.Run("while it is free the subtitles are fetched", func(t *testing.T) {
		inHome(t, func(h *home) {
			savedWithoutSubtitles(h)
			if s := h.play(sam, heat); s.Source != "movie:8" {
				t.Errorf("plays %s", s.Source)
			}
		})
	})
	t.Run("somebody watches: what is here plays, and nobody is asked", func(t *testing.T) {
		inHome(t, func(h *home) {
			savedWithoutSubtitles(h)
			h.play(mila, espn)
			if s := h.play(sam, heat); s.Source != "movie:9" {
				t.Errorf("plays %s", s.Source)
			}
			if st := h.line.Status(); st.Use.Source != "live:espn0" || stopped(t, h, "ipad") != nil {
				t.Errorf("Mila lost the connection to %+v", st.Use)
			}
		})
	})
	t.Run("a screen that comes first takes nothing for it either", func(t *testing.T) {
		withTVs(t, func(h *home) {
			savedWithoutSubtitles(h)
			h.play(mila, espn)
			if s := h.play(tv, heat); s.Source != "movie:9" {
				t.Errorf("plays %s", s.Source)
			}
			if st := h.line.Status(); st.Use.Source != "live:espn0" || stopped(t, h, "ipad") != nil {
				t.Errorf("Mila lost the connection to %+v", st.Use)
			}
		})
	})
	t.Run("one they picked is asked for", func(t *testing.T) {
		inHome(t, func(h *home) {
			savedWithoutSubtitles(h)
			h.store.picked = "movie:8"
			h.play(mila, espn)
			h.sheet(sam, heat)
		})
	})
	t.Run("what is here does not play: still the sheet for the connection", func(t *testing.T) {
		inHome(t, func(h *home) {
			savedWithoutSubtitles(h)
			gone(h, "movie:9")
			h.play(mila, espn)
			c := h.sheet(sam, heat)
			if !slices.ContainsFunc(c.Options, func(o api.ConflictOption) bool { return o.ID == "start-now" }) {
				t.Errorf("sheet %+v", c)
			}
			if seen := h.openedFilms(); !slices.Equal(seen, []model.SourceID{"movie:8", "movie:9"}) {
				t.Errorf("tried %v", seen)
			}
		})
	})
}
