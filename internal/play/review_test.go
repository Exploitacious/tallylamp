package play

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// A recording the recorder hides from a child is not played to them by its number either.
func TestAChildPlaysNoRecordingThatIsHiddenFromThem(t *testing.T) {
	inHome(t, func(h *home) {
		rec := h.recorded(1, "c:us:abc")
		h.under(func() { h.recs.hidden = map[int64]bool{1: true} })
		h.refused(mila, "not_allowed", rec)
		h.play(sam, rec)
	})
}

func TestAChildWatchingWhenTheRecordingGetsItsRating(t *testing.T) {
	inHome(t, func(h *home) {
		key := h.recorded(1, "c:us:abc")
		h.under(func() {
			r := h.recs.all[1]
			r.State, r.Stop = "recording", time.Now().Add(time.Hour).Unix()
			h.recs.all[1] = r
		})
		s := h.play(mila, key)
		h.alive(mila, 5*time.Second, s)
		h.under(func() { h.recs.hidden = map[int64]bool{1: true} })
		if h.beat(mila, s, api.Beat{State: "playing", Pos: 10}).OK {
			t.Error("the recording kept playing after the guide said it was for adults")
		}
	})
}

// A child gets only what is for them, in another app, which sends no beats that could say where somebody is, and on
// their own page: what the reel holds from before is not listed, a stretch stops where it stops being theirs, and so does the part of it on the disk.
func TestAChildGetsNothingOfTheGrownUpHours(t *testing.T) {
	inHome(t, func(h *home) {
		over := time.Now().Add(-10 * time.Minute).Truncate(time.Second)
		h.under(func() {
			h.cat.grownUps = map[string][]model.Stretch{"c:us:espn": {{From: over.Add(-time.Hour), To: over}}}
		})
		h.play(mila, "c:us:espn", external)
		h.under(func() {
			if len(h.live.kept) != 1 || h.live.kept[0][0].Before(over) || h.live.kept[0][0].After(over.Add(time.Hour)) || !h.live.kept[0][1].IsZero() {
				t.Errorf("kept to %v, the block ended %v", h.live.kept, over)
			}
		})
		// Their own page has beats, but what a page may ask for by its number is not theirs either. A grown-up's has the whole reel.
		h.play(sam, "c:us:espn", external)
		h.play(sam, "c:us:espn")
		h.under(func() {
			if len(h.live.kept) != 1 {
				t.Errorf("a grown-up is kept to %v", h.live.kept)
			}
		})
		h.play(mila, "c:us:espn")
		h.under(func() {
			if len(h.live.kept) != 2 || h.live.kept[1][0].Before(over) {
				t.Errorf("a child's own page is kept to %v, the block ended %v", h.live.kept, over)
			}
		})
	})
	inHome(t, func(h *home) {
		start := time.Now().Add(-20 * time.Hour).Truncate(time.Hour)
		turns := start.Add(30 * time.Minute)
		h.under(func() {
			h.cat.programs["c:us:abc"] = []model.Program{
				{Start: start.Unix(), Stop: turns.Unix(), Title: "Puppets"},
				{Start: turns.Unix(), Stop: turns.Add(time.Hour).Unix(), Title: "Late Night"},
			}
			h.cat.grownUps = map[string][]model.Stretch{"c:us:abc": {{From: turns, To: turns.Add(time.Hour)}}}
			// Part of the stretch is on the disk, and the archive cannot be had: that part plays.
			h.live.spans["c:us:abc"] = []model.Stretch{{From: start, To: turns.Add(20 * time.Minute)}}
		})
		h.breaks(model.ErrLineBusy, "live:abc0")
		s := h.play(mila, "c:us:abc", external, from(start.Unix()), func(r *api.PlayRequest) { r.Target.Stop = start.Add(90 * time.Minute).Unix() })
		if s.Duration > turns.Sub(start).Seconds() {
			t.Errorf("%v seconds, and it stops being for them after %v", s.Duration, turns.Sub(start))
		}
		h.under(func() {
			for _, k := range h.live.kept {
				if k[1].IsZero() || k[1].After(turns) {
					t.Errorf("kept to %v, it turns %v", k, turns)
				}
			}
			if len(h.live.kept) == 0 {
				t.Error("kept to nothing")
			}
		})
	})
}

