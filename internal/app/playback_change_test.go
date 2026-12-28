package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/cmd/fakepanel/panel"
	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// One person goes from one thing to the next, in every way there is, while the engine takes
// its time to notice that the last stream is over. Each gets its picture; nobody is asked
// anything and nobody else is blamed.
func TestChangingOver(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	for _, c := range []struct {
		release time.Duration
		noTV    bool // our own login: the engine doesn't end our last stream for the next one
		noAdmin bool // and it can't be told either
	}{{600 * time.Millisecond, false, false}, {1600 * time.Millisecond, true, true}, {3 * time.Second, false, false}, {3 * time.Second, true, false}, {3 * time.Second, true, true}} {
		t.Run(fmt.Sprintf("%v, no TV login %v, no key %v", c.release, c.noTV, c.noAdmin), func(t *testing.T) {
			t.Parallel()
			h := newHouse(t, func(s *setting) {
				s.panel.Timing = panel.FastTiming()
				s.panel.Timing.Release, s.panel.Timing.MovieRate = c.release, 400_000 // so that no film is in before it is left
				s.noTV, s.noAdmin = c.noTV, c.noAdmin
			})
			sam := h.signIn("Desk", h.sam)
			sam.do(http.MethodPut, "/api/house", map[string]any{"fetchWhen": "hours", "fetchFrom": 0, "fetchTo": 0}, nil, http.StatusOK) // all day
			for _, w := range h.ways(sam) {
				first, then, asked := w.over(sam)
				t.Logf("%-28s asked after %.1f s, picture after %.1f s", w.name, asked.Seconds(), then.Seconds())
				// What is ours is to ask as soon as the engine has let go. The picture also waits for the
				// panel, which makes it at that moment: 20 s are a small and very busy machine.
				if limit := c.release + 4*time.Second; asked > limit {
					t.Errorf("%s: the engine was asked after %v\n%s", w.name, asked, h.story())
				}
				if limit := c.release + first + 20*time.Second; then > limit {
					t.Errorf("%s: the picture came after %v\n%s", w.name, then, h.story())
				}
				h.blamesNobody(sam)
			}
			h.noTwo()
		})
	}
}

// blamesNobody: neither the lamp nor a sheet speaks of somebody who isn't there.
func (h *house) blamesNobody(s *screen) {
	h.t.Helper()
	for _, l := range heard[api.Line](s, "line") {
		if strings.Contains(l.Say, "Another app") || slices.ContainsFunc(l.Viewers, func(v model.Viewer) bool { return v.External }) {
			h.t.Errorf("the lamp said %q (%s)", l.Say, l.State)
		}
	}
	for _, x := range heard[api.Stage](s, "stage") {
		if x.Trouble != nil {
			h.t.Errorf("a sheet: %q", x.Trouble.Title)
		}
	}
}

// way is one kind of going from one thing to the next.
type way struct {
	name string
	from func() pressed
	to   func(last pressed) pressed
}

// over does it, and says how long the first picture of each took from the press, and with
// the panel at hand how long it took until the provider was asked for the second.
func (w way) over(s *screen) (first, then, asked time.Duration) {
	s.h.t.Helper()
	p := w.from()
	if p.Session.ID != "" {
		first = s.toFirst(p)
		s.beat(p.Session.ID, api.Beat{Pos: p.Session.Start + 1, State: "playing", Played: 1})
	}
	time.Sleep(2500 * time.Millisecond)
	pressed := time.Now()
	q := w.to(p)
	then = s.toFirst(q)
	asked = -1
	for _, e := range s.h.opens(pressed) {
		asked = e
		break
	}
	s.beat(q.Session.ID, api.Beat{Pos: q.Session.Start + 1, State: "playing", Played: 1})
	time.Sleep(1500 * time.Millisecond)
	s.stop(q.Session.ID)
	return first, then, asked
}

// opens are the moments after since when the provider was asked for something new.
func (h *house) opens(since time.Time) []time.Duration {
	var out []time.Duration
	for _, e := range h.provider().Log {
		if (e.Event == "open" || e.Event == "handover") && e.At.After(since) {
			out = append(out, e.At.Sub(since))
		}
	}
	return out
}

// provider is what the panel says about itself, wherever it runs.
func (h *house) provider() panel.State {
	h.t.Helper()
	at := h.panelAt
	if at == "" {
		at = h.where
	}
	res, err := http.Get(at + "/_panel/state")
	if err != nil {
		h.t.Fatal(err)
	}
	defer res.Body.Close()
	var out panel.State
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		h.t.Fatal(err)
	}
	return out
}

