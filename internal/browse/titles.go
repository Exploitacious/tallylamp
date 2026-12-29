package browse

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/catalog"
	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/search"
	"github.com/Exploitacious/tallylamp/internal/store"
	"github.com/Exploitacious/tallylamp/internal/taste"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// wall is one kind of title with its words.
func (v *view) wall(kind model.TitleKind) (*catalog.Wall, string) {
	if kind == model.Show {
		return &v.s.Titles.Shows, "/shows/all?"
	}
	return &v.s.Titles.Films, "/movies/all?"
}

// ---- everything, filtered ----

// WallAsk is a page of the wall of films or shows.
type WallAsk struct {
	Kind       model.TitleKind
	Sort       string // "new", "rating", "year", "title"
	Genre      string
	Collection string
	Decade     string
	Rating     float64
	Lang       string // "": what the person understands; "any"; or a code
	UHD        bool
	HDR        bool
	Surround   bool
	Subs       bool
	Unseen     bool
	House      bool
	Words      string
	Offset     int
	Limit      int
}

const (
	wallCards = 60
	wallMost  = 200
)

// Wall is a page of films or shows.
func (b *Browse) Wall(ctx context.Context, who model.Viewer, q WallAsk) (*api.Browse, error) {
	v, err := b.view(ctx, who)
	if err != nil {
		return nil, err
	}
	w, _ := v.wall(q.Kind)
	f := catalog.Filter{Genre: q.Genre, Collection: q.Collection, Rating: q.Rating, UHD: q.UHD, HDR: q.HDR, Surround: q.Surround, Subs: q.Subs, Formats: v.formats(w), Words: q.Words, Reach: v.p.reach,
		Offset: max(q.Offset, 0), Limit: min(cmp.Or(max(q.Limit, 0), wallCards), wallMost)}
	switch q.Sort {
	case "", "new":
		f.Sort = catalog.ByNew
	case "rating":
		f.Sort = catalog.ByRating
	case "year":
		f.Sort = catalog.ByYear
	case "title":
		f.Sort = catalog.ByName
	default:
		return nil, bad("Choose New, Rating, Year or Title.")
	}
	if q.Decade != "" {
		if f.Decade, err = strconv.Atoi(strings.TrimSuffix(q.Decade, "s")); err != nil {
			return nil, bad("Choose a decade, such as 1990.")
		}
	}
	switch q.Lang {
	case "":
		if v.p.prefs.Follow == followAll {
			break
		}
		f.Langs, f.Others = v.p.prefs.Languages, true
		if !q.House { // somebody here brought that in
			f.Hold, f.Keep = v.leaves(w), v.p.keptOn(w, v.s)
		}
	case "any":
	default:
		f.Langs = []string{q.Lang}
	}
	if q.Unseen {
		f.Seen = v.p.seenOn(w, v.s)
	}
	if q.House {
		f.Only = catalog.NewBits(len(w.Titles))
		v.inHouse("")
		for key := range v.here {
			root, _ := catalog.Root(key)
			if i, ok := v.s.TitleAt(root); ok && i >= w.First && i < w.First+len(w.Titles) {
				f.Only.Set(i - w.First)
			}
		}
	}
	p := w.Ask(f)
	out := &api.Browse{Total: p.Total, Offset: f.Offset, Cards: v.cards(w, p.Items)}
	if err := v.places(ctx, out.Cards); err != nil {
		return nil, err
	}
	out.Genres, out.Decades = facets(p.Genres, nil), facets(p.Decades, nil)
	out.Genres = slices.DeleteFunc(out.Genres, func(g api.Facet) bool { return v.p.hidden[categoryKey(q.Kind, g.ID)] && g.ID != q.Genre })
	out.Langs = facets(p.Langs, catalog.LanguageName)
	out.Of, out.Known, out.Held = p.Of, p.Known, p.Held
	for _, j := range p.Jumps {
		out.Jumps = append(out.Jumps, api.Jump{Name: j.Name, At: j.At})
	}
	return out, nil
}

