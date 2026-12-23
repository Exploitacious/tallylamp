package guide

import (
	"strings"

	"github.com/Exploitacious/tallylamp/internal/text"
)

// rating is a rating as it is printed, and the age it begins at.
type rating struct {
	label string
	age   int
}

// ratings are the ones that are understood. A program stores its place in here, and a
// saved guide too: add at the end.
var ratings = [...]rating{
	{},
	{"TV-Y", 0}, {"TV-Y7", 7}, {"TV-G", 0}, {"TV-PG", 10}, {"TV-14", 14}, {"TV-MA", 17}, // United States
	{"G", 0}, {"PG", 10}, {"PG-13", 13}, {"R", 17}, {"NC-17", 18}, // films there
	{"U", 0}, {"PG", 8}, {"12", 12}, {"12A", 12}, {"15", 15}, {"18", 18}, {"R18", 18}, // United Kingdom
	{"C", 0}, {"C8", 8}, {"G", 0}, {"PG", 10}, {"14+", 14}, {"18+", 18}, // Canada
	{"8", 8}, {"16", 16}, // Ireland, with the British ones
	{"Adults only", 18},
}

var adultsOnly = uint8(len(ratings) - 1)

// A system is a country's. Where a program carries several, the one for television
// speaks about what is shown, cuts and all, and goes first.
type ratingSystem struct {
	known  bool
	rank   int
	values map[string]uint8 // by folded value without spaces
}

func values(from int, names ...string) map[string]uint8 {
	m := map[string]uint8{}
	for i, list := range names {
		for name := range strings.SplitSeq(list, " ") {
			m[name] = uint8(from + i)
		}
	}
	return m
}

var (
	usTV   = ratingSystem{true, 60, values(1, "tvy", "tvy7 tvy7fv", "tvg", "tvpg", "tv14", "tvma")}
	usFilm = ratingSystem{true, 50, values(7, "g", "pg", "pg13", "r", "nc17 x")}
	uk     = ratingSystem{true, 40, values(12, "u uc", "pg", "12", "12a", "15", "18", "r18")}
	canada = ratingSystem{true, 30, values(19, "c", "c8", "g", "pg", "14plus 14", "18plus 18")}
	irish  = ratingSystem{true, 20, map[string]uint8{"0": 12, "1": 12, "g": 12, "8": 25, "pg": 13, "12": 14, "12a": 15, "15": 16, "15a": 16, "16": 26, "18": 17}}
	unsaid = ratingSystem{true, 10, nil} // no system: the value tells
)

var systems = map[string]ratingSystem{
	"usaparentalrating": usTV, "vchip": usTV, "tvpg": usTV, "tvparentalguidelines": usTV,
	"motionpictureassociation": usFilm, "motionpictureassociationofamerica": usFilm, "mpaa": usFilm, "mpa": usFilm,
	"britishboardoffilmclassification": uk, "bbfc": uk, "uk": uk, "ukcontentprovider": uk,
	"canadianparentalrating": canada, "chvrs": canada, "agvot": canada,
	"ie": irish, "ifco": irish, "": unsaid,
}

func systemOf(name string) ratingSystem {
	return systems[text.Glue(text.Fold(name))]
}

// ratingOf reads a value; rank 0 is one that says nothing.
func ratingOf(s ratingSystem, value string) (index uint8, rank int) {
	v := text.Glue(text.Fold(value))
	if s.values != nil {
		if i, ok := s.values[v]; ok {
			return i, s.rank
		}
		return 0, 0
	}
	for _, in := range []ratingSystem{usTV, usFilm, uk} {
		if i, ok := in.values[v]; ok {
			return i, s.rank
		}
	}
	return 0, 0
}
