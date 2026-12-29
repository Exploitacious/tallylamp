package keep

// A screen may stand in another time zone than the household. Every sentence that names a time of day goes out a second time
// with the moment, which such a screen writes on its own clock (docs/API.md, "Times in sentences").

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
)

func TestAnOverlapNamesItsMomentBesideItsClock(t *testing.T) {
	inDen(t, func(d *den) {
		first := d.ask("c:abc", "Jeopardy", time.Hour, time.Hour)
		second := d.ask("c:espn", "The Game", time.Hour, time.Hour)
		moment := stamp(time.Unix(first.Start, 0))
		if want := "Overlaps Jeopardy at " + moment; second.ClashTimed != want {
			t.Errorf("clashTimed %q, want %q (clash %q)", second.ClashTimed, want, second.Clash)
		}
		if strings.Contains(second.Clash, mark) || !strings.HasPrefix(second.Clash, "Overlaps Jeopardy at ") {
			t.Errorf("an app that knows no moments reads %q", second.Clash)
		}
		if want := strings.Replace(second.Say, second.Clash, second.ClashTimed, 1); second.SayTimed != want || !strings.Contains(second.SayTimed, moment) {
			t.Errorf("sayTimed %q, want %q", second.SayTimed, want)
		}
		if first.SayTimed != "" || first.ClashTimed != "" {
			t.Errorf("a sentence without a time has no twin: %q %q", first.SayTimed, first.ClashTimed)
		}
	})
}

// What is being recorded says until when, and a screen in another zone writes that hour on its own clock too.
func TestWhatIsBeingRecordedNamesItsEndByItsMoment(t *testing.T) {
	inDen(t, func(d *den) {
		r := d.ask("c:abc", "Jeopardy", -time.Minute, time.Hour)
		if !strings.HasPrefix(r.Say, "Jeopardy is being recorded until ") || strings.Contains(r.Say, mark) {
			t.Fatalf("said %q", r.Say)
		}
		if !strings.Contains(r.SayTimed, mark) || written(r.SayTimed, false, d.k.o.Zone()) != r.Say {
			t.Errorf("sayTimed %q, want %q with the moment in it", r.SayTimed, r.Say)
		}
	})
}

func TestARuleWithNoRoomNamesTheEpisodeByItsMoment(t *testing.T) {
	inDen(t, func(d *den) {
		taken := d.ask("c:espn", "The Game", time.Hour, time.Hour)
		start := time.Now().Add(time.Hour).Unix()
		d.guide.programs["c:abc"] = []model.Program{{Title: "Trivia", Start: start, Stop: start + 3600}}
		s, err := d.k.AddSeries(d.t.Context(), sam, api.SeriesRule{Channel: "c:abc", Title: "Trivia"}, false)
		if err != nil {
			t.Fatal(err)
		}
		if want := "Recording conflict for the episode at " + stamp(time.Unix(start, 0)) + ". Overlaps The Game at " + stamp(time.Unix(taken.Start, 0)) + "."; !strings.HasPrefix(s.WarnTimed, want) {
			t.Errorf("warnTimed %q, want it to begin %q (warn %q)", s.WarnTimed, want, s.Warn)
		}
	})
}

// "Record even if someone is watching" says one thing, wherever it is read.
func TestTheThreePlacesSayWhatPriorityDoes(t *testing.T) {
	for _, file := range []string{"../../web/src/lib/format/choices.ts", "../../android/core/src/main/kotlin/tallylamp/core/keep/OwnTime.kt"} {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), sayMust) {
			t.Errorf("%s does not say %q", file, sayMust)
		}
	}
}

// A recording without a name is called after its channel and its hour: an overlap with it says that hour once.
func TestAnOverlapSaysAnHourOnce(t *testing.T) {
	for title, want := range map[string]string{
		"Lumen 1:15 PM":  "Overlaps Lumen 1:15 PM",             // as the TV app names one
		"Lumen, 1:15 PM": "Overlaps Lumen, 1:15 PM",            // and the web app
		"Lumen 11:15 PM": "Overlaps Lumen 11:15 PM at 1:15 PM", // another hour, which only ends alike
		"Jeopardy":       "Overlaps Jeopardy at 1:15 PM",
	} {
		if got := noteClash(title, "1:15 PM"); got != want {
			t.Errorf("%q: %q, want %q", title, got, want)
		}
	}
}
