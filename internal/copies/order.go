package copies

import (
	"cmp"
	"slices"
	"strings"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// Wish is what somebody prefers, for everything they watch.
type Wish struct {
	Languages []string // they understand, best first
	Picture   string   // "best", "1080" (Full HD is enough), "save" (as little data as looks decent)
	Stereo    bool     // no surround sound
	Surround  bool     // surround sound also where the screen counts two loudspeakers
	Text      string   // the language of subtitles they want; "" none
	Always    bool     // also when the speech is in a language they understand
}

// On is what a screen wants for somebody with these wishes.
func (w Wish) On(ask Ask) Ask {
	ask.Save, ask.Stereo, ask.Surround = ask.Save || w.Picture == "save", ask.Stereo || w.Stereo, ask.Surround || w.Surround
	if len(ask.Languages) == 0 {
		ask.Languages = w.Languages
	}
	return ask
}

// Copy is one source with all that is known about it.
type Copy struct {
	Source  model.SourceID
	Lang    string // as labelled
	Tags    []string
	Ext     string
	Rank    int          // the curator's order
	Facts   *model.Facts // nil: not known yet
	InHouse bool
	Failed  bool // gave no picture a short while ago
	Run     Run  // how its length goes with the film's (length.go)
}

// Choice is a copy as it would reach a screen.
type Choice struct {
	Copy
	Way     Decision
	Picked  bool   // the person chose this one for the title
	Lang    string // what is spoken, as far as anybody knows
	Foreign bool   // that is no language the person understands
	Slow    bool   // the provider has not been fast enough for it
	Why     string // for the first one: why it is
}

// Labelled is the language a copy is labelled with when another one is spoken in it.
func (c *Choice) Labelled() string {
	if strings.EqualFold(c.Lang, c.Copy.Lang) {
		return ""
	}
	return c.Copy.Lang
}

// Order puts the copy to play first. In this order:
//
//  1. a language the person understands, by what is really spoken: a German 4K copy never
//     beats an English one of any size, unless its header shows English sound. A copy without
//     a language comes after those, and one that says English and speaks French after that;
//  2. what is far longer or shorter than the film, which is another movie or a piece of one, goes
//     last among them, also after what failed;
//  3. what does not fit its length goes after what does;
//  4. what gave no picture a short while ago goes last among those;
//  5. a film over a recording of a cinema screen;
//  6. a file that is known to have the subtitles they want over the rest, also where that means
//     converting it. A label that promises some is not worth that, and one that this screen cannot
//     play is no use;
//  7. what this screen can show as it is over what has to be converted for it, but for an SD
//     picture where another one stays sharp when it is converted, unless they save data;
//  8. the picture, as far as this screen shows it and the person wants it;
//  9. HDR where it can be seen, and none where it cannot;
//  10. surround sound;
//  11. of subtitles that are promised or may be there, the surer;
//  12. what is in the house already;
//  13. what the provider has been fast enough for;
//  14. sound that needs no converting, then the curator's order.
//
// chosen is the copy the person picked for this title, which beats all of that. speed is
// what the provider sends, in bytes per second; 0 when nobody has measured it.
func Order(cs []Copy, w Wish, ask Ask, chosen model.SourceID, speed int64) []Choice {
	ask = w.On(ask)
	type ranked struct {
		Choice
		key [17]int
	}
	all := make([]ranked, len(cs))
	for i, c := range cs {
		r := ranked{Choice: Choice{Copy: c, Way: Decide(fileOf(c), ask), Picked: chosen != "" && c.Source == chosen}}
		f := c.Facts
		lang := r.hear(w.Languages)
		if f != nil && speed > 0 && int64(f.Kbps)*125 > speed*9/10 && !c.InHouse {
			r.Slow = true
		}
		way, blurry := 0, w.Picture != "save" && shown(c, r.Way, ask.Caps) == SD
		switch {
		case r.Way.Mode == "":
			way = 4
		case r.Way.Convert && blurry:
			way = 3
		case blurry:
			way = 2
		case r.Way.Convert:
			way = 1
		}
		words, seen := 0, AsSeen(f, r.Way)
		if w.Text != "" && (w.Always || r.Choice.Lang == "" || !understood(r.Choice.Lang, w.Languages)) {
			words = has(seen, c.Tags, w.Text)
		}
		// Subtitles in the picture are there whether or not any were asked for: where the speech
		// is foreign, a copy that has theirs there can be followed, and one without cannot.
		switch {
		case !r.Foreign:
		case burned(f, w.Languages) != "":
			words = min(words, 3)
		case w.Text == "":
			words = 1
		}
		text := flag(words > 0) // nobody has seen them in the file, as far as this screen shows it
		if r.Way.Mode == "" {
			text = 2
		}
		r.key = [...]int{
			flag(!r.Picked), flag(r.Foreign), flag(c.Run.Fit == Far), flag(c.Run.Fit == Off), flag(c.Failed), lang, flag(slices.Contains(c.Tags, TagCAM)), text, way, picture(c, r.Way, w, ask.Caps), bright(f, r.Way, ask.Caps),
			flag(!w.Stereo && f.Channels() < 6), words, flag(!c.InHouse), flag(r.Slow), flag(r.Way.Path == "audio converted"), c.Rank,
		}
		all[i] = r
	}
	slices.SortStableFunc(all, func(a, b ranked) int { return slices.Compare(a.key[:], b.key[:]) })
	out := make([]Choice, len(all))
	for i := range all {
		out[i] = all[i].Choice
	}
	if len(all) == 1 {
		out[0].Why = "Only version available."
	} else if len(all) > 1 {
		at := 0
		for at < len(all[0].key)-1 && all[0].key[at] == all[1].key[at] {
			at++
		}
		out[0].Why = reason(at, &all[0].Choice, &all[1].Choice, len(all), w, ask.Caps)
	}
	return out
}

func flag(b bool) int {
	if b {
		return 1
	}
	return 0
}

func understood(lang string, langs []string) bool {
	return slices.ContainsFunc(langs, func(l string) bool { return strings.EqualFold(l, lang) })
}

// hear sets what is spoken in a copy and whether the person understands it, as far as anybody knows, and
// returns its place in the order. Nothing is foreign to somebody whose languages nobody knows.
func (c *Choice) hear(langs []string) (place int) {
	c.Lang, place = spoken(c.Copy, langs)
	if len(langs) == 0 {
		place = 0
	}
	c.Foreign = place > 2*len(langs)
	return place
}

// Opened is the choice now that its file was opened: what the header says has the last word.
func (c Choice) Opened(header model.Facts, w Wish, ask Ask) Choice {
	f, foreign := Merge(c.Facts, header), c.Foreign
	c.Facts = &f
	c.Way = Foresee(c.Copy, w, ask)
	if c.hear(w.Languages); c.Foreign != foreign {
		c.Why = "" // it was for another language
	}
	return c
}

// spoken is the language of a copy and its place among those a person understands: twice the
// place in their list, then a copy without a language, then the others. A label that the sound
// contradicts still counts among the others: the file may have a second track that nobody has
// seen yet. Where the header names no language, what the house heard in the file counts, as it
// does for what the page says (Follow).
func spoken(c Copy, langs []string) (string, int) {
	place := func(l string) int {
		i := slices.IndexFunc(langs, func(x string) bool { return strings.EqualFold(x, l) })
		switch {
		case l != "" && i >= 0:
			return 2 * i
		case l == "":
			return 2 * len(langs)
		}
		return 2*len(langs) + 2
	}
	lang, best := c.Lang, place(c.Lang)
	if c.Facts == nil {
		return lang, best
	}
	heard, at, unnamed := "", 1<<20, false
	for _, a := range c.Facts.Audio {
		if n := place(a.Lang); a.Lang == "" {
			unnamed = true
		} else if n < at {
			heard, at = a.Lang, n
		}
	}
	if e := c.Facts.Ear; heard == "" && e != nil && e.Heard != "" {
		i := slices.IndexFunc(langs, func(l string) bool { return Understood(e.Heard, []string{l}) })
		switch {
		case i >= 0:
			return e.Heard, 2 * i
		case e.Sure:
			return e.Heard, 2*len(langs) + 2
		case best < 2*len(langs) && promised(c.Lang, c.Tags): // heard once is not enough against that
			return lang, best
		}
		return e.Heard, 2*len(langs) + 1
	}
	switch {
	case heard == "", unnamed && best < at: // the file does not say, or not of every track
		return lang, best
	case at > 2*len(langs) && best < 2*len(langs) && !c.Facts.Whole():
		return heard, 2*len(langs) + 1
	}
	return heard, at
}

// estimate is the picture class of a copy, taken from its label while nothing better is
// known: nearly everything that is labelled 4K is, and a copy without a label is usually Full HD.
func estimate(c Copy) Class {
	if p := Picture(c.Facts); p != Unknown {
		return p
	}
	if slices.Contains(c.Tags, TagUHD) {
		return UHD
	}
	return FullHD
}

// shown is the class of what reaches the screen.
func shown(c Copy, way Decision, s Screen) Class {
	k := estimate(c)
	if s.MaxHeight > 0 {
		k = min(k, ClassOf(0, s.MaxHeight))
	}
	if way.Convert && way.Height > 0 {
		k = min(k, ClassOf(0, way.Height))
	}
	return k
}

func picture(c Copy, way Decision, w Wish, s Screen) int {
	var order []Class
	switch w.Picture {
	case "1080":
		order = []Class{FullHD, QHD, UHD, HD, SD}
	case "save":
		order = []Class{HD, SD, FullHD, QHD, UHD}
	default:
		order = []Class{UHD, QHD, FullHD, HD, SD}
	}
	return slices.Index(order, shown(c, way, s))
}

// bright: HDR is worth something where it is seen. Elsewhere a picture made for ordinary
// screens looks better than one that is fitted to them.
func bright(f *model.Facts, way Decision, s Screen) int {
	if s.HDR && !way.Convert {
		return flag(!f.HDR())
	}
	return flag(f.HDR())
}

// fileOf is what the decision goes by before anybody has opened the file.
func fileOf(c Copy) File {
	f := File{Container: cmp.Or(strings.ToLower(c.Ext), "mkv"), CanConvert: true, Packable: true, Depth: 8, Chroma: 1}
	k := c.Facts
	if k == nil || k.Video == "" {
		f.Video, f.Height = "h264", 1080
		if estimate(c) == UHD { // of forty that were looked at, all were HEVC with ten bits
			f.Video, f.Depth, f.Height, f.Kbps = "hevc", 10, 2160, 6400
		}
		return f
	}
	f.Video, f.Depth, f.HDR, f.DV, f.Interlaced = k.Video, cmp.Or(k.Depth, 8), k.HDR(), k.DV, k.Interlace
	f.Kbps, f.Height = k.Kbps, k.Height
	if f.Container == "mp4" {
		f.Tag = map[string]string{"h264": "avc1", "hevc": "hvc1", "av1": "av01"}[k.Video]
	} else if f.Container != "mkv" {
		f.Packable, f.Why = false, "the file is "+strings.ToUpper(f.Container)
	}
	for _, a := range k.Audio {
		packable := a.Codec == "aac" || a.Codec == "ac3" || a.Codec == "eac3"
		f.Sound = append(f.Sound, FileSound{Codec: a.Codec, Packable: packable, Convertee: f.Packable, Channels: a.Channels, Lang: a.Lang})
	}
	return f
}

// Foresee is how a copy will reach a screen, before it was opened.
func Foresee(c Copy, w Wish, ask Ask) Decision {
	ask = w.On(ask)
	return Decide(fileOf(c), ask)
}

// Better names a copy that would have a better picture, in the same language, if this screen
// could show it as it is: "4K HDR". Empty when there is none.
func Better(list []Choice) (name string, src model.SourceID) {
	if len(list) == 0 || list[0].Way.Convert {
		return "", ""
	}
	have := estimate(list[0].Copy)
	for _, c := range list[1:] {
		if c.Lang == list[0].Lang && c.Way.Convert && !slices.Contains(c.Tags, TagCAM) && c.Run.Fit != Off && c.Run.Fit != Far && (estimate(c.Copy) > have || c.Facts.HDR() && !list[0].Facts.HDR()) {
			return cmp.Or(PictureName(c.Facts), estimate(c.Copy).String()), c.Source
		}
	}
	return "", ""
}

// Here says how a copy comes to a screen, for the comparison: "Plays without conversion".
func Here(f *model.Facts, d Decision) string {
	switch {
	case d.Mode == "":
		return d.Say
	case d.Silent:
		return "Audio only"
	case d.Convert:
		return remade(f, d.Height, f.HDR())
	}
	out := ""
	if f.HDR() && !d.Caps.HDR {
		out = "Plays without HDR"
	}
	if d.Path == "audio converted" {
		sound := "audio converted"
		switch {
		case f.Channels() >= 6 && d.Stereo:
			sound = "audio converted to stereo"
		case f.Channels() >= 6:
			sound = "audio converted to 5.1 surround"
		}
		if out == "" {
			return "Original video, " + sound
		}
		return out + ", " + sound
	}
	if out != "" {
		return out
	}
	return "Plays without conversion"
}
