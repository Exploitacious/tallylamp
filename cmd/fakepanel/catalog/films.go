package catalog

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
)

// vodLang is one language a copy can be in, with its share of rows.
type vodLang struct {
	code         string // name prefix; "" for none
	weight, demo float64
	// cats maps a bucket to a category name; "" is the catch-all.
	cats map[string]string
}

func single(name string) map[string]string { return map[string]string{"": name} }

var vodLangs = []vodLang{
	{"EN", 20.5, 58, map[string]string{
		"latest": "VOD | EN - LATEST MOVIES", "drama": "VOD | EN - DRAMA & ROMANCE",
		"scary": "VOD | EN - THRILLER & HORROR", "comedy": "VOD | EN - COMEDY",
		"action": "VOD | EN - ACTION & WAR", "facts": "VOD | EN - HISTORY & DOCUMENTARY",
		"kids": "VOD | EN - KIDS & FAMILY", "4k": "VOD | EN - MOVIES 4K", "anime": "VOD | EN - ANIME",
		"top": "VOD | EN - TOP 100", "": "VOD | EN - CLASSICS",
	}},
	{"FR", 11, 8, map[string]string{
		"latest": "VOD | FR - LATEST MOVIES", "drama": "VOD | FR - DRAMA & ROMANCE",
		"comedy": "VOD | FR - COMÉDIE", "action": "VOD | FR - ACTION & WAR",
		"scary": "VOD | FR - HORREUR & THRILLER", "4k": "VOD | FR - FILMS 4K", "": "VOD | FR - ANIME & MANGA",
	}},
	{"DE", 8.5, 8, map[string]string{
		"latest": "VOD | DE - NEUE FILME", "drama": "VOD | DE - DRAMA & ROMANTIK",
		"scary": "VOD | DE - HORROR & THRILLER", "action": "VOD | DE - AKTION & KRIMI",
		"comedy": "VOD | DE - KOMÖDIE", "kids": "VOD | DE - FAMILIE & KINDER", "": "VOD | DE - KLASSIKER",
	}},
	{"EAR", 5.8, 3, single("VOD | MULTI-LANG 2020 AND BEYOND")},
	{"ALB", 4.7, 2, map[string]string{"latest": "VOD | ALB - FILMA TË RINJ", "": "VOD | ALB - ALBANIA"}},
	{"IT", 4.6, 3, map[string]string{
		"latest": "VOD | IT - ULTIMI FILM", "comedy": "VOD | IT - COMMEDIA",
		"scary": "VOD | IT - HORROR & THRILLER", "drama": "VOD | IT - DRAMMATICO & ROMANTICO", "": "VOD | IT - CLASSICI",
	}},
	{"PT", 4.5, 2, single("VOD | PORTUGAL")},
	{"IN", 4.4, 2, map[string]string{"latest": "VOD | IN | TAMIL", "drama": "VOD | IN | TELUGU", "": "VOD | SOUTH INDIAN"}},
	{"ES", 3.6, 5, map[string]string{"latest": "VOD | LATINO", "": "VOD | SPANISH"}},
	{"BR", 3, 1, single("VOD | BRAZIL")},
	{"TR", 2.8, 1, single("VOD | TURKISH")},
	{"BG", 2.7, 1, single("VOD | BULGARIAN FILMS [BG]")},
	{"AR", 2.6, 2, map[string]string{"latest": "VOD | AR - أفلام جديدة", "": "VOD | ARABIC FILMS [ASIA]"}},
	{"IR", 1.9, 0.5, single("VOD | PERSIAN")},
	{"PL", 1.8, 0.5, single("VOD | Polish")},
	{"", 1.7, 3, single("Uncategorized")},
	{"ID", 1.2, 0.3, single("VOD | INDONESIA")},
	{"NL", 1.2, 0.5, single("VOD | NETHERLAND")},
	{"JP", 1, 0.3, single("VOD | JAPAN")},
	{"MY", 0.9, 0.2, single("VOD | MALAYSIA")},
	{"CH", 0.9, 0.2, single("VOD | CHINA")},
	{"GR", 0.8, 0.3, single("VOD | GREECE")},
	{"EXYU", 0.8, 0.2, single("VOD | EX-YU")},
	{"KO", 0.6, 0.3, single("VOD | KOREA")},
	{"KU", 0.6, 0.1, single("VOD | KURDISH FILMS")},
	{"DK", 0.5, 0.2, single("VOD | DENMARK")},
	{"SW", 0.4, 0.2, single("VOD | SWEDEN")},
}

