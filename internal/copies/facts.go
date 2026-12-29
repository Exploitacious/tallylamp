// Package copies knows what a copy of a film is worth to somebody: what is in it, in
// words; how it reaches a screen; and which of several to play. All of it is pure:
// facts, a person's wishes and a screen go in, a decision and sentences come out. The
// title page, the player and the film side ask the same functions, so what a page
// promises is what happens.
package copies

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// Class is how sharp a picture is, by its larger measure: a wide film has few lines
// for its size, and 3840 by 1600 is 4K.
type Class int

// Classes of pictures.
const (
	Unknown Class = iota
	SD
	HD
	FullHD
	QHD
	UHD
)

func (c Class) String() string { return [...]string{"", "SD", "720p", "1080p", "1440p", "4K"}[c] }

// ClassOf is the class of a picture of this size.
func ClassOf(w, h int) Class {
	switch {
	case w <= 0 && h <= 0:
		return Unknown
	case w >= 3200 || h >= 1800:
		return UHD
	case w >= 2300 || h >= 1300:
		return QHD
	case w >= 1700 || h >= 900:
		return FullHD
	case w >= 1100 || h >= 620:
		return HD
	}
	return SD
}

// Picture is the class of a copy's picture.
func Picture(f *model.Facts) Class {
	if f == nil {
		return Unknown
	}
	return ClassOf(f.Width, f.Height)
}

// Labels a copy's name may carry.
const (
	TagUHD  = "4K"
	TagSubs = "Multi-sub"
	TagDubs = "Multi-audio"
	TagCAM  = "CAM"
)

// Of makes facts from what the packager read in the file itself.
func Of(i model.FilmInfo) model.Facts {
	q := i.Quality
	f := model.Facts{From: model.FromFile, Width: q.Width, Height: q.Height, Video: q.Video, Depth: q.Depth, Range: cmp.Or(q.Range, model.RangeSDR), DV: q.DV,
		FPS: q.FPS, Interlace: q.Interlace, Kbps: q.Kbps, Bytes: i.Bytes, Seconds: int(math.Round(i.Seconds))}
	if q.Video == "" {
		f.Range = ""
	}
	for _, t := range i.Tracks {
		switch t.Kind {
		case "audio":
			f.Audio = append(f.Audio, model.Sound{Codec: t.Codec, Channels: t.Channels, Lang: t.Lang})
		case "text", "image":
			f.Text = append(f.Text, model.Words{Lang: t.Lang, Pictures: t.Kind == "image", Forced: t.Forced})
		}
	}
	return f
}

// Merge corrects what is known by what was found now. The file's own header beats the
// provider's word, and only a later header beats an earlier one. What was heard in the file
// stays with it, until a header shows that the file is another one.
func Merge(old *model.Facts, now model.Facts) model.Facts {
	if old == nil {
		return now
	}
	if old.From == model.FromFile && now.From != model.FromFile {
		out := *old
		out.Seconds = cmp.Or(old.Seconds, now.Seconds) // one that the header did not say, or that was forgotten
		return out
	}
	if now.Video == "" && len(now.Audio) == 0 { // a record that says at most how long the file runs
		out := *old
		out.Seconds = cmp.Or(now.Seconds, old.Seconds)
		return out
	}
	if e := old.Ear; now.Ear == nil && e != nil && (now.Bytes == 0 || e.Bytes == 0 || now.Bytes == e.Bytes) {
		now.Ear = e
	}
	now.Bytes, now.Kbps = cmp.Or(now.Bytes, old.Bytes), cmp.Or(now.Kbps, old.Kbps)
	now.Seconds, now.FPS = cmp.Or(now.Seconds, old.Seconds), cmp.Or(now.FPS, old.FPS)
	return now
}

// Common is what most of a show's episodes have in common: the picture and the sound
// that most of them have. alike says that all of them have it.
func Common(eps []*model.Facts) (f *model.Facts, alike bool) {
	n := map[string]int{}
	best, most, known := "", 0, 0
	first := map[string]*model.Facts{}
	for _, e := range eps {
		if e == nil {
			continue
		}
		known++
		k := fmt.Sprint(Picture(e), e.HDR(), min(e.Channels(), 6), langsOf(e))
		if first[k] == nil {
			first[k] = e
		}
		if n[k]++; n[k] > most {
			best, most = k, n[k]
		}
	}
	if known == 0 {
		return nil, false
	}
	out := *first[best]
	out.Bytes, out.Seconds = 0, 0
	return &out, most == len(eps)
}