// categoryKey is what a genre of movies or shows, or a collection ("c-" and its name), is hidden under. Hidden,
// it is not offered and has no shelf; its titles stay where else they are.
func categoryKey(kind model.TitleKind, slug string) string {
	if kind == model.Show {
		return "shows:" + slug
	}
	return "films:" + slug
}

func facets(in []catalog.Count, name func(string) string) []api.Facet {
	var out []api.Facet
	for _, c := range in {
		n := c.Name
		if name != nil {
			n = name(c.ID)
		}
		out = append(out, api.Facet{ID: c.ID, Name: n, Count: c.N})
	}
	return out
}

// cards draws titles by their places in a wall.
func (v *view) cards(w *catalog.Wall, items []int32) []api.Card {
	out := make([]api.Card, len(items))
	for k, i := range items {
		out[k] = v.titleCard(&w.Titles[i])
	}
	return out
}

// ---- picks: what is worth putting on a shelf ----

type pickKey struct {
	of    *catalog.Titles // the titles they were made from
	langs string          // and what they want to follow
	reach catalog.Reach
}

// picks are ranked candidates for shelves, by place in a wall. They depend on the
// catalog, the languages and the reach, not on the person, so they are made once.
type picks struct {
	fresh map[model.TitleKind][]int32            // new and likely to be wanted
	best  map[model.TitleKind][]int32            // rated well by many
	uhd   map[model.TitleKind][]int32            // in 4K
	genre map[model.TitleKind]map[string][]int32 // by slug
	shelf map[model.TitleKind]map[string][]int32 // by collection slug; ranked ones in their order
	names map[string]string                      // slug to name
	order map[model.TitleKind][]string           // collections with enough on them, largest first

	index *taste.Index // everything that may be recommended
	at    []int32      // and where each is, in Titles.All

	mu       sync.Mutex
	like     map[string][]int32 // by title key
	programs map[named]nameOf   // what titles in the guide stand for
}

// alike lists the titles most like one, for people of the same languages and
// reach. Looking through a wall for them takes a moment, so the answers are kept.
func (v *view) alike(t *model.Title) []int32 {
	p := v.picked()
	p.mu.Lock()
	got, ok := p.like[t.Key]
	p.mu.Unlock()
	if ok {
		return got
	}
	w, _ := v.wall(t.Kind)
	got = w.Like(t, func(i int32) bool {
		x := &w.Titles[i]
		return x.Key != t.Key && v.may(x.Key) && v.speaks(x) && !v.doubts(x) && fit(x, w.Fame[i], w.Good[i])
	}, 40)
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.like == nil || len(p.like) > 500 {
		p.like = map[string][]int32{}
	}
	p.like[t.Key] = got
	return got
}

const (
	shelfCards = 20
	// A shelf draws from the best of its kind and shows some of them, others
	// tomorrow.
	shelfPool = 90
	// How many shelves of a kind a page has before it is a warehouse. The filters
	// have the rest.
	shelfLists  = 8
	shelfGenres = 10
)

// fit reports whether a title can stand on a shelf without looking like junk: a
// poster, and somebody who has heard of it or rated it.
func fit(t *model.Title, fame, good float32) bool {
	return t.PosterRef != "" && !t.Adult && t.Rating >= 5 && (good >= 6 || fame >= 0.3)
}

// Prepare makes the picks everybody in the house will want from a new snapshot.
func (b *Browse) Prepare(ctx context.Context, s *catalog.Snapshot) error {
	people, err := b.st.Profiles(ctx)
	if err != nil {
		return err
	}
	for _, x := range people {
		p, err := b.person(ctx, x.ID)
		if err != nil {
			return err
		}
		at := b.now()
		(&view{b: b, s: s, p: p, im: b.images(), at: at, now: at.Unix()}).picked()
	}
	return nil
}

