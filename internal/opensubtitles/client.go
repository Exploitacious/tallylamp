// Package opensubtitles talks to the REST API of opensubtitles.com (api.opensubtitles.com/api/v1), as
// its documentation had it in December 2026: a static key in Api-Key, a sign-in that gives a token for a
// day, searching without limit, and downloads counted against the account that signed in. The terms let
// a person's own server keep what they fetched beside their video, and nothing be fetched that nobody
// asked for.
package opensubtitles

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Exploitacious/tallylamp/internal/polite"
	"github.com/Exploitacious/tallylamp/internal/subs"
)

// API is where the service is.
const API = "https://api.opensubtitles.com/api/v1"

// appKey is this program's own key. The service wants one key for each application and none that each
// house makes for itself; until Tallylamp is registered there, the house enters a key of its own.
const appKey = ""

// Account is what the house entered: a key, and the sign-in whose daily number downloads count against.
// Without one, five a day are given to the house's address.
type Account struct {
	Key, Username, Password string
}

func (a Account) key() string {
	if a.Key != "" {
		return a.Key
	}
	return appKey
}

// Ready says whether there is a key to ask with.
func (a Account) Ready() bool { return a.key() != "" }

// Why a request came to nothing.
var (
	ErrKey   = errors.New("opensubtitles: the key is refused")
	ErrLogin = errors.New("opensubtitles: the user name or password is wrong")
	ErrQuota = errors.New("opensubtitles: today's downloads are used up")
	ErrSlow  = errors.New("opensubtitles: too many requests")
	ErrAway  = errors.New("opensubtitles: the service is away")
	ErrGone  = errors.New("opensubtitles: that file is not there any more")
)

// Quota is what is left of the day, as far as the service has said.
type Quota struct {
	Known   bool
	Left    int
	Allowed int // 0: not said
	Reset   time.Time
}

// Query is what subtitles are looked for. TMDB is the film's number, or for an episode the show's.
type Query struct {
	Episode   bool
	TMDB      int
	Season    int
	Number    int
	Text      string // the name, when there is no number
	Year      int
	Hash      string // of the file, where it is in the house
	Languages []string
}

// Result is one subtitle on offer.
type Result struct {
	File      int64
	Lang      string // as the service says it: "en", "pt-BR"
	Release   string
	Downloads int
	Hearing   bool // for people who don't hear it
	Machine   bool // translated by a machine
	AI        bool // translated by a model
	Foreign   bool // only what is said in another language
	HashMatch bool // made for this very file
	FPS       float64
}

// Client is one house's connection. Its methods are safe for concurrent use.
type Client struct {
	http *polite.Client
	base string
	real bool

	mu     sync.Mutex
	token  string
	host   string // where the sign-in said to go on
	signed time.Time
	of     Account // the token's
	wrong  Account // a sign-in the service refused: not tried again until it changes
	quota  Quota
	now    func() time.Time
}

// New makes a client. agent is "Tallylamp vX"; stand is the base address of a stand-in for the
// service, empty for the service itself.
func New(agent, stand string) (*Client, error) {
	h, err := polite.New(agent, stand)
	if err != nil {
		return nil, err
	}
	c := &Client{http: h, base: API, real: true, now: time.Now}
	if stand != "" {
		c.base, c.real = strings.TrimRight(stand, "/"), false
	}
	return c, nil
}

// Forget drops the sign-in and what is known of the day: the house changed its account.
func (c *Client) Forget() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.token, c.host, c.of, c.wrong, c.quota = "", "", Account{}, Account{}, Quota{}
}

// Quota is what is known of the day.
func (c *Client) Quota() Quota {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.quota.Known && !c.quota.Reset.IsZero() && !c.now().Before(c.quota.Reset) {
		c.quota = Quota{} // a new day, and nobody has said what it holds
	}
	return c.quota
}

// codes are our two letters as the service has them.
var codes = map[string][]string{"pt": {"pt-br", "pt-pt"}, "zh": {"zh-cn", "zh-tw"}, "nb": {"no"}, "nn": {"no"}}

func languages(list []string) string {
	var out []string
	for _, l := range list {
		l = strings.ToLower(l)
		if l == "" {
			continue
		}
		if m, ok := codes[l]; ok {
			out = append(out, m...)
		} else {
			out = append(out, l)
		}
	}
	slices.Sort(out)
	return strings.Join(slices.Compact(out), ",")
}

// params are the query as the service asks for it: lower case, sorted, nothing that is its default.
func (q Query) params() url.Values {
	v := url.Values{}
	set := func(k string, n int) {
		if n > 0 {
			v.Set(k, strconv.Itoa(n))
		}
	}
	if q.Episode {
		v.Set("type", "episode")
		set("parent_tmdb_id", q.TMDB)
		set("season_number", q.Season)
		set("episode_number", q.Number)
	} else {
		v.Set("type", "movie")
		set("tmdb_id", q.TMDB)
	}
	if q.TMDB == 0 {
		v.Set("query", strings.ToLower(q.Text))
		set("year", q.Year)
	}
	if q.Hash != "" {
		v.Set("moviehash", q.Hash)
	}
	if l := languages(q.Languages); l != "" {
		v.Set("languages", l)
	}
	v.Set("machine_translated", "include") // they are offered, and marked
	return v
}

