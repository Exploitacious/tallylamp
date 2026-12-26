package keep

import (
	"errors"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/play"
)

// The TV of the living room, which always comes first (docs/LINE.md, "A screen that comes first").
var tv = model.Viewer{Profile: "p1", Name: "Sam", Screen: "tv", Where: "Living room TV", Adult: true, First: true}

// press is somebody in front of that TV who wants a channel.
func (d *den) press(ch string) (model.Grant, error) {
	return d.line.Claim(d.t.Context(), model.Claim{Use: model.UseLive, Source: d.guide.channels[ch].Variants[0].Source, Channel: ch, Key: ch, Title: ch,
		Priority: model.PriPerson, Who: tv, First: true, Pressed: time.Now(), Reason: "Living room TV switched."})
}

// An ordinary recording gives way at once, goes on when the TV is done, and the archive fills the hole.
func TestARecordingGivesWayToAFirstScreen(t *testing.T) {
	inDen(t, func(d *den) {
		id := d.in("c:arc", time.Minute, 30*time.Minute)
		time.Sleep(6 * time.Minute)
		d.expect(id, Recording, "")
		g, err := d.press("c:espn")
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Minute)
		d.expect(id, Waiting, "Living room TV has the line. What is missing is fetched from the archive afterwards.")
		if d.asked() != 0 {
			t.Error("somebody was asked")
		}
		g.Release()
		time.Sleep(time.Minute)
		d.expect(id, Recording, "")
		time.Sleep(time.Hour)
		d.expect(id, Done, "")
	})
	inDen(t, func(d *den) { // without an archive the hole stays
		id := d.in("c:abc", time.Minute, 30*time.Minute)
		time.Sleep(6 * time.Minute)
		g, err := d.press("c:espn")
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Minute)
		g.Release()
		time.Sleep(time.Hour)
		if r, _ := d.k.Recording(d.t.Context(), id); r.State != string(Partial) || r.Note != "Misses 11 minutes after 5 minutes. Living room TV had the line." {
			t.Errorf("%s %q", r.State, r.Note)
		}
	})
}

func TestAMustHaveRecordingDoesNot(t *testing.T) {
	inDen(t, func(d *den) {
		id := d.in("c:abc", time.Minute, 30*time.Minute, must)
		other := d.in("c:abc", time.Minute+2*time.Second, 30*time.Minute) // shares the channel and is no must
		time.Sleep(6 * time.Minute)
		for range 10 { // whichever of the two has spoken last
			time.Sleep(1300 * time.Millisecond)
			var busy *model.Busy
			if _, err := d.press("c:espn"); !errors.As(err, &busy) || busy.Gives || busy.Holder.Use != model.UseRecording {
				t.Fatalf("%v, %+v", err, busy)
			}
		}
		d.expect(id, Recording, "")
		d.expect(other, Recording, "")
	})
}

// A grown-up on a phone says that it is to be recorded, over what the TV shows. That holds, like what
// they take from it for themselves, and nobody's phone goes to the channel.
func TestAGrownUpRecordsOverAFirstScreen(t *testing.T) {
	inDen(t, func(d *den) {
		d.people.verdict, d.people.by = play.Record, []string{"desk"}
		d.watch(tv, "c:espn")
		id := d.in("c:abc", 15*time.Minute, 30*time.Minute)
		time.Sleep(16 * time.Minute)
		d.expect(id, Recording, "")
		if len(d.moved()) != 0 {
			t.Errorf("moved %v, who only said yes", d.moved())
		}
		var busy *model.Busy
		if _, err := d.press("c:espn"); !errors.As(err, &busy) || !busy.Kept {
			t.Errorf("%v, %+v", err, busy)
		}
		// Somebody gives the line back to the TV, and there it stays.
		d.line.GiveBack(d.line.Status().Grant, sam, "Sam gave the line back.")
		g, err := d.press("c:espn")
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Minute)
		if s := d.line.Status(); s.Grant != g.ID() {
			t.Errorf("the recording took it from the TV again: %+v", s.Use)
		}
	})
}

// A must-have one never stops that screen without having asked it, also where the archive has it. Skipped
// there it is fetched later.
func TestAMustHaveRecordingAsksAFirstScreen(t *testing.T) {
	inDen(t, func(d *den) {
		d.people.verdict, d.people.by = play.Skip, []string{"tv"}
		d.watch(tv, "c:espn")
		id := d.in("c:arc", 15*time.Minute, 30*time.Minute, must)
		time.Sleep(20 * time.Minute)
		d.expect(id, Waiting, play.NoteCatchup)
		if d.asked() != 1 || d.line.Status().Use.Source != "live:ESPN" {
			t.Errorf("asked %d times, %+v", d.asked(), d.line.Status().Use)
		}
	})
	inDen(t, func(d *den) { // no answer: it is a must
		d.watch(tv, "c:espn")
		id := d.in("c:arc", 15*time.Minute, 30*time.Minute, must)
		time.Sleep(20 * time.Minute)
		d.expect(id, Recording, "")
	})
	inDen(t, func(d *den) { // an ordinary one with an archive asks nobody
		d.watch(tv, "c:espn")
		id := d.in("c:arc", 15*time.Minute, 30*time.Minute)
		time.Sleep(20 * time.Minute)
		d.expect(id, Waiting, play.NoteCatchup)
		if d.asked() != 0 {
			t.Errorf("asked %d times", d.asked())
		}
	})
}

// Somebody on a phone agrees to switch, and then the TV joins what they watch. Their yes was not for the TV:
// a grown-up is asked again, about the TV this time, and without a yes the TV keeps its picture.
func TestAYesFromBeforeTheFirstScreenJoined(t *testing.T) {
	inDen(t, func(d *den) {
		phone := model.Viewer{Profile: "p2", Name: "Mila", Screen: "phone", Where: "Mila's phone", Adult: true}
		d.people.verdict, d.people.by = play.Record, []string{"phone"}
		d.watch(phone, "c:espn")
		id := d.in("c:abc", 15*time.Minute, 30*time.Minute)
		time.Sleep(8 * time.Minute)
		if d.asked() != 1 {
			t.Fatalf("asked %d times", d.asked())
		}
		d.people.verdict, d.people.by = play.NoAnswer, nil
		d.line.Watching(d.guide.channels["c:espn"].Variants[0].Source, []model.Viewer{phone, tv})
		time.Sleep(9 * time.Minute)
		if use := d.line.Status().Use; use.Channel != "c:espn" || d.asked() != 2 {
			t.Errorf("the line has %q, asked %d times", use.Channel, d.asked())
		}
		if r, _ := d.k.Recording(d.t.Context(), id); r.State == string(Recording) {
			t.Error("it records over the TV")
		}
	})
}
