// Package trakttest is a stand-in for Trakt, for tests and for cmd/fakepanel. It keeps the service's
// manners: the three headers, a sign-in by a code somebody approves, refresh tokens good once, and a
// history that takes every double it is sent. Everything in it is invented.
package trakttest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ClientID and Secret are the app the stand-in knows.
const (
	ClientID = "stand-in-app"
	Secret   = "stand-in-secret"
)

// Play is one entry of the history: a film, or with Season and Number an episode of a show.
type Play struct {
	TMDB    int    `json:"tmdb"`
	Episode bool   `json:"episode,omitempty"`
	Season  int    `json:"season,omitempty"`
	Number  int    `json:"number,omitempty"`
	At      string `json:"at"`
}

// Scrobble is one "plays now" or "stopped".
type Scrobble struct {
	Action   string  `json:"action"`
	TMDB     int     `json:"tmdb"`
	Season   int     `json:"season,omitempty"`
	Number   int     `json:"number,omitempty"`
	Progress float64 `json:"progress"`
}

// State is what the stand-in holds.
type State struct {
	History   []Play     `json:"history"`
	Scrobbles []Scrobble `json:"scrobbles"`
	Movies    []int      `json:"watchlistMovies"`
	Shows     []int      `json:"watchlistShows"`
	Revoked   int        `json:"revoked"`
}

// Fake is the stand-in. Its methods are safe for concurrent use.
type Fake struct {
	mu       sync.Mutex
	state    State
	codes    map[string]*code  // by device code
	access   map[string]string // by token, whose it is
	refresh  map[string]string
	user     string // who types the next code
	lacks    []Play
	garbled  bool
	n        int
	asked    []string
	away     bool
	busy     int
	life     int // seconds an access token lasts
	changed  int
	NeedsKey bool // the app has a secret, and it must be sent
}

type code struct {
	user                   string
	approved, denied, used bool
}

// New is a fresh one.
func New() *Fake {
	return &Fake{codes: map[string]*code{}, access: map[string]string{}, refresh: map[string]string{}, user: "stand-in-viewer", life: 7 * 86400}
}

func (f *Fake) set(fn func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn()
}

// State is a copy of what it holds.
func (f *Fake) State() State {
	f.mu.Lock()
	defer f.mu.Unlock()
	s := f.state
	s.History, s.Scrobbles = slices.Clone(s.History), slices.Clone(s.Scrobbles)
	s.Movies, s.Shows = slices.Clone(s.Movies), slices.Clone(s.Shows)
	return s
}

// Asked are the calls so far.
func (f *Fake) Asked() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.asked)
}

// Watched adds to the history as if it had been watched elsewhere.
func (f *Fake) Watched(p Play) {
	f.set(func() {
		if p.At == "" {
			p.At = time.Now().UTC().Format(time.RFC3339)
		}
		f.state.History = append(f.state.History, p)
		f.changed++
	})
}

// Want puts a film or a show on the watchlist.
func (f *Fake) Want(tmdb int, show bool) {
	f.set(func() {
		if show {
			f.state.Shows = append(f.state.Shows, tmdb)
		} else {
			f.state.Movies = append(f.state.Movies, tmdb)
		}
		f.changed++
	})
}

// Lack makes the stand-in not know something, so that a history it is sent names it under not_found: a
// film or a whole show by its number, a season with Episode and no Number, or one episode. Know takes all of that back.
func (f *Fake) Lack(p Play) { f.set(func() { f.lacks = append(f.lacks, p) }) }
func (f *Fake) Know()       { f.set(func() { f.lacks = nil }) }

// Garble makes it answer a history it was sent with a page that is no answer of its API.
func (f *Fake) Garble(on bool) { f.set(func() { f.garbled = on }) }

// SignsIn is who types the codes from now on; "" is an account that does not say its name.
func (f *Fake) SignsIn(user string) { f.set(func() { f.user = user }) }

// Approve lets the sign-in with that code through; Deny says no to it. False: there is no such code.
func (f *Fake) Approve(user string) bool { return f.decide(user, true) }

// Deny says no.
func (f *Fake) Deny(user string) bool { return f.decide(user, false) }

func (f *Fake) decide(user string, yes bool) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.codes {
		if c.user == user {
			c.approved, c.denied = yes, !yes
			return true
		}
	}
	return false
}

// Away makes every call fail; Busy turns the next n away with "too many requests"; Life sets how long
// new access tokens last; SignOutAll takes every token back, as when somebody removes the app at Trakt.
func (f *Fake) Away(on bool)  { f.set(func() { f.away = on }) }
func (f *Fake) Busy(n int)    { f.set(func() { f.busy = n }) }
func (f *Fake) Life(secs int) { f.set(func() { f.life = secs }) }
func (f *Fake) SignOutAll()   { f.set(func() { clear(f.access); clear(f.refresh) }) }

func say(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v) // the reader hung up: nothing to do
	}
}

type ids struct {
	TMDB int `json:"tmdb"`
}

type obj = map[string]any

type sentMovie struct {
	IDs ids    `json:"ids"`
	At  string `json:"watched_at"`
}