// ways are all of them. Films and episodes are never played twice: what is in the house
// needs no line.
func (h *house) ways(s *screen) []way {
	t := h.t
	t.Helper()
	ch := h.cat.plain(t, 9, nil)
	films := h.cat.films(t, 7, "mkv")
	past := h.cat.plain(t, 1, func(c model.Channel) bool { return c.Catchup > 0 })[0]
	next := func(list []string) func() string {
		n := 0
		return func() string { n++; return list[n-1] }
	}
	var keys, channels []string
	for _, f := range films[:5] {
		keys = append(keys, f.Key)
	}
	for _, c := range ch {
		channels = append(channels, c.Key)
	}
	film, channel := next(keys), next(channels)
	play := func(key func() string) func() pressed { return func() pressed { return s.play(key()) } }
	then := func(key func() string) func(pressed) pressed { return func(pressed) pressed { return s.play(key()) } }

	show := h.cat.shows(t, 3)[1]
	eps, err := h.cat.c.Playable().Episodes(context.Background(), show.Key)
	if err != nil || len(eps) < 2 {
		t.Fatalf("no episodes: %v", err)
	}
	episode := next([]string{eps[0].Key, eps[1].Key})

	return []way{
		{"next episode", play(episode), then(episode)},
		{"movie to channel", play(film), then(channel)},
		{"channel to movie", play(channel), then(film)},
		{"channel to channel", play(channel), then(channel)},
		{"far ahead in a movie", play(film), func(last pressed) pressed {
			return s.play(last.Session.Key, at(last.Session.Duration*0.8))
		}},
		{"stop, then play", play(film), func(last pressed) pressed {
			s.stop(last.Session.ID)
			return s.play(last.Session.Key, at(last.Session.Duration*0.6))
		}},
		{"channel to catch-up", play(channel), func(pressed) pressed {
			return s.play(past.Key, from(time.Now().Add(-3*time.Hour).Unix()))
		}},
		{"catch-up to channel", func() pressed {
			return s.play(past.Key, from(time.Now().Add(-5*time.Hour).Unix()))
		}, then(channel)},
		{"a recording is stopped, movie", func() pressed {
			now := time.Now()
			key := channel()
			s.do(http.MethodPost, "/api/recordings", api.RecordRequest{Channel: key, Start: now.Unix(), Stop: now.Add(time.Hour).Unix(), Title: "The Lamp"}, nil, http.StatusOK)
			h.until(30*time.Second, "the recording", func() bool { return len(h.p.OnReel(key)) > 0 })
			return pressed{}
		}, func(pressed) pressed { return s.play(film(), choose("stop-recording")) }},
		{"a movie fetched for later, channel", func() pressed {
			x := films[6].Copies[0]
			s.do(http.MethodPost, "/api/titles/"+films[6].Key+"/fetch", struct{}{}, nil, http.StatusOK)
			h.until(90*time.Second, "the fetch", func() bool { return h.p.FilmStatus(x.Source).Have > 0 })
			return pressed{}
		}, func(pressed) pressed { return s.play(channel()) }},
	}
}

// TestChangingOverOnDispatcharr is the same with a real engine, and says how long each change
// took: until the provider was asked for the next thing, and until its first piece was here.
//
//	deploy/dispatcharr-lab/lab.py check --keep --slow
//	TALLYLAMP_LAB=$PWD/deploy/dispatcharr-lab/lab.json go test ./internal/app -run ChangingOverOnDispatcharr -v -timeout 30m
//
// TALLYLAMP_LAB_NO_TV=1 does it without the TV's login, TALLYLAMP_LAB_ONLY="next episode" only that.
// docs/DISPATCHARR.md has the numbers.
func TestChangingOverOnDispatcharr(t *testing.T) {
	lab := theLab(t)
	h := newHouse(t, func(s *setting) {
		s.source = store.Source{URL: lab.URL, Username: lab.Username, Password: lab.Password, AdminKey: lab.AdminKey, TVUsername: lab.TVUsername, TVPassword: lab.TVPassword}
		s.noTV = os.Getenv("TALLYLAMP_LAB_NO_TV") != ""
	})
	h.where, h.panelAt = lab.URL, lab.PanelURL
	sam := h.signIn("Desk", h.sam)
	sam.do(http.MethodPut, "/api/house", map[string]any{"fetchWhen": "hours", "fetchFrom": 0, "fetchTo": 0}, nil, http.StatusOK) // all day
	before := h.provider().Violations
	const times = 3
	ways := make([][]way, times)
	for i := range ways {
		ways[i] = h.ways(sam)
	}
	only := os.Getenv("TALLYLAMP_LAB_ONLY")
	for n := range ways[0] {
		if only != "" && only != ways[0][n].name {
			continue
		}
		var asked, then []time.Duration
		for i := range times {
			for _, x := range h.p.Films() {
				_ = h.p.film.Remove(x.Source) // from the time before; the one that is open stays
			}
			_, a, b := ways[i][n].over(sam)
			then, asked = append(then, a), append(asked, b)
			h.blamesNobody(sam)
			h.until(60*time.Second, "the provider to be let go", func() bool { return len(h.provider().Active) == 0 })
			time.Sleep(time.Second)
		}
		slices.Sort(then)
		slices.Sort(asked)
		t.Logf("%-36s the provider is asked after %4.1f s (worst %4.1f), first piece after %4.1f s (%4.1f)",
			ways[0][n].name, asked[times/2].Seconds(), asked[times-1].Seconds(), then[times/2].Seconds(), then[times-1].Seconds())
	}
	if only != "" {
		t.Log(h.log.String())
	}
	t.Logf("turned away by our own tail: %d times", strings.Count(h.log.String(), "waiting for our own last stream to end"))
	t.Logf("Dispatcharr overlapped its own streams at the provider %d times", h.provider().Violations-before)
}

