package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
)

type labAt struct{ URL, Username, Password, TVUsername, TVPassword, AdminKey, PanelURL string }

// theLab is where deploy/dispatcharr-lab/lab.py left its Dispatcharr running.
func theLab(t *testing.T) labAt {
	t.Helper()
	path := os.Getenv("TALLYLAMP_LAB")
	if path == "" {
		t.Skip("needs a lab: see the comment")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var lab labAt
	if err := json.Unmarshal(b, &lab); err != nil {
		t.Fatal(err)
	}
	return lab
}

// TestOnDispatcharr is docs/LINE.md rule 5 with this server, a real Dispatcharr and a TV
// app that never gives up:
//
//	deploy/dispatcharr-lab/lab.py check --keep --slow
//	TALLYLAMP_LAB=$PWD/deploy/dispatcharr-lab/lab.json go test ./internal/app -run Dispatcharr -v -timeout 30m
//
// It prints how long the TV waited in each case. docs/DISPATCHARR.md has the numbers.
func TestOnDispatcharr(t *testing.T) {
	h, lab := inLab(t)
	sam := h.signIn("Desk", h.sam)
	var state struct {
		Active     []struct{ Source, Client string }
		Violations int
	}
	panel := func() {
		t.Helper()
		res, err := http.Get(lab.PanelURL + "/_panel/state")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if err := json.NewDecoder(res.Body).Decode(&state); err != nil {
			t.Fatal(err)
		}
	}
	quiet := func() {
		t.Helper()
		h.until(90*time.Second, "the provider to be let go", func() bool { panel(); return len(state.Active) == 0 })
		time.Sleep(1500 * time.Millisecond) // Dispatcharr turns away whoever comes back to a channel it is still stopping
	}
	ch := h.cat.plain(t, 4, func(c model.Channel) bool { return strings.HasPrefix(c.Variants[0].RawName, "US - ") })
	past := h.cat.plain(t, 1, func(c model.Channel) bool { return c.Catchup > 0 })[0]
	films := h.cat.films(t, 3, "mkv")
	// The panel makes a film file when it is first asked for.
	for _, f := range films[:2] {
		p, err := sam.press(api.PlayRequest{Target: api.Target{Key: f.Key}})
		if err == nil && p.code == http.StatusOK {
			sam.stop(p.Session.ID)
		}
		quiet()
	}
	live := func(c model.Channel) string { return h.address(c.Variants[0].Source, "ts") }
	film := h.address(films[1].Copies[0].Source, films[1].Copies[0].Ext)
	told := func() *api.Stopped {
		if s := heard[api.Stopped](sam, "stopped"); len(s) > 0 {
			return &s[len(s)-1]
		}
		return nil
	}

	// A picture on our screen is what this test is about as much as one on the TV, however
	// slow the machine it runs on.
	var ours []time.Duration
	picture := func(p pressed) {
		t.Helper()
		ours = append(ours, sam.toFirst(p))
	}
	// on waits for the TV to have a picture. Dispatcharr has deadlines of its own, and on a
	// machine that is too busy it misses them and starts over: that is the lab, not us, so the
	// TV alone is the measure for the TV with us.
	on := func(what string, app *tvApp) time.Duration {
		t.Helper()
		for end := time.Now().Add(2 * time.Minute); ; time.Sleep(50 * time.Millisecond) {
			if first, _, _, _ := app.state(); first > 0 {
				return first
			}
			if time.Now().After(end) {
				_, tries, cuts, _ := app.state()
				t.Fatalf("%s: the TV has no picture after %d requests, cut %d times\n%s", what, tries, cuts, h.tail())
			}
		}
	}
	var alone time.Duration
	for range 3 {
		quiet()
		app := h.tv(live(ch[1]))
		alone = max(alone, on("nobody else is on", app))
		app.off()
	}
	bearable := max(10*time.Second, 2*alone+4*time.Second)
	t.Logf("the TV alone waits up to %.1f s, so with us %.1f s is bearable", alone.Seconds(), bearable.Seconds())

	type result struct {
		name   string
		waits  []time.Duration
		tries  int
		lost   int // how often the TV lost its picture again
		screen string
	}
	var table []*result
	run := func(name string, mine func() pressed, tv string, screen func(p pressed) string) {
		r := &result{name: name}
		table = append(table, r)
		for range 3 {
			quiet()
			p := mine()
			time.Sleep(4 * time.Second)
			app := h.tv(tv)
			on(name, app)
			time.Sleep(10 * time.Second)
			first, tries, cuts, _ := app.state()
			if app.still() > max(3*time.Second, alone) { // a busy machine sends in gusts
				cuts++
			}
			r.waits, r.tries, r.lost = append(r.waits, first), max(r.tries, tries), r.lost+cuts
			r.screen = screen(p)
			app.off()
			if p.Session.ID != "" {
				sam.stop(p.Session.ID)
			}
		}
	}
	stopped := func(pressed) string {
		if s := told(); s != nil {
			return fmt.Sprintf("told %q, %d ways on", s.Title, len(s.Options))
		}
		return "not told"
	}
	still := func(p pressed) string {
		if sam.beat(p.Session.ID, api.Beat{Pos: float64(time.Now().Unix()), State: "playing", Played: 1}).OK {
			return "plays on"
		}
		return "ended"
	}
	press := func(key string, opt ...func(*api.PlayRequest)) func() pressed {
		return func() pressed {
			p := sam.play(key, opt...)
			picture(p)
			return p
		}
	}
	run("we watch live, the TV wants another channel", press(ch[0].Key), live(ch[1]), stopped)
	run("we watch live, the TV wants the same channel", press(ch[0].Key), live(ch[0]), still)
	run("our film comes in, the TV wants a channel", press(films[0].Key), live(ch[1]), still)
	run("we watch live, the TV wants a film", press(ch[0].Key), film, stopped)
	run("we watch catch-up, the TV wants a channel", press(past.Key, from(time.Now().Add(-3*time.Hour).Unix())), live(ch[1]), stopped)
	next := 2
	run("a film is fetched for later, the TV wants a channel", func() pressed {
		x := films[next].Copies[0]
		_ = h.p.film.Remove(x.Source) // from the time before
		var st model.FilmStatus
		sam.do(http.MethodPost, "/api/titles/"+films[next].Key+"/fetch", struct{}{}, &st, http.StatusOK)
		h.until(90*time.Second, "the fetch", func() bool { return h.p.FilmStatus(x.Source).Have > 1<<20 })
		return pressed{}
	}, live(ch[1]), func(pressed) string { return "waits its turn" })

	// The TV is on; we join it, and then it moves on.
	r := &result{name: "we joined the TV, it moves on"}
	table = append(table, r)
	for range 3 {
		quiet()
		app := h.tv(live(ch[0]))
		on("the TV comes on first", app)
		time.Sleep(6 * time.Second)
		p := sam.play(ch[0].Key)
		picture(p)
		time.Sleep(5 * time.Second)
		// On a busy machine it gets its bytes in gusts; that is not losing the picture.
		if _, _, cuts, _ := app.state(); cuts > 0 || app.still() > max(3*time.Second, alone) {
			t.Logf("when we joined, the TV was cut %d times and has had nothing for %v", cuts, app.still().Round(100*time.Millisecond))
			r.lost++
		}
		app.off()
		app = h.tv(live(ch[1]))
		on(r.name, app)
		time.Sleep(8 * time.Second)
		first, tries, cuts, _ := app.state()
		r.waits, r.tries, r.lost, r.screen = append(r.waits, first), max(r.tries, tries), r.lost+cuts, stopped(p)
		app.off()
		sam.stop(p.Session.ID)
	}

	// An adult takes the line, and the TV's app keeps trying to come back.
	quiet()
	app := h.tv(live(ch[0]))
	on("before we take it", app)
	time.Sleep(6 * time.Second)
	if c := sam.sheet(ch[1].Key); !slices.ContainsFunc(c.Options, func(o api.ConflictOption) bool { return o.ID == "switch" }) {
		t.Errorf("sheet %+v", c)
	}
	p := sam.play(ch[1].Key, choose("switch"))
	took := sam.toFirst(p)
	for range 60 {
		time.Sleep(time.Second)
		if still(p) != "plays on" {
			t.Fatalf("the TV's app took it back: %+v", told())
		}
	}
	_, tries, _, back := app.state()
	t.Logf("taken from the TV: our picture after %v, and it stayed for a minute while the TV's app tried %d times (on: %v)", took.Round(10*time.Millisecond), tries, back)
	if back {
		t.Error("the TV is on as well")
	}
	sam.stop(p.Session.ID)
	since := time.Now()
	h.until(90*time.Second, "the TV to come back", func() bool { _, _, _, on := app.state(); return on })
	t.Logf("and when we stopped, the TV had its channel back after %v", time.Since(since).Round(100*time.Millisecond))
	app.off()

	for _, r := range table {
		slices.Sort(r.waits)
		t.Logf("%-52s waits %4.1f s (worst %4.1f), %d requests, lost again %d; our screen %s",
			r.name, r.waits[1].Seconds(), r.waits[2].Seconds(), r.tries, r.lost, r.screen)
		if r.waits[2] > bearable || r.lost > 0 {
			t.Errorf("%s: that is not good enough", r.name)
		}
	}
	slices.Sort(ours)
	t.Logf("our own picture came every time: %d times, median %.1f s, worst %.1f s; sources given up on: %d",
		len(ours), ours[len(ours)/2].Seconds(), ours[len(ours)-1].Seconds(), strings.Count(h.log.String(), "a source gave no picture"))
	panel()
	t.Logf("Dispatcharr overlapped its own streams at the provider %d times", state.Violations)
	h.noSecrets("the log", []byte(strings.ReplaceAll(h.log.String(), "127.0.0.1", "")))
}

func inLab(t *testing.T) (*house, labAt) {
	t.Helper()
	lab := theLab(t)
	h := newHouse(t, func(s *setting) {
		s.source = store.Source{URL: lab.URL, Username: lab.Username, Password: lab.Password, AdminKey: lab.AdminKey, TVUsername: lab.TVUsername, TVPassword: lab.TVPassword}
	})
	h.where = lab.URL
	return h, lab
}

// What a real Dispatcharr lets us know of a TV app it turns away, and how the line gets back
// to it: by a press, and by letting it in when the program is over.
func TestTheTVWaitsOnDispatcharr(t *testing.T) {
	h, _ := inLab(t)
	sam := h.signIn("Desk", h.sam)
	ch := h.cat.plain(t, 2, func(c model.Channel) bool { return strings.HasPrefix(c.Variants[0].RawName, "US - ") })
	app := h.tv(h.address(ch[0].Variants[0].Source, "ts"))
	defer app.off()
	on := func() bool { _, _, _, on := app.state(); return on }
	line := func() (l api.Line) { sam.do(http.MethodGet, "/api/line", nil, &l, http.StatusOK); return l }
	for _, way := range []string{"given back", "let in"} {
		h.until(2*time.Minute, "the TV to have its channel", on)
		time.Sleep(6 * time.Second)
		sam.sheet(ch[1].Key)
		p := sam.play(ch[1].Key, choose("switch"))
		sam.toFirst(p)
		since := time.Now()
		h.until(time.Minute, "the TV to be seen waiting", func() bool { l := line(); return l.Taken != nil && l.Taken.Waiting })
		l := line()
		t.Logf("seen after %v: %q, %q", time.Since(since).Round(100*time.Millisecond), l.Taken.Say, l.Taken.Note)
		if !strings.Contains(l.Taken.Note, ch[0].Name) || !l.Taken.Back {
			t.Errorf("taken = %+v", l.Taken)
		}
		since = time.Now()
		if way == "let in" {
			h.p.line.LetIn(ch[1].Variants[0].Source)
		} else {
			sam.do(http.MethodPost, "/api/line/back", api.LineStop{Holder: l.Holder}, nil, http.StatusOK)
		}
		h.until(time.Minute, "the TV to have its channel", on)
		t.Logf("%s: the TV had its picture after %v", way, time.Since(since).Round(100*time.Millisecond))
	}
}
