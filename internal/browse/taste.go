package browse

import (
	"cmp"
	"context"
	"math"
	"slices"
	"strings"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/catalog"
	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/taste"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// What a person likes is worked out from what they decided and watched, and kept with them until
// that changes or the titles do.

// usualFilm is how long a film is taken to be when nobody says, in seconds.
const usualFilm = 110 * 60

// told is a title with the genres that were told about it. The lists have those of the provider's
// shelf, and one called "Drama & Romance" makes a love story of The Godfather.
func (v *view) told(ctx context.Context, t *model.Title) *model.Title {
	d, ok := v.b.cat.Detail(ctx, t.Key)
	if !ok || len(d.Genres) == 0 {
		return t
	}
	x := *t
	x.Genres = d.Genres
	return &x
}

// seeds is what somebody showed of their taste.
func (v *view) seeds(ctx context.Context) []taste.Seed {
	var out []taste.Seed
	full := map[string]*model.Title{}
	add := func(key string, w float64, quiet bool) {
		root, _ := catalog.Root(v.s.Resolve(key))
		t, ok := v.s.Title(root)
		if !ok || t.Adult || !v.may(root) { // what was theirs before a grown-up narrowed the profile is not named again
			return
		}
		if full[root] == nil {
			full[root] = v.told(ctx, t)
		}
		out = append(out, taste.Seed{Title: full[root], Weight: w, Quiet: quiet})
	}
	type sitting struct {
		secs float64
		last int64
		by   map[string]float64
	}
	sat := map[string]*sitting{}
	for _, w := range v.p.watched {
		key := v.s.Resolve(w.Key)
		if !strings.HasPrefix(key, "m:") && !strings.HasPrefix(key, "s:") {
			continue
		}
		root, _ := catalog.Root(key)
		s := sat[root]
		if s == nil {
			s = &sitting{by: map[string]float64{}}
			sat[root] = s
		}
		s.secs += w.Secs
		s.by[key] += w.Secs
		s.last = max(s.last, w.At)
	}
	for root, s := range sat {
		t, ok := v.s.Title(root)
		if !ok {
			continue
		}
		stayed := 0
		for _, secs := range s.by {
			if secs >= 10*60 || t.RuntimeMin > 0 && secs >= float64(t.RuntimeMin)*60*0.5 {
				stayed++
			}
		}
		length := float64(cmp.Or(t.RuntimeMin*60, usualFilm))
		days := float64(v.now-s.last) / 86400
		add(root, taste.Watched(t.Kind, stayed, s.secs/length, s.secs, days), days > 120)
	}
	for _, it := range v.p.watchlist {
		add(it.Key, taste.Listed, false)
	}
	for key, m := range v.p.marks {
		if m.Seen && !strings.Contains(key, "/") {
			add(key, taste.Marked, true)
		}
	}
	for key, less := range v.p.verdicts {
		if less {
			add(key, taste.SaidLess, true)
		} else {
			add(key, taste.SaidMore, false)
		}
	}
	// Maps come in any order, and shelves should not change from one look to the next.
	slices.SortFunc(out, func(a, b taste.Seed) int {
		return cmp.Or(strings.Compare(a.Title.Key, b.Title.Key), cmp.Compare(b.Weight, a.Weight))
	})
	return out
}

// taste is what they like, over the titles that may stand on their shelves.
func (v *view) taste(ctx context.Context) *taste.Profile {
	x := v.picked().index
	v.p.mu.Lock()
	defer v.p.mu.Unlock()
	if v.p.taste == nil || v.p.tasteOf != x {
		v.p.taste, v.p.tasteOf = x.Profile(v.seeds(ctx), func(l string) bool { return copies.Understood(l, v.p.prefs.Languages) }), x
	}
	return v.p.taste
}

// abroad reports whether a title was made in a language that is not theirs, or, when nobody knows
// that, whether another one is spoken in it.
func (v *view) abroad(t *model.Title) bool {
	if t.Orig != "" {
		// A label other than English says that it was dubbed: a film from Hollywood is not from abroad
		// for a Spanish household that has it in Spanish.
		langs := v.p.prefs.Languages
		return !copies.Understood(t.Orig, langs) && !slices.ContainsFunc(t.Langs, func(l string) bool { return l != "en" && copies.Understood(l, langs) })
	}
	w, _ := v.wall(t.Kind)
	i, ok := v.s.TitleAt(t.Key)
	return ok && v.formats(w).Foreign.Has(i-w.First)
}

// unwanted reports whether somebody said they do not want to see a title, or its kind, on shelves.
func (v *view) unwanted(t *model.Title) bool {
	if less, said := v.p.verdicts[t.Key]; said {
		return less
	}
	if len(v.p.prefs.Without) == 0 {
		return false
	}
	// Films carry many genres and the later ones say little: a crime film with a romance in it is
	// no romance.
	for k, g := range t.Genres {
		if k > 1 {
			break
		}
		if slices.Contains(v.p.prefs.Without, text.Slug(text.Fold(g))) {
			return true
		}
	}
	return false
}

// known reports whether they are done with a title or have it on a list of their own.
func (v *view) knows(t *model.Title) bool {
	return v.p.marks[t.Key].Seen || v.p.listed[t.Key]
}

// suit puts a pool in the order of the person: mostly as it is, which is what makes the shelf what
// it says it is, and partly by how well each title fits them.
func (v *view) suit(ctx context.Context, w *catalog.Wall, pool []int32) []int32 {
	p := v.taste(ctx)
	if !p.Knows() || len(pool) < 3 {
		return pool
	}
	const theirs = 0.4
	type card struct {
		i     int32
		score float64
		place int
	}
	deck := make([]card, len(pool))
	for k, i := range pool {
		deck[k] = card{i, p.Rank(&w.Titles[i], w.Good[i], w.Fame[i]), k}
	}
	slices.SortStableFunc(deck, func(a, b card) int { return cmp.Compare(b.score, a.score) })
	rank := make([]float64, len(deck))
	order := make([]int, len(deck))
	for k := range deck {
		rank[k], order[k] = (1-theirs)*float64(deck[k].place)+theirs*float64(k), k
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(rank[a], rank[b]) })
	out := make([]int32, len(deck))
	for k, at := range order {
		out[k] = deck[at].i
	}
	return out
}

