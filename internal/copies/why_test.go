package copies

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// claims are what the reasons say, and when that is true of the first copy of a list; next is the one
// after it.
var claims = map[string]func(first, next *Choice, all []Choice, w Wish, s Screen) bool{
	"It is the only copy.":                func(_, _ *Choice, all []Choice, _ Wish, _ Screen) bool { return len(all) == 1 },
	"You picked this one.":                func(first, _ *Choice, _ []Choice, _ Wish, _ Screen) bool { return first.Source == "picked" },
	"It is in a language you understand.": func(first, _ *Choice, _ []Choice, w Wish, _ Screen) bool { return speaks(first, w) },
	"It is in the language you prefer.": func(first, next *Choice, _ []Choice, w Wish, _ Screen) bool {
		return speaks(first, w) && speaks(next, w) && first.Lang != next.Lang
	},
	"Its language isn't given, and the other one is in a language you don't understand.": func(first, next *Choice, all []Choice, w Wish, _ Screen) bool {
		return first.Lang == "" && len(all) == 2 && next.Lang != "" && !speaks(next, w)
	},
	"Its language isn't given, and the others are in languages you don't understand.": func(first, _ *Choice, all []Choice, w Wish, _ Screen) bool {
		return first.Lang == "" && len(all) > 2 && !slices.ContainsFunc(all[1:], func(c Choice) bool { return c.Lang == "" || speaks(&c, w) })
	},
	"None is known to be in a language you understand, but this one is labelled with one.": func(first, _ *Choice, all []Choice, w Wish, _ Screen) bool {
		return understood(first.Copy.Lang, w.Languages) && !slices.ContainsFunc(all, func(c Choice) bool { return speaks(&c, w) })
	},
	"Another copy gave no picture a moment ago.": func(first, next *Choice, _ []Choice, _ Wish, _ Screen) bool { return !first.Failed && next.Failed },
	"Another copy was filmed in a cinema.": func(first, next *Choice, _ []Choice, _ Wish, _ Screen) bool {
		return slices.Contains(next.Tags, TagCAM) && !slices.Contains(first.Tags, TagCAM)
	},
	"This screen can't play it.": func(first, _ *Choice, _ []Choice, _ Wish, _ Screen) bool { return first.Way.Mode == "" },
	"It is converted for this screen, and still sharper than the next copy.": func(first, next *Choice, _ []Choice, _ Wish, s Screen) bool {
		return first.Way.Convert && !next.Way.Convert && shown(first.Copy, first.Way, s) > shown(next.Copy, next.Way, s)
	},
	"It can be converted for this screen.": func(first, _ *Choice, _ []Choice, _ Wish, _ Screen) bool { return first.Way.Convert },
	"It should play on this screen as it is.": func(first, _ *Choice, _ []Choice, _ Wish, _ Screen) bool {
		return first.Way.Mode != "" && !first.Way.Convert
	},
	"Its picture needs no converting for this screen.": func(first, _ *Choice, _ []Choice, _ Wish, _ Screen) bool {
		return first.Way.Mode != "" && !first.Way.Convert
	},
	"It plays on this screen as it is.": func(first, _ *Choice, _ []Choice, _ Wish, _ Screen) bool {
		return Here(first.Facts, first.Way) == "Plays as it is here"
	},
	"It has HDR, and this screen shows it.": func(first, _ *Choice, _ []Choice, _ Wish, s Screen) bool {
		return first.Facts.HDR() && s.HDR && !first.Way.Convert
	},
	"Another copy has HDR, which would be lost here.":       func(_, next *Choice, _ []Choice, _ Wish, _ Screen) bool { return next.Facts.HDR() && next.Way.Convert },
	"Another copy has HDR, which this screen doesn't show.": func(_, next *Choice, _ []Choice, _ Wish, s Screen) bool { return next.Facts.HDR() && !s.HDR },
	"It is made for screens without HDR, like this one.": func(first, _ *Choice, _ []Choice, _ Wish, s Screen) bool {
		return first.Facts.Range == model.RangeSDR && !s.HDR
	},
	"It has surround sound.": func(first, _ *Choice, _ []Choice, _ Wish, _ Screen) bool { return first.Facts.Channels() >= 6 },
	"It has the subtitles you want.": func(first, _ *Choice, _ []Choice, w Wish, _ Screen) bool {
		return slices.ContainsFunc(first.Facts.Text, func(t model.Words) bool { return t.Lang == w.Text && !t.Pictures })
	},
	"It has the subtitles you want, but only as pictures.": func(first, _ *Choice, _ []Choice, w Wish, _ Screen) bool {
		return slices.ContainsFunc(first.Facts.Text, func(t model.Words) bool { return t.Lang == w.Text && t.Pictures })
	},
	"Its label promises several subtitles.": func(first, _ *Choice, _ []Choice, _ Wish, _ Screen) bool { return slices.Contains(first.Tags, TagSubs) },
	"It may have the subtitles you want.":   func(first, _ *Choice, _ []Choice, _ Wish, _ Screen) bool { return !first.Facts.Whole() },
	"It is in the house already.":           func(first, _ *Choice, _ []Choice, _ Wish, _ Screen) bool { return first.InHouse },
	"The provider sends it fast enough.": func(first, next *Choice, _ []Choice, _ Wish, _ Screen) bool {
		return first.Facts.Kbps > 0 && !first.Slow && next.Slow
	},
	"Another copy needs more than the provider sends.": func(_, next *Choice, _ []Choice, _ Wish, _ Screen) bool { return next.Slow },
	"Its sound plays here as it is.": func(first, _ *Choice, _ []Choice, _ Wish, _ Screen) bool {
		return !first.Way.Convert && first.Way.Path != "sound converted"
	},
	"The sound of another copy has to be converted.": func(_, next *Choice, _ []Choice, _ Wish, _ Screen) bool { return next.Way.Path == "sound converted" },
	"No other copy is better, as far as is known.":   func(_, _ *Choice, _ []Choice, _ Wish, _ Screen) bool { return true }, // it is an order
	"It has a better picture on this screen than the next copy.": func(first, next *Choice, _ []Choice, _ Wish, s Screen) bool {
		return Picture(first.Facts) > Unknown && Picture(next.Facts) > Unknown && shown(first.Copy, first.Way, s) > shown(next.Copy, next.Way, s)
	},
	"It probably has a better picture than the next copy.": func(first, next *Choice, _ []Choice, _ Wish, s Screen) bool {
		return shown(first.Copy, first.Way, s) > shown(next.Copy, next.Way, s)
	},
	"It is Full HD here, which you prefer.": func(first, _ *Choice, _ []Choice, w Wish, s Screen) bool {
		return w.Picture == "1080" && shown(first.Copy, first.Way, s) == FullHD
	},
	"It is probably Full HD, which you prefer.": func(first, _ *Choice, _ []Choice, w Wish, _ Screen) bool {
		return w.Picture == "1080" && Picture(first.Facts) == Unknown
	},
	"You prefer Full HD, and this comes next.": func(_, next *Choice, _ []Choice, w Wish, s Screen) bool {
		return w.Picture == "1080" && shown(next.Copy, next.Way, s) != FullHD
	},
	"It has a small picture, which saves data as you prefer.": func(first, _ *Choice, _ []Choice, w Wish, _ Screen) bool {
		return w.Picture == "save" && Picture(first.Facts) > Unknown
	},
	"Its picture is smaller than the next copy's, which saves data as you prefer.": func(first, next *Choice, _ []Choice, w Wish, s Screen) bool {
		return w.Picture == "save" && shown(first.Copy, first.Way, s) < shown(next.Copy, next.Way, s)
	},
	"Its picture is probably smaller, which saves data as you prefer.": func(_, _ *Choice, _ []Choice, w Wish, _ Screen) bool { return w.Picture == "save" },
}

