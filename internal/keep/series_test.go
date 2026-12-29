package keep

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
)

const cc, plain = "c:arc", "c:abc" // a channel with an archive of two days, and one without

// show puts the late show on a channel, at an hour of an evening counted from the first of January
// 2000, a Saturday.
func late23(day, minute int, mod ...func(*model.Program)) model.Program {
	start := time.Date(2000, 1, day, 23, minute, 0, 0, time.UTC)
	p := model.Program{Start: start.Unix(), Stop: start.Add(45 * time.Minute).Unix(), Title: "The Late Lamp"}
	for _, m := range mod {
		m(&p)
	}
	return p
}

// other fills a stretch with something else.
func other(day, hour, hours int) model.Program {
	start := time.Date(2000, 1, day, hour, 0, 0, 0, time.UTC)
	return model.Program{Start: start.Unix(), Stop: start.Add(time.Duration(hours) * time.Hour).Unix(), Title: "A Film"}
}

func (d *den) wish(q api.SeriesRule) api.Series {
	d.t.Helper()
	s, err := d.k.AddSeries(d.t.Context(), sam, q, false)
	if err != nil {
		d.t.Fatal(err)
	}
	return s
}

func (d *den) series(id int64) api.Series {
	d.t.Helper()
	s, err := d.k.OneSeries(sam, id, false)
	if err != nil {
		d.t.Fatal(err)
	}
	return s
}

// until sleeps to an hour of January 2000. For more than a day the server is off, so that the test is
// over sooner.
func (d *den) until(day, hour, minute int) {
	d.t.Helper()
	left := time.Until(time.Date(2000, 1, day, hour, minute, 0, 0, time.UTC))
	if left < 0 {
		d.t.Fatalf("%d, %02d:%02d is over", day, hour, minute)
	}
	if left > 24*time.Hour {
		d.stop()
		d.care()
		time.Sleep(left - time.Hour)
		left = time.Hour
		d.care = d.line.Care()
		d.start()
	}
	time.Sleep(left)
}

// story is every recording as "3 23:00 done", soonest first.
func (d *den) story() (out []string) {
	all := d.k.List(sam)
	slices.SortFunc(all, func(a, b api.Recording) int { return int(a.Start - b.Start) })
	for _, r := range all {
		out = append(out, time.Unix(r.Start, 0).UTC().Format("2 15:04 ")+r.State)
	}
	return out
}

func (d *den) guided(ch string, ps ...model.Program) {
	d.guide.set(ch, ps...)
	d.k.GuideChanged(d.t.Context())
}

// TestAShowOnABreak: the wish is made while the show is away, waits three weeks through reruns, and is
// right on the night it comes back.
func TestAShowOnABreak(t *testing.T) {
	inDen(t, func(d *den) {
		d.guide.set(cc, other(1, 0, 60))
		s := d.wish(api.SeriesRule{Channel: cc, Title: "late lamp with ada park", Nights: []int{1}, At: "23:00", Keep: "last", KeepN: 10})
		if s.Say != "late lamp with ada park, Mondays around 11 PM on ARC, new episodes, keeps the latest 10." || s.Wait != "No upcoming recordings. The guide goes up to Monday." || len(s.Coming) != 0 || *s.Rule.PadStop != 10 {
			t.Errorf("%+v", s)
		}
		// Two weeks of reruns, seen from a guide that reaches half a day.
		for _, day := range []int{3, 10} {
			d.until(day, 13, 0)
			d.guided(cc, other(day, 12, 11), late23(day, 0, func(p *model.Program) { p.Aired = "1999-12-06" }), other(day, 23, 2))
			if s = d.series(s.ID); len(s.Coming) != 0 || len(s.LeftOut) != 1 || s.LeftOut[0].Why != "A repeat from December 6" {
				t.Errorf("on the %dth: %+v", day, s)
			}
		}
		d.until(17, 13, 0)
		d.guided(cc, other(17, 12, 11), late23(17, 0), late23(18, 0))
		if s = d.series(s.ID); len(s.Coming) != 1 || s.Wait != "" || s.Title != "The Late Lamp" || s.Coming[0].Plan == "" {
			t.Errorf("the day it is back: %+v", s)
		}
		d.until(18, 1, 0)
		if got := d.story(); !slices.Equal(got, []string{"17 23:00 done"}) {
			t.Errorf("%v", got)
		}
	})
}

