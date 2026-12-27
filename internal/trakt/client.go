// Package trakt talks to Trakt (api.trakt.tv, sign-in at auth.trakt.tv) as its documentation and
// OpenAPI file had it in December 2026: an app the house registers there, a sign-in by a code shown on
// the screen, tokens of seven days whose refresh tokens are good once, one change a second for each
// person, and history that Trakt does not check for doubles, which is this side's job.
package trakt

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Exploitacious/tallylamp/internal/polite"
)

// Where the service is: sign-in is on a host of its own.
const (
	API  = "https://api.trakt.tv"
	Auth = "https://auth.trakt.tv"
)

// App is what the house registered. New apps are given no secret by default; one that has one sends it.
type App struct {
	ClientID     string
	ClientSecret string
}

// Tokens are one person's sign-in.
type Tokens struct {
	Access  string
	Refresh string
	Expires time.Time
}

// Code is a sign-in on its way: what the person types, and where.
type Code struct {
	Device   string // ours, never shown
	User     string
	URL      string
	Expires  time.Time
	Interval time.Duration
}

// Why a request came to nothing.
var (
	ErrKey     = errors.New("trakt: the app is refused")
	ErrRevoked = errors.New("trakt: the sign-in is not good any more")
	ErrSlow    = errors.New("trakt: too many requests")
	ErrAway    = errors.New("trakt: the service is away")
	ErrFull    = errors.New("trakt: the account has no room for more")
	ErrLocked  = errors.New("trakt: the account is locked")
	ErrPending = errors.New("trakt: nobody has typed the code yet")
	ErrHurry   = errors.New("trakt: asked too often")
	ErrExpired = errors.New("trakt: the code ran out")
	ErrDenied  = errors.New("trakt: they said no")
)

// SlowFor is ErrSlow with how long the service asked to be left alone.
type SlowFor struct{ Wait time.Duration }

func (e SlowFor) Error() string        { return ErrSlow.Error() }
func (e SlowFor) Is(target error) bool { return target == ErrSlow }

// Item names a film, or one episode of a show, by the show's number and the episode's place in it.
type Item struct {
	Episode bool
	TMDB    int // the film's or the show's
	Season  int
	Number  int
}

// Play is an Item somebody watched, and when.
type Play struct {
	Item
	At time.Time
}

// Client is the house's connection. Its methods are safe for concurrent use.
type Client struct {
	http      *polite.Client
	api, auth string

	mu   sync.Mutex
	last map[string]time.Time // the last change made with each token
	pace time.Duration
}

// New makes a client. agent is "Tallylamp vX"; stand is the address of a stand-in that is both hosts,
// empty for the service itself.
func New(agent, stand string) (*Client, error) {
	h, err := polite.New(agent, stand)
	if err != nil {
		return nil, err
	}
	c := &Client{http: h, api: API, auth: Auth, last: map[string]time.Time{}, pace: 1100 * time.Millisecond}
	if stand != "" {
		c.api = strings.TrimRight(stand, "/")
		c.auth, c.pace = c.api, 0
	}
	return c, nil
}

func (c *Client) send(ctx context.Context, a App, access, method, address string, in any) (*polite.Response, error) {
	var body []byte
	if in != nil {
		var err error
		if body, err = json.Marshal(in); err != nil {
			return nil, err
		}
	}
	h := http.Header{"Content-Type": {"application/json"}, "Trakt-Api-Version": {"2"}, "Trakt-Api-Key": {a.ClientID}}
	if access != "" {
		h.Set("Authorization", "Bearer "+access)
		if method != http.MethodGet {
			if err := c.turn(ctx, access); err != nil {
				return nil, err
			}
		}
	}
	res, err := c.http.Do(ctx, polite.Request{Method: method, URL: address, Header: h, Body: body, Limit: 16 << 20})
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%w: %w", ErrAway, err)
	}
	return res, nil
}