// genre weights for films.
var filmGenres = []struct {
	g Genre
	w float64
}{
	{Drama, 22}, {Comedy, 16}, {Thriller, 11}, {Action, 10}, {Horror, 8}, {Romance, 7},
	{Documentary, 6}, {Crime, 4}, {SciFi, 4}, {Animation, 4}, {Family, 3}, {Adventure, 2},
	{War, 1}, {History, 1}, {Fantasy, 1}, {Mystery, 1},
}

func pickGenre(r *rand.Rand) Genre {
	total := 0.0
	for _, f := range filmGenres {
		total += f.w
	}
	x := r.Float64() * total
	for _, f := range filmGenres {
		if x -= f.w; x < 0 {
			return f.g
		}
	}
	return Drama
}

func genreBucket(g Genre) string {
	switch g {
	case Drama, Romance:
		return "drama"
	case Thriller, Horror, Mystery:
		return "scary"
	case Comedy:
		return "comedy"
	case Action, War, Adventure, Crime, SciFi:
		return "action"
	case Documentary, History:
		return "facts"
	case Family, Animation, Fantasy:
		return "kids"
	}
	return ""
}

// copiesPerFilm is how many language rows one film gets.
func copiesPerFilm(r *rand.Rand) int {
	switch x := r.Float64(); {
	case x < 0.62:
		return 1
	case x < 0.82:
		return 2
	case x < 0.91:
		return 3
	case x < 0.96:
		return 4
	case x < 0.99:
		return 5
	}
	return 7
}

func (c *Catalog) yearFor(r *rand.Rand) int {
	now := c.Now.Year()
	switch x := r.Float64(); {
	case x < 0.22:
		return now - r.IntN(2)
	case x < 0.55:
		return 2015 + r.IntN(max(now-2016, 1))
	case x < 0.80:
		return 2000 + r.IntN(15)
	case x < 0.92:
		return 1970 + r.IntN(30)
	}
	return 1925 + r.IntN(45)
}

func rating(r *rand.Rand) float32 {
	if chance(r, 0.12) {
		return 0
	}
	v := 6.1 + r.NormFloat64()*1.1
	v = min(max(v, 1.8), 9.2)
	return float32(int(v*10)) / 10
}

func weighted(r *rand.Rand, weights []float64, total float64) int {
	x := r.Float64() * total
	for i, w := range weights {
		if x -= w; x < 0 {
			return i
		}
	}
	return len(weights) - 1
}

func (c *Catalog) category(list *[]*Category, byName map[string]*Category, name string, firstID int) *Category {
	if cat := byName[name]; cat != nil {
		return cat
	}
	cat := &Category{ID: firstID + len(*list), Name: name}
	byName[name] = cat
	*list = append(*list, cat)
	return cat
}

