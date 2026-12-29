package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/cmd/fakepanel/panel"
	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/film"
	"github.com/Exploitacious/tallylamp/internal/live"
	"github.com/Exploitacious/tallylamp/internal/model"
)

func from(start int64) func(*api.PlayRequest) {
	return func(r *api.PlayRequest) { r.Target.Start = start }
}
func at(pos float64) func(*api.PlayRequest) { return func(r *api.PlayRequest) { r.Target.At = &pos } }
func choose(option string) func(*api.PlayRequest) {
	return func(r *api.PlayRequest) { r.Choice = option }
}

// The house looks into films by the hundred at night. Nobody is told of each.
func TestAGlanceIsNoEntryInTheLog(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	sam := h.signIn("Desk", h.sam)
	film := h.cat.films(t, 1, "mkv")[0]
	info, err := h.p.Glance(t.Context(), film.Copies[0].Source, film.Copies[0].Ext)
	if err != nil || len(info.Tracks) < 2 {
		t.Fatalf("%+v %v", info, err)
	}
	h.until(10*time.Second, "the line is free", h.p.Calm)
	var log api.LineLog
	sam.do(http.MethodGet, "/api/line/log", nil, &log, http.StatusOK)
	if len(log.Entries) != 0 {
		t.Errorf("the log has %+v", log.Entries)
	}
}

// Listening takes the line as a glance does: nobody is told, and it is given back at once. A
// server with nothing to listen with says so in Settings, and nothing of that is saved.
func TestAListenIsNoEntryInTheLog(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	sam := h.signIn("Desk", h.sam)
	film := h.cat.films(t, 1, "mkv")[0]
	info, samples, err := h.p.Listen(t.Context(), film.Copies[0].Source, film.Copies[0].Ext, []float64{0.2, 0.5})
	if err != nil || len(samples) != 2 || len(samples[0].Sound) == 0 || len(samples[0].Pictures) == 0 || info.Duration < time.Minute {
		t.Fatalf("%+v: %d samples, %v", info, len(samples), err)
	}
	h.until(10*time.Second, "the line is free", h.p.Calm)
	if st := h.p.FilmStatus(film.Copies[0].Source); st.Have != 0 {
		t.Errorf("it stayed: %+v", st)
	}
	var log api.LineLog
	sam.do(http.MethodGet, "/api/line/log", nil, &log, http.StatusOK)
	if len(log.Entries) != 0 {
		t.Errorf("the log has %+v", log.Entries)
	}

	var set api.House
	h.until(10*time.Second, "a word about listening", func() bool {
		sam.do(http.MethodGet, "/api/house", nil, &set, http.StatusOK)
		return set.Ear != ""
	})
	if set.Ear != earMissing {
		t.Errorf("it says %q", set.Ear)
	}
	sam.do(http.MethodPut, "/api/house", set, &set, http.StatusOK)
	if saved, err := ReadHouse(t.Context(), h.st); err != nil || saved.Ear != "" {
		t.Errorf("saved %q, %v", saved.Ear, err)
	}
}

// Who presses play on a film that is being listened to watches it in their own name: the line says
// so, and another screen is asked before it takes it.
func TestPlayingWhatIsListenedTo(t *testing.T) {
	t.Parallel()
	h := newHouse(t, func(s *setting) {
		s.panel.Timing = panel.FastTiming()
		s.panel.Timing.MovieRate = 150_000 // so that neither the listen nor the movie is over at once
	})
	sam, kitchen := h.signIn("Desk", h.sam), h.signIn("Kitchen", h.sam)
	movie := h.cat.films(t, 1, "mkv")[0]
	channel := h.cat.plain(t, 1, nil)[0]
	done := make(chan error, 1)
	go func() {
		_, _, err := h.p.Listen(context.Background(), movie.Copies[0].Source, movie.Copies[0].Ext, []float64{0.5})
		done <- err
	}()
	h.until(20*time.Second, "the listen has the line", func() bool { return h.p.line.Status().Use.Glance && len(h.panel.Active()) > 0 })
	sam.play(movie.Key)
	if err := <-done; !errors.Is(err, film.ErrInUse) {
		t.Errorf("the listen ended with %v", err)
	}
	h.until(10*time.Second, "the line is the viewer's", func() bool {
		use := h.p.line.Status().Use
		return use.Use == model.UseFilm && !use.Glance && len(use.Viewers) == 1
	})
	kitchen.sheet(channel.Key)
}