func (v *view) picked() *picks {
	key := pickKey{v.s.Titles, strings.Join(v.p.prefs.Languages, ",") + "|" + v.p.prefs.Follow, min(v.p.reach, catalog.Family)}
	b := v.b
	b.mu.Lock()
	defer b.mu.Unlock() // one maker; the others would only do the same work
	if p := b.picks[key]; p != nil {
		return p
	}
	p := &picks{fresh: map[model.TitleKind][]int32{}, best: map[model.TitleKind][]int32{}, uhd: map[model.TitleKind][]int32{},
		genre: map[model.TitleKind]map[string][]int32{}, shelf: map[model.TitleKind]map[string][]int32{}, names: map[string]string{}, order: map[model.TitleKind][]string{}}
	for _, kind := range []model.TitleKind{model.Film, model.Show} {
		w, _ := v.wall(kind)
		ok := func(i int32) bool {
			t := &w.Titles[i]
			return v.may(t.Key) && v.speaks(t) && !v.doubts(t) && len(t.Langs) > 0 && fit(t, w.Fame[i], w.Good[i])
		}
		take := func(order []int32, n int, more func(i int32) bool) []int32 {
			var out []int32
			for _, i := range order {
				if len(out) == n {
					break
				}
				if ok(i) && (more == nil || more(i)) {
					out = append(out, i)
				}
			}
			return out
		}
		thisYear := v.at.Year()
		p.fresh[kind] = take(w.Order(catalog.ByNew), shelfPool, func(i int32) bool {
			return w.Titles[i].Year >= thisYear-1 && !slices.Contains(v.badges(&w.Titles[i]), "CAM")
		})
		p.best[kind] = take(w.Order(catalog.ByRating), shelfPool, nil)
		p.uhd[kind] = take(w.Order(catalog.ByFame), shelfPool, func(i int32) bool { return w.Titles[i].UHD })
		// Genres and shelves by a mix of renown and quality.
		mixed := slices.Clone(w.Order(catalog.ByFame)[:min(len(w.Titles), 12000)])
		slices.SortStableFunc(mixed, func(a, b int32) int {
			return cmp.Compare(3*w.Fame[b]+w.Good[b], 3*w.Fame[a]+w.Good[a])
		})
		p.genre[kind] = map[string][]int32{}
		full := map[string]bool{}
		for _, i := range mixed {
			if !ok(i) {
				continue
			}
			p.at = append(p.at, int32(w.First)+i)
			for k, g := range w.Titles[i].Genres {
				if k > 1 || k > 0 && kind == model.Film {
					break // films get theirs from shelves such as "Action & War": only the first one holds
				}
				slug := text.Slug(text.Fold(g))
				if full[slug] {
					continue
				}
				p.names[slug] = g
				p.genre[kind][slug] = append(p.genre[kind][slug], i)
				full[slug] = len(p.genre[kind][slug]) == shelfPool
			}
		}
		p.shelf[kind] = map[string][]int32{}
		for _, c := range v.s.Titles.Collections {
			slug := text.Slug(text.Fold(c.Name))
			var list []int32
			for _, key := range c.Titles {
				i, found := v.s.TitleAt(key)
				if i -= w.First; !found || i < 0 || i >= len(w.Titles) || !ok(int32(i)) {
					continue
				}
				if list = append(list, int32(i)); len(list) == shelfPool {
					break
				}
			}
			if len(list) >= 8 {
				p.names[slug] = c.Name
				p.shelf[kind][slug] = list
				p.order[kind] = append(p.order[kind], slug)
			}
		}
	}
	p.index = taste.New(len(p.at), func(i int) (*model.Title, float32, float32) {
		t := &v.s.Titles.All[p.at[i]]
		w, _ := v.wall(t.Kind)
		k := int(p.at[i]) - w.First
		return t, w.Good[k], w.Fame[k]
	})
	for k := range b.picks { // those of older titles go, except while the change is being made
		if k.of != v.s.Titles && k.of != b.cat.Current().Titles || len(b.picks) > 24 {
			delete(b.picks, k)
		}
	}
	b.picks[key] = p
	return p
}