func (c *Catalog) buildFilms(used map[string]bool) {
	// Demo counts films; full counts rows, as a provider lists them.
	target, films := 157000, 0
	if c.Scale == Demo {
		target, films = 2000, 600
	}
	r := c.rng("films")
	weights := make([]float64, len(vodLangs))
	total := 0.0
	for i, l := range vodLangs {
		weights[i] = l.weight
		if c.Scale == Demo {
			weights[i] = l.demo
		}
		total += weights[i]
	}
	cats := map[string]*Category{}
	// Providers list categories in their own order, not by use.
	for _, l := range vodLangs {
		for _, bucket := range []string{"latest", "drama", "comedy", "action", "scary", "facts", "kids", "4k", "anime", "top", ""} {
			if name, ok := l.cats[bucket]; ok {
				c.category(&c.FilmCategories, cats, name, 1)
			}
		}
	}

	c.Films = make([]*Film, 0, target*2/3)
	c.Movies = make([]*Movie, 0, target)
	top := 0
	for len(c.Movies) < target && (films == 0 || len(c.Films) < films) {
		f := &Film{Year: c.yearFor(r), Genre: pickGenre(r), Rating: rating(r)}
		f.Title, f.adj, f.noun = title(r, used)
		// Sequels share words with an earlier film.
		if len(c.Films) > 50 && chance(r, 0.04) {
			prev := c.Films[r.IntN(len(c.Films))]
			sequel := prev.Title + pick(r, []string{" 2", " 3", ": Part II", ": The Return"})
			if !used[strings.ToLower(sequel)] {
				used[strings.ToLower(sequel)] = true
				f.Title, f.adj, f.noun, f.Genre = sequel, -1, -1, prev.Genre
			}
		}
		f.Second = Genre(0)
		if chance(r, 0.55) {
			f.Second = pickGenre(r)
		}
		f.Plot = plot(r)
		f.Cast = cast(r, 3+r.IntN(3))
		f.Director = fullName(r)
		f.Art = ArtHash("film", f.Title, fmt.Sprint(f.Year))
		f.Cast = starring(f.Art, f.Cast)
		c.Films = append(c.Films, f)
		c.artFilm[f.Art] = f

		n := copiesPerFilm(r)
		if len(c.Films) <= 12 && c.Scale == Demo {
			n = 4 // the demo always has titles with several copies to merge
		}
		var langs []int
		if c.Scale == Demo && chance(r, 0.75) {
			langs = append(langs, 0) // most demo films have an English copy
		}
		for tries := 0; len(langs) < n && tries < 40; tries++ {
			if i := weighted(r, weights, total); !slices.Contains(langs, i) {
				langs = append(langs, i)
			}
		}
		for _, li := range langs {
			if len(c.Movies) >= target {
				break
			}
			l := vodLangs[li]
			m := &Movie{ID: firstMovieID + len(c.Movies), Film: f, Lang: l.code, Year: f.Year}
			switch x := r.Float64(); {
			case x < 0.009:
				m.Ext = "avi"
			case x < 0.50:
				m.Ext = "mp4"
			default:
				m.Ext = "mkv"
			}
			m.UHD = (l.code == "EN" || l.code == "FR") && f.Year >= 2015 && chance(r, 0.07)
			if m.UHD {
				m.Ext = "mkv"
			}
			m.Subs = l.code == "EN" && chance(r, 0.3)
			if m.Subs {
				m.Ext = "mkv"
			}
			if chance(r, 0.045) {
				m.Year = 0
			}
			m.NoPoster = chance(r, 0.007)
			if f.Rating > 0 {
				m.Rating = fmt.Sprintf("%.1f", f.Rating)
			} else {
				m.Rating = "0"
			}
			age := int64(r.IntN(400)) * 86400
			if f.Year >= c.Now.Year()-1 {
				age = int64(r.IntN(45)) * 86400
			}
			m.Added = c.Now.Unix() - age - int64(r.IntN(86400))

			ranked := l.code == "EN" && f.Rating >= 7.8 && top < 100 && chance(r, 0.4)
			bucket := genreBucket(f.Genre)
			switch {
			case ranked:
				bucket = "top"
			case m.UHD:
				bucket = "4k"
			case f.Year >= c.Now.Year()-1:
				bucket = "latest"
			case f.Genre == Animation && chance(r, 0.5):
				bucket = "anime"
			}
			name, ok := l.cats[bucket]
			if !ok {
				name = l.cats[""]
			}
			m.Cat = cats[name]
			if ranked {
				top++
				m.Name = fmt.Sprintf("%02d - %s - %d [Multi sub]", top, f.Title, f.Year)
				m.Subs, m.Ext = true, "mkv"
			} else {
				m.Name = movieName(r, l.code, f, m)
			}
			c.Movies = append(c.Movies, m)
		}
	}
	if c.Scale == Demo {
		c.showCopies(cats, used)
		c.foreign(cats, used)
		c.odd(cats, used)
	}
}

