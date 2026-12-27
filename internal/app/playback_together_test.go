package app

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/cmd/fakepanel/catalog"
	"github.com/Exploitacious/tallylamp/cmd/fakepanel/panel"
	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/media/ts/tstest"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// These are the places where the parts of the TV app's server meet: a screen that always comes first, its last
// channel and settings, channels as they come, and films as their files.

// tvWords is all that a TV with a player of its own can say in an address, and saysAll the same in a request.
const tvWords = "hevc.hevc10.ac3.eac3.hdr.mkv.ts.dts.truehd.mp2.pictures.interlaced.avc10.mpeg2.vc1.vp9.mpeg4.ch8.h2160.t2160"

func saysAll(r *api.PlayRequest) { r.Caps = api.ReadCaps(tvWords) }

func plays(played float64) api.Beat {
	return api.Beat{Pos: float64(time.Now().Unix()), State: "playing", Played: played}
}

func (s *screen) find(name string) string {
	s.h.t.Helper()
	var found struct{ Top *api.Card }
	s.do(http.MethodGet, "/api/search?q="+url.QueryEscape(name), nil, &found, http.StatusOK)
	if found.Top == nil {
		s.h.t.Fatalf("%s is not there", name)
	}
	return found.Top.Key
}

// boot is what an app reads as it starts. A grown-up's has a link to the engine in it, a child's nothing about it.
func (s *screen) boot() (b api.Boot) {
	s.h.t.Helper()
	raw, _, err := s.get(context.Background(), "/api/boot", "")
	if err == nil {
		err = json.Unmarshal(raw, &b)
	}
	if err != nil {
		s.h.t.Fatal(err)
	}
	if b.Profile != nil && b.Profile.Kind == "kid" {
		s.h.noSecrets("GET /api/boot as a child", raw)
	}
	return b
}

// The TV of the living room always comes first and opens on its last channel. Turned on while a phone has the line it
// takes nothing: it shows who is on, and keeps its last channel. A press gets it the line. On a child's profile the
// same TV names no channel that is not for them, and opens none.
func TestAFirstTVOpensOnItsLastChannel(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	tv, phone := h.signIn("Living room TV", h.sam), h.signIn("Phone", h.sam)
	tv.comesFirst()
	ch := h.cat.plain(t, 2, func(c model.Channel) bool { return !h.app.Catalog.Playable().Allowed(h.mila.ID, c.Key) })
	last := func() string {
		if b := tv.boot(); len(b.Recent) > 0 {
			return b.Recent[0].Key
		}
		return ""
	}
	one := 1
	byItself := func(r *api.PlayRequest) { saysAll(r); r.Again, r.Still = true, &one }

	p := tv.play(ch[0].Key, saysAll)
	tv.toFirst(p)
	h.until(40*time.Second, "its last channel", func() bool {
		tv.beat(p.Session.ID, plays(5))
		time.Sleep(200 * time.Millisecond)
		return last() == ch[0].Key
	})
	tv.stop(p.Session.ID) // turned off

	q := phone.play(ch[1].Key)
	phone.toFirst(q)
	b := tv.boot()
	if !b.Screen.First || b.Line == nil || b.Line.State == string(model.LineFree) {
		t.Fatalf("it starts with %+v, line %+v", b.Screen, b.Line)
	}
	if c := tv.sheet(b.Recent[0].Key, byItself); len(c.Holder.Viewers) != 1 || c.Holder.Viewers[0].Where != "Phone" {
		t.Errorf("it is told %+v", c)
	}
	if r := phone.beat(q.Session.ID, plays(3)); !r.OK || r.Stopped != nil || last() != ch[0].Key {
		t.Errorf("a TV that was turned on: the phone %+v, its last channel is %s", r, last())
	}
	// Somebody presses there.
	p = tv.play(ch[0].Key, saysAll)
	tv.toFirst(p)
	h.until(5*time.Second, "the phone hears of it", func() bool { return len(heard[api.Stopped](phone, "stopped")) > 0 })
	tv.stop(p.Session.ID)

	// With the line free it may, and nobody has to press.
	p = tv.play(last(), byItself)
	if p.Session.Path != "as is" {
		t.Errorf("the TV gets it %s", p.Session.Path)
	}
	tv.stop(p.Session.ID)

	tv.do(http.MethodPost, "/api/profile", api.SelectProfile{ID: h.mila.ID}, nil, http.StatusOK)
	if b := tv.boot(); !b.Screen.First || len(b.Recent) != 0 {
		t.Errorf("for a child: %+v, last channels %+v", b.Screen, b.Recent)
	}
	req := api.PlayRequest{Target: api.Target{Key: ch[0].Key}}
	byItself(&req)
	if r, err := tv.press(req); err != nil || r.code != http.StatusForbidden || strings.Contains(r.body, ch[0].Name) {
		t.Errorf("a child's TV on a grown-up's last channel: %d %s %v", r.code, r.body, err)
	}
	h.noTwo()
}

