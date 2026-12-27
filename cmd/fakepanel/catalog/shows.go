package catalog

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"time"
)

type seriesLang struct {
	code         string
	weight, demo float64
	cats         map[string]string
}

var seriesLangs = []seriesLang{
	{"EN", 32, 62, map[string]string{
		"drama": "SERIES | EN - DRAMA", "facts": "SERIES | EN - DOCUMENTARY", "comedy": "SERIES | EN - COMEDY",
		"anime": "SERIES | EN - ANIME", "action": "SERIES | EN - ACTION", "new": "SERIES | EN - NEW RELEASES",
		"classic": "SERIES | EN - CLASSIC SERIES", "kids": "SERIES | EN - KIDS", "scary": "SERIES | EN - SCI-FICTION",
		"": "SERIES | EN - TV SHOWS",
	}},
	{"FR", 11, 8, map[string]string{
		"drama": "SERIES | FR - DRAME", "comedy": "SERIES | FR - COMÉDIE", "action": "SERIES | FR - ACTION",
		"anime": "SERIES | FR - ANIME", "facts": "SERIES | FR - DOCUMENTAIRE", "kids": "SERIES | FR - ENFANTS",
		"": "SERIES | FR - LATEST SERIES",
	}},
	{"DE", 9, 8, single("SERIES | DEUTSCH")},
	{"AR", 8, 2, map[string]string{"drama": "SERIES | ARABIC", "": "SERIES | ARABIC [EN]"}},
	{"ES", 6, 6, single("SERIES | SPANISH")},
	{"EAR", 6, 3, map[string]string{"anime": "SERIES | MULTI-LANG - ANIME", "": "SERIES | MULTI-LANG - SERIES"}},
	{"IT", 5, 3, single("SERIES | ITALY")},
	{"TR", 3, 1, single("SERIES | TURKISH")},
	{"PT", 3, 2, single("SERIES | PORTUGAL")},
	{"SW", 2, 0.5, single("SERIES | SWEDEN")},
	{"KO", 2, 1, single("SERIES | KOREAN")},
	{"IN", 2, 1, single("SERIES | INDIAN")},
	{"CH", 1.8, 0.3, single("SERIES | CHINA SERIES")},
	{"ALB", 1.5, 0.3, single("SERIES | ALBANIA")},
	{"GR", 1.3, 0.3, single("SERIES | GREECE")},
	{"MY", 1.3, 0.2, single("SERIES | MALAYSIA")},
	{"EXYU", 1.1, 0.2, single("SERIES | EXYU")},
	{"JP", 1, 0.3, single("SERIES | JAPAN")},
	{"NL", 0.6, 0.5, single("SERIES | NETHERLAND")},
	{"PL", 0.6, 0.4, single("SERIES | POLISH")},
	{"", 0.3, 2, single("Uncategorized")},
}

func (c *Catalog) buildShows(used map[string]bool) {
	target, shows := 51000, 0
	if c.Scale == Demo {
		target, shows = 600, 150
	}
	r := c.rng("shows")
	weights := make([]float64, len(seriesLangs))
	total := 0.0
	for i, l := range seriesLangs {
		weights[i] = l.weight
		if c.Scale == Demo {
			weights[i] = l.demo
		}
		total += weights[i]
	}
	cats := map[string]*Category{}
	for _, l := range seriesLangs {
		for _, bucket := range []string{"new", "drama", "comedy", "action", "scary", "facts", "kids", "anime", "classic", ""} {
			if name, ok := l.cats[bucket]; ok {
				c.category(&c.SeriesCategories, cats, name, 1)
			}
		}
	}

	c.Shows = make([]*Show, 0, target*2/3)
	c.Series = make([]*Series, 0, target)
	for len(c.Series) < target && (shows == 0 || len(c.Shows) < shows) {
		s := &Show{Year: c.yearFor(r), Genre: pickGenre(r), Rating: rating(r)}
		if s.Year < 1955 {
			s.Year += 30
		}
		s.Name, s.adj, s.noun = title(r, used)
		if chance(r, 0.45) {
			s.Second = pickGenre(r)
		}
		s.Plot = plot(r)
		s.Cast = cast(r, 4+r.IntN(3))
		if chance(r, 0.4) {
			s.Director = fullName(r)
		}
		s.Art = ArtHash("show", s.Name, fmt.Sprint(s.Year))
		s.Cast = starring(s.Art, s.Cast)
		s.Seasons = seasons(r, s)
		s.Runtime = pick(r, []int{0, 0, 45, 45, 24, 60, 30, 50, 43})
		c.Shows = append(c.Shows, s)
		c.artShow[s.Art] = s

		n := copiesPerFilm(r)
		if len(c.Shows) <= 6 && c.Scale == Demo {
			n = 3
		}
		var langs []int
		if c.Scale == Demo && chance(r, 0.8) {
			langs = append(langs, 0)
		}
		for tries := 0; len(langs) < n && tries < 40; tries++ {
			if i := weighted(r, weights, total); !slices.Contains(langs, i) {
				langs = append(langs, i)
			}
		}
		for _, li := range langs {
			if len(c.Series) >= target {
				break
			}
			l := seriesLangs[li]
			row := &Series{ID: firstSeriesID + len(c.Series), Show: s, Lang: l.code}
			row.Added = c.Now.Unix() - int64(r.IntN(300))*86400
			row.Modified = c.Now.Unix() - int64(r.IntN(60))*86400 - int64(r.IntN(86400))
			if s.Rating > 0 {
				row.Rating = fmt.Sprintf("%.1f", s.Rating)
			} else {
				row.Rating = "0"
			}
			row.NoCover = chance(r, 0.002)
			bucket := genreBucket(s.Genre)
			switch {
			case s.Genre == Animation:
				bucket = "anime"
			case s.Year >= c.Now.Year()-1:
				bucket = "new"
			case s.Year < 1995:
				bucket = "classic"
			}
			name, ok := l.cats[bucket]
			if !ok {
				name = l.cats[""]
			}
			row.Cat = cats[name]
			row.Name = seriesName(r, l.code, s)
			c.Series = append(c.Series, row)
		}
	}
}

