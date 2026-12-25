package curate

import (
	"slices"
	"strings"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// spokenRules say what is spoken on a channel, from rules/spoken.txt. A language is "" where a
// rule says that nobody can tell.
type spokenRules struct {
	last     map[string]string // last folded word of a name
	words    []spokenWords     // longest first
	groups   []phrase
	country  map[string]string
	channels map[string]string // country and identity
}

type spokenWords struct{ country, words, lang string }

func (r *ruleset) loadSpoken() {
	s := spokenRules{last: map[string]string{}, country: map[string]string{}, channels: map[string]string{}}
	for w := range r.rows("spoken") {
		if !r.want(w, 2) {
			continue
		}
		name, lang := w.f[0], dash(w.f[1])
		if lang != "" && (len(lang) != 2 || text.Lang(lang) != lang) {
			r.problems = append(r.problems, w.at+": not a language: "+lang)
		}
		switch w.section {
		case "last":
			s.last[name] = lang
		case "words":
			country, words, ok := strings.Cut(name, ":")
			if !ok {
				country, words = "", name
			}
			if text.Fold(words) != words {
				r.problems = append(r.problems, w.at+": not as names are compared: "+words)
			}
			s.words = append(s.words, spokenWords{country, words, lang})
		case "group":
			s.groups = append(s.groups, phrase{name, lang})
		case "country":
			s.country[name] = lang
		case "":
			r.problems = append(r.problems, w.at+": no section")
		default:
			s.channels[w.section+identity(text.Fold(name))] = lang
		}
	}
	slices.SortStableFunc(s.words, func(a, b spokenWords) int { return len(b.words) - len(a.words) })
	r.speech = s
}

// spokenOn is the language of a channel, by its best row; "" when nobody knows. A slot shows
// whatever its provider puts there next, so only its name counts.
func (r *ruleset) spokenOn(p *parsedLive, name string) string {
	s := &r.speech
	f := text.Fold(name)
	if lang, ok := s.channels[p.country+identity(f)]; ok {
		return lang
	}
	last := strings.TrimRight(f, " 0123456789")
	if i := strings.LastIndexByte(last, ' '); i > 0 {
		if lang, ok := s.last[last[i+1:]]; ok {
			return lang
		}
	}
	for _, w := range s.words {
		if (w.country == "" || w.country == p.country) && hasPhrase(f, w.words) {
			return w.lang
		}
	}
	switch {
	case p.typ == model.SlotChan:
		return ""
	case p.tongue != "" && p.tongue != "en":
		return p.tongue
	}
	for _, g := range s.groups {
		if hasPhrase(p.group.topic, g.words) {
			return g.value
		}
	}
	return s.country[p.country]
}
