package play

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/model"
)

func TestRankVariants(t *testing.T) {
	q := func(height int, fps float64) model.Quality {
		return model.Quality{Height: height, FPS: fps, Video: "h264", Audio: "aac", Measured: true}
	}
	vs := []model.Variant{{Source: "uhd", Rank: 0}, {Source: "fhd", Rank: 1}, {Source: "hd", Rank: 2}, {Source: "sd", Rank: 3, Claimed: model.Quality{Height: 480}}}
	five := func(height int, fps float64) model.Quality {
		x := q(height, fps)
		x.Audio, x.Channels = "ac3", 6
		return x
	}
	hevc := q(1080, 60)
	hevc.Video = "hevc"
	for name, c := range map[string]struct {
		measured map[model.SourceID]model.Quality
		failed   model.SourceID
		max      int
		want     []string
	}{
		"nothing known: the curator's order":        {nil, "", 0, []string{"uhd", "fhd", "hd", "sd"}},
		"a measured good one beats a bigger label":  {map[model.SourceID]model.Quality{"fhd": q(1080, 30)}, "", 0, []string{"fhd", "uhd", "hd", "sd"}},
		"measured picture decides, not labels":      {map[model.SourceID]model.Quality{"uhd": q(720, 30), "hd": q(1080, 30)}, "", 0, []string{"hd", "uhd", "fhd", "sd"}},
		"motion breaks a tie":                       {map[model.SourceID]model.Quality{"uhd": q(1080, 30), "hd": q(1080, 60)}, "", 0, []string{"hd", "uhd", "fhd", "sd"}},
		"lines the screen cannot show don't count":  {map[model.SourceID]model.Quality{"uhd": q(2160, 30), "hd": q(1080, 60)}, "", 1080, []string{"hd", "uhd", "fhd", "sd"}},
		"a label that hides a small picture sinks":  {map[model.SourceID]model.Quality{"uhd": q(360, 25)}, "", 0, []string{"fhd", "hd", "sd", "uhd"}},
		"what just failed is tried last":            {map[model.SourceID]model.Quality{"uhd": q(1080, 60)}, "uhd", 0, []string{"fhd", "hd", "sd", "uhd"}},
		"sound is no reason against a picture":      {map[model.SourceID]model.Quality{"uhd": five(1080, 60), "hd": q(1080, 30)}, "", 0, []string{"uhd", "hd", "fhd", "sd"}},
		"what this screen cannot decode goes later": {map[model.SourceID]model.Quality{"uhd": hevc, "hd": q(720, 30)}, "", 0, []string{"hd", "fhd", "sd", "uhd"}},
	} {
		t.Run(name, func(t *testing.T) {
			f := facts{failed: func(s model.SourceID) bool { return s == c.failed },
				measured: func(s model.SourceID) (model.Quality, bool) { q, ok := c.measured[s]; return q, ok }}
			var got []string
			for _, v := range rankVariants(vs, f, View{Caps: api.Caps{MaxHeight: c.max}}) {
				got = append(got, string(v.Source))
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}

// Of two pictures as good as each other, HDR goes to a screen that shows it and surround sound to one that
// has the loudspeakers, or to somebody who wants it anyway.
func TestRankingForAGoodScreen(t *testing.T) {
	vs := []model.Variant{{Source: "plain", Rank: 0}, {Source: "best", Rank: 1}}
	plain := model.Quality{Height: 2160, FPS: 50, Video: "hevc", Depth: 10, Audio: "aac", Channels: 2, Measured: true}
	hdr, loud := plain, plain
	hdr.HDR, loud.Audio, loud.Channels = true, "ac3", 6
	tv := api.Caps{HEVC: true, HEVC10: true, HDR: true, Channels: 6, MaxHeight: 2160}
	dim, quiet := tv, tv
	dim.HDR, quiet.Channels = false, 2
	for name, c := range map[string]struct {
		best model.Quality
		view View
		want model.SourceID
	}{
		"HDR":                     {hdr, View{Caps: tv}, "best"},
		"HDR on a screen without": {hdr, View{Caps: dim}, "plain"},
		"surround":                {loud, View{Caps: tv}, "best"},
		"surround on two":         {loud, View{Caps: quiet}, "plain"},
		"surround by wish":        {loud, View{Caps: quiet, Wish: copies.Wish{Surround: true}}, "best"},
		"surround unwanted":       {loud, View{Caps: tv, Wish: copies.Wish{Stereo: true}}, "plain"},
	} {
		f := facts{failed: func(model.SourceID) bool { return false }, measured: func(s model.SourceID) (model.Quality, bool) {
			return map[model.SourceID]model.Quality{"plain": plain, "best": c.best}[s], true
		}}
		if got := rankVariants(vs, f, c.view)[0].Source; got != c.want {
			t.Errorf("%s: %s first", name, got)
		}
	}
}

// A TV that takes a channel as it comes says which pictures it decodes. One of those is no reason to put a feed behind a smaller one.
func TestRankingForAScreenThatTakesTheStream(t *testing.T) {
	vs := []model.Variant{{Source: "small", Rank: 0}, {Source: "large", Rank: 1}}
	small := model.Quality{Height: 720, FPS: 50, Video: "h264", Depth: 8, Measured: true}
	large := model.Quality{Height: 1080, FPS: 25, Video: "mpeg2", Depth: 8, Interlace: true, Measured: true}
	deep := model.Quality{Height: 1080, FPS: 25, Video: "h264", Depth: 10, Measured: true}
	tv := api.Caps{TS: true, Interlaced: true, AVC10: true, Codecs: []string{"mpeg2"}, MaxHeight: 2160}
	for _, c := range []struct {
		name string
		best model.Quality
		caps api.Caps
		want model.SourceID
	}{
		{"MPEG-2 on the TV", large, tv, "large"},
		{"MPEG-2 in a browser", large, api.Caps{MSE: true, MaxHeight: 2160}, "small"},
		{"10 bits on the TV", deep, tv, "large"},
		{"10 bits in a browser", deep, api.Caps{MSE: true, MaxHeight: 2160}, "small"},
	} {
		f := facts{failed: func(model.SourceID) bool { return false }, measured: func(s model.SourceID) (model.Quality, bool) {
			return map[model.SourceID]model.Quality{"small": small, "large": c.best}[s], true
		}}
		if got := rankVariants(vs, f, View{Caps: c.caps})[0].Source; got != c.want {
			t.Errorf("%s: %s first", c.name, got)
		}
	}
}

func TestAChosenVariantComesFirstUnlessItJustFailed(t *testing.T) {
	vs := []model.Variant{{Source: "uhd", Rank: 0}, {Source: "sd", Rank: 1, Claimed: model.Quality{Height: 480}}}
	for failed, want := range map[model.SourceID]model.SourceID{"": "sd", "sd": "uhd"} {
		f := facts{first: "sd", failed: func(s model.SourceID) bool { return s == failed },
			measured: func(model.SourceID) (model.Quality, bool) { return model.Quality{}, false }}
		if got := rankVariants(vs, f, View{})[0].Source; got != want {
			t.Errorf("failed %q: got %s first, want %s", failed, got, want)
		}
	}
}

func TestWhenATitleCounts(t *testing.T) {
	type b struct {
		pos, played float64
		state       string
	}
	run := func(credits float64, beats ...b) *watching {
		w := &watching{dur: 6000, credits: credits}
		for _, x := range beats {
			w.beat(api.Beat{Pos: x.pos, Played: x.played, State: x.state}, 5*time.Second)
		}
		return w
	}
	play := func(from float64, n int) (out []b) {
		for i := range n {
			out = append(out, b{from + 5*float64(i+1), 5, "playing"})
		}
		return out
	}
	for name, c := range map[string]struct {
		w             *watching
		started, done bool
	}{
		"opened by mistake":            {run(0, play(0, 3)...), false, false},
		"half a minute":                {run(0, play(0, 6)...), true, false},
		"jumped to a scene":            {run(0, play(1456, 1)...), true, false},
		"only dragged the scrubber":    {run(0, b{3000, 0, "paused"}), false, false},
		"92 percent":                   {run(0, play(5510, 2)...), true, true},
		"just before":                  {run(0, play(5500, 3)...), true, false},
		"in the credits":               {run(5000, play(4990, 2)...), true, true},
		"credits that cannot be right": {run(100, play(200, 7)...), true, false},
		"ended early":                  {run(0, b{40, 5, "ended"}), true, true},
		"went back for one line":       {run(0, append(play(5510, 2), play(5000, 5)...)...), true, true},
		"went back to watch again":     {run(0, append(play(5510, 2), play(600, 13)...)...), true, false},
		"numbers that are not":         {run(0, b{math.NaN(), math.Inf(1), "playing"}, b{-5, -5, "playing"}), false, false},
	} {
		if c.w.started() != c.started || c.w.done != c.done {
			t.Errorf("%s: started %v done %v, want %v %v", name, c.w.started(), c.w.done, c.started, c.done)
		}
	}
	// Nobody watches an hour in five seconds.
	w := &watching{dur: 6000}
	w.beat(api.Beat{Pos: 10, Played: 3600, State: "playing"}, 5*time.Second)
	if w.watched > 20 {
		t.Errorf("believed %v s in 5 s", w.watched)
	}
}

func TestFinishedFilmStartsOver(t *testing.T) {
	inHome(t, func(h *home) {
		s := h.play(mila, dune)
		h.watch(mila, s, 5600, time.Minute)
		h.p.Stop(mila, s.ID)
		if !h.place(mila, dune).Done {
			t.Fatal("not finished")
		}
		if s = h.play(mila, dune); s.Start != 0 {
			t.Errorf("starts at %v", s.Start)
		}
	})
}

func TestShowGoesOn(t *testing.T) {
	inHome(t, func(h *home) {
		s := h.play(mila, lamp)
		if s.Key != lamp+"/1/1" || s.Next == nil || s.Next.Key != lamp+"/1/2" || s.Prev != nil || s.Credits != 5960 {
			t.Fatalf("%+v", s)
		}
		h.watch(mila, s, 0, time.Minute)
		if len(h.fetched()) != 0 {
			t.Error("fetched ahead before this one was here")
		}
		// It is in the house now, but somebody else is on the line.
		h.films.set("episode:101", func(f *model.FilmStatus) { f.Complete = true })
		h.p.Stop(mila, s.ID)
		other := h.play(sam, espn)
		s = h.play(mila, lamp)
		if s.Start != 60 {
			t.Errorf("starts at %v", s.Start)
		}
		h.watch(mila, s, 60, 20*time.Second)
		if len(h.fetched()) != 0 {
			t.Error("fetched ahead over somebody's channel")
		}
		h.p.Stop(sam, other.ID)
		h.line.Look(h.t.Context())
		h.watch(mila, s, 120, time.Minute)
		if !slices.Equal(h.fetched(), []model.SourceID{"episode:102"}) {
			t.Errorf("fetched %v", h.fetched())
		}
		h.watch(mila, s, 5970, 15*time.Second)
		if p := h.place(mila, lamp+"/1/1"); !p.Done || p.Next != lamp+"/1/2" {
			t.Errorf("%+v", p)
		}
		if s = h.play(mila, lamp); s.Key != lamp+"/1/2" {
			t.Errorf("plays %s", s.Key)
		}
	})
}

func TestHistoryOfChannels(t *testing.T) {
	inHome(t, func(h *home) {
		s := h.play(mila, cnn)
		h.watch(mila, s, 0, 100*time.Second)
		h.p.Stop(mila, s.ID)
		synctest.Wait()
		if len(h.store.sittings) != 0 || h.store.saves != 0 {
			t.Error("surfing past a channel is not history")
		}
		s = h.play(mila, cnn)
		h.watch(mila, s, 0, 10*time.Minute)
		h.p.Stop(mila, s.ID)
		synctest.Wait()
		if len(h.store.sittings) != 1 {
			t.Fatalf("%d entries", len(h.store.sittings))
		}
		for _, x := range h.store.sittings {
			if x.Key != cnn || x.Secs != 600 {
				t.Errorf("%+v", x)
			}
		}
	})
}

func TestAMomentThatHasPassed(t *testing.T) {
	inHome(t, func(h *home) {
		s := h.play(mila, espn)
		h.watch(mila, s, 0, 10*time.Minute)
		began := time.Now().Add(-10 * time.Minute)
		h.under(func() { h.live.spans[espn] = []model.Stretch{{From: began, To: time.Now()}} })

		// On the reel that is running: joined, that far behind.
		o := h.play(sam, espn, from(began.Add(time.Minute).Unix()))
		if !o.Joined || o.Start != 540 {
			t.Errorf("joined %v, start %v", o.Joined, o.Start)
		}
		h.p.Stop(sam, o.ID)

		// On the disk, from a channel that is off now: no line.
		h.under(func() { h.live.spans[cnn] = []model.Stretch{{From: began.Add(-time.Hour), To: began}} })
		o = h.play(sam, cnn, from(began.Add(-10*time.Minute).Unix()))
		if o.Live.Edge != began.Unix() || o.Start != 600 || h.opens("live:cnn0") != 0 {
			t.Errorf("%+v", o)
		}

		// In the provider's archive: the line, and so a question.
		c := h.sheet(sam, abc, from(time.Now().Add(-5*time.Hour).Unix()))
		if c.Title != "Mila is watching ESPN on Kitchen iPad" {
			t.Errorf("%+v", c)
		}
		h.p.Stop(mila, s.ID)
		o = h.play(sam, abc, from(time.Now().Add(-5*time.Hour).Unix()))
		if o.Kind != "catchup" || o.Duration != 3600 {
			t.Errorf("%+v", o)
		}
		if o.Live.Ends == 0 || o.Live.Now != 0 {
			t.Errorf("something that is over has an end: %+v", o.Live)
		}
		// From the archive as well, and still on: what has come in of it is not the present.
		o = h.play(sam, abc, from(time.Now().Add(-20*time.Minute).Unix()))
		if o.Kind != "catchup" || o.Live.Ends != 0 || o.Live.Now != time.Now().Unix() {
			t.Errorf("a program that is still on: %+v", o.Live)
		}
		time.Sleep(5 * time.Second)
		if l := h.beat(sam, o, api.Beat{Pos: float64(time.Now().Add(-20 * time.Minute).Unix()), State: "playing"}).Live; l.Now != time.Now().Unix() {
			t.Errorf("a beat says what time it is by now: %+v", l)
		}
		h.p.Stop(sam, o.ID)
		// What is on now is live, and says nothing of it.
		if o = h.play(sam, abc); o.Live.Now != 0 {
			t.Errorf("%+v", o.Live)
		}
		// Nowhere.
		for _, key := range []string{cnn, abc} {
			if _, _, err := h.press(sam, key, from(time.Now().Add(-100*time.Hour).Unix())); err != errNotHere {
				t.Errorf("%s: %v", key, err)
			}
		}
	})
}

type recordedTracks struct {
	model.LiveReader
	model.LiveScreen
}

func (recordedTracks) Sound(time.Time) int { return 0 }

func (recordedTracks) RecordingSound(pos time.Duration) int {
	if pos >= 10*time.Second {
		return 258
	}
	return 257
}

func TestSoundInARecording(t *testing.T) {
	inHome(t, func(h *home) {
		h.under(func() {
			h.recs.all = map[int64]api.Recording{4: {ID: 4, Channel: cnn, State: "done", Stop: 60}}
		})
		s := h.play(sam, "r:4")
		session := h.p.of(sam, s.ID)
		h.p.mu.Lock()
		session.reader = recordedTracks{LiveReader: session.reader}
		h.p.mu.Unlock()
		for pos, want := range map[float64]int{0: 257, 9.9: 257, 10: 258, 15: 258} {
			if got := h.beat(sam, s, api.Beat{Pos: pos, State: "playing"}).Sound; got != want {
				t.Errorf("%.1f s into a recording: track %d, want %d", pos, got, want)
			}
		}
	})
}

func TestWhatAProfileMayPlay(t *testing.T) {
	inHome(t, func(h *home) {
		h.under(func() {
			h.recs.all = map[int64]api.Recording{4: {ID: 4, Channel: cnn, State: "done", Stop: 60}, 5: {ID: 5, Channel: espn, State: "scheduled"}}
		})
		h.hide(cnn, lamp, dune)
		for _, key := range []string{cnn, lamp, lamp + "/1/1", dune, "r:4"} {
			if _, _, err := h.press(mila, key); err != errNotAllowed {
				t.Errorf("%s: %v", key, err)
			}
		}
		for _, key := range []string{"c:nope", "", "m:", "e:x", "s:nope", "s:nope/1/1", lamp + "/1", lamp + "/9/9", "r:99", "r:x", "../../etc"} {
			if s, _, err := h.press(sam, key); err == nil {
				t.Errorf("%s plays %+v", key, s)
			}
		}
		if _, _, err := h.press(sam, "r:5"); err != errNotYet {
			t.Errorf("a recording that has not begun: %v", err)
		}
		if _, _, err := h.press(sam, espn, func(r *api.PlayRequest) { r.Target.Source = "live:cnn0" }); err != errSource {
			t.Errorf("a source of another channel: %v", err)
		}
		if s := h.play(sam, "r:4"); s.Kind != "recording" || h.line.Status().Grant != "" {
			t.Errorf("%+v", s)
		}
		ev := h.play(sam, "e:20000101:devils-rangers")
		if ev.Kind != "event" || h.line.Status().Use.Title != "Devils at Rangers" {
			t.Errorf("%+v", ev)
		}
		// Somebody else's session is not there for you.
		if h.beat(mila, ev, api.Beat{}).OK {
			t.Error("took a beat for another screen's session")
		}
		h.p.Stop(mila, ev.ID)
		if h.p.Playing("desk") == nil {
			t.Error("stopped another screen's session")
		}
	})
}

func TestQuickChannelChangesKeepOnlyTheLast(t *testing.T) {
	inHome(t, func(h *home) {
		first := make(chan error, 1)
		go func() { _, _, err := h.press(sam, espn); first <- err }()
		synctest.Wait()
		time.Sleep(200 * time.Millisecond)
		h.play(sam, cnn)
		if err := <-first; err != ErrSuperseded {
			t.Errorf("err = %v", err)
		}
		time.Sleep(5 * time.Second)
		synctest.Wait()
		if n := len(h.p.sessions); n != 1 || h.line.Status().Use.Source != "live:cnn0" {
			t.Errorf("%d sessions, line %+v", n, h.line.Status().Use)
		}
	})
}

func TestARefusalCostsNothing(t *testing.T) {
	inHome(t, func(h *home) {
		h.tvIsOn("live:espn1", espn, "ESPN")
		s := h.play(sam, espn) // shares the TV's channel
		h.watch(sam, s, 0, 10*time.Second)
		h.sheet(sam, cnn)
		h.watch(sam, s, 0, 10*time.Second)
		if st := stopped(t, h, "desk"); st != nil {
			t.Errorf("lost ESPN to a sheet: %+v", st)
		}
	})
}

// Part of T3: what the engine told us about other people's devices stays here.
func TestNoAddressLeaves(t *testing.T) {
	inHome(t, func(h *home) {
		h.tvIsOn("live:espn1", espn, "ESPN")
		s := h.play(sam, espn)
		for name, v := range map[string]any{
			"session": s, "lamp": h.p.LineFor(sam), "sheet": h.sheet(sam, cnn), "events": h.hub.log,
			"beat": h.beat(sam, s, api.Beat{Pos: 1, State: "playing"}),
		} {
			synctest.Wait()
			if out := fmt.Sprintf("%+v", v) + string(must(json.Marshal(v))); strings.Contains(out, "192.0.2") {
				t.Errorf("%s carries an address: %s", name, out)
			}
		}
	})
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func TestMedia(t *testing.T) {
	inHome(t, func(h *home) {
		get := func(url string) *httptest.ResponseRecorder {
			w := httptest.NewRecorder()
			h.p.ServeHTTP(w, httptest.NewRequestWithContext(h.t.Context(), http.MethodGet, url, nil))
			return w
		}
		s := h.play(sam, espn)
		began := time.Now()
		if w := get(s.URL); w.Code != 200 || !strings.HasPrefix(w.Body.String(), "#EXTM3U") || w.Header().Get("Cache-Control") != "private, no-cache" {
			t.Errorf("playlist: %d %q", w.Code, w.Body)
		}
		if time.Since(began) != 500*time.Millisecond {
			t.Errorf("the first playlist came after %v, want it with the first picture", time.Since(began))
		}
		dir := strings.TrimSuffix(s.URL, "index.m3u8")
		for name, code := range map[string]int{
			"1.ts": 200, "2.ts": 404, "../1.ts": 404, "%2e%2e/1.ts": 404, "..%2f1.ts": 404, "1.exe": 404, ".ts": 404, "": 404, "file": 404, "a/1.ts": 404,
		} {
			if w := get(dir + name); w.Code != code || w.Header().Get("X-Content-Type-Options") != "nosniff" {
				t.Errorf("%s: %d, want %d", name, w.Code, code)
			}
		}
		// What this server has not converted yet is not the provider's fault, and worth asking for again.
		if w := get(dir + "7.ts"); w.Code != http.StatusServiceUnavailable || w.Header().Get("Retry-After") != "1" || !strings.Contains(w.Body.String(), "converting") {
			t.Errorf("a part that is not converted yet: %d %v %s", w.Code, w.Header(), w.Body)
		}
		if w := get(dir + "8.ts"); w.Code != http.StatusServiceUnavailable || w.Header().Get("Retry-After") != "" || !strings.Contains(w.Body.String(), sayDown) {
			t.Errorf("a part that cannot be had: %d %v %s", w.Code, w.Header(), w.Body)
		}
		if w := get("/m/" + strings.Repeat("A", 32) + "/index.m3u8"); w.Code != http.StatusGone {
			t.Errorf("a made-up token: %d", w.Code)
		}

		// Asking for media keeps a session alive when a browser throttles its timers.
		for range 10 {
			time.Sleep(20 * time.Second)
			get(dir + "1.ts")
		}
		if h.p.Playing("desk") == nil {
			t.Fatal("ended although it was playing")
		}
		h.p.Stop(sam, s.ID)
		if w := get(s.URL); w.Code != http.StatusGone || strings.Contains(w.Body.String(), "#EXTM3U") {
			t.Errorf("the address outlived the session: %d", w.Code)
		}

		f := h.play(sam, heat)
		if w := get(f.URL); w.Body.String() != "film at /file" || w.Header().Get("Content-Type") != "video/mp4" {
			t.Errorf("%d %q %v", w.Code, w.Body, w.Header())
		}
	})
}

// Whoever picked a feed by hand sees the others still, in the usual order, or there would be no way to another one.
func TestThePickedFeedIsOneOfAll(t *testing.T) {
	inHome(t, func(h *home) {
		usual := h.play(sam, "c:us:espn").Variants
		if len(usual) < 2 {
			t.Fatalf("the usual list: %+v", usual)
		}
		last := usual[len(usual)-1].Source
		s := h.play(sam, "c:us:espn", func(r *api.PlayRequest) { r.Target.Source = last })
		if s.Source != last || !slices.EqualFunc(s.Variants, usual, func(a, b api.CopyLine) bool { return a.Source == b.Source && a.Best == b.Best }) {
			t.Errorf("plays %s of %+v, usually %+v", s.Source, s.Variants, usual)
		}
	})
	// Also of a stretch on the disk, when the picked feed has no archive.
	inHome(t, func(h *home) {
		usual := h.play(sam, "c:us:espn").Variants
		start := time.Now().Add(-2 * time.Hour).Truncate(time.Minute)
		h.under(func() { h.live.spans["c:us:espn"] = []model.Stretch{{From: start, To: start.Add(time.Hour)}} })
		s := h.play(sam, "c:us:espn", from(start.Unix()), func(r *api.PlayRequest) { r.Target.Source = usual[1].Source })
		if len(s.Variants) != len(usual) || s.Variants[1].Source != usual[1].Source {
			t.Errorf("lists %+v, usually %+v", s.Variants, usual)
		}
	})
}