// The Glass Harbor comes in every flavor a provider has: what is labelled right and wrong, in
// three languages, so that choosing among copies can be tried. Its rows come last.
func (c *Catalog) showCopies(cats map[string]*Category, used map[string]bool) {
	f := &Film{Title: "The Glass Harbor", Year: c.Now.Year() - 1, Genre: Drama, Second: Mystery, Rating: 8.1, Director: "Ines Okafor", Cast: []string{"Mara Lind", "Tobias Renn", "June Adeyemi"},
		Plot: "A glassblower returns to the harbor town that forgot her, and finds that every window in it was hers.", adj: -1, noun: -1}
	used[strings.ToLower(f.Title)] = true
	f.Art = ArtHash("film", f.Title, fmt.Sprint(f.Year))
	c.Films, c.artFilm[f.Art] = append(c.Films, f), f
	for _, x := range []struct{ lang, cat, tag, reel, ext string }{
		{"EN", "VOD | EN - MOVIES 4K", " [4K]", "hdr", "mkv"},
		{"EN", "VOD | EN - LATEST MOVIES", "", "full", "mkv"},
		{"EN", "VOD | EN - DRAMA & ROMANCE", " [MULTI-SUB]", "", "mp4"},
		{"DE", "VOD | DE - NEUE FILME", " [4K]", "german", "mkv"}, // it is not
		{"FR", "VOD | FR - LATEST MOVIES", "", "", "mp4"},
	} {
		c.Movies = append(c.Movies, &Movie{ID: firstMovieID + len(c.Movies), Film: f, Lang: x.lang, Year: f.Year, Ext: x.ext, Reel: x.reel, Rating: "8.1", Added: c.Now.Unix() - 86400, Cat: cats[x.cat],
			UHD: x.reel == "hdr", Subs: x.tag == " [MULTI-SUB]", Name: fmt.Sprintf("%s - %s - %d%s", x.lang, f.Title, f.Year, x.tag)})
	}
}

// Providers file films from everywhere as English. The label of these says nothing: one has no
// subtitles, one has them, and one is dubbed. The provider's own look at the files tells what is
// spoken in each.
func (c *Catalog) foreign(cats map[string]*Category, used map[string]bool) {
	for _, x := range []struct{ title, tag, reel, plot string }{
		{"The Snow Orchard", " [Dubbed]", "full", "A village keeps its apple trees under glass, and a stranger who knows why."},
		{"The Paper Ferry", "", "korean", "A ferryman folds a paper boat for every passenger. On the last crossing of the year one of them asks for it back."},
		{"Lanterns over Kordon", " [MULTI-SUB]", "turkish", "Two sisters run the last lantern shop on the quay, and have not agreed on anything for thirty years."},
	} {
		f := &Film{Title: x.title, Year: c.Now.Year() - 1, Genre: Drama, Second: Romance, Rating: 7.9, Director: "Ines Okafor", Cast: []string{"Mara Lind", "Tobias Renn"}, Plot: x.plot, adj: -1, noun: -1}
		used[strings.ToLower(f.Title)] = true
		f.Art = ArtHash("film", f.Title, fmt.Sprint(f.Year))
		c.Films, c.artFilm[f.Art] = append(c.Films, f), f
		c.Movies = append(c.Movies, &Movie{ID: firstMovieID + len(c.Movies), Film: f, Lang: "EN", Year: f.Year, Ext: "mkv", Reel: x.reel, Rating: "7.9", Added: c.Now.Unix() - 2*86400,
			Cat: cats["VOD | EN - LATEST MOVIES"], Subs: x.reel == "turkish", Name: fmt.Sprintf("EN - %s - %d%s", x.title, f.Year, x.tag)})
	}
}