// Search asks for subtitles. It costs nothing of the day.
func (c *Client) Search(ctx context.Context, a Account, q Query) ([]Result, error) {
	res, err := c.call(ctx, a, http.MethodGet, "/subtitles?"+q.params().Encode(), nil)
	if err != nil {
		return nil, err
	}
	if res.Status != http.StatusOK {
		return nil, refusal(res)
	}
	var body struct {
		Data []struct {
			Attributes struct {
				Language          string  `json:"language"`
				Downloads         int     `json:"download_count"`
				HearingImpaired   bool    `json:"hearing_impaired"`
				FPS               float64 `json:"fps"`
				Release           string  `json:"release"`
				MachineTranslated bool    `json:"machine_translated"`
				AITranslated      bool    `json:"ai_translated"`
				ForeignPartsOnly  bool    `json:"foreign_parts_only"`
				MoviehashMatch    bool    `json:"moviehash_match"`
				Parts             int     `json:"nb_cd"`
				Files             []struct {
					ID   int64  `json:"file_id"`
					Name string `json:"file_name"`
				} `json:"files"`
			} `json:"attributes"`
		} `json:"data"`
	}
	if err := json.Unmarshal(res.Body, &body); err != nil {
		return nil, fmt.Errorf("%w: an answer that can't be read", ErrAway)
	}
	var out []Result
	for _, d := range body.Data {
		x := d.Attributes
		// One that comes in two files is for a film on two discs.
		if len(x.Files) != 1 || x.Files[0].ID <= 0 || x.Parts > 1 || len(out) >= 100 {
			continue
		}
		release := x.Release
		if release == "" {
			release = x.Files[0].Name
		}
		out = append(out, Result{File: x.Files[0].ID, Lang: x.Language, Release: release, Downloads: x.Downloads, Hearing: x.HearingImpaired,
			Machine: x.MachineTranslated, AI: x.AITranslated, Foreign: x.ForeignPartsOnly, HashMatch: x.MoviehashMatch, FPS: x.FPS})
	}
	return out, nil
}

// Download fetches one file, as SubRip in UTF-8. It costs one of the day.
func (c *Client) Download(ctx context.Context, a Account, file int64) ([]byte, error) {
	if q := c.Quota(); q.Known && q.Left <= 0 {
		return nil, ErrQuota
	}
	if a.Username != "" {
		if err := c.signIn(ctx, a); err != nil {
			return nil, err
		}
	}
	body, err := json.Marshal(map[string]any{"file_id": file, "sub_format": "srt"})
	if err != nil {
		return nil, err
	}
	res, err := c.call(ctx, a, http.MethodPost, "/download", body)
	if err == nil && expired(res) && a.Username != "" {
		c.mu.Lock()
		c.token = ""
		c.mu.Unlock()
		if err = c.signIn(ctx, a); err != nil {
			return nil, err
		}
		res, err = c.call(ctx, a, http.MethodPost, "/download", body)
	}
	if err != nil {
		return nil, err
	}
	var got struct {
		Link      string `json:"link"`
		Remaining *int   `json:"remaining"`
		Requests  int    `json:"requests"`
		Reset     string `json:"reset_time_utc"`
	}
	if err := json.Unmarshal(res.Body, &got); err != nil && res.Status == http.StatusOK {
		return nil, fmt.Errorf("%w: an answer that can't be read", ErrAway)
	}
	if got.Remaining != nil {
		reset, err := time.Parse(time.RFC3339, got.Reset)
		if err != nil {
			reset = c.midnight()
		}
		c.mu.Lock()
		c.quota = Quota{Known: true, Left: max(*got.Remaining, 0), Allowed: c.quota.Allowed, Reset: reset}
		c.mu.Unlock()
		if res.Status == http.StatusNotAcceptable && *got.Remaining <= 0 {
			return nil, ErrQuota
		}
	}
	if res.Status != http.StatusOK {
		return nil, refusal(res)
	}
	u, err := url.Parse(got.Link)
	if err != nil || u.Host == "" || c.real && u.Scheme != "https" {
		return nil, fmt.Errorf("%w: it gave no usable link", ErrAway)
	}
	// The link is its own permission: it gets none of the house's keys.
	answer, err := c.http.Do(ctx, polite.Request{Method: http.MethodGet, URL: u.String(), Limit: subs.MaxFile})
	switch {
	case errors.Is(err, polite.ErrBig):
		return nil, subs.ErrBig
	case err != nil:
		return nil, fmt.Errorf("%w: %w", ErrAway, err)
	case answer.Status != http.StatusOK:
		return nil, fmt.Errorf("%w: the file came as %d", ErrAway, answer.Status)
	}
	return answer.Body, nil
}