// TestAnHourOfTheChosenNights: an hour of the chosen nights is recorded whatever the guide has there. What somebody took off stays off, and a new hour moves what is on the schedule.
func TestAnHourOfTheChosenNights(t *testing.T) {
	inDen(t, func(d *den) {
		d.guide.set(plain, other(1, 0, 24*12))
		wish := api.SeriesRule{Channel: plain, Title: "Early hour", At: "18:00", Minutes: 45, Nights: []int{1, 3}, Keep: "last", KeepN: 3, Names: []string{"Ada Park"}}
		s := d.wish(wish)
		if s.Say != "Early hour, Mondays and Wednesdays from 6 PM to 6:45 PM on ABC, keeps the latest 3." || s.Rule.Minutes != 45 || s.Rule.Every || len(s.Rule.Names) != 0 {
			t.Errorf("%+v", s)
		}
		if got := d.story(); !slices.Equal(got, []string{"3 18:00 scheduled", "5 18:00 scheduled"}) {
			t.Fatalf("%v", got)
		}
		if err := d.k.Remove(t.Context(), sam, s.Coming[0].ID, ""); err != nil {
			t.Fatal(err)
		}
		wish.At = "19:30"
		if _, err := d.k.EditSeries(t.Context(), sam, s.ID, wish, false); err != nil {
			t.Fatal(err)
		}
		if got := d.story(); !slices.Equal(got, []string{"5 19:30 scheduled"}) {
			t.Fatalf("moved, and one taken off: %v", got)
		}
		d.until(5, 12, 0)
		d.until(6, 1, 0)
		d.k.GuideChanged(t.Context())
		if got := d.story(); !slices.Equal(got, []string{"5 19:30 done", "10 19:30 scheduled", "12 19:30 scheduled"}) {
			t.Errorf("a week on: %v", got)
		}
		for _, q := range []api.SeriesRule{{Channel: plain, Title: "x", Minutes: 30}, {Channel: plain, Title: "x", At: "18:00", Minutes: -1}, {Channel: plain, Title: "x", At: "18:00", Minutes: 13 * 60}} {
			if _, err := d.k.TrySeries(sam, q, false); err == nil {
				t.Errorf("took %+v", q)
			}
		}
	})
}

// TestAnHourThatHasBegun: made in the middle of its hour it begins at once.
func TestAnHourThatHasBegun(t *testing.T) {
	inDen(t, func(d *den) {
		d.guide.set(plain, other(1, 0, 48))
		d.until(1, 18, 10)
		if s := d.wish(api.SeriesRule{Channel: plain, Title: "Early hour", At: "18:00", Minutes: 45}); len(s.Coming) == 0 || s.Coming[0].Start != time.Date(2000, 1, 1, 18, 0, 0, 0, time.UTC).Unix() {
			t.Errorf("%+v", s.Coming)
		}
	})
}

