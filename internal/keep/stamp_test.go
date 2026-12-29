package keep

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/play"
)

// A deletion that was pressed a while ago carries the stamp of what was pressed on.
func refused(t *testing.T, err error, say string) {
	t.Helper()
	var p *play.Problem
	if !errors.As(err, &p) || p.Status != 409 || p.Code != "changed" || p.Message != say {
		t.Errorf("want a 409 %q, got %v", say, err)
	}
}

// What a person changes of a recording keeps it from a deletion that was pressed before that.
func TestADeletionNamesWhatItDeletes(t *testing.T) {
	const say = "Jeopardy was changed meanwhile, so it was not deleted."
	for name, change := range map[string]func(d *den, id int64) error{
		"stop and keep":  func(d *den, id int64) error { _, err := d.k.Stop(d.t.Context(), sam, id); return err },
		"protect":        func(d *den, id int64) error { _, err := d.k.Hold(d.t.Context(), sam, id, true); return err },
		"its time to go": func(d *den, id int64) error { _, err := d.k.GoAfter(d.t.Context(), sam, id, 7); return err },
		"priority": func(d *den, id int64) error {
			_, err := d.k.Update(d.t.Context(), sam, id, api.RecordRequest{Must: true})
			return err
		},
		"its end": func(d *den, id int64) error {
			_, err := d.k.Update(d.t.Context(), sam, id, api.RecordRequest{Stop: time.Now().Add(2 * time.Hour).Unix()})
			return err
		},
		"its padding": func(d *den, id int64) error {
			_, err := d.k.Update(d.t.Context(), sam, id, api.RecordRequest{PadStop: new(3)})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			inDen(t, func(d *den) {
				id := d.in("c:abc", time.Minute, time.Hour)
				time.Sleep(2 * time.Minute)
				was := d.expect(id, Recording, "").Stamp
				time.Sleep(time.Minute)
				if err := change(d, id); err != nil {
					t.Fatal(err)
				}
				refused(t, d.k.Remove(d.t.Context(), sam, id, was), say)
				now := d.k.List(sam)
				if len(now) != 1 || now[0].Stamp == was {
					t.Fatalf("after %s: %+v", name, now)
				}
				if err := d.k.Remove(d.t.Context(), sam, id, now[0].Stamp); err != nil || len(d.k.List(sam)) != 0 {
					t.Errorf("with the stamp of now: %v", err)
				}
			})
		})
	}
}

// "Record series" on a program that is booked by itself: the booking is the series' from then on, and a cancel pressed
// before that leaves it be.
func TestABookingThatJoinsASeriesHasAnotherStamp(t *testing.T) {
	for name, series := range map[string]func(d *den, q api.RecordRequest) error{
		"from the booking": func(d *den, q api.RecordRequest) error {
			q.Series = true
			_, err := d.k.Add(d.t.Context(), sam, q)
			return err
		},
		"from the form": func(d *den, q api.RecordRequest) error {
			_, err := d.k.AddSeries(d.t.Context(), sam, api.SeriesRule{Channel: q.Channel, Title: q.Title}, false)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			inDen(t, func(d *den) {
				start := time.Now().Add(time.Hour)
				d.guide.set("c:abc", model.Program{Title: "The Show", Start: start.Unix(), Stop: start.Add(time.Hour).Unix()})
				q := api.RecordRequest{Channel: "c:abc", Title: "The Show", Start: start.Unix(), Stop: start.Add(time.Hour).Unix()}
				had, err := d.k.Add(d.t.Context(), sam, q)
				if err != nil {
					t.Fatal(err)
				}
				if err := series(d, q); err != nil {
					t.Fatal(err)
				}
				refused(t, d.k.Remove(d.t.Context(), sam, had.ID, had.Stamp), "The Show was changed meanwhile, so it was not deleted.")
				if now := d.k.List(sam); len(now) != 1 || now[0].ID != had.ID || now[0].Series == 0 || now[0].State != string(Scheduled) {
					t.Fatalf("%+v", now)
				}
			})
		})
	}
}

// What only time changes is no change: it begins, grows, ends, and the server starts again.
func TestTimeChangesNoStamp(t *testing.T) {
	inDen(t, func(d *den) {
		id := d.in("c:abc", 5*time.Minute, 30*time.Minute, func(q *api.RecordRequest) { q.PadStart, q.PadStop = new(1), new(2) })
		was := d.expect(id, Scheduled, "").Stamp
		time.Sleep(10 * time.Minute)
		if r := d.expect(id, Recording, ""); r.Stamp != was {
			t.Errorf("running it is %q, not %q", r.Stamp, was)
		}
		time.Sleep(time.Hour)
		d.stop()
		d.start()
		if r := d.expect(id, Done, ""); r.Stamp != was || was == "" {
			t.Errorf("done and read again it is %q, not %q", r.Stamp, was)
		}
		if err := d.k.Remove(d.t.Context(), sam, id, was); err != nil {
			t.Errorf("deleting it as it was booked: %v", err)
		}
		// Without a stamp a deletion is as it always was.
		id = d.in("c:abc", time.Hour, time.Hour)
		if _, err := d.k.Hold(d.t.Context(), sam, id, true); err != nil {
			t.Fatal(err)
		}
		if err := d.k.Remove(d.t.Context(), sam, id, ""); err != nil || len(d.k.List(sam)) != 0 {
			t.Errorf("an app that sends none: %v", err)
		}
	})
}

