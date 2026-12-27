package copies

import (
	"slices"
	"strings"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// Grasp is how well somebody can follow a film or show, by the best copy it has for them.
type Grasp uint8

// The worst first, except that a guess is better than a no.
const (
	Lost     Grasp = iota // the file was read: another language is spoken in it, and there are no subtitles for them
	Doubtful              // it was made in another language, and nothing says dubbed or subtitled. Every third one is
	Unsure                // nobody knows anything
	Readable              // subtitles they can read
	Heard                 // spoken in a language of theirs, as made or dubbed
)

// Speech is what somebody gets of a film or show.
type Speech struct {
	Grasp
	Lang string // what is spoken in it: what it was made in, or for one that was dubbed what it is dubbed in; "" when nobody knows
	Made string // what it was made in, as far as anybody knows
	Text string // the language of theirs that the subtitles are in
	// ByEar says that nothing names the language: the house listened to the file. Burned, that the
	// subtitles are part of the picture.
	ByEar, Burned bool
}

// Foreign says that something else is spoken in it than what this person understands.
func (s Speech) Foreign() bool { return s.Grasp != Heard && s.Lang != "" }

// Follow says how well somebody can follow a title, over the copies in their languages and those
// without one; facts is what is known of a copy, nil for nothing. What the header of a file says
// beats its label. A label "EN" by itself only says that English speakers may like it: such a copy
// has one sound track, in the language the title was made in. One in any other language is mostly
// dubbed in it, but nobody says so. Where the header names no language, what the house heard in the
// file and saw in its picture counts too (model.Ear).
func Follow(t *model.Title, facts func(*model.Copy) *model.Facts, langs []string) Speech {
	best := Speech{Grasp: Lost, Made: t.Orig, Lang: t.Orig}
	home := Understood(t.Orig, langs)
	mine := false
	for i := range t.Copies {
		c := &t.Copies[i]
		f := facts(c)
		theirs := Understood(c.Lang, langs)
		if c.Lang != "" && !theirs && !(home && c.Lang == "en") && !hears(f, langs) && subtitled(c.Tags, langs) == "" && !reads(f, langs) {
			continue
		}
		if s := follow(c, f, t.Orig, langs, theirs); !mine || s.Grasp > best.Grasp {
			best = s
		}
		if mine = true; best.Grasp == Heard {
			break
		}
	}
	switch {
	case len(langs) == 0:
		best.Grasp = Unsure // nothing is foreign to somebody whose languages nobody knows
	case !mine && t.Orig == "" && len(t.Copies) > 0: // only in languages that are not theirs
		best.Lang = t.Copies[0].Lang
	}
	if home && best.Grasp <= Doubtful {
		best.Grasp, best.Lang, best.ByEar = Unsure, "", false
	}
	return best
}

func follow(c *model.Copy, f *model.Facts, made string, langs []string, theirs bool) Speech {
	s := Speech{Made: made, Lang: made}
	heard, unnamed := "", false
	if f != nil {
		for _, a := range f.Audio {
			switch {
			case a.Lang == "":
				unnamed = true
			case Understood(a.Lang, langs):
				s.Grasp, s.Lang = Heard, a.Lang
				return s
			case heard == "":
				heard = a.Lang
			}
		}
	}
	whole := f.Whole()
	if whole && heard != "" && !unnamed {
		s.Lang = heard
		s.Grasp, s.Text = words(f, langs)
		return s
	}
	var e model.Ear // nothing, unless the file was listened to
	if whole && f.Ear != nil {
		e = *f.Ear
	}
	if Understood(e.Heard, langs) {
		s.Grasp, s.Lang, s.ByEar = Heard, e.Heard, true
		return s
	}
	// Another language that was heard clearly beats what a label promises and what is assumed.
	switch {
	case theirs && !e.Sure && promised(c.Lang, c.Tags):
		s.Grasp, s.Lang = Heard, c.Lang
		return s
	case !e.Sure && Understood(made, langs) && (c.Lang == "" || theirs || c.Lang == "en"):
		s.Grasp = Heard
		return s
	}
	switch {
	case heard != "":
		s.Lang = heard
	case e.Heard != "":
		s.Lang, s.ByEar = e.Heard, true
	}
	if whole {
		if s.Grasp, s.Text = words(f, langs); s.Grasp == Readable {
			return s
		}
		if got := burned(f, langs); got != "" {
			s.Grasp, s.Text, s.Burned = Readable, got, true
			return s
		}
		// The ear says no only when there is one sound track, no subtitle that could be theirs and
		// nothing written in the picture. It reads English only, so it says no only to those who do.
		if s.Grasp == Lost && e.Sure && !e.Text && e.Shown == "" && len(f.Audio) == 1 && Understood("en", langs) {
			return s
		}
		s.Grasp = max(s.Grasp, Doubtful) // its sound has no name: it may well be dubbed
	} else if s.Text = subtitled(c.Tags, langs); s.Text != "" {
		s.Grasp = Readable
		return s
	}
	switch {
	case s.Lang == "":
		s.Grasp = Unsure
	case heard == "" && e.Heard == "" && theirs && c.Lang != "en":
		s.Grasp, s.Lang = Unsure, "" // most likely dubbed
	case s.Grasp == Lost:
		s.Grasp = Doubtful // the provider knows the first sound of a file and never its subtitles
	}
	return s
}

// promised says that the name of a copy promises sound in the language it is labelled with.
func promised(lang string, tags []string) bool {
	return slices.ContainsFunc(tags, func(t string) bool {
		return t == "Dubbed" || t == TagDubs || t == "Two languages" || t == text.LangName(lang)+" audio"
	})
}

// Nameless says that a file's header was read and names no language for any of its sound.
func Nameless(f *model.Facts) bool {
	return f.Whole() && len(f.Audio) > 0 && !slices.ContainsFunc(f.Audio, func(a model.Sound) bool { return a.Lang != "" })
}

// words says whether the subtitles in a file are for them. Those stored as pictures cannot be
// shown; of one without a language nobody knows.
func words(f *model.Facts, langs []string) (Grasp, string) {
	out := Lost
	for _, t := range f.Text {
		switch {
		case t.Pictures || t.Forced:
		case Understood(t.Lang, langs):
			return Readable, t.Lang
		case t.Lang == "":
			out = Unsure
		}
	}
	return out, ""
}

// subtitled is the language of theirs in which a label promises subtitles. One that names a
// language means that one; "several" has the first of theirs in it.
func subtitled(tags, langs []string) string {
	named := false
	for _, t := range tags {
		name, ok := strings.CutSuffix(t, " subs")
		if !ok {
			continue
		}
		named = true
		for _, l := range langs {
			if text.LangName(l) == name {
				return l
			}
		}
	}
	if !named && len(langs) > 0 && slices.Contains(tags, TagSubs) {
		return langs[0]
	}
	return ""
}

func hears(f *model.Facts, langs []string) bool {
	return f != nil && (slices.ContainsFunc(f.Audio, func(a model.Sound) bool { return Understood(a.Lang, langs) }) ||
		f.Ear != nil && Understood(f.Ear.Heard, langs))
}

func reads(f *model.Facts, langs []string) bool {
	if !f.Whole() {
		return false
	}
	g, _ := words(f, langs)
	return g == Readable || burned(f, langs) != ""
}

// burned is the language of theirs that was seen in subtitles burned into the picture.
func burned(f *model.Facts, langs []string) string {
	if f == nil || f.Ear == nil || !Understood(f.Ear.Shown, langs) {
		return ""
	}
	return f.Ear.Shown
}

// Tongues are the languages a title is listed under: those of its labels, and the one it was made in
// when a copy is called English or nothing at all. A label "FR" on a film from Hollywood means that
// it was dubbed, so that one is not listed as English.
func Tongues(t *model.Title) []string {
	if t.Orig == "" || slices.Contains(t.Langs, t.Orig) || len(t.Langs) > 0 && !slices.Contains(t.Langs, "en") {
		return t.Langs
	}
	return append(slices.Clip(t.Langs), t.Orig)
}

// Understood reports whether a language is one of these. Who understands Croatian understands
// Serbian, and the lists call both Serbo-Croatian.
func Understood(lang string, langs []string) bool {
	return lang != "" && slices.ContainsFunc(langs, func(l string) bool { return l == lang || slav(l) && slav(lang) })
}

func slav(l string) bool { return l == "sh" || l == "sr" || l == "hr" || l == "bs" }

// Say puts it in a sentence for the title's page; "" for what was made in a language of theirs, and
// for what nobody knows.
func (s Speech) Say(langs []string, name Namer) string {
	if len(langs) == 0 || Understood(s.Made, langs) {
		return ""
	}
	by := ""
	if s.ByEar {
		by = ", judging by the audio"
	}
	if s.Grasp == Heard {
		if s.Made == "" || s.Lang == s.Made {
			return "" // nothing was dubbed
		}
		return name(s.Made) + ", dubbed in " + name(s.Lang) + by
	}
	theirs := ""
	if s.Grasp == Readable {
		theirs = name(s.Text) + " subtitles"
		if s.Burned {
			theirs += " built into the video"
		}
	}
	switch {
	case s.Lang == "":
		if s.Burned {
			return theirs
		}
		return ""
	case s.Grasp == Readable && s.ByEar:
		return name(s.Lang) + by + ", with " + theirs
	case s.Grasp == Readable:
		return name(s.Lang) + " with " + theirs
	case s.Grasp == Lost && s.ByEar:
		return name(s.Lang) + by + ". No " + name(langs[0]) + " audio, and no subtitles seen in the video"
	case s.Grasp == Lost:
		return name(s.Lang) + ". No " + name(langs[0]) + " audio or subtitles"
	case s.Grasp == Doubtful:
		return name(s.Lang) + by + ". It's not known whether it has " + name(langs[0]) + " audio or subtitles"
	}
	return name(s.Lang) + by
}
