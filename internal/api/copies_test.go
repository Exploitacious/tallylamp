package api

import (
	"strings"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// The lines of the Copies sheet about the first copy, as they are read there: the reason must
// not say of a copy in another language, or without one, that the person understands it.
func TestWhatTheCopiesSheetSaysAboutTheFirst(t *testing.T) {
	speaks := func(from string, langs ...string) *model.Facts {
		f := &model.Facts{From: from, Video: "h264", Width: 1920, Height: 1080, Range: model.RangeSDR}
		for _, l := range langs {
			f.Audio = append(f.Audio, model.Sound{Codec: "aac", Channels: 2, Lang: l})
		}
		return f
	}
	for _, c := range []struct {
		name   string
		copies []copies.Copy
		want   string
	}{
		{"labelled English and heard in French, beside a Bulgarian one", []copies.Copy{{Lang: "en", Facts: speaks(model.FromProvider, "fr")}, {Lang: "bg"}},
			"French, labelled English | Plays now. None is known to be in a language you understand, but this one is labelled with one."},
		{"no language, beside a French one", []copies.Copy{{}, {Lang: "fr"}},
			"Language not given | Plays now. Its language isn't given, and the other one is in a language you don't understand."},
		{"no language, beside two others", []copies.Copy{{}, {Lang: "fr"}, {Lang: "bg"}},
			"Language not given | Plays now. Its language isn't given, and the others are in languages you don't understand."},
		{"English, beside one without a language", []copies.Copy{{}, {Lang: "en"}},
			"English | Plays now. It is in a language you understand."},
		{"one of two tracks doesn't say: the label does", []copies.Copy{{Lang: "bg"}, {Lang: "en", Facts: speaks(model.FromFile, "fr", "")}},
			"English | Plays now. It is in a language you understand."},
		{"English comes before German for them", []copies.Copy{{Lang: "de"}, {Lang: "en"}},
			"English | Plays now. It is in the language you prefer."},
	} {
		w := copies.Wish{Languages: []string{"en", "de"}}
		if !strings.Contains(c.name, "German") {
			w.Languages = w.Languages[:1]
		}
		for i := range c.copies {
			c.copies[i].Source, c.copies[i].Ext, c.copies[i].Rank = model.SourceID(rune('a'+i)), "mkv", i
		}
		o := copies.Order(c.copies, w, AskOf(Caps{MaxHeight: 1080}, "", false, 0, false), "", 0)
		line := CopyOf(&o[0], w)
		if got := line.Label + " | Plays now. " + line.Why; got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.want)
		}
	}
}
