package curate

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// shelf is one film or show category, read once.
type shelf struct {
	lang        string
	over        bool // the category knows the language better than the title's code
	genres      []string
	collections []int // into ruleset.collections
	ranked      bool  // every name begins with its place in a list: "64 - Name"
	uhd         bool
	adult       bool
}

func (r *ruleset) readShelves(cats []model.RawCategory) map[string]*shelf {
	out := make(map[string]*shelf, len(cats))
	for _, c := range cats {
		s := &shelf{}
		name := text.Fold(c.Name)
		for _, lead := range [...]string{"vod ", "srs ", "series ", "movies ", "films "} {
			if rest, ok := strings.CutPrefix(name, lead); ok {
				name = rest
				break
			}
		}
		code, topic, _ := strings.Cut(name, " ")
		if p, ok := r.prefixes[strings.ToUpper(code)]; ok && p.title != "" {
			s.lang, name = p.title, topic
		}
		for _, l := range r.langs {
			if hasPhrase(name, l.words) && (s.lang == "" || l.over) {
				s.lang, s.over = l.lang, l.over
				break
			}
		}
		s.genres = r.genresIn(name)
		for i, k := range r.collections {
			if hasPhrase(name, k.words) {
				s.collections = append(s.collections, i)
				s.ranked = s.ranked || k.ranked
			}
		}
		s.uhd = hasPhrase(name, "4k")
		s.adult = adultWords(name)
		out[c.ID] = s
	}
	return out
}

// findRanked marks the categories that number their films, whatever they are called:
// ten or more with a place in front, and nine of ten of all. One film that begins with a
// number ("300 - Rise of an Empire") keeps it.
func findRanked(shelves map[string]*shelf, films []model.RawFilm) {
	type tally struct{ numbered, all int }
	n := map[string]*tally{}
	for i := range films {
		numbered, _ := leadNumber(tidy(films[i].Name))
		for _, id := range films[i].CategoryIDs {
			t := n[id]
			if t == nil {
				t = &tally{}
				n[id] = t
			}
			t.all++
			if numbered > 0 {
				t.numbered++
			}
		}
	}
	for id, t := range n {
		if s := shelves[id]; s != nil && t.numbered >= 10 && t.numbered*10 >= t.all*9 {
			s.ranked = true
		}
	}
}

// CategoryLanguages says which language each film or show category holds, for
// reading a household's own first. A category whose name does not tell is left out.
func CategoryLanguages(cats []model.RawCategory) map[string]string {
	out := map[string]string{}
	for id, s := range rules().readShelves(cats) {
		if s.lang != "" {
			out[id] = s.lang
		}
	}
	return out
}

// genresIn finds every genre named in folded words, longest names first.
func (r *ruleset) genresIn(f string) []string {
	var out []string
	w := strings.Fields(f)
	for i := 0; i < len(w); {
		n := min(r.genreMax, len(w)-i)
		for ; n > 0; n-- {
			if g := r.genres[strings.Join(w[i:i+n], " ")]; g != "" {
				if !slices.Contains(out, g) {
					out = append(out, g)
				}
				break
			}
		}
		i += max(n, 1)
	}
	return out
}

// titleName is a film or show name taken apart.
type titleName struct {
	name  string
	other string // the same name in another script: "Afra - افرا"
	fold  string
	glue  string // identity: folded, numerals as digits, no spaces
	year  int
	lang  string
	rank  int // place in a ranked list
	tags  []string
	subs  bool
	audio bool
	dub   bool
	uhd   bool
	cam   bool
	low   bool
	adult bool
	dated bool // the name itself carries its year: "Grand Final 2019"
}

