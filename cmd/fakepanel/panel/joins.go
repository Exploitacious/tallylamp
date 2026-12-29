package panel

import (
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/Exploitacious/tallylamp/cmd/fakepanel/catalog"
)

// providerUser signs in to the provider behind the engine, with itself as the password. The panel plays both.
const providerUser = "provider"

// joins is what Dispatcharr does to films: asked about a second copy of one, it puts the file of the first under
// the second's entry and deletes the first's, whose number is then unknown to everybody. An entry with several
// files hands out the oldest relation unless the address names one (stream_id), until a refresh of the library
// separates them again (internal/engine/dispatcharr, films.go).
//
// A file is known by the catalog's number of its row, which is also the provider's number (stream_id).
type joins struct {
	mu    sync.Mutex
	last  map[*catalog.Film]int
	under map[int]int // a file that is under another row's entry: its own is gone
}

// asked notes a question about a film that came through the engine.
func (p *Panel) asked(m *catalog.Movie, account string) {
	if p.cfg.AdminKey == "" || account == providerUser {
		return
	}
	j := &p.joins
	j.mu.Lock()
	if j.last == nil {
		j.last = map[*catalog.Film]int{}
	}
	was := j.last[m.Film]
	j.last[m.Film] = m.ID
	j.mu.Unlock()
	if was != 0 && was != m.ID {
		p.Join(m.ID, was)
	}
}

// Join puts the files of one movie's entry under another's and deletes the first, by their numbers in the
// catalog. The two need not be of one film: an engine goes by what the provider says they are.
func (p *Panel) Join(keep, gone int) {
	j := &p.joins
	j.mu.Lock()
	if at, ok := j.under[keep]; ok {
		keep = at
	}
	if _, ok := j.under[gone]; ok || keep == gone {
		j.mu.Unlock()
		return
	}
	if j.under == nil {
		j.under = map[int]int{}
	}
	for file, at := range j.under {
		if at == gone {
			j.under[file] = keep
		}
	}
	j.under[gone] = keep
	j.mu.Unlock()
	p.line.mu.Lock()
	defer p.line.mu.Unlock()
	p.line.note(Event{Event: "joined", Kind: "movie", Source: "movie:" + strconv.Itoa(gone)})
}

// Refresh reads the library again, as Dispatcharr does now and then: every file that was joined away has an
// entry of its own again, under a new number.
func (p *Panel) Refresh() {
	p.joins.mu.Lock()
	apart := slices.Sorted(maps.Keys(p.joins.under))
	clear(p.joins.under)
	p.joins.mu.Unlock()
	p.numbers.mu.Lock()
	defer p.numbers.mu.Unlock()
	p.numbers.give("movie", apart)
}

func (p *Panel) isGone(id int) bool {
	p.joins.mu.Lock()
	defer p.joins.mu.Unlock()
	_, ok := p.joins.under[id]
	return ok
}

// files are those under an entry, the one that plays unnamed first; none when the entry is gone.
func (p *Panel) files(id int) []int {
	p.joins.mu.Lock()
	defer p.joins.mu.Unlock()
	if _, gone := p.joins.under[id]; gone {
		return nil
	}
	out := []int{id}
	for file, at := range p.joins.under {
		if at == id {
			out = append(out, file)
		}
	}
	slices.Sort(out) // relations are numbered as their files are
	return out
}

// named is the file a request for an entry is given: the one stream_id names, else the first.
func named(files []int, r *http.Request) int {
	if want, err := strconv.Atoi(r.URL.Query().Get("stream_id")); err == nil && slices.Contains(files, want) {
		return want
	}
	return files[0]
}

// film is one the engine still knows by this number.
func (p *Panel) film(id int) *catalog.Movie {
	id, ok := p.real("movie", id)
	if !ok || p.isGone(id) {
		return nil
	}
	return p.cat.Movie(id)
}

// numbers are rows the engine has under other numbers than the catalog, as after a refresh of
// its library that made them anew.
type numbers struct {
	mu    sync.Mutex
	shown map[string]map[int]int // kind to the catalog's number to the one that is listed
	back  map[string]map[int]int
	last  int
}

