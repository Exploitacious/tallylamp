package api

import (
	"reflect"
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
		{"labeled English and heard in French, beside a Bulgarian one", []copies.Copy{{Lang: "en", Facts: speaks(model.FromProvider, "fr")}, {Lang: "bg"}},
			"French, labeled English | Plays now. None is confirmed in your languages, but this version is labeled with one."},
		{"no language, beside a French one", []copies.Copy{{}, {Lang: "fr"}},
			"Unknown language | Plays now. Language unknown. The other version doesn't match your preferred languages."},
		{"no language, beside two others", []copies.Copy{{}, {Lang: "fr"}, {Lang: "bg"}},
			"Unknown language | Plays now. Language unknown. The other versions don't match your preferred languages."},
		{"English, beside one without a language", []copies.Copy{{}, {Lang: "en"}},
			"English | Plays now. Matches a preferred language."},
		{"one of two tracks doesn't say: the label does", []copies.Copy{{Lang: "bg"}, {Lang: "en", Facts: speaks(model.FromFile, "fr", "")}},
			"English | Plays now. Matches a preferred language."},
		{"English comes before German for them", []copies.Copy{{Lang: "de"}, {Lang: "en"}},
			"English | Plays now. Matches your first preferred language."},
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

// A player that opens files adds its own words to the address, and the page then says of subtitles
// stored as pictures what that screen shows. A browser's words mean what they always meant.
func TestTheWordsOfAPlayerThatOpensFiles(t *testing.T) {
	got := ReadCaps("hevc.ac3.ch8.mkv.dts.truehd.pictures.mpeg2.vc1.vp9.mpeg4.divx")
	want := Caps{HEVC: true, AC3: true, Channels: 8, MKV: true, DTS: true, TrueHD: true, Pictures: true, Codecs: []string{"mpeg2", "vc1", "vp9", "mpeg4", "divx"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%+v", got)
	}
	browser := ReadCaps("mse.hevc.hevc10.hdr.ch6.h2160.t2160")
	if want := (Caps{MSE: true, HEVC: true, HEVC10: true, HDR: true, Channels: 6, MaxHeight: 2160, Tallest: 2160}); !reflect.DeepEqual(browser, want) {
		t.Errorf("%+v", browser)
	}

	facts := &model.Facts{From: model.FromFile, Video: "h264", Width: 1920, Height: 1080, Depth: 8, Range: model.RangeSDR,
		Audio: []model.Sound{{Codec: "dts", Channels: 6, Lang: "en"}}, Text: []model.Words{{Lang: "en", Pictures: true}}}
	w := copies.Wish{Languages: []string{"en"}}
	for screen, want := range map[string][3]string{
		"mkv.dts.pictures.ch8": {"1080p, 5.1, English subtitles", "English", "Plays without conversion"},
		"mkv.dts.ch8":          {"1080p, 5.1, English image subtitles", "English, image subtitles this device can't show", "Plays without conversion"},
		"mse.ch8":              {"1080p, 5.1, English image subtitles", "English, image subtitles this device can't show", "Original video, audio converted to 5.1 surround"},
	} {
		o := copies.Order([]copies.Copy{{Source: "a", Lang: "en", Ext: "mkv", Facts: facts}}, w, AskOf(ReadCaps(screen), "auto", false, 0, false), "", 0)
		line := CopyOf(&o[0], w)
		if got := [3]string{line.Line, line.Words, line.Here}; got != want {
			t.Errorf("%s: %q, want %q", screen, got, want)
		}
	}
}

// A copy made in a movie theater says so twice: in its name, in the words the reason for the order uses, and as a field a
// screen can go by.
func TestACopyRecordedInATheater(t *testing.T) {
	line := CopyOf(&copies.Choice{Copy: copies.Copy{Source: "a", Lang: "en", Tags: []string{copies.TagCAM}}, Lang: "en"}, copies.Wish{Languages: []string{"en"}})
	if !line.Theater || line.Label != "English, recorded in a movie theater" {
		t.Errorf("%v %q", line.Theater, line.Label)
	}
	if other := CopyOf(&copies.Choice{Copy: copies.Copy{Source: "b", Lang: "en"}}, copies.Wish{}); other.Theater {
		t.Error("nothing says this one was recorded in a theater")
	}
}
