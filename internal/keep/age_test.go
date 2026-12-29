package keep

import (
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/catalog"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/play"
)

// done records an hour of a channel that begins in a minute, and lets it finish.
func (d *den) done(ch string, day int) int64 {
	d.t.Helper()
	id := d.in(ch, time.Minute, time.Hour)
	d.until(day, time.Now().UTC().Hour()+2, 0)
	d.expect(id, Done, "")
	return id
}

func (d *den) there(id int64) bool {
	synctest.Wait()
	_, err := d.k.Recording(d.t.Context(), id)
	return err == nil
}

func (d *den) tidied() {
	d.k.Reconsider(d.t.Context())
	synctest.Wait()
}

func (d *den) goAfter(id int64, days int) api.Recording {
	d.t.Helper()
	r, err := d.k.GoAfter(d.t.Context(), sam, id, days)
	if err != nil {
		d.t.Fatal(err)
	}
	return r
}

// A single recording goes by itself only when somebody chose that, after its days; never one that
// somebody is in the middle of, marked to keep, or has on a screen.
func TestSingleRecordingsGoByThemselves(t *testing.T) {
	inDen(t, func(d *den) {
		forever, going, begun, held, seen, on := d.done("c:abc", 1), d.done("c:abc", 1), d.done("c:abc", 1), d.done("c:abc", 1), d.done("c:abc", 1), d.done("c:abc", 1)
		d.until(3, 12, 0)
		d.tidied()
		for _, id := range []int64{forever, going, begun, held, seen, on} {
			if !d.there(id) {
				t.Fatalf("%d went and nobody chose that", id)
			}
		}
		for _, id := range []int64{going, begun, held, seen, on} {
			if r := d.goAfter(id, 3); r.Goes != "Deletes on January 6" || r.GoAfter != 3 {
				t.Errorf("%d: %q %d", id, r.Goes, r.GoAfter)
			}
		}
		if _, err := d.k.Hold(d.t.Context(), sam, held, true); err != nil {
			t.Fatal(err)
		}
		d.store.mu.Lock()
		d.store.seen = []Viewing{{Profile: "p1", ID: begun, Begun: true, At: time.Date(2000, 1, 3, 0, 0, 0, 0, time.UTC)},
			{Profile: "p1", ID: seen, Seen: true, At: time.Date(2000, 1, 6, 20, 0, 0, 0, time.UTC)}}
		d.store.mu.Unlock()
		d.people.mu.Lock()
		d.people.on = keyOf(on)
		d.people.mu.Unlock()
		d.until(5, 12, 0) // two days after the choice: not yet
		d.tidied()
		if !d.there(going) {
			t.Fatal("gone too soon")
		}
		d.until(6, 21, 0)
		d.tidied()
		if d.there(going) {
			t.Error("it should have gone")
		}
		for name, id := range map[string]int64{"not chosen": forever, "in the middle of it": begun, "marked to keep": held, "just watched": seen, "on a screen": on} {
			if !d.there(id) {
				t.Errorf("%s: it went", name)
			}
		}
		if r, _ := d.k.one(sam, begun); r.Goes != "Deletes after watching" {
			t.Errorf("the one in the middle says %q", r.Goes)
		}
		if r, _ := d.k.one(sam, held); r.Goes != "" {
			t.Errorf("the kept one says %q", r.Goes)
		}
		d.until(7, 21, 0) // a day after it was watched
		d.tidied()
		if d.there(seen) {
			t.Error("watched a day ago and past its days: it should have gone")
		}
		// For good.
		d.goAfter(on, -1)
		d.people.mu.Lock()
		d.people.on = ""
		d.people.mu.Unlock()
		d.tidied()
		if !d.there(on) {
			t.Error("kept for good, and it went")
		}
		for _, days := range []int{-2, 5000} {
			if _, err := d.k.GoAfter(d.t.Context(), sam, forever, days); !errors.Is(err, errDays) {
				t.Errorf("%d days: %v", days, err)
			}
		}
	})
}