// slowFilms is a house whose films take minutes to come in.
func slowFilms(s *setting) {
	s.panel.Timing = panel.FastTiming()
	s.panel.Timing.MovieRate = 60_000
}

// seen watches a film up to its 40th second, which makes it a place worth keeping.
func seen(s *screen, p pressed) {
	s.h.t.Helper()
	s.beat(p.Session.ID, api.Beat{Pos: 34, State: "playing", Played: 1})
	time.Sleep(1200 * time.Millisecond)
	s.beat(p.Session.ID, api.Beat{Pos: 40, State: "playing", Played: 6})
}

// What an adult stops stays stopped until somebody presses play: a film would be back within
// the second, because it asks for the line again whenever it needs more of itself.
func TestStoppedStaysStopped(t *testing.T) {
	t.Parallel()
	h := newHouse(t, slowFilms)
	sam := h.signIn("Desk", h.sam)
	films := h.cat.films(t, 2, "mkv")
	halt := func() {
		t.Helper()
		var line api.Line
		sam.do(http.MethodGet, "/api/line", nil, &line, http.StatusOK)
		sam.do(http.MethodPost, "/api/line/stop", api.LineStop{Holder: line.Holder}, nil, http.StatusNoContent)
		since := time.Now()
		h.until(10*time.Second, "the provider to be let go", func() bool { return len(h.panel.Active()) == 0 })
		time.Sleep(4 * time.Second)
		if again := h.opens(since); len(again) > 0 {
			t.Errorf("opened again by itself after %v", again[0])
		}
	}
	p := sam.play(films[0].Key)
	sam.toFirst(p)
	seen(sam, p)
	halt()
	// A screen that did not hear of it is told when it asks, and does not start over.
	if r := sam.beat(p.Session.ID, api.Beat{Pos: 44, State: "playing"}); r.OK || r.Stopped == nil || r.Stopped.Title != "Sam turned it off" || r.Stopped.Resume == nil {
		t.Errorf("a beat after that: %+v", r)
	}
	if got := heard[api.Stopped](sam, "stopped"); len(got) != 1 {
		t.Errorf("told %d times", len(got))
	}
	if again := sam.play(films[0].Key); again.Session.Start != 40 {
		t.Errorf("the place is %v", again.Session.Start)
	} else {
		sam.stop(again.Session.ID)
	}

	// What comes in for later is taken off the list.
	src := films[1].Copies[0].Source
	sam.do(http.MethodPost, "/api/titles/"+films[1].Key+"/fetch", struct{}{}, nil, http.StatusOK)
	h.until(30*time.Second, "the fetch", func() bool { return h.p.FilmStatus(src).Have > 0 })
	halt()
	if st := h.p.FilmStatus(src); st.Queued || st.Fetching || st.Have == 0 {
		t.Errorf("the film for later: %+v", st)
	}
	h.noTwo()
}