// An evening on two screens: everything a person can press, over real connections and
// with real pictures.
func TestAnEvening(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	sam, sofa := h.signIn("Desk", h.sam), h.signIn("Sofa", h.sam)
	ch := h.cat.plain(t, 3, nil)

	one := sam.play(ch[0].Key)
	sam.toFirst(one)
	if one.Session.Kind != "channel" || one.Session.Live == nil || one.Session.Prev == nil || one.Session.Next == nil {
		t.Errorf("session %+v", one.Session)
	}
	two := sofa.play(ch[0].Key)
	if d := sofa.toFirst(two); !two.Session.Joined || d > 2*time.Second {
		t.Errorf("joining took %v, joined %v", d, two.Session.Joined)
	}
	sofa.stop(two.Session.ID)

	// Quickly through the channels: only the last one counts.
	sam.play(ch[1].Key)
	last := sam.play(ch[2].Key)
	sam.toFirst(last)
	if _, _, err := sam.get(context.Background(), one.Session.URL, ""); err != errGone {
		t.Errorf("the session before still answers: %v", err)
	}
	// What it is comes a moment after its first piece, longer on a slow machine.
	h.until(5*time.Second, "the channel is measured", func() bool { q, ok := h.p.Measured(ch[2].Variants[0].Source); return ok && q.Height > 0 })

	// A movie, left in the middle and taken up again on the other screen.
	for _, ext := range []string{"mkv", "mp4"} {
		film := h.cat.films(t, 1, ext)[0]
		p := sam.play(film.Key)
		sam.toFirst(p)
		if p.Session.Duration <= 60 || p.Session.Start != 0 {
			t.Errorf("%s: %+v", ext, p.Session)
		}
		sam.beat(p.Session.ID, api.Beat{Pos: 65, State: "playing", Played: 1})
		time.Sleep(1200 * time.Millisecond)
		sam.beat(p.Session.ID, api.Beat{Pos: 70, State: "playing", Played: 6, Chose: &api.TracksChoice{Text: "fr"}})
		sam.beat(p.Session.ID, api.Beat{Pos: 72, State: "paused"})
		v := sofa.play(film.Key)
		if v.Session.Start != 72 {
			t.Errorf("%s: starts at %v, was left at 72", ext, v.Session.Start)
		}
		if v.Session.Choice == nil || v.Session.Choice.Text != "fr" {
			t.Errorf("%s: the subtitles are forgotten: %+v", ext, v.Session.Choice)
		}
		sofa.toFirst(v)
		sofa.stop(v.Session.ID)
		sam.stop(p.Session.ID)
	}

	// A show plays what comes next.
	show := h.cat.shows(t, 1)[0]
	p := sam.play(show.Key)
	sam.toFirst(p)
	if p.Session.Kind != "episode" || p.Session.Next == nil || p.Session.Next.Play == nil {
		t.Errorf("episode %+v", p.Session)
	}
	sam.stop(p.Session.ID)

	h.until(15*time.Second, "the provider to be let go", func() bool { return len(h.panel.Active()) == 0 })
	h.noTwo()
	h.noSecrets("the log", []byte(h.log.String()))
	var log api.LineLog
	h.until(5*time.Second, "the house log", func() bool {
		sam.do(http.MethodGet, "/api/line/log", nil, &log, http.StatusOK)
		return len(log.Entries) > 0 && log.Entries[0].Until != 0
	})
	if len(log.Entries) < 5 || log.Entries[0].Who != "Sam" || log.Entries[0].Until == 0 {
		t.Errorf("the house log %+v", log)
	}
}

