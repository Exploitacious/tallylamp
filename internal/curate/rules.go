package curate

import (
	"embed"
	"fmt"
	"iter"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // event times are written in named zones; the container has no zone files

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// The curator's knowledge lives in rules/*.txt, so a new naming habit is a line
// of data and a golden test, not code.
//
//go:embed rules/*.txt
var ruleFiles embed.FS

type prefix struct{ country, title string }

type groupRule struct {
	words string
	hue   model.Hue
	loop  bool
}

type tagRule struct {
	how                   byte // '=' whole, '^' start, '~' contains
	pat, label            string
	subs, audio, dub, uhd bool
	cam, low, drop        bool
	lang                  string
}

type collectionRule struct {
	words, name string
	ranked      bool
}

type langRule struct {
	words, lang string
	over        bool
}

// known is a channel the registry can name.
type known struct {
	name    string
	glue    string // of the name: identity
	hue     model.Hue
	popular int
	aliases []string
}

type network struct {
	name, country string
	words         []string
	popular       int
	news          bool // a news service with city feeds, not a station
}

type market struct {
	name string // "Portland OR"
	city string
	main bool // the city meant when no state is given
	west bool // call signs start with K
}

type sport struct {
	name   string
	length time.Duration
	teams  bool // sides are teams people follow
	versus bool // sides are joined by "vs", first named at home
}

type league struct {
	code, name, sport string
}

type team struct {
	key, name, short, abbr, league, sport string
}

type slotRule struct {
	league string // code, or ""
	sport  string
	kind   string // slot, video, team, feed
}

type phrase struct{ words, value string }

type ruleset struct {
	prefixes    map[string]prefix
	groups      []groupRule
	hues        []phrase
	zones       map[string]*time.Location
	fixes       map[string][]string // first folded word to "from|to" pairs
	tags        []tagRule
	collections []collectionRule
	langs       []langRule
	channels    map[string]map[string]*known // country, glued spelling
	networks    []network
	markets     map[string][]market // folded city or city with state
	calls       map[string]string   // call sign to market name
	regions     map[string]map[string]string
	states      map[string]string // folded state name to code
	spelled     map[string]string // folded word to its spelling
	small       map[string]bool
	sports      map[string]sport
	sportWords  []phrase // longest first
	leagues     map[string]league
	leagueWords []phrase            // longest first
	slots       map[string]slotRule // glued family
	teams       []*team
	teamNames   map[string][]*team // folded spelling to candidates
	empty       map[string]bool
	qualifiers  []string
	feedWords   []string
	areas       map[string]bool
	spoken      []phrase // language notes
	noise       []string
	sides       map[string]bool // names seen as sides in this run; see withSides
	genres      map[string]string
	genreMax    int
	speech      spokenRules
	problems    []string // malformed lines; a test keeps this empty
}

// rules is parsed once, on first use.
var rules = sync.OnceValue(loadRules)

func loadRules() *ruleset {
	r := &ruleset{
		prefixes: map[string]prefix{}, zones: map[string]*time.Location{}, fixes: map[string][]string{},
		channels: map[string]map[string]*known{}, markets: map[string][]market{}, calls: map[string]string{},
		regions: map[string]map[string]string{"CA": {}, "UK": {}}, states: map[string]string{},
		spelled: map[string]string{}, small: map[string]bool{}, sports: map[string]sport{}, leagues: map[string]league{},
		slots: map[string]slotRule{}, teamNames: map[string][]*team{}, empty: map[string]bool{}, areas: map[string]bool{},
		genres: map[string]string{},
	}
	r.loadNames()
	r.loadPlaces()
	r.loadSport()
	r.loadTitles()
	r.loadSpoken()
	return r
}

// row is one line of a rule file.
type row struct {
	section string
	raw     string
	f       []string // fields split at "|"
	at      string   // file and line, for problems
}

func (r *ruleset) rows(name string) iter.Seq[row] {
	return func(yield func(row) bool) {
		data, err := ruleFiles.ReadFile("rules/" + name + ".txt")
		if err != nil {
			r.problems = append(r.problems, err.Error())
			return
		}
		section, n := "", 0
		for line := range strings.Lines(string(data)) {
			n++
			line = strings.TrimSpace(line)
			if line == "" || line[0] == '#' {
				continue
			}
			if line[0] == '[' && line[len(line)-1] == ']' {
				section = line[1 : len(line)-1]
				continue
			}
			f := strings.Split(line, "|")
			for i := range f {
				f[i] = strings.TrimSpace(f[i])
			}
			if !yield(row{section, line, f, fmt.Sprintf("%s.txt:%d", name, n)}) {
				return
			}
		}
	}
}

// want returns field i, or notes a problem.
func (r *ruleset) want(w row, n int) bool {
	if len(w.f) < n {
		r.problems = append(r.problems, w.at+": want "+strconv.Itoa(n)+" fields: "+w.raw)
		return false
	}
	return true
}

func (r *ruleset) number(w row, s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		r.problems = append(r.problems, w.at+": not a number: "+s)
	}
	return n
}