// A player can buffer a whole stretch before its first beat. On the same shelf there may
// also be material from before the two minutes checked for the archive's leading pieces.
func TestChildReplayStaysInsideTheCheckedHours(t *testing.T) {
	inHome(t, func(h *home) {
		start := time.Now().Add(-4 * time.Hour).Truncate(time.Hour)
		turns := start.Add(30 * time.Minute)
		h.under(func() {
			h.cat.programs["c:us:abc"] = []model.Program{
				{Start: start.Unix(), Stop: turns.Unix(), Title: "Puppets"},
				{Start: turns.Unix(), Stop: turns.Add(time.Hour).Unix(), Title: "Late Night"},
			}
			h.cat.grownUps = map[string][]model.Stretch{"c:us:abc": {
				{From: start.Add(-time.Hour), To: start.Add(-10 * time.Minute)},
				{From: turns, To: turns.Add(time.Hour)},
			}}
			h.live.spans["c:us:abc"] = []model.Stretch{{From: start.Add(-time.Hour), To: turns.Add(time.Hour)}}
		})
		s := h.play(mila, "c:us:abc", from(start.Unix()), func(r *api.PlayRequest) { r.Target.Stop = turns.Add(time.Hour).Unix() })
		h.under(func() {
			if len(h.live.kept) != 1 || h.live.kept[0][0].Before(start.Add(-archiveOff)) || !h.live.kept[0][1].Equal(turns) {
				t.Errorf("reader bounds %v for a child's program from %v until %v", h.live.kept, start, turns)
			}
		})
		if s.Duration != turns.Sub(start).Seconds() || s.Next != nil {
			t.Errorf("duration %v, next %+v", s.Duration, s.Next)
		}
	})
}

func TestJoiningAfterThePrivacySwitch(t *testing.T) {
	inHome(t, func(h *home) {
		h.play(sam, "c:us:espn")
		h.p.Private(sam.Screen, true)
		joined := h.play(ada, "c:us:espn")
		if len(joined.With) != 0 {
			t.Errorf("the joining screen was told who watches privately: %+v", joined.With)
		}
		synctest.Wait()
		for _, v := range h.p.LineFor(mila).Viewers {
			if v.Screen == sam.Screen {
				t.Errorf("the shared channel identifies the private screen: %+v", v)
			}
		}
	})
}

type streaming struct {
	Film
	rests *atomic.Int32 // how often it was told that nobody is there
}

func (s streaming) Rest(away bool) {
	if away {
		s.rests.Add(1)
	}
}

// ServeHTTP sends a piece every half minute for half an hour, as a player that reads a film in one request.
func (s streaming) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	for range 60 {
		if _, err := w.Write(make([]byte, 1024)); err != nil || r.Context().Err() != nil {
			return
		}
		time.Sleep(10 * time.Second)
	}
}

// The file may still be open for another screen. Ending this session must also end
// its long response, even when the next read can be served from disk.
func TestEndingExternalPlaybackStopsTheOpenResponse(t *testing.T) {
	inHome(t, func(h *home) {
		h.here("movie:9")
		h.play(ada, "m:heat-1995")
		s := h.play(sam, "m:heat-1995", external)
		h.p.mu.Lock()
		x := h.p.sessions[s.ID]
		x.film = streaming{x.film, new(atomic.Int32)}
		h.p.mu.Unlock()
		w := httptest.NewRecorder()
		done := make(chan struct{})
		go func() {
			defer close(done)
			h.p.ServeHTTP(w, httptest.NewRequest("GET", s.URL, nil))
		}()
		synctest.Wait()
		before := w.Body.Len()
		h.p.StopScreen(sam.Screen)
		<-done
		if before == 0 || w.Body.Len() != before {
			t.Errorf("bytes before sign-out %d, afterwards %d", before, w.Body.Len())
		}
	})
}