// today deals a shelf from its pool: the best stay near the front, the rest change
// from day to day, so that the same page is worth opening again tomorrow. The
// same person sees the same shelf all day.
func (v *view) today(name string, pool []int32) []int32 {
	at := v.at.In(v.zone())
	seed := uint64(at.Year()*1000 + at.YearDay())
	for _, c := range []byte(name + v.p.id) {
		seed = seed*31 + uint64(c)
	}
	r := rand.New(rand.NewPCG(seed, 11))
	type card struct {
		i    int32
		rank float64
	}
	deck := make([]card, len(pool))
	for k, i := range pool {
		deck[k] = card{i, float64(k) + r.Float64()*float64(len(pool))*0.55}
	}
	slices.SortStableFunc(deck, func(a, b card) int { return cmp.Compare(a.rank, b.rank) })
	out := make([]int32, len(deck))
	for k := range deck {
		out[k] = deck[k].i
	}
	return out
}

// shown remembers what a page has shown, so that nothing is on it twice.
type shown map[string]bool

// fill takes titles for a row until it is full, leaving out what is on the page already and what
// they said is not for them.
func (v *view) fill(on shown, w *catalog.Wall, pool []int32, n int) []api.Card {
	out := make([]api.Card, 0, n)
	for _, i := range pool {
		t := &w.Titles[i]
		if on[t.Key] || v.p.verdicts[t.Key] {
			continue
		}
		on[t.Key] = true
		if out = append(out, v.titleCard(t)); len(out) == n {
			break
		}
	}
	return out
}

// calm is how many cards at the front of a shelf are in a language they speak.
const calm = 4

// deal is fill for the shelves that are there to be browsed: it also leaves out the genres they do
// not want and, when unseen is set, what they have watched, and lets a few titles from abroad in
// (mostAbroad), behind the first cards.
func (v *view) deal(ctx context.Context, on shown, w *catalog.Wall, pool []int32, n int, unseen bool) []api.Card {
	most := v.mostAbroad(ctx, w, pool, n)
	var take, late []int32
	abroad := 0
	for _, i := range pool {
		t := &w.Titles[i]
		if on[t.Key] || v.unwanted(t) || unseen && v.p.marks[t.Key].Seen {
			continue
		}
		if v.abroad(t) && most < n {
			if abroad == most {
				continue
			}
			abroad++
			if len(take) < calm {
				late = append(late, i)
				continue
			}
		}
		take = append(take, i)
		if len(take) == calm {
			take, late = append(take, late...), nil
		}
		if len(take)+len(late) >= n {
			break
		}
	}
	take = append(take, late...)
	return v.fill(on, w, take[:min(len(take), n)], n)
}

// genreNames is how shelves are called.
var genreNames = map[string]string{"sci-fi": "Science fiction", "sport": "Sports", "kids": "For kids"}

// Shelves is the landing page of films or shows.
func (b *Browse) Shelves(ctx context.Context, who model.Viewer, kind model.TitleKind) ([]api.Row, error) {
	v, err := b.view(ctx, who)
	if err != nil {
		return nil, err
	}
	w, path := v.wall(kind)
	p := v.picked()
	on := shown{}
	rows := []api.Row{}
	add := func(id, title string, cards []api.Card, more string) {
		if len(cards) >= 4 {
			rows = append(rows, api.Row{ID: id, Title: title, Shape: "poster", Cards: cards, More: path + more})
		}
	}
	add("new", v.newIn(), v.deal(ctx, on, w, v.suit(ctx, w, p.fresh[kind]), shelfCards, false), "sort=new")
	add("top", "Top rated", v.deal(ctx, on, w, p.best[kind], shelfCards, false), "sort=rating")
	add("uhd", "4K", v.deal(ctx, on, w, v.suit(ctx, w, v.today("uhd", p.uhd[kind])), shelfCards, false), "uhd=1")
	genres := v.genres(ctx, kind, p.genre[kind])
	genre := func(slug string) {
		add(slug, first(genreNames[slug], p.names[slug]), v.deal(ctx, on, w, v.suit(ctx, w, v.today(slug, p.genre[kind][slug])), shelfCards, false), "genre="+slug)
	}
	lead := min(3, len(genres))
	for _, slug := range genres[:lead] {
		genre(slug)
	}
	collections := slices.DeleteFunc(slices.Clone(p.order[kind]), func(slug string) bool { return v.p.hidden[categoryKey(kind, "c-"+slug)] })
	for _, slug := range collections[:min(len(collections), shelfLists)] {
		// A collection is shown whole and in its own order, also what stands above.
		add("c-"+slug, p.names[slug], v.deal(ctx, shown{}, w, p.shelf[kind][slug], shelfCards, false), "collection="+slug)
	}
	for _, slug := range genres[lead:min(len(genres), shelfGenres)] {
		genre(slug)
	}
	if len(rows) == 0 {
		// Too few, or too little known about them, for any shelf. The wall has them all the same, as a
		// child's handful of shows: a page that stayed empty would say there is nothing.
		all, err := b.Wall(ctx, who, WallAsk{Kind: kind, Limit: shelfCards})
		if err != nil || len(all.Cards) == 0 {
			return rows, err
		}
		name := "All movies"
		if kind == model.Show {
			name = "All shows"
		}
		return append(rows, api.Row{ID: "all", Title: name, Shape: "poster", Cards: all.Cards, More: path + "sort=new"}), nil
	}
	lists := make([][]api.Card, len(rows))
	for i := range rows {
		lists[i] = rows[i].Cards
	}
	return rows, v.places(ctx, lists...)
}