// midnight is when the counters start again, UTC.
func (c *Client) midnight() time.Time {
	y, m, d := c.now().UTC().Date()
	return time.Date(y, m, d+1, 0, 0, 0, 0, time.UTC)
}

// Check signs in, when there is a sign-in, and asks what is left of the day.
func (c *Client) Check(ctx context.Context, a Account) (Quota, error) {
	if !a.Ready() {
		return Quota{}, ErrKey
	}
	if a.Username == "" {
		// Nothing to sign in with: a search tells whether the key is taken.
		_, err := c.Search(ctx, a, Query{Text: "test", Languages: []string{"en"}})
		return c.Quota(), err
	}
	if err := c.signIn(ctx, a); err != nil {
		return Quota{}, err
	}
	res, err := c.call(ctx, a, http.MethodGet, "/infos/user", nil)
	if err != nil {
		return Quota{}, err
	}
	if res.Status != http.StatusOK {
		return Quota{}, refusal(res)
	}
	var got struct {
		Data struct {
			Allowed   int  `json:"allowed_downloads"`
			Remaining *int `json:"remaining_downloads"`
		} `json:"data"`
	}
	if err := json.Unmarshal(res.Body, &got); err != nil {
		return Quota{}, fmt.Errorf("%w: an answer that can't be read", ErrAway)
	}
	if got.Data.Remaining != nil {
		c.mu.Lock()
		c.quota = Quota{Known: true, Left: max(*got.Data.Remaining, 0), Allowed: got.Data.Allowed, Reset: c.midnight()}
		c.mu.Unlock()
	}
	return c.Quota(), nil
}

// signIn gets a token when there is none that is good. The service limits sign-ins hard and asks that
// a refused one is not sent again.
func (c *Client) signIn(ctx context.Context, a Account) error {
	c.mu.Lock()
	fresh, refused := c.token != "" && c.of == a && c.now().Sub(c.signed) < 23*time.Hour, c.wrong == a
	c.mu.Unlock()
	switch {
	case refused:
		return ErrLogin
	case fresh:
		return nil
	}
	body, err := json.Marshal(map[string]string{"username": a.Username, "password": a.Password})
	if err != nil {
		return err
	}
	res, err := c.send(ctx, a, http.MethodPost, c.base+"/login", body, "")
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if res.Status == http.StatusUnauthorized || res.Status == http.StatusBadRequest {
		c.wrong = a
		return ErrLogin
	}
	if res.Status != http.StatusOK {
		return refusal(res)
	}
	var got struct {
		Token string `json:"token"`
		Host  string `json:"base_url"`
		User  struct {
			Allowed int `json:"allowed_downloads"`
		} `json:"user"`
	}
	if err := json.Unmarshal(res.Body, &got); err != nil || got.Token == "" {
		return fmt.Errorf("%w: a sign-in that can't be read", ErrAway)
	}
	c.token, c.of, c.signed, c.host = got.Token, a, c.now(), ""
	c.quota.Allowed = got.User.Allowed
	// The answer says where to go on. Only to the service's own two hosts: the token goes there.
	if c.real && got.Host == "vip-api.opensubtitles.com" {
		c.host = "https://vip-api.opensubtitles.com/api/v1"
	}
	return nil
}

func (c *Client) call(ctx context.Context, a Account, method, path string, body []byte) (*polite.Response, error) {
	c.mu.Lock()
	base, token := c.base, ""
	if c.token != "" && c.of == a && c.now().Sub(c.signed) < 23*time.Hour {
		token = c.token
		if c.host != "" {
			base = c.host
		}
	}
	c.mu.Unlock()
	return c.send(ctx, a, method, base+path, body, token)
}

func (c *Client) send(ctx context.Context, a Account, method, address string, body []byte, token string) (*polite.Response, error) {
	h := http.Header{"Api-Key": {a.key()}, "Accept": {"*/*"}}
	if body != nil {
		h.Set("Content-Type", "application/json")
	}
	if token != "" {
		h.Set("Authorization", "Bearer "+token)
	}
	res, err := c.http.Do(ctx, polite.Request{Method: method, URL: address, Header: h, Body: body})
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%w: %w", ErrAway, err)
	}
	return res, nil
}

// expired is a token that is not good any more, which the service says in three ways.
func expired(res *polite.Response) bool {
	return res.Status == http.StatusUnauthorized ||
		(res.Status == http.StatusNotAcceptable || res.Status == http.StatusInternalServerError) && strings.Contains(string(res.Body), "invalid token")
}

func refusal(res *polite.Response) error {
	switch {
	case res.Status == http.StatusForbidden:
		return ErrKey
	case res.Status == http.StatusUnauthorized:
		return ErrLogin
	case res.Status == http.StatusTooManyRequests:
		return ErrSlow
	case res.Status == http.StatusNotAcceptable || res.Status == http.StatusGone || res.Status == http.StatusNotFound:
		return ErrGone
	}
	return fmt.Errorf("%w: it answered %d", ErrAway, res.Status)
}