// readTitle takes a provider's name apart: "EN - The Godfather [MULTI-SUB] - 1972".
// year is the row's own year, which outranks the one in the name.
func (r *ruleset) readTitle(raw string, year int, sh *shelf, show bool) titleName {
	t := titleName{year: year, lang: sh.lang, uhd: sh.uhd, adult: sh.adult}
	s := tidy(raw)
	if sh.ranked {
		if n, rest := leadNumber(s); n > 0 {
			t.rank, s = n, rest
		}
	}
	if lang, rest, ok := r.titleCode(s, sh); ok {
		s = rest
		if !sh.over {
			t.lang = lang
		}
	}
	// "IN - TELUGU - Name", "TELUGU -Name"
	if i := strings.IndexByte(s, '-'); i > 0 && i < 12 {
		w := strings.TrimSpace(s[:i])
		for j := range r.langs {
			if l := &r.langs[j]; l.over && strings.EqualFold(w, l.words) {
				t.lang, s = l.lang, strings.TrimSpace(s[i+1:])
				break
			}
		}
	}
	s = r.titleTags(&t, s)
	s = trimYear(s, &t)
	s = r.looseTags(&t, s)
	s = trimYear(s, &t)
	if show {
		for _, end := range [...]string{" Season 1", " season 1", " S01"} {
			s = strings.TrimSuffix(s, end)
		}
	}
	if strings.IndexByte(s, ' ') < 0 && strings.Count(s, ".") > 1 {
		s = strings.Join(strings.FieldsFunc(s, func(c rune) bool { return c == '.' || c == '_' }), " ")
		s = strings.ReplaceAll(s, " - ", ": ")
	}
	s = strings.Trim(s, " -–—|,=:_")
	if s == "" {
		s = strings.TrimSpace(raw)
	}
	s, t.other = splitScripts(s)
	t.name = r.proper(s)
	if t.name == "" { // a row without a name still has to be called something in a sentence
		t.name = "Untitled"
	}
	t.fold = text.Fold(t.name)
	t.glue = titleGlue(t.fold)
	if t.glue == "" { // a name of symbols alone
		t.fold = text.Fold(raw)
		t.glue = text.Glue(t.fold)
		if t.glue == "" {
			t.fold = "untitled"
			t.glue = "untitled" + strings.TrimSpace(raw)
		}
	}
	return t
}

// tidy evens out spaces and drops invisible marks.
func tidy(s string) string {
	clean := true
	space := true
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= utf8.RuneSelf || c < ' ' || c == ' ' && space {
			clean = false
			break
		}
		space = c == ' '
	}
	if clean {
		return strings.TrimSpace(s)
	}
	var b strings.Builder
	b.Grow(len(s))
	space = true
	for _, c := range s {
		switch {
		case c == 0xa0 || c <= ' ' || unicode.IsSpace(c):
			if !space {
				b.WriteByte(' ')
			}
			space = true
			continue
		case c >= 0x200b && c <= 0x200f, c >= 0x202a && c <= 0x202e, c == 0xfeff, c == utf8.RuneError:
			continue
		}
		space = false
		b.WriteRune(c)
	}
	return strings.TrimSpace(b.String())
}

func leadNumber(s string) (int, string) {
	i := 0
	for i < len(s) && i < 4 && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	rest, ok := strings.CutPrefix(strings.TrimPrefix(s[i:], " "), "- ") // "102- Heat" as well
	if i == 0 || !ok {
		return 0, s
	}
	n, _ := strconv.Atoi(s[:i])
	return n, rest
}

// titleCode cuts the language code off the front. "IT - Il padrino" is Italian;
// "It: Chapter Two" is a film. Without spaces around the hyphen the category has
// to agree.
func (r *ruleset) titleCode(s string, sh *shelf) (lang, rest string, ok bool) {
	i := strings.IndexAny(s, "-|=")
	if i < 2 || i > 7 {
		return "", s, false
	}
	if s[i] == '-' && strings.HasPrefix(s, "EX-YU") {
		if i = strings.IndexAny(s[5:], "-|") + 5; i < 5 {
			return "", s, false
		}
	}
	code := strings.TrimSpace(s[:i])
	upper := strings.ToUpper(code)
	p, known := r.prefixes[upper]
	if !known {
		p, known = r.prefixes[strings.TrimLeft(upper, "'\" ")]
		if !known {
			// A letter with a stray accent: "َAR".
			p, known = r.prefixes[strings.ToUpper(text.Fold(code))]
		}
	}
	if !known {
		return "", s, false
	}
	spaced := i+1 < len(s) && (s[i-1] == ' ' && s[i+1] == ' ')
	if !(spaced && code == upper) && s[i] == '-' && p.title != sh.lang && !(i+1 < len(s) && s[i+1] == ' ' && code == upper) && !(s[i-1] == ' ' && code == upper) {
		return "", s, false
	}
	return p.title, strings.TrimSpace(s[i+1:]), true
}