// The house's choice counts from when it was made, is the choice of every recording without one of its
// own, and never touches what a series governs. When it cannot be told who watched what, all stays.
func TestTheHouseLetsSingleRecordingsGo(t *testing.T) {
	inDen(t, func(d *den) {
		old, own := d.done("c:abc", 1), d.done("c:abc", 1)
		d.goAfter(own, -1)
		d.until(20, 12, 0)
		days, since := 7, time.Now()
		// The recorder is started anew to be told: a running one is not changed under its feet.
		d.age = func() (int, time.Time) { return days, since }
		d.stop()
		d.start()
		d.tidied()
		if r, _ := d.k.one(sam, old); !d.there(old) || r.Goes != "Deletes on January 27" {
			t.Fatalf("an old one the moment it was chosen: %q", r.Goes)
		}
		d.guide.set("c:abc", late23(21, 0))
		s := d.wish(api.SeriesRule{Channel: "c:abc", Title: "The Late Lamp", At: "23:00"})
		d.until(21, 12, 0) // the server is on again well before the program
		d.until(21, 23, 30)
		d.until(22, 1, 0)
		episode := s.Coming[0].ID
		d.expect(episode, Done, "")
		if _, err := d.k.GoAfter(d.t.Context(), sam, episode, 3); !errors.Is(err, errGoverned) {
			t.Errorf("days for an episode of a series: %v", err)
		}
		told := d.age
		d.age = nil // the recorder that starts after these days off has not been told yet
		d.until(31, 12, 0)
		d.store.mu.Lock()
		d.store.blind = errors.New("cannot say")
		d.store.mu.Unlock()
		d.age = told
		d.stop()
		d.start()
		d.tidied()
		if !d.there(old) {
			t.Fatal("deleted without knowing who watched it")
		}
		d.store.mu.Lock()
		d.store.blind = nil
		d.store.mu.Unlock()
		d.tidied()
		if d.there(old) || !d.there(own) || !d.there(episode) {
			t.Errorf("old %v, kept for good %v, series %v", d.there(old), d.there(own), d.there(episode))
		}
	})
}

func TestReturningToHouseDaysStartsToday(t *testing.T) {
	inDen(t, func(d *den) {
		id := d.done("c:abc", 1)
		d.goAfter(id, neverGoes)
		since := time.Now()
		d.age = func() (int, time.Time) { return 2, since }
		d.until(5, 12, 0)
		if r := d.goAfter(id, asTheHouse); !d.there(id) || r.Goes != "Deletes on January 7" {
			t.Errorf("returning to the house's two days: %+v", r)
		}
		d.until(7, 13, 0)
		d.tidied()
		if d.there(id) {
			t.Error("still here after the two days")
		}
	})
}

func TestClockJumpDoesNotExpireASingleRecording(t *testing.T) {
	inDen(t, func(d *den) {
		id := d.done("c:abc", 1)
		d.goAfter(id, 1)
		// The wall clock jumps ahead two days without two days having passed.
		d.k.tidy(d.t.Context(), time.Now().AddDate(0, 0, 2))
		if !d.there(id) {
			t.Error("the clock jump deleted the recording")
		}
	})
}

type whileChecking struct {
	People
	hold func()
}

func (p whileChecking) Watches(key string) bool {
	p.hold()
	return p.People.Watches(key)
}

// A second screen marks it to keep after the sweep read the list and before it starts deleting.
func TestHoldDuringSingleRecordingCleanup(t *testing.T) {
	inDen(t, func(d *den) {
		id := d.done("c:abc", 1)
		d.goAfter(id, 1)
		d.stop()
		time.Sleep(25 * time.Hour)
		d.k.Meet(whileChecking{d.people, func() {
			if _, err := d.k.Hold(d.t.Context(), sam, id, true); err != nil {
				t.Error(err)
			}
		}})
		d.tidied()
		if !d.there(id) {
			t.Error("a successful keep was ignored")
		}
	})
}

// A recording of a locked channel is changed with its PIN, like everything else about it.
func TestGoAfterAsksForThePIN(t *testing.T) {
	inDen(t, func(d *den) {
		id := d.done("c:abc", 1)
		d.guide.mu.Lock()
		d.guide.locked = "c:abc"
		d.guide.mu.Unlock()
		shut := sam
		shut.Shut = true
		var p *play.Problem
		if _, err := d.k.GoAfter(d.t.Context(), shut, id, 3); !errors.As(err, &p) || p.Code != "locked" {
			t.Errorf("%v", err)
		}
	})
}