// usualGenres is the order for somebody the app does not know yet.
var usualGenres = []string{"comedy", "action", "crime", "sci-fi", "drama", "thriller", "family", "documentary", "adventure", "mystery", "animation", "horror",
	"romance", "fantasy", "history", "war", "western", "music", "kids", "anime", "reality", "superhero", "sport", "cooking", "biography"}

// genres orders the genres that have enough on them: what this person likes first, then the
// usual. What they left out or hid is not among them.
func (v *view) genres(ctx context.Context, kind model.TitleKind, pools map[string][]int32) []string {
	var theirs []string
	if p := v.taste(ctx); p.Knows() { // one film does not make a taste
		theirs = p.Genres()
	}
	var out []string
	for slug, pool := range pools {
		if len(pool) >= 12 && slug != "classic" && !slices.Contains(v.p.prefs.Without, slug) && !v.p.hidden[categoryKey(kind, slug)] {
			out = append(out, slug)
		}
	}
	place := func(s string) int {
		if i := slices.Index(theirs, s); i >= 0 {
			return i - len(theirs)
		}
		if i := slices.Index(usualGenres, s); i >= 0 {
			return i
		}
		return len(usualGenres)
	}
	slices.SortFunc(out, func(a, b string) int { return cmp.Or(cmp.Compare(place(a), place(b)), strings.Compare(a, b)) })
	return out
}

// ---- one title ----