// turn waits until the person's next change may be made: one a second.
func (c *Client) turn(ctx context.Context, access string) error {
	c.mu.Lock()
	now := time.Now()
	at := c.last[access].Add(c.pace)
	if at.Before(now) {
		at = now
	}
	if len(c.last) > 100 {
		clear(c.last)
	}
	c.last[access] = at
	c.mu.Unlock()
	t := time.NewTimer(at.Sub(now))
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func refusal(res *polite.Response) error {
	switch res.Status {
	case http.StatusUnauthorized:
		return ErrRevoked
	case http.StatusForbidden:
		return ErrKey
	case 420:
		return ErrFull
	case http.StatusLocked:
		return ErrLocked
	case http.StatusTooManyRequests:
		return SlowFor{polite.After(res.Header)}
	}
	return fmt.Errorf("%w: it answered %d", ErrAway, res.Status)
}

func read(res *polite.Response, out any) error {
	if err := json.Unmarshal(res.Body, out); err != nil {
		return fmt.Errorf("%w: an answer that can't be read", ErrAway)
	}
	return nil
}

// DeviceCode begins a sign-in.
func (c *Client) DeviceCode(ctx context.Context, a App) (Code, error) {
	res, err := c.send(ctx, a, "", http.MethodPost, c.auth+"/oauth/device/code", map[string]string{"client_id": a.ClientID})
	if err != nil {
		return Code{}, err
	}
	if res.Status != http.StatusOK {
		if res.Status == http.StatusBadRequest || res.Status == http.StatusUnauthorized || res.Status == http.StatusNotFound {
			return Code{}, ErrKey
		}
		return Code{}, refusal(res)
	}
	var got struct {
		Device   string `json:"device_code"`
		User     string `json:"user_code"`
		URL      string `json:"verification_url"`
		Expires  int    `json:"expires_in"`
		Interval int    `json:"interval"`
	}
	if err := read(res, &got); err != nil {
		return Code{}, err
	}
	// The address is shown to a person and put in a picture to scan: only Trakt's own.
	if got.Device == "" || got.User == "" || !trusted(got.URL) {
		return Code{}, fmt.Errorf("%w: an answer that can't be used", ErrAway)
	}
	return Code{Device: got.Device, User: got.User, URL: got.URL, Expires: time.Now().Add(time.Duration(min(got.Expires, 3600)) * time.Second),
		Interval: time.Duration(max(min(got.Interval, 60), 0)) * time.Second}, nil
}

// trusted goes by the host as a browser would read it: a "?", a "#" or a name in front of an "@" can put
// anything before an ending that looks right.
func trusted(address string) bool {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.User != nil {
		return false
	}
	host := u.Hostname()
	return host == "trakt.tv" || strings.HasSuffix(host, ".trakt.tv")
}

func tokens(res *polite.Response) (Tokens, error) {
	var got struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
		Expires int    `json:"expires_in"`
		Created int64  `json:"created_at"`
	}
	if err := read(res, &got); err != nil {
		return Tokens{}, err
	}
	if got.Access == "" || got.Refresh == "" {
		return Tokens{}, fmt.Errorf("%w: an answer without tokens", ErrAway)
	}
	from := time.Now()
	if got.Created > 0 {
		from = time.Unix(got.Created, 0)
	}
	if got.Expires <= 0 {
		got.Expires = 7 * 86400
	}
	return Tokens{Access: got.Access, Refresh: got.Refresh, Expires: from.Add(time.Duration(got.Expires) * time.Second)}, nil
}