// TestTheGuideShrinksAndGrows: what is on the schedule stays while the guide is silent about it, follows
// when it is moved, and goes when the guide says that something else is on.
func TestTheGuideShrinksAndGrows(t *testing.T) {
	inDen(t, func(d *den) {
		tag := func(p *model.Program) { p.Code, p.Sub, p.Desc = "S5 E9", "Ada Park", "A diver visits." }
		tonight := other(1, 20, 6)
		d.guide.set(plain, tonight, late23(2, 0), late23(3, 0, tag), late23(4, 0))
		s := d.wish(api.SeriesRule{Channel: plain, Title: "The Late Lamp", At: "23:00"})
		all := []string{"2 23:00 scheduled", "3 23:00 scheduled", "4 23:00 scheduled"}
		if got := d.story(); !slices.Equal(got, all) {
			t.Fatalf("%v", got)
		}
		ids := func() (out []int64) {
			for _, r := range d.series(s.ID).Coming {
				out = append(out, r.ID)
			}
			return out
		}
		first := ids()
		for name, ps := range map[string][]model.Program{
			"half a day": {other(1, 0, 12)}, "nothing but tonight": nil, "all of it again": {late23(2, 0), late23(3, 0), late23(4, 0)},
		} {
			if d.guided(plain, append(ps, tonight)...); !slices.Equal(d.story(), all) || !slices.Equal(ids(), first) {
				t.Errorf("%s: %v", name, d.story())
			}
		}
		// The provider's own guide knows less than the one before it.
		if r := d.series(s.ID).Coming[1]; r.Code != "S5 E9" || r.About != "A diver visits." || r.Card.Sub != "Ada Park" {
			t.Errorf("it forgot %+v", r)
		}
		d.guided(plain, tonight, late23(2, 35), late23(3, 0), other(4, 20, 6))
		if got := d.story(); !slices.Equal(got, []string{"2 23:35 scheduled", "3 23:00 scheduled"}) || !slices.Equal(ids(), first[:2]) {
			t.Errorf("one moved and one gone: %v", got)
		}
		// It is still not on at 23:36 because what is before it runs over, and in the end it is long.
		d.until(2, 23, 37)
		d.guided(plain, other(2, 22, 1), late23(2, 50), late23(3, 0))
		d.until(3, 0, 20)
		d.guided(plain, late23(2, 50, func(p *model.Program) { p.Stop += 1200 }), late23(3, 0))
		d.until(3, 2, 0)
		if got := d.story(); !slices.Equal(got, []string{"2 23:50 done", "3 23:00 scheduled"}) {
			t.Errorf("%v", got)
		}
		if p := d.reel.pins[first[0]]; !p.to.Equal(time.Date(2000, 1, 3, 1, 5, 0, 0, time.UTC)) {
			t.Errorf("kept until %v, want its new end and ten minutes", p.to)
		}
	})
}

func TestTheNightAGuideIsMissing(t *testing.T) {
	inDen(t, func(d *den) {
		s := d.wish(api.SeriesRule{Channel: plain, Title: "The Late Lamp", Nights: []int{0}, At: "23:00"})
		if s.Wait != "No upcoming recordings. The guide has no listings for ABC. It records by time." {
			t.Error(s.Wait)
		}
		d.until(2, 21, 0)
		if r := d.series(s.ID); len(r.Coming) != 1 || r.Coming[0].Note != noteByClock {
			t.Fatalf("%+v", r)
		}
		// A guide after all, and it knows better.
		d.guided(plain, other(2, 20, 3), late23(2, 5))
		if r := d.series(s.ID); len(r.Coming) != 1 || r.Coming[0].Note != "" || r.Coming[0].Start != late23(2, 5).Start {
			t.Errorf("%+v", r.Coming)
		}
		d.until(3, 1, 0)
		if got := d.story(); !slices.Equal(got, []string{"2 23:05 done"}) {
			t.Errorf("%v", got)
		}
	})
}

func TestTwoSeriesAtOnce(t *testing.T) {
	inDen(t, func(d *den) {
		quiz := late23(1, 0, func(p *model.Program) { p.Title = "Quiz Night" })
		d.guide.set(cc, late23(1, 0))
		d.guide.set(plain, quiz)
		a := d.wish(api.SeriesRule{Channel: cc, Title: "The Late Lamp", At: "23:00"})
		b := d.wish(api.SeriesRule{Channel: plain, Title: "Quiz Night", At: "23:00"})
		// The one with an archive gives way, though it was first.
		// A screen shows that plan by the field, not by how the sentence begins.
		if r := d.series(a.ID).Coming[0]; r.Clash != "" || !r.Later || r.Plan != "Overlaps Quiz Night at 11:00 PM, so it is saved from catch-up later." {
			t.Errorf("%q %v %q", r.Clash, r.Later, r.Plan)
		}
		if r := d.series(b.ID).Coming[0]; r.Clash != "" || r.Later {
			t.Errorf("%q %v", r.Clash, r.Later)
		}
		d.until(1, 23, 30)
		if got := d.story(); !slices.Equal(got, []string{"1 23:00 waiting", "1 23:00 recording"}) && !slices.Equal(got, []string{"1 23:00 recording", "1 23:00 waiting"}) {
			t.Errorf("%v", got)
		}
		d.until(2, 1, 0)
		if got := d.story(); !slices.Equal(got, []string{"1 23:00 done", "1 23:00 done"}) {
			t.Errorf("%v", got)
		}
		if opens, fetches := d.reeled(); d.asked() != 0 || fetches != 1 || opens != 2 {
			t.Errorf("asked %d, opened %d, fetched %d", d.asked(), opens, fetches)
		}
	})
}