// Title is the page of a film or show.
func (b *Browse) Title(ctx context.Context, who model.Viewer, key string, ask copies.Ask) (*api.TitlePage, error) {
	v, err := b.view(ctx, who)
	if err != nil {
		return nil, err
	}
	root, _ := catalog.Root(v.s.Resolve(b.st.Resolve(key)))
	i, ok := v.s.TitleAt(root)
	if !ok || !v.may(root) {
		return nil, gone("That title")
	}
	t := v.s.Titles.All[i]
	d, have := b.cat.Detail(ctx, root)
	var eps []model.Episode
	coming := b.cat.Ask(ctx, root)
	if have {
		t, eps = d.Over(t), d.Episodes
	}
	picked, err := b.st.Picked(ctx, v.p.id, root)
	if err != nil {
		return nil, err
	}
	var measure []func([]copies.Copy)
	if t.Kind == model.Film {
		measure = append(measure, v.runs(ctx, &t, have))
		picked = v.counts(&t, b.cat.Lengths(&t), picked)
	}
	order := v.rank(t.Copies, picked, ask, measure...)
	out := &api.TitlePage{Title: t, Pending: coming && !have, Copies: v.copyLines(t.Copies, order, picked), Looking: b.cat.Looking(root), Note: note(order)}
	out.Speech = v.speech(&t, eps).Say(v.p.prefs.Languages, catalog.LanguageName)
	if len(out.Copies) > 0 {
		out.Line = pageLine(out.Copies[0], order[0].Run)
	}
	if have {
		out.Trailer = d.Trailer
	}
	card := v.titleCard(&t)
	card.Listed, card.Seen = v.p.listed[root], v.p.marks[root].Seen
	if t.Kind == model.Show {
		if have {
			if out.Seasons, out.Resume, err = v.seasons(ctx, t, d.Episodes); err != nil {
				return nil, err
			}
			out.Line = first(v.say(out.Seasons, picked, ask), out.Line)
		}
	} else {
		one := []api.Card{card}
		if err := v.places(ctx, one); err != nil {
			return nil, err
		}
		card = one[0]
		resume := card
		out.Resume = &resume
	}
	out.Card = card
	if out.Resume != nil {
		at, err := b.st.Before(ctx, who.Profile, out.Resume.Key)
		if err == nil && !v.elsewhere(ctx, out.Resume.Key, at.Dur) {
			out.Before = &api.Progress{Pos: math.Round(at.Pos), Dur: math.Round(at.Dur), Updated: at.At.Unix(), Where: at.Place}
		} else if err != nil && !errors.Is(err, store.ErrNotFound) {
			return nil, fmt.Errorf("browse: reading where they were: %w", err)
		}
	}
	if t.Kind == model.Film {
		for _, c := range t.Copies {
			if s := b.house.Film(c.Source); (s.Have > 0 || s.Fetching || s.Waiting != "") && !v.notTheFilm(ctx, c.Source, root) {
				if out.Fetch == nil || s.Have > out.Fetch.Have {
					out.Fetch = &s
				}
			}
		}
	}
	out.OnTV = v.onTV(&t)
	out.More = v.more(&t, root)
	lists := make([][]api.Card, len(out.More))
	for i := range out.More {
		lists[i] = out.More[i].Cards
	}
	return out, v.places(ctx, lists...)
}

// seasons lays a show out and finds what to play next.
func (v *view) seasons(ctx context.Context, t model.Title, eps []model.Episode) ([]api.Season, *api.Card, error) {
	at, err := v.b.st.ProgressUnder(ctx, v.p.id, t.Key)
	if err != nil {
		return nil, nil, fmt.Errorf("browse: reading places: %w", err)
	}
	places := make(map[string]store.Progress, len(at))
	for _, p := range at {
		places[p.Key] = p
	}
	var out []api.Season
	for i := range eps {
		e := eps[i]
		if len(out) == 0 || out[len(out)-1].Number != e.Season {
			name := "Season " + strconv.Itoa(e.Season)
			if e.Season == 0 {
				name = "Specials"
			}
			out = append(out, api.Season{Number: e.Season, Name: name})
		}
		s := &out[len(out)-1]
		line := api.EpisodeLine{Episode: e, Seen: v.p.marks.Seen(e.Key, e.Added), InHouse: v.inHouse(e.Key)}
		if p, ok := places[e.Key]; ok {
			line.Progress = place(p)
		}
		s.Episodes = append(s.Episodes, line)
	}
	n := v.next(t.Key, eps, at)
	if n.at < 0 {
		return out, nil, nil
	}
	card := v.episode(t, &eps[n.at])
	card.Progress = n.progress
	return out, &card, nil
}

// NextUp is the episode somebody goes on with in a show, as its page shows it. eps are
// its episodes, never none.
func (b *Browse) NextUp(ctx context.Context, who model.Viewer, show string, eps []model.Episode) (string, error) {
	v, err := b.view(ctx, who)
	if err != nil {
		return "", err
	}
	at, err := b.st.ProgressUnder(ctx, who.Profile, show)
	if err != nil {
		return "", fmt.Errorf("browse: reading places: %w", err)
	}
	return eps[max(v.next(show, eps, at).at, 0)].Key, nil
}

