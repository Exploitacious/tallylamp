// Package ear says what a few places of a film tell about it, once they were listened to and looked
// at: which language is spoken, and whether subtitles are burned into the picture. All of it is pure.
// internal/film takes the places out, internal/recognize runs the programs over them, and
// internal/app puts the two together at night.
package ear

import (
	"slices"
	"strings"
	"unicode"

	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// The rules, in one place: they are tuned on labelled samples.
const (
	Clear        = 0.8 // a window that gives a language this much heard it
	Against      = 0.5 // one that gives the other side (theirs against not theirs) this much speaks against it
	Twice        = 2   // windows that must hear a language of theirs in a film made in another: one may be a scene
	Often        = 3   // windows of all Places that must hear another language before it may count against a film
	Looked       = 10  // pictures of the fifteen or so of a window that make it looked at
	Share        = 0.2 // of what its family of languages got: with less, the made one is not named for the family
	CommonWords  = 4   // different very common English words,
	CommonFrames = 2   // in this many pictures that do not say the same, are English subtitles
	OtherWords   = 2   // different words of three letters or more say that something is written there
	First        = 2   // places taken at first
	Bright       = 200 // of 255: only what is brighter than this in a picture is read, as subtitles are
	Confidence   = 70  // of 100: a word that the reader is less sure of does not count
)

// Places are where a film is listened to, as shares of its running time: First of them at first,
// and then the others while the answer is unclear. After the last it stays unknown.
var Places = []float64{0.20, 0.35, 0.50, 0.65}

// noise is what the model typically answers to music and noise. It never decides anything.
var noise = map[string]bool{"nn": true, "la": true, "jw": true, "haw": true}

// families are languages the model confuses, which count as one.
var families = [][]string{
	{"es", "gl", "ca"},
	{"no", "nn", "da"}, // nn is also noise, and does not count
	{"sh", "sr", "hr", "bs"},
	{"zh", "yue"},
	{"hi", "ur"},
	{"id", "ms"},
	{"cs", "sk"},
}

// common are very common words of English subtitles that are not also common words of the
// languages whose subtitles could be read as English ones: "is", "in", "was", "of", "for" and their
// like are left out.
var common = set(`the you and that this what your have are not with they it's don't i'm you're can't that's what's
	we're he's she's let's there's i'll didn't doesn't isn't won't just know here there how why who when where him
	them our think like good right about would could should been did does has from his she but it my be yes get
	now out if going gonna yeah okay thank thanks please something anything never`)

func set(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

// Word is one that was read in a picture, and how sure the reader is of it, of 100.
type Word struct {
	Text string
	Sure float64
}

// Window is what one place gave.
type Window struct {
	Langs map[string]float64 // how likely each language is, by the recognizer's codes; none: nothing to hear
	Words [][]Word           // of each picture that was looked at, the words that were read in it
	Dim   bool               // pictures whose bright parts may not be bright (HDR): finding nothing in them says nothing
}

// Judge says what the windows show. made is the language the film was made in ("" when nobody
// knows), and theirs are the household's languages.
func Judge(ws []Window, made string, theirs []string) model.Ear {
	var e model.Ear
	e.Heard, _, e.Sure = heard(ws, made, theirs)
	e.Shown, e.Text = read(ws)
	return e
}

// Enough says whether more places would not change what comes of it.
func Enough(ws []Window, made string, theirs []string) bool {
	switch {
	case len(ws) >= len(Places):
		return true
	case len(ws) < First:
		return false
	}
	lang, times, _ := heard(ws, made, theirs)
	shown, _ := read(ws)
	switch {
	case copies.Understood(shown, theirs): // they can follow it, whatever is spoken
		return true
	case lang == "":
		return false
	case copies.Understood(lang, theirs):
		// In a film made in another language, one place in theirs may be a scene, not a dub.
		return times >= Twice || copies.Understood(made, theirs)
	case !copies.Understood("en", theirs):
		return true // only English is read, so the ear never says no to this household
	}
	// Another language: a film that speaks two may have English in the places not listened to yet.
	return false
}

// members are the languages that count as one with a language, itself among them.
func members(code string) []string {
	for _, f := range families {
		if slices.Contains(f, code) {
			return f
		}
	}
	return []string{code}
}

// family is the group a language counts with: the first of its members.
func family(code string) string { return members(code)[0] }

// heard is the language of the windows, "" when they do not agree or say nothing clear; how many
// of them heard it clearly; and whether enough of those were looked at too: Twice for a
// language of theirs, Often for another, which may hide the film from them.
func heard(ws []Window, made string, theirs []string) (string, int, bool) {
	sums := make([]map[string]float64, len(ws)) // by family
	got := map[string]float64{}                 // by language, over all windows
	for i, w := range ws {
		sums[i] = map[string]float64{}
		for code, p := range w.Langs {
			if code = strings.ToLower(code); noise[code] {
				continue
			}
			if code = text.Lang(code); code != "" {
				sums[i][family(code)] += p
				got[code] += p
			}
		}
	}
	// A family is theirs when any of it is, and then goes by the one of theirs that was heard
	// most. Otherwise it goes by the language the film was made in, where the model gave that a
	// real share. Spanish stands for its neighbors, which the model hears in it; of the others
	// the likeliest does.
	understood := func(code string) bool { return copies.Understood(code, theirs) }
	mine := func(f string) bool { return slices.ContainsFunc(members(f), understood) }
	name := func(f string) string {
		most := func(of []string) (best string) {
			for _, code := range of {
				if best == "" || got[code] > got[best] || got[code] == got[best] && code == made {
					best = code
				}
			}
			return best
		}
		all := members(f)
		if mine(f) {
			return most(slices.DeleteFunc(slices.Clone(all), func(code string) bool { return !understood(code) }))
		}
		total := 0.0
		for _, code := range all {
			total += got[code]
		}
		switch {
		case made != "" && family(made) == f && got[made] >= Share*total:
			return made
		case f == "es":
			return f
		}
		return most(all)
	}
	against := func(f string, but int) bool {
		for i, w := range sums {
			other := 0.0
			for g, p := range w {
				if mine(g) != mine(f) {
					other += p
				}
			}
			if i != but && other >= Against {
				return true
			}
		}
		return false
	}
	type found struct {
		family        string
		times, looked int
		sum           float64
	}
	by := map[string]*found{}
	for i, w := range sums {
		for f, p := range w {
			if p < Clear || against(f, i) {
				continue
			}
			x := by[f]
			if x == nil {
				x = &found{family: f}
				by[f] = x
			}
			x.times++
			x.sum += p
			if !ws[i].Dim && len(ws[i].Words) >= Looked {
				x.looked++
			}
		}
	}
	var best *found
	better := func(a, b *found) bool {
		am, bm := made != "" && family(made) == a.family, made != "" && family(made) == b.family
		switch {
		case am != bm:
			return am
		case a.times != b.times:
			return a.times > b.times
		case a.sum != b.sum:
			return a.sum > b.sum
		}
		return a.family < b.family
	}
	for _, x := range by {
		if best == nil || better(x, best) {
			best = x
		}
	}
	if best == nil {
		return "", 0, false
	}
	enough := Often
	if mine(best.family) {
		enough = Twice
	}
	return name(best.family), best.times, best.looked >= enough
}

// read says whether English subtitles are burned into the pictures, and otherwise whether
// anything else is written there.
func read(ws []Window) (shown string, other bool) {
	english, all := map[string]bool{}, map[string]bool{}
	var lines []map[string]bool // the common words of pictures, none of them a part of another's
	for _, w := range ws {
		for _, picture := range w.Words {
			here := map[string]bool{}
			for _, seen := range picture {
				if seen.Sure <= Confidence {
					continue
				}
				word := plain(seen.Text)
				if common[word] {
					english[word], here[word] = true, true
				}
				if len([]rune(word)) >= 3 {
					all[word] = true
				}
			}
			if len(here) > 0 {
				lines = line(lines, here)
			}
		}
	}
	// Subtitles change from picture to picture. A banner stands in every one, whole or read in
	// part, and is one line however often.
	if len(english) >= CommonWords && len(lines) >= CommonFrames {
		return "en", false
	}
	return "", len(all) >= OtherWords || len(english) >= OtherWords
}

// line adds the words of one picture to the lines, unless a line has them all; it replaces the
// lines that are a part of it.
func line(lines []map[string]bool, words map[string]bool) []map[string]bool {
	within := func(a, b map[string]bool) bool {
		for w := range a {
			if !b[w] {
				return false
			}
		}
		return true
	}
	if slices.ContainsFunc(lines, func(l map[string]bool) bool { return within(words, l) }) {
		return lines
	}
	return append(slices.DeleteFunc(lines, func(l map[string]bool) bool { return within(l, words) }), words)
}

// plain is a word as it is compared: small letters, without what stands around it; "" for what is
// not a word.
func plain(s string) string {
	s = strings.ToLower(strings.ReplaceAll(s, "’", "'"))
	s = strings.TrimFunc(s, func(r rune) bool { return !unicode.IsLetter(r) })
	if strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && r != '\'' }) {
		return ""
	}
	return s
}