// takes is the TV wanting the line: the engine ends our stream and gives it to the TV.
func (d *den) takes(on bool) {
	if !on {
		d.tv.set()
		return
	}
	d.tv.set(model.ExternalUse{ID: "tv", Source: "live:ESPN", Channel: "c:espn", Client: "Living room TV", Sharable: true})
	d.reel.mu.Lock()
	cur := d.reel.cur
	d.reel.mu.Unlock()
	if cur != nil {
		cur.overOnce.Do(func() { close(cur.over) })
	}
}

func TestTheTVTakesTheLineInTheMiddle(t *testing.T) {
	for _, c := range []struct {
		name, channel string
		back          int // minutes past eleven the TV is done; 0 for hours later
		state         State
		note          string
		fetches       int
	}{
		{"and there is an archive", cc, 0, Done, "", 1},
		{"and lets go again: it goes on, and the hole is filled", cc, 25, Done, "", 1},
		{"and there is no archive", plain, 25, Partial, "Misses 16 minutes after 10 minutes. Living room TV was streaming.", 0},
		{"for good, and there is no archive", plain, 0, Partial, "Ends 35 minutes early. Living room TV was streaming.", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			inDen(t, func(d *den) {
				d.guide.set(c.channel, late23(1, 0))
				d.wish(api.SeriesRule{Channel: c.channel, Title: "The Late Lamp", At: "23:00"})
				d.until(1, 23, 10)
				id := d.k.List(sam)[0].ID
				d.expect(id, Recording, "")
				d.takes(true)
				time.Sleep(time.Minute)
				if c.channel == cc {
					d.expect(id, Waiting, "Living room TV is streaming. The rest is saved from catch-up later.")
				} else {
					d.expect(id, Waiting, "Waiting for Living room TV to finish")
				}
				if c.back != 0 {
					d.until(1, 23, c.back)
					d.takes(false)
					time.Sleep(time.Minute)
					d.expect(id, Recording, "")
				}
				d.until(2, 2, 0)
				if c.back == 0 && c.channel == cc {
					d.expect(id, Waiting, "Living room TV was streaming. The rest is saved from catch-up later.")
				}
				d.takes(false)
				time.Sleep(20 * time.Minute)
				d.expect(id, c.state, c.note)
				if _, n := d.reeled(); n != c.fetches || d.tv.stops != 0 {
					t.Errorf("fetched %d times, stopped the TV %d times", n, d.tv.stops)
				}
				kept, err := d.reel.Kept(t.Context(), id)
				if err != nil {
					t.Fatal(err)
				}
				if from, to, some := missing(d.store.recs[id], kept); c.state == Done && some {
					t.Errorf("missing %v to %v, the end that ran over included", from, to)
				}
			})
		})
	}
}

// TestAnArchiveThatHasNothing: it is asked a few times and then believed.
func TestAnArchiveThatHasNothing(t *testing.T) {
	inDen(t, func(d *den) {
		d.watch(mila, "c:espn")
		id := d.in(cc, 15*time.Minute, 30*time.Minute)
		time.Sleep(20 * time.Minute)
		d.reel.breakOff("live:ARC")
		d.reel.empty = true
		d.line.Watching("live:ESPN", nil)
		d.takes(true) // whoever had the line is gone
		d.takes(false)
		time.Sleep(3 * time.Hour)
		d.expect(id, Missed, noteNoHelp)
		if n, _ := d.reeled(); n > huntMost+2 {
			t.Errorf("asked %d times", n)
		}
	})
}

func TestADayTheServerWasOff(t *testing.T) {
	inDen(t, func(d *den) {
		d.guide.set(cc, late23(1, 0))
		d.wish(api.SeriesRule{Channel: cc, Title: "The Late Lamp", At: "23:00"})
		d.until(1, 20, 0)
		d.stop()
		d.until(2, 3, 0)
		d.start()
		time.Sleep(15 * time.Minute)
		if got := d.story(); !slices.Equal(got, []string{"1 23:00 done"}) {
			t.Errorf("%v", got)
		}
	})
}

