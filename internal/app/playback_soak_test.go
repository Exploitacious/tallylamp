package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"maps"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/cmd/fakepanel/panel"
	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/auth"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
)

var (
	soakFor  = flag.Duration("soak", 15*time.Second, "how long TestSoak runs")
	soakSeed = flag.Uint64("soak-seed", uint64(time.Now().UnixNano()), "what everybody in TestSoak does")
	timings  = flag.Bool("timings", false, "measure the time from a press to the first piece with a real provider's delays")
)

// tallies counts what happened, by name.
type tallies struct {
	mu sync.Mutex
	n  map[string]int
}

func (c *tallies) add(what string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.n[what]++
}

// TestSoak is a busy house: people on several screens who play, zap, join, seek,
// pause, take the line from each other and walk away without a word, a TV app that comes and
// goes, recordings, and a provider with moods. Whatever they do, there is never a second
// connection, nobody gets stuck, and nothing is left over.
//
//	go test ./internal/app -run Soak -soak 10m -timeout 20m
func TestSoak(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	t.Logf("seed %d", *soakSeed)
	h := newHouse(t)
	ch := h.cat.plain(t, 12, nil)
	films := slices.Concat(h.cat.films(t, 6, "mkv"), h.cat.films(t, 3, "mp4"))
	shows := h.cat.shows(t, 3)
	past := h.cat.plain(t, 2, func(c model.Channel) bool { return c.Catchup > 0 })
	count := &tallies{n: map[string]int{}}
	// A kid who may watch what the family does, so that both kinds of people want the same things.
	if _, err := h.au.SaveProfile(t.Context(), h.mila.ID, auth.ProfileEdit{Name: h.mila.Name, Kind: h.mila.Kind, Color: h.mila.Color, Sees: store.SeesFamily}); err != nil {
		t.Fatal(err)
	}
	people := []*screen{h.signIn("Desk", h.sam), h.signIn("Sofa", h.sam), h.signIn("Phone", h.sam), h.signIn("Kitchen iPad", h.mila), h.signIn("Bedroom", h.mila)}
	exact(people[0])
	runtime.GC()
	goroutines, files := ours(), len(openFiles(t))

	ctx, cancel := context.WithTimeout(context.Background(), *soakFor)
	defer cancel()
	var wg sync.WaitGroup
	for i, s := range people {
		r := rand.New(rand.NewPCG(*soakSeed, uint64(i)))
		wg.Go(func() { person(ctx, h, s, r, count, ch, films, shows, past) })
	}
	wg.Go(func() { // the living room
		r := rand.New(rand.NewPCG(*soakSeed, 100))
		for ctx.Err() == nil {
			nap(ctx, r, 25*time.Second)
			if ctx.Err() != nil {
				return
			}
			began := time.Now()
			tv := h.tv(h.address(ch[r.IntN(len(ch))].Variants[0].Source, "ts"))
			for first := time.Duration(0); first == 0 && ctx.Err() == nil; time.Sleep(50 * time.Millisecond) {
				if first, _, _, _ = tv.state(); first == 0 && time.Since(began) > 12*time.Second {
					// Only a stream somebody took from it may do this to it.
					count.add("the TV waited for what an adult took")
					break
				}
			}
			count.add("the TV came on")
			nap(ctx, r, 15*time.Second)
			tv.off()
		}
	})
	wg.Go(func() { // the provider
		r := rand.New(rand.NewPCG(*soakSeed, 200))
		for ctx.Err() == nil {
			nap(ctx, r, 12*time.Second)
			src := string(ch[r.IntN(len(ch))].Variants[0].Source)
			if r.IntN(3) == 0 {
				src = string(films[r.IntN(len(films))].Copies[0].Source)
			}
			mode := []string{"stall", "drop", "refuse", "404", "error", "slow"}[r.IntN(6)]
			if err := h.panel.SetFault(src, panel.Fault{Mode: mode, Times: 1 + r.IntN(2), After: 2 * time.Second}); err != nil {
				t.Error(err)
			}
		}
	})
	wg.Go(func() { // the recorder
		r := rand.New(rand.NewPCG(*soakSeed, 300))
		for ctx.Err() == nil {
			nap(ctx, r, time.Minute)
			now := time.Now()
			code, body, err := people[0].call(http.MethodPost, "/api/recordings", api.RecordRequest{
				Channel: ch[r.IntN(len(ch))].Key, Start: now.Unix(), Stop: now.Add(20 * time.Second).Unix(), Title: "Soak", Must: r.IntN(2) == 0}, nil)
			if err != nil || code != http.StatusOK {
				t.Errorf("recording: %d %s, %v", code, body, err)
			}
			count.add("recordings")
		}
	})
	wg.Wait()

	// Everybody has gone, most of them without a word.
	h.until(50*time.Second, "every session to end", func() bool {
		return !slices.ContainsFunc(people, func(s *screen) bool {
			d, err := h.st.Devices(context.Background())
			return err != nil || slices.ContainsFunc(d, func(x store.Device) bool { return h.p.play.Playing(x.ID) != nil })
		})
	})
	h.until(60*time.Second, "the provider to be let go", func() bool {
		return !slices.ContainsFunc(h.panel.Active(), func(c panel.Conn) bool { return strings.HasPrefix(c.Client, "Tallylamp") }) && h.p.line.Status().Grant == ""
	})
	h.noTwo()
	if n := children(t); len(n) != 0 {
		h.until(10*time.Second, "ffmpeg to end", func() bool {
			return !slices.ContainsFunc(children(t), func(c string) bool { return strings.Contains(c, "pipe:0") })
		})
	}
	for _, s := range people {
		s.client.CloseIdleConnections()
	}
	for end := time.Now().Add(20 * time.Second); ours() > goroutines+5; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			var who strings.Builder
			_ = pprof.Lookup("goroutine").WriteTo(&who, 1) // into memory
			t.Fatalf("%d goroutines are left of %d:\n%s", ours(), goroutines, who.String())
		}
	}
	h.until(20*time.Second, fmt.Sprintf("open files to go back to %d", files), func() bool { return len(openFiles(t)) <= files+3 })
	var parts []string
	err := filepath.WalkDir(filepath.Join(h.dir, "media"), func(path string, d os.DirEntry, err error) error {
		if err == nil && (strings.HasSuffix(path, ".part") || strings.HasSuffix(path, ".new") || strings.HasSuffix(path, ".tmp")) {
			parts = append(parts, path)
		}
		return err
	})
	if err != nil || len(parts) != 0 {
		t.Errorf("left on the disk: %v, %v", parts, err)
	}
	h.noSecrets("the log", []byte(h.log.String()))
	if log := h.log.String(); strings.Contains(log, "level=ERROR") {
		for line := range strings.Lines(log) {
			if strings.Contains(line, "level=ERROR") {
				t.Errorf("the log has %s", line)
			}
		}
	}
	c := h.panel.Counters()
	t.Logf("%v: %d openings at the provider, %d refused, %d violations; goroutines %d to %d, open files %d to %d",
		*soakFor, c.Opens, c.Refusals, c.Violations, goroutines, ours(), files, len(openFiles(t)))
	for _, k := range slices.Sorted(maps.Keys(count.n)) {
		t.Logf("%6d %s", count.n[k], k)
	}
}

