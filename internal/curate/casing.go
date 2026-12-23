package curate

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Exploitacious/tallylamp/internal/text"
)

// proper puts a shouted name in ordinary case: "SAINT MARY'S OF THE WOODS"
// becomes "Saint Mary's of the Woods", CNN stays CNN. Names that already use
// lower case are left as written, apart from words with a known spelling.
func (r *ruleset) proper(s string) string {
	upper, lower := 0, 0
	odd := false // a capital inside a word: "BeIN"
	inside := false
	for _, c := range s {
		if unicode.IsUpper(c) {
			upper++
			odd = odd || inside
		} else if unicode.IsLower(c) {
			lower++
		}
		inside = unicode.IsLetter(c)
	}
	loud := upper > 0 && upper*2 > lower*3
	if !loud && !odd {
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + 4)
	start := true // the next word opens the name or a part of it
	for i := 0; i < len(s); {
		c, n := utf8.DecodeRuneInString(s[i:])
		if !wordRune(c) {
			b.WriteString(s[i : i+n])
			if c == ':' || c == '(' || c == '–' || c == '|' || c == '/' || c == '"' || c == '-' && i > 0 && s[i-1] == ' ' {
				start = true
			}
			i += n
			continue
		}
		j := i
		for j < len(s) {
			c, n := utf8.DecodeRuneInString(s[j:])
			if !wordRune(c) && !((c == '\'' || c == '’') && j+n < len(s) && wordAt(s[j+n:])) {
				// "A&M" and "R&B" are one word in capitals.
				if c == '&' && j-i == 1 && j+2 <= len(s) && letterAt(s, j+1) && (j+2 == len(s) || !wordAt(s[j+2:])) {
					b.WriteString(strings.ToUpper(s[i : j+2]))
					i, j = j+2, -1
				}
				break
			}
			j += n
		}
		if j < 0 {
			start = false
			continue
		}
		last := strings.IndexFunc(s[j:], wordRune) < 0
		word := s[i:j]
		switch {
		case j-i == 2 && i > 0 && s[i-1] == '(' && j < len(s) && s[j] == ')':
			b.WriteString(word) // a state: Miami (OH)
		case i > 0 && s[i-1] == '-':
			b.WriteString(r.properWord(word, loud, true, last)) // "On-Demand", not "on-Demand"
		case j < len(s) && s[j] == '-':
			b.WriteString(r.properWord(word, loud, true, last))
		case j-i == 1 && i >= 2 && s[i-1] == ' ' && (i == 2 || s[i-3] == ' '):
			b.WriteString(word) // "S W A T"
		default:
			b.WriteString(r.properWord(word, loud, start, last))
		}
		start = false
		i = j
	}
	return b.String()
}

func letterAt(s string, i int) bool { return i < len(s) && (s[i]|0x20) >= 'a' && (s[i]|0x20) <= 'z' }
func wordRune(c rune) bool          { return unicode.IsLetter(c) || unicode.IsDigit(c) || unicode.IsMark(c) }
func wordAt(s string) bool          { c, _ := utf8.DecodeRuneInString(s); return wordRune(c) }

func (r *ruleset) properWord(w string, loud, first, last bool) string {
	low := strings.ToLower(w)
	if sp, ok := r.spelled[low]; ok && (loud || strings.IndexFunc(w[1:], unicode.IsUpper) >= 0) {
		return sp // in a quiet name only odd words are touched: BeIN is mended, "Us" is not
	}
	if !loud || strings.ToUpper(w) != w {
		return w
	}
	if low == "la" && last && !first {
		return "LA"
	}
	if r.small[low] && !first && !last {
		return low
	}
	if len(w) == 1 {
		return w
	}
	if w[0] >= '0' && w[0] <= '9' {
		i := 0
		for i < len(w) && w[i] >= '0' && w[i] <= '9' {
			i++
		}
		switch strings.ToLower(w[i:]) {
		case "st", "nd", "rd", "th", "s", "ers", "'s", "’s":
			return w[:i] + strings.ToLower(w[i:])
		}
		return w
	}
	if n, ok := text.Roman(low); ok && n > 1 {
		return w
	}
	// Without a vowel it is an abbreviation or a call sign.
	if len(w) <= 5 && !strings.ContainsAny(low, "aeiouy'’") && isASCII(w) {
		return w
	}
	i := strings.IndexAny(low, "'’")
	if i > 1 { // "RUPAUL'S"
		if sp, ok := r.spelled[low[:i]]; ok {
			return sp + low[i:]
		}
	}
	if i == 1 && low[0] != 'y' && len(low) > 3 {
		_, n := utf8.DecodeRuneInString(w[1:])
		return w[:1+n] + title(low[1+n:])
	}
	if strings.HasPrefix(low, "mc") && len(low) > 4 && !strings.ContainsAny(low[2:3], "aeiouy") {
		return "Mc" + title(low[2:])
	}
	return title(low)
}

func title(low string) string {
	c, n := utf8.DecodeRuneInString(low)
	return string(unicode.ToTitle(c)) + low[n:]
}

func isASCII(s string) bool {
	for i := range len(s) {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// mend corrects known misspellings word by word, keeping the case of the name.
func (r *ruleset) mend(s string) string {
	words := strings.Fields(s)
	changed := false
	for i := 0; i < len(words); i++ {
		f := text.Fold(words[i])
		first, _, _ := strings.Cut(f, " ")
		for _, fix := range r.fixes[first] {
			from, to, _ := strings.Cut(fix, "|")
			got, n := f, 1
			for len(got) < len(from) && i+n < len(words) {
				got += " " + text.Fold(words[i+n])
				n++
			}
			if got != from {
				continue
			}
			switch {
			case strings.ToUpper(words[i]) == words[i]:
				to = strings.ToUpper(to)
			case strings.ToLower(words[i]) != words[i]:
				to = title(to)
			}
			words = append(words[:i+1], words[i+n:]...)
			words[i] = to
			changed = true
			break
		}
	}
	if !changed {
		return strings.TrimSpace(s)
	}
	return strings.Join(words, " ")
}