type sentShow struct {
	IDs     ids          `json:"ids"`
	Seasons []sentSeason `json:"seasons,omitempty"`
}

type sentSeason struct {
	Number   int           `json:"number"`
	Episodes []sentEpisode `json:"episodes,omitempty"`
}

type sentEpisode struct {
	Number int    `json:"number"`
	At     string `json:"watched_at"`
}

// add takes a history into its own, but for what it does not know, and answers as the service does: what
// is missing under a show comes back as that show once for each miss, holding only that season or episode.
func (f *Fake) add(movies []sentMovie, shows []sentShow) obj {
	lacks := func(want Play) bool {
		return slices.ContainsFunc(f.lacks, func(p Play) bool {
			return p.TMDB == want.TMDB && p.Episode == want.Episode && p.Season == want.Season && p.Number == want.Number
		})
	}
	noMovies, noShows, noSeasons, noEpisodes := []sentMovie{}, []sentShow{}, []sentShow{}, []sentShow{}
	added := obj{"movies": 0, "episodes": 0}
	for _, m := range movies {
		if lacks(Play{TMDB: m.IDs.TMDB}) {
			noMovies = append(noMovies, m)
			continue
		}
		added["movies"] = added["movies"].(int) + 1
		f.state.History = append(f.state.History, Play{TMDB: m.IDs.TMDB, At: m.At})
	}
	for _, s := range shows {
		if lacks(Play{TMDB: s.IDs.TMDB}) {
			noShows = append(noShows, s)
			continue
		}
		for _, season := range s.Seasons {
			if lacks(Play{TMDB: s.IDs.TMDB, Episode: true, Season: season.Number}) {
				noSeasons = append(noSeasons, sentShow{s.IDs, []sentSeason{season}})
				continue
			}
			for _, e := range season.Episodes {
				if lacks(Play{TMDB: s.IDs.TMDB, Episode: true, Season: season.Number, Number: e.Number}) {
					noEpisodes = append(noEpisodes, sentShow{s.IDs, []sentSeason{{season.Number, []sentEpisode{e}}}})
					continue
				}
				added["episodes"] = added["episodes"].(int) + 1
				f.state.History = append(f.state.History, Play{TMDB: s.IDs.TMDB, Episode: true, Season: season.Number, Number: e.Number, At: e.At})
			}
		}
	}
	f.changed++
	return obj{"added": added, "updated": obj{"movies": 0, "episodes": 0},
		"not_found": obj{"movies": noMovies, "shows": noShows, "seasons": noSeasons, "episodes": noEpisodes}}
}