// person is one person with a screen.
func person(ctx context.Context, h *house, s *screen, r *rand.Rand, count *tallies, ch []model.Channel, films, shows []model.Title, past []model.Channel) {
	for ctx.Err() == nil {
		nap(ctx, r, 5*time.Second)
		req := api.PlayRequest{}
		switch n := r.IntN(20); {
		case n < 10:
			req.Target.Key = ch[r.IntN(len(ch))].Key
		case n < 14:
			req.Target.Key = films[r.IntN(len(films))].Key
		case n < 16:
			req.Target.Key = shows[r.IntN(len(shows))].Key
		case n < 18:
			req.Target.Key, req.Target.Start = past[r.IntN(len(past))].Key, time.Now().Add(-time.Duration(40+r.IntN(300))*time.Minute).Unix()
		default: // whatever is on
			var l api.Line
			if code, _, err := s.call(http.MethodGet, "/api/line", nil, &l); err != nil || code != http.StatusOK || l.Join == nil {
				continue
			}
			req.Target = *l.Join
		}
		switch r.IntN(12) {
		case 0:
			req.Quality = "480"
		case 1:
			req.Safe = true
		}
		p, err := s.press(req)
		if ctx.Err() != nil {
			return
		}
		for tries := 0; err == nil && p.Conflict != nil && tries < 2 && len(p.Conflict.Options) > 0; tries++ {
			count.add("sheets: " + sentence(p.Conflict.Title))
			o := p.Conflict.Options[r.IntN(len(p.Conflict.Options))]
			next := req
			next.Choice = o.ID
			if o.Target != nil {
				next.Target = *o.Target
			}
			p, err = s.press(next)
		}
		switch {
		case err != nil && ctx.Err() == nil:
			h.t.Errorf("%s: %v", s.name, err)
			continue
		case p.code >= 500 && p.code != http.StatusServiceUnavailable:
			h.t.Errorf("%s: %d %s", s.name, p.code, p.body)
			continue
		case p.Session.ID == "":
			count.add(fmt.Sprintf("no session: %d", p.code))
			continue
		}
		count.add("sessions: " + p.Session.Kind)
		watch(ctx, h, s, r, p, count)
	}
}

