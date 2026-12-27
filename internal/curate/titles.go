package curate

import (
	"cmp"
	"math"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/origin"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// titleRow is a film or show row with the fields both share.
type titleRow struct {
	titleName
	id        int
	raw       string
	listed    int // the row's own year; that in titleName takes the name into account
	poster    string
	posterID  uint64
	shelf     *shelf
	rating    float32
	added     time.Time
	ext       string
	tmdb      string
	backdrops []string
	plot      string
	genre     string
	cast      string
	director  string
	runtime   int
	alone     bool // an adult took it out of its group
	guest     bool // or put it into this one: it does not name it
}

// parallel runs fn over n items in chunks on every core.
func parallel(n int, fn func(from, to int)) {
	workers := min(runtime.GOMAXPROCS(0), max(1, n/256))
	size := (n + workers - 1) / workers
	var wg sync.WaitGroup
	for from := 0; from < n; from += size {
		wg.Go(func() { fn(from, min(from+size, n)) })
	}
	wg.Wait()
}

func pick(shelves map[string]*shelf, none *shelf, ids []string) *shelf {
	if len(ids) == 0 {
		return none
	}
	if s := shelves[ids[0]]; s != nil {
		return s
	}
	return none
}

func (r *ruleset) runTitles(in *Input, out *Output, fix corrections) {
	none := &shelf{}
	films := make([]titleRow, len(in.Films))
	shelves := r.readShelves(in.FilmCategories)
	findRanked(shelves, in.Films)
	parallel(len(films), func(from, to int) {
		for i := from; i < to; i++ {
			x, t := &in.Films[i], &films[i]
			t.shelf = pick(shelves, none, x.CategoryIDs)
			t.listed = PlausibleYear(x.Year, in.Now)
			t.titleName = r.readTitle(x.Name, t.listed, t.shelf, false)
			t.id, t.raw, t.poster, t.rating, t.added, t.ext, t.tmdb = x.ID, x.Name, x.Icon, x.Rating, x.Added, x.Ext, realTMDB(x.TMDB)
			t.plot, t.genre, t.cast, t.director = x.Plot, x.Genre, x.Cast, x.Director
			t.posterID = posterHash(x.Icon)
			t.adult = t.adult || x.Adult || strings.Contains(x.Name, "XXX")
		}
	})
	shows := make([]titleRow, len(in.Series))
	showShelves := r.readShelves(in.SeriesCategories)
	parallel(len(shows), func(from, to int) {
		for i := from; i < to; i++ {
			x, t := &in.Series[i], &shows[i]
			t.shelf = pick(showShelves, none, x.CategoryIDs)
			t.listed = ShowYear(x, in.Now)
			t.titleName = r.readTitle(x.Name, t.listed, t.shelf, true)
			t.id, t.raw, t.poster, t.rating, t.added, t.tmdb = x.ID, x.Name, x.Cover, x.Rating, x.Modified, realTMDB(x.TMDB)
			t.plot, t.genre, t.cast, t.director, t.runtime, t.backdrops = x.Plot, x.Genre, x.Cast, x.Director, x.RuntimeMin, x.Backdrops
			t.posterID = posterHash(x.Cover)
			t.adult = t.adult || strings.Contains(x.Name, "XXX")
		}
	})
	lang := map[string]int{}
	for i, l := range in.Settings.Languages {
		lang[l] = i + 1
	}
	unknown := map[string]int{}
	h := &out.Health
	fs := r.buildTitles(films, model.Film, lang, in, out, unknown, fix)
	ss := r.buildTitles(shows, model.Show, lang, in, out, unknown, fix)
	h.FilmRows, h.Films, h.SeriesRows, h.Shows = len(films), len(fs), len(shows), len(ss)
	h.UnknownGenres = unknown
	out.Titles = append(fs, ss...)
	out.Collections = r.shelfLists(films, shows, out)
}

// PlausibleYear is a listed year, or 0 when it can't be one.
func PlausibleYear(y int, now time.Time) int {
	if y < 1880 || y > now.Year()+3 {
		return 0
	}
	return y
}

// ShowYear is the year a show is listed with, 0 when it gives none.
func ShowYear(x *model.RawSeries, now time.Time) int {
	if len(x.ReleaseDate) < 4 {
		return 0
	}
	return PlausibleYear(fourDigits(x.ReleaseDate[:4]), now)
}

func realTMDB(s string) string {
	if s == "0" || s == "null" {
		return ""
	}
	return s
}

// posterHash identifies a poster image. An engine that hands out its own artwork
// addresses puts a hash of the original in "v"; elsewhere the address is the
// identity.
func posterHash(url string) uint64 {
	if url == "" {
		return 0
	}
	if i := strings.LastIndex(url, "&v="); i >= 0 {
		url = url[i:]
	} else if i := strings.LastIndex(url, "?v="); i >= 0 {
		url = url[i:]
	}
	h := uint64(14695981039346656037)
	for i := 0; i < len(url); i++ {
		h = (h ^ uint64(url[i])) * 1099511628211
	}
	return h
}

// sets is a union-find over groups of rows. Each set keeps one year and one row
// per language, to notice when a merge would give a language two different works.
type sets struct {
	rows   []titleRow
	parent []int32
	year   []int
	speak  [][]int32
}

func (s *sets) find(i int32) int32 {
	for s.parent[i] != i {
		s.parent[i] = s.parent[s.parent[i]]
		i = s.parent[i]
	}
	return i
}

// join merges two sets unless their years, or two unlike names in one language,
// say they are different works.
func (s *sets) join(a, b int32, slack int) bool {
	a, b = s.find(a), s.find(b)
	if a == b {
		return true
	}
	ya, yb := s.year[a], s.year[b]
	if ya != 0 && yb != 0 && max(ya, yb)-min(ya, yb) > slack {
		return false
	}
	for _, i := range s.speak[a] {
		for _, j := range s.speak[b] {
			if s.rows[i].lang == s.rows[j].lang && !alike(&s.rows[i], &s.rows[j]) {
				return false
			}
		}
	}
	if b < a {
		a, b = b, a
		ya, yb = yb, ya
	}
	s.parent[b] = a
	s.year[a] = cmp.Or(ya, yb)
	for _, j := range s.speak[b] {
		if !slices.ContainsFunc(s.speak[a], func(i int32) bool { return s.rows[i].lang == s.rows[j].lang }) {
			s.speak[a] = append(s.speak[a], j)
		}
	}
	return true
}

func (s *sets) add(g, row int32) {
	for _, i := range s.speak[g] {
		if s.rows[i].lang == s.rows[row].lang {
			return
		}
	}
	s.speak[g] = append(s.speak[g], row)
}

type nameYear struct {
	glue string
	year int
}

// groupTitles puts copies of one film or show together: by cleaned name and year,
// then across languages by poster and by catalog number. It returns a group for
// every row.
func groupTitles(rows []titleRow) (*sets, []int32) {
	s := &sets{rows: rows}
	of := make([]int32, len(rows))
	byName := make(map[nameYear]int32, len(rows))
	years := make(map[string][]int32, len(rows)) // name to its groups, one per year
	for i := range rows {
		k := nameYear{rows[i].glue, rows[i].year}
		g, ok := byName[k]
		if !ok {
			g = int32(len(s.parent))
			byName[k] = g
			s.parent = append(s.parent, g)
			s.year = append(s.year, k.year)
			s.speak = append(s.speak, nil)
			years[k.glue] = append(years[k.glue], g)
		}
		of[i] = g
		s.add(g, int32(i))
	}

	posters := make(map[uint64][]int32, len(rows))
	for i := range rows {
		if p := rows[i].posterID; p != 0 && !rows[i].alone {
			posters[p] = append(posters[p], int32(i))
		}
	}
	// In row order, so that the result does not depend on map order.
	done := make(map[uint64]bool)
	for i := range rows {
		p := rows[i].posterID
		if p == 0 || done[p] || len(posters[p]) < 2 {
			continue
		}
		done[p] = true
		joinByPoster(rows, posters[p], of, s)
	}

	catalog := make(map[string]int32)
	for i := range rows {
		if id := rows[i].tmdb; id != "" && !rows[i].alone {
			if g, ok := catalog[id]; ok {
				s.join(g, of[i], 1)
			} else {
				catalog[id] = of[i]
			}
		}
	}

	// Lists disagree by a year about when a work came out. A distinctive name one
	// year apart is one work; a short one ("Prey") may well be two.
	for i := range rows {
		x := &rows[i]
		if x.year == 0 || len(years[x.glue]) < 2 || len(x.glue) < 11 {
			continue
		}
		g, ok := byName[nameYear{x.glue, x.year + 1}]
		if !ok || s.find(g) == s.find(of[i]) {
			continue
		}
		_, before := byName[nameYear{x.glue, x.year - 1}]
		_, after := byName[nameYear{x.glue, x.year + 2}]
		if before || after || x.dated || annual(x.fold) {
			continue // something that happens every year
		}
		words := strings.Count(x.fold, " ") + 1
		if words >= 3 || words == 2 && !s.sameTongue(of[i], g) {
			s.join(of[i], g, 1)
		}
	}

	// A copy without a year belongs to the only work of that name.
	for i := range rows {
		if rows[i].year != 0 || s.year[s.find(of[i])] != 0 {
			continue
		}
		only, n := int32(-1), 0
		for _, g := range years[rows[i].glue] {
			if root := s.find(g); s.year[root] != 0 && root != only {
				only = root
				n++
			}
		}
		if n == 1 {
			s.join(of[i], only, 0)
		}
	}
	return s, of
}

// annual reports whether a folded name is of a kind that comes round every year.
func annual(f string) bool {
	r := rules()
	for _, w := range [...]string{"awards", "festival", "gala", "concert", "live", "wwe", "ufc", "aew", "championship", "final", "ceremony", "proms"} {
		if hasPhrase(f, w) {
			return true
		}
	}
	return r.leagueIn(f) != "" || r.sportIn(f) != ""
}

// sameTongue reports whether both sets already have a copy in one language, which
// then lists them as two works.
func (s *sets) sameTongue(a, b int32) bool {
	for _, i := range s.speak[s.find(a)] {
		for _, j := range s.speak[s.find(b)] {
			if s.rows[i].lang == s.rows[j].lang {
				return true
			}
		}
	}
	return false
}

// joinByPoster merges rows that share a picture. Providers also use one picture
// for unrelated things (every episode of a concert series, "no poster"), which
// shows as several unlike names in one language; then only equal names join.
func joinByPoster(rows []titleRow, at []int32, of []int32, s *sets) {
	generic := len(at) > 60
	if !generic {
		for i, a := range at {
			for _, b := range at[:i] {
				x, y := &rows[a], &rows[b]
				if of[a] != of[b] && x.lang == y.lang && !alike(x, y) {
					generic = true
				}
				if x.year != 0 && y.year != 0 && max(x.year, y.year)-min(x.year, y.year) > 2 && x.glue != y.glue {
					generic = true
				}
			}
			if generic {
				break
			}
		}
	}
	for i, a := range at {
		for _, b := range at[:i] {
			if rows[a].glue == rows[b].glue || !generic {
				s.join(of[a], of[b], 1)
			}
		}
	}
}

// alike reports whether two names in one language can be the same work: one holds
// the words of the other, and no number tells them apart (part 1, part 2).
func alike(x, y *titleRow) bool {
	if x.glue == y.glue {
		return true
	}
	a, b := strings.Fields(x.fold), strings.Fields(y.fold)
	if len(a) > len(b) {
		a, b = b, a
	}
	if !slices.Equal(digits(a), digits(b)) {
		return false
	}
	if strings.HasPrefix(strings.Join(b, " ")+" ", strings.TrimPrefix(strings.Join(a, " "), "the ")+" ") || strings.HasPrefix(y.glue, x.glue) || strings.HasPrefix(x.glue, y.glue) {
		return true // "Kantara" and "Kantara: Chapter One"
	}
	// "Rhyme: Hunt for the Collector" inside "Lincoln Rhyme: Hunt for the Collector",
	// but not "Beast" inside "Heart of the Beast".
	i := 0
	for _, w := range b {
		if i < len(a) && a[i] == w {
			i++
		}
	}
	return i == len(a) && len(a)*5 >= len(b)*3
}

func digits(words []string) []string {
	var out []string
	for _, w := range words {
		if w[0] >= '0' && w[0] <= '9' {
			out = append(out, w)
		} else if n, ok := text.Roman(w); ok {
			out = append(out, strconv.Itoa(n))
		}
	}
	return out
}

func (r *ruleset) buildTitles(rows []titleRow, kind model.TitleKind, lang map[string]int, in *Input, out *Output, unknown map[string]int, fix corrections) []model.Title {
	fix.apartTitles(kind, rows)
	s, of := groupTitles(rows)
	fix.joinTitles(kind, rows, s, of, in.Previous)
	// Rows of each set, in list order, without a slice per set.
	n := make([]int32, len(s.parent)+1)
	for i := range rows {
		of[i] = s.find(of[i])
		n[of[i]+1]++
	}
	var roots []int32
	for i := range s.parent {
		if n[i+1] > 0 {
			roots = append(roots, int32(i))
		}
	}
	for i := 1; i < len(n); i++ {
		n[i] += n[i-1]
	}
	order := make([]int32, len(rows))
	fill := slices.Clone(n)
	for i := range rows {
		order[fill[of[i]]] = int32(i)
		fill[of[i]]++
	}

	type built struct {
		t     model.Title
		rows  []int32
		slug  string
		score float64
	}
	all := make([]built, len(roots))
	copies := make([]model.Copy, len(rows)) // one block for all of them
	var mu sync.Mutex
	parallel(len(roots), func(from, to int) {
		odd := map[string]int{}
		for i := from; i < to; i++ {
			g := roots[i]
			b := &all[i]
			b.rows = order[n[g]:n[g+1]]
			var fold string
			b.t, fold = r.buildTitle(rows, b.rows, kind, lang, copies[n[g]:n[g+1]:n[g+1]], odd)
			b.slug = text.Slug(fold)
		}
		mu.Lock()
		for k, v := range odd {
			unknown[k] += v
		}
		mu.Unlock()
	})

	spread := 0
	for i := range all {
		if len(all[i].t.Langs) >= widely {
			spread++
		}
	}
	telling := Telling(spread, len(all))
	parallel(len(all), func(from, to int) {
		for i := from; i < to; i++ {
			all[i].score = renown(&all[i].t, in.Now, lang, telling)
		}
	})

	letter := keyLetter(kind)
	taken := make(map[string]int32, len(all))
	keyed := make([]int32, 0, len(all))
	for i := range all { // rows an adult set apart come last: the title they were taken for keeps its key
		if !rows[all[i].rows[0]].alone {
			keyed = append(keyed, int32(i))
		}
	}
	for i := range all {
		if rows[all[i].rows[0]].alone {
			keyed = append(keyed, int32(i))
		}
	}
	for _, i := range keyed {
		b := &all[i]
		key := letter + b.slug
		if b.t.Year != 0 {
			key += "-" + strconv.Itoa(b.t.Year)
		}
		// Two works can still spell one key ("Foo 2009" and "Foo" of 2009).
		if _, ok := taken[key]; ok {
			base := key
			for k := 2; ; k++ {
				key = base + "-" + strconv.Itoa(k)
				if _, ok := taken[key]; !ok {
					break
				}
			}
		}
		taken[key] = i
		b.t.Key = key
	}
	best := make([]int32, len(all))
	for i := range best {
		best[i] = int32(i)
	}
	slices.SortFunc(best, func(a, b int32) int {
		x, y := &all[a], &all[b]
		return cmp.Or(cmp.Compare(y.score, x.score), strings.Compare(x.t.Key, y.t.Key))
	})
	result := make([]model.Title, len(all))
	for i, k := range best {
		result[i] = all[k].t
		for _, row := range all[k].rows {
			out.Rows[source(kind, rows[row].id)] = result[i].Key
		}
		if len(result[i].Langs) == 0 {
			out.Health.NoLanguage++
		}
	}
	return result
}

func source(kind model.TitleKind, id int) model.SourceID {
	if kind == model.Show {
		return model.SourceID("series:" + strconv.Itoa(id))
	}
	return model.SourceID("movie:" + strconv.Itoa(id))
}

// widely is how many languages a title comes in when the world has heard of it.
const widely = 3

// Telling reports whether the number of languages says anything in this list: a
// provider with one language has every title in one.
func Telling(spread, all int) bool { return spread*50 > all }

// Trust is a rating as far as it can be believed. Lists carry no vote counts, but
// a title that comes in many languages was seen by many, and a nine that hangs
// from one copy is three friends of the director. telling is Telling's answer.
func Trust(t *model.Title, telling bool) float64 {
	if t.Rating == 0 {
		return 0
	}
	const prior, weight = 5.5, 4
	votes := 4.0
	if telling {
		votes = 2*float64(len(t.Langs)-1) + 0.2*float64(len(t.Copies)-1)
	}
	for _, c := range t.Collections {
		if strings.HasPrefix(c, "IMDb") {
			votes += 10
		}
	}
	r := float64(t.Rating)
	if r > 9.2 { // nothing seen by many stays there: somebody typed it
		r, votes = 7, votes/3
	}
	votes = max(votes, 0)
	return (r*votes + prior*weight) / (votes + weight)
}

// renown orders titles by how likely someone looks for them. Providers carry a
// known film in many languages, which says more than a rating with few votes.
func renown(t *model.Title, now time.Time, lang map[string]int, telling bool) float64 {
	s := 12 * math.Sqrt(float64(len(t.Langs)))
	s += 2 * math.Log2(1+float64(len(t.Copies)))
	if t.Rating > 0 {
		s += 7 * (Trust(t, telling) - 5)
	}
	if t.Year > 0 {
		age := float64(max(now.Year()-t.Year, 0))
		s += 10 * math.Exp(-age/6)
	}
	for _, l := range t.Langs {
		if lang[l] > 0 {
			s += 15
			break
		}
	}
	if len(t.Collections) > 0 {
		s += 4
	}
	return s
}

func (r *ruleset) buildTitle(rows []titleRow, at []int32, kind model.TitleKind, lang map[string]int, copies []model.Copy, odd map[string]int) (model.Title, string) {
	// Copies in the order they should be offered.
	rank := func(x *titleRow) int {
		n := lang[x.lang]
		if n == 0 {
			n = 50
			if x.lang == "en" {
				n = 49 // most widely understood when the household's own is missing
			}
		}
		if x.cam && n < 49 {
			n += 40
		} else if x.cam {
			n += 60
		}
		n *= 100
		switch {
		case x.subs:
		case x.audio:
			n += 10
		case x.dub:
			n += 30
		case len(x.tags) > 0:
			n += 25
		default:
			n += 20
		}
		if x.low {
			n += 8
		}
		if !x.uhd {
			n++
		}
		return n
	}
	sorted := slices.Clone(at)
	if len(sorted) > 1 {
		slices.SortStableFunc(sorted, func(a, b int32) int { return cmp.Compare(rank(&rows[a]), rank(&rows[b])) })
	}
	best := canonical(rows, sorted)
	c := &rows[best]
	t := model.Title{Kind: kind, Name: c.name, Year: c.year, Copies: copies}
	var added time.Time
	numbers := make([]string, 0, len(sorted))
	for i, k := range sorted {
		x := &rows[k]
		numbers = append(numbers, x.tmdb)
		copies[i] = model.Copy{Source: source(kind, x.id), RawName: x.raw, Lang: x.lang, Tags: x.labels(), Ext: x.ext, Rank: i, Year: x.listed}
		if x.lang != "" && !slices.Contains(t.Langs, x.lang) {
			t.Langs = append(t.Langs, x.lang)
		}
		if t.Year == 0 {
			t.Year = x.year
		}
		if !x.added.IsZero() && (added.IsZero() || x.added.Before(added)) {
			added = x.added
		}
		if x.added.After(t.Updated) {
			t.Updated = x.added
		}
		t.UHD = t.UHD || x.uhd
		t.Adult = t.Adult || x.adult
		t.Plot = cmp.Or(t.Plot, x.plot)
		t.Director = cmp.Or(t.Director, x.director)
		t.RuntimeMin = cmp.Or(t.RuntimeMin, x.runtime)
		if t.Cast == nil {
			t.Cast = people(x.cast)
		}
		if t.BackdropRef == "" && len(x.backdrops) > 0 {
			t.BackdropRef = x.backdrops[0]
		}
		if x.fold != c.fold && len(t.Aliases) < 16 && !slices.Contains(t.Aliases, x.name) {
			t.Aliases = append(t.Aliases, x.name)
		}
		if x.other != "" && len(t.Aliases) < 16 && !slices.Contains(t.Aliases, x.other) {
			t.Aliases = append(t.Aliases, x.other)
		}
		for _, k := range x.shelf.collections {
			if name := r.collections[k].name; !slices.Contains(t.Collections, name) {
				t.Collections = append(t.Collections, name)
			}
		}
	}
	t.Rating = middle(rows, at)
	t.Added = added
	t.PosterRef = c.poster
	for i := 0; t.PosterRef == "" && i < len(sorted); i++ {
		t.PosterRef = rows[sorted[i]].poster
	}
	t.Genres = r.titleGenres(rows, sorted, odd)
	t.Orig = origin.Of(kind, t.Year, append([]string{t.Name}, t.Aliases...)...)
	t.TMDB = OneNumber(numbers...)
	return t, c.fold
}

// OneNumber is the number all of them that have one agree on: digits only, never 0, and empty when
// two differ. A wrong number would name another work to whoever is told.
func OneNumber(list ...string) string {
	out := ""
	for _, s := range list {
		s = strings.TrimSpace(s)
		if s == "" || len(s) > 9 || strings.Trim(s, "0123456789") != "" || strings.Trim(s, "0") == "" {
			continue
		}
		s = strings.TrimLeft(s, "0")
		if out != "" && out != s {
			return ""
		}
		out = s
	}
	return out
}

// middle is the rating most copies agree on. Some rows of a list carry the first
// vote anybody gave, a ten; the median does not mind them.
func middle(rows []titleRow, at []int32) float32 {
	var buf [32]float32
	given := buf[:0]
	for _, k := range at {
		if r := rows[k].rating; r > 0 {
			given = append(given, min(r, 10))
		}
	}
	if len(given) == 0 {
		return 0
	}
	slices.Sort(given)
	return given[(len(given)-1)/2]
}

// canonical chooses the copy that names the work: an English one, by the spelling
// most copies use; without one, the spelling most languages share.
func canonical(rows []titleRow, at []int32) int32 {
	if len(at) == 1 {
		return at[0]
	}
	best, score := at[0], -1<<30
	for i, k := range at {
		x := &rows[k]
		s := 0
		if x.lang == "en" {
			s += 1000
		}
		if latin(x.name) > 0 {
			s += 200
		}
		if x.year != 0 {
			s += 50
		}
		if x.poster != "" {
			s += 5
		}
		if x.cam {
			s -= 20
		}
		if x.guest {
			s -= 10000
		}
		for _, o := range at {
			if rows[o].fold == x.fold {
				s += 10
				if rows[o].lang == "en" {
					s += 10
				}
			}
		}
		if s > score || s == score && i > 0 && x.name < rows[best].name {
			best, score = k, s
		}
	}
	return best
}

// labels words the copy's marks for the picker.
func (t *titleRow) labels() []string {
	var out []string
	if t.uhd {
		out = append(out, "4K")
	}
	switch {
	case t.subs && t.audio:
		out = append(out, "Multi-sub", "Multi-audio")
	case t.subs:
		out = append(out, "Multi-sub")
	case t.audio:
		out = append(out, "Multi-audio")
	}
	if t.dub {
		out = append(out, "Dubbed")
	}
	out = append(out, t.tags...)
	if t.cam {
		out = append(out, "CAM")
	}
	return out
}

func people(s string) []string {
	if s == "" {
		return nil
	}
	out := make([]string, 0, strings.Count(s, ",")+1)
	for p := range strings.SplitSeq(s, ",") {
		if p = strings.TrimSpace(p); p != "" && len(p) < 80 && len(out) < 20 && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

// titleGenres weighs the genres the copies' own fields and categories name. A
// category like "Thriller & Horror" is only half sure of each.
func (r *ruleset) titleGenres(rows []titleRow, at []int32, odd map[string]int) []string {
	type vote struct {
		name string
		n    int
	}
	var votes []vote
	add := func(g string, n int) {
		for i := range votes {
			if votes[i].name == g {
				votes[i].n += n
				return
			}
		}
		votes = append(votes, vote{g, n})
	}
	for _, k := range at {
		x := &rows[k]
		if x.genre != "" {
			for _, g := range r.readGenres(x.genre, odd) {
				add(g, 6)
			}
		}
		if len(x.shelf.genres) > 0 {
			for i, g := range x.shelf.genres {
				switch {
				case g == "Classic":
					add(g, 1)
				case i == 0:
					add(g, 4)
				default:
					add(g, 2)
				}
			}
		}
	}
	if len(votes) == 0 {
		return nil
	}
	slices.SortStableFunc(votes, func(a, b vote) int { return b.n - a.n })
	out := make([]string, 0, 4)
	for _, v := range votes {
		if len(out) == 4 || v.n*5 < votes[0].n {
			break
		}
		out = append(out, v.name)
	}
	return out
}

// readGenres normalizes a genre field in whatever language it comes.
func (r *ruleset) readGenres(s string, odd map[string]int) []string {
	var out []string
	for part := range strings.FieldsFuncSeq(s, func(c rune) bool {
		return c == ',' || c == '/' || c == '|' || c == ';' || c == '&' || c == '،' || c == '・'
	}) {
		f := text.Fold(part)
		if f == "" {
			continue
		}
		if g := r.genres[f]; g != "" {
			if !slices.Contains(out, g) {
				out = append(out, g)
			}
			continue
		}
		found := r.genresIn(f)
		for _, g := range found {
			if !slices.Contains(out, g) {
				out = append(out, g)
			}
		}
		if len(found) == 0 && odd != nil && len(f) < 40 {
			odd[strings.TrimSpace(part)]++
		}
	}
	return out
}

// shelfLists gathers the collections, a ranked one in its provider's order.
func (r *ruleset) shelfLists(films, shows []titleRow, out *Output) []Collection {
	ranks := map[string]map[string]int{} // collection to title key to place
	for _, set := range [...][]titleRow{films, shows} {
		for i := range set {
			x := &set[i]
			if x.rank == 0 {
				continue
			}
			for _, k := range x.shelf.collections {
				if c := &r.collections[k]; c.ranked {
					if ranks[c.name] == nil {
						ranks[c.name] = map[string]int{}
					}
					key := out.Rows[source(model.Film, x.id)]
					if old := ranks[c.name][key]; old == 0 || x.rank < old {
						ranks[c.name][key] = x.rank
					}
				}
			}
		}
	}
	at := map[string]int{}
	var list []Collection
	for i := range out.Titles {
		t := &out.Titles[i]
		for _, name := range t.Collections {
			k, ok := at[name]
			if !ok {
				k = len(list)
				at[name] = k
				list = append(list, Collection{Name: name})
			}
			list[k].Titles = append(list[k].Titles, t.Key)
		}
	}
	for i := range list {
		if rank := ranks[list[i].Name]; rank != nil {
			slices.SortStableFunc(list[i].Titles, func(a, b string) int {
				return cmp.Compare(cmp.Or(rank[a], 1<<20), cmp.Or(rank[b], 1<<20))
			})
		}
	}
	slices.SortFunc(list, func(a, b Collection) int { return strings.Compare(a.Name, b.Name) })
	return list
}
