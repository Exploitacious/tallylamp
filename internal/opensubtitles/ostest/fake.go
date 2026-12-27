// Package ostest is a stand-in for the OpenSubtitles API, for tests and for cmd/fakepanel. It keeps
// the service's manners: a key and a named program on every call, a sign-in before the account's
// downloads count, a daily number, and links that need no key. Everything in it is invented.
package ostest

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

// The account the stand-in knows.
const (
	Key      = "stand-in-key"
	Username = "stand-in-user"
	Password = "stand-in-password"
)

// Subtitle is one it offers for any title.
type Subtitle struct {
	ID      int64
	Lang    string
	Release string
	Hearing bool
	Machine bool
	FPS     float64
	Text    string // the SubRip that is downloaded
}

// Offers is what it has unless a test says otherwise.
func Offers() []Subtitle {
	srt := func(a, b string) string {
		return fmt.Sprintf("1\n00:00:00,500 --> 00:00:20,000\n%s\n\n2\n00:00:20,500 --> 00:10:00,000\n%s\n", a, b)
	}
	return []Subtitle{
		{ID: 101, Lang: "en", Release: "Stand.In.1080p.WEB", FPS: 23.976, Text: srt("A line from the stand-in.", "And the rest of it.")},
		{ID: 102, Lang: "en", Release: "Stand.In.720p.HDTV", Hearing: true, FPS: 25, Text: srt("[door creaks]", "[rain]")},
		{ID: 103, Lang: "de", Release: "Stand.In.German", Text: srt("Eine Zeile.", "Und der Rest.")},
		{ID: 104, Lang: "fr", Release: "Stand.In.French", Machine: true, Text: srt("Une ligne.", "Et le reste.")},
		{ID: 105, Lang: "es", Release: "Stand.In.Spanish", Text: srt("Una línea.", "Y lo demás.")},
	}
}

// Fake is the stand-in. Its methods are safe for concurrent use.
type Fake struct {
	mu        sync.Mutex
	Subtitles []Subtitle
	Allowed   int // downloads a day for the account
	used      int
	asked     []string // every call: "GET /subtitles?..."
	busy      int      // answers to turn away with 429
	away      bool
	agents    []string
	tokens    map[string]bool
}

// New is a fresh one.
func New() *Fake { return &Fake{Subtitles: Offers(), Allowed: 20, tokens: map[string]bool{}} }

// Asked are the calls so far.
func (f *Fake) Asked() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.asked)
}

// Agents are the User-Agent of every call.
func (f *Fake) Agents() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.agents)
}

// Count is how many calls began with prefix.
func (f *Fake) Count(prefix string) int {
	n := 0
	for _, a := range f.Asked() {
		if strings.HasPrefix(a, prefix) {
			n++
		}
	}
	return n
}

// Use sets how many of today's downloads are gone.
func (f *Fake) Use(n int) { f.set(func() { f.used = n }) }

// Busy turns the next n calls away with "too many requests".
func (f *Fake) Busy(n int) { f.set(func() { f.busy = n }) }

// Away makes every call fail.
func (f *Fake) Away(on bool) { f.set(func() { f.away = on }) }

// Forget ends every token, as after a day.
func (f *Fake) Forget() { f.set(func() { clear(f.tokens) }) }

func (f *Fake) set(fn func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn()
}

func say(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v) // the reader hung up: nothing to do
}

func refuse(w http.ResponseWriter, status int, message string) {
	say(w, status, map[string]any{"message": message, "status": status})
}

