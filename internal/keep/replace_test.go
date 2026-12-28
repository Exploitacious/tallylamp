package keep

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/play"
)

// put replaces the schedule under the recorder, as an import of a file does.
func (d *den) put(recs ...Rec) {
	d.t.Helper()
	done, err := d.k.Replacing(d.t.Context())
	if err != nil {
		d.t.Fatal(err)
	}
	d.store.mu.Lock()
	clear(d.store.recs)
	for _, r := range recs {
		d.store.recs[r.ID] = r
	}
	d.store.mu.Unlock()
	if err := done(d.t.Context(), true); err != nil {
		d.t.Fatal(err)
	}
}

func later(id int64, ch, title string) Rec {
	return Rec{ID: id, Channel: ch, Title: title, Start: time.Now().Add(3 * time.Hour), Stop: time.Now().Add(4 * time.Hour), State: Scheduled, Created: time.Now()}
}

// A question is open about a recording while a file replaces the list: the answer is about nothing in the new one,
// where the same number is another recording.
func TestAnAnswerIsNotAboutTheListThatReplacedIt(t *testing.T) {
	inDen(t, func(d *den) {
		d.people.verdict, d.people.hold = play.Skip, make(chan struct{})
		d.watch(mila, "c:espn")
		id := d.in("c:abc", 15*time.Minute, 30*time.Minute)
		time.Sleep(6 * time.Minute)
		if d.asked() != 1 {
			t.Fatal("nobody was asked")
		}
		d.put(later(id, "c:abc", "Something Else"))
		close(d.people.hold)
		if r := d.expect(id, Scheduled, ""); r.Card.Title != "Something Else" {
			t.Errorf("number %d is %q", id, r.Card.Title)
		}
	})
}

// One that waits for the line has a job. It ends without writing what it knows over the new list, and nothing
// changes the schedule while it is being replaced.
func TestTheListIsStillWhileItIsReplaced(t *testing.T) {
	inDen(t, func(d *den) {
		d.watch(mila, "c:espn")
		id := d.in("c:abc", time.Minute, 30*time.Minute)
		time.Sleep(5 * time.Minute)
		d.expect(id, Waiting, "Waiting for Mila to finish")

		done, err := d.k.Replacing(d.t.Context())
		if err != nil {
			t.Fatal(err)
		}
		// No sleeping from here: a bubble's clock stands while anything waits for a lock.
		if d.k.busy(id) {
			t.Error("its job still runs")
		}
		if d.k.world.TryRLock() {
			d.k.world.RUnlock()
			t.Error("the schedule can be changed while it is replaced")
		}
		added := make(chan int64)
		go func() { added <- d.in("c:abc", time.Hour, time.Hour) }()
		d.store.mu.Lock()
		clear(d.store.recs)
		d.store.recs[id] = later(id, "c:arc", "From The File")
		d.store.mu.Unlock()
		if err := done(d.t.Context(), true); err != nil {
			t.Fatal(err)
		}
		more := <-added
		time.Sleep(time.Minute)
		d.expect(id, Scheduled, "")
		d.expect(more, Scheduled, "")
		d.store.mu.Lock()
		defer d.store.mu.Unlock()
		if r := d.store.recs[id]; r.Title != "From The File" || r.Channel != "c:arc" || r.State != Scheduled {
			t.Errorf("stored under %d: %+v", id, r)
		}
	})
}

// A file that is refused stops what is being fetched from the archive for a moment. That says nothing about what the
// archive has: however often it happens, the program is fetched.
func TestARefusedFileIsNoAnswerOfTheArchive(t *testing.T) {
	inDen(t, func(d *den) {
		start := time.Now().Add(-90 * time.Minute)
		r, err := d.k.Add(d.t.Context(), sam, api.RecordRequest{Channel: "c:arc", Title: "Jeopardy", Start: start.Unix(), Stop: start.Add(time.Hour).Unix()})
		if err != nil {
			d.t.Fatal(err)
		}
		for n := range huntMost + 2 {
			for range 20 * 60 {
				if d.k.busy(r.ID) {
					break
				}
				time.Sleep(time.Second)
				synctest.Wait()
			}
			if !d.k.busy(r.ID) {
				d.t.Fatalf("after %d refused files it is not fetched any more", n)
			}
			done, err := d.k.Replacing(d.t.Context())
			if err != nil {
				d.t.Fatal(err)
			}
			if err := done(d.t.Context(), false); err != nil {
				d.t.Fatal(err)
			}
		}
		time.Sleep(time.Hour)
		d.expect(r.ID, Done, "")
	})
}