// What a child reaches of the new routes: their own screen's settings, and nobody else's.
func TestAChildAndTheSettingsOfScreens(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	tv, ipad := h.signIn("Living room TV", h.sam), h.signIn("Kitchen iPad", h.mila)
	first := tv.boot().Screen.ID
	his, hers := "/api/screens/"+first, "/api/screens/"+ipad.boot().Screen.ID
	settings := func(from string) api.ScreenConfigWrite {
		if from != "" {
			return api.ScreenConfigWrite{From: from}
		}
		return api.ScreenConfigWrite{Config: json.RawMessage(`{"keys":"mine"}`)}
	}
	tv.do(http.MethodPut, his+"/config", settings(""), nil, http.StatusOK)
	yes := true
	for _, c := range []struct {
		method, path string
		in           any
		want         int
	}{
		{http.MethodGet, "/api/screens/configs", nil, http.StatusForbidden},
		{http.MethodGet, his + "/config", nil, http.StatusForbidden},
		{http.MethodPut, his + "/config", settings(""), http.StatusForbidden},
		{http.MethodDelete, his + "/config", struct{}{}, http.StatusForbidden},
		{http.MethodPut, hers + "/config", settings(first), http.StatusForbidden}, // the way round
		{http.MethodPut, hers, api.ScreenEdit{First: &yes}, http.StatusForbidden},
		{http.MethodPut, his, api.ScreenEdit{First: &yes}, http.StatusForbidden},
		{http.MethodPost, "/api/pair/approve", api.PairApprove{Code: "ABCDEF", First: true}, http.StatusForbidden},
		{http.MethodPut, hers + "/config", settings(""), http.StatusOK},
		{http.MethodGet, hers + "/config", nil, http.StatusOK},
		{http.MethodGet, "/api/app/tallylamp.apk", nil, http.StatusNotFound}, // nobody put one there
	} {
		code, b, err := ipad.call(c.method, c.path, c.in, nil)
		if err != nil || code != c.want || bytes.Contains(b, []byte("Living room")) {
			t.Errorf("%s %s: %d %s, %v, want %d", c.method, c.path, code, b, err, c.want)
		}
	}
}