func list(s string) []string {
	var out []string
	for p := range strings.SplitSeq(s, ";") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func dash(s string) string {
	if s == "-" {
		return ""
	}
	return s
}

func longestFirst(p []phrase) {
	slices.SortStableFunc(p, func(a, b phrase) int { return len(b.words) - len(a.words) })
}

func (r *ruleset) loadNames() {
	for w := range r.rows("prefixes") {
		if r.want(w, 3) {
			r.prefixes[w.f[0]] = prefix{w.f[1], dash(w.f[2])}
		}
	}
	for w := range r.rows("groups") {
		if r.want(w, 2) {
			r.groups = append(r.groups, groupRule{w.f[0], model.Hue(dash(w.f[1])), len(w.f) > 2 && w.f[2] == "loop"})
		}
	}
	slices.SortStableFunc(r.groups, func(a, b groupRule) int { return len(b.words) - len(a.words) })
	for w := range r.rows("hues") {
		if r.want(w, 2) {
			r.hues = append(r.hues, phrase{w.f[0], w.f[1]})
		}
	}
	for w := range r.rows("fixes") {
		if r.want(w, 2) {
			first, _, _ := strings.Cut(w.f[0], " ")
			r.fixes[first] = append(r.fixes[first], w.f[0]+"|"+w.f[1])
		}
	}
	for _, l := range r.fixes { // the longest match wins
		slices.SortStableFunc(l, func(a, b string) int { return strings.IndexByte(b, '|') - strings.IndexByte(a, '|') })
	}
	for w := range r.rows("words") {
		for word := range strings.FieldsSeq(w.raw) {
			switch w.section {
			case "lower":
				r.small[strings.ToLower(word)] = true
			default:
				from, to, ok := strings.Cut(word, "=")
				if !ok {
					to = from
				}
				r.spelled[strings.ToLower(from)] = to
			}
		}
	}
	for w := range r.rows("channels") {
		names, aliases, _ := strings.Cut(w.raw, " = ")
		f := strings.SplitN(names, " ", 3)
		if w.section == "" || len(f) != 3 {
			r.problems = append(r.problems, w.at+": want hue, popularity and name: "+w.raw)
			continue
		}
		k := &known{name: f[2], glue: identity(text.Fold(f[2])), hue: model.Hue(f[0]), popular: r.number(w, f[1])}
		k.aliases = list(aliases)
		in := r.channels[w.section]
		if in == nil {
			in = map[string]*known{}
			r.channels[w.section] = in
		}
		for _, a := range append([]string{f[2]}, list(aliases)...) {
			id := identity(text.Fold(a))
			if old := in[id]; old != nil && old != k {
				r.problems = append(r.problems, w.at+": "+a+" already means "+old.name)
				continue
			}
			in[id] = k
		}
	}
}

func (r *ruleset) loadPlaces() {
	for w := range r.rows("zones") {
		if !r.want(w, 2) {
			continue
		}
		loc, err := time.LoadLocation(w.f[1])
		if err != nil {
			r.problems = append(r.problems, w.at+": "+err.Error())
			continue
		}
		r.zones[w.f[0]] = loc
	}
	for w := range r.rows("networks") {
		if r.want(w, 4) {
			r.networks = append(r.networks, network{w.f[0], w.f[1], list(w.f[2]), r.number(w, w.f[3]), strings.Contains(w.f[0], "News")})
		}
	}
	const west = " AK AZ AR CA CO HI ID IA KS MN MO MT NE NV NM ND OK OR SD TX UT WA WY LA "
	for w := range r.rows("markets") {
		switch w.section {
		case "calls":
			for _, c := range list(w.raw) {
				call, name, _ := strings.Cut(c, " ")
				r.calls[call] = name
			}
		case "canada":
			for _, c := range list(w.raw) {
				c, also, _ := strings.Cut(c, " = ")
				i := strings.LastIndexByte(c, ' ')
				r.regions["CA"][text.Fold(c[:i])] = c
				for a := range strings.SplitSeq(also, ",") {
					r.regions["CA"][text.Fold(a)] = c
				}
			}
		case "uk":
			for _, c := range list(w.raw) {
				c, also, _ := strings.Cut(c, " = ")
				r.regions["UK"][text.Fold(c)] = c
				for a := range strings.SplitSeq(also, ",") {
					r.regions["UK"][text.Fold(a)] = c
				}
			}
		default:
			if !r.want(w, 3) {
				continue
			}
			st, state := w.f[0], text.Fold(w.f[1])
			r.states[state] = st
			r.states[strings.ToLower(st)] = st
			for _, c := range list(w.f[2]) {
				main := strings.HasPrefix(c, "*")
				city, near, _ := strings.Cut(strings.TrimPrefix(c, "*"), " = ")
				m := market{name: city + " " + st, city: city, main: main, west: strings.Contains(west, " "+st+" ")}
				for _, spelling := range append([]string{city}, strings.Split(near, ",")...) {
					f := text.Fold(spelling)
					if f == "" {
						continue
					}
					r.markets[f] = append(r.markets[f], m)
					r.markets[f+" "+strings.ToLower(st)] = append(r.markets[f+" "+strings.ToLower(st)], m)
					r.markets[f+" "+state] = append(r.markets[f+" "+state], m)
				}
			}
		}
	}
}

func (r *ruleset) loadSport() {
	for w := range r.rows("sports") {
		if !r.want(w, 5) {
			continue
		}
		r.sports[w.f[0]] = sport{w.f[0], time.Duration(r.number(w, w.f[1])) * time.Minute, w.f[2] == "teams", w.f[3] == "vs"}
		for _, k := range list(w.f[4]) {
			r.sportWords = append(r.sportWords, phrase{k, w.f[0]})
		}
	}
	longestFirst(r.sportWords)
	for w := range r.rows("leagues") {
		if !r.want(w, 4) {
			continue
		}
		if _, ok := r.sports[w.f[2]]; !ok && w.f[2] != "" {
			r.problems = append(r.problems, w.at+": unknown sport "+w.f[2])
		}
		r.leagues[w.f[0]] = league{w.f[0], w.f[1], w.f[2]}
		for _, k := range list(w.f[3]) {
			r.leagueWords = append(r.leagueWords, phrase{k, w.f[0]})
		}
	}
	longestFirst(r.leagueWords)
	for w := range r.rows("slots") {
		if !r.want(w, 3) {
			continue
		}
		s := slotRule{kind: w.f[2]}
		if l, ok := r.leagues[w.f[1]]; ok {
			s.league, s.sport = l.code, l.sport
		} else if _, ok := r.sports[w.f[1]]; ok {
			s.sport = w.f[1]
		} else if w.f[1] != "-" {
			r.problems = append(r.problems, w.at+": unknown league or sport "+w.f[1])
		}
		r.slots[text.Glue(w.f[0])] = s
	}
	for w := range r.rows("teams") {
		f := strings.Split(w.raw, ";")
		if len(f) < 3 {
			r.problems = append(r.problems, w.at+": want abbreviation; city; nickname: "+w.raw)
			continue
		}
		for i := range f {
			f[i] = strings.TrimSpace(f[i])
		}
		t := &team{league: w.section, sport: r.leagues[w.section].sport}
		t.name = strings.TrimSpace(f[1] + " " + f[2])
		t.short, t.abbr = f[2], f[0]
		if t.short == "" {
			t.short = f[1]
		}
		if w.section == "soccer" {
			t.league, t.sport = "", "soccer" // clubs move between leagues; their key must not
			t.key = "t:" + text.Slug(text.Fold(t.name))
		} else {
			t.key = "t:" + w.section + ":" + text.Slug(text.Fold(t.name))
		}
		r.teams = append(r.teams, t)
		for _, s := range append([]string{t.name, f[2], f[1], f[0]}, f[3:]...) {
			k := text.Fold(s)
			if k == "" || slices.Contains(r.teamNames[k], t) {
				continue
			}
			r.teamNames[k] = append(r.teamNames[k], t)
		}
	}
	for w := range r.rows("events") {
		k, v, _ := strings.Cut(w.raw, " = ")
		k = strings.TrimSpace(k)
		switch w.section {
		case "empty":
			r.empty[k] = true
		case "qualifier":
			r.qualifiers = append(r.qualifiers, k)
		case "feed":
			r.feedWords = append(r.feedWords, k)
		case "noise":
			r.noise = append(r.noise, k)
		case "area":
			r.areas[k] = true
		case "language":
			r.spoken = append(r.spoken, phrase{k, v})
		}
	}
	slices.SortStableFunc(r.qualifiers, func(a, b string) int { return len(b) - len(a) })
	longestFirst(r.spoken)
}

func (r *ruleset) loadTitles() {
	for w := range r.rows("tags") {
		if !r.want(w, 2) {
			continue
		}
		t := tagRule{how: w.f[0][0], pat: strings.ReplaceAll(text.Fold(w.f[0][1:]), " ", ""), label: w.f[1]}
		if len(w.f) > 2 {
			for e := range strings.FieldsSeq(w.f[2]) {
				switch e {
				case "subs":
					t.subs = true
				case "audio":
					t.audio = true
				case "dub":
					t.dub = true
				case "uhd":
					t.uhd = true
				case "cam":
					t.cam = true
				case "low":
					t.low = true
				case "drop":
					t.drop = true
				default:
					lang, ok := strings.CutPrefix(e, "lang:")
					if !ok {
						r.problems = append(r.problems, w.at+": unknown effect "+e)
					}
					t.lang = lang
				}
			}
		}
		r.tags = append(r.tags, t)
	}
	for w := range r.rows("collections") {
		if r.want(w, 2) {
			r.collections = append(r.collections, collectionRule{text.Fold(w.f[0]), w.f[1], len(w.f) > 2 && w.f[2] == "ranked"})
		}
	}
	for w := range r.rows("langs") {
		if r.want(w, 2) {
			r.langs = append(r.langs, langRule{text.Fold(w.f[0]), w.f[1], len(w.f) > 2 && w.f[2] == "over"})
		}
	}
	for w := range r.rows("genres") {
		name, others, _ := strings.Cut(w.raw, " = ")
		for _, o := range append([]string{name}, list(others)...) {
			k := text.Fold(o)
			if old, ok := r.genres[k]; ok && old != name {
				r.problems = append(r.problems, w.at+": "+o+" already means "+old)
				continue
			}
			r.genres[k] = name
			r.genreMax = max(r.genreMax, strings.Count(k, " ")+1)
		}
	}
}

// hasPhrase reports whether folded text contains the folded words as whole words.
func hasPhrase(s, words string) bool {
	for from := 0; ; {
		i := strings.Index(s[from:], words)
		if i < 0 {
			return false
		}
		i += from
		if (i == 0 || s[i-1] == ' ') && (i+len(words) == len(s) || s[i+len(words)] == ' ') {
			return true
		}
		from = i + 1
	}
}

// identity is what makes two spellings of a channel the same channel.
func identity(folded string) string {
	return text.Glue(strings.TrimPrefix(folded, "the "))
}