// luck is a number from 0 to 1 that is the same for a person, a name and a title all day.
func (v *view) luck(name, key string) float64 {
	at := v.at.In(v.zone())
	h := uint64(at.Year()*1000+at.YearDay())*1099511628211 + 14695981039346656037
	for _, s := range [...]string{name, v.p.id, key} {
		for i := range len(s) {
			h = (h ^ uint64(s[i])) * 1099511628211
		}
	}
	h ^= h >> 31
	return float64(h>>12) / (1 << 52)
}

// picks is the shelf made for one person. It has nothing on it that they know already.
func (v *view) picks(ctx context.Context, on shown, n int) []api.Card {
	x := v.picked()
	found := v.taste(ctx).Picks(taste.Ask{N: n,
		Want: func(i int) bool {
			t := &v.s.Titles.All[x.at[i]]
			_, said := v.p.verdicts[t.Key] // what they said "more" about they know
			return !said && !on[t.Key] && !v.knows(t) && !v.unwanted(t) && !v.p.sat[t.Key]
		},
		Abroad: v.abroad,
		Jitter: func(i int) float64 { return v.luck("picked", v.s.Titles.All[x.at[i]].Key) },
	})
	out := make([]api.Card, 0, len(found))
	for _, f := range found {
		t := &v.s.Titles.All[x.at[f.At]]
		on[t.Key] = true
		c := v.titleCard(t)
		if f.Like != nil {
			c.Why = "Like " + f.Like.Name
		}
		out = append(out, c)
	}
	return out
}

// ---- telling and asking ----

const (
	offered   = 36
	tastesTop = 8
)

// Taste is what the picks go by, for the person to look at and correct.
func (b *Browse) Taste(ctx context.Context, who model.Viewer) (*api.Taste, error) {
	v, err := b.view(ctx, who)
	if err != nil {
		return nil, err
	}
	p, x := v.taste(ctx), v.picked()
	out := &api.Taste{More: []api.Card{}, Less: []api.Card{}, Genres: []api.Facet{}, Offer: []api.Card{}, AllGenres: []api.Facet{}, From: p.From()}
	for _, it := range v.p.judged {
		root, _ := catalog.Root(v.s.Resolve(it.Key))
		c := api.Card{Key: it.Key, Kind: it.Snap.Kind, Title: it.Snap.Title, Year: it.Snap.Year, Poster: it.Snap.Poster}
		if t, ok := v.s.Title(root); ok {
			if !v.may(root) {
				continue
			}
			c = v.titleCard(t)
		} else if v.p.reach != catalog.Everyone {
			continue
		} else {
			v.marked(&c)
		}
		if it.Less {
			c.Taste = "less"
			out.Less = append(out.Less, c)
		} else {
			c.Taste = "more"
			out.More = append(out.More, c)
		}
	}
	count := map[string]int{}
	for _, kind := range []model.TitleKind{model.Film, model.Show} {
		for slug, pool := range x.genre[kind] {
			count[slug] += len(pool)
		}
	}
	name := func(slug string) string { return first(genreNames[slug], x.names[slug]) }
	for _, slug := range p.Genres() {
		if count[slug] > 0 && len(out.Genres) < tastesTop {
			out.Genres = append(out.Genres, api.Facet{ID: slug, Name: name(slug), Count: count[slug]})
		}
	}
	for slug, n := range count {
		if n >= 8 {
			out.AllGenres = append(out.AllGenres, api.Facet{ID: slug, Name: name(slug), Count: n})
		}
	}
	slices.SortFunc(out.AllGenres, func(a, b api.Facet) int { return strings.Compare(a.Name, b.Name) })
	out.Offer = v.offer()
	return out, nil
}

// offer deals well-known titles of every kind, for somebody to point at.
func (v *view) offer() []api.Card {
	x := v.picked()
	on := shown{}
	out := make([]api.Card, 0, offered)
	most := map[string]int{}
	for turn := 0; turn < 8 && len(out) < offered; turn++ {
		for k, slug := range usualGenres {
			kind := []model.TitleKind{model.Film, model.Show}[(turn+k)%2]
			w, _ := v.wall(kind)
			for _, i := range x.genre[kind][slug] {
				t := &w.Titles[i]
				if on[t.Key] || t.PosterID == "" || v.abroad(t) || v.unwanted(t) || w.Good[i] < 6.3 {
					continue
				}
				if most[slug] >= 3 || len(out) == offered {
					break
				}
				on[t.Key] = true
				most[slug]++
				out = append(out, v.titleCard(t))
				break
			}
		}
	}
	return out
}

// mostAbroad is how many of n cards may be from abroad on a shelf dealt from a pool. A shelf
// that is about such titles, as Anime is, has all it wants.
func (v *view) mostAbroad(ctx context.Context, w *catalog.Wall, pool []int32, n int) int {
	if v.p.prefs.Follow == "all" {
		return n
	}
	from := 0
	for _, i := range pool {
		from += btoi(v.abroad(&w.Titles[i]))
	}
	if from*10 > len(pool)*6 {
		return n
	}
	return int(math.Ceil(v.taste(ctx).Abroad() * float64(n)))
}
