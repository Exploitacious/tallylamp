package panel

import (
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/cmd/fakepanel/catalog"
)

// Fault makes one source misbehave.
type Fault struct {
	Mode  string        `json:"mode"` // see faultModes
	After time.Duration `json:"after,omitempty"`
	Bytes int64         `json:"bytes,omitempty"`
	Rate  int64         `json:"rate,omitempty"`
	Times int           `json:"times,omitempty"` // requests left; 0 = until cleared
}

// The last three are no faults of a line but of what comes over it: the picture stops (after=) while the sound goes on, there is
// sound only, and there are two pictures.
var faultModes = []string{"refuse", "stall", "drop", "slow", "404", "denied", "error", "freeze", "radio", "twin"}

func (f *Fault) mode() string {
	if f == nil {
		return ""
	}
	return f.Mode
}

func (f *Fault) after(def time.Duration) time.Duration {
	if f == nil || f.After <= 0 {
		return def
	}
	return f.After
}

func (f *Fault) bytes(def int64) int64 {
	if f == nil || f.Bytes <= 0 {
		return def
	}
	return f.Bytes
}

func (f *Fault) rate(def int64) int64 {
	if f == nil || f.Rate <= 0 {
		return def
	}
	return f.Rate
}

// SetFault makes a source misbehave. source is "live:<id>", "movie:<id>",
// "episode:<id>", "api" for the lists and guide, "guide" for the second one (/another/guide.xml), or "*" for all media. An
// empty mode clears it.
func (p *Panel) SetFault(source string, f Fault) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if f.Mode == "" || f.Mode == "off" {
		if source == "" {
			clear(p.faults)
			return nil
		}
		delete(p.faults, source)
		return nil
	}
	if source == "" {
		return errors.New("a fault needs a source")
	}
	if !slices.Contains(faultModes, f.Mode) {
		return fmt.Errorf("unknown fault mode %q", f.Mode)
	}
	p.faults[source] = &f
	return nil
}

// fault returns the fault that applies to a request and uses up one of its
// times.
func (p *Panel) fault(source string) *Fault {
	p.mu.Lock()
	defer p.mu.Unlock()
	key := source
	f := p.faults[key]
	if f == nil && source != "api" && source != "guide" {
		key = "*"
		f = p.faults[key]
	}
	if f == nil {
		return nil
	}
	cp := *f
	if f.Times > 0 {
		if f.Times--; f.Times == 0 {
			delete(p.faults, key)
		}
	}
	return &cp
}

// Hold gives an outside app the line. With queue, a busy line makes it the next
// holder.
func (p *Panel) Hold(source, client string, queue bool, lasts time.Duration) (string, error) {
	return p.HoldAs(source, client, Held{Queue: queue, Lasts: lasts})
}

// Held is how an outside app has the line.
type Held struct {
	Queue bool          // when it is busy, be the next
	Lasts time.Duration // 0: until it is released
	Still time.Duration // it was sent all it wanted this long ago, and has only kept the connection since
	Over  bool          // it has let go; the engine's stats go on listing it
}

// HoldAs is Hold with everything an app can do with it.
func (p *Panel) HoldAs(source, client string, h Held) (string, error) {
	kind, _, _ := strings.Cut(source, ":")
	switch kind {
	case "episode":
		kind = KindSeries
	case KindLive, KindMovie:
	default:
		return "", fmt.Errorf("unreadable source %q", source)
	}
	if client == "" {
		client = "Living room TV"
	}
	c := &Conn{ID: p.nextID("hold"), Kind: kind, Source: source, Account: p.cfg.OutsideUser, Client: client, Addr: "192.0.2.20",
		Moved: time.Now().Add(-h.Still), Over: h.Over}
	if err := p.line.hold(c, p.cfg.ShareLive, h.Queue); err != nil {
		return "", err
	}
	if h.Lasts > 0 {
		time.AfterFunc(h.Lasts, func() { p.Release(c.ID) })
	}
	return c.ID, nil
}

// Release ends an outside app's hold, or with id any one connection. An empty
// id ends every outside hold.
func (p *Panel) Release(id string) int {
	return p.line.cut(func(c *Conn) bool { return (id == "" && c.External) || c.ID == id }, errCut)
}