func TestPeopleOverruleASeries(t *testing.T) {
	inDen(t, func(d *den) {
		again := func(p *model.Program) { p.Flags = model.FlagRepeat }
		d.guide.set(plain, late23(1, 0, again), late23(2, 0), late23(3, 0))
		s := d.wish(api.SeriesRule{Channel: plain, Title: "The Late Lamp", At: "23:00"})
		if len(s.LeftOut) != 1 || s.LeftOut[0].Why != "A repeat" {
			t.Fatalf("%+v", s.LeftOut)
		}
		r, err := d.k.Anyway(t.Context(), sam, s.ID, s.LeftOut[0].Start)
		if err != nil || r.Series != s.ID {
			t.Fatalf("%+v, %v", r, err)
		}
		if err := d.k.Remove(t.Context(), sam, s.Coming[0].ID, ""); err != nil {
			t.Fatal(err)
		}
		d.guided(plain, late23(1, 0, again), late23(2, 10), late23(3, 0))
		if got := d.story(); !slices.Equal(got, []string{"1 23:00 scheduled", "3 23:00 scheduled"}) {
			t.Errorf("%v", got)
		}
		s = d.series(s.ID)
		if len(s.LeftOut) != 1 || s.LeftOut[0].Why != noteTakenOff {
			t.Errorf("%+v", s.LeftOut)
		}
		// And back on again.
		if _, err := d.k.Anyway(t.Context(), sam, s.ID, s.LeftOut[0].Start); err != nil || len(d.series(s.ID).Coming) != 3 {
			t.Errorf("%v %v", d.story(), err)
		}
		// Changing the rule keeps what people asked for, and drops what it does not want any more.
		if s, err = d.k.EditSeries(t.Context(), sam, s.ID, api.SeriesRule{Channel: plain, Title: "The Late Lamp", Nights: []int{4}, At: "23:00"}, false); err != nil {
			t.Fatal(err)
		}
		if got := d.story(); !slices.Equal(got, []string{"1 23:00 scheduled", "2 23:10 scheduled"}) {
			t.Errorf("after changing the nights %v", got)
		}
		if _, err := d.k.AddSeries(t.Context(), sam, api.SeriesRule{Channel: plain, Title: "Late Lamp"}, false); err == nil {
			t.Error("the same show twice")
		}
		if err := d.k.RemoveRule(t.Context(), sam, s.ID, ""); err != nil || len(d.story()) != 0 {
			t.Errorf("after ending it %v %v", d.story(), err)
		}
	})
}

func TestWhatASeriesCannotBe(t *testing.T) {
	inDen(t, func(d *den) {
		ok := api.SeriesRule{Channel: plain, Title: "The Late Lamp"}
		for name, c := range map[string]struct {
			mod  func(*api.SeriesRule)
			want error
		}{
			"no name":     {func(q *api.SeriesRule) { q.Title = " ! " }, errNoTitle},
			"no channel":  {func(q *api.SeriesRule) { q.Channel = "c:nope" }, errChannel},
			"no day":      {func(q *api.SeriesRule) { q.Nights = []int{7} }, errNights},
			"no hour":     {func(q *api.SeriesRule) { q.At = "11 PM" }, errAnyTime},
			"keeps none":  {func(q *api.SeriesRule) { q.Keep = "last" }, errKeepWhat},
			"keeps what?": {func(q *api.SeriesRule) { q.Keep = "some" }, errKeepWhat},
		} {
			q := ok
			c.mod(&q)
			if _, err := d.k.TrySeries(sam, q, false); !errors.Is(err, c.want) {
				t.Errorf("%s: %v", name, err)
			}
		}
		d.guide.hidden = plain
		if _, err := d.k.TrySeries(mila, ok, false); !errors.Is(err, errKids) {
			t.Errorf("a kid and a hidden channel: %v", err)
		}
		if len(d.k.Rules()) != 0 {
			t.Error("trying made a series")
		}
	})
}

