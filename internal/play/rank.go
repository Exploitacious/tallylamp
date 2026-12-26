package play

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// facts is what ranking may know about a source besides its label.
type facts struct {
	measured func(model.SourceID) (model.Quality, bool)
	inHouse  func(model.SourceID) bool
	failed   func(model.SourceID) bool // gave no picture a short while ago
	first    model.SourceID            // the variant somebody chose for this channel
}

// rankVariants puts the variant to try first at the front. What playing one really
// showed beats every label, because labels lie: a measured picture of 720 lines or
// more wins, then the untried ones in the curator's order, then what is known, or
// says itself, to be small. A choice somebody made beats all of that. A source that
// just failed goes to the end, chosen or not.
func rankVariants(vs []model.Variant, f facts, v View) []model.Variant {
	type key struct{ failed, other, convert, class, height, fps, shine, sound int }
	of := func(x model.Variant) key {
		k := key{failed: flag(f.failed(x.Source)), other: flag(x.Source != f.first)}
		q, ok := f.measured(x.Source)
		if !ok {
			q = x.Claimed
		}
		small := q.Height > 0 && q.Height < 720
		switch {
		case small:
			k.class = 2
		case !ok:
			k.class = 1
		}
		if ok {
			k.convert = flag(!plays(q, v.Caps))
		}
		if ok || small {
			k.height = -fits(q.Height, v.Caps)
			k.fps = -int(math.Round(q.FPS))
		}
		if ok { // among pictures as sharp as each other: HDR where it shows, and surround sound where it is heard
			k.shine = flag(q.HDR != v.Caps.HDR)
			k.sound = flag(q.Channels < 6 && v.Wish.On(copies.Ask{Caps: copies.Screen(v.Caps)}).Loud())
		}
		return k
	}
	out := slices.Clone(vs)
	slices.SortStableFunc(out, func(a, b model.Variant) int {
		x, y := of(a), of(b)
		return cmp.Or(x.failed-y.failed, x.other-y.other, x.convert-y.convert, x.class-y.class, x.height-y.height, x.fps-y.fps, x.shine-y.shine, x.sound-y.sound, a.Rank-b.Rank)
	})
	return out
}

func flag(b bool) int {
	if b {
		return 1
	}
	return 0
}

// fits: lines beyond what the screen shows are worth nothing.
func fits(height int, c api.Caps) int {
	if c.MaxHeight > 0 {
		return min(height, c.MaxHeight)
	}
	return height
}

// plays says whether the picture can stay as it is. Making other sound costs next to nothing.
func plays(q model.Quality, c api.Caps) bool {
	switch q.Video {
	case "":
		return q.Depth <= 8
	case "h264", "hevc", "mpeg2": // the others are converted for everybody, as they come in
		return copies.Screen(c).Shows(copies.File{Video: q.Video, Depth: q.Depth, Chroma: 1}) && (!q.HDR || c.HDR || c.MapsHDR)
	}
	return false
}

// spec is a measured picture in short, "1080p60". Empty when nobody measured it.
func spec(q model.Quality) string {
	if !q.Measured || q.Height == 0 {
		return ""
	}
	scan := "p"
	if q.Interlace {
		scan = "i"
	}
	out := fmt.Sprint(q.Height, scan)
	if fps := int(math.Round(q.FPS)); fps > 30 {
		out += fmt.Sprint(fps)
	}
	if q.HDR {
		out += " HDR"
	}
	return out
}