func TestCatchUp(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	sam := h.signIn("Desk", h.sam)
	ch := h.cat.plain(t, 1, func(c model.Channel) bool {
		return c.Catchup > 0 && len(h.cat.Programs(c.Key, time.Now().Add(-5*time.Hour), time.Now().Add(-time.Hour))) > 2
	})[0]
	pr := h.cat.Programs(ch.Key, time.Now().Add(-4*time.Hour), time.Now().Add(-time.Hour))[0]
	start := pr.Start + 130 // in the middle of a minute, two minutes in
	p := sam.play(ch.Key, from(start))
	s := p.Session
	if s.Kind != "catchup" || s.Next == nil || s.Next.Play.Start != pr.Stop || s.Credits == 0 {
		t.Errorf("session %+v, next %+v", s, s.Next)
	}
	v := sam.open(p)
	b, err := v.first(context.Background())
	if err != nil || len(b) == 0 {
		t.Fatal(err)
	}
	text, _, err := sam.get(context.Background(), s.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	var offset float64
	var first time.Time
	for line := range strings.Lines(string(text)) {
		if x, ok := strings.CutPrefix(line, "#EXT-X-START:TIME-OFFSET="); ok {
			num, _, _ := strings.Cut(strings.TrimSpace(x), ",")
			d, err := time.ParseDuration(num + "s")
			if err != nil {
				t.Fatal(err)
			}
			offset = d.Seconds()
		}
		if x, ok := strings.CutPrefix(line, "#EXT-X-PROGRAM-DATE-TIME:"); ok && first.IsZero() {
			first, err = time.Parse(time.RFC3339, strings.TrimSpace(x))
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	if d := first.Add(time.Duration(offset * float64(time.Second))).Sub(time.Unix(start, 0)); d > 100*time.Millisecond || d < -time.Minute { // early only on a machine too busy to be exact
		t.Errorf("starts %v from the moment that was asked for", d)
	}
	// Seeking to a part that is not here yet opens the archive there.
	var later api.Session
	sam.do(http.MethodPost, "/api/play/"+s.ID+"/seek", api.SeekRequest{Start: pr.Stop - 100}, &later, http.StatusOK)
	sam.toFirst(pressed{at: time.Now(), Session: later})
	if later.Kind != "catchup" || later.ID == s.ID {
		t.Errorf("seek %+v", later)
	}
	began := time.Now()
	h.until(120*time.Second, "the rest to come in", func() bool {
		v := sam.open(pressed{Session: later})
		return v.reload(context.Background()) == nil && v.ended
	})
	t.Logf("the last 100 s of the program came in within %v", time.Since(began).Round(time.Second))
	// Then the line is free although it still plays.
	h.until(5*time.Second, "the line to come free", func() bool { return len(h.panel.Active()) == 0 })
	if r := sam.beat(later.ID, api.Beat{Pos: float64(pr.Stop - 80), State: "playing", Played: 5}); !r.OK {
		t.Error("the session ended with the download")
	}
	h.noTwo()
}

// docs/LINE.md rule 5 against an engine that ends the TV user's streams the way
// Dispatcharr does. deploy/dispatcharr-lab proves the same on the real one.
func TestTheTVIsNeverLeftHanging(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	sam := h.signIn("Desk", h.sam)
	ch := h.cat.plain(t, 3, nil)
	film := h.cat.films(t, 1, "mkv")[0]
	for _, c := range []struct {
		name string
		mine string
		tv   string
	}{
		{"live", ch[0].Key, h.address(ch[1].Variants[0].Source, "ts")},
		{"film coming in", film.Key, h.address(ch[1].Variants[0].Source, "ts")},
		{"it wants a film", ch[0].Key, h.address(film.Copies[0].Source, film.Copies[0].Ext)},
	} {
		h.panel.Reset()
		// So that the film the TV wants does not end while we watch it.
		if err := h.panel.SetFault(string(film.Copies[0].Source), panel.Fault{Mode: "slow", Rate: 400_000}); err != nil {
			t.Fatal(err)
		}
		p := sam.play(c.mine)
		sam.toFirst(p)
		before := len(heard[api.Stopped](sam, "stopped"))
		tv := h.tv(c.tv)
		h.until(8*time.Second, "the TV's picture", func() bool { first, _, _, _ := tv.state(); return first > 0 })
		if first, _, _, _ := tv.state(); first > 5*time.Second {
			t.Errorf("%s: the TV waited %v", c.name, first)
		}
		if c.mine != film.Key { // a film goes on from what is here
			h.until(3*time.Second, "the screen to be told", func() bool { return len(heard[api.Stopped](sam, "stopped")) > before })
			st := heard[api.Stopped](sam, "stopped")[before]
			if !strings.HasPrefix(st.Title, "The TV switched to ") || len(st.Options) == 0 || st.Options[len(st.Options)-1].Label != "Switch back" {
				t.Errorf("%s: told %+v", c.name, st)
			}
		}
		time.Sleep(8 * time.Second) // longer than we would wait before opening again
		if _, _, cuts, on := tv.state(); cuts != 0 || !on {
			t.Errorf("%s: the TV lost it again, %d times\n%s", c.name, cuts, h.story())
		}
		tv.off()
		sam.stop(p.Session.ID)
		h.until(10*time.Second, "the line to come free", func() bool { return len(h.panel.Active()) == 0 })
		h.noTwo()
	}
}

// Taking the line back from the TV holds, however often its app tries to return, and
// joining it leaves both with a picture.
func TestTakingItFromTheTV(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	sam := h.signIn("Desk", h.sam)
	ch := h.cat.plain(t, 3, nil)
	tv := h.tv(h.address(ch[0].Variants[0].Source, "ts"))
	h.until(8*time.Second, "the TV", func() bool { _, _, _, on := tv.state(); return on })
	j := sam.play(ch[0].Key)
	sam.toFirst(j)
	time.Sleep(3 * time.Second)
	if _, _, cuts, on := tv.state(); cuts != 0 || !on || !j.Session.Joined && len(j.Session.With) == 0 {
		t.Errorf("joining cost the TV its picture: %d cuts, session %+v", cuts, j.Session.With)
	}

	c := sam.sheet(ch[1].Key)
	if c.Title != "The TV is watching "+ch[0].Name || c.ID == "" {
		t.Errorf("sheet %q %q", c.Title, c.ID)
	}
	p := sam.play(ch[1].Key, choose("switch"))
	sam.toFirst(p)
	end := time.Now().Add(15 * time.Second)
	for time.Now().Before(end) {
		if !sam.beat(p.Session.ID, api.Beat{Pos: float64(time.Now().Unix()), State: "playing", Played: 1}).OK {
			t.Fatalf("the TV's app took it back\n%s", h.story())
		}
		time.Sleep(time.Second)
	}
	if _, tries, _, on := tv.state(); on || tries < 3 {
		t.Errorf("the TV: on %v after %d tries", on, tries)
	}
	// And when Sam is done, the TV gets its channel back by itself.
	sam.stop(p.Session.ID)
	h.until(25*time.Second, "the TV to come back", func() bool { _, _, _, on := tv.state(); return on })
	h.noTwo()
}

// Without the TV's login nothing is opened in its name, and what is fetched for later
// waits for the hours the household set.
func TestWithoutTheTVsLogin(t *testing.T) {
	t.Parallel()
	h := newHouse(t, func(s *setting) { s.noTV = true })
	sam := h.signIn("Desk", h.sam)
	var set api.House
	sam.do(http.MethodGet, "/api/house", nil, &set, http.StatusOK)
	hour := time.Now().Hour()
	set.FetchFrom, set.FetchTo = (hour+2)%24, (hour+3)%24
	sam.do(http.MethodPut, "/api/house", set, &set, http.StatusOK)

	p := sam.play(h.cat.plain(t, 1, nil)[0].Key)
	sam.toFirst(p)
	if a := h.panel.Active(); len(a) != 1 || a[0].Account != sourceUser {
		t.Errorf("open: %+v", a)
	}
	sam.stop(p.Session.ID)
	h.until(15*time.Second, "the line to come free", func() bool { return len(h.panel.Active()) == 0 })

	film := h.cat.films(t, 1, "mp4")[0]
	var st model.FilmStatus
	sam.do(http.MethodPost, "/api/titles/"+film.Key+"/fetch", struct{}{}, &st, http.StatusOK)
	time.Sleep(3 * time.Second)
	if n := len(h.panel.Active()); n != 0 || h.p.FilmStatus(film.Copies[0].Source).Have != 0 {
		t.Error("fetched outside its hours")
	}
	if !h.p.FilmStatus(film.Copies[0].Source).Queued {
		t.Error("it does not say that it waits")
	}
	sam.do(http.MethodDelete, "/api/titles/"+film.Key+"/fetch", struct{}{}, nil, http.StatusNoContent)
	if h.p.FilmStatus(film.Copies[0].Source).Queued {
		t.Error("it is still asked for after somebody thought better of it")
	}
	sam.do(http.MethodPost, "/api/titles/"+film.Key+"/fetch", struct{}{}, &st, http.StatusOK)
	set.FetchFrom, set.FetchTo = hour, (hour+2)%24 // the next hour may begin while it comes in
	sam.do(http.MethodPut, "/api/house", set, nil, http.StatusOK)
	h.until(40*time.Second, "the film to come in", func() bool { return h.p.FilmStatus(film.Copies[0].Source).Complete })
	h.noTwo()
}

// The settings page: what is typed is tried, passwords go in and never come out, and
// taking the TV's login away works at once.
// A screen that was removed, or signed out, takes its picture with it: otherwise it
// could go on fetching media with the address it has and hold the line.
func TestARemovedScreenStopsPlaying(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	sam, mila := h.signIn("Desk", h.sam), h.signIn("Guest tablet", h.sam)
	channel := h.cat.plain(t, 1, nil)[0].Key
	for name, end := range map[string]func(screen string){
		"removed":    func(screen string) { sam.do(http.MethodDelete, "/api/screens/"+screen, struct{}{}, nil, http.StatusOK) },
		"signed out": func(string) { mila.do(http.MethodPost, "/api/signout", struct{}{}, nil, http.StatusNoContent) },
	} {
		p := mila.play(channel)
		if _, _, err := mila.get(t.Context(), p.Session.URL, ""); err != nil {
			t.Fatalf("%s: before: %v", name, err)
		}
		var screens []api.Screen
		mila.do(http.MethodGet, "/api/screens", nil, &screens, http.StatusOK)
		end(screens[slices.IndexFunc(screens, func(s api.Screen) bool { return s.This })].ID)
		if _, _, err := mila.get(t.Context(), p.Session.URL, ""); !errors.Is(err, errGone) {
			t.Errorf("%s: its media still answers: %v", name, err)
		}
		mila = h.signIn("Guest tablet", h.sam)
	}
}

func TestSourceSettings(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	sam := h.signIn("Desk", h.sam)
	var set api.House
	sam.do(http.MethodGet, "/api/house", nil, &set, http.StatusOK)
	if s := set.Source; s.URL != h.where || s.Password != "" || s.AdminKey != "" || s.TVPassword != "" || !s.HasAdmin || !s.HasTV || s.TVProblem != "" {
		t.Errorf("source %+v", s)
	}
	var found api.Catalog
	sam.do(http.MethodPost, "/api/setup/test", set.Source, &found, http.StatusOK) // empty secrets mean the saved ones
	if found.Channels == 0 || found.Films == 0 || found.Shows == 0 || found.Problem != "" {
		t.Errorf("found %+v", found)
	}
	wrong := set.Source
	wrong.TVUsername, wrong.TVPassword = "nobody", "nothing"
	sam.do(http.MethodPost, "/api/setup/test", wrong, &found, http.StatusOK)
	if !strings.Contains(found.Problem, "no user") {
		t.Errorf("a wrong TV login: %+v", found)
	}
	wrong = set.Source
	wrong.Password = "wrong"
	if code, _, err := sam.call(http.MethodPost, "/api/setup/test", wrong, nil); err != nil || code != http.StatusBadGateway {
		t.Errorf("a wrong password: %d, %v", code, err)
	}
	set.Source.TVUsername, set.AwayKbps = "", 2500
	var now api.House
	sam.do(http.MethodPut, "/api/house", set, &now, http.StatusOK)
	if now.Source.HasTV || now.AwayKbps != 2500 || h.p.room.AsTV() != nil || h.p.house.Load().Source.URL != "" {
		t.Errorf("saved %+v", now)
	}
}

func TestProviderTrouble(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	sam := h.signIn("Desk", h.sam)
	ch := h.cat.plain(t, 1, func(c model.Channel) bool { return len(c.Variants) > 1 })[0]
	first := string(ch.Variants[0].Source)
	for _, c := range h.cat.plain(t, 9, nil)[4:6] { // the house has to know how quick this provider is
		p := sam.play(c.Key)
		sam.toFirst(p)
		sam.stop(p.Session.ID)
	}

	t.Run("no bytes", func(t *testing.T) {
		if err := h.panel.SetFault(first, panel.Fault{Mode: "stall"}); err != nil {
			t.Fatal(err)
		}
		p := sam.play(ch.Key)
		if d := sam.toFirst(p); d < 5*time.Second || d > 20*time.Second {
			t.Errorf("the next feed was on after %v", d)
		}
		if !slices.ContainsFunc(heard[api.Stage](sam, "stage"), func(s api.Stage) bool { return s.Say == "Trying the backup feed" }) {
			t.Error("nobody said that another feed is tried")
		}
		sam.stop(p.Session.ID)
	})
	t.Run("gone", func(t *testing.T) {
		if err := h.panel.SetFault("*", panel.Fault{Mode: "404"}); err != nil {
			t.Fatal(err)
		}
		if c := sam.sheet(h.cat.plain(t, 9, nil)[8].Key); !strings.HasSuffix(c.Title, "is temporarily unavailable.") {
			t.Errorf("sheet %+v", c)
		}
	})
	h.panel.Reset()
	t.Run("breaks off", func(t *testing.T) {
		two := h.cat.plain(t, 9, nil)[7]
		if err := h.panel.SetFault(string(two.Variants[0].Source), panel.Fault{Mode: "drop", After: 3 * time.Second, Times: 2}); err != nil {
			t.Fatal(err)
		}
		p := sam.play(two.Key)
		sam.toFirst(p)
		for range 24 {
			time.Sleep(time.Second)
			if !sam.beat(p.Session.ID, api.Beat{Pos: float64(time.Now().Unix()), State: "playing", Played: 1}).OK {
				t.Fatalf("the session ended\n%s\n%s", h.story(), h.tail())
			}
		}
		if a := h.panel.Active(); len(a) != 1 {
			t.Errorf("it did not come back: %+v\n%s", a, h.story())
		}
		sam.stop(p.Session.ID)
	})
	t.Run("a screen that cannot decode", func(t *testing.T) {
		two := h.cat.plain(t, 9, nil)[6]
		p := sam.play(two.Key, func(r *api.PlayRequest) { r.Safe = true })
		sam.toFirst(p)
		v, w := sam.play(two.Key), h.signIn("Bedroom", h.sam)
		u := w.play(two.Key)
		path := func(s *screen, p pressed) string {
			l := s.beat(p.Session.ID, api.Beat{Pos: float64(time.Now().Unix()), State: "playing"}).Live
			if l == nil || l.Comes == nil {
				return ""
			}
			return l.Comes.Path
		}
		h.until(20*time.Second, "a converted picture", func() bool { return strings.HasPrefix(path(sam, v), "converted") })
		h.until(20*time.Second, "one that is not", func() bool { return path(w, u) != "" })
		if got := path(w, u); got != "as is" {
			t.Errorf("the trouble of one screen changes what another gets: %q", got)
		}
		w.stop(u.Session.ID)
		sam.stop(v.Session.ID)
	})
	h.until(15*time.Second, "the line to come free", func() bool { return len(h.panel.Active()) == 0 })
	h.noTwo()
}

// A child hears nothing about what they may not watch.
func TestWhatAChildHears(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	sam, mila := h.signIn("Desk", h.sam), h.signIn("Kitchen iPad", h.mila)
	mayMila := func(c model.Channel) bool { return h.app.Catalog.Playable().Allowed(h.mila.ID, c.Key) }
	ch := slices.Concat(h.cat.plain(t, 1, func(c model.Channel) bool { return !mayMila(c) }), h.cat.plain(t, 1, mayMila))
	p := sam.play(ch[0].Key)
	sam.toFirst(p)
	h.until(5*time.Second, "the lamp", func() bool {
		l := heard[api.Line](mila, "line")
		return l[len(l)-1].State == "busy"
	})
	for _, l := range heard[api.Line](mila, "line") {
		if l.Card != nil || l.Join != nil || l.CanStop || strings.Contains(l.Say, ch[0].Name) {
			t.Errorf("the lamp tells a child %+v", l)
		}
	}
	c := mila.sheet(ch[1].Key)
	if strings.Contains(c.Title+c.Body, ch[0].Name) || slices.ContainsFunc(c.Options, func(o api.ConflictOption) bool { return o.ID == "join" || o.Stops }) {
		t.Errorf("the sheet tells a child %+v", c)
	}
	if code, _, err := mila.call(http.MethodPost, "/api/play", api.PlayRequest{Target: api.Target{Key: ch[0].Key}}, nil); err != nil || code != http.StatusForbidden {
		t.Errorf("a child plays it: %d, %v", code, err)
	}
	if code, _, _ := mila.call(http.MethodPost, "/api/line/stop", api.LineStop{}, nil); code != http.StatusForbidden {
		t.Errorf("a child stops the line: %d", code)
	}
	// An adult stops it, but only what they were shown.
	var line api.Line
	sam.do(http.MethodGet, "/api/line", nil, &line, http.StatusOK)
	sam.do(http.MethodPost, "/api/line/stop", api.LineStop{Holder: "somebody else"}, nil, http.StatusConflict)
	sam.do(http.MethodPost, "/api/line/stop", api.LineStop{Holder: line.Holder}, nil, http.StatusNoContent)
	h.until(5*time.Second, "the screen to be told", func() bool { return len(heard[api.Stopped](sam, "stopped")) == 1 })
	h.noTwo()
}

// exact makes recordings end when they say, not minutes later as households like it.
func exact(s *screen) {
	s.do(http.MethodPut, "/api/house", map[string]int{"padStart": 0, "padStop": 0}, nil, http.StatusOK)
}

func TestRecordings(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	sam := h.signIn("Desk", h.sam)
	exact(sam)
	ch := h.cat.plain(t, 1, func(c model.Channel) bool { return c.Catchup == 0 })[0] // an archive would take its time to fill the beginning
	now := time.Now()
	var rec api.Recording
	sam.do(http.MethodPost, "/api/recordings", api.RecordRequest{Channel: ch.Key, Stop: now.Add(35 * time.Second).Unix(), Title: "The Lamp"}, &rec, http.StatusOK)
	list := func() api.Recording {
		var all []api.Recording
		sam.do(http.MethodGet, "/api/recordings", nil, &all, http.StatusOK)
		if len(all) != 1 {
			t.Fatalf("recordings %+v", all)
		}
		return all[0]
	}
	h.until(10*time.Second, "the recording to run", func() bool { return list().State == "recording" })
	h.until(30*time.Second, "something of it", func() bool { return list().Since > 0 })
	early := sam.play(rec.Card.Key, at(0)) // from the start, while it is being made
	sam.toFirst(early)
	sam.stop(early.Session.ID)
	h.until(60*time.Second, "the recording to be over", func() bool { s := list().State; return s == "done" || s == "partial" })
	h.until(15*time.Second, "the line to come free", func() bool { return len(h.panel.Active()) == 0 })
	if k, err := live.ReadKept(filepath.Join(h.dir, "media", "keep", "1")); err != nil || k.Bytes == 0 {
		t.Fatalf("it is not in the drawer: %+v, %v", k, err)
	}
	p := sam.play(rec.Card.Key)
	sam.toFirst(p)
	sam.stop(p.Session.ID)

	// What a change does not say stays as it is, the minutes in front and behind too.
	soon := api.Recording{}
	sam.do(http.MethodPost, "/api/recordings", api.RecordRequest{Channel: ch.Key, Start: now.Add(26 * time.Hour).Unix(), Stop: now.Add(27 * time.Hour).Unix(), Title: "Tomorrow", PadStart: new(7), PadStop: new(9)}, &soon, http.StatusOK)
	one := fmt.Sprintf("/api/recordings/%d", soon.ID)
	sam.do(http.MethodPut, one, api.RecordRequest{Channel: ch.Key, Must: true}, &soon, http.StatusOK)
	if soon.PadStart != 7 || soon.PadStop != 9 || !soon.Must {
		t.Errorf("after a change of something else: %+v", soon)
	}
	sam.do(http.MethodDelete, one, struct{}{}, nil, http.StatusNoContent)

	// A series is a rule, and rules can be listed and ended.
	pr := h.cat.Programs(ch.Key, now.Add(2*time.Hour), now.Add(12*time.Hour))
	if len(pr) > 0 {
		sam.do(http.MethodPost, "/api/recordings", api.RecordRequest{Channel: ch.Key, Start: pr[0].Start, Stop: pr[0].Stop, Title: pr[0].Title, Series: true, Must: true}, nil, http.StatusOK)
		var rules []api.Series
		sam.do(http.MethodGet, "/api/series", nil, &rules, http.StatusOK)
		if len(rules) != 1 || rules[0].Title != pr[0].Title || rules[0].Next == nil || rules[0].Name != ch.Name || !rules[0].Must {
			t.Fatalf("rules %+v", rules)
		}
		sam.do(http.MethodDelete, "/api/series/1", struct{}{}, nil, http.StatusNoContent)
	}
	sam.do(http.MethodDelete, "/api/recordings/1", struct{}{}, nil, http.StatusNoContent)
	left, err := os.ReadDir(filepath.Join(h.dir, "media", "keep"))
	if err != nil || len(left) != 0 {
		t.Errorf("left in the drawer: %v, %v", left, err)
	}
	h.noTwo()
}

// ---- T2: a place survives anything ----

// TestPlaceSurvivesKill plays in another process and kills that one without a warning.
func TestPlaceSurvivesKill(t *testing.T) {
	if dir := os.Getenv("TALLYLAMP_TEST_VICTIM"); dir != "" {
		h := newHouse(t, func(s *setting) { s.dir = dir })
		sam := h.signIn("Desk", h.sam)
		film := h.cat.films(t, 1, "mkv")[0]
		p := sam.play(film.Key)
		sam.beat(p.Session.ID, api.Beat{Pos: 90, State: "playing", Played: 1})
		time.Sleep(1200 * time.Millisecond)
		sam.beat(p.Session.ID, api.Beat{Pos: 95, State: "playing", Played: 5})
		sam.beat(p.Session.ID, api.Beat{Pos: 100, State: "playing", Played: 5})
		// One that was overtaken on the way must not move the place back.
		sam.do(http.MethodPost, "/api/play/"+p.Session.ID+"/beat", api.Beat{Seq: 2, Pos: 95, State: "playing"}, nil, http.StatusOK)
		if err := os.WriteFile(filepath.Join(dir, "ready"), []byte(film.Key), 0o600); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Minute)
		return
	}
	dir := t.TempDir()
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestPlaceSurvivesKill$")
	cmd.Env = append(os.Environ(), "TALLYLAMP_TEST_VICTIM="+dir)
	cmd.Dir, _ = os.Getwd()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var key string
	// The first time its provider makes every film, which takes a small machine more than a minute.
	for end := time.Now().Add(4 * time.Minute); key == ""; time.Sleep(50 * time.Millisecond) {
		if b, err := os.ReadFile(filepath.Join(dir, "ready")); err == nil {
			key = string(b)
		} else if time.Now().After(end) {
			_ = cmd.Process.Kill()
			t.Fatal("the other process never played")
		}
	}
	if err := cmd.Process.Kill(); err != nil { // SIGKILL
		t.Fatal(err)
	}
	_ = cmd.Wait() // it was killed, as it says
	h := newHouse(t, func(s *setting) { s.dir = dir })
	sam := h.signIn("Sofa", h.sam)
	if p := sam.play(key); p.Session.Start != 100 {
		t.Errorf("starts at %v, was at 100 when the server was killed", p.Session.Start)
	}
}

// The TV came on a moment before somebody here pressed play, sooner than anybody could
// see it: the sheet still names it, and nothing says the provider is down.
func TestTheTVCameOnAMomentAgo(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	sam := h.signIn("Desk", h.sam)
	ch := h.cat.plain(t, 2, nil)
	for range 3 {
		h.until(10*time.Second, "the line to be free", func() bool { return h.p.line.Status().State == model.LineFree })
		id, err := h.panel.Hold(string(ch[0].Variants[0].Source), "Living room TV", false, 0)
		if err != nil {
			t.Fatal(err)
		}
		if c := sam.sheet(ch[1].Key); !strings.Contains(c.Title, "is watching") {
			t.Errorf("sheet %q\n%s", c.Title, h.story())
		}
		h.panel.Release(id)
	}
	h.noTwo()
}