// A recording keeps a channel as it came. The TV plays it as that, with each language to choose, and a browser what is
// made for it, from the same files and while the line belongs to somebody else.
func TestARecordingOfAChannelAsItCame(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	tv, desk := h.signIn("Living room TV", h.sam), h.signIn("Desk", h.sam)
	exact(tv)
	var rec api.Recording
	tv.do(http.MethodPost, "/api/recordings", api.RecordRequest{Channel: tv.find(catalog.StudioFields), Stop: time.Now().Add(20 * time.Second).Unix(), Title: "The Square"}, &rec, http.StatusOK)
	h.until(90*time.Second, "the recording to be over", func() bool {
		var all []api.Recording
		tv.do(http.MethodGet, "/api/recordings", nil, &all, http.StatusOK)
		return len(all) == 1 && (all[0].State == "done" || all[0].State == "partial")
	})
	other := h.signIn("Phone", h.sam)
	other.toFirst(other.play(h.cat.plain(t, 1, nil)[0].Key))

	// most is how many pieces are read: a browser's are made for it, and this machine may have other tests to run.
	read := func(s *screen, p pressed, query string, most int) (names []string, out []byte) {
		t.Helper()
		b, _, err := s.get(t.Context(), p.Session.URL+query, "")
		if err != nil {
			t.Fatal(err)
		}
		base := strings.TrimSuffix(p.Session.URL, "index.m3u8")
		for line := range strings.Lines(string(b)) {
			if line = strings.TrimSpace(line); line != "" && line[0] != '#' {
				if names = append(names, line); len(names) > most {
					continue
				}
				// A piece that has to be converted can take longer than an answer may, on a machine with much to do: 503
				// says so, and a player asks for it again.
				var piece []byte
				h.until(time.Minute, line, func() bool {
					b, _, err := s.get(t.Context(), base+line, "")
					if err != nil && !strings.Contains(err.Error(), `"not_ready"`) {
						t.Fatalf("%s: %v", line, err)
					}
					piece = b
					return err == nil
				})
				out = append(out, piece...)
			}
		}
		if len(names) == 0 {
			t.Fatalf("an empty playlist:\n%s", b)
		}
		return names, out
	}
	sounds := func(b []byte) string {
		var out []string
		for _, s := range tstest.Streams(t, b)[1:] {
			out = append(out, s["codec_name"].(string)+" "+s["tags"].(map[string]any)["language"].(string))
		}
		return strings.Join(out, ", ")
	}

	p := tv.play(rec.Card.Key, saysAll)
	s := p.Session
	if s.Kind != "recording" || s.Mode != "hls" || s.Path != "as is" || s.Rate < 59 || s.Rate > 61 {
		t.Fatalf("%s as %s, %s, %v pictures a second", s.Kind, s.Mode, s.Path, s.Rate)
	}
	if len(s.Audio) != 3 || s.Audio[0].Codec != "ac3" || !s.Audio[0].Default || s.Audio[1].Lang != "spa" || s.Audio[2].Lang != "fra" {
		t.Fatalf("sound %+v", s.Audio)
	}
	names, whole := read(tv, p, "", 100)
	if !strings.HasSuffix(names[0], ".ts") || sounds(whole) != "ac3 eng, aac spa, aac fra" || tstest.Probe(t, whole, "v")["field_order"] != "tt" {
		t.Errorf("the TV gets %s: %s", names[0], sounds(whole))
	}
	if _, b := read(tv, p, "?sound="+strconv.Itoa(s.Audio[1].ID), 100); sounds(b) != "aac spa" {
		t.Errorf("asked for Spanish it gets %s", sounds(b))
	}

	q := desk.play(rec.Card.Key)
	if q.Session.Rate != s.Rate || len(q.Session.Audio) != 3 { // it is told of all of them, and sent one
		t.Errorf("the desk: %v pictures a second, sound %+v", q.Session.Rate, q.Session.Audio)
	}
	theirs, made := read(desk, q, "", 3)
	if v := tstest.Probe(t, made, "v"); !slices.Equal(theirs, names) || v["field_order"] != "progressive" || v["codec_name"] != "h264" || sounds(made) != "aac eng" {
		t.Errorf("the desk gets %v, the TV %v: %v %v, %s", theirs, names, v["codec_name"], v["field_order"], sounds(made))
	}
	if st := h.p.line.Status(); st.Use.Key == rec.Card.Key || len(heard[api.Stopped](other, "stopped")) > 0 {
		t.Errorf("a recording took the line: %+v", st.Use)
	}
	h.noTwo()
}

// A title's page promises each screen what it then gets: the TV the file as it is, a browser what is made of it.
func TestATitlePageKeepsItsWordOnEveryScreen(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	tv, desk := h.signIn("Living room TV", h.sam), h.signIn("Desk", h.sam)
	film := tv.find("The Glass Harbor")
	page := func(s *screen, on string) (p api.TitlePage) {
		s.do(http.MethodGet, "/api/titles/"+film+"?on="+on, nil, &p, http.StatusOK)
		return p
	}
	sources := page(tv, tvWords).Copies
	if len(sources) < 5 {
		t.Fatalf("%d copies", len(sources))
	}
	changed := 0
	for _, x := range sources {
		for _, c := range []struct {
			s    *screen
			on   string
			caps func(*api.PlayRequest)
		}{{tv, tvWords, saysAll}, {desk, "mse.h1080", func(r *api.PlayRequest) { r.Caps = api.ReadCaps("mse.h1080") }}} {
			p := c.s.play(film, c.caps, func(r *api.PlayRequest) { r.Target.Source = x.Source })
			c.s.stop(p.Session.ID)
			lines := page(c.s, c.on).Copies // the file has been opened now, and the house knows it
			i := slices.IndexFunc(lines, func(l api.CopyLine) bool { return l.Source == x.Source })
			if i < 0 || lines[i].Facts == nil {
				t.Fatalf("%s: %s is not on the page: %+v", c.s.name, x.Source, lines)
			}
			made := strings.HasPrefix(p.Session.Path, "converted")
			if l := lines[i]; (l.Way == "changed") != made || !made && l.Way != "as-is" || made && l.Here == "" {
				t.Errorf("%s, %s: the page says %q %q, and it plays %q", c.s.name, l.Label, l.Way, l.Here, p.Session.Path)
			}
			switch {
			case c.s == tv && (p.Session.Mode != "file" || lines[i].Here != "Plays without conversion"):
				t.Errorf("the TV gets %s as %s, %s, and the page says %q", lines[i].Label, p.Session.Mode, p.Session.Path, lines[i].Here)
			case made:
				changed++
			}
		}
	}
	if changed == 0 {
		t.Error("nothing was converted for the browser: the two are told apart by nothing")
	}
	h.noTwo()
}