// TestHowLongEpisodesStay: nothing goes that somebody is watching, is in the middle of or has marked, and
// it is told what goes next.
func TestHowLongEpisodesStay(t *testing.T) {
	now := time.Date(2027, 1, 20, 12, 0, 0, 0, time.UTC)
	rec := func(id int64, daysAgo int, mod ...func(*Rec)) Rec {
		r := Rec{ID: id, Series: 1, State: Done, Start: now.AddDate(0, 0, -daysAgo)}
		for _, m := range mod {
			m(&r)
		}
		return r
	}
	held := func(r *Rec) { r.Held = true }
	saw := func(who string, id int64, daysAgo int) Viewing {
		return Viewing{Profile: who, ID: id, Seen: true, At: now.AddDate(0, 0, -daysAgo)}
	}
	began := func(who string, id int64, daysAgo int) Viewing {
		return Viewing{Profile: who, ID: id, Begun: true, At: now.AddDate(0, 0, -daysAgo)}
	}
	last2, after3 := Rule{ID: 1, Keep: KeepLast, KeepN: 2}, Rule{ID: 1, Keep: KeepWatched, KeepN: 3}
	all := []Rec{rec(1, 4), rec(2, 3), rec(3, 2), rec(4, 1), {ID: 5, Series: 2, State: Done, Start: now.AddDate(0, 0, -9)}, rec(6, -1, func(r *Rec) { r.State = Scheduled })}
	for _, c := range []struct {
		name string
		rule Rule
		recs []Rec
		seen []Viewing
		on   int64
		gone []int64
		say  map[int64]string
	}{
		{"all", Rule{ID: 1}, all, []Viewing{saw("sam", 1, 9)}, 0, nil, nil},
		{"the last two", last2, all, nil, 0, []int64{2, 1}, map[int64]string{3: "Deletes when the next one is saved"}},
		{"one of them is on", last2, all, nil, 1, []int64{2}, map[int64]string{1: "Deletes after watching", 3: "Deletes when the next one is saved"}},
		{"somebody is in the middle of one", last2, all, []Viewing{began("ada", 2, 3)}, 0, []int64{1}, map[int64]string{2: "Deletes after watching", 3: "Deletes when the next one is saved"}},
		{"and has been for weeks", last2, all, []Viewing{began("ada", 2, 20)}, 0, []int64{2, 1}, map[int64]string{3: "Deletes when the next one is saved"}},
		{"one is marked to stay", last2, []Rec{rec(1, 4, held), rec(2, 3), rec(3, 2), rec(4, 1)}, nil, 0, []int64{2}, map[int64]string{3: "Deletes when the next one is saved"}},
		{"fewer than that", last2, all[3:4], nil, 0, nil, nil},
		{"three days after it was watched", after3, all, []Viewing{saw("sam", 1, 4), saw("sam", 2, 3), saw("sam", 3, 2)}, 0, []int64{2, 1}, map[int64]string{3: "Deletes tomorrow"}},
		{"which is by everybody who follows it", after3, all, []Viewing{saw("sam", 1, 9), saw("sam", 2, 9), saw("ada", 2, 1), began("ada", 3, 1)}, 0, nil, map[int64]string{2: "Deletes on January 22"}},
		{"nobody has seen anything", after3, all, nil, 0, nil, nil},
		{"at once", Rule{ID: 1, Keep: KeepWatched}, all, []Viewing{saw("sam", 4, 0)}, 0, []int64{4}, nil},
	} {
		gone, will := c.rule.stays(c.recs, c.seen, now, func(id int64) bool { return id == c.on })
		if !slices.Equal(gone, c.gone) {
			t.Errorf("%s: %v go, want %v", c.name, gone, c.gone)
		}
		for id, s := range will {
			if got := s.say(now, time.UTC); got != c.say[id] {
				t.Errorf("%s: %d %q, want %q", c.name, id, got, c.say[id])
			}
		}
		if len(will) != len(c.say) {
			t.Errorf("%s: says %v", c.name, will)
		}
	}
}

