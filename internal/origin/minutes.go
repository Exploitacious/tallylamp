package origin

import (
	_ "embed"
	"slices"
	"sync"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// How long films run is a table of its own beside that of the languages: Wikidata's duration (CC0),
// made by cmd/origins -lengths. A provider lists another film under a film's name often enough, and
// only the length gives it away.

//go:embed lengths.bin
var lengthsFile string

// timetable is sorted like table: by hash, then by year. One name and year is one row: films that
// share it and differ by more than a cut does are the row of zeros. So is the year of a film that nobody
// has timed, where one of its name from the year before or after has a length that is not to be borrowed.
// A short film beside a longer one of its name does not count: nobody means it, and it would leave the
// well-known one without a length.
type timetable struct {
	hash        []uint32
	year        []uint8  // years since firstYear; 0: nobody says when
	least, most []uint16 // minutes
}

// timings unfolds the table on first use, as loaded does.
var timings = sync.OnceValues(func() (*timetable, error) { return unpackLengths(lengthsFile) })

// Minutes is how long a film runs: the shortest and the longest of what Wikidata says of its cuts, which is mostly one
// length twice. The year counts as it does in Of. Zeros when nobody knows, and when films that share the name and the year differ.
func Minutes(kind model.TitleKind, year int, names ...string) (least, most int) {
	if kind != model.Film {
		return 0, 0
	}
	t, err := timings()
	if err != nil {
		return 0, 0 // a damaged file says nothing; TestTheLengths fails for it
	}
	for _, n := range names {
		if least, most, ok := t.of(key(kind, n), year); ok {
			return least, most
		}
	}
	return 0, 0
}

// of is the length under a name; ok says that the table has the name at all, for that year.
func (t *timetable) of(h uint32, year int) (least, most int, ok bool) {
	at, ok := slices.BinarySearch(t.hash, h)
	if !ok {
		return 0, 0, false
	}
	end := at
	for end < len(t.hash) && t.hash[end] == h {
		end++
	}
	var said ends
	want := year - firstYear
	for _, by := range [...]int{0, 1} { // one year off counts only when the exact one is not there
		for i := at; i < end; i++ {
			if y := int(t.year[i]); year == 0 || y != 0 && max(y-want, want-y) <= by {
				said.add(int(t.least[i]), int(t.most[i]))
				ok = true
			}
		}
		if said.n > 0 {
			break
		}
	}
	if said.n == 0 {
		return 0, 0, false
	}
	least, most = said.minutes()
	return least, most, ok
}

// feature is the length from which a film is not a short one.
const feature = 40

// ends gathers what several films say of one name: how far apart their shortest cuts are, and their longest.
type ends struct {
	n                    int
	differ, long         bool // long: what is kept is of films, not of short ones
	low, lows, highs, up int  // the least and the most of the shortest cuts, then of the longest
}

func (e *ends) add(least, most int) {
	if long := most >= feature; most > 0 && long != e.long {
		if e.low > 0 && !long {
			return
		}
		e.low, e.long = 0, long // what the short ones said goes
	}
	switch {
	case most == 0:
		e.differ = true
	case e.low == 0:
		e.low, e.lows, e.highs, e.up = least, least, most, most
	default:
		e.low, e.lows, e.highs, e.up = min(e.low, least), max(e.lows, least), min(e.highs, most), max(e.up, most)
	}
	e.n++
}

// minutes is the length they agree on, or zeros.
func (e *ends) minutes() (least, most int) {
	if e.differ || !alike(e.low, e.lows) || !alike(e.highs, e.up) {
		return 0, 0
	}
	return e.low, e.up
}

// alike says that the longer of two lengths still fits after the shorter: at most 3 percent and 4 minutes more.
func alike(shorter, longer int) bool { return longer*100 <= shorter*103+400 }
