package keep

import (
	"math"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// A running recording goes by its booking, ends when the recorder lets go of the channel, and says when it keeps only a
// part of what the channel shows.
func TestWhatRunsGoesByItsBooking(t *testing.T) {
	inDen(t, func(d *den) {
		now := time.Now()
		show := model.Program{Title: "Station and Bargain", Start: now.Unix(), Stop: now.Add(time.Hour).Unix()}
		d.guide.set("c:abc", show)
		// Fourteen minutes of the hour by hand, unnamed, and five more after them.
		stretch := d.in("c:abc", 10*time.Minute, 14*time.Minute, func(q *api.RecordRequest) { q.Title, q.PadStop = "ABC", new(5) })
		time.Sleep(12 * time.Minute)
		synctest.Wait()

		is := func(r api.Recording, ok bool, id int64, title, part string, until time.Duration) {
			t.Helper()
			if !ok || r.ID != id || r.Card.Title != title || r.Part != part || r.Until != now.Add(until).Unix() {
				t.Errorf("running: %d %q, a part of %q, until %s (%v)", r.ID, r.Card.Title, r.Part, time.Unix(r.Until, 0).Sub(now), ok)
			}
		}
		says := func(title string, until time.Duration) {
			t.Helper()
			if u := d.line.Status().Use; u.Title != title || !u.Until.Equal(time.Unix(now.Add(until).Unix(), 0)) {
				t.Errorf("the line says %q until %s", u.Title, u.Until.Sub(now))
			}
		}
		r, ok := d.k.Heard(sam)
		is(r, ok, stretch, "ABC", "Station and Bargain", 29*time.Minute)
		r, ok = d.k.Running()
		is(r, ok, stretch, "ABC", "Station and Bargain", 29*time.Minute)
		says("ABC", 29*time.Minute)
		if said, err := d.k.one(sam, stretch); err != nil || said.Until != now.Add(29*time.Minute).Unix() {
			t.Errorf("in the lists: %+v, %v", said, err)
		}

		// Somebody records the whole program as well: it goes on longer, so it is what the recorder is doing.
		time.Sleep(2500 * time.Millisecond) // the two look at the line at different times
		whole := d.in("c:abc", -(12*time.Minute + 2500*time.Millisecond), time.Hour, func(q *api.RecordRequest) { q.Title = show.Title })
		for range 12 {
			time.Sleep(time.Second)
			synctest.Wait()
			says(show.Title, time.Hour)
		}
		r, ok = d.k.Heard(sam)
		is(r, ok, whole, show.Title, "", time.Hour)

		// Mila is too young for one of the two, and hears of the other.
		d.k.mu.Lock()
		x := d.k.recs[whole]
		x.Age = 18
		d.k.recs[whole] = x
		d.k.mu.Unlock()
		if r, ok = d.k.Heard(mila); ok && r.ID == whole {
			t.Errorf("Mila hears of %q", r.Card.Title)
		}
		r, ok = d.k.Heard(mila)
		is(r, ok, stretch, "ABC", "Station and Bargain", 29*time.Minute)

		// A screen where nobody typed the PIN is told of none.
		d.guide.locked = "c:abc"
		at := sam
		at.Shut = true
		if r, ok = d.k.Heard(at); ok {
			t.Errorf("a locked channel says %q", r.Card.Title)
		}
	})
}

// Booked while the channel is on, and taking the line for it, it is said the same way.
func TestAPartIsSaidAsAPart(t *testing.T) {
	inDen(t, func(d *den) {
		now := time.Now()
		d.guide.set("c:abc", model.Program{Title: "Station and Bargain", Start: now.Unix(), Stop: now.Add(time.Hour).Unix()})
		d.watch(mila, "c:espn")
		time.Sleep(time.Second)
		r, err := d.k.Add(d.t.Context(), sam, api.RecordRequest{Channel: "c:abc", Title: "ABC", Start: now.Unix(), Stop: now.Add(10 * time.Minute).Unix(), Must: true})
		if err != nil {
			t.Fatal(err)
		}
		if want := " is being recorded until 12:10 AM, a part of Station and Bargain."; !strings.Contains(r.Say, want) {
			t.Errorf("asked for, it says %q", r.Say)
		}
		time.Sleep(time.Minute)
		synctest.Wait()
		if e := d.line.Status().Ended; len(e) != 1 || e[0].Reason != "Recording part: ABC until 12:10 AM. Your place is saved." {
			t.Errorf("Mila was told %+v", e)
		}
	})
}

// The extra minutes give way to another channel's recording, and the end that is told is the one that happens.
func TestTheEndGivesWayToTheNextOne(t *testing.T) {
	inDen(t, func(d *den) {
		now := time.Now()
		first := d.in("c:abc", time.Minute, 20*time.Minute, func(q *api.RecordRequest) { q.PadStop = new(10) })
		d.in("c:espn", 24*time.Minute, 20*time.Minute, func(q *api.RecordRequest) { q.PadStart = new(0) })
		time.Sleep(5 * time.Minute)
		synctest.Wait()
		if r, ok := d.k.Heard(sam); !ok || r.ID != first || r.Until != now.Add(24*time.Minute).Unix() {
			t.Errorf("until %s", time.Unix(r.Until, 0).Sub(now))
		}
	})
}

// However a recording ends, the player is told how long it turned out to be, the minutes in front of the program
// included: after a stop, after the provider broke it off, when the server was away, and again at every start.
func TestHowLongItTurnedOutToBe(t *testing.T) {
	told := func(d *den, id int64, want time.Duration) {
		d.t.Helper()
		synctest.Wait()
		d.people.mu.Lock()
		got, ok := d.people.lengths[id]
		d.people.mu.Unlock()
		if secs, is := d.k.Length(d.t.Context(), id); !ok || !is || secs != got || time.Duration(math.Round(got))*time.Second != want {
			d.t.Errorf("told %v (%v), asked %v (%v), want %s", got, ok, secs, is, want)
		}
	}
	early := func(q *api.RecordRequest) { q.PadStart, q.PadStop = new(2), new(0) }
	t.Run("stopped and kept", func(t *testing.T) {
		inDen(t, func(d *den) {
			id := d.in("c:abc", 5*time.Minute, 30*time.Minute, early)
			time.Sleep(time.Minute)
			if _, ok := d.k.Length(d.t.Context(), id); ok {
				d.t.Error("one that is to come has a length")
			}
			time.Sleep(9 * time.Minute)
			if _, ok := d.k.Length(d.t.Context(), id); ok {
				d.t.Error("one that runs has a length")
			}
			if _, err := d.k.Stop(d.t.Context(), sam, id); err != nil {
				d.t.Fatal(err)
			}
			told(d, id, 7*time.Minute)
		})
	})
	t.Run("broken off by the provider", func(t *testing.T) {
		inDen(t, func(d *den) {
			id := d.in("c:abc", 5*time.Minute, 30*time.Minute, early)
			time.Sleep(10 * time.Minute)
			d.reel.breakOff("live:ABC")
			d.reel.breakOff("live:ABC2")
			time.Sleep(time.Hour)
			if r, err := d.k.Recording(d.t.Context(), id); err != nil || r.State != "partial" {
				d.t.Fatalf("%+v, %v", r, err)
			}
			told(d, id, 7*time.Minute)
		})
	})
	t.Run("the server was away at its end", func(t *testing.T) {
		inDen(t, func(d *den) {
			id := d.in("c:abc", 5*time.Minute, 30*time.Minute, early)
			time.Sleep(10 * time.Minute)
			d.stop()
			time.Sleep(time.Hour)
			d.start()
			time.Sleep(time.Minute)
			told(d, id, 7*time.Minute)

			// Forgotten, as by a server from before this: the next start says it again.
			d.stop()
			d.people.mu.Lock()
			d.people.lengths = nil
			d.people.mu.Unlock()
			d.start()
			told(d, id, 7*time.Minute)
		})
	})
	t.Run("all of it", func(t *testing.T) {
		inDen(t, func(d *den) {
			id := d.in("c:abc", 5*time.Minute, 30*time.Minute, func(q *api.RecordRequest) { q.PadStart, q.PadStop = new(2), new(3) })
			time.Sleep(time.Hour)
			told(d, id, 32*time.Minute) // not what was recorded after the program
		})
	})
}

func TestWhatIsMissingIsNoTime(t *testing.T) {
	at := func(m int) time.Time { return time.Unix(int64(60*m), 0) }
	r := Rec{Start: at(10), Stop: at(40)}
	k := Kept{Stretches: []model.Stretch{{From: at(30), To: at(45)}, {From: at(8), To: at(20)}}}
	if got := length(r, k); got != 22*60 {
		t.Errorf("%v seconds", got)
	}
}