func TestExternalPlaybackNeedsMediaBytes(t *testing.T) {
	inHome(t, func(h *home) {
		s := h.play(sam, "c:us:espn", external)
		time.Sleep(time.Minute)
		h.p.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("HEAD", s.URL, nil))
		if got := h.get(strings.TrimSuffix(s.URL, "index.m3u8") + "missing.ts"); got != 404 {
			t.Errorf("missing segment: %d", got)
		}
		time.Sleep(time.Minute + 5*time.Second)
		synctest.Wait()
		if got := h.get(s.URL); got != 410 {
			t.Errorf("no media sent for two minutes, address still answers %d", got)
		}
	})
}

// A film that another app reads over one long request is being watched for as long as pieces of it go out.
func TestAFilmReadOverOneRequestStaysAlive(t *testing.T) {
	inHome(t, func(h *home) {
		s := h.play(sam, "m:heat-1995", external)
		var rests atomic.Int32
		h.p.mu.Lock()
		x := h.p.sessions[s.ID]
		x.film = streaming{x.film, &rests}
		h.p.mu.Unlock()
		done := make(chan struct{})
		go func() {
			defer close(done)
			h.p.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", s.URL, nil))
		}()
		for range 9 {
			time.Sleep(time.Minute)
			synctest.Wait()
			if h.p.of(sam, s.ID) == nil || rests.Load() != 0 {
				t.Errorf("ended or rested while it was read: rested %d times", rests.Load())
				break
			}
		}
		<-done
		time.Sleep(restUnfetched + time.Minute)
		synctest.Wait()
		if h.p.of(sam, s.ID) != nil {
			t.Error("it lives on with nothing read")
		}
	})
}

// A session that was made private by its own request stays so through a reconnect that comes after it ended.
func TestAPrivateSessionIsStillPrivateAfterASleep(t *testing.T) {
	inHome(t, func(h *home) {
		s := h.play(sam, "m:heat-1995", private)
		h.watch(sam, s, 600, time.Minute)
		time.Sleep(2 * time.Minute)
		synctest.Wait()
		again := h.play(sam, "m:heat-1995", replace(s), func(r *api.PlayRequest) { r.Again = true })
		h.watch(sam, again, 700, 3*time.Minute)
		h.p.Stop(sam, again.ID)
		synctest.Wait()
		h.under(func() {
			if !again.Private || len(h.store.places) != 0 || len(h.store.sittings) != 0 {
				t.Errorf("private %v; written: places %v history %v", again.Private, h.store.places, h.store.sittings)
			}
		})
	})
}

// An app follows the offered stretch with beside and the target. It is still the same private viewing.
func TestPrivateArchiveHandover(t *testing.T) {
	for _, behind := range []time.Duration{time.Hour, time.Minute} {
		t.Run(behind.String(), func(t *testing.T) {
			inHome(t, func(h *home) {
				end := time.Now().Add(-behind).Truncate(time.Second)
				s := h.play(sam, "c:us:abc", private, from(end.Add(-time.Hour).Unix()), func(r *api.PlayRequest) { r.Target.Stop = end.Unix() })
				h.alive(sam, 5*time.Second, s)
				after := s.Live.After
				if after == nil || after.Live != (behind == time.Minute) {
					t.Fatalf("after %+v", after)
				}
				next := h.play(sam, "c:us:abc", with(s), func(r *api.PlayRequest) { r.Target = after.Target })
				if !next.Private || !strings.HasPrefix(next.ID, privateMark) {
					t.Error("the continuation of a private program is public")
				}
			})
		})
	}
}

