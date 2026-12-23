package listings

import (
	_ "embed"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Exploitacious/tallylamp/internal/text"
)

// Guides spell channels their own way: "SkySp Fball HD", "FS1 Fox Sports 1 HD", "TNT HD
// (Pacific)", "WXYZ-DT2". This file reads a name into what it says.

// reading is a guide's channel name, taken apart.
type reading struct {
	key   string // comparable form of the name itself
	parts []string
	coast string // "East", "West" or ""
	later int64  // seconds behind the channel it is named after: "+1"
	call  string // call sign of a station
	kind  string // what follows it: "DT", "LD", "CD"
	sub   int    // 2 for "WXYZ-DT2"; 0 is the main channel
}

//go:embed spellings.txt
var spellingFile string

// spellings is by country, then by the key of a guide's spelling, the key of the usual
// one.
var spellings = readSpellings(spellingFile)

func readSpellings(s string) map[string]map[string]string {
	out := map[string]map[string]string{}
	country := ""
	for line := range strings.Lines(s) {
		line = strings.TrimSpace(line)
		switch {
		case line == "" || line[0] == '#':
		case line[0] == '[':
			country = strings.Trim(line, "[]")
			out[country] = map[string]string{}
		default:
			usual, others, _ := strings.Cut(line, " = ")
			for o := range strings.SplitSeq(others, ";") {
				out[country][keyOf(text.Fold(o))] = keyOf(text.Fold(usual))
			}
		}
	}
	return out
}

// keyOf is what makes two spellings the same name.
func keyOf(folded string) string {
	return text.Glue(strings.TrimPrefix(strings.TrimSpace(folded), "the "))
}

var (
	stationRE = regexp.MustCompile(`^\s*([KW][A-Z]{2,3}|[KW]\d{2}[A-Z]{2}|C[BFHIJK][A-Z]{1,2})(?:[- ]?(DT|TV|LD|CD|LP|CA|TDT|D)[- ]?(\d{0,2}))?(?:$|[^A-Za-z0-9].*$)`)
	bracketRE = regexp.MustCompile(`[(\[]([^)\]]*)[)\]]`)
)

// Words that say how good a picture is, or that this is a television channel's signal.
var dressing = map[string]bool{"hd": true, "sd": true, "fhd": true, "uhd": true, "4k": true, "hdtv": true, "hevc": true, "feed": true, "stva": true, "charter": true}

// places are the country as a name in its own guide may end in it: "TLC (US)".
var places = map[string][]string{"US": {"us", "usa"}, "UK": {"uk"}, "CA": {"canada", "canadian"}, "IE": {"ireland"}, "": {"us", "usa", "uk", "canada", "ireland"}}

// readName takes a guide's channel name apart. country is the guide's own.
func readName(name, country string) reading {
	var r reading
	if m := stationRE.FindStringSubmatch(name); m != nil {
		r.call, r.kind = m[1], m[2]
		if n, err := strconv.Atoi(m[3]); err == nil && n > 1 {
			r.sub = n
		}
	}
	bare := bracketRE.ReplaceAllString(name, " ")
	whole := r.dress(strings.Fields(text.Fold(name)), country)
	if len(whole) > 2 && whole[0] == "spectrum" && whole[1] == "news" {
		// One news service with a feed for every city, which it writes in many ways:
		// "Spectrum News 1 - (Kentucky) Lexington", "Spectrum News - Buffalo".
		whole = r.dress(strings.Fields(text.Fold(bare)), country)
		if len(whole) > 2 && whole[2] != "1" {
			whole = slices.Insert(whole, 2, "1")
		}
	}
	r.key = keyOf(strings.Join(whole, " "))
	if to, ok := spellings[country][r.key]; ok {
		r.key = to
	}
	add := func(s string) {
		k := keyOf(strings.Join((&reading{}).dress(strings.Fields(text.Fold(s)), country), " "))
		if len(k) >= 3 && k != r.key && !slices.Contains(r.parts, k) {
			r.parts = append(r.parts, k)
		}
	}
	// "EWTN - Eternal Word Television Network", "MTV2: Music Television", "BBC News (North
	// America)": what stands on its own is a name too, though a weaker one.
	add(bare)
	for _, sep := range []string{" - ", ": "} {
		if p := strings.Split(bare, sep); len(p) == 2 {
			add(p[0])
			add(p[1])
		}
	}
	for _, x := range shorter(whole) {
		add(x)
	}
	return r
}

// dress takes off what is not the name, and remembers what it said.
func (r *reading) dress(w []string, country string) []string {
	out := w[:0:0]
	for i, x := range w {
		last := i == len(w)-1
		switch {
		case dressing[x] && i > 0:
			continue
		case (x == "pacific" || x == "west") && i > 0 && r.ends(w[i+1:]):
			r.coast = "West"
			continue
		case (x == "east" || x == "eastern") && i > 0 && r.ends(w[i+1:]):
			r.coast = "East"
			continue
		case x == "stream" && i > 0 && last, x == "national" && i > 0 && i+1 < len(w) && (w[i+1] == "feed" || w[i+1] == "stream"):
			continue
		}
		out = append(out, x)
	}
	for len(out) > 1 && slices.Contains(places[country], out[len(out)-1]) {
		out = out[:len(out)-1]
	}
	if n := len(out); n > 2 && out[n-2] == "plus" && out[n-1] == "1" {
		r.later, out = 3600, out[:n-2]
	} else if n > 1 && out[n-1] == "plus1" {
		r.later, out = 3600, out[:n-1]
	}
	return out
}

// ends reports whether nothing but dressing follows: "West TV" is a name.
func (r *reading) ends(rest []string) bool {
	return !slices.ContainsFunc(rest, func(x string) bool { return !dressing[x] && x != "stream" && x != "a" })
}

// shorter lists a name without the words that say it is a channel, one less each time:
// "Me TV Network" gives "Me TV" and "Me".
func shorter(w []string) []string {
	var out []string
	for len(w) > 1 && slices.Contains([]string{"channel", "network", "tv", "television"}, w[len(w)-1]) {
		w = w[:len(w)-1]
		out = append(out, strings.Join(w, " "))
	}
	return out
}

// subRE finds the part of a station in a provider's own name: "NBC 7 RENO (KRXI-DT2)".
var subRE = regexp.MustCompile(`\b([KW][A-Z]{2,3})[- ](DT|LD|CD|D|TV)?[- ]?(\d{0,2})\b`)

// wanted reads which signal of a station a provider's name asks for.
func wanted(raw, call string) (kind string, sub int) {
	for _, m := range subRE.FindAllStringSubmatch(strings.ToUpper(raw), -1) {
		if m[1] != call || m[2] == "" {
			continue
		}
		if n, err := strconv.Atoi(m[3]); err == nil && n > 1 {
			sub = n
		}
		return m[2], sub
	}
	return "", 0
}
