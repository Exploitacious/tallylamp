package copies

import (
	"slices"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// minutes of each copy, 0 where nobody knows.
func secs(min ...int) []int {
	out := make([]int, len(min))
	for i, m := range min {
		out[i] = m * 60
	}
	return out
}

// short says a copy's verdict in a word.
func short(r Run) string {
	switch {
	case r.Fit == NoLength:
		return "unknown"
	case r.Fit == Fits:
		return "fits"
	case r.Fit == Far && r.Longer:
		return "far longer"
	case r.Fit == Far:
		return "far shorter"
	case r.Longer:
		return "longer"
	}
	return "shorter"
}

func TestLengthOf(t *testing.T) {
	for name, c := range map[string]struct {
		min         []int
		least, most int
		expect      int // minutes
		sure        bool
		want        []string
		says        []string // of each copy, "" for nothing
	}{
		"a cartoon and another movie under its name": {
			min: []int{83, 116}, least: 83, most: 83, expect: 83, sure: true, want: []string{"fits", "far longer"},
			says: []string{"", "Runs 1 hour 56 minutes instead of 1 hour 23 minutes: probably another movie."},
		},
		"most agree": {
			min: []int{78, 78, 111, 78, 75}, expect: 78, sure: true, want: []string{"fits", "fits", "far longer", "fits", "fits"},
			says: []string{"", "", "Runs 1 hour 51 minutes instead of 1 hour 18 minutes: probably another movie.", "", ""},
		},
		"a piece of one": {
			min: []int{5, 100}, expect: 100, want: []string{"far shorter", "fits"},
			says: []string{"Runs 5 minutes, another version 1 hour 40 minutes: one of them may be another movie.", "Runs 1 hour 40 minutes, another version 5 minutes: one of them may be another movie."},
		},
		"nobody can say which": {
			min: []int{83, 116}, expect: 116, want: []string{"shorter", "fits"},
			says: []string{"Runs 1 hour 23 minutes, another version 1 hour 56 minutes: one of them may be another movie.", "Runs 1 hour 56 minutes, another version 1 hour 23 minutes: one of them may be another movie."},
		},
		"a damaged header is no length": {
			min: []int{124, 1145}, expect: 0, want: []string{"unknown", "unknown"}, says: []string{"", ""},
		},
		"the longer of the table's two cuts, where the copies are of it": {
			min: []int{188}, least: 144, most: 190, expect: 190, sure: true, want: []string{"fits"}, says: []string{""},
		},
		"two cuts in the table": {
			min: []int{145, 190}, least: 144, most: 190, expect: 144, sure: true, want: []string{"fits", "fits"}, says: []string{"", ""},
		},
		"all of another cut than the table has": {
			min: []int{112, 112, 112}, least: 153, most: 153, expect: 112, sure: true, want: []string{"fits", "fits", "fits"}, says: []string{"", "", ""},
		},
		"both of them another movie, in HD and 4K": {
			min: []int{128, 128}, least: 48, most: 48, expect: 48, sure: true, want: []string{"far longer", "far longer"},
			says: []string{"Runs 2 hours 8 minutes instead of 48 minutes: probably another movie.", "Runs 2 hours 8 minutes instead of 48 minutes: probably another movie."},
		},
		"three of one length far from the table do not outvote it": {
			min: []int{98, 98, 98}, least: 162, most: 162, expect: 162, sure: true, want: []string{"far shorter", "far shorter", "far shorter"},
		},
		"far off is measured from what the copies run, where that is not the table's": {
			min: []int{130, 130, 75}, least: 100, most: 100, expect: 130, sure: true, want: []string{"fits", "fits", "far shorter"},
			says: []string{"", "", "Runs 1 hour 15 minutes instead of 2 hours 10 minutes: probably not the whole movie."},
		},
		"and from the table's cuts, where the copies run one of them": {
			min: []int{190, 190, 120}, least: 144, most: 190, expect: 190, sure: true, want: []string{"fits", "fits", "shorter"},
		},
		"one that fits keeps the table": {
			min: []int{165, 165, 165, 104}, least: 104, most: 104, expect: 104, sure: true, want: []string{"far longer", "far longer", "far longer", "fits"},
		},
		"the only one is another movie": {
			min: []int{128}, least: 48, most: 48, expect: 48, sure: true, want: []string{"far longer"},
			says: []string{"Runs 2 hours 8 minutes instead of 48 minutes: probably another movie."},
		},
		"the only one is a longer cut, or not": {
			min: []int{162}, least: 122, most: 122, expect: 122, sure: true, want: []string{"longer"},
			says: []string{"Runs 2 hours 42 minutes instead of 2 hours 2 minutes: a longer cut or another movie."},
		},
		"cut short": {
			min: []int{84}, least: 119, most: 119, expect: 119, sure: true, want: []string{"shorter"},
			says: []string{"Runs 1 hour 24 minutes instead of 1 hour 59 minutes: it may be cut short."},
		},
		"a piece of one, by the table": {
			min: []int{19}, least: 92, most: 92, expect: 92, sure: true, want: []string{"far shorter"},
			says: []string{"Runs 19 minutes instead of 1 hour 32 minutes: probably not the whole movie."},
		},
		"one version and no table says nothing": {
			min: []int{128}, expect: 0, want: []string{"unknown"}, says: []string{""},
		},
		"one of many is known": {
			min: []int{0, 0, 95}, expect: 0, want: []string{"unknown", "unknown", "unknown"}, says: []string{"", "", ""},
		},
		"two on two is no majority": {
			min: []int{80, 80, 110, 110}, expect: 110, want: []string{"shorter", "shorter", "fits", "fits"},
			says: []string{"Runs 1 hour 20 minutes, another version 1 hour 50 minutes: one of them may be another movie.", "Runs 1 hour 20 minutes, another version 1 hour 50 minutes: one of them may be another movie.",
				"Runs 1 hour 50 minutes, another version 1 hour 20 minutes: one of them may be another movie.", "Runs 1 hour 50 minutes, another version 1 hour 20 minutes: one of them may be another movie."},
		},
		"the table knows it, and no copy is known": {
			min: []int{0}, least: 90, most: 90, expect: 90, sure: true, want: []string{"unknown"}, says: []string{""},
		},
		"the edges of what fits": {
			// From 100*0.94-3 = 91 to 100*1.03+4 = 107.
			min: []int{91, 107, 90, 108}, least: 100, most: 100, expect: 100, sure: true, want: []string{"fits", "fits", "shorter", "longer"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			l := LengthOf(secs(c.min...), c.least, c.most)
			var got, says []string
			for _, r := range l.Copies {
				got, says = append(got, short(r)), append(says, r.Says())
			}
			if l.Seconds != c.expect*60 || l.Sure != c.sure || !slices.Equal(got, c.want) {
				t.Errorf("expected %d min sure %v %v, got %d min sure %v %v", c.expect, c.sure, c.want, l.Seconds/60, l.Sure, got)
			}
			if c.says != nil && !slices.Equal(says, c.says) {
				t.Errorf("says %q, want %q", says, c.says)
			}
		})
	}
}

func TestOtherLength(t *testing.T) {
	for _, c := range []struct {
		was, now int // minutes
		other    bool
	}{{116, 83, true}, {83, 116, true}, {40, 100, true}, {110, 100, false}, {92, 100, false}, {0, 100, false}, {100, 0, false}, {1, 3, false}, {2, 8, true}} {
		if got := OtherLength(float64(c.was*60), float64(c.now*60)); got != c.other {
			t.Errorf("kept in %d min, playing %d min: %v", c.was, c.now, got)
		}
	}
}

// long is a copy of a film that runs so many minutes, with a picture of this height.
func long(name string, height, min int) Copy {
	return Copy{Source: model.SourceID(name), Lang: "en", Ext: "mkv", Facts: &model.Facts{From: model.FromProvider, Width: height * 16 / 9, Height: height, Video: "h264", Seconds: min * 60,
		Audio: []model.Sound{{Codec: "aac", Channels: 2, Lang: "en"}}}}
}

// measured gives each copy what LengthOf says of it.
func measured(table int, cs ...Copy) []Copy {
	s := make([]int, len(cs))
	for i, c := range cs {
		s[i] = c.Facts.Seconds
	}
	for i, r := range LengthOf(s, table, table).Copies {
		cs[i].Run = r
	}
	return cs
}

func TestOrderByLength(t *testing.T) {
	w := Wish{Languages: []string{"en"}}
	ask := Ask{Caps: Screen{NativeHLS: true}}
	order := func(picked model.SourceID, cs []Copy) (names []string, why string) {
		o := Order(cs, w, ask, picked, 0)
		for _, c := range o {
			names = append(names, string(c.Source))
		}
		return names, o[0].Why
	}
	failed := func(c Copy) Copy { c.Failed = true; return c }
	french := func(c Copy) Copy {
		c.Lang, c.Facts.Audio = "fr", []model.Sound{{Codec: "aac", Channels: 2, Lang: "fr"}}
		return c
	}
	for name, c := range map[string]struct {
		picked model.SourceID
		copies []Copy
		want   []string
		why    string
	}{
		"another movie with a better picture": {
			copies: measured(83, long("other", 1080, 116), long("right", 720, 83)), want: []string{"right", "other"},
			why: "Another version runs far longer: it is probably another movie.",
		},
		"another movie after what failed a moment ago": {
			copies: measured(83, long("other", 1080, 116), failed(long("right", 720, 83))), want: []string{"right", "other"},
			why: "Another version runs far longer: it is probably another movie.",
		},
		"another movie before what nobody understands": {
			copies: measured(83, french(long("french", 1080, 83)), long("other", 1080, 116)), want: []string{"other", "french"},
		},
		"what was picked stays first": {
			picked: "other", copies: measured(83, long("right", 720, 83), long("other", 1080, 116)), want: []string{"other", "right"}, why: "You selected this version.",
		},
		"off after what fits": {
			copies: measured(122, long("cut", 1080, 162), long("right", 720, 122)), want: []string{"right", "cut"},
			why: "Another version runs longer than this movie does.",
		},
		"short after what fits": {
			copies: measured(119, long("cut", 1080, 84), long("right", 720, 119)), want: []string{"right", "cut"},
			why: "Another version runs shorter than this movie does.",
		},
		"the longer of two that nobody can tell apart": {
			copies: measured(0, long("shorter", 1080, 83), long("longer", 720, 116)), want: []string{"longer", "shorter"},
			why: "Another version is shorter, and may not be the whole movie.",
		},
		"a reason that comes after the length stays true": {
			copies: measured(83, failed(long("a", 720, 83)), long("b", 720, 83)), want: []string{"b", "a"}, why: "Another version recently failed to play.",
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, why := order(c.picked, c.copies)
			if !slices.Equal(got, c.want) || c.why != "" && why != c.why {
				t.Errorf("got %v %q, want %v %q", got, why, c.want, c.why)
			}
		})
	}
	// A copy that another screen would rather have converted is not one of another movie.
	o := Order(measured(83, long("right", 720, 83), long("other", 2160, 116)), w, ask, "", 0)
	o[1].Way.Convert = true
	if name, src := Better(o); name != "" {
		t.Errorf("another movie is offered as a better picture: %q %q", name, src)
	}
}