// titleTags reads the marks in brackets. One that is no mark is part of the name.
func (r *ruleset) titleTags(t *titleName, s string) string {
	if !strings.ContainsAny(s, "[(") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for {
		i := strings.IndexAny(s, "[(")
		if i < 0 {
			break
		}
		closer := byte(']')
		if s[i] == '(' {
			closer = ')'
		}
		j := strings.IndexByte(s[i:], closer)
		if j < 0 {
			if closer == ']' && r.tag(t, s[i+1:]) { // "[MULTI-SUB" never closed
				s = s[:i]
			}
			break
		}
		in := s[i+1 : i+j]
		switch {
		case r.tag(t, in):
			b.WriteString(s[:i])
			b.WriteByte(' ')
		case closer == ']':
			b.WriteString(s[:i])
			b.WriteString(in)
			b.WriteByte(' ')
		default:
			b.WriteString(s[:i+j+1])
		}
		s = s[i+j+1:]
	}
	b.WriteString(s)
	return strings.Join(strings.Fields(b.String()), " ")
}

// tag applies one mark; false means the words are not a mark.
func (r *ruleset) tag(t *titleName, in string) bool {
	if len(in) > 40 {
		return false
	}
	var buf [48]byte
	k := buf[:0]
	for i := 0; i < len(in); i++ {
		c := in[i]
		switch {
		case c >= 'A' && c <= 'Z':
			k = append(k, c|0x20)
		case c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c >= utf8.RuneSelf:
			k = append(k, c)
		}
	}
	if len(k) == 0 {
		return true
	}
	key := string(k)
	if key[0] == 'm' && (strings.HasPrefix(key, "mu") || strings.HasPrefix(key, "mil")) { // MULTI-SUB and its forty misspellings
		sub := strings.Contains(key, "sub") || strings.Contains(key, "sun")
		aud := strings.Contains(key, "aud") || strings.Contains(key, "dub")
		lang := strings.Contains(key, "lang")
		if !sub && !aud && !lang {
			return false
		}
		t.subs, t.audio = t.subs || sub, t.audio || aud || lang
		return true
	}
	hit := false
	for i := range r.tags {
		g := &r.tags[i]
		if !(g.how == '=' && key == g.pat || g.how == '^' && strings.HasPrefix(key, g.pat) || g.how == '~' && strings.Contains(key, g.pat)) {
			continue
		}
		hit = true
		if g.lang != "" {
			t.lang = g.lang
		}
		t.subs, t.audio, t.dub = t.subs || g.subs && g.label == "", t.audio || g.audio, t.dub || g.dub
		t.uhd, t.cam, t.low = t.uhd || g.uhd, t.cam || g.cam, t.low || g.low
		if g.label != "" && !g.uhd && !g.cam && !g.audio && !g.dub && !slices.Contains(t.tags, g.label) {
			t.tags = append(t.tags, g.label)
		}
		break
	}
	return hit
}

// looseTags reads marks that stand at the end without brackets.
func (r *ruleset) looseTags(t *titleName, s string) string {
	for {
		i := strings.LastIndexByte(s, ' ')
		if i <= 0 {
			return s
		}
		switch s[i+1:] {
		case "4K", "4k", "UHD", "2160p":
			t.uhd = true
		case "HDTS", "HDCAM", "HD-CAM", "HD-TS", "CAMRip":
			t.cam = true
		case "FHD", "HD", "1080p", "720p", "WEBRip", "BluRay", "HDRip":
		case "VOSTFR":
			t.tags = append(t.tags, "French subs")
		default:
			return s
		}
		s = strings.TrimRight(s[:i], " -|")
	}
}