// sentence takes the names out of a title so that the same sheets count together.
func sentence(title string) string {
	for _, w := range []string{" is watching ", " still saving", "Recording ", "is temporarily unavailable", "Can't reach the provider", "can't identify", "needs ", "You're watching", "are watching", "is still watching", "We'll notify you", "will start when", "will save to the server"} {
		if strings.Contains(title, w) {
			return strings.TrimSpace(w)
		}
	}
	return title
}

// watch plays for a while like a player does, and leaves politely, with a last beat, or
// not at all.
func watch(ctx context.Context, h *house, s *screen, r *rand.Rand, p pressed, count *tallies) {
	sess := p.Session
	v := s.open(p)
	b, err := v.first(ctx)
	if err != nil || len(b) == 0 {
		if ctx.Err() == nil && !errors.Is(err, errGone) {
			count.add("no picture: " + sess.Kind)
		}
		_, _, _ = s.call(http.MethodDelete, "/api/play/"+sess.ID, struct{}{}, nil)
		return
	}
	count.add("pictures")
	pos := sess.Start
	if sess.Live != nil {
		pos = float64(sess.Live.Edge) - sess.Start
	}
	state, seq := "playing", 0
	end := time.Now().Add(time.Duration(2+r.IntN(25)) * time.Second)
	for time.Now().Before(end) && ctx.Err() == nil {
		select {
		case <-time.After(time.Second):
		case <-ctx.Done():
			return
		}
		seq++
		b := api.Beat{Seq: seq, Pos: pos, State: state}
		if state == "playing" {
			pos, b.Played = pos+1, 1
		}
		var reply api.BeatReply
		if code, body, err := s.call(http.MethodPost, "/api/play/"+sess.ID+"/beat", b, &reply); err != nil || code != http.StatusOK {
			if ctx.Err() == nil {
				h.t.Errorf("%s: beat %d %s, %v", s.name, code, body, err)
			}
			return
		}
		if !reply.OK {
			count.add("sessions ended for somebody else")
			return
		}
		if sess.Mode == "hls" {
			if err := v.reload(ctx); err == nil && len(v.names) > 0 {
				_, _, _ = s.get(ctx, v.base+v.names[r.IntN(len(v.names))], "") // a piece can be gone by the time it is asked for
			}
		} else {
			_, _, _ = s.get(ctx, sess.URL, fmt.Sprintf("bytes=%d-%d", r.IntN(1<<20), 1<<20+r.IntN(1<<20)))
		}
		for _, q := range heard[api.Prompt](s, "prompt") {
			if q.Deadline > time.Now().Unix() && r.IntN(3) == 0 {
				_, _, _ = s.call(http.MethodPost, "/api/prompts/"+q.ID, api.PromptAnswer{Option: q.Options[r.IntN(len(q.Options))].ID}, nil)
			}
		}
		switch r.IntN(25) {
		case 0:
			state = "paused"
		case 1:
			state = "playing"
		case 2:
			if sess.Kind == "catchup" {
				var next api.Session
				if code, _, err := s.call(http.MethodPost, "/api/play/"+sess.ID+"/seek", api.SeekRequest{Start: int64(pos) + int64(r.IntN(1200))}, &next); err == nil && code == http.StatusOK {
					count.add("seeks in the archive")
					sess, v, seq = next, s.open(pressed{Session: next}), 0
				}
			}
		}
	}
	switch r.IntN(3) {
	case 0:
		_, _, _ = s.call(http.MethodDelete, "/api/play/"+sess.ID, struct{}{}, nil)
	case 1:
		_, _, _ = s.call(http.MethodPost, "/api/play/"+sess.ID+"?end=1", api.Beat{Seq: seq + 1, Pos: pos, State: state}, nil)
	} // or the tab just closes
}

func nap(ctx context.Context, r *rand.Rand, d time.Duration) {
	select {
	case <-time.After(time.Duration(r.Int64N(int64(d)))):
	case <-ctx.Done():
	}
}