func TestEndingASeriesNamesItsRule(t *testing.T) {
	inDen(t, func(d *den) {
		q := api.SeriesRule{Channel: "c:abc", Title: "The Show"}
		s := d.wish(q)
		q.Nights = []int{1}
		now, err := d.k.EditSeries(d.t.Context(), sam, s.ID, q, false)
		if err != nil || now.Stamp == s.Stamp || s.Stamp == "" {
			t.Fatalf("%q then %q: %v", s.Stamp, now.Stamp, err)
		}
		refused(t, d.k.RemoveRule(d.t.Context(), sam, s.ID, s.Stamp), "The rule of The Show was changed meanwhile, so it was not ended.")
		shut := sam
		shut.Shut = true
		d.guide.locked = "c:abc"
		shut.Opened = "c:abc"
		refused(t, d.k.RemoveRule(d.t.Context(), shut, s.ID, s.Stamp),
			"The rule of a show on a locked channel was changed meanwhile, so it was not ended.")
		if got := d.k.Series(sam, false); len(got) != 1 {
			t.Fatalf("it is gone: %+v", got)
		}
		d.stop()
		d.start()
		if got := d.series(s.ID); got.Stamp != now.Stamp {
			t.Errorf("read again it is %q, not %q", got.Stamp, now.Stamp)
		}
		if err := d.k.RemoveRule(d.t.Context(), sam, s.ID, now.Stamp); err != nil {
			t.Errorf("with the stamp of now: %v", err)
		}
	})
}

// What a screen's own named writes made of a thing is not held against a deletion that names them. A write it does not
// name, such as somebody else's or one sent after the press, still keeps the thing.
func TestADeletionFollowsItsOwnWrites(t *testing.T) {
	inDen(t, func(d *den) {
		ctx := d.t.Context()
		as := func(name string) context.Context { return model.Pressed(ctx, name, "") }
		after := func(names string) context.Context { return model.Pressed(ctx, "", names) }
		booked := func() (int64, string) {
			id := d.in("c:abc", time.Minute, time.Hour)
			time.Sleep(2 * time.Minute)
			return id, d.expect(id, Recording, "").Stamp
		}

		id, was := booked()
		if _, err := d.k.Hold(as("a1"), sam, id, true); err != nil {
			t.Fatal(err)
		}
		if _, err := d.k.Update(as("a2"), sam, id, api.RecordRequest{Must: true}); err != nil {
			t.Fatal(err)
		}
		if _, err := d.k.Stop(as("a3"), sam, id); err != nil {
			t.Fatal(err)
		}
		refused(t, d.k.Remove(after("a1.a2"), sam, id, was), "Jeopardy was changed meanwhile, so it was not deleted.")
		if err := d.k.Remove(after("a1.a2.a3"), sam, id, was); err != nil {
			t.Errorf("after its own three writes: %v", err)
		}

		// Somebody else first, then oneself: what was pressed on is not what one's own write changed.
		id, was = booked()
		if _, err := d.k.Hold(ctx, sam, id, true); err != nil {
			t.Fatal(err)
		}
		if _, err := d.k.GoAfter(as("b1"), sam, id, 7); err != nil {
			t.Fatal(err)
		}
		refused(t, d.k.Remove(after("b1"), sam, id, was), "Jeopardy was changed meanwhile, so it was not deleted.")

		// The deletion may get there before the write that it names, as from a page that is left.
		id, was = booked()
		if err := d.k.Remove(after("c1"), sam, id, was); err != nil {
			t.Errorf("before its write has arrived: %v", err)
		}

		// Somebody undid one's own change and, under an open menu, made it again: that is theirs.
		id, _ = booked()
		hold := func(ctx context.Context, yes bool) {
			if _, err := d.k.Hold(ctx, sam, id, yes); err != nil {
				t.Fatal(err)
			}
		}
		hold(as("e1"), true)
		hold(as("f1"), false)
		was = d.expect(id, Recording, "").Stamp
		hold(as("f2"), true)
		refused(t, d.k.Remove(after("e1"), sam, id, was), "Jeopardy was changed meanwhile, so it was not deleted.")
		// Nor when theirs came without a name, as from the TV app.
		hold(ctx, false)
		hold(ctx, true)
		refused(t, d.k.Remove(after("e1"), sam, id, was), "Jeopardy was changed meanwhile, so it was not deleted.")

		q := api.SeriesRule{Channel: "c:abc", Title: "The Show"}
		s := d.wish(q)
		q.Nights = []int{1}
		if _, err := d.k.EditSeries(as("d1"), sam, s.ID, q, false); err != nil {
			t.Fatal(err)
		}
		if err := d.k.RemoveRule(after("d1"), sam, s.ID, s.Stamp); err != nil {
			t.Errorf("ending a rule after its own change: %v", err)
		}
	})
}