// ServeHTTP answers below wherever it is mounted.
func (f *Fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	for _, root := range []string{"/oauth/", "/users/", "/sync/", "/scrobble/", "/_"} {
		if i := strings.LastIndex(path, root); i >= 0 {
			path = path[i:]
			break
		}
	}
	switch path { // the controls of the stand-in itself, for a browser test
	case "/_state":
		say(w, http.StatusOK, f.State())
		return
	case "/_approve":
		if !f.Approve(r.URL.Query().Get("code")) {
			say(w, http.StatusNotFound, obj{})
			return
		}
		say(w, http.StatusOK, obj{})
		return
	case "/_watched":
		q := r.URL.Query()
		n := func(k string) int { v, _ := strconv.Atoi(q.Get(k)); return v }
		f.Watched(Play{TMDB: n("tmdb"), Episode: n("season") > 0, Season: n("season"), Number: n("number")})
		say(w, http.StatusOK, obj{})
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, r.Method+" "+path)
	switch {
	case f.away:
		say(w, http.StatusBadGateway, obj{})
		return
	case f.busy > 0:
		f.busy--
		w.Header().Set("Retry-After", "0")
		say(w, http.StatusTooManyRequests, obj{})
		return
	case r.Header.Get("trakt-api-version") != "2", r.Header.Get("trakt-api-key") != ClientID, !strings.HasPrefix(r.Header.Get("User-Agent"), "Tallylamp v"):
		say(w, http.StatusForbidden, obj{})
		return
	}
	var in struct {
		ClientID     string  `json:"client_id"`
		ClientSecret string  `json:"client_secret"`
		Code         string  `json:"code"`
		Refresh      string  `json:"refresh_token"`
		Token        string  `json:"token"`
		Progress     float64 `json:"progress"`
		Movie        *struct {
			IDs ids `json:"ids"`
		} `json:"movie"`
		Show *struct {
			IDs ids `json:"ids"`
		} `json:"show"`
		Episode *struct{ Season, Number int } `json:"episode"`
		Movies  []sentMovie                   `json:"movies"`
		Shows   []sentShow                    `json:"shows"`
	}
	if r.Method == http.MethodPost && json.NewDecoder(r.Body).Decode(&in) != nil {
		say(w, http.StatusBadRequest, obj{})
		return
	}
	issue := func(user string) {
		f.n++
		a, b := "access-"+strconv.Itoa(f.n), "refresh-"+strconv.Itoa(f.n)
		f.access[a], f.refresh[b] = user, user
		say(w, http.StatusOK, obj{"access_token": a, "refresh_token": b, "expires_in": f.life, "created_at": time.Now().Unix(), "token_type": "bearer"})
	}
	switch path {
	case "/oauth/device/code":
		f.n++
		device, user := "device-"+strconv.Itoa(f.n), fmt.Sprintf("CODE%04d", f.n)
		f.codes[device] = &code{user: user}
		say(w, http.StatusOK, obj{"device_code": device, "user_code": user, "verification_url": "https://auth.trakt.tv/activate", "expires_in": 600, "interval": 0})
		return
	case "/oauth/device/token":
		c := f.codes[in.Code]
		switch {
		case f.NeedsKey && in.ClientSecret != Secret:
			say(w, http.StatusUnauthorized, obj{})
		case c == nil:
			say(w, http.StatusNotFound, nil)
		case c.used:
			say(w, http.StatusConflict, nil)
		case c.denied:
			say(w, http.StatusTeapot, nil)
		case !c.approved:
			say(w, http.StatusBadRequest, nil)
		default:
			c.used = true
			issue(f.user)
		}
		return
	case "/oauth/token":
		user, ok := f.refresh[in.Refresh]
		if !ok {
			say(w, http.StatusBadRequest, obj{"error": "invalid_grant", "error_description": "session not found"})
			return
		}
		delete(f.refresh, in.Refresh) // good once
		issue(user)
		return
	case "/oauth/revoke":
		delete(f.access, in.Token)
		f.state.Revoked++
		say(w, http.StatusOK, obj{})
		return
	}
	user, signed := f.access[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
	if !signed {
		say(w, http.StatusUnauthorized, nil)
		return
	}
	switch {
	case path == "/users/settings":
		say(w, http.StatusOK, obj{"user": obj{"username": user}})
	case path == "/sync/last_activities":
		at := strconv.Itoa(f.changed)
		say(w, http.StatusOK, obj{"movies": obj{"watched_at": at, "watchlisted_at": at}, "episodes": obj{"watched_at": at}, "shows": obj{"watchlisted_at": at}})
	case path == "/sync/watched/movies":
		last := map[int]string{}
		for _, p := range f.state.History {
			if !p.Episode && p.At > last[p.TMDB] {
				last[p.TMDB] = p.At
			}
		}
		out := []any{}
		for id, at := range last {
			out = append(out, obj{"plays": 1, "last_watched_at": at, "movie": obj{"ids": ids{id}}})
		}
		say(w, http.StatusOK, out)
	case path == "/sync/watched/shows":
		shows := map[int]map[int]map[int]string{}
		for _, p := range f.state.History {
			if !p.Episode {
				continue
			}
			if shows[p.TMDB] == nil {
				shows[p.TMDB] = map[int]map[int]string{}
			}
			if shows[p.TMDB][p.Season] == nil {
				shows[p.TMDB][p.Season] = map[int]string{}
			}
			shows[p.TMDB][p.Season][p.Number] = max(p.At, shows[p.TMDB][p.Season][p.Number])
		}
		out := []any{}
		for id, seasons := range shows {
			if r.URL.Query().Get("extended") != "progress" {
				out = append(out, obj{"show": obj{"ids": ids{id}}})
				continue
			}
			var list []any
			for n, eps := range seasons {
				var es []any
				for e, at := range eps {
					es = append(es, obj{"number": e, "last_watched_at": at, "plays": 1})
				}
				list = append(list, obj{"number": n, "episodes": es})
			}
			out = append(out, obj{"show": obj{"ids": ids{id}}, "seasons": list})
		}
		say(w, http.StatusOK, out)
	case strings.HasPrefix(path, "/sync/watchlist/"):
		list, kind := f.state.Movies, "movie"
		if strings.HasPrefix(path, "/sync/watchlist/shows") {
			list, kind = f.state.Shows, "show"
		}
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		const size = 2 // small, so that paging is used
		from := min((max(page, 1)-1)*size, len(list))
		out := []any{}
		for _, id := range list[from:min(from+size, len(list))] {
			out = append(out, obj{"type": kind, kind: obj{"ids": ids{id}}})
		}
		w.Header().Set("X-Pagination-Page-Count", strconv.Itoa(max((len(list)+size-1)/size, 1)))
		say(w, http.StatusOK, out)
	case path == "/sync/history" && r.Method == http.MethodPost:
		if f.garbled {
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte("<html>one moment</html>")) // the reader hung up: nothing to do
			return
		}
		say(w, http.StatusCreated, f.add(in.Movies, in.Shows))
	case strings.HasPrefix(path, "/scrobble/"):
		s := Scrobble{Action: strings.TrimPrefix(path, "/scrobble/"), Progress: in.Progress}
		if in.Movie != nil {
			s.TMDB = in.Movie.IDs.TMDB
		}
		if in.Show != nil && in.Episode != nil {
			s.TMDB, s.Season, s.Number = in.Show.IDs.TMDB, in.Episode.Season, in.Episode.Number
		}
		f.state.Scrobbles = append(f.state.Scrobbles, s)
		say(w, http.StatusCreated, obj{"action": s.Action})
	default:
		say(w, http.StatusNotFound, nil)
	}
}