func seasons(r *rand.Rand, s *Show) []int {
	n := 1
	switch x := r.Float64(); {
	case x < 0.45:
		n = 1
	case x < 0.7:
		n = 2
	case x < 0.85:
		n = 3
	default:
		n = 4 + r.IntN(5)
	}
	per := 6 + r.IntN(8)
	if s.Genre == Animation || s.Genre == Comedy {
		per = 10 + r.IntN(14)
	}
	out := make([]int, n)
	for i := range out {
		out[i] = per
	}
	return out
}

func seriesName(r *rand.Rand, lang string, s *Show) string {
	name := translate(lang, s.Name, s.adj, s.noun)
	tag := ""
	switch x := r.Float64(); {
	case x < 0.05:
		tag = " [MULTI-SUB]"
	case x < 0.06:
		tag = " [MULTI-SUB-AUDIO]"
	case x < 0.065 && lang == "FR":
		tag = " VOSTFR"
	}
	if s.Year > 0 && chance(r, 0.03) {
		tag = fmt.Sprintf(" (%d)", s.Year) + tag
	}
	if lang == "" {
		return name + tag
	}
	out := lang + " - " + name + tag
	if chance(r, 0.001) {
		out = "'" + out // a stray quote some rows really have
	}
	return out
}

// Episode is one episode of a series row.
type Episode struct {
	ID       int
	Season   int
	Number   int
	Title    string
	Name     string
	Plot     string
	Aired    string
	Ext      string
	Added    int64
	NoStill  bool
	StillArt string
}

// Episodes lists a series row's episodes, season by season. They are generated
// on demand and are the same every time.
func (c *Catalog) Episodes(s *Series) []Episode {
	r := c.Seeded("episodes", s.ID)
	sh := s.Show
	first := time.Date(sh.Year, time.Month(1+r.IntN(10)), 1+r.IntN(27), 0, 0, 0, 0, time.UTC)
	ext := "mkv"
	if chance(r, 0.5) {
		ext = "mp4"
	}
	var out []Episode
	n := 0
	for si, count := range sh.Seasons {
		air := first.AddDate(si, 0, 0)
		for e := 1; e <= count && n < EpisodesPerSeries-1; e++ {
			n++
			// Every copy of a show names an episode alike.
			nr := c.rng(fmt.Sprintf("episode-name/%s/%d/%d", sh.Art, si+1, e))
			name := pick(nr, episodeNames)
			if si == 0 && e == 1 {
				name = "Pilot"
			}
			ep := Episode{
				ID: s.ID*EpisodesPerSeries + n, Season: si + 1, Number: e, Name: name,
				Title: fmt.Sprintf("%s - S%02dE%02d - %s", s.Name, si+1, e, name),
				Ext:   ext, Added: s.Added - int64((len(sh.Seasons)-si)*86400),
				StillArt: ArtHash("still", sh.Art, fmt.Sprint(si+1), fmt.Sprint(e)),
				NoStill:  chance(r, 0.06),
			}
			if d := air.AddDate(0, 0, 7*(e-1)); d.Before(c.Now) {
				ep.Aired = d.Format("2006-01-02")
			}
			if !chance(r, 0.08) {
				ep.Plot = plot(nr)
			}
			out = append(out, ep)
		}
	}
	return out
}

// SeriesOfEpisode returns the series row an episode id belongs to, or nil.
func (c *Catalog) SeriesOfEpisode(id int) (*Series, *Episode) {
	s := c.SeriesRow(id / EpisodesPerSeries)
	if s == nil {
		return nil, nil
	}
	for _, e := range c.Episodes(s) {
		if e.ID == id {
			return s, &e
		}
	}
	return nil, nil
}

// GenreList is the comma-separated genre text a provider row carries.
func GenreList(a, b Genre) string {
	if b == 0 || b == a {
		return a.Name()
	}
	return strings.Join([]string{a.Name(), b.Name()}, ", ")
}