func TestOldEpisodesGo(t *testing.T) {
	inDen(t, func(d *den) {
		for day := 1; day <= 4; day++ {
			d.guide.programs[plain] = append(d.guide.programs[plain], late23(day, 0))
		}
		s := d.wish(api.SeriesRule{Channel: plain, Title: "The Late Lamp", At: "23:00", Keep: "last", KeepN: 2})
		d.until(2, 0, 0)
		d.until(3, 0, 0)
		d.until(3, 12, 0)
		if got := d.k.List(sam); len(got) != 4 || got[2].Goes != "" || got[3].Goes != "Deletes when the next one is saved" {
			t.Errorf("%+v", got)
		}
		// When it cannot be told who has seen what, nothing goes.
		d.store.mu.Lock()
		d.store.blind = errors.New("the disk is unwell")
		d.store.mu.Unlock()
		d.until(4, 1, 0)
		if got := strings.Join(d.story(), ", "); strings.Count(got, "done") != 3 {
			t.Error(got)
		}
		d.store.mu.Lock()
		d.store.blind = nil
		d.store.mu.Unlock()
		time.Sleep(10 * time.Minute)
		if got := d.story(); !slices.Equal(got, []string{"2 23:00 done", "3 23:00 done", "4 23:00 scheduled"}) {
			t.Errorf("%v", got)
		}
		if _, ok := d.reel.pins[1]; ok && len(d.reel.pins) > 3 {
			t.Errorf("%d are still on the disk", len(d.reel.pins))
		}
		old := d.k.List(sam)[2]
		if r, err := d.k.Hold(t.Context(), sam, old.ID, true); err != nil || !r.Keep || r.Goes != "" {
			t.Errorf("%+v, %v", r, err)
		}
		d.until(4, 23, 0)
		d.until(5, 1, 0)
		if got := d.story(); !slices.Equal(got, []string{"2 23:00 done", "3 23:00 done", "4 23:00 done"}) {
			t.Errorf("%v", got)
		}
		if n := d.series(s.ID); n.Kept != 3 || n.Bytes == 0 {
			t.Errorf("%+v", n)
		}
	})
}