// A screen can go without a word: its battery, its network, its owner. The connections it
// had may stay open for a quarter of an hour, and what it watched must not stay for that.
func TestAScreenThatVanishes(t *testing.T) {
	for _, ext := range []string{"mp4", "mkv"} {
		t.Run(ext, func(t *testing.T) {
			t.Parallel()
			h := newHouse(t, slowFilms)
			sam := h.signIn("Desk", h.sam)
			film := h.cat.films(t, 1, ext)[0]
			p := sam.play(film.Key)
			sam.toFirst(p)
			path := p.Session.URL
			if p.Session.Mode == "hls" {
				v := sam.open(p)
				if err := v.reload(t.Context()); err != nil {
					t.Fatal(err)
				}
				path = v.base + v.names[len(v.names)-1]
			}
			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, h.web.URL+path, nil)
			if err != nil {
				t.Fatal(err)
			}
			go func() { // it asked for the rest, and nobody reads the answer
				if res, err := sam.client.Transport.RoundTrip(req); err == nil {
					<-t.Context().Done()
					res.Body.Close()
				}
			}()
			seen(sam, p)
			gone := time.Now()
			h.until(time.Minute, "the line to come free", func() bool { return len(h.panel.Active()) == 0 && h.p.line.Status().Grant == "" })
			t.Logf("let go after %v", time.Since(gone).Round(100*time.Millisecond))
			if d := time.Since(gone); d > 20*time.Second {
				t.Errorf("held for %v", d)
			}
			since := time.Now()
			time.Sleep(3 * time.Second)
			if again := h.opens(since); len(again) > 0 {
				t.Errorf("opened again after %v", again[0])
			}
			if p := sam.play(film.Key); p.Session.Start != 40 {
				t.Errorf("the place is %v", p.Session.Start)
			}
		})
	}
}

// Home automation asks who is on, with no screen open anywhere: nobody has looked for a
// while, and it is told how things are now.
func TestABareQuestionLooksAfresh(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	token, _, err := h.au.NewSession(t.Context(), "Home automation", "desktop", store.TrustPersonal, h.sam.ID)
	if err != nil {
		t.Fatal(err)
	}
	asks := &screen{h: h, name: "Home automation", client: &http.Client{Timeout: 10 * time.Second, Transport: cookied{token, http.DefaultTransport.(*http.Transport).Clone()}}}
	say := func() string {
		t.Helper()
		var line api.Line
		began := time.Now()
		asks.do(http.MethodGet, "/api/line", nil, &line, http.StatusOK)
		if d := time.Since(began); d > 2500*time.Millisecond {
			t.Errorf("it took %v", d)
		}
		return line.State
	}
	h.until(10*time.Second, "the first look", func() bool { return say() == "free" })
	id, err := h.panel.Hold(string(h.cat.plain(t, 1, nil)[0].Variants[0].Source), "Living room TV", false, 0)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(7 * time.Second)
	if s := say(); s != "busy" {
		t.Errorf("the TV is on, and it says %q", s)
	}
	h.panel.Release(id)
	time.Sleep(7 * time.Second)
	if s := say(); s != "free" {
		t.Errorf("the TV is off, and it says %q", s)
	}
}

// A recording that somebody stops from Activity leaves our stream held by nobody for a moment before it is let go. That
// is the end of the recording's entry and no stretch of its own.
func TestAStoppedRecordingIsOneEntryInTheLog(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	sam := h.signIn("Desk", h.sam)
	r := sam.record("Porch Hour", h.cat.plain(t, 1, nil)[0].Key, 0)
	h.until(20*time.Second, "something to be recorded", func() bool {
		one, err := h.p.keep.Recording(context.Background(), r.ID)
		return err == nil && one.Since != 0
	})
	time.Sleep(1100 * time.Millisecond) // long enough to be an entry with a length
	var line api.Line
	sam.do(http.MethodGet, "/api/line", nil, &line, http.StatusOK)
	if line.Stops != "Stops recording Porch Hour; what is recorded so far is kept" {
		t.Errorf("stopping it %q", line.Stops)
	}
	sam.do(http.MethodPost, "/api/line/stop", api.LineStop{Holder: line.Holder}, nil, http.StatusNoContent)
	var log api.LineLog
	h.until(20*time.Second, "the entry to be ended", func() bool {
		log = api.LineLog{}
		sam.do(http.MethodGet, "/api/line/log", nil, &log, http.StatusOK)
		return h.p.Calm() && len(log.Entries) > 0 && !slices.ContainsFunc(log.Entries, func(e api.LineEntry) bool { return e.Until == 0 })
	})
	if len(log.Entries) != 1 || log.Entries[0].Who != "Recording" || log.Entries[0].Why != "Sam turned it off" {
		t.Errorf("the log has %+v", log.Entries)
	}
}
