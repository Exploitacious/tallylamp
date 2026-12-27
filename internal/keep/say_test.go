package keep

import (
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// ask records something that starts in a while, or that long ago, and returns what whoever asked is answered.
func (d *den) ask(ch, title string, wait, long time.Duration, mod ...func(*api.RecordRequest)) api.Recording {
	d.t.Helper()
	q := api.RecordRequest{Channel: ch, Title: title, Start: time.Now().Add(wait).Unix(), Stop: time.Now().Add(wait + long).Unix()}
	for _, m := range mod {
		m(&q)
	}
	r, err := d.k.Add(d.t.Context(), sam, q)
	if err != nil {
		d.t.Fatal(err)
	}
	return r
}

func (d *den) said(r api.Recording, warn bool, say string) {
	d.t.Helper()
	if r.Say != say || r.Warn != warn {
		d.t.Errorf("said %q (warn %v),\nwant %q (warn %v)", r.Say, r.Warn, say, warn)
	}
}

func TestWhoAsksForARecordingIsToldWhatWillHappen(t *testing.T) {
	inDen(t, func(d *den) {
		first := d.ask("c:abc", "Jeopardy", time.Hour, time.Hour)
		d.said(first, false, "Jeopardy will be recorded.")
		if first.Had {
			t.Error("it was not there before")
		}
		again := d.ask("c:abc", "Jeopardy", time.Hour, time.Hour)
		if !again.Had || again.ID != first.ID {
			t.Errorf("asked twice: %+v", again)
		}
		// Another channel in the same hour: the one asked for first has the line, and nothing promises the second.
		second := d.ask("c:espn", "The Game", 90*time.Minute, time.Hour)
		d.said(second, true, "Recording conflict for The Game. Overlaps Jeopardy at 1:00 AM. Only one can be recorded, and Jeopardy has priority.")
		// One that takes priority over both says who loses.
		third := d.ask("c:arc", "News", time.Hour, 3*time.Hour, must)
		d.said(third, true, "News will be recorded. Jeopardy overlaps it. Only one can be recorded, and News has priority.")
		conflict := d.ask("c:abc", "Sweep", 3*time.Hour+30*time.Minute, time.Hour)
		if !conflict.Warn || conflict.Say != "Recording conflict for Sweep. Overlaps News at 1:00 AM. Only one can be recorded, and News has priority." {
			t.Errorf("behind a must-have one: %q", conflict.Say)
		}
	})
}

func TestAChannelWithAnArchiveIsSavedLaterAndSaysSo(t *testing.T) {
	inDen(t, func(d *den) {
		d.ask("c:abc", "Jeopardy", time.Hour, time.Hour)
		r := d.ask("c:arc", "News", time.Hour+10*time.Minute, time.Hour)
		d.said(r, false, "News will be recorded. Overlaps Jeopardy at 1:00 AM, so it is saved from catch-up later.")
	})
}

func TestWhatIsOnWhileSomethingElseStreamsIsNotCalledRecording(t *testing.T) {
	now := func(q *api.RecordRequest) { q.Start = time.Now().Add(-time.Minute).Unix() }
	for name, c := range map[string]struct {
		ch   string
		must bool
		warn bool
		say  string
	}{
		"nobody can tell when":  {"c:abc", false, true, "Something else is streaming, so Jeopardy isn't being recorded yet. Viewers are asked first."},
		"the archive has it":    {"c:arc", false, false, "Something else is streaming, so Jeopardy will be saved from catch-up later."},
		"it takes priority":     {"c:abc", true, true, "Jeopardy is being recorded until 12:40 AM. It takes priority over what was streaming here."},
		"the channel that's on": {"c:espn", false, false, "Jeopardy is being recorded until 12:40 AM."},
	} {
		t.Run(name, func(t *testing.T) {
			inDen(t, func(d *den) {
				defer d.watch(mila, "c:espn")()
				time.Sleep(10 * time.Minute)
				mods := []func(*api.RecordRequest){now}
				if c.must {
					mods = append(mods, must)
				}
				d.said(d.ask(c.ch, "Jeopardy", 0, 30*time.Minute, mods...), c.warn, c.say)
			})
		})
	}
}

func TestASeriesAndAChangedRecordingSayTheirConflicts(t *testing.T) {
	inDen(t, func(d *den) {
		d.ask("c:abc", "Jeopardy", time.Hour, time.Hour)
		b := d.ask("c:espn", "The Game", time.Hour, time.Hour)
		// "Record even if someone is watching" also puts it before the other one.
		changed, err := d.k.Update(d.t.Context(), sam, b.ID, api.RecordRequest{Channel: "c:espn", Title: "The Game", Must: true})
		if err != nil {
			t.Fatal(err)
		}
		d.said(changed, true, "The Game will be recorded. Jeopardy overlaps it. Only one can be recorded, and The Game has priority.")
		d.guide.programs["c:arc"] = []model.Program{{Title: "Quiz", Start: time.Now().Add(time.Hour).Unix(), Stop: time.Now().Add(2 * time.Hour).Unix()}}
		s, err := d.k.AddSeries(d.t.Context(), sam, api.SeriesRule{Channel: "c:arc", Title: "Quiz"}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(s.Coming) != 1 {
			t.Fatalf("coming: %+v", s.Coming)
		}
		if s.Warn != "" { // the archive has it: nothing is lost
			t.Errorf("warned %q", s.Warn)
		}
		d.guide.programs["c:abc"] = []model.Program{{Title: "Trivia", Start: time.Now().Add(time.Hour).Unix(), Stop: time.Now().Add(2 * time.Hour).Unix()}}
		s, err = d.k.AddSeries(d.t.Context(), sam, api.SeriesRule{Channel: "c:abc", Title: "Trivia"}, false)
		if err != nil {
			t.Fatal(err)
		}
		if want := "Recording conflict for Saturday's episode. Overlaps The Game at 1:00 AM. Only one can be recorded, and The Game has priority."; s.Warn != want {
			t.Errorf("warned %q, want %q (coming %+v)", s.Warn, want, s.Coming)
		}
	})
}

func TestTheNextRecordingNamedIsOneThatHasItsHour(t *testing.T) {
	inDen(t, func(d *den) {
		first := d.ask("c:abc", "Jeopardy", 2*time.Hour, time.Hour)
		d.ask("c:espn", "The Game", 2*time.Hour-10*time.Minute, time.Hour) // earlier, and behind the first: it has no room
		next, ok := d.k.Upcoming()
		if !ok || next.ID != first.ID {
			t.Errorf("next is %q, want %q", next.Card.Title, first.Card.Title)
		}
	})
}