func TestBetweenEpisodes(t *testing.T) {
	inDen(t, func(d *den) {
		for day := 1; day <= 4; day++ {
			if _, err := d.k.put(t.Context(), Rec{Series: 1, Channel: plain, Title: "The Late Lamp", State: Done, Start: time.Date(2000, 1, day, 23, 0, 0, 0, time.UTC)}); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := d.k.put(t.Context(), Rec{Channel: plain, Title: "Quiz", State: Done, Start: time.Date(2000, 1, 2, 12, 0, 0, 0, time.UTC)}); err != nil {
			t.Fatal(err)
		}
		for _, c := range []struct {
			id         int64
			seen       []int64
			prev, next string
		}{
			{1, nil, "", "r:2"},
			{2, nil, "r:1", "r:3"},
			{2, []int64{3}, "r:1", "r:4"}, // the next one they have not seen
			{4, nil, "r:3", "r:3"},        // after the newest, the newest they have missed
			{4, []int64{3}, "r:3", "r:2"},
			{4, []int64{1, 2, 3}, "r:3", ""},
			{5, nil, "", ""},
		} {
			d.store.seen = nil
			for _, id := range c.seen {
				d.store.seen = append(d.store.seen, Viewing{Profile: "p1", ID: id, Seen: true}, Viewing{Profile: "p2", ID: 1, Seen: true})
			}
			if prev, next, err := d.k.Beside(t.Context(), "p1", c.id); err != nil || prev != c.prev || next != c.next {
				t.Errorf("around %d with %v seen: %q %q %v, want %q %q", c.id, c.seen, prev, next, err, c.prev, c.next)
			}
		}
	})
}

// TestEveryEpisodeOfWhatIsOn: said in the middle of a program, it is about the hour the program began.
func TestEveryEpisodeOfWhatIsOn(t *testing.T) {
	inDen(t, func(d *den) {
		d.guide.set(plain, late23(1, 0), late23(2, 0))
		d.until(1, 23, 0)
		stop := d.watch(sam, plain)
		d.until(1, 23, 20)
		r, err := d.k.Add(t.Context(), sam, api.RecordRequest{Channel: plain, Title: "The Late Lamp", Stop: late23(1, 0).Stop, FromReel: true, Series: true})
		if err != nil {
			t.Fatal(err)
		}
		if s := d.series(r.Series); s.Rule.At != "23:00" || *s.Rule.PadStop != 10 || len(s.Coming) != 2 {
			t.Errorf("%+v", s)
		}
		stop()
		d.until(2, 0, 10)
		if got := d.story(); len(got) != 2 || !strings.HasSuffix(got[0], " done") || got[1] != "2 23:00 scheduled" {
			t.Errorf("%v", got)
		}
	})
}

// What a series books is its programs' own, also one that was booked before that was noted; an hour by the clock is not,
// whatever the guide lists in it.
func TestWhatASeriesBooksIsTheProgram(t *testing.T) {
	inDen(t, func(d *den) {
		now := time.Now()
		show := model.Program{Title: "Jeopardy", Start: now.Add(time.Hour).Unix(), Stop: now.Add(2 * time.Hour).Unix()}
		d.guide.set("c:abc", show)
		d.wish(api.SeriesRule{Channel: "c:abc", Title: "Jeopardy"})
		d.wish(api.SeriesRule{Channel: "c:espn", Title: "Night hour", At: "03:00", Minutes: 60})
		check := func(when string) {
			t.Helper()
			synctest.Wait()
			list := d.k.List(sam)
			if len(list) < 2 {
				t.Fatalf("%s: %d recordings", when, len(list))
			}
			for _, r := range list {
				if r.OfProgram != (r.Channel == "c:abc") {
					t.Errorf("%s: %s on %s: of a program %v", when, r.Card.Title, r.Channel, r.OfProgram)
				}
			}
		}
		check("made")
		for _, r := range d.k.List(sam) {
			d.k.mark(d.t.Context(), r.ID, func(r *Rec) { r.OfProgram = false })
		}
		d.guided("c:abc", show)
		check("after the next guide")
	})
}

// What was booked by hand and goes by its channel keeps its hours: a rule by the clock, or one for a show that is called like
// the channel, moves it nowhere.
func TestARuleMovesNoBookingThatGoesByItsChannel(t *testing.T) {
	booked := func(d *den, day, hour int) int64 {
		at := time.Date(2000, 1, day, hour, 0, 0, 0, time.UTC)
		return d.in(plain, time.Until(at), 30*time.Minute, func(q *api.RecordRequest) { q.Title = "ABC" })
	}
	stays := func(d *den, id int64, day, hour int) {
		d.t.Helper()
		at := time.Date(2000, 1, day, hour, 0, 0, 0, time.UTC)
		if r, err := d.k.Recording(d.t.Context(), id); err != nil || r.Start != at.Unix() || r.Series != 0 {
			d.t.Errorf("booked for %s: %s, series %d (%v)", at, time.Unix(r.Start, 0).UTC(), r.Series, err)
		}
	}
	t.Run("an evening that the rule by the clock comes to only later", func(t *testing.T) {
		inDen(t, func(d *den) {
			d.wish(api.SeriesRule{Channel: plain, Title: "ABC", At: "21:00", Minutes: 30})
			id := booked(d, 11, 18)
			d.until(7, 0, 0)
			d.k.GuideChanged(t.Context())
			stays(d, id, 11, 18)
		})
	})
	t.Run("a show of that name", func(t *testing.T) {
		inDen(t, func(d *den) {
			start := time.Date(2000, 1, 1, 21, 0, 0, 0, time.UTC)
			id := booked(d, 1, 19)
			d.guide.set(plain, model.Program{Title: "ABC", Start: start.Unix(), Stop: start.Add(time.Hour).Unix()})
			d.wish(api.SeriesRule{Channel: plain, Title: "ABC"})
			stays(d, id, 1, 19)
		})
	})
}

// Two that nobody named follow one another only when they are of one hour: their name is the channel's and says no show.
func TestBetweenOnesThatGoByTheirChannel(t *testing.T) {
	inDen(t, func(d *den) {
		for day, hour := range []int{23, 19, 23} {
			at := time.Date(2000, 1, day+1, hour, 0, 0, 0, time.UTC)
			if _, err := d.k.put(t.Context(), Rec{Channel: plain, Title: "ABC", State: Done, Start: at}); err != nil {
				t.Fatal(err)
			}
		}
		for id, want := range map[int64]string{1: " r:3", 2: " ", 3: "r:1 r:1"} {
			if prev, next, err := d.k.Beside(t.Context(), "p1", id); err != nil || prev+" "+next != want {
				t.Errorf("around %d: %q %q %v, want %q", id, prev, next, err, want)
			}
		}
	})
}

// A locked one says nothing by any clock: the sentences an app writes its own times into go with the others.
func TestALockedOneHasNoTimedSentences(t *testing.T) {
	r := veiled(api.Recording{Clash: "Overlaps A", ClashTimed: "Overlaps A", PlanTimed: "A has priority.", NoteTimed: "Overlaps A"})
	if got := r.ClashTimed + r.PlanTimed + r.NoteTimed; got != "" {
		t.Errorf("%q", got)
	}
}
