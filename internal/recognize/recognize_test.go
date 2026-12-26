package recognize

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/ear"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// program writes a shell script that stands in for one of the programs.
func program(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "program")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func tools(t *testing.T, hear, tesseract string) Tools {
	t.Helper()
	model := filepath.Join(t.TempDir(), "model")
	if err := os.WriteFile(model, []byte("m"), 0o600); err != nil {
		t.Fatal(err)
	}
	return Tools{Hear: program(t, hear), Model: model, Tesseract: program(t, tesseract), Limit: 2 * time.Second}
}

func seconds(n int) []byte { return make([]byte, 16000*2*n) }

func TestCheck(t *testing.T) {
	ok := tools(t, "exit 0", "exit 0")
	if err := ok.Check(t.Context()); err != nil {
		t.Error(err)
	}
	for name, c := range map[string]struct {
		tools Tools
		want  error
	}{
		"nothing is set":           {Tools{}, ErrMissing},
		"no tesseract":             {Tools{Hear: ok.Hear, Model: ok.Model}, ErrMissing},
		"a program that is not":    {Tools{Hear: ok.Hear, Model: ok.Model, Tesseract: "/nowhere/tesseract"}, ErrMissing},
		"no model":                 {Tools{Hear: ok.Hear, Model: "/nowhere/model", Tesseract: ok.Tesseract}, ErrMissing},
		"the processor says no":    {tools(t, "echo 'hear: this processor lacks AVX2' >&2; exit 6", "exit 0"), ErrCannot},
		"the processor stops it":   {tools(t, "kill -ILL $$", "exit 0"), ErrCannot},
		"the model cannot be read": {tools(t, "exit 4", "exit 0"), ErrFailed},
	} {
		if err := c.tools.Check(t.Context()); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
}

func TestLanguage(t *testing.T) {
	got, err := tools(t, `cat >/dev/null; echo "ko 0.9300"; echo "en 0.0100"; [ "$2" = 2 ]`, "exit 0").Language(t.Context(), seconds(30))
	if err != nil || len(got) != 2 || got["ko"] != 0.93 || got["en"] != 0.01 {
		t.Fatalf("%v %v", got, err)
	}
	// It gets 30 s at most, and is not asked about less than 5.
	sized := tools(t, `n=$(wc -c); [ "$n" -eq 960000 ] && echo "en 1.0000"`, "exit 0")
	if got, err := sized.Language(t.Context(), seconds(40)); err != nil || got["en"] != 1 {
		t.Errorf("40 s: %v %v", got, err)
	}
	if got, err := tools(t, "exit 1", "exit 0").Language(t.Context(), seconds(4)); err != nil || got != nil {
		t.Errorf("4 s: %v %v", got, err)
	}
	if got, err := tools(t, "cat >/dev/null", "exit 0").Language(t.Context(), seconds(30)); err != nil || len(got) != 0 {
		t.Errorf("silence: %v %v", got, err)
	}
	for name, body := range map[string]string{
		"crash":        "cat >/dev/null; kill -SEGV $$",
		"failure":      "cat >/dev/null; echo oh no >&2; exit 5",
		"garbage":      "cat >/dev/null; echo '<html>'",
		"nonsense":     "cat >/dev/null; echo 'en 7.0'",
		"hang":         "sleep 30",
		"flood":        "cat >/dev/null; yes 'en 0.1000'",
		"flood of err": "cat >/dev/null; yes >&2 & sleep 30",
	} {
		began := time.Now()
		if _, err := tools(t, body, "exit 0").Language(t.Context(), seconds(30)); !errors.Is(err, ErrFailed) {
			t.Errorf("%s: %v", name, err)
		}
		if d := time.Since(began); d > 10*time.Second {
			t.Errorf("%s took %v", name, d)
		}
	}
	if _, err := tools(t, "cat >/dev/null; exit 6", "exit 0").Language(t.Context(), seconds(30)); !errors.Is(err, ErrCannot) {
		t.Errorf("the processor: %v", err)
	}
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := tools(t, "sleep 30", "exit 0").Language(gone, seconds(30)); errors.Is(err, ErrFailed) || err == nil {
		t.Errorf("the server stops: %v", err)
	}
}

func picture(w, h, bright int) model.Picture {
	p := model.Picture{W: w, H: h, Pix: make([]byte, w*h)}
	for i := range p.Pix {
		p.Pix[i] = 90
		if i < bright {
			p.Pix[i] = 250
		}
	}
	return p
}

func TestPrepare(t *testing.T) {
	p := model.Picture{W: 3, H: 2, Pix: []byte{0, 200, 201, 255, 90, 250}}
	pgm, bright, err := prepare(p)
	if err != nil {
		t.Fatal(err)
	}
	head := "P5\n43 42\n255\n"
	body := pgm[len(head):]
	if !strings.HasPrefix(string(pgm), head) || len(body) != 43*42 || bright != 3 {
		t.Fatalf("%q, %d, %d bright", pgm[:len(head)], len(body), bright)
	}
	at := func(x, y int) byte { return body[(y+border)*43+x+border] }
	got := []byte{at(0, 0), at(1, 0), at(2, 0), at(0, 1), at(1, 1), at(2, 1)}
	if want := []byte{255, 255, 0, 0, 255, 0}; !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
	if body[0] != 255 || body[len(body)-1] != 255 {
		t.Error("no white around it")
	}
	if _, _, err := prepare(model.Picture{W: 2, H: 2, Pix: []byte{1}}); err == nil {
		t.Error("a short picture")
	}
}

const table = "level\tpage_num\tblock_num\tpar_num\tline_num\tword_num\tleft\ttop\twidth\theight\tconf\ttext"

func TestRead(t *testing.T) {
	// The stand-in writes one word whose confidence is the width of the picture it was given,
	// and fails unless tesseract is asked the way it must be.
	body := `[ "$*" = "stdin stdout -l eng --psm 6 tsv" ] && [ "$OMP_THREAD_LIMIT" = 1 ] || exit 9
w=$(head -2 | tail -1 | cut -d' ' -f1); cat >/dev/null
printf '` + table + `\n1\t1\t0\t0\t0\t0\t0\t0\t1\t1\t-1\t\n5\t1\t1\t1\t1\t1\t0\t0\t1\t1\t%s\twhat\n' "$w"`
	got, err := tools(t, "exit 0", body).Read(t.Context(), []model.Picture{picture(100, 50, 1000), picture(200, 50, 1000), picture(300, 50, 10)})
	if err != nil {
		t.Fatal(err)
	}
	want := [][]ear.Word{{{Text: "what", Sure: 140}}, {{Text: "what", Sure: 240}}, nil}
	for i := range want {
		if !slices.Equal(got[i], want[i]) {
			t.Errorf("picture %d: %v, want %v", i, got[i], want[i])
		}
	}
	for name, body := range map[string]string{
		"crash":   "cat >/dev/null; exit 1",
		"garbage": "cat >/dev/null; echo hello",
		"nothing": "cat >/dev/null",
		"flood":   "cat >/dev/null; yes",
		"numbers": "cat >/dev/null; printf '" + table + `\n5\t1\t1\t1\t1\t1\t0\t0\t1\t1\tmaybe\twhat\n'`,
	} {
		if _, err := tools(t, "exit 0", body).Read(t.Context(), []model.Picture{picture(100, 50, 1000), picture(100, 50, 1000)}); !errors.Is(err, ErrFailed) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
