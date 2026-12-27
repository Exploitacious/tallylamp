// Package text turns names as people and providers type them into the one form
// that keys, grouping and search compare: lower case, no accents, no
// punctuation, single spaces.
package text

import (
	_ "embed"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

//go:embed fold.txt
var foldData string

// folded maps a letter to its plain spelling. Low runes sit in an array: names
// are mostly Latin and this is the hottest loop of a rebuild.
var (
	foldedLow  [0x250]string
	foldedHigh = map[rune]string{}
)

func init() {
	for line := range strings.Lines(foldData) {
		line = strings.TrimSuffix(line, "\n")
		if line == "" || line[0] == '#' {
			continue
		}
		base, from, _ := strings.Cut(line, " ")
		for _, r := range from {
			if r < 0x250 {
				foldedLow[r] = base
			} else {
				foldedHigh[r] = base
			}
		}
	}
}

// Fold returns the comparable form of a name. "&" reads as "and", "+" as
// "plus" (AMC+ is not AMC), apostrophes vanish, dotted initials close up
// (S.W.A.T. is swat) and thousands separators go. Letters of other scripts are
// kept.
func Fold(s string) string {
	b := make([]byte, 0, len(s)+8)
	gap := false // a space is owed before the next letter
	put := func(p string) {
		if gap && len(b) > 0 {
			b = append(b, ' ')
		}
		gap = false
		b = append(b, p...)
	}
	for i := 0; i < len(s); {
		c := s[i]
		if c < utf8.RuneSelf {
			i++
			switch {
			case c >= 'a' && c <= 'z' || c >= '0' && c <= '9':
			case c >= 'A' && c <= 'Z':
				c += 'a' - 'A'
			case c == '\'' && elided(b, gap):
				gap = true
				continue
			case c == '\'' || c == '`' || c == '*':
				continue
			case c == '&':
				gap = true
				put("and")
				gap = true
				continue
			case c == '+':
				gap = true
				put("plus")
				gap = true
				continue
			case c == '.' && dotted(s, i-1):
				continue
			case c == ',' && thousands(s, i-1):
				continue
			case c == '$' && i > 1 && letter(s[i-2]) && i < len(s) && letter(s[i]):
				c = 's'
			default:
				gap = true
				continue
			}
			if gap {
				if len(b) > 0 {
					b = append(b, ' ')
				}
				gap = false
			}
			b = append(b, c)
			continue
		}
		r, n := utf8.DecodeRuneInString(s[i:])
		i += n
		switch {
		case r == '’' && elided(b, gap):
			gap = true
			continue
		case r == '’' || r == '‘' || r == 'ʼ' || r == '´' || r == 'ʻ':
			continue
		case r >= 0x300 && r <= 0x36f, r >= 0x64b && r <= 0x65f, r == 0x670, r == 0x640,
			r >= 0x200b && r <= 0x200f, r >= 0x202a && r <= 0x202e, r == 0xfeff, r == 0xad:
			continue // accents standing alone, Arabic vowel marks, invisible marks
		}
		r = unicode.ToLower(r)
		var f string
		if r < 0x250 {
			f = foldedLow[r]
		} else {
			f = foldedHigh[r]
		}
		switch {
		case f != "":
			put(f)
		case unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r):
			put("")
			b = utf8.AppendRune(b, r)
		default:
			gap = true
		}
	}
	return string(b)
}

func letter(c byte) bool { return c|0x20 >= 'a' && c|0x20 <= 'z' }
func digit(c byte) bool  { return c >= '0' && c <= '9' }

// elided reports whether an apostrophe stands for a dropped vowel before a new
// word, as in "l'été" and "d'une": those are two words. "O'Brien" and "don't" are
// one.
func elided(b []byte, gap bool) bool {
	if gap || len(b) == 0 || len(b) > 1 && b[len(b)-2] != ' ' {
		return false
	}
	switch b[len(b)-1] {
	case 'l', 'd', 'c', 'j', 'n', 's':
		return true
	}
	return false
}