// The TV reads a movie as its file while it comes in, and a grown-up takes the line from it with two presses. A part of
// the file that is not here yet keeps the player waiting instead of failing, and comes when the line is given back.
func TestAFileOnATVThatLosesTheLine(t *testing.T) {
	t.Parallel()
	h := newHouse(t, func(s *setting) {
		s.panel.Timing = panel.FastTiming()
		s.panel.Timing.MovieFirstByte, s.panel.Timing.MovieRate = 100*time.Millisecond, 400_000
	})
	tv, phone := h.signIn("Living room TV", h.sam), h.signIn("Phone", h.sam)
	tv.comesFirst()
	movie := h.cat.films(t, 1, "mkv")[0]
	p := tv.play(movie.Key, saysAll)
	if p.Session.Mode != "file" {
		t.Fatalf("%s, %s", p.Session.Mode, p.Session.Path)
	}
	head := tv.jump(p.Session.URL, 0, 64<<10)
	at := 0.0
	beat := func() api.BeatReply {
		at++
		return tv.beat(p.Session.ID, api.Beat{Pos: at, State: "playing", Played: 1})
	}
	st := beat().Fetch
	if st == nil || st.Total == 0 || st.Complete {
		t.Fatalf("the movie: %+v", st)
	}

	ch := h.cat.plain(t, 1, nil)[0]
	c := phone.sheet(ch.Key)
	i := slices.IndexFunc(c.Options, func(o api.ConflictOption) bool { return o.Confirm != "" })
	if i < 0 {
		t.Fatalf("no second press on %+v", c.Options)
	}
	q := phone.play(ch.Key, choose(c.Options[i].ID))
	phone.toFirst(q)

	// The player asks for what is not here: close to the end, but not the index, which came first.
	from := st.Total * 3 / 4
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Second)
	defer cancel()
	type part struct {
		b   []byte
		err error
	}
	got := make(chan part, 1)
	go func() {
		b, _, err := tv.get(ctx, p.Session.URL, "bytes="+strconv.FormatInt(from, 10)+"-"+strconv.FormatInt(from+4095, 10))
		got <- part{b, err}
	}()
	for range 6 {
		time.Sleep(500 * time.Millisecond)
		if r := beat(); !r.OK {
			t.Fatalf("the movie ended: %+v", r)
		}
		phone.beat(q.Session.ID, plays(0.5))
	}
	select {
	case x := <-got:
		t.Fatalf("an answer while the line was the phone's: %d bytes, %v", len(x.b), x.err)
	default:
	}
	if u := h.p.line.Status().Use; u.Use != model.UseLive {
		t.Fatalf("the movie took the line back from a grown-up: %+v", u)
	}

	var line api.Line
	phone.do(http.MethodGet, "/api/line", nil, &line, http.StatusOK)
	if line.Taken == nil {
		t.Fatalf("nothing says that it was taken: %+v", line)
	}
	phone.do(http.MethodPost, "/api/line/back", api.LineStop{Holder: line.Holder}, nil, http.StatusOK)
	var x part
	h.until(40*time.Second, "the part the player waits for", func() bool {
		beat()
		time.Sleep(200 * time.Millisecond)
		select {
		case x = <-got:
			return true
		default:
			return false
		}
	})
	if x.err != nil || len(x.b) != 4096 {
		t.Fatalf("%d bytes, %v", len(x.b), x.err)
	}
	h.until(60*time.Second, "all of it", func() bool {
		r := beat()
		time.Sleep(200 * time.Millisecond)
		return r.Fetch != nil && r.Fetch.Complete
	})
	whole := tv.jump(p.Session.URL, 0, 0)
	if !bytes.Equal(whole[:len(head)], head) || !bytes.Equal(whole[from:from+4096], x.b) {
		t.Error("what came then is not what the file has there")
	}
	h.noTwo()
}