// Providers list another movie under a movie's name. The Tin Meridian has two versions, and the
// second one, with the better picture, is another movie that runs four times as long. The only
// version of Small Hours in Vell is one like that. The films themselves run 2 minutes, which only a
// table of film lengths can say (TALLYLAMP_LENGTHS). Their rows come last, and they are not among
// Films: what counts films, and the guide that draws from them, stays as it was.
func (c *Catalog) odd(cats map[string]*Category, used map[string]bool) {
	for _, x := range []struct {
		title, plot string
		reels       []string
	}{
		{"The Tin Meridian", "A surveyor finds that the line she draws each morning has moved by night.", []string{"feature", "stranger"}},
		{"Small Hours in Vell", "The baker of Vell is awake before everybody, and has noticed who else is.", []string{"stranger"}},
	} {
		f := &Film{Title: x.title, Year: c.Now.Year() - 7, Genre: Drama, Second: Mystery, Rating: 5.2, Director: "Ines Okafor", Cast: []string{"Mara Lind", "Tobias Renn"}, Plot: x.plot, adj: -1, noun: -1}
		used[strings.ToLower(f.Title)] = true
		f.Art = ArtHash("film", f.Title, fmt.Sprint(f.Year))
		c.artFilm[f.Art] = f
		for i, reel := range x.reels {
			c.Movies = append(c.Movies, &Movie{ID: firstMovieID + len(c.Movies), Film: f, Lang: "EN", Year: f.Year, Ext: "mkv", Reel: reel, Rating: "5.2", Added: c.Now.Unix() - 390*86400,
				Cat: cats[[]string{"VOD | EN - DRAMA & ROMANCE", "VOD | EN - LATEST MOVIES"}[i]], Name: fmt.Sprintf("EN - %s - %d", x.title, f.Year)})
		}
	}
}

// movieName writes a row name in one of the provider's styles.
func movieName(r *rand.Rand, lang string, f *Film, m *Movie) string {
	name := translate(lang, f.Title, f.adj, f.noun)
	year := ""
	if m.Year > 0 {
		year = fmt.Sprintf(" - %d", m.Year)
	}
	tag := ""
	switch {
	case m.UHD:
		tag = " [4K]"
	case m.Subs:
		tag = pick(r, []string{" [MULTI-SUB]", " [MULTI-SUB]", " [Multi Sub]"})
	case f.Year >= 2025 && chance(r, 0.05):
		tag = pick(r, []string{" [HDCAM]", " [HDTS]"})
	case lang == "FR" && chance(r, 0.08):
		tag = " VOSTFR"
	case chance(r, 0.008):
		tag = " [Dubbed]"
	}
	switch lang {
	case "":
		if m.Year > 0 && chance(r, 0.4) {
			return fmt.Sprintf("%s (%d)%s", name, m.Year, tag)
		}
		return name + year + tag
	case "IN":
		dialect := pick(r, []string{"TAMIL", "TELUGU", "KANNADA", "MALAYALAM"})
		if chance(r, 0.15) {
			tag = " [MULTI-AUDIO]"
		}
		return fmt.Sprintf("IN - %s - %s%s%s", dialect, name, year, tag)
	}
	if chance(r, 0.3) { // tag after the year, as some rows have it
		return fmt.Sprintf("%s - %s%s%s", lang, name, year, tag)
	}
	return fmt.Sprintf("%s - %s%s%s", lang, name, tag, year)
}