// dotted reports whether the dot at i closes a single initial: "S.W.A.T".
func dotted(s string, i int) bool {
	if i < 1 || !letter(s[i-1]) || i > 1 && (letter(s[i-2]) || digit(s[i-2])) {
		return false
	}
	return i+1 < len(s) && letter(s[i+1]) && (i+2 == len(s) || !letter(s[i+2]) && s[i+2] < utf8.RuneSelf)
}

// thousands reports whether the comma at i separates thousands: "10,000".
func thousands(s string, i int) bool {
	return i > 0 && digit(s[i-1]) && i+3 < len(s) && digit(s[i+1]) && digit(s[i+2]) && digit(s[i+3]) &&
		(i+4 == len(s) || !digit(s[i+4]))
}

// maxSlug keeps keys short enough for a URL; a longer name is cut at a word and
// told apart by a hash of the whole.
const maxSlug = 96

// Slug joins the words of a folded name with hyphens.
func Slug(folded string) string {
	s := strings.ReplaceAll(folded, " ", "-")
	if len(s) <= maxSlug {
		return s
	}
	cut := strings.LastIndexByte(s[:maxSlug-8], '-')
	if cut < maxSlug/2 {
		cut = maxSlug - 8
		for !utf8.RuneStart(s[cut]) {
			cut--
		}
	}
	h := uint32(2166136261)
	for i := range len(s) {
		h = (h ^ uint32(s[i])) * 16777619
	}
	const hex = "0123456789abcdef"
	out := []byte(s[:cut+1])
	if out[cut] != '-' {
		out[cut] = '-'
	}
	for shift := 28; shift >= 0; shift -= 4 {
		out = append(out, hex[h>>shift&15])
	}
	return string(out)
}

// Glue removes the spaces of a folded name, so "tru tv" meets "trutv".
func Glue(folded string) string {
	if strings.IndexByte(folded, ' ') < 0 {
		return folded
	}
	return strings.ReplaceAll(folded, " ", "")
}

// Roman reads a folded word as a roman numeral from 2 to 39. Single letters are
// left alone: Malcolm X is not the tenth.
func Roman(w string) (int, bool) {
	if len(w) < 2 || len(w) > 7 {
		return 0, false
	}
	n, last := 0, 0
	for i := len(w) - 1; i >= 0; i-- {
		v := 0
		switch w[i] {
		case 'i':
			v = 1
		case 'v':
			v = 5
		case 'x':
			v = 10
		default:
			return 0, false
		}
		if v < last {
			n -= v
		} else {
			n += v
			last = v
		}
	}
	if n < 2 || n > 39 || roman(n) != w {
		return 0, false
	}
	return n, true
}

func roman(n int) string {
	ones := [...]string{"", "i", "ii", "iii", "iv", "v", "vi", "vii", "viii", "ix"}
	return strings.Repeat("x", n/10) + ones[n%10]
}

// articles are the words people leave out when they type a name.
var articles = map[string]bool{
	"the": true, "a": true, "an": true, "le": true, "la": true, "les": true, "l": true, "un": true, "une": true,
	"der": true, "die": true, "das": true, "ein": true, "eine": true, "el": true, "los": true, "las": true,
	"una": true, "il": true, "lo": true, "gli": true, "i": true, "o": true, "os": true, "as": true, "um": true, "uma": true,
	"d": true, "de": true, "het": true, "een": true, "and": true, "at": true, "vs": true, "of": true,
}

// Article reports whether a folded word carries no weight in a name.
func Article(w string) bool { return articles[w] }

// Length is how long something is, in the words people read, rounded to nothing below a
// minute: "46 minutes", "2 hours", "1 hour 46 minutes".
func Length(minutes int) string {
	h, m := minutes/60, minutes%60
	unit := func(n int, what string) string {
		if n == 1 {
			return "1 " + what
		}
		return strconv.Itoa(n) + " " + what + "s"
	}
	switch {
	case h == 0:
		return unit(m, "minute")
	case m == 0:
		return unit(h, "hour")
	}
	return unit(h, "hour") + " " + unit(m, "minute")
}
