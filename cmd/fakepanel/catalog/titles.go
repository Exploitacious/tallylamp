package catalog

import (
	"math/rand/v2"
	"strings"
)

// title invents a unique film or show title. The returned concept indexes are
// -1 unless the title has a translation in other languages.
func title(r *rand.Rand, used map[string]bool) (name string, adj, noun int) {
	for try := 0; ; try++ {
		adj, noun = -1, -1
		switch r.IntN(14) {
		case 0, 1:
			adj, noun = r.IntN(len(cAdj)), r.IntN(len(cNoun))
			name = "The " + cAdj[adj].en + " " + cNoun[noun].en
		case 2:
			name = pick(r, adjectives) + " " + pick(r, nouns)
		case 3:
			name = "The " + pick(r, adjectives) + " " + pick(r, nouns)
		case 4:
			name = pick(r, nouns) + " of " + pick(r, places)
		case 5:
			name = pick(r, firstNames) + "'s " + pick(r, nouns)
		case 6:
			name = "A " + pick(r, nouns) + " in " + pick(r, places)
		case 7:
			name = pick(r, verbs) + " " + pick(r, firstNames)
		case 8:
			name = pick(r, nouns) + " and " + pick(r, nouns)
		case 9:
			name = "The " + pick(r, nouns)
		case 10:
			name = pick(r, places) + " " + pick(r, nouns)
		case 11:
			name = "The " + pick(r, nouns) + " of " + pick(r, firstNames) + " " + pick(r, lastNames)
		case 12:
			name = pick(r, adjectives) + " " + pick(r, nouns) + ": " + pick(r, subtitleWords)
		default:
			name = "The " + pick(r, lastNames) + " " + pick(r, nouns)
		}
		// A long run of collisions means the short templates are exhausted.
		if try > 20 {
			name += ": " + pick(r, subtitleWords)
			adj, noun = -1, -1
		}
		if try > 40 {
			name += " " + pick(r, places)
		}
		if !used[strings.ToLower(name)] {
			used[strings.ToLower(name)] = true
			return name, adj, noun
		}
	}
}

// translate gives the title a copy in lang would carry.
func translate(lang, name string, adj, noun int) string {
	if adj < 0 || noun < 0 {
		return name
	}
	a, n := cAdj[adj], cNoun[noun]
	// "last" and "little" go before the noun in the Romance languages.
	before := a.en == "Last" || a.en == "Little"
	switch lang {
	case "DE":
		return "Der " + a.de + " " + n.de
	case "FR":
		words := []string{n.fr, a.fr}
		if before {
			words = []string{a.fr, n.fr}
		}
		if vowelStart(words[0]) || words[0] == "hiver" {
			return "L'" + strings.Join(words, " ")
		}
		return "Le " + strings.Join(words, " ")
	case "ES", "PT", "BR":
		art, adjective, subject := "El ", a.es, n.es
		if lang != "ES" {
			art, adjective, subject = "O ", a.pt, n.pt
		}
		if before {
			return art + adjective + " " + subject
		}
		return art + subject + " " + adjective
	case "IT":
		words := []string{n.it, a.it}
		if before {
			words = []string{a.it, n.it}
		}
		switch {
		case vowelStart(words[0]):
			return "L'" + strings.Join(words, " ")
		case len(words[0]) > 1 && words[0][0] == 's' && !vowelStart(words[0][1:]):
			return "Lo " + strings.Join(words, " ")
		}
		return "Il " + strings.Join(words, " ")
	}
	return name
}

func vowelStart(s string) bool {
	if s == "" {
		return false
	}
	r := []rune(s)[0]
	return strings.ContainsRune("aeiouéèêàîíóúâô", r)
}