// upNext is where somebody is in a show.
type upNext struct {
	at       int // into the episodes; -1: there are none
	progress *api.Progress
	last     int64 // when they last watched, 0: never
	started  bool
	over     bool // everything was watched; at is the first one again
}

// next finds the episode to play: the one they are in the middle of, else the first
// unwatched one after the last they watched, else the first one unwatched. at are
// the show's places, newest first.
func (v *view) next(show string, eps []model.Episode, at []store.Progress) upNext {
	out := upNext{at: -1}
	index := make(map[string]int, len(eps))
	for i := range eps {
		index[eps[i].Key] = i
	}
	last := -1
	for _, p := range at {
		i, ok := index[p.Key]
		if !ok || !p.Finished && !p.Holds() {
			continue // gone from the list, or back at its very start
		}
		if last < 0 {
			last, out.last, out.started = i, p.Updated.Unix(), true
			if pl := place(p); pl != nil {
				out.at, out.progress = i, pl
			}
		}
		break
	}
	// A mark may be newer than any place: "watched up to here".
	for i := range eps {
		if m, ok := v.p.marks[eps[i].Key]; ok && m.Seen && (m.At > out.last || m.At == out.last && i > last) {
			last, out.last, out.started = i, m.At, true
			out.at, out.progress = -1, nil
		}
	}
	if m, ok := v.p.marks[show]; ok && m.Seen && m.At > out.last {
		out.last, out.started = m.At, true
	}
	if out.at >= 0 {
		return out
	}
	unwatched := func(i int) bool { return eps[i].Season != 0 && !v.p.marks.Seen(eps[i].Key, eps[i].Added) }
	for i := last + 1; i < len(eps); i++ {
		if unwatched(i) {
			out.at = i
			return out
		}
	}
	for i := range eps {
		if unwatched(i) {
			out.at = i
			return out
		}
	}
	if len(eps) > 0 {
		out.at, out.over = 0, true
	}
	return out
}

// ---- around a title ----

const tvShown = 5

// fits reports whether a program can be this title and not something else of the
// same name: a film takes an hour and more, and the news is neither.
func fits(kind model.TitleKind, p model.Program, c *model.Channel) bool {
	long := p.Stop-p.Start >= 70*60
	if c.Hue == model.HueNews || c.Hue == model.HueSport {
		return false
	}
	if kind == model.Film {
		return long || p.Flags&model.FlagMovie != 0
	}
	return p.Stop-p.Start <= 100*60 && p.Flags&model.FlagMovie == 0
}

func (v *view) onTV(t *model.Title) []api.Card {
	return v.airings(t.Name, tvShown, func(i int, p model.Program) bool { return fits(t.Kind, p, &v.s.Live.Channels[i]) && sameYear(t, p) })
}

// sameYear tells two of one name apart where the guide says when one was made. A show's year is the episode's in
// some guides, so of a show only a year from before it began proves anything.
func sameYear(t *model.Title, p model.Program) bool {
	return t.Year == 0 || p.Year == 0 || p.Year >= t.Year-1 && (t.Kind != model.Film || p.Year <= t.Year+1)
}

// inLibrary finds the film or show a program is, by place in Titles.All.
func (v *view) inLibrary(p model.Program, c *model.Channel) (int, bool) {
	kinds := []model.TitleKind{model.Show, model.Film}
	if p.Stop-p.Start >= 80*60 || p.Flags&model.FlagMovie != 0 {
		kinds = []model.TitleKind{model.Film, model.Show}
	}
	for _, kind := range kinds {
		if !fits(kind, p, c) {
			continue
		}
		w, _ := v.wall(kind)
		for _, i := range w.Named(p.Title) {
			if t := &w.Titles[i]; v.may(t.Key) && v.speaks(t) && sameYear(t, p) && (w.Fame[i] > 0.12 || len(w.Titles) < 5000) { // a big list has a stranger for every name
				return w.First + int(i), true
			}
		}
	}
	return 0, false
}

const moreCards = 18