// DeviceToken asks whether the person has typed the code.
func (c *Client) DeviceToken(ctx context.Context, a App, device string) (Tokens, error) {
	in := map[string]string{"code": device, "client_id": a.ClientID}
	if a.ClientSecret != "" {
		in["client_secret"] = a.ClientSecret
	}
	res, err := c.send(ctx, a, "", http.MethodPost, c.auth+"/oauth/device/token", in)
	if err != nil {
		return Tokens{}, err
	}
	switch res.Status {
	case http.StatusOK:
		return tokens(res)
	case http.StatusBadRequest:
		return Tokens{}, ErrPending
	case http.StatusNotFound, http.StatusConflict, http.StatusGone:
		return Tokens{}, ErrExpired
	case http.StatusTeapot:
		return Tokens{}, ErrDenied
	case http.StatusTooManyRequests:
		return Tokens{}, ErrHurry
	case http.StatusUnauthorized:
		return Tokens{}, ErrKey
	}
	return Tokens{}, refusal(res)
}

// Refresh trades a refresh token, which is good once, for new tokens.
func (c *Client) Refresh(ctx context.Context, a App, refresh string) (Tokens, error) {
	in := map[string]string{"refresh_token": refresh, "client_id": a.ClientID, "grant_type": "refresh_token", "redirect_uri": "urn:ietf:wg:oauth:2.0:oob"}
	if a.ClientSecret != "" {
		in["client_secret"] = a.ClientSecret
	}
	res, err := c.send(ctx, a, "", http.MethodPost, c.auth+"/oauth/token", in)
	if err != nil {
		return Tokens{}, err
	}
	switch res.Status {
	case http.StatusOK:
		return tokens(res)
	case http.StatusBadRequest, http.StatusUnauthorized:
		var why struct {
			Error string `json:"error"`
		}
		if read(res, &why) == nil && why.Error == "invalid_client" {
			return Tokens{}, ErrKey
		}
		return Tokens{}, ErrRevoked
	}
	return Tokens{}, refusal(res)
}

// Revoke ends a sign-in at Trakt.
func (c *Client) Revoke(ctx context.Context, a App, access string) error {
	in := map[string]string{"token": access, "client_id": a.ClientID}
	if a.ClientSecret != "" {
		in["client_secret"] = a.ClientSecret
	}
	res, err := c.send(ctx, a, "", http.MethodPost, c.auth+"/oauth/revoke", in)
	if err != nil {
		return err
	}
	if res.Status != http.StatusOK && res.Status != http.StatusNoContent && res.Status != http.StatusUnauthorized {
		return refusal(res)
	}
	return nil
}

func (c *Client) get(ctx context.Context, a App, access, path string, out any) (http.Header, error) {
	res, err := c.send(ctx, a, access, http.MethodGet, c.api+path, nil)
	if err != nil {
		return nil, err
	}
	if res.Status != http.StatusOK {
		return nil, refusal(res)
	}
	return res.Header, read(res, out)
}

const watchedShows = "/sync/watched/shows"

// pages reads a list to its end: page by page where the service says there are several.
func pages[T any](c *Client, ctx context.Context, a App, access, path string) ([]T, error) {
	query := "?limit=250&page="
	if path == watchedShows {
		// Trakt omits seasons by default and caps pages with episode progress at 100 shows.
		query = "?extended=progress&limit=100&page="
	}
	var all []T
	for page := 1; page <= 400; page++ {
		var some []T
		h, err := c.get(ctx, a, access, path+query+strconv.Itoa(page), &some)
		if err != nil {
			return nil, err
		}
		all = append(all, some...)
		count, err := strconv.Atoi(h.Get("X-Pagination-Page-Count"))
		if err != nil || page >= count || len(some) == 0 {
			return all, nil
		}
	}
	return all, nil
}

// Name is who the account belongs to, as Trakt calls them.
func (c *Client) Name(ctx context.Context, a App, access string) (string, error) {
	var got struct {
		User struct {
			Username string `json:"username"`
		} `json:"user"`
	}
	_, err := c.get(ctx, a, access, "/users/settings", &got)
	return got.User.Username, err
}