func langsOf(f *model.Facts) string {
	if len(f.Audio) == 0 {
		return ""
	}
	return f.Audio[0].Lang
}

// ---- words ----

// Names of languages come from outside, so that this package needs no list of its own.
type Namer func(code string) string

// PictureName is "4K HDR", "1080p", "4K Dolby Vision".
func PictureName(f *model.Facts) string {
	c := Picture(f)
	if c == Unknown {
		return ""
	}
	switch {
	case f.DV > 0:
		return c.String() + " Dolby Vision"
	case f.HDR():
		return c.String() + " HDR"
	}
	return c.String()
}

// SoundName is "5.1", "7.1", "stereo", "mono".
func SoundName(channels int) string {
	switch {
	case channels <= 0:
		return ""
	case channels == 1:
		return "mono"
	case channels == 2:
		return "stereo"
	case channels <= 5:
		return strconv.Itoa(channels) + ".0"
	case channels == 6:
		return "5.1"
	case channels == 7:
		return "6.1"
	}
	return "7.1"
}

// has says whether the facts, or without them the label, promise subtitles in a
// language: 0 yes, 1 as labelled, 2 not known, 3 only as pictures, 4 no.
func has(f *model.Facts, tags []string, lang string) int {
	if burned(f, []string{lang}) != "" {
		return 0
	}
	if f.Whole() {
		out := 4
		for _, t := range f.Text {
			switch {
			case t.Lang != lang || t.Forced:
			case t.Pictures:
				out = min(out, 3)
			default:
				return 0
			}
		}
		return out
	}
	if slices.Contains(tags, TagSubs) {
		return 1
	}
	return 2
}

// Line is one copy in a few plain words: "4K HDR, 5.1, English subtitles". What is only
// a label says so.
func Line(f *model.Facts, tags []string, w Wish, name Namer) string {
	var out []string
	if p := PictureName(f); p != "" {
		out = append(out, p)
	} else if slices.Contains(tags, TagUHD) {
		out = append(out, "Labelled 4K")
	}
	if s := SoundName(f.Channels()); s != "" {
		out = append(out, s)
	}
	if t := subtitles(f, tags, w, name); t != "" {
		out = append(out, t)
	}
	return capital(strings.Join(out, ", "))
}

// subtitles words them for the line: what the person wants to know is whether theirs are there.
func subtitles(f *model.Facts, tags []string, w Wish, name Namer) string {
	want := w.Text
	if want == "" && len(w.Languages) > 0 {
		want = w.Languages[0]
	}
	switch has(f, tags, want) {
	case 0:
		if !slices.ContainsFunc(f.Text, func(t model.Words) bool { return t.Lang == want && !t.Forced && !t.Pictures }) {
			return name(want) + " subtitles in the picture"
		}
		return name(want) + " subtitles"
	case 1:
		return "several subtitles, as labelled"
	case 3:
		return name(want) + " subtitles stored as pictures"
	case 4:
		if len(f.Text) == 0 {
			return "no subtitles"
		}
		return "no " + name(want) + " subtitles"
	}
	return ""
}

// PictureWords is the picture in full: "4K HDR10, 3840 by 1600, HEVC". labelled is set when
// the name of the copy promises something else.
func PictureWords(f *model.Facts, tags []string) string {
	uhd := slices.Contains(tags, TagUHD)
	c := Picture(f)
	if c == Unknown {
		say := "ot looked at yet"
		if f != nil && f.From != "" {
			say = "ot known: the provider doesn't say"
		}
		if uhd {
			return "Labelled 4K, n" + say
		}
		return "N" + say
	}
	out := c.String()
	if uhd && c < UHD {
		out = "Labelled 4K, really " + out
	}
	switch {
	case f.DV > 0:
		out += " Dolby Vision"
	case f.Range == model.RangeHDR10:
		out += " HDR10"
	case f.Range == model.RangeHLG:
		out += " HDR (HLG)"
	}
	out += fmt.Sprintf(", %d by %d", f.Width, f.Height)
	if f.Interlace {
		out += " interlaced"
	}
	if f.Video != "" {
		out += ", " + VideoName(f.Video)
	}
	return out
}

