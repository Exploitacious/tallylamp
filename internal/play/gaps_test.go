package play

import (
	"testing"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// season makes the episodes of one season; a name stands for the file of the number.
func season(n int, numbers ...int) []model.Episode {
	var out []model.Episode
	for _, x := range numbers {
		out = append(out, model.Episode{Season: n, Number: x})
	}
	return out
}

func count(from, to int) (out []int) {
	for i := from; i <= to; i++ {
		out = append(out, i)
	}
	return out
}

func file(e model.Episode, raw string) model.Episode {
	e.Copies = []model.Copy{{RawName: raw}}
	return e
}

func TestEpisodesThatAreMissing(t *testing.T) {
	join := func(all ...[]model.Episode) (out []model.Episode) {
		for _, x := range all {
			out = append(out, x...)
		}
		return out
	}
	for name, c := range map[string]struct {
		eps  []model.Episode
		at   int // the one that is playing; the next one is after it
		want string
	}{
		"nothing missing":       {season(1, 1, 2, 3), 0, ""},
		"one":                   {season(1, 1, 3, 4, 5), 0, "Episode 2 is not in the library. Episode 3 is next."},
		"two":                   {season(1, 1, 4), 0, "Episodes 2 and 3 are not in the library. Episode 4 is next."},
		"several":               {season(1, 1, 2, 6, 7), 1, "Episodes 3 to 5 are not in the library. Episode 6 is next."},
		"the next season":       {join(season(1, 1, 2, 3), season(2, 1, 2)), 2, ""},
		"its first one missing": {join(season(1, 1, 2, 3), season(2, 2, 3)), 2, "Episode 1 of season 2 is not in the library. Episode 2 is next."},
		"its first two":         {join(season(1, count(1, 8)...), season(2, 3, 4)), 7, "Episodes 1 and 2 of season 2 are not in the library. Episode 3 is next."},
		"a season missing":      {join(season(1, 1, 2), season(3, 1, 2)), 1, "Season 2 is not in the library. Season 3 is next."},

		"counts on from season to season": {join(season(1, count(1, 12)...), season(2, count(13, 24)...)), 11, ""},
		"counts on, with a hole":          {join(season(1, count(1, 12)...), season(2, count(14, 24)...)), 11, ""},
		"every season begins at two":      {join(season(1, 2, 3, 4), season(2, 2, 3, 4)), 2, ""},
		"begins with a zero":              {season(1, 0, 1, 2), 0, ""},
		"season and episode in one":       {join(season(1, 101, 102), season(2, 201, 202)), 1, ""},
		"days of a year":                  {season(2024, 3, 4, 5, 8, 9, 12, 15, 16, 19, 22), 2, ""},
		"dates":                           {season(1, 20240105, 20240112), 0, ""},
		"every other one is elsewhere":    {season(1, 1, 3, 5, 7, 9, 11, 13), 2, ""},
		"years as seasons":                {join(season(1998, 1, 2), season(2005, 1, 2)), 1, ""},
		"specials":                        {season(0, 1, 5), 0, ""},

		"two in one file": {[]model.Episode{
			file(model.Episode{Season: 1, Number: 1}, "EN - Harbor Dogs - S01E01-E02 - Pilot"), {Season: 1, Number: 3}}, 0, ""},
		"two in one file, without a dash": {[]model.Episode{
			file(model.Episode{Season: 1, Number: 1}, "Harbor.Dogs.S01E01E02.1080p"), {Season: 1, Number: 3}}, 0, ""},
		"two in one file, the old way": {[]model.Episode{
			file(model.Episode{Season: 1, Number: 1}, "Harbor Dogs 1x01-02"), {Season: 1, Number: 3}}, 0, ""},
		"filed under its second number": {[]model.Episode{
			{Season: 1, Number: 1}, file(model.Episode{Season: 1, Number: 3}, "S01E02 & E03")}, 0, ""},
		"two in one file, and one missing": {[]model.Episode{
			file(model.Episode{Season: 1, Number: 1}, "S01E01E02"), {Season: 1, Number: 4}}, 0, "Episode 3 is not in the library. Episode 4 is next."},
		"a name that begins with a number": {[]model.Episode{
			file(model.Episode{Season: 1, Number: 5}, "Harbor Dogs - S01E05 - 6 Days"), {Season: 1, Number: 7}}, 0, "Episode 6 is not in the library. Episode 7 is next."},
		"a number that is not the next": {[]model.Episode{
			file(model.Episode{Season: 1, Number: 1}, "S01E01 - E24 The Return"), {Season: 1, Number: 3}}, 0, "Episode 2 is not in the library. Episode 3 is next."},
	} {
		if got := gap(c.eps, c.at, c.at+1); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