// Rename rewrites a channel's row name. An empty name gives an event slot a
// new game starting now; reset restores the catalog's name.
func (p *Panel) Rename(channelID int, name string, reset bool) (string, error) {
	ch := p.cat.Channel(channelID)
	if ch == nil {
		return "", fmt.Errorf("no channel %d", channelID)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if reset {
		delete(p.renames, ch.ID)
		return ch.Name, nil
	}
	if name == "" {
		p.renamed++
		name = p.cat.NextEvent(ch, time.Now(), p.renamed)
		if name == "" {
			return "", errors.New("not an event slot: give a name")
		}
	}
	p.renames[ch.ID] = name
	return name, nil
}

func lostKey(show string, season, number int) string {
	return fmt.Sprintf("%s/%d/%d", show, season, number)
}

// Lose takes an episode of a show out of every copy of it, as a provider that never
// got it. Season and number 0 bring all of them back.
func (p *Panel) Lose(seriesID, season, number int) error {
	s := p.cat.SeriesRow(seriesID)
	if s == nil {
		return fmt.Errorf("no series %d", seriesID)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if season == 0 && number == 0 {
		clear(p.lost)
		return nil
	}
	p.lost[lostKey(s.Show.Art, season, number)] = true
	return nil
}

func (p *Panel) isLost(show string, season, number int) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.lost[lostKey(show, season, number)]
}

// Program changes the guide: this is on then, on every row of the channel.
func (p *Panel) Program(channelID int, e catalog.Programme) error {
	ch := p.cat.Channel(channelID)
	if ch == nil {
		return fmt.Errorf("no channel %d", channelID)
	}
	if e.Title == "" || !e.Start.Before(e.Stop) {
		return errors.New("a program has a title, a start and an end after it")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.changes[ch.Brand] = append(p.changes[ch.Brand], e)
	return nil
}

// Reset clears counters, the log, holds, faults, renames and lost episodes.
func (p *Panel) Reset() {
	p.line.reset()
	p.mu.Lock()
	defer p.mu.Unlock()
	clear(p.faults)
	clear(p.renames)
	clear(p.changes)
	clear(p.lost)
	p.timing = p.cfg.Timing
}

// State is GET /_panel/state.
type State struct {
	Scale          string            `json:"scale"`
	Seed           uint64            `json:"seed"`
	MaxConnections int               `json:"maxConnections"`
	Active         []Conn            `json:"active"`
	Log            []Event           `json:"log"`
	Faults         map[string]*Fault `json:"faults"`
	Renames        map[int]string    `json:"renames"`
	Timing         map[string]int64  `json:"timing"`
	Counters
}

// State is what the panel is doing.
func (p *Panel) State() State {
	active, count, log := p.line.snapshot()
	p.mu.Lock()
	defer p.mu.Unlock()
	s := State{
		Scale: string(p.cat.Scale), Seed: p.cat.Seed, MaxConnections: p.line.max,
		Active: active, Log: log, Counters: count, Faults: map[string]*Fault{}, Renames: map[int]string{},
		Timing: map[string]int64{
			"firstByteMs": p.timing.FirstByte.Milliseconds(), "movieFirstByteMs": p.timing.MovieFirstByte.Milliseconds(),
			"burstMs": p.timing.Burst.Milliseconds(), "trickleMs": p.timing.Trickle.Milliseconds(), "movieRate": p.timing.MovieRate, "cap": p.timing.Cap,
			"busyWaitMs": p.timing.BusyWait.Milliseconds(), "graceMs": p.timing.Grace.Milliseconds(),
			"releaseMs": p.timing.Release.Milliseconds(),
		},
	}
	for k, f := range p.faults {
		cp := *f
		s.Faults[k] = &cp
	}
	for k, v := range p.renames {
		s.Renames[k] = v
	}
	return s
}

// configure changes timing from query parameters.
func (p *Panel) configure(q map[string][]string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	t := p.timing
	for key, values := range q {
		n, err := strconv.ParseInt(values[0], 10, 64)
		if err != nil || n < 0 {
			return fmt.Errorf("%s must be a number of milliseconds or bytes per second", key)
		}
		ms := time.Duration(n) * time.Millisecond
		switch key {
		case "firstByteMs":
			t.FirstByte = ms
		case "movieFirstByteMs":
			t.MovieFirstByte = ms
		case "burstMs":
			t.Burst = ms
		case "trickleMs":
			t.Trickle = ms
		case "movieRate":
			t.MovieRate = n
		case "cap":
			t.Cap = n
		case "busyWaitMs":
			t.BusyWait = ms
		case "graceMs":
			t.Grace = ms
		case "releaseMs":
			t.Release = ms
		default:
			return fmt.Errorf("unknown setting %q", key)
		}
	}
	p.timing = t
	return nil
}

func (p *Panel) controlRoutes(mux *http.ServeMux) {
	fail := func(w http.ResponseWriter, status int, err error) {
		writeJSON(w, status, obj{"error": err.Error()})
	}
	mux.HandleFunc("GET /_panel/state", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, p.State())
	})
	mux.HandleFunc("POST /_panel/reset", func(w http.ResponseWriter, r *http.Request) {
		p.Reset()
		writeJSON(w, http.StatusOK, obj{"ok": true})
	})
	mux.HandleFunc("POST /_panel/fail", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		f := Fault{Mode: q.Get("mode")}
		for key, into := range map[string]*int64{"bytes": &f.Bytes, "rate": &f.Rate} {
			if v := q.Get(key); v != "" {
				n, err := strconv.ParseInt(v, 10, 64)
				if err != nil {
					fail(w, http.StatusBadRequest, fmt.Errorf("%s: %w", key, err))
					return
				}
				*into = n
			}
		}
		if v := q.Get("after"); v != "" {
			d, err := time.ParseDuration(v)
			if err != nil {
				fail(w, http.StatusBadRequest, fmt.Errorf("after: %w", err))
				return
			}
			f.After = d
		}
		if v := q.Get("times"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil {
				fail(w, http.StatusBadRequest, fmt.Errorf("times: %w", err))
				return
			}
			f.Times = n
		}
		if err := p.SetFault(q.Get("source"), f); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, obj{"ok": true})
	})
	mux.HandleFunc("POST /_panel/hold", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		source := q.Get("source")
		if source == "" {
			source = fmt.Sprintf("live:%d", p.defaultChannel())
		}
		h := Held{Queue: q.Get("queue") == "1", Over: q.Get("over") == "1"}
		for key, into := range map[string]*time.Duration{"seconds": &h.Lasts, "still": &h.Still} {
			if v := q.Get(key); v != "" {
				n, err := strconv.Atoi(v)
				if err != nil {
					fail(w, http.StatusBadRequest, fmt.Errorf("%s: %w", key, err))
					return
				}
				*into = time.Duration(n) * time.Second
			}
		}
		id, err := p.HoldAs(source, q.Get("name"), h)
		switch {
		case errors.Is(err, errBusy):
			fail(w, http.StatusConflict, err)
		case err != nil:
			fail(w, http.StatusBadRequest, err)
		default:
			writeJSON(w, http.StatusOK, obj{"id": id, "source": source})
		}
	})
	mux.HandleFunc("POST /_panel/release", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		n := 0
		if r.URL.Query().Get("all") == "1" {
			n = p.line.cut(func(*Conn) bool { return true }, errCut)
		} else {
			n = p.Release(id)
		}
		writeJSON(w, http.StatusOK, obj{"released": n})
	})
	mux.HandleFunc("POST /_panel/rename", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		_, raw, _ := strings.Cut(q.Get("source"), "live:")
		id, err := strconv.Atoi(raw)
		if err != nil {
			fail(w, http.StatusBadRequest, errors.New("source must be live:<id>"))
			return
		}
		name, err := p.Rename(id, q.Get("name"), q.Get("reset") == "1")
		if err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, obj{"name": name})
	})
	mux.HandleFunc("POST /_panel/lose", func(w http.ResponseWriter, r *http.Request) {
		var n [3]int
		for i, key := range []string{"series", "season", "episode"} {
			v, err := strconv.Atoi(r.URL.Query().Get(key))
			if err != nil {
				fail(w, http.StatusBadRequest, fmt.Errorf("%s: %w", key, err))
				return
			}
			n[i] = v
		}
		if err := p.Lose(n[0], n[1], n[2]); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, obj{"ok": true})
	})
	mux.HandleFunc("POST /_panel/renumber", func(w http.ResponseWriter, r *http.Request) {
		kind, raw, _ := strings.Cut(r.URL.Query().Get("source"), ":")
		id, err := strconv.Atoi(raw)
		if err == nil {
			err = p.Renumber(kind, id)
		}
		if err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, obj{"ok": true})
	})
	mux.HandleFunc("POST /_panel/program", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		_, raw, _ := strings.Cut(q.Get("source"), "live:")
		id, err := strconv.Atoi(raw)
		start, serr := strconv.ParseInt(q.Get("start"), 10, 64)
		stop, eerr := strconv.ParseInt(q.Get("stop"), 10, 64)
		if err = errors.Join(err, serr, eerr); err == nil {
			err = p.Program(id, catalog.Programme{Title: q.Get("title"), Start: time.Unix(start, 0), Stop: time.Unix(stop, 0), Sub: q.Get("sub"), Desc: q.Get("desc"),
				Host: q.Get("host"), Episode: q.Get("episode"), Aired: q.Get("aired"), New: q.Get("new") == "1", Repeat: q.Get("repeat") == "1"})
		}
		if err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, obj{"ok": true})
	})
	mux.HandleFunc("POST /_panel/config", func(w http.ResponseWriter, r *http.Request) {
		if err := p.configure(r.URL.Query()); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, p.State().Timing)
	})
	mux.HandleFunc("GET /_panel/{$}", func(w http.ResponseWriter, r *http.Request) {
		p.page(w, dashboard, p.State())
	})
	// A bare player on the panel's own origin, so a test or a person can watch a
	// film file and read its pixels without the app.
	mux.HandleFunc("GET /_panel/play", func(w http.ResponseWriter, r *http.Request) {
		src := r.URL.Query().Get("src")
		if !strings.HasPrefix(src, "/movie/") && !strings.HasPrefix(src, "/series/") {
			http.Error(w, "src must be a /movie/ or /series/ path", http.StatusBadRequest)
			return
		}
		p.page(w, player, src)
	})
}