// ServeHTTP answers below wherever it is mounted: the last parts of the path say what is asked.
func (f *Fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	if i := strings.Index(path, "/api/v1"); i >= 0 {
		path = path[i+len("/api/v1"):]
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, r.Method+" "+path+"?"+r.URL.RawQuery)
	f.agents = append(f.agents, r.Header.Get("User-Agent"))
	switch {
	case f.away:
		refuse(w, http.StatusServiceUnavailable, "down for maintenance")
		return
	case f.busy > 0:
		f.busy--
		w.Header().Set("Retry-After", "0")
		refuse(w, http.StatusTooManyRequests, "Throttle limit reached. Retry later.")
		return
	}
	if id, ok := strings.CutPrefix(path, "/files/"); ok {
		for _, s := range f.Subtitles {
			if strconv.FormatInt(s.ID, 10) == id {
				if r.Header.Get("Api-Key") != "" || r.Header.Get("Authorization") != "" {
					refuse(w, http.StatusBadRequest, "a download link takes no keys")
					return
				}
				w.Header().Set("Content-Type", "application/x-subrip")
				_, _ = w.Write([]byte(s.Text))
				return
			}
		}
		refuse(w, http.StatusGone, "Invalid or expired link")
		return
	}
	if !strings.HasPrefix(r.Header.Get("User-Agent"), "Tallylamp v") {
		refuse(w, http.StatusForbidden, "User-Agent header is wrong")
		return
	}
	if r.Header.Get("Api-Key") != Key {
		refuse(w, http.StatusForbidden, "You cannot consume this service")
		return
	}
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	switch {
	case r.Method == http.MethodPost && path == "/login":
		var in struct{ Username, Password string }
		if json.NewDecoder(r.Body).Decode(&in) != nil || in.Username != Username || in.Password != Password {
			refuse(w, http.StatusUnauthorized, "Error, invalid username/password")
			return
		}
		token = "token-" + strconv.Itoa(len(f.asked))
		f.tokens[token] = true
		say(w, http.StatusOK, map[string]any{"token": token, "base_url": "api.opensubtitles.com", "status": 200,
			"user": map[string]any{"allowed_downloads": f.Allowed}})
	case r.Method == http.MethodGet && path == "/infos/user":
		if !f.tokens[token] {
			refuse(w, http.StatusUnauthorized, "invalid token")
			return
		}
		say(w, http.StatusOK, map[string]any{"data": map[string]any{"allowed_downloads": f.Allowed, "remaining_downloads": max(f.Allowed-f.used, 0)}})
	case r.Method == http.MethodGet && path == "/subtitles":
		f.search(w, r)
	case r.Method == http.MethodPost && path == "/download":
		var in struct {
			File int64 `json:"file_id"`
		}
		if json.NewDecoder(r.Body).Decode(&in) != nil {
			refuse(w, http.StatusBadRequest, "no body")
			return
		}
		allowed := 5 // for an address that has not signed in
		if token != "" {
			if !f.tokens[token] {
				refuse(w, http.StatusNotAcceptable, "invalid token")
				return
			}
			allowed = f.Allowed
		}
		if !slices.ContainsFunc(f.Subtitles, func(s Subtitle) bool { return s.ID == in.File }) {
			refuse(w, http.StatusNotAcceptable, "Invalid file_id")
			return
		}
		reset := time.Now().UTC().Truncate(24 * time.Hour).Add(24 * time.Hour).Format(time.RFC3339)
		if f.used >= allowed {
			say(w, http.StatusNotAcceptable, map[string]any{"requests": f.used + 1, "remaining": -1,
				"message": "You have downloaded your allowed subtitles for 24h.", "reset_time_utc": reset})
			return
		}
		f.used++
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		base := r.URL.Path[:strings.LastIndex(r.URL.Path, "/download")]
		say(w, http.StatusOK, map[string]any{"link": fmt.Sprintf("%s://%s%s/files/%d", scheme, r.Host, base, in.File), "file_name": "stand-in.srt",
			"requests": f.used, "remaining": allowed - f.used, "reset_time_utc": reset})
	default:
		refuse(w, http.StatusNotFound, "no such method")
	}
}

// search offers what it has in the languages asked, for whatever title.
func (f *Fake) search(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var want []string
	if l := q.Get("languages"); l != "" {
		want = strings.Split(l, ",")
	}
	data := []any{}
	for _, s := range f.Subtitles {
		if want != nil && !slices.Contains(want, s.Lang) {
			continue
		}
		data = append(data, map[string]any{"id": strconv.FormatInt(s.ID, 10), "type": "subtitle", "attributes": map[string]any{
			"language": s.Lang, "download_count": 1000 - int(s.ID), "hearing_impaired": s.Hearing, "machine_translated": s.Machine,
			"ai_translated": false, "fps": s.FPS, "release": s.Release, "nb_cd": 1, "moviehash_match": s.ID == 101 && q.Get("moviehash") != "",
			"files": []any{map[string]any{"file_id": s.ID, "file_name": s.Release + ".srt"}},
		}})
	}
	say(w, http.StatusOK, map[string]any{"total_pages": 1, "total_count": len(data), "page": 1, "data": data})
}