// Changes is when lists last changed there, as one word: the same word, nothing new.
func (c *Client) Changes(ctx context.Context, a App, access string) (string, error) {
	type when struct {
		Watched     string `json:"watched_at"`
		Watchlisted string `json:"watchlisted_at"`
	}
	var got struct {
		Movies   when `json:"movies"`
		Episodes when `json:"episodes"`
		Shows    when `json:"shows"`
	}
	_, err := c.get(ctx, a, access, "/sync/last_activities", &got)
	return strings.Join([]string{got.Movies.Watched, got.Episodes.Watched, got.Movies.Watchlisted, got.Shows.Watchlisted}, " "), err
}

type ids struct {
	TMDB int `json:"tmdb,omitempty"`
}

type titled struct {
	IDs ids `json:"ids"`
}

func moment(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

// WatchedMovies are the films they watched, with when last.
func (c *Client) WatchedMovies(ctx context.Context, a App, access string) ([]Play, error) {
	got, err := pages[struct {
		Last  string `json:"last_watched_at"`
		Movie titled `json:"movie"`
	}](c, ctx, a, access, "/sync/watched/movies")
	if err != nil {
		return nil, err
	}
	var out []Play
	for _, m := range got {
		if m.Movie.IDs.TMDB > 0 {
			out = append(out, Play{Item{TMDB: m.Movie.IDs.TMDB}, moment(m.Last)})
		}
	}
	return out, nil
}

// WatchedEpisodes are the episodes they watched, with when last.
func (c *Client) WatchedEpisodes(ctx context.Context, a App, access string) ([]Play, error) {
	got, err := pages[struct {
		Show    titled `json:"show"`
		Seasons []struct {
			Number   int `json:"number"`
			Episodes []struct {
				Number int    `json:"number"`
				Last   string `json:"last_watched_at"`
			} `json:"episodes"`
		} `json:"seasons"`
	}](c, ctx, a, access, watchedShows)
	if err != nil {
		return nil, err
	}
	var out []Play
	for _, s := range got {
		if s.Show.IDs.TMDB <= 0 {
			continue
		}
		for _, season := range s.Seasons {
			for _, e := range season.Episodes {
				out = append(out, Play{Item{Episode: true, TMDB: s.Show.IDs.TMDB, Season: season.Number, Number: e.Number}, moment(e.Last)})
			}
		}
	}
	return out, nil
}

// Watchlist are the numbers of the films, or the shows, they mean to watch.
func (c *Client) Watchlist(ctx context.Context, a App, access string, shows bool) ([]int, error) {
	kind := "movies"
	if shows {
		kind = "shows"
	}
	got, err := pages[struct {
		Movie titled `json:"movie"`
		Show  titled `json:"show"`
	}](c, ctx, a, access, "/sync/watchlist/"+kind+"/added/desc")
	if err != nil {
		return nil, err
	}
	var out []int
	for _, x := range got {
		n := x.Movie.IDs.TMDB
		if shows {
			n = x.Show.IDs.TMDB
		}
		if n > 0 {
			out = append(out, n)
		}
	}
	return out, nil
}

// history is the body of POST /sync/history.
type history struct {
	Movies []historyMovie `json:"movies,omitempty"`
	Shows  []*historyShow `json:"shows,omitempty"`
}

type historyMovie struct {
	IDs ids    `json:"ids"`
	At  string `json:"watched_at"`
}

type historyShow struct {
	IDs     ids              `json:"ids"`
	Seasons []*historySeason `json:"seasons"`
}

type historySeason struct {
	Number   int              `json:"number"`
	Episodes []historyEpisode `json:"episodes"`
}

type historyEpisode struct {
	Number int    `json:"number"`
	At     string `json:"watched_at"`
}

// missing is what a history names under not_found, in the shape it was sent in: a film, a whole show, or a
// show once more for each season or episode of it that is not there, holding only that one.
type missing struct {
	Movies   []titled      `json:"movies"`
	Shows    []historyShow `json:"shows"`
	Seasons  []historyShow `json:"seasons"`
	Episodes []historyShow `json:"episodes"`
}

// among are the sent plays that it names, found by their numbers. An entry that names none of them
// leaves open which one was not taken, so the whole answer is no good.
func (m missing) among(plays []Play) ([]Item, error) {
	out := map[Item]bool{}
	name := func(is func(Item) bool) error {
		found := false
		for _, p := range plays {
			if is(p.Item) {
				out[p.Item], found = true, true
			}
		}
		if !found {
			return fmt.Errorf("%w: an answer about something that was not sent", ErrAway)
		}
		return nil
	}
	for _, x := range m.Movies {
		if err := name(func(it Item) bool { return !it.Episode && it.TMDB == x.IDs.TMDB }); err != nil {
			return nil, err
		}
	}
	for _, s := range slices.Concat(m.Shows, m.Seasons, m.Episodes) {
		of := func(it Item) bool { return it.Episode && it.TMDB == s.IDs.TMDB }
		if len(s.Seasons) == 0 {
			if err := name(of); err != nil {
				return nil, err
			}
		}
		for _, season := range s.Seasons {
			in := func(it Item) bool { return of(it) && it.Season == season.Number }
			if len(season.Episodes) == 0 {
				if err := name(in); err != nil {
					return nil, err
				}
			}
			for _, e := range season.Episodes {
				if err := name(func(it Item) bool { return in(it) && it.Number == e.Number }); err != nil {
					return nil, err
				}
			}
		}
	}
	return slices.Collect(maps.Keys(out)), nil
}

// AddHistory tells Trakt what was watched. It does not check for doubles: the caller must. It returns
// what Trakt does not know and so has not taken; an answer that does not say is an error.
func (c *Client) AddHistory(ctx context.Context, a App, access string, plays []Play) ([]Item, error) {
	var body history
	shows := map[int]*historyShow{}
	for _, p := range plays {
		at := p.At.UTC().Format("2006-01-02T15:04:05.000Z")
		if !p.Episode {
			body.Movies = append(body.Movies, historyMovie{ids{p.TMDB}, at})
			continue
		}
		s := shows[p.TMDB]
		if s == nil {
			s = &historyShow{IDs: ids{p.TMDB}}
			shows[p.TMDB] = s
			body.Shows = append(body.Shows, s)
		}
		var season *historySeason
		for _, x := range s.Seasons {
			if x.Number == p.Season {
				season = x
			}
		}
		if season == nil {
			season = &historySeason{Number: p.Season}
			s.Seasons = append(s.Seasons, season)
		}
		season.Episodes = append(season.Episodes, historyEpisode{p.Number, at})
	}
	res, err := c.send(ctx, a, access, http.MethodPost, c.api+"/sync/history", body)
	if err != nil {
		return nil, err
	}
	if res.Status != http.StatusOK && res.Status != http.StatusCreated {
		return nil, refusal(res)
	}
	var got struct {
		NotFound *missing `json:"not_found"`
	}
	if err := read(res, &got); err != nil {
		return nil, err
	}
	if got.NotFound == nil {
		return nil, fmt.Errorf("%w: an answer that does not say what was taken", ErrAway)
	}
	return got.NotFound.among(plays)
}

// Scrobble says that something plays ("start") or has stopped where it is ("pause"), in percent. It is
// never "stop": past 80 percent that would add it to their history, which AddHistory does, once.
func (c *Client) Scrobble(ctx context.Context, a App, access string, it Item, action string, percent float64) error {
	body := map[string]any{"progress": percent}
	if it.Episode {
		body["show"] = titled{ids{it.TMDB}}
		body["episode"] = map[string]int{"season": it.Season, "number": it.Number}
	} else {
		body["movie"] = titled{ids{it.TMDB}}
	}
	res, err := c.send(ctx, a, access, http.MethodPost, c.api+"/scrobble/"+action, body)
	if err != nil {
		return err
	}
	switch res.Status {
	case http.StatusOK, http.StatusCreated, http.StatusConflict, http.StatusNotFound, http.StatusUnprocessableEntity:
		return nil // already known, unknown there, or too little to count
	}
	return refusal(res)
}