// trimYear takes a closing year off: "Name - 1972", "Name (1972)". A bare number
// goes only when the row says that is the year: Blade Runner 2049 keeps its own.
func trimYear(s string, t *titleName) string {
	for range 2 {
		s = strings.TrimRight(s, " ")
		n := len(s)
		var y int
		cut := 0
		switch {
		case n > 6 && s[n-1] == ')' && s[n-6] == '(':
			y, cut = fourDigits(s[n-5:n-1]), n-6
		case n > 5:
			if y = fourDigits(s[n-4:]); y == 0 {
				return s
			}
			cut = n - 4
			head := strings.TrimRight(s[:cut], " ")
			dashed := strings.HasSuffix(head, "-") || strings.HasSuffix(head, "–")
			if !dashed && (y != t.year || s[cut-1] != ' ') {
				return s
			}
		}
		if y == 0 {
			return s
		}
		head := strings.TrimRight(s[:cut], " -–|,(")
		if head == "" {
			return s
		}
		// Engines take the first number of a name for its year: "1917 - 2019". The one
		// that closes the name is the year then.
		if t.year == 0 || t.year != y && (s[cut] == '(' || strings.ContainsAny(s[len(head):cut], "-–")) && strings.Contains(head, strconv.Itoa(t.year)) {
			t.year = y
		}
		if s[cut] != '(' && !strings.ContainsAny(s[len(head):cut], "-–|,") {
			t.dated = true
		}
		s = head
	}
	return s
}

func fourDigits(s string) int {
	if len(s) != 4 {
		return 0
	}
	n := 0
	for i := range 4 {
		if s[i] < '0' || s[i] > '9' {
			return 0
		}
		n = n*10 + int(s[i]-'0')
	}
	if n < 1880 || n > 2100 {
		return 0
	}
	return n
}

// splitScripts separates a name given twice, in Latin letters and in its own:
// "Malakoot - ملکوت". The Latin one is shown; the other finds it in search.
func splitScripts(s string) (name, other string) {
	i := strings.Index(s, " - ")
	if i <= 0 {
		return s, ""
	}
	a, b := s[:i], s[i+3:]
	la, lb := latin(a), latin(b)
	switch {
	case la > 0 && lb < 0:
		return strings.TrimSpace(a), strings.TrimSpace(b)
	case la < 0 && lb > 0:
		return strings.TrimSpace(b), strings.TrimSpace(a)
	}
	return s, ""
}

// latin is 1 for text in Latin letters, -1 for another script, 0 for a mix.
func latin(s string) int {
	n, o := 0, 0
	for _, c := range s {
		if !unicode.IsLetter(c) {
			continue
		}
		if c < 0x250 || c >= 0x1e00 && c < 0x1f00 {
			n++
		} else {
			o++
		}
	}
	switch {
	case n > 0 && o == 0:
		return 1
	case o > 0 && n == 0:
		return -1
	}
	return 0
}

var counted = [...]string{"one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten"}

// titleGlue is a folded name with roman numerals as digits, no spaces and no
// opening article: Rocky II and Rocky 2 are one film.
func titleGlue(fold string) string {
	s := strings.TrimPrefix(fold, "the ")
	if s == "" {
		s = fold
	}
	if strings.IndexByte(s, ' ') < 0 {
		return s
	}
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); {
		j := strings.IndexByte(s[i:], ' ')
		if j < 0 {
			j = len(s)
		} else {
			j += i
		}
		w := s[i:j]
		if i > 0 && w == "part" && j < len(s) { // "Part II", "Part Two" and "2" are one
			next, _, _ := strings.Cut(s[j+1:], " ")
			n, ok := text.Roman(next)
			if !ok {
				n = slices.Index(counted[:], next) + 1
			}
			if n > 0 {
				b = strconv.AppendInt(b, int64(n), 10)
				i = j + 1 + len(next) + 1
				continue
			}
			if next != "" && next[0] >= '0' && next[0] <= '9' {
				i = j + 1
				continue
			}
		}
		if i > 0 && (w[0] == 'i' || w[0] == 'v' || w[0] == 'x') {
			if n, ok := text.Roman(w); ok {
				b = strconv.AppendInt(b, int64(n), 10)
				i = j + 1
				continue
			}
		}
		b = append(b, w...)
		i = j + 1
	}
	return string(b)
}