// The next stretch stands beside the one it follows. When that one goes it is the screen's picture like any.
func TestAfterAHandoverThePictureIsAFirstOne(t *testing.T) {
	inHome(t, func(h *home) {
		start := time.Now().Add(-20 * time.Hour).Truncate(time.Hour)
		h.under(func() {
			h.cat.programs["c:us:abc"] = []model.Program{{Start: start.Unix(), Stop: start.Add(time.Hour).Unix(), Title: "First"}}
			h.live.spans["c:us:abc"] = []model.Stretch{{From: start.Add(time.Hour), To: start.Add(8 * time.Hour)}}
		})
		s := h.play(sam, "c:us:abc", from(start.Unix()))
		h.alive(sam, 5*time.Second, s)
		next := h.play(sam, "c:us:abc", with(s), func(r *api.PlayRequest) { r.Target = s.Live.After.Target })
		h.p.Stop(sam, s.ID)
		h.alive(sam, 10*time.Second, next)
		other := h.play(ada, "c:us:espn")
		h.alive(ada, 10*time.Second, other)
		// Back into the archive, with somebody else on the line: the sheet, like anybody's.
		got, sheet, err := h.p.Seek(h.t.Context(), sam, next.ID, api.SeekRequest{Start: start.Unix()})
		if err != nil || sheet == nil && got == nil {
			t.Fatalf("a jump back: %+v %+v %v", got, sheet, err)
		}
	})
}

// What is left of several pictures is an ordinary one to seek in: a jump gets the sheet and not a bare refusal.
func TestTheOnlyPictureLeftSeeksLikeAny(t *testing.T) {
	inHome(t, func(h *home) {
		start := time.Now().Add(-30 * time.Hour).Truncate(time.Hour)
		h.under(func() { h.live.spans["c:us:abc"] = []model.Stretch{{From: start, To: start.Add(time.Hour)}} })
		first := h.play(sam, "c:us:espn")
		second := h.play(sam, "c:us:abc", with(first), from(start.Unix()), func(r *api.PlayRequest) { r.Target.Stop = start.Add(time.Hour).Unix() })
		h.alive(sam, 5*time.Second, first, second)
		h.p.Stop(sam, first.ID)
		h.alive(sam, 5*time.Second, second)
		h.play(ada, "c:us:cnn", choose("switch"))
		_, sheet, err := h.p.Seek(h.t.Context(), sam, second.ID, api.SeekRequest{Start: time.Now().Add(-40 * time.Hour).Unix()})
		if err != nil || sheet == nil {
			t.Fatalf("a jump: %+v %v", sheet, err)
		}
	})
}

// Changing what the small picture shows names only itself, and it stays the small one: it takes the line from nobody.
func TestReplacingTheSmallPictureKeepsItSmall(t *testing.T) {
	inHome(t, func(h *home) {
		rec := h.recorded(1, "c:us:abc")
		first := h.play(sam, "c:us:espn")
		small := h.play(sam, rec, with(first))
		h.refused(sam, "needs_line", "c:us:cnn", replace(small))
		if got := h.on("desk"); len(got) != 2 || h.line.Status().Use.Channel != "c:us:espn" || h.p.of(sam, first.ID) == nil {
			t.Errorf("on %v, the line %+v", got, h.line.Status().Use)
		}
	})
}

// Another app's address for a channel that a PIN opened goes on when the time of the PIN is over, as a page does. A
// lock that is newly set ends what nobody opened with one.
func TestAnotherAppGoesOnWhenThePINIsOver(t *testing.T) {
	inHome(t, func(h *home) {
		h.under(func() { h.cat.locked = map[string]bool{"c:us:espn": true} })
		who := sam
		who.Shut, who.Opened = true, "c:us:espn"
		set := func(v model.Viewer) {
			h.hub.mu.Lock()
			h.hub.online = []model.Viewer{v, mila, ada}
			h.hub.mu.Unlock()
		}
		set(who)
		s := h.play(who, "c:us:espn", external)
		if code := h.get(s.URL); code != 200 {
			t.Fatal(code)
		}
		who.Opened = ""
		set(who)
		time.Sleep(10 * time.Second)
		synctest.Wait()
		if code := h.get(s.URL); code != 200 {
			t.Errorf("the address answers %d when the PIN's time is over", code)
		}
		h.p.Stop(sam, s.ID)
		s = h.play(who, "c:us:cnn", external) // opened on a shared screen, and locked afterwards
		h.under(func() { h.cat.locked["c:us:cnn"] = true })
		time.Sleep(10 * time.Second)
		synctest.Wait()
		if code := h.get(s.URL); code != 410 {
			t.Errorf("locked since, and the address answers %d", code)
		}
	})
}

