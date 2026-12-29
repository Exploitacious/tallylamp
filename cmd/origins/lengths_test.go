package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/origin"
)

func TestTimedFilms(t *testing.T) {
	// Only the service can leave out a length that is struck out there, so all that can be seen here is that it is asked to.
	if !strings.Contains(aboutLength, "MINUS { ?s wikibase:rank wikibase:DeprecatedRank }") {
		t.Error("struck out lengths are asked for too")
	}
	length := func(id, amount, unit string) []string { return []string{id, "d", amount + " " + entity + unit} }
	name := func(id, n string) []string { return []string{id, "n", n} }
	year := func(id, k, y string) []string { return []string{id, k, y} }
	got := timedFilms([][]string{
		name("a", "The Harbor"), name("a", "Le Port"), year("a", "y", "1990"), year("a", "y", "1991"), year("a", "y", "2015"),
		length("a", "1.5", "Q25235"), length("a", "6300", "Q11574"), length("a", "102", "Q7727"),
		length("a", "4", "Q7727"), length("a", "900", "Q7727"), length("a", "200", "Q11573"),
		name("b", "Night Bus"), year("b", "z", "2001"), length("b", "20", "Q7727"),
		name("c", "Late Ferry"), length("c", "19", "Q7727"), // a short film shorter than any that is kept
		name("d", "Old Reel"), length("d", "300", "Q7727"), length("d", "301", "Q7727"),
		length("e", "90", "Q7727"), // no name
		name("f", "Long Winter"), length("f", "soon", "Q7727"), length("f", "NaN", "Q7727"), length("f", "1e300", "Q25235"),
	}, true)
	want := []origin.Timed{
		{Names: []string{"Le Port", "The Harbor"}, Years: []int{1990, 1991}, Least: 90, Most: 105},
		{Names: []string{"Night Bus"}, Years: []int{2001}, Least: 20, Most: 20},
		{Names: []string{"Old Reel"}, Least: 300, Most: 300},
	}
	if !slices.EqualFunc(got, want, func(a, b origin.Timed) bool {
		return slices.Equal(a.Names, b.Names) && slices.Equal(a.Years, b.Years) && a.Least == b.Least && a.Most == b.Most
	}) {
		t.Errorf("read %+v, want %+v", got, want)
	}
	// A film without a length is told by its names and years alone.
	got = timedFilms([][]string{name("g", "Wet Summer"), year("g", "y", "1991"), year("h", "y", "1992")}, false)
	if len(got) != 1 || !slices.Equal(got[0].Names, []string{"Wet Summer"}) || !slices.Equal(got[0].Years, []int{1991}) || got[0].Least != 0 || got[0].Most != 0 {
		t.Errorf("read %+v of a film that nobody has timed", got)
	}
}
