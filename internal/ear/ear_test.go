package ear

import (
	"strconv"
	"strings"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// Windows are written "ko .95 en .03; words|words": what was heard, and of each picture what was
// read. A window is looked at in full unless its pictures are written "-".
func windows(t *testing.T, list ...string) []Window {
	t.Helper()
	var out []Window
	for _, s := range list {
		heard, seen, _ := strings.Cut(s, ";")
		w := Window{Langs: map[string]float64{}}
		words := strings.Fields(heard)
		for i := 0; i+1 < len(words); i += 2 {
			p, err := strconv.ParseFloat(words[i+1], 64)
			if err != nil {
				t.Fatal(err)
			}
			w.Langs[words[i]] = p
		}
		if seen = strings.TrimSpace(seen); seen != "-" {
			for _, p := range strings.Split(seen, "|") {
				var read []Word
				for _, x := range strings.Fields(p) {
					read = append(read, Word{Text: x, Sure: 90})
				}
				w.Words = append(w.Words, read)
			}
			for len(w.Words) < 15 {
				w.Words = append(w.Words, nil)
			}
		}
		out = append(out, w)
	}
	return out
}

func words(e model.Ear) string {
	out := e.Heard
	if e.Sure {
		out += " sure"
	}
	if e.Shown != "" {
		out += " shown " + e.Shown
	}
	if e.Text {
		out += " text"
	}
	return strings.TrimSpace(out)
}

func TestJudge(t *testing.T) {
	en := []string{"en"}
	subs := "What are you doing here?|I don't know."
	for name, c := range map[string]struct {
		made   string
		theirs []string
		ws     []string
		want   string
		done   bool
	}{
		"two windows agree":                        {"ko", en, []string{"ko .97", "ko .91"}, "ko", false},
		"all four agree":                           {"ko", en, []string{"ko .97", "ko .91", "ko .9", "ko .9"}, "ko sure", true},
		"three of four":                            {"ko", en, []string{"ko .97", "ko .91", "nn .9", "ko .9"}, "ko sure", true},
		"two of four":                              {"ko", en, []string{"ko .97", "ko .91", "nn .9", "la .9"}, "ko", true},
		"three heard, two looked at":               {"ko", en, []string{"ko .9; -", "ko .9", "ko .9", "nn .9"}, "ko", true},
		"a show in two languages, theirs later":    {"es", en, []string{"es .97", "es .84", "en .95", "es .9"}, "", true},
		"and not clearly theirs":                   {"es", en, []string{"es .97", "es .84", "en .6", "es .9"}, "", true},
		"their dub of a foreign film, twice":       {"ko", en, []string{"en .95", "en .9"}, "en sure", true},
		"one says it, the other hears music":       {"ko", en, []string{"ko .97", "nn .4 la .3 en .1"}, "ko", false},
		"four windows, one says it":                {"ko", en, []string{"ko .97", "nn .9", "jw .9", "haw .9"}, "ko", true},
		"music never decides":                      {"ko", en, []string{"nn .99", "la .95"}, "", false},
		"nor after four":                           {"ko", en, []string{"nn .99", "la .95", "jw .9", "haw .9"}, "", true},
		"below the line":                           {"ko", en, []string{"ko .79", "ko .75"}, "", false},
		"their language once in a foreign film":    {"ko", en, []string{"nn .6 la .2", "en .93"}, "en", false},
		"once, in a film made in theirs":           {"en", en, []string{"nn .6", "en .93"}, "en", true},
		"their language twice":                     {"ko", en, []string{"en .9", "en .9"}, "en sure", true},
		"their language once, the other disagrees": {"ko", en, []string{"en .9", "ko .6 en .2"}, "", false},
		"a little of the other side":               {"ko", en, []string{"en .9", "ko .45 en .2"}, "en", false},
		"the sides are split over two windows":     {"ko", en, []string{"ko .9", "en .9", "ko .9", "en .9"}, "", true},
		"many small ones make the other side":      {"ko", en, []string{"en .9", "ko .2 ja .2 zh .2"}, "", false},
		"two foreign languages are one side":       {"ko", en, []string{"ko .9", "ja .9"}, "ko", false},
		"the made one wins among foreign ones":     {"ja", en, []string{"ko .9", "ja .9", "ko .9"}, "ja", false},
		"Spanish with its neighbors":               {"es", en, []string{"es .5 gl .2 ca .15", "gl .9"}, "es", false},
		"Catalan when it was made in it":           {"ca", en, []string{"es .5 ca .35", "ca .9"}, "ca", false},
		"Galician heard in a French film":          {"fr", en, []string{"gl .85", "gl .9"}, "es", false},
		"Serbo-Croatian":                           {"hr", en, []string{"sr .5 bs .4", "hr .5 sr .4"}, "hr", false},
		"Danish with Norwegian":                    {"da", en, []string{"no .5 da .4", "da .9"}, "da", false},
		"Nynorsk says nothing":                     {"no", en, []string{"nn .9", "nn .9"}, "", false},
		"Cantonese is Chinese":                     {"zh", en, []string{"yue .9", "zh .9"}, "zh", false},
		"theirs includes the family":               {"ko", []string{"sh"}, []string{"sr .9", "nn .9"}, "sr", false},
		"Spanish in a Catalan film":                {"ca", en, []string{"es .99", "es .99"}, "es", false},
		"Spanish in a Galician film":               {"gl", en, []string{"es .99", "es .99"}, "es", false},
		"a Catalan household hears its own":        {"ko", []string{"ca", "en"}, []string{"ca .97", "ca .9"}, "ca sure", true},
		"a Galician household hears its own":       {"ko", []string{"gl", "en"}, []string{"gl .97", "gl .9"}, "gl sure", true},
		"a Danish dub heard as Norwegian":          {"ko", []string{"da", "en"}, []string{"no .9 da .08", "no .9 da .08"}, "da sure", true},
		"Urdu heard as Hindi":                      {"ko", []string{"ur", "en"}, []string{"hi .95 ur .03", "hi .9"}, "ur sure", true},
		"Slovak heard as Czech":                    {"ko", []string{"sk", "en"}, []string{"cs .85 sk .12", "cs .9"}, "sk sure", true},
		"a made language with no real share":       {"da", en, []string{"no .9 da .08", "no .9"}, "no", false},
		"not looked at":                            {"ko", en, []string{"ko .9; -", "ko .9"}, "ko", false},
		"English subtitles":                        {"ko", en, []string{"ko .9; " + subs, "nn .9"}, "ko shown en", true},
		"English subtitles and no language":        {"ko", en, []string{"nn .9; " + subs, "la .9"}, "shown en", true},
		"words in one picture only":                {"ko", en, []string{"ko .9; What are you doing here", "ko .9"}, "ko text", false},
		"one line at one of two places":            {"ko", en, []string{"ko .97; Where are we going?", "ko .4"}, "ko text", false},
		"and the subtitles at the later ones":      {"ko", en, []string{"ko .97; Where are we going?", "ko .4", "ko .97; What did you do?|I don't know.", "ko .97; Are you sure about that?|We have to go."}, "ko sure shown en", true},
		"a banner":                                 {"ko", en, []string{"ko .97; YOU CAN GET IT NOW|YOU CAN GET IT NOW", "ko .97; YOU CAN GET IT NOW"}, "ko text", false},
		"a banner read in part":                    {"ko", en, []string{"ko .97; YOU CAN GET IT NOW|YOU CAN GET NOW", "ko .97; CAN GET IT"}, "ko text", false},
		"English subtitles for who reads none":     {"ko", []string{"de"}, []string{"nn .7; What are you doing?|I don't know.", "la .4"}, "shown en", false},
		"the dub is at the later places":           {"ko", []string{"de"}, []string{"nn .7; What are you doing?|I don't know.", "la .4", "de .97", "de .97"}, "de sure shown en", true},
		"four words, one of them in two pictures":  {"ko", en, []string{"ko .9; you you you|you", "ko .9"}, "ko", false},
		"other words":                              {"ko", en, []string{"ko .9; Wo bist du gewesen?", "ko .9"}, "ko text", false},
		"a title card":                             {"ko", en, []string{"ko .9; EPISODE TEARS", "ko .9"}, "ko text", false},
		"specks of noise":                          {"ko", en, []string{"ko .9; 8680 K ||= 4|rp", "ko .9; E' - BAS"}, "ko", false},
		"one window, something written":            {"ko", en, []string{"ko .9; tavern closed", "nn .5"}, "ko text", false},
		"a household without English":              {"ko", []string{"de"}, []string{"ko .9", "nn .5"}, "ko", true},
	} {
		ws := windows(t, c.ws...)
		e := Judge(ws, c.made, c.theirs)
		if got := words(e); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
		if done := Enough(ws, c.made, c.theirs); done != c.done {
			t.Errorf("%s: enough %v after %d", name, done, len(ws))
		}
	}
}

func TestPlaces(t *testing.T) {
	if First != 2 || len(Places) != 4 {
		t.Fatalf("%d of %v", First, Places)
	}
	if Enough(windows(t, "en .9"), "ko", []string{"en"}) {
		t.Error("one place is not enough")
	}
}

// What the reader is not sure of does not count, and pictures of HDR do not count for looking.
func TestUnsureWordsAndDimPictures(t *testing.T) {
	ws := windows(t, "ko .9; What are you doing here|I don't know", "ko .9")
	for i := range ws[0].Words {
		for k := range ws[0].Words[i] {
			ws[0].Words[i][k].Sure = Confidence
		}
	}
	if got := words(Judge(ws, "ko", []string{"en"})); got != "ko" {
		t.Errorf("unsure words: %q", got)
	}
	ws = windows(t, "ko .9", "ko .9", "ko .9", "nn .9")
	ws[1].Dim = true
	if got := words(Judge(ws, "ko", []string{"en"})); got != "ko" {
		t.Errorf("dim pictures: %q", got)
	}
}

// German words that look like English ones are not English subtitles.
func TestOtherLanguagesAreNotReadAsEnglish(t *testing.T) {
	for _, lines := range []string{
		"Was ist in der Stadt so los?|Man hat mir an alles gedacht",
		"Ik weet niet wat we doen|Het is van mij, dat is zo",
		"Jeg vil gerne have det her|Hvad er det for en mand, at du tror det?",
		"No me digas que no|Come se fosse una cosa",
	} {
		if e := Judge(windows(t, "de .9; "+lines, "de .9; "+lines), "de", []string{"en"}); e.Shown != "" || !e.Text {
			t.Errorf("%q: %q", lines, words(e))
		}
	}
}
