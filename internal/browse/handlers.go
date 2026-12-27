package browse

import (
	"net/http"
	"strconv"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// readLimit is how long an answer from memory and the store may take before
// something is wrong.
const readLimit = 5 * time.Second

// Routes attaches every page this package answers.
func (b *Browse) Routes(s *api.Server) {
	s.Handle("GET /api/home", func(w http.ResponseWriter, r *http.Request, who api.Who) error {
		return answer(w, r)(b.Home(r.Context(), who.Viewer()))
	})
	s.Handle("GET /api/scopes", func(w http.ResponseWriter, r *http.Request, who api.Who) error {
		return answer(w, r)(b.Scopes(r.Context(), who.Viewer()))
	})
	s.Handle("GET /api/hidden", func(w http.ResponseWriter, r *http.Request, who api.Who) error {
		return answer(w, r)(b.Hidden(r.Context(), who.Viewer()))
	})
	s.Handle("GET /api/guide/sync", func(w http.ResponseWriter, r *http.Request, who api.Who) error {
		q := params{r: r}
		ask := GuideAsk{Scope: q.text("scope"), From: int64(q.whole("from")), Hours: q.number("hours"), Sort: q.text("sort"), All: q.yes("all"), Favs: q.text("favs")}
		since := q.text("since")
		if q.err != nil {
			return q.err
		}
		g, err := b.Sync(r.Context(), who.Viewer(), ask)
		if err != nil {
			return err
		}
		return api.WriteSync(w, r, since, g)
	})
	s.Handle("GET /api/guide", func(w http.ResponseWriter, r *http.Request, who api.Who) error {
		q := params{r: r}
		ask := q.guide()
		ask.Offset, ask.Limit = q.whole("offset"), q.whole("limit")
		if q.err != nil {
			return q.err
		}
		return answer(w, r)(b.Guide(r.Context(), who.Viewer(), ask))
	})
	s.Handle("GET /api/guide/place", func(w http.ResponseWriter, r *http.Request, who api.Who) error {
		q := params{r: r}
		ask, key, number := q.guide(), q.text("channel"), q.whole("number")
		if q.err != nil {
			return q.err
		}
		return answer(w, r)(b.Place(r.Context(), who.Viewer(), ask, key, number))
	})
	s.Handle("GET /api/channels/{key}", func(w http.ResponseWriter, r *http.Request, who api.Who) error {
		q := params{r: r}
		back := q.whole("back")
		if q.err != nil {
			return q.err
		}
		return answer(w, r)(b.Channel(r.Context(), who.Viewer(), r.PathValue("key"), back))
	})
	s.Handle("GET /api/channels/{key}/program", func(w http.ResponseWriter, r *http.Request, who api.Who) error {
		q := params{r: r}
		start := q.whole("start")
		if q.err != nil {
			return q.err
		}
		return answer(w, r)(b.Program(r.Context(), who.Viewer(), r.PathValue("key"), int64(start)))
	})
	s.Handle("GET /api/taste", func(w http.ResponseWriter, r *http.Request, who api.Who) error {
		return answer(w, r)(b.Taste(r.Context(), who.Viewer()))
	})
	s.Handle("GET /api/tune", func(w http.ResponseWriter, r *http.Request, who api.Who) error {
		return answer(w, r)(b.Tune(r.Context(), who.Viewer(), r.URL.Query().Get("n")))
	})
	s.Handle("GET /api/events", func(w http.ResponseWriter, r *http.Request, who api.Who) error {
		q := params{r: r}
		return answer(w, r)(b.Events(r.Context(), who.Viewer(), q.text("when"), q.text("sport"), q.text("q")))
	})
	for kind, path := range map[model.TitleKind]string{model.Film: "films", model.Show: "shows"} {
		s.Handle("GET /api/browse/"+path, func(w http.ResponseWriter, r *http.Request, who api.Who) error {
			q := params{r: r}
			ask := WallAsk{Kind: kind, Sort: q.text("sort"), Genre: q.text("genre"), Collection: q.text("collection"), Decade: q.text("decade"), Rating: q.number("rating"),
				Lang: q.text("lang"), UHD: q.yes("uhd"), HDR: q.yes("hdr"), Surround: q.yes("surround"), Subs: q.yes("subs"), Unseen: q.yes("unseen"), House: q.yes("house"), Words: q.text("q"), Offset: q.whole("offset"), Limit: q.whole("limit")}
			if q.err != nil {
				return q.err
			}
			return answer(w, r)(b.Wall(r.Context(), who.Viewer(), ask))
		})
		s.Handle("GET /api/shelves/"+path, func(w http.ResponseWriter, r *http.Request, who api.Who) error {
			return answer(w, r)(b.Shelves(r.Context(), who.Viewer(), kind))
		})
	}
	s.Handle("GET /api/titles/{key}", func(w http.ResponseWriter, r *http.Request, who api.Who) error {
		return answer(w, r)(b.Title(r.Context(), who.Viewer(), r.PathValue("key"), api.AskOf(api.ReadCaps(r.URL.Query().Get("on")), "auto", who.Away, 0, false)))
	})
	s.Handle("PUT /api/titles/{key}/copy", b.putCopy)
	s.Handle("DELETE /api/titles/{key}/copy", b.putCopy)
	s.Handle("GET /api/search", func(w http.ResponseWriter, r *http.Request, who api.Who) error {
		q := params{r: r}
		words, all, kind := q.text("q"), q.yes("all"), q.text("kind")
		if kind == "" {
			return answer(w, r)(b.Search(r.Context(), who.Viewer(), words, all))
		}
		offset, limit := q.whole("offset"), q.whole("limit")
		if q.err != nil {
			return q.err
		}
		return answer(w, r)(b.SearchPage(r.Context(), who.Viewer(), words, all, kind, offset, limit))
	})
	s.Handle("GET /api/library", func(w http.ResponseWriter, r *http.Request, who api.Who) error {
		return answer(w, r)(b.Library(r.Context(), who.Viewer()))
	})
	s.Handle("GET /img/{id}/{width}", func(w http.ResponseWriter, r *http.Request, who api.Who) error {
		im := b.images()
		if im == nil || !who.Adult() && b.cat.Current().HidesPicture(Reach(store.Kid, who.Sees()), r.PathValue("id")) {
			return gone("That image")
		}
		im.ServeHTTP(w, r)
		return nil
	})
}

// answer writes what an answer returned.
func answer(w http.ResponseWriter, r *http.Request) func(v any, err error) error {
	return func(v any, err error) error {
		if err != nil {
			return err
		}
		return api.WriteJSON(w, r, http.StatusOK, v)
	}
}

// params reads a query string and remembers the first thing wrong with it.
type params struct {
	r   *http.Request
	err error
}

// guide reads which list of the guide is asked about, and for which hours.
func (p *params) guide() GuideAsk {
	return GuideAsk{Scope: p.text("scope"), From: int64(p.whole("from")), Hours: p.number("hours"), Words: p.text("q"), Sort: p.text("sort"), All: p.yes("all"), Favs: p.text("favs"), Bare: p.yes("bare"), Names: p.yes("names")}
}

func (p *params) text(name string) string {
	s := p.r.URL.Query().Get(name)
	if len(s) > 300 {
		p.err = bad("That request is too long.")
		return ""
	}
	return s
}

func (p *params) yes(name string) bool {
	s := p.r.URL.Query().Get(name)
	return s == "1" || s == "true"
}

func (p *params) number(name string) float64 {
	s := p.r.URL.Query().Get(name)
	if s == "" {
		return 0
	}
	n, err := strconv.ParseFloat(s, 64)
	if err != nil || n != n || n < 0 || n > 1e12 {
		p.err = bad(name + " must be a number.")
		return 0
	}
	return n
}

func (p *params) whole(name string) int { return int(p.number(name)) }