// defaultChannel is the first ordinary row, where an outside app is by default.
func (p *Panel) defaultChannel() int {
	for _, ch := range p.cat.Channels {
		if !strings.HasPrefix(ch.Name, "#") {
			return ch.ID
		}
	}
	return p.cat.Channels[0].ID
}

func (p *Panel) page(w http.ResponseWriter, t *template.Template, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := t.Execute(w, data); err != nil {
		p.log.Warn("render page", "err", err)
	}
}

var dashboard = template.Must(template.New("state").Parse(`<!doctype html>
<meta charset="utf-8"><meta http-equiv="refresh" content="2"><title>fakepanel</title>
<style>body{font:14px/1.4 system-ui,sans-serif;margin:24px;background:#1b2224;color:#e8eeee}td,th{padding:2px 14px 2px 0;text-align:left}</style>
<h1>fakepanel</h1>
<p>{{.Scale}} catalog, {{.MaxConnections}} connection. Opens {{.Opens}}, overlaps {{.Overlaps}}, violations {{.Violations}}, refusals {{.Refusals}}.</p>
<h2>On the line</h2>
<table><tr><th>source<th>kind<th>account<th>client<th>since<th>bytes</tr>
{{range .Active}}<tr><td>{{.Source}}<td>{{.Kind}}<td>{{.Account}}<td>{{.Client}}<td>{{.Since.Format "15:04:05"}}<td>{{.Bytes}}</tr>{{else}}<tr><td>free</tr>{{end}}
</table>
<h2>Log</h2>
<table>{{range .Log}}<tr><td>{{.At.Format "15:04:05.000"}}<td>{{.Event}}<td>{{.Source}}<td>{{.Account}}<td>{{.Client}}</tr>{{end}}</table>
`))

var player = template.Must(template.New("play").Parse(`<!doctype html>
<meta charset="utf-8"><title>fakepanel player</title>
<style>body{margin:0;background:#000}video{width:100vw;height:100vh}</style>
<video src="{{.}}" autoplay muted controls playsinline></video>
`))