// speaks goes by the tracks that say what they are in, and by the label only where they don't.
func speaks(c *Choice, w Wish) bool {
	var said []string
	if c.Facts != nil {
		for _, a := range c.Facts.Audio {
			said = append(said, a.Lang)
		}
	}
	if len(said) == 0 || slices.Contains(said, "") {
		said = append(said, c.Copy.Lang)
	}
	return slices.ContainsFunc(said, func(l string) bool { return l != "" && slices.Contains(w.Languages, l) })
}

// Whatever the copies hold and whoever asks, the reason that is printed is true of the first copy.
func TestTheReasonIsTrue(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 7))
	one := func(of ...string) string { return of[r.IntN(len(of))] }
	facts := func() *model.Facts {
		if r.IntN(3) == 0 {
			return nil
		}
		size := [][2]int{{640, 360}, {1280, 720}, {1920, 800}, {2560, 1440}, {3840, 1600}, {0, 0}}[r.IntN(6)]
		f := &model.Facts{From: one(model.FromProvider, model.FromFile), Video: one("h264", "hevc", "av1"), Width: size[0], Height: size[1], Depth: 8, Kbps: []int{0, 3000, 40_000}[r.IntN(3)]}
		if size[0] == 0 {
			f.Video = ""
			return f
		}
		if f.Range = model.RangeSDR; f.Video == "hevc" && r.IntN(2) == 0 {
			f.Range, f.Depth, f.DV = model.RangeHDR10, 10, []int{0, 5}[r.IntN(5)/4]
		}
		for range r.IntN(3) {
			f.Audio = append(f.Audio, model.Sound{Codec: one("aac", "ac3", "dts"), Channels: []int{2, 6}[r.IntN(2)], Lang: one("", "en", "fr", "de")})
		}
		for range r.IntN(3) {
			f.Text = append(f.Text, model.Words{Lang: one("en", "fr"), Pictures: r.IntN(2) == 0})
		}
		return f
	}
	said := map[string]int{}
	for range 60_000 {
		w := Wish{Languages: [][]string{{"en"}, {"en", "de"}, nil}[min(r.IntN(9)/4, 2)], Picture: one("best", "best", "1080", "save"), Stereo: r.IntN(4) == 0, Text: one("", "en"), Always: r.IntN(2) == 0}
		s := []Screen{laptop, bigTV, plain}[r.IntN(3)]
		cs := make([]Copy, 1+r.IntN(4))
		for i := range cs {
			cs[i] = Copy{Source: model.SourceID(rune('a' + i)), Lang: one("", "en", "en", "fr", "bg", "de"), Ext: one("mkv", "mp4", "avi"), Rank: i, Facts: facts(), InHouse: r.IntN(5) == 0, Failed: r.IntN(5) == 0}
			for _, tag := range []string{TagUHD, TagSubs, TagCAM} {
				if r.IntN(4) == 0 {
					cs[i].Tags = append(cs[i].Tags, tag)
				}
			}
		}
		if r.IntN(3) > 0 { // more alike, or the first differences decide nearly all of them
			for i := range cs {
				cs[i].Lang, cs[i].Failed, cs[i].Ext, cs[i].Tags = cs[0].Lang, false, cs[0].Ext, cs[0].Tags
				if f := cs[i].Facts; f != nil && cs[0].Facts != nil && r.IntN(2) == 0 {
					f.Video, f.Width, f.Height, f.Range, f.Depth, f.DV = cs[0].Facts.Video, cs[0].Facts.Width, cs[0].Facts.Height, cs[0].Facts.Range, cs[0].Facts.Depth, cs[0].Facts.DV
				}
			}
		}
		chosen := model.SourceID("")
		if r.IntN(20) == 0 {
			cs[0].Source, chosen = "picked", "picked"
		}
		all := Order(cs, w, Ask{Caps: s, Safe: r.IntN(9) == 0}, chosen, []int64{0, 3_000_000}[r.IntN(2)])
		first, next := &all[0], &all[len(all)-1]
		if len(all) > 1 {
			next = &all[1]
		}
		holds, known := claims[first.Why]
		if !known {
			t.Fatalf("nobody has said when %q is true", first.Why)
		}
		if said[first.Why]++; !holds(first, next, all, w, s) {
			t.Fatalf("%q is not true for %+v\nof %+v\nbefore %+v\nfor %+v on %+v", first.Why, first.Copy, first.Facts, next.Copy, w, s)
		}
		for i := range all[1:] {
			if all[i+1].Why != "" {
				t.Fatalf("a reason on number %d: %q", i+2, all[i+1].Why)
			}
		}
	}
	for claim := range claims {
		if said[claim] == 0 {
			t.Errorf("never said: %q", claim)
		}
		if !strings.HasSuffix(claim, ".") {
			t.Errorf("not a sentence: %q", claim)
		}
	}
}