// TestByTheClock: an hour of the chosen nights is recorded whatever the guide has there. What somebody took
// off stays off, and a new hour moves what is on the schedule.
func TestByTheClock(t *testing.T) {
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
		// An app that knows nothing of rules by the clock changes what is kept: it stays one.
		older := wish
		older.Minutes, older.Keep, older.KeepN = 0, "", 0
		changed, err := d.k.EditSeries(t.Context(), sam, s.ID, older, false)
		if err != nil || changed.Rule.Minutes != 45 || changed.Rule.Keep != "" {
			t.Fatalf("an older app: %+v %v", changed.Rule, err)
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

// Two hours of one channel under one name are two rules, a rule by a show of that name is another, and
// what the guide calls the same name does not stretch the hour.
func TestTwoRulesByTheClockAndOneByAShow(t *testing.T) {
	inDen(t, func(d *den) {
		long := late23(2, 0)
		long.Stop += 3600
		d.guide.set(plain, long)
		early := d.wish(api.SeriesRule{Channel: plain, Title: "The Late Lamp", At: "07:00", Minutes: 30})
		late := d.wish(api.SeriesRule{Channel: plain, Title: "The Late Lamp", At: "23:00", Minutes: 30})
		show := d.wish(api.SeriesRule{Channel: plain, Title: "The Late Lamp", At: "23:00"})
		if early.ID == late.ID || late.ID == show.ID {
			t.Fatalf("%d %d %d", early.ID, late.ID, show.ID)
		}
		if _, err := d.k.AddSeries(t.Context(), sam, api.SeriesRule{Channel: plain, Title: "Another name", At: "23:00", Minutes: 60}, false); err == nil {
			t.Error("the same hour of the same nights twice")
		}
		d.until(2, 23, 10)
		for _, r := range d.series(late.ID).Coming {
			if r.State == string(Recording) && r.Stop-r.Start != 30*60 {
				t.Errorf("the guide stretched the hour: %d", r.Stop-r.Start)
			}
		}
	})
}

// Nights are evenings and hours are the household's clock: over midnight, and on both sides of a change to
// summer time.
func TestTheClockOverMidnightAndSummerTime(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip("no time zones here")
	}
	said := func(r Rule, from time.Time) (out []string) {
		for _, x := range r.daily(nil, from, ny)[:3] {
			out = append(out, time.Unix(x.p.Start, 0).In(ny).Format("Mon 2 15:04 MST")+" to "+time.Unix(x.p.Stop, 0).In(ny).Format("15:04"))
		}
		return out
	}
	// Saturday March 7 2026; the clocks go forward in the night to Sunday.
	noon := time.Date(2026, 3, 7, 12, 0, 0, 0, ny)
	evening := Rule{ID: 1, At: 18 * 60, Span: 30 * time.Minute}
	if got := said(evening, noon); !slices.Equal(got, []string{"Sat 7 18:00 EST to 18:30", "Sun 8 18:00 EDT to 18:30", "Mon 9 18:00 EDT to 18:30"}) {
		t.Errorf("%v", got)
	}
	// Half past eleven for an hour is over midnight, and Saturday night runs into Sunday.
	night := Rule{ID: 1, At: 23*60 + 30, Span: time.Hour, Nights: 1 << 6}
	if got := said(Rule{ID: 1, At: night.At, Span: night.Span}, noon); got[0] != "Sat 7 23:30 EST to 00:30" {
		t.Errorf("%v", got)
	}
	// An hour after midnight belongs to the evening before: Saturday's is in Sunday's small hours.
	small := Rule{ID: 1, At: 60, Span: 30 * time.Minute, Nights: night.Nights}
	if got := small.daily(nil, noon, ny); time.Unix(got[0].p.Start, 0).In(ny).Format("Mon 2 15:04") != "Sun 8 01:00" {
		t.Errorf("%v", time.Unix(got[0].p.Start, 0).In(ny))
	}
}

// A rule by the clock is a recording like any other: on a channel with an archive it is fetched from there
// when somebody has the line, and without one it asks or takes it as the rule says.
func TestByTheClockMeetsALineInUse(t *testing.T) {
	inDen(t, func(d *den) {
		stop := d.watch(sam, "c:espn")
		defer stop()
		s := d.wish(api.SeriesRule{Channel: cc, Title: "Early hour", At: "01:00", Minutes: 30, Nights: []int{5}, Must: false})
		if len(s.Coming) == 0 || s.Coming[0].Plan != "If something else is streaming then, this is saved from catch-up later." {
			t.Fatalf("%+v", s.Coming)
		}
		must := d.wish(api.SeriesRule{Channel: "c:abc", Title: "Held hour", At: "02:00", Minutes: 30, Nights: []int{5}, Must: true})
		if len(must.Coming) == 0 || !must.Coming[0].Must {
			t.Fatalf("%+v", must.Coming)
		}
	})
}

// strictGuide judges as the house's catalog does: an age counts where there is a rating, and a name can say what no rating does.
type strictGuide struct{ *fakeGuide }

func (g strictGuide) Suits(profile string, p model.Program) bool {
	return profile != "p2" || catalog.Suits(catalog.Kids, &p)
}
func (g strictGuide) FromAge(p model.Program) int { return catalog.FromAge(&p) }

// Padding is playable too, including the start of the next program.
func TestAChildAndTheClockPadding(t *testing.T) {
	inDen(t, func(d *den) {
		d.k.d.Guide = strictGuide{d.guide}
		late := other(1, 14, 1)
		late.Title, late.Rating, late.Age = "Late Night", "TV-MA", 17
		d.guide.set(plain, late)
		s := d.wish(api.SeriesRule{Channel: plain, Title: "After lunch", At: "13:00", Minutes: 60, PadStop: new(5)})
		d.until(1, 16, 0)
		id := s.Coming[0].ID
		d.expect(id, Done, "")
		if d.k.May(mila, id) || !d.k.May(sam, id) {
			t.Error("a recording containing five minutes of a TV-MA show should be for adults")
		}
	})
}

func TestClockRatingArrivesWhileRecording(t *testing.T) {
	inDen(t, func(d *den) {
		d.k.d.Guide = strictGuide{d.guide}
		s := d.wish(api.SeriesRule{Channel: plain, Title: "After lunch", At: "13:00", Minutes: 60})
		id := s.Coming[0].ID
		d.until(1, 13, 5)
		d.expect(id, Recording, "")
		late := other(1, 13, 1)
		late.Title, late.Rating, late.Age = "Late Night", "TV-MA", 17
		d.guide.set(plain, late)
		d.k.GuideChanged(t.Context())
		d.until(1, 16, 0)
		d.expect(id, Done, "")
		if d.k.May(mila, id) || !d.k.May(sam, id) {
			t.Error("a rating learned while recording did not protect the recording")
		}
	})
}

// A child gets no recording of what is rated above them, and an hour by the clock is as strict as what is on in it.
func TestAChildAndTheClock(t *testing.T) {
	inDen(t, func(d *den) {
		d.k.d.Guide = strictGuide{d.guide}
		var listed []model.Program
		for _, day := range []int{1, 8} {
			at := func(hour int, name, rated string, age int) {
				p := other(day, hour, 1)
				p.Title, p.Rating, p.Age = name, rated, age
				listed = append(listed, p)
			}
			at(12, "Puppet Hour", "TV-Y", 0)
			at(14, "Night Autopsy", "TV-MA", 17)
			at(16, "[adult swim] Sketches", "", 0)
		}
		d.guide.set(plain, listed...)
		for _, hour := range []string{"12:00", "14:00", "16:00"} {
			d.wish(api.SeriesRule{Channel: plain, Title: "Hour " + hour, At: hour, Minutes: 60, Nights: []int{6}})
		}
		d.until(1, 23, 0)
		titles := func(who model.Viewer) (out []string) {
			for _, r := range d.k.List(who) {
				out = append(out, r.Card.Title)
			}
			slices.Sort(out)
			return slices.Compact(out) // this week's and next week's
		}
		if got := titles(sam); !slices.Equal(got, []string{"Hour 12:00", "Hour 14:00", "Hour 16:00"}) {
			t.Fatalf("a grown-up's: %v", got)
		}
		if got := titles(mila); !slices.Equal(got, []string{"Hour 12:00"}) {
			t.Errorf("a child's: %v", got)
		}
	})
}

// The guide may rate what was on only when the recording of it is over. A later rating is taken in, for a
// recording by the clock and one of a program, also for what can be played of it in front and behind, and no
// guide takes one back.
func TestARatingThatArrivesAfterTheRecording(t *testing.T) {
	inDen(t, func(d *den) {
		d.k.d.Guide = strictGuide{d.guide}
		shown := func(hour int, name, rated string, age int) model.Program {
			p := other(1, hour, 1)
			p.Title, p.Rating, p.Age = name, rated, age
			return p
		}
		list := func(rated string, age int) {
			// Before the program that was recorded, after it, in the hour by the clock, and after the last one.
			d.guide.set(plain, shown(12, "Before", "", 0), shown(13, "Jeopardy", "", 0), shown(14, "After", rated, age),
				shown(16, "In the hour", rated, age), shown(18, "Jeopardy", "", 0), shown(19, "Next to it", rated, age))
		}
		list("", 0)
		at := func(hour int) int64 { return time.Date(2000, 1, 1, hour, 0, 0, 0, time.UTC).Unix() }
		record := func(hour, after int) int64 {
			return d.in(plain, time.Minute, time.Hour, func(q *api.RecordRequest) { q.Start, q.Stop, q.PadStop = at(hour), at(hour+1), new(after) })
		}
		padded, tight := record(13, 5), record(18, 0)
		hour := d.wish(api.SeriesRule{Channel: plain, Title: "Four o'clock", At: "16:00", Minutes: 60}).Coming[0].ID
		d.until(1, 21, 0)
		for _, id := range []int64{padded, tight, hour} {
			d.expect(id, Done, "")
			if !d.k.May(mila, id) {
				t.Fatalf("%d: hidden before anybody rated anything", id)
			}
		}
		list("TV-MA", 17)
		d.k.GuideChanged(t.Context())
		for name, id := range map[string]int64{"the padding holds some of it": padded, "the hour": hour} {
			if d.k.May(mila, id) || !d.k.May(sam, id) {
				t.Errorf("%s: should be for grown-ups", name)
			}
		}
		if !d.k.May(mila, tight) {
			t.Error("what none of it holds was counted")
		}
		list("TV-Y", 0)
		d.k.GuideChanged(t.Context())
		d.guide.set(plain) // and one that knows nothing of those hours any more
		d.k.GuideChanged(t.Context())
		if d.k.May(mila, padded) || d.k.May(mila, hour) {
			t.Error("a later guide lowered an age")
		}
	})
}

// Nor does a guide take back an age while the recording still runs.
func TestAnAgeStaysWhileRecording(t *testing.T) {
	inDen(t, func(d *den) {
		d.k.d.Guide = strictGuide{d.guide}
		rated := func(rating string, age int) {
			d.guide.set(plain, late23(1, 0, func(p *model.Program) { p.Rating, p.Age = rating, age }))
		}
		rated("TV-MA", 17)
		id := d.wish(api.SeriesRule{Channel: plain, Title: "The Late Lamp"}).Coming[0].ID
		d.until(1, 23, 10)
		d.expect(id, Recording, "")
		d.guide.set(plain, late23(1, 0, func(p *model.Program) { p.Rating, p.Age, p.Stop = "TV-PG", 7, p.Stop+900 })) // it runs longer, too
		d.k.GuideChanged(t.Context())
		if d.k.May(mila, id) {
			t.Error("a later guide lowered the age")
		}
	})
}

// What the guide already says counts from the moment there is something to play: not only at the next guide, which may
// be ten minutes off. That holds for a recording as it begins and for "keep this" after the fact.
func TestARecordingIsRatedAsSoonAsItCanBePlayed(t *testing.T) {
	inDen(t, func(d *den) {
		d.k.d.Guide = strictGuide{d.guide}
		shown := func(hour int, name, rated string, age int) model.Program {
			p := other(1, hour, 1)
			p.Title, p.Rating, p.Age = name, rated, age
			return p
		}
		d.guide.set(plain, shown(12, "Night Autopsy", "TV-MA", 17), shown(13, "Jeopardy", "", 0), shown(14, "Jeopardy", "", 0))
		at := func(hour int) int64 { return time.Date(2000, 1, 1, hour, 0, 0, 0, time.UTC).Unix() }
		record := func(hour, before int) int64 {
			return d.in(plain, time.Minute, time.Hour, func(q *api.RecordRequest) { q.Start, q.Stop, q.PadStart = at(hour), at(hour+1), new(before) })
		}
		// The minutes in front of it are the program before. Until it begins it may still be moved away from them.
		id := record(13, 5)
		if !d.k.May(mila, id) {
			t.Fatal("hidden while nothing of it is here")
		}
		d.until(1, 13, 1)
		d.expect(id, Recording, "")
		if d.k.May(mila, id) {
			t.Error("a child may play what is coming in, the grown-ups' program in front of it too")
		}
		// After the fact, out of what the reel holds: a few minutes of the grown-ups' program, and a half hour with none of it.
		d.until(1, 15, 30)
		kept := func(from, to time.Duration) int64 {
			return d.in(plain, time.Minute, time.Hour, func(q *api.RecordRequest) {
				q.Start, q.Stop = at(12)+int64(from/time.Second), at(12)+int64(to/time.Second)
			})
		}
		if clean := kept(90*time.Minute, 2*time.Hour); !d.k.May(mila, clean) {
			t.Error("what none of it holds was counted")
		}
		if early := kept(57*time.Minute, 65*time.Minute); d.k.May(mila, early) {
			t.Error("kept after the fact: a child may play it")
		}
	})
}