// more is what else to look at from a title's page.
func (v *view) more(t *model.Title, key string) []api.Row {
	w, path := v.wall(t.Kind)
	on := shown{key: true}
	var out []api.Row
	add := func(id, title string, cards []api.Card, more string) {
		if len(cards) >= 3 {
			out = append(out, api.Row{ID: id, Title: title, Shape: "poster", Cards: cards, More: more})
		}
	}
	// The other parts of the same story stand together before anything else.
	if family := v.family(t, w); len(family) > 0 {
		cards := v.fill(on, w, family, moreCards)
		if len(cards) > 0 {
			out = append(out, api.Row{ID: "series", Title: "More of " + stem(t.Name), Shape: "poster", Cards: cards})
		}
	}
	add("similar", "More like this", v.fill(on, w, v.alike(t), moreCards), "")
	for _, name := range t.Cast[:min(len(t.Cast), 3)] {
		if cards := v.with(name, on, 12); len(cards) >= 3 {
			add("cast", "With "+name, cards, "/search?q="+strings.ReplaceAll(name, " ", "+"))
			break
		}
	}
	p := v.picked()
	for _, c := range t.Collections {
		slug := text.Slug(text.Fold(c))
		pool := p.shelf[t.Kind][slug]
		if len(pool) > 0 {
			add("collection", c, v.fill(on, w, v.today(slug, pool), moreCards), path+"collection="+slug)
			break
		}
	}
	return out
}

// stem is the name a series of films shares: "Harbor Dogs" of "Harbor Dogs 2: Home".
func stem(name string) string {
	s := name
	for i := range name { // the first colon or dash with more than one word before it
		if rest := name[i:]; (rest[0] == ':' || strings.HasPrefix(rest, " - ") || strings.HasPrefix(rest, " – ")) && strings.Contains(strings.TrimSpace(name[:i]), " ") {
			s = name[:i]
			break
		}
	}
	if s == name {
		s, _, _ = strings.Cut(name, ":")
	}
	words := strings.Fields(s)
	for len(words) > 1 {
		last := words[len(words)-1]
		_, roman := text.Roman(strings.ToLower(last))
		if _, err := strconv.Atoi(last); err != nil && !roman && !strings.EqualFold(last, "part") && !strings.EqualFold(last, "chapter") {
			break
		}
		words = words[:len(words)-1]
	}
	return strings.Join(words, " ")
}

// family finds the other parts of a series of films by their name. A name of one
// short word is shared by too many strangers to go by.
func (v *view) family(t *model.Title, w *catalog.Wall) []int32 {
	s := text.Fold(stem(t.Name))
	if t.Kind != model.Film || len(s) < 6 {
		return nil
	}
	var out []int32
	for _, i := range w.Beginning(s) {
		x := &w.Titles[i]
		if x.Key == t.Key || !v.may(x.Key) || !v.speaks(x) || x.PosterRef == "" || text.Fold(stem(x.Name)) != s {
			continue
		}
		// The same bare name years apart is a remake or a stranger, not a sequel.
		if text.Fold(x.Name) == s && text.Fold(t.Name) == s {
			continue
		}
		out = append(out, i)
	}
	slices.SortStableFunc(out, func(a, b int32) int { return cmp.Compare(w.Titles[a].Year, w.Titles[b].Year) })
	if len(out) > moreCards {
		return nil // a brand, not a story
	}
	return out
}

// with lists titles somebody plays in.
func (v *view) with(name string, on shown, n int) []api.Card {
	r := v.s.Index().Query(name, search.Options{Now: v.at, Limit: 4, Languages: v.p.prefs.Languages, Only: v.s.Mask(v.p.reach, v.who.Shut)})
	for _, g := range r.Groups {
		if g.ID != "people" {
			continue
		}
		for _, h := range g.Hits {
			if text.Fold(h.Title) != text.Fold(name) {
				continue
			}
			var out []api.Card
			for _, key := range h.Titles {
				if i, ok := v.s.TitleAt(key); ok && !on[key] && len(out) < n && v.may(key) && v.speaks(&v.s.Titles.All[i]) {
					on[key] = true
					out = append(out, v.title(i))
				}
			}
			return out
		}
	}
	return nil
}
