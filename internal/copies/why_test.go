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
	"Only version available.":                func(_, _ *Choice, all []Choice, _ Wish, _ Screen) bool { return len(all) == 1 },
	"You selected this version.":                func(first, _ *Choice, _ []Choice, _ Wish, _ Screen) bool { return first.Source == "picked" },
	"Matches a preferred language.": func(first, _ *Choice, _ []Choice, w Wish, _ Screen) bool { return speaks(first, w) },
	"Matches your first preferred language.": func(first, next *Choice, _ []Choice, w Wish, _ Screen) bool {
		return speaks(first, w) && speaks(next, w) && first.Lang != next.Lang
	},
	"Language unknown. The other version doesn't match your preferred languages.": func(first, next *Choice, all []Choice, w Wish, _ Screen) bool {
		return first.Lang == "" && len(all) == 2 && next.Lang != "" && !speaks(next, w)
	},
	"Language unknown. The other versions don't match your preferred languages.": func(first, _ *Choice, all []Choice, w Wish, _ Screen) bool {
		return first.Lang == "" && len(all) > 2 && !slices.ContainsFunc(all[1:], func(c Choice) bool { return c.Lang == "" || speaks(&c, w) })
	},
	"None is confirmed in your languages, but this version is labeled with one.": func(first, _ *Choice, all []Choice, w Wish, _ Screen) bool {
		return understood(first.Copy.Lang, w.Languages) && !slices.ContainsFunc(all, func(c Choice) bool { return speaks(&c, w) })
	},
	"Another version recently failed to play.": func(first, next *Choice, _ []Choice, _ Wish, _ Screen) bool { return !first.Failed && next.Failed },
	"Another version was recorded in a movie theater.": func(first, next *Choice, _ []Choice, _ Wish, _ Screen) bool {
		return slices.Contains(next.Tags, TagCAM) && !slices.Contains(first.Tags, TagCAM)
	},
	"This device can't play this version.": func(first, _ *Choice, _ []Choice, _ Wish, _ Screen) bool { return first.Way.Mode == "" },
	"This version looks sharper on this device, even after conversion.": func(first, next *Choice, _ []Choice, _ Wish, s Screen) bool {
		return first.Way.Convert && !next.Way.Convert && shown(first.Copy, first.Way, s) > shown(next.Copy, next.Way, s)
	},
	"The server can convert this version for your device.": func(first, _ *Choice, _ []Choice, _ Wish, _ Screen) bool { return first.Way.Convert },
	"This version should play without conversion.": func(first, _ *Choice, _ []Choice, _ Wish, _ Screen) bool {
		return first.Way.Mode != "" && !first.Way.Convert
	},
	"The video plays without conversion.": func(first, _ *Choice, _ []Choice, _ Wish, _ Screen) bool {
		return first.Way.Mode != "" && !first.Way.Convert
	},
	"Plays without conversion.": func(first, _ *Choice, _ []Choice, _ Wish, _ Screen) bool {
		return Here(first.Facts, first.Way) == "Plays without conversion"
	},
	"Your device supports this version's HDR format.": func(first, _ *Choice, _ []Choice, _ Wish, s Screen) bool {
		return first.Facts.HDR() && s.HDR && !first.Way.Convert
	},
	"Another version would lose HDR during playback.":       func(_, next *Choice, _ []Choice, _ Wish, _ Screen) bool { return next.Facts.HDR() && next.Way.Convert },
	"Your screen can't show the other version's HDR.": func(_, next *Choice, _ []Choice, _ Wish, s Screen) bool { return next.Facts.HDR() && !s.HDR },
	"This version is made for screens without HDR, like yours.": func(first, _ *Choice, _ []Choice, _ Wish, s Screen) bool {
		return first.Facts.Range == model.RangeSDR && !s.HDR
	},
	"Includes surround audio.": func(first, _ *Choice, _ []Choice, _ Wish, _ Screen) bool { return first.Facts.Channels() >= 6 },
	"Includes your preferred subtitles.": func(first, _ *Choice, _ []Choice, w Wish, _ Screen) bool {
		return slices.ContainsFunc(first.Facts.Text, func(t model.Words) bool { return t.Lang == w.Text && !t.Pictures })
	},
	"Your preferred subtitles are available only as images.": func(first, _ *Choice, _ []Choice, w Wish, _ Screen) bool {
		return slices.ContainsFunc(first.Facts.Text, func(t model.Words) bool { return t.Lang == w.Text && t.Pictures })
	},
	"The provider lists multiple subtitle languages.": func(first, _ *Choice, _ []Choice, _ Wish, _ Screen) bool { return slices.Contains(first.Tags, TagSubs) },
	"Your preferred subtitles may be available.":   func(first, _ *Choice, _ []Choice, _ Wish, _ Screen) bool { return !first.Facts.Whole() },
	"Already saved on the server.":           func(first, _ *Choice, _ []Choice, _ Wish, _ Screen) bool { return first.InHouse },
	"The provider sends this version fast enough.": func(first, next *Choice, _ []Choice, _ Wish, _ Screen) bool {
		return first.Facts.Kbps > 0 && !first.Slow && next.Slow
	},
	"The provider is too slow for another version.": func(_, next *Choice, _ []Choice, _ Wish, _ Screen) bool { return next.Slow },
	"Audio plays without conversion.": func(first, _ *Choice, _ []Choice, _ Wish, _ Screen) bool {
		return !first.Way.Convert && first.Way.Path != "audio converted"
	},
	"Another version requires audio conversion.": func(_, next *Choice, _ []Choice, _ Wish, _ Screen) bool { return next.Way.Path == "audio converted" },
	"Best match based on available information.":   func(_, _ *Choice, _ []Choice, _ Wish, _ Screen) bool { return true }, // it is an order
	"This version looks sharper on this device.": func(first, next *Choice, _ []Choice, _ Wish, s Screen) bool {
		return Picture(first.Facts) > Unknown && Picture(next.Facts) > Unknown && shown(first.Copy, first.Way, s) > shown(next.Copy, next.Way, s)
	},
	"This version likely has better video quality.": func(first, next *Choice, _ []Choice, _ Wish, s Screen) bool {
		return shown(first.Copy, first.Way, s) > shown(next.Copy, next.Way, s)
	},
	"Plays in 1080p on this device.": func(first, _ *Choice, _ []Choice, w Wish, s Screen) bool {
		return w.Picture == "1080" && shown(first.Copy, first.Way, s) == FullHD
	},
	"Likely matches your 1080p preference.": func(first, _ *Choice, _ []Choice, w Wish, _ Screen) bool {
		return w.Picture == "1080" && Picture(first.Facts) == Unknown
	},
	"Closest available match to your 1080p preference.": func(_, next *Choice, _ []Choice, w Wish, s Screen) bool {
		return w.Picture == "1080" && shown(next.Copy, next.Way, s) != FullHD
	},
	"This lower resolution saves data.": func(first, _ *Choice, _ []Choice, w Wish, _ Screen) bool {
		return w.Picture == "save" && Picture(first.Facts) > Unknown
	},
	"This version uses less data than the next one.": func(first, next *Choice, _ []Choice, w Wish, s Screen) bool {
		return w.Picture == "save" && shown(first.Copy, first.Way, s) < shown(next.Copy, next.Way, s)
	},
	"This version may use less data.": func(_, _ *Choice, _ []Choice, w Wish, _ Screen) bool { return w.Picture == "save" },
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
