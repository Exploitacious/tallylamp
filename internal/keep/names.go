package keep

import (
	"regexp"
	"slices"
	"strings"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// This file compares names of shows and of people the way somebody means them. A person
// writes "daily show with john stewart", one guide "The Daily Show", another "The Daily
// Show With Jon Stewart (New)". "The Daily Show: Ears Edition" is something else.

// show is the title of a program taken apart.
type show struct {
	whole string // all of it, folded and without spaces
	base  string // without a year, an article or who presents it
	year  string
	with  string // who presents it, as written: "John Stewart"
}

var (
	// markBefore and markAfter are what guides glue onto a title.
	markBefore = regexp.MustCompile(`(?i)^\s*(?:new|live|premiere|repeat)\s*[:|]\s*|^\s*\[(?:new|live)\]\s*`)
	markAfter  = regexp.MustCompile(`(?i)\s*[(\[](?:new|live|r|repeat|premiere|hd|us|usa|uk|ca|au)[)\]]\s*$|\s+-\s+(?:new|live)\s*$`)
	yearAfter  = regexp.MustCompile(`\s*(?:[(\[]((?:19|20)\d\d)[)\]]|\s((?:19|20)\d\d))\s*$`)
	presents   = regexp.MustCompile(`(?i)^(.+?),?\s+(?:with|starring|hosted by|presented by)\s+(\S.*)$`)
)

// notPeople are words that follow "with" in a name that ends with something else than
// people: Dancing with the Stars, At Home with My Family.
var notPeople = map[string]bool{"the": true, "a": true, "an": true, "my": true, "your": true, "our": true, "his": true, "her": true, "their": true, "its": true,
	"no": true, "all": true, "some": true, "me": true, "you": true, "us": true, "them": true, "love": true}

// Unmarked is a title without what the guide glued onto it.
func Unmarked(title string) string {
	for {
		t := markAfter.ReplaceAllString(markBefore.ReplaceAllString(title, ""), "")
		if t == title || text.Fold(t) == "" {
			return strings.TrimSpace(title)
		}
		title = t
	}
}

func showOf(title string) show {
	s := Unmarked(title)
	out := show{whole: glued(s)}
	if m := yearAfter.FindStringSubmatchIndex(s); m != nil && text.Fold(s[:m[0]]) != "" {
		out.year = strings.Trim(s[m[0]:], "()[] \t")
		s = s[:m[0]]
	}
	out.base = glued(s)
	if m := presents.FindStringSubmatch(s); m != nil {
		front, who := strings.Fields(unarticled(text.Fold(m[1]))), strings.Fields(text.Fold(m[2]))
		// "Today with Hoda and Jenna" is not "Today": a name of one word needs what follows it.
		if len(front) >= 2 && len(who) >= 2 && len(who) <= 8 && !notPeople[who[0]] {
			out.base, out.with = strings.Join(front, ""), strings.TrimSpace(m[2])
		}
	}
	return out
}

func glued(s string) string { return text.Glue(unarticled(text.Fold(s))) }

func unarticled(folded string) string {
	for _, a := range []string{"the ", "a ", "an "} {
		if rest, ok := strings.CutPrefix(folded, a); ok && rest != "" {
			return rest
		}
	}
	return strings.TrimSuffix(folded, " the") // "Daily Show, The"
}

func (a show) is(b show) bool {
	switch {
	case a.whole == b.whole:
		return a.whole != ""
	case a.year != "" && b.year != "" && a.year != b.year:
		return false
	}
	return a.base != "" && a.base == b.base
}

func sameTitle(a, b string) bool { return a == b || showOf(a).is(showOf(b)) }

// SameShow reports whether two titles mean one show.
func SameShow(a, b string) bool { return sameTitle(a, b) }

// Presented splits what somebody typed into the name of a show and who presents it: "Daily Show
// with John Stewart" is "Daily Show" and "John Stewart".
func Presented(title string) (name, who string) {
	who = showOf(title).with
	if who == "" {
		return strings.TrimSpace(title), ""
	}
	return strings.TrimSpace(presents.FindStringSubmatch(title)[1]), who
}

// ---- who and what a program names ----

// names reports whether a program tells of any of these: people, teams, words.
func names(p model.Program, wanted []string) bool {
	fields := [4][]string{}
	for i, s := range []string{p.Title, p.Sub, p.Desc, p.Cast} {
		fields[i] = strings.Fields(text.Fold(s))
	}
	return slices.ContainsFunc(wanted, func(w string) bool {
		want := strings.Fields(text.Fold(w))
		return slices.ContainsFunc(fields[:], func(in []string) bool { return tells(in, want) })
	})
}

// tells finds words in a row. A name of several words may be spelled a letter differently,
// John for Jon, as long as its longest word is right.
func tells(in, want []string) bool {
	if len(want) == 0 {
		return false
	}
	longest := 0
	for i, w := range want {
		if len(w) > len(want[longest]) {
			longest = i
		}
	}
next:
	for at := 0; at+len(want) <= len(in); at++ {
		for i, w := range want {
			if have := in[at+i]; have != w && (len(want) == 1 || i == longest || !nearly(have, w)) {
				continue next
			}
		}
		return true
	}
	return false
}

// nearly: one letter more, fewer or different, in a word of four letters or more.
func nearly(a, b string) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	if len(b) < 4 || len(b)-len(a) > 1 {
		return false
	}
	i := 0
	for i < len(a) && a[i] == b[i] {
		i++
	}
	if len(a) == len(b) {
		return a[i+1:] == b[i+1:]
	}
	return a[i:] == b[i+1:]
}