// Renumber gives every copy of a film, or every row of a show and all its episodes, another
// number. The old ones answer 404. id is any copy, by its number in the catalog.
func (p *Panel) Renumber(kind string, id int) error {
	var rows, episodes []int
	switch kind {
	case "movie":
		m := p.cat.Movie(id)
		if m == nil {
			return fmt.Errorf("no movie %d", id)
		}
		for _, x := range p.cat.Movies {
			if x.Film == m.Film {
				rows = append(rows, x.ID)
			}
		}
	case "series":
		s := p.cat.SeriesRow(id)
		if s == nil {
			return fmt.Errorf("no series %d", id)
		}
		for _, x := range p.cat.Series {
			if x.Show == s.Show {
				rows = append(rows, x.ID)
				for _, e := range p.cat.Episodes(x) {
					episodes = append(episodes, e.ID)
				}
			}
		}
	default:
		return fmt.Errorf("a %q has no number to change", kind)
	}
	n := &p.numbers
	n.mu.Lock()
	defer n.mu.Unlock()
	n.give(kind, rows)
	n.give("episode", episodes)
	return nil
}

// give lists rows under new numbers. It needs n.mu.
func (n *numbers) give(kind string, ids []int) {
	if n.shown == nil {
		n.shown, n.back, n.last = map[string]map[int]int{}, map[string]map[int]int{}, 900_000_000
	}
	if n.shown[kind] == nil {
		n.shown[kind], n.back[kind] = map[int]int{}, map[int]int{}
	}
	for _, id := range ids {
		delete(n.back[kind], n.shown[kind][id])
		n.last++
		n.shown[kind][id], n.back[kind][n.last] = n.last, id
	}
}

// number is what a row of the catalog is listed under.
func (p *Panel) number(kind string, id int) int {
	p.numbers.mu.Lock()
	defer p.numbers.mu.Unlock()
	if to, ok := p.numbers.shown[kind][id]; ok {
		return to
	}
	return id
}

// real is the catalog's number for one that somebody asks for.
func (p *Panel) real(kind string, id int) (int, bool) {
	p.numbers.mu.Lock()
	defer p.numbers.mu.Unlock()
	if to, ok := p.numbers.back[kind][id]; ok {
		return to, true
	}
	_, moved := p.numbers.shown[kind][id]
	return id, !moved
}

// search is GET /api/vod/movies/ and /api/vod/series/ with name=: part of a name, in any case.
func (p *Panel) search(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		want := strings.ToLower(r.URL.Query().Get("name"))
		found := []obj{}
		add := func(id, year int, name string) {
			if strings.Contains(strings.ToLower(name), want) && len(found) < 100 {
				found = append(found, obj{"id": p.number(kind, id), "name": name, "language": "", "year": orNone(year)})
			}
		}
		if kind == "movie" {
			for _, m := range p.cat.Movies {
				if !p.isGone(m.ID) {
					add(m.ID, m.Year, m.Name)
				}
			}
		} else {
			for _, s := range p.cat.Series {
				add(s.ID, s.Show.Year, s.Name)
			}
		}
		writeJSON(w, http.StatusOK, obj{"count": len(found), "next": nil, "previous": nil, "results": found})
	}
}

// orNone is a year in the engine's own answers, which have null where the lists have "".
func orNone(year int) any {
	if year == 0 {
		return nil
	}
	return year
}

// copiesOf is GET /api/vod/movies/{id}/providers/: the engine's own knowledge of the files under an entry, each
// with the provider's number and its row as the provider listed it.
func (p *Panel) copiesOf(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	m := p.film(id)
	if m == nil {
		http.NotFound(w, r)
		return
	}
	out := []obj{}
	for _, file := range p.files(m.ID) {
		x := p.cat.Movie(file)
		out = append(out, obj{
			"id": 100000 + file, "stream_id": strconv.Itoa(file), "container_extension": x.Ext,
			// The row is as the provider sent it, blanks around the name and all; the lists are of names that were cleaned.
			"custom_properties": obj{"basic_data": obj{"name": x.Name + " ", "stream_id": file, "container_extension": x.Ext}},
			// The account carries the provider's login, as Dispatcharr's does.
			"m3u_account": obj{"id": 1, "priority": 0, "username": "CANARY-PROVIDER-USER", "password": "CANARY-PROVIDER-PASS"},
		})
	}
	writeJSON(w, http.StatusOK, out)
}
