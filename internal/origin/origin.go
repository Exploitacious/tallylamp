// Package origin knows in which language films and shows were made, and how long films run. A
// provider labels a Korean show "EN" because somebody can read it in English; what is spoken in
// it is not in the list. Both tables come from Wikidata (CC0) and are made by cmd/origins. They
// hold hashes of names, not names.
package origin

import (
	_ "embed"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/text"
)

//go:embed origins.bin
var file string

// table is sorted by hash, then by year. One name and year is one row: works that share it and
// disagree about the language are the row without one.
type table struct {
	hash  []uint32
	year  []uint8 // years since firstYear; 0: nobody says when
	lang  []uint8 // into langs, whose first one is ""
	langs []string
}

const (
	hashBits  = 30
	firstYear = 1870
)

// loaded unfolds the table on first use, which takes some milliseconds: only the curator asks,
// when it builds titles.
var loaded = sync.OnceValues(func() (*table, error) { return unpack(file) })

// Of is the language a film or show was made in, two letters: "ko". One with English among its
// languages counts as English. A year that is off by one still counts when the exact one is not
// there; without a year only a name that says the same for every work that has it. names are the
// title's own and then others it goes by: the first one the table has decides, also when it is
// that works of this name disagree. Empty when nobody knows.
func Of(kind model.TitleKind, year int, names ...string) string {
	t, err := loaded()
	if err != nil {
		return "" // TestTheTable fails for a file that cannot be read
	}
	for _, n := range names {
		if lang, ok := t.of(key(kind, n), year); ok {
			return lang
		}
	}
	return ""
}

// key hashes a name the way it is compared: folded, without the opening article and spaces,
// "Part II" and "II" as 2.
func key(kind model.TitleKind, name string) uint32 {
	h := uint32(2166136261)
	put := func(s string) {
		for i := range len(s) {
			h = (h ^ uint32(s[i])) * 16777619
		}
	}
	if kind == model.Show {
		put("s")
	}
	f := text.Fold(name)
	for _, a := range [...]string{"the ", "a ", "an "} {
		if rest, ok := strings.CutPrefix(f, a); ok && rest != "" {
			f = rest
			break
		}
	}
	part := false // a "part" is owed, unless a number follows
	first := true
	for w := range strings.FieldsSeq(f) {
		n, roman := text.Roman(w)
		if number := roman && !first || w[0] >= '0' && w[0] <= '9'; part && !number {
			put("part")
		}
		if part = w == "part" && !first; !part {
			if roman && !first {
				put(strconv.Itoa(n))
			} else {
				put(w)
			}
		}
		first = false
	}
	if part {
		put("part")
	}
	return h >> (32 - hashBits)
}

// of is the language of a name; ok says that the table has the name at all, for that year.
func (t *table) of(h uint32, year int) (lang string, ok bool) {
	at, ok := slices.BinarySearch(t.hash, h)
	if !ok {
		return "", false
	}
	end := at
	for end < len(t.hash) && t.hash[end] == h {
		end++
	}
	if year == 0 {
		return t.agree(at, end)
	}
	want := year - firstYear
	near := func(i, by int) bool { return t.year[i] != 0 && max(int(t.year[i])-want, want-int(t.year[i])) <= by }
	for i := at; i < end; i++ {
		if near(i, 0) {
			return t.langs[t.lang[i]], true
		}
	}
	from, to, english := end, at, false
	for i := at; i < end; i++ {
		if near(i, 1) {
			from, to = min(from, i), i+1
		}
		english = english || near(i, 2) && t.langs[t.lang[i]] == "en"
	}
	if lang, ok = t.agree(from, to); english && lang != "en" {
		return "", ok // the year is a guess already: no reason to call what may be English foreign
	}
	return lang, ok
}

// agree is the language of some rows, or the empty one when they differ.
func (t *table) agree(from, to int) (lang string, ok bool) {
	if from >= to {
		return "", false
	}
	for _, l := range t.lang[from:to] {
		if l != t.lang[from] {
			return "", true
		}
	}
	return t.langs[t.lang[from]], true
}