// VideoName is a picture format as people write it.
func VideoName(codec string) string {
	switch codec {
	case "h264":
		return "H.264"
	case "hevc":
		return "HEVC"
	case "av1":
		return "AV1"
	}
	return loud(codec)
}

// SoundWords lists the sound: "5.1 Dolby Digital in English; stereo AAC in French".
func SoundWords(f *model.Facts, tags []string, name Namer) string {
	if f == nil || len(f.Audio) == 0 {
		if slices.Contains(tags, TagDubs) {
			return "Several languages, as labelled"
		}
		if f.Whole() {
			return "No sound"
		}
		return "Not looked at yet"
	}
	var out []string
	for _, a := range f.Audio {
		s := strings.TrimSpace(SoundName(a.Channels) + " " + loud(a.Codec))
		if a.Lang != "" {
			s += " in " + name(a.Lang)
		}
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	if n := len(out); n > 4 {
		out = append(out[:3], fmt.Sprintf("%d more", n-3))
	}
	if !f.Whole() && slices.Contains(tags, TagDubs) {
		out = append(out, "more languages, as labelled")
	}
	return capital(strings.Join(out, "; "))
}

// TextWords lists the subtitles, the language that is wanted first.
func TextWords(f *model.Facts, tags []string, w Wish, name Namer) string {
	if !f.Whole() {
		if slices.Contains(tags, TagSubs) {
			return "Several subtitles, as labelled"
		}
		return "Known once the file was opened"
	}
	var words, pictures []string
	for _, t := range f.Text {
		n := "one without a language"
		if t.Lang != "" {
			n = name(t.Lang)
		}
		if t.Forced && slices.Contains(words, n) {
			continue
		}
		if list := &words; t.Pictures {
			pictures = add(pictures, n)
		} else {
			*list = add(*list, n)
		}
	}
	first := func(list []string) []string {
		if i := slices.Index(list, name(w.Text)); w.Text != "" && i > 0 {
			list = slices.Insert(slices.Delete(list, i, i+1), 0, name(w.Text))
		}
		if n := len(list); n > 4 {
			list = append(list[:3:3], fmt.Sprintf("%d more", n-3))
		}
		return list
	}
	if e := f.Ear; e != nil && e.Shown != "" {
		words = add(words, name(e.Shown)+" in the picture")
	}
	switch {
	case len(words) == 0 && len(pictures) == 0:
		return "None"
	case len(words) == 0:
		return strings.Join(first(pictures), ", ") + ", stored as pictures, which cannot be shown here"
	case len(pictures) > 0:
		return strings.Join(first(words), ", ") + "; others stored as pictures"
	}
	return strings.Join(first(words), ", ")
}

func add(list []string, s string) []string {
	if slices.Contains(list, s) {
		return list
	}
	return append(list, s)
}

// SizeWords is "5.8 GB, 1 h 46 min, 6.4 Mbps".
func SizeWords(f *model.Facts) string {
	if f == nil {
		return ""
	}
	var out []string
	bytes, about := float64(f.Bytes), ""
	if bytes == 0 && f.Kbps > 0 && f.Seconds > 0 {
		bytes, about = float64(f.Kbps)*125*float64(f.Seconds), "about "
	}
	switch {
	case bytes >= 1e9:
		out = append(out, about+strconv.FormatFloat(bytes/1e9, 'f', 1, 64)+" GB")
	case bytes > 0:
		out = append(out, about+strconv.Itoa(int(math.Ceil(bytes/1e6)))+" MB")
	}
	if m := (f.Seconds + 30) / 60; m >= 60 {
		out = append(out, strings.TrimSuffix(fmt.Sprintf("%d h %d min", m/60, m%60), " 0 min"))
	} else if m > 0 {
		out = append(out, strconv.Itoa(m)+" min")
	}
	switch {
	case f.Kbps >= 10_000:
		out = append(out, strconv.Itoa((f.Kbps+500)/1000)+" Mbps")
	case f.Kbps >= 1000:
		out = append(out, strconv.FormatFloat(float64(f.Kbps)/1000, 'f', 1, 64)+" Mbps")
	case f.Kbps > 0:
		out = append(out, strconv.Itoa(f.Kbps)+" kbps")
	}
	return strings.Join(out, ", ")
}

func capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// HasText says whether a copy has subtitles in a language, or several as labelled.
func HasText(f *model.Facts, tags []string, lang string) bool { return has(f, tags, lang) <= 1 }
