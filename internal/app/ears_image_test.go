package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/catalog"
	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/recognize"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// The ear end to end, with the real recognizers: the provider serves a film with speech in it,
// and the house reads its header, listens through its own line and says what it heard. It needs
// films made by scripts/ear-e2e.sh, which runs it in the built image.
func TestTheEarWithTheRealRecognizers(t *testing.T) {
	films := os.Getenv("TALLYLAMP_EAR_E2E")
	if films == "" {
		t.Skip("run scripts/ear-e2e.sh")
	}
	tools := recognize.Tools{Hear: os.Getenv("TALLYLAMP_HEAR"), Model: os.Getenv("TALLYLAMP_HEAR_MODEL"), Tesseract: os.Getenv("TALLYLAMP_TESSERACT")}
	if err := tools.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	media := t.TempDir()
	h := newHouse(t, func(s *setting) { s.panel.Dir = media })
	rows := h.cat.films(t, 3, "mkv")
	for i, c := range []struct{ file, say string }{
		{"german-subtitled.mkv", "German, by the sound of it, with English subtitles in the picture"},
		{"french.mkv", "French, by the sound of it. No English sound, and no subtitles seen in the picture"},
		{"english.mkv", "Korean, dubbed in English, by the sound of it"},
	} {
		// Every film the provider has is this one for now.
		served, err := filepath.Glob(filepath.Join(media, "film", "*.mkv"))
		if err != nil || len(served) == 0 {
			t.Fatalf("no films of the provider in %s: %v", media, err)
		}
		for _, to := range served {
			if err := errors.Join(os.Remove(to), os.Symlink(filepath.Join(films, c.file), to)); err != nil {
				t.Fatal(err)
			}
		}
		d := catalog.Doubt{Row: rows[i].Copies[0].Source, Ext: "mkv", Made: "ko"}
		h.until(20*time.Second, "the line is free", h.p.Calm)
		if err := h.app.glance(t.Context(), d); err != nil {
			t.Fatalf("%s: a glance: %v", c.file, err)
		}
		if f := h.app.Catalog.Facts(d.Row); !copies.Nameless(f) {
			t.Fatalf("%s: the header names a language: %+v", c.file, f)
		}
		h.until(20*time.Second, "the line is free", h.p.Calm)
		began := time.Now()
		err = h.app.newListener(tools).listen(t.Context(), d, func(ctx context.Context) (context.Context, context.CancelFunc, bool) {
			ctx, cancel := context.WithTimeout(ctx, listenLine)
			return ctx, cancel, true
		})
		if err != nil {
			t.Fatalf("%s: listening: %v", c.file, err)
		}
		f := h.app.Catalog.Facts(d.Row)
		title := &model.Title{Kind: model.Film, Orig: "ko", Copies: []model.Copy{{Source: d.Row, Lang: "en"}}}
		s := copies.Follow(title, func(*model.Copy) *model.Facts { return f }, []string{"en"})
		t.Logf("%s in %v: %+v: %q", c.file, time.Since(began).Round(100*time.Millisecond), *f.Ear, s.Say([]string{"en"}, text.LangName))
		if got := s.Say([]string{"en"}, text.LangName); got != c.say {
			t.Errorf("%s: %q, want %q", c.file, got, c.say)
		}
		if st := h.p.FilmStatus(d.Row); st.Have != 0 {
			t.Errorf("%s stayed: %+v", c.file, st)
		}
	}
}
