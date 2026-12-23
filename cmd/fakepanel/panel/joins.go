package panel

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/Exploitacious/tallylamp/cmd/fakepanel/catalog"
)

// providerUser signs in to the provider behind the engine, with itself as the password. The panel plays both.
const providerUser = "provider"

// joins is what Dispatcharr does to films: asked about a second copy of one, it deletes the entry of the
// first, whose number is then unknown to everybody (internal/engine/dispatcharr, films.go).
type joins struct {
	mu   sync.Mutex
	last map[*catalog.Film]int
	gone map[int]bool
}

// asked notes a question about a film that came through the engine.
func (p *Panel) asked(m *catalog.Movie, account string) {
	if p.cfg.AdminKey == "" || account == providerUser {
		return
	}
	j := &p.joins
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.last == nil {
		j.last, j.gone = map[*catalog.Film]int{}, map[int]bool{}
	}
	if was := j.last[m.Film]; was != 0 && was != m.ID {
		j.gone[was] = true
		p.line.mu.Lock()
		p.line.note(Event{Event: "joined", Kind: "movie", Source: "movie:" + strconv.Itoa(was), Account: account})
		p.line.mu.Unlock()
	}
	j.last[m.Film] = m.ID
}

func (p *Panel) isGone(id int) bool {
	p.joins.mu.Lock()
	defer p.joins.mu.Unlock()
	return p.joins.gone[id]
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
	give := func(kind string, ids []int) {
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
	give(kind, rows)
	give("episode", episodes)
	return nil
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

// copiesOf is GET /api/vod/movies/{id}/providers/: the engine's own knowledge, and the provider's number.
func (p *Panel) copiesOf(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	m := p.film(id)
	if m == nil {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, http.StatusOK, []obj{{"id": 100000 + m.ID, "stream_id": strconv.Itoa(m.ID), "container_extension": m.Ext}})
}