// ours counts the goroutines that run our code. Idle connections have some too, and
// go after a while by themselves.
func ours() int {
	b := make([]byte, 4<<20)
	b = b[:runtime.Stack(b, true)]
	n := 0
	for g := range strings.SplitSeq(string(b), "\n\n") {
		if strings.Contains(g, "tallylamp/internal/") {
			n++
		}
	}
	return n
}

// openFiles lists the files this process has open. Sockets are not among them: idle
// connections go by themselves. Nor is the database, whose readers stay.
func openFiles(t testing.TB) []string {
	list, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Skip("no /proc here")
	}
	var out []string
	for _, e := range list {
		to, err := os.Readlink("/proc/self/fd/" + e.Name())
		if err == nil && !strings.HasPrefix(to, "socket:") && !strings.Contains(to, "tallylamp.db") {
			out = append(out, to)
		}
	}
	return out
}

// children are the command lines of this process's own children.
func children(t testing.TB) []string {
	var out []string
	tasks, err := filepath.Glob("/proc/self/task/*/children")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range tasks {
		b, err := os.ReadFile(f)
		if err != nil {
			continue // the thread is gone
		}
		for _, pid := range strings.Fields(string(b)) {
			if c, err := os.ReadFile("/proc/" + pid + "/cmdline"); err == nil {
				out = append(out, strings.ReplaceAll(string(c), "\x00", " "))
			}
		}
	}
	return out
}

// TestTimings prints how long it takes from the press to the first piece a player can
// show, with the delays of a real provider.
//
//	go test ./internal/app -run Timings -timings -v
func TestTimings(t *testing.T) {
	if !*timings {
		t.Skip("measures; run it with -timings")
	}
	h := newHouse(t, func(s *setting) { s.panel.Fast = false })
	sam, sofa := h.signIn("Desk", h.sam), h.signIn("Sofa", h.sam)
	ch := h.cat.plain(t, 12, nil)
	mkv, mp4 := h.cat.films(t, 10, "mkv"), h.cat.films(t, 10, "mp4")
	free := func() {
		h.until(15*time.Second, "the line to come free", func() bool { return len(h.panel.Active()) == 0 && h.p.line.Status().Grant == "" })
	}
	measure := func(name string, n int, one func(i int) time.Duration) {
		var all []time.Duration
		for i := range n {
			all = append(all, one(i))
		}
		slices.Sort(all)
		t.Logf("%-38s median %5d ms, fastest %5d, slowest %5d", name, all[n/2].Milliseconds(), all[0].Milliseconds(), all[n-1].Milliseconds())
	}
	d := panel.Defaults()
	t.Logf("the provider: %v to the first byte of a channel, %v of a film, %d MB/s", d.FirstByte, d.MovieFirstByte, d.MovieRate/1_000_000)
	measure("live, line free", 7, func(i int) time.Duration {
		p := sam.play(ch[i].Key)
		took := sam.toFirst(p)
		sam.stop(p.Session.ID)
		free()
		return took
	})
	p := sam.play(ch[0].Key)
	sam.toFirst(p)
	measure("live, from one channel to the next", 7, func(i int) time.Duration { return sam.toFirst(sam.play(ch[i+1].Key)) })
	measure("live, joining what is on", 7, func(int) time.Duration {
		j := sofa.play(ch[7].Key)
		took := sofa.toFirst(j)
		sofa.stop(j.Session.ID)
		return took
	})
	for name, films := range map[string][]model.Title{"MKV": mkv, "MP4": mp4} {
		measure(name+" film from the start", 5, func(i int) time.Duration {
			p := sam.play(films[i].Key)
			took := sam.toFirst(p)
			sam.stop(p.Session.ID)
			free()
			return took
		})
		measure(name+" film, taken up in the middle", 5, func(i int) time.Duration {
			p := sam.play(films[5+i].Key, at(100))
			took := sam.toFirst(p)
			sam.stop(p.Session.ID)
			free()
			return took
		})
		measure(name+" film that is in the house", 5, func(i int) time.Duration {
			p := sam.play(films[i].Key, at(5))
			took := sam.toFirst(p)
			sam.stop(p.Session.ID)
			return took
		})
	}
	past := h.cat.plain(t, 1, func(c model.Channel) bool { return c.Catchup > 0 })[0]
	measure("catch-up", 5, func(i int) time.Duration {
		p := sam.play(past.Key, from(time.Now().Add(-time.Duration(2+i)*time.Hour).Unix()))
		took := sam.toFirst(p)
		sam.stop(p.Session.ID)
		free()
		return took
	})
	h.noTwo()
}
