package play

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// A next episode that is not the next number is said, not skipped. The provider's
// numbers are all there is to go by, and they are not always counted from one, so
// where they can mean something else nothing is said:
//   - one file can hold two episodes ("S01E01-E02");
//   - some shows count on from season to season, or begin every season elsewhere;
//   - dates and the like are no numbers to miss one of.

const (
	gapMost  = 26   // more numbers than a season has: another way of counting
	dates    = 1000 // from here on an episode's number is a date
	years    = 100  // and a season's is a year
	stepsFew = 6    // with fewer steps than this in a show, one gap says nothing about how it counts
)

// double finds two or three episodes in one file: "S01E01E02", "S01E01-E02", "1x01-02", "E01 & 02".
var double = regexp.MustCompile(`(?i)(?:\bE(?:P|PS|PISODES?)?\.?\s?|\bS\d{1,2}\s?E|\b\d{1,2}x)(\d{1,4})(?:\s?(?:-|–|&|\+)?\s?E(?:P\.?)?|-|–|\s?[&+]\s?)(\d{1,4})\b`)

// span is the first and the last number an episode's file holds.
func span(e *model.Episode) (from, to int) {
	from, to = e.Number, e.Number
	for i := range e.Copies {
		x := double.FindStringSubmatch(e.Copies[i].RawName)
		if x == nil {
			continue
		}
		a, _ := strconv.Atoi(x[1]) // four digits at most
		b, _ := strconv.Atoi(x[2])
		if b > a && b-a <= 2 && a <= e.Number && e.Number <= b {
			from, to = min(from, a), max(to, b)
		}
	}
	return from, to
}

// gap says which episodes between one and the next are not in the library, and which
// one is next; "" when none are missing or nobody can tell.
func gap(eps []model.Episode, i, next int) string {
	a, b := &eps[i], &eps[next]
	if a.Season <= 0 || b.Season <= 0 || a.Number <= 0 || b.Number <= 0 || b.Number >= dates || b.Season >= years || !counts(eps) {
		return ""
	}
	_, last := span(a)
	first, _ := span(b)
	what := ""
	switch {
	case a.Season == b.Season:
		what = numbers("Episode", last+1, first-1, "")
	case b.Season > a.Season+1:
		if what = numbers("Season", a.Season+1, b.Season-1, ""); what != "" {
			return what + fmt.Sprintf(" Season %d is next.", b.Season)
		}
	case first > last: // it may count on from the season before, or from anywhere
	case first == lowest(eps, a.Season): // every season begins there
	default:
		what = numbers("Episode", 1, first-1, fmt.Sprintf(" of season %d", b.Season))
	}
	if what == "" {
		return ""
	}
	return what + fmt.Sprintf(" Episode %d is next.", b.Number)
}

// numbers says that some are missing: "Episodes 2 to 4 are not in the library."
func numbers(what string, from, to int, of string) string {
	switch n := to - from + 1; {
	case n <= 0 || n > gapMost:
		return ""
	case n == 1:
		return fmt.Sprintf("%s %d%s is not in the library.", what, from, of)
	case n == 2:
		return fmt.Sprintf("%ss %d and %d%s are not in the library.", what, from, to, of)
	default:
		return fmt.Sprintf("%ss %d to %d%s are not in the library.", what, from, to, of)
	}
}

// counts reports whether the numbers of a show follow each other. When every other
// step leaves some out, that is how it is numbered.
func counts(eps []model.Episode) bool {
	steps, holes := 0, 0
	for i := 1; i < len(eps); i++ {
		if eps[i].Season != eps[i-1].Season || eps[i].Season <= 0 {
			continue
		}
		_, last := span(&eps[i-1])
		first, _ := span(&eps[i])
		steps++
		if first > last+1 {
			holes++
		}
	}
	return steps < stepsFew || holes*3 <= steps
}

// lowest is the first number of a season.
func lowest(eps []model.Episode, season int) int {
	i := slices.IndexFunc(eps, func(e model.Episode) bool { return e.Season == season })
	from, _ := span(&eps[i])
	return from
}
