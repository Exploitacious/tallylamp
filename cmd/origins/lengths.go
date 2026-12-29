// The second table: how long films run (-lengths). It asks for the films that have a length,
// then for the names and years of those that have none, and keeps its answers beside those of
// the languages under names of their own.
package main

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/origin"
)

// namedAndDated asks for the years (y; when it began, z) and the names (n) of a batch.
const namedAndDated = ` { ?f wdt:P577|wdt:P580 ?d BIND(YEAR(?d) AS ?v) BIND("y" AS ?k) } UNION { ?f wdt:P571 ?d BIND(YEAR(?d) AS ?v) BIND("z" AS ?k) }
 UNION { ?f rdfs:label ?v FILTER(LANG(?v) = "en") BIND("n" AS ?k) } UNION { ?f rdfs:label ?v FILTER(LANG(?v) = "mul") BIND("n" AS ?k) }
 UNION { ?f skos:altLabel ?v FILTER(LANG(?v) = "en") BIND("n" AS ?k) } UNION { ?f wdt:P1476 ?v BIND("n" AS ?k) } }`

// aboutLength asks for the lengths (d, an amount and its unit) that are not struck out there, the
// years and the names of a batch.
const aboutLength = `SELECT ?f ?k ?v WHERE { VALUES ?f { %s }
 { ?f p:P2047 ?s . ?s psv:P2047 ?d . ?d wikibase:quantityAmount ?a ; wikibase:quantityUnit ?u
   MINUS { ?s wikibase:rank wikibase:DeprecatedRank } BIND(CONCAT(STR(?a), " ", STR(?u)) AS ?v) BIND("d" AS ?k) }
 UNION` + namedAndDated

// aboutUntimed asks for the years and names of films that have no length (see origin.PackLengths).
const aboutUntimed = `SELECT ?f ?k ?v WHERE { VALUES ?f { %s }
` + namedAndDated

// asked are the two questions about films: those that have a length, and those that have none.
var asked = []struct {
	name, filter, about string
	timed               bool
}{
	{"lengths-", "FILTER EXISTS", aboutLength, true},
	{"untimed-", "FILTER NOT EXISTS", aboutUntimed, false},
}

// units are the ones a length is written in, as minutes. A number in any other one says nothing.
var units = map[string]float64{"Q7727": 1, "Q25235": 60, "Q11574": 1.0 / 60}

// Kept are lengths from 20 minutes to 5 hours. What is longer or shorter is mostly a slip there (hours written as
// minutes, a whole series), and shorter short films are left out on purpose: a list of movies hardly has them,
// and a film that Wikidata has no length for would be taken for another movie beside a short of its name.
const (
	leastFilm = 20
	mostFilm  = 300
)

// minutes reads one "amount unit" of an answer.
func minutes(v string) (int, bool) {
	amount, unit, _ := strings.Cut(v, " ")
	n, err := strconv.ParseFloat(amount, 64)
	per := units[strings.TrimPrefix(unit, entity)]
	if err != nil || per == 0 || !(n > 0) || n*per > 100_000 {
		return 0, false
	}
	return int(math.Round(n * per)), true
}

func runLengths(ctx context.Context, s *source, out string) error {
	var works []origin.Timed
	done := map[string]bool{}
	for _, q := range asked {
		for _, l := range lists {
			if l.kind != model.Film {
				continue
			}
			name := q.name + l.name
			rows, err := s.ask(ctx, name, "SELECT DISTINCT ?f WHERE { "+l.where+" . "+q.filter+" { ?f wdt:P2047 [] } }")
			if err != nil {
				return err
			}
			var ids []string
			for _, r := range rows {
				if id := strings.TrimPrefix(r[0], entity); !done[id] {
					done[id] = true
					ids = append(ids, id)
				}
			}
			slices.SortFunc(ids, func(a, b string) int { return cmp.Or(len(a)-len(b), strings.Compare(a, b)) })
			fmt.Printf("%s: %d films\n", name, len(ids))
			n := 0
			for part := range slices.Chunk(ids, batch) {
				rows, err := s.ask(ctx, fmt.Sprintf("%s-%04d", name, n), fmt.Sprintf(q.about, "wd:"+strings.Join(part, " wd:")))
				if err != nil {
					return err
				}
				works = append(works, timedFilms(rows, q.timed)...)
				n++
			}
		}
	}
	b, err := origin.PackLengths(works)
	if err != nil {
		return err
	}
	if err := os.WriteFile(out, b, 0o644); err != nil {
		return err
	}
	fmt.Printf("%d films, %d bytes\n", len(works), len(b))
	return nil
}

// timedFilms reads the answer about a batch: of each film with a name and a sensible length, the shortest and the
// longest. A batch that is not timed has no lengths, and each of its films with a name goes without.
func timedFilms(rows [][]string, timed bool) []origin.Timed {
	type facts struct {
		names        []string
		years, began []int
		lengths      []int
	}
	all := map[string]*facts{}
	var order []string
	for _, r := range rows {
		id, v := r[0], r[2]
		f := all[id]
		if f == nil {
			f = &facts{}
			all[id] = f
			order = append(order, id)
		}
		switch r[1] {
		case "d":
			if m, ok := minutes(v); ok {
				f.lengths = append(f.lengths, m)
			}
		case "y", "z":
			if y, err := strconv.Atoi(v); err == nil && r[1] == "y" {
				f.years = append(f.years, y)
			} else if err == nil {
				f.began = append(f.began, y)
			}
		case "n":
			f.names = append(f.names, v)
		}
	}
	var out []origin.Timed
	for _, id := range order {
		f := all[id]
		f.lengths = slices.DeleteFunc(f.lengths, func(m int) bool { return m < leastFilm || m > mostFilm })
		if len(f.names) == 0 || timed && len(f.lengths) == 0 {
			continue
		}
		slices.Sort(f.names) // the service gives no order, and the same films must give the same file
		w := origin.Timed{Names: f.names, Years: premiere(f.years, f.began)}
		if timed {
			w.Least, w.Most = slices.Min(f.lengths), slices.Max(f.lengths)
		}
		out = append(out, w)
	}
	return out
}