// The sheet about somebody who watches privately says nothing about what kind of thing it is.
func TestTheSheetAboutAPrivateFilmNamesNoKind(t *testing.T) {
	inHome(t, func(h *home) {
		s := h.play(sam, "s:the-lamp-2024/1/1", private)
		h.alive(sam, 10*time.Second, s)
		c := h.sheet(ada, "c:us:cnn")
		text := c.Title + " " + c.Body
		for _, o := range c.Options {
			text += " " + o.Label + " " + o.Note + " " + o.Confirm
		}
		if strings.Contains(text, "movie") || strings.Contains(text, "show") || strings.Contains(text, "Lamp") {
			t.Errorf("the sheet: %q", text)
		}
		if !strings.HasPrefix(c.Title, "Something") {
			t.Errorf("the title begins %q", c.Title)
		}
	})
}

// A stretch that would run into the future ends now, and the app can still go on into it when it asks with what it
// was told a moment ago.
func TestTheStretchAfterEndsNow(t *testing.T) {
	inHome(t, func(h *home) {
		start := time.Now().Add(-2 * time.Hour).Truncate(time.Minute)
		s := h.play(sam, "c:us:abc", from(start.Unix()), func(r *api.PlayRequest) { r.Target.Stop = start.Add(time.Hour).Unix() })
		h.alive(sam, 5*time.Second, s)
		after := h.beat(sam, s, api.Beat{Pos: float64(start.Unix()), State: "playing"}).Live.After
		if after == nil || after.Live || after.Target.Stop > time.Now().Unix() {
			t.Fatalf("after %+v at %d", after, time.Now().Unix())
		}
		h.alive(sam, 30*time.Second, s) // the offer has moved on meanwhile
		next := h.play(sam, "c:us:abc", with(s), func(r *api.PlayRequest) { r.Target = after.Target })
		if next.Duration > float64(time.Now().Unix()-after.Target.Start) {
			t.Errorf("a duration of %v reaches past now", next.Duration)
		}
	})
}

// What has not been on is not offered as next, and asking for it says so instead of playing the channel live.
func TestWhatHasNotBeenOnIsNotNext(t *testing.T) {
	inHome(t, func(h *home) {
		now := time.Now().Truncate(time.Second)
		soon := now.Add(35 * time.Minute)
		h.under(func() {
			h.cat.programs["c:us:abc"] = []model.Program{
				{Start: now.Add(-time.Hour).Unix(), Stop: soon.Unix(), Title: "Now"},
				{Start: soon.Unix(), Stop: soon.Add(time.Hour).Unix(), Title: "Later"},
			}
			h.live.spans["c:us:abc"] = []model.Stretch{{From: now.Add(-time.Hour), To: now.Add(-10 * time.Minute)}}
		})
		s := h.play(sam, "c:us:abc", from(now.Add(-time.Hour).Unix()), func(r *api.PlayRequest) { r.Target.Stop = soon.Unix() })
		if s.Next != nil {
			t.Errorf("next is %+v", s.Next)
		}
		h.refused(sam, "not_yet", "c:us:abc", from(soon.Unix()), func(r *api.PlayRequest) { r.Target.Stop = soon.Add(time.Hour).Unix() })
		if h.p.of(sam, s.ID) == nil {
			t.Error("it took the place of what was on")
		}
		// A screen whose clock is a little ahead asks for now.
		h.play(sam, "c:us:abc", from(now.Add(20*time.Second).Unix()))
	})
}
