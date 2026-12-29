package keep

import (
	"context"
	"errors"
	"io"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/line"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/play"
)

var (
	sam  = model.Viewer{Profile: "p1", Name: "Sam", Screen: "desk", Where: "Desk", Adult: true}
	mila = model.Viewer{Profile: "p2", Name: "Mila", Screen: "ipad", Where: "Kitchen iPad"}
)

// den is a recorder with a real line, a reel that really has gaps, and people.
type den struct {
	t      *testing.T
	k      *Keeper
	line   *line.Line
	reel   *fakeReel
	store  *fakeStore
	people *fakePeople
	guide  *fakeGuide
	tv     *fakeEngine
	age    func() (int, time.Time) // what the house chose for single recordings; a recorder is given it when it starts
	care   func()                  // stops looking at the TV
	stop   func()
}

func inDen(t *testing.T, fn func(d *den)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		d := &den{t: t, store: &fakeStore{recs: map[int64]Rec{}, rules: map[int64]Rule{}}, people: &fakePeople{}, tv: &fakeEngine{}, reel: newReel()}
		d.guide = &fakeGuide{programs: map[string][]model.Program{}, channels: map[string]model.Channel{}}
		for key, name := range map[string]string{"c:abc": "ABC", "c:espn": "ESPN", "c:arc": "ARC"} {
			c := model.Channel{Key: key, Name: name, Variants: []model.Variant{{Source: model.SourceID("live:" + name)}, {Source: model.SourceID("live:" + name + "2")}}}
			if key == "c:arc" {
				c.Variants[0].Catchup = 2
			}
			d.guide.channels[key] = c
		}
		d.line = line.New(d.tv, nil)
		d.people.line, d.people.guide = d.line, d.guide
		d.start()
		d.care = d.line.Care()
		defer func() {
			d.care()
			d.stop()
			d.line.Close()
			d.reel.wg.Wait()
		}()
		fn(d)
	})
}

func (d *den) start() {
	k, err := New(d.t.Context(), Deps{Line: d.line, Reel: d.reel, Guide: d.guide, Store: d.store}, Options{Zone: func() *time.Location { return time.UTC }, Age: d.age})
	if err != nil {
		d.t.Fatal(err)
	}
	k.Meet(d.people)
	d.k = k
	ctx, cancel := context.WithCancel(d.t.Context())
	done := make(chan struct{})
	go func() { k.Run(ctx); close(done) }()
	d.stop = func() {
		cancel()
		<-done
	}
}

// in schedules a program that starts in a while.
func (d *den) in(ch string, wait, long time.Duration, mod ...func(*api.RecordRequest)) int64 {
	d.t.Helper()
	q := api.RecordRequest{Channel: ch, Title: "Jeopardy", Start: time.Now().Add(wait).Unix(), Stop: time.Now().Add(wait + long).Unix()}
	for _, m := range mod {
		m(&q)
	}
	r, err := d.k.Add(d.t.Context(), sam, q)
	if err != nil {
		d.t.Fatal(err)
	}
	return r.ID
}

func (d *den) expect(id int64, state State, note string) api.Recording {
	d.t.Helper()
	synctest.Wait()
	r, err := d.k.Recording(d.t.Context(), id)
	if err != nil || r.State != string(state) || r.Note != note {
		d.t.Errorf("%s: recording is %s %q (%v), want %s %q", time.Now().Format("15:04:05"), r.State, r.Note, err, state, note)
	}
	return r
}

// watch puts a person on a channel until stop is called.
func (d *den) watch(who model.Viewer, ch string) (stop func()) {
	d.t.Helper()
	src := d.guide.channels[ch].Variants[0].Source
	r, err := d.reel.Join(d.t.Context(), src, ch, func() (model.Grant, error) {
		return d.line.Claim(d.t.Context(), model.Claim{Use: model.UseLive, Source: src, Channel: ch, Key: ch, Title: d.guide.channels[ch].Name,
			Priority: model.PriPerson, Who: who, Take: true, Reason: who.Name + " switched."})
	})
	if err != nil {
		d.t.Fatal(err)
	}
	d.line.Watching(src, []model.Viewer{who})
	return r.Close
}

func must(q *api.RecordRequest) { q.Must = true }

func TestRecordsOnTime(t *testing.T) {
	inDen(t, func(d *den) {
		id := d.in("c:abc", time.Hour, 30*time.Minute, func(q *api.RecordRequest) { q.PadStart, q.PadStop = new(2), new(3) })
		if r, ok := d.k.Upcoming(); !ok || r.ID != id {
			t.Errorf("next is %+v", r)
		}
		time.Sleep(57 * time.Minute)
		d.expect(id, Scheduled, "")
		time.Sleep(4 * time.Minute)
		d.expect(id, Recording, "")
		if u := d.line.Status().Use; u.Use != model.UseRecording || u.Title != "Jeopardy" || u.Until.IsZero() {
			t.Errorf("the line says %+v", u)
		}
		if r, ok := d.k.Running(); !ok || r.ID != id {
			t.Error("nothing is running")
		}
		time.Sleep(33 * time.Minute)
		d.expect(id, Done, "")
		if u := d.line.Status(); u.Grant != "" {
			t.Error("the line is still in use")
		}
	})
}

func TestChannelThatIsAlreadyOnCostsNothing(t *testing.T) {
	inDen(t, func(d *den) {
		stop := d.watch(mila, "c:abc")
		id := d.in("c:abc", 5*time.Minute, 30*time.Minute)
		time.Sleep(10 * time.Minute)
		d.expect(id, Recording, "")
		if n, _ := d.reeled(); n != 1 || d.asked() != 0 {
			t.Errorf("%d openings, %d questions", n, d.asked())
		}
		// Mila leaves, the recording does not.
		d.line.Watching("live:ABC", nil)
		stop()
		time.Sleep(10 * time.Minute)
		d.expect(id, Recording, "")
		time.Sleep(16 * time.Minute)
		d.expect(id, Done, "")
	})
}

func TestTheOtherWayRoundARecordingLeavesPeopleTheirChannel(t *testing.T) {
	inDen(t, func(d *den) {
		id := d.in("c:abc", time.Minute, 10*time.Minute)
		time.Sleep(3 * time.Minute)
		defer d.watch(mila, "c:abc")()
		time.Sleep(10 * time.Minute)
		d.expect(id, Done, "")
		if u := d.line.Status().Use; u.Use == model.UseRecording || u.Source != "live:ABC" {
			t.Errorf("after the recording the line says %+v", u)
		}
	})
}

func TestSomebodyIsInTheWay(t *testing.T) {
	t.Run("they switch", func(t *testing.T) {
		inDen(t, func(d *den) {
			d.people.verdict, d.people.by = play.Record, []string{"ipad"}
			d.watch(mila, "c:espn")
			id := d.in("c:abc", time.Hour, 30*time.Minute)
			time.Sleep(49 * time.Minute)
			if d.asked() != 0 {
				t.Error("asked too early")
			}
			time.Sleep(12 * time.Minute)
			d.expect(id, Recording, "")
			if d.asked() != 1 || !slices.Equal(d.moved(), []string{"ipad c:abc"}) {
				t.Errorf("asked %d times, moved %v", d.asked(), d.moved())
			}
		})
	})
	t.Run("they skip it", func(t *testing.T) {
		inDen(t, func(d *den) {
			d.people.verdict = play.Skip
			d.watch(mila, "c:espn")
			id := d.in("c:abc", 20*time.Minute, 30*time.Minute)
			time.Sleep(30 * time.Minute)
			d.expect(id, Missed, "Skipped.")
			if d.line.Status().Use.Source != "live:ESPN" {
				t.Error("Mila was stopped")
			}
		})
	})
	t.Run("no answer: the person wins, and it starts when they leave", func(t *testing.T) {
		inDen(t, func(d *den) {
			stop := d.watch(mila, "c:espn")
			id := d.in("c:abc", 20*time.Minute, 30*time.Minute)
			time.Sleep(25 * time.Minute)
			d.expect(id, Waiting, "Waiting for Mila to finish")
			time.Sleep(5 * time.Minute)
			stop()
			time.Sleep(time.Minute)
			d.expect(id, Recording, "")
			time.Sleep(20 * time.Minute)
			d.expect(id, Partial, "Starts 11 minutes late. Mila was streaming.")
		})
	})
	t.Run("no answer all along", func(t *testing.T) {
		inDen(t, func(d *den) {
			d.watch(mila, "c:espn")
			id := d.in("c:abc", 20*time.Minute, 30*time.Minute)
			time.Sleep(51 * time.Minute)
			d.expect(id, Missed, "Mila was streaming.")
		})
	})
	t.Run("no answer, but it is a must", func(t *testing.T) {
		inDen(t, func(d *den) {
			d.watch(mila, "c:espn")
			id := d.in("c:abc", 20*time.Minute, 30*time.Minute, must)
			time.Sleep(21 * time.Minute)
			d.expect(id, Recording, "")
			if e := d.line.Status().Ended; len(e) != 1 || e[0].Reason != "Recording Jeopardy on ABC until 12:50 AM. Your place is saved." {
				t.Errorf("Mila was told %+v", e)
			}
		})
	})
	t.Run("one that nobody named says its hour, by the clock of the screen it stops", func(t *testing.T) {
		inDen(t, func(d *den) {
			d.k.o.Clock24 = func(profile string) bool { return profile == mila.Profile }
			d.watch(mila, "c:espn")
			d.in("c:abc", 20*time.Minute, 30*time.Minute, must, func(q *api.RecordRequest) { q.Title = "ABC" })
			time.Sleep(21 * time.Minute)
			if e := d.line.Status().Ended; len(e) != 1 || e[0].Reason != "Recording ABC until 00:50. Your place is saved." {
				t.Errorf("Mila was told %+v", e)
			}
		})
	})
	t.Run("somebody else took over since they said yes", func(t *testing.T) {
		inDen(t, func(d *den) {
			d.people.verdict, d.people.by = play.Record, []string{"ipad"}
			d.watch(mila, "c:espn")
			id := d.in("c:abc", 15*time.Minute, 30*time.Minute)
			time.Sleep(10 * time.Minute)
			d.people.set(play.NoAnswer)
			d.watch(sam, "c:arc")
			time.Sleep(6 * time.Minute)
			d.expect(id, Waiting, "Waiting for Sam to finish")
			if d.asked() != 2 {
				t.Errorf("asked %d times", d.asked())
			}
		})
	})
	t.Run("another app, and nobody answers, must or not", func(t *testing.T) {
		inDen(t, func(d *den) {
			d.tv.set(model.ExternalUse{ID: "tv", Source: "live:ESPN", Channel: "c:espn", Client: "Living room TV", Sharable: true})
			id := d.in("c:abc", 15*time.Minute, 30*time.Minute, must)
			time.Sleep(20 * time.Minute)
			d.expect(id, Waiting, "Waiting for Living room TV to finish")
			synctest.Wait()
			if d.tv.stops != 0 {
				t.Error("stopped the TV without a yes")
			}
			d.tv.set()
			time.Sleep(time.Minute)
			d.expect(id, Recording, "")
		})
	})
	t.Run("another app, and a grown-up says record it", func(t *testing.T) {
		inDen(t, func(d *den) {
			d.people.verdict, d.people.by = play.Record, []string{"desk"}
			d.tv.set(model.ExternalUse{ID: "tv", Source: "live:ESPN", Channel: "c:espn", Client: "Living room TV", Sharable: true})
			id := d.in("c:abc", 15*time.Minute, 30*time.Minute)
			time.Sleep(16 * time.Minute)
			d.expect(id, Recording, "")
			if len(d.moved()) != 0 {
				t.Errorf("moved %v, who only said yes", d.moved())
			}
		})
	})
	t.Run("the channel has an archive: nobody is asked", func(t *testing.T) {
		inDen(t, func(d *den) {
			stop := d.watch(mila, "c:espn")
			id := d.in("c:arc", 15*time.Minute, 30*time.Minute)
			time.Sleep(20 * time.Minute)
			d.expect(id, Waiting, "Will be saved from catch-up when nothing is streaming")
			time.Sleep(time.Hour)
			if _, n := d.reeled(); d.asked() != 0 || n != 0 {
				t.Errorf("asked %d times, fetched %d times", d.asked(), n)
			}
			stop()
			time.Sleep(90 * time.Second) // half of it, at ten times the speed
			stop = d.watch(mila, "c:espn")
			d.expect(id, Waiting, "Will be saved from catch-up when nothing is streaming")
			time.Sleep(10 * time.Minute)
			stop()
			time.Sleep(5 * time.Minute)
			d.expect(id, Done, "")
			if _, n := d.reeled(); n != 2 {
				t.Errorf("fetched %d times", n)
			}
		})
	})
	t.Run("the archive forgets first", func(t *testing.T) {
		inDen(t, func(d *den) {
			d.watch(mila, "c:espn")
			id := d.in("c:arc", 15*time.Minute, 30*time.Minute)
			time.Sleep(49 * time.Hour)
			d.expect(id, Missed, "It expired from catch-up before it could be saved.")
		})
	})
}

func TestKeepThis(t *testing.T) {
	past := func(d *den, ch string, ago, long time.Duration) (api.Recording, error) {
		start := time.Now().Add(-ago)
		return d.k.Add(d.t.Context(), sam, api.RecordRequest{Channel: ch, Title: "The Game", Start: start.Unix(), Stop: start.Add(long).Unix(), FromReel: true})
	}
	inDen(t, func(d *den) {
		stop := d.watch(mila, "c:espn")
		time.Sleep(time.Hour)
		r, err := past(d, "c:espn", 50*time.Minute, 20*time.Minute)
		if err != nil || r.State != "done" || r.Bytes == 0 {
			t.Errorf("all of it is on the reel: %+v, %v", r, err)
		}
		if r, err = past(d, "c:espn", 90*time.Minute, time.Hour); err != nil || r.State != "partial" || r.Note != "Starts 30 minutes late." {
			t.Errorf("half of it is: %+v, %v", r, err)
		}
		if _, err = past(d, "c:abc", 90*time.Minute, time.Hour); !errors.Is(err, errPast) {
			t.Errorf("none of it is: %v", err)
		}
		if r, err = past(d, "c:arc", 90*time.Minute, time.Hour); err != nil || r.State != "waiting" {
			t.Errorf("none of it is, but there is an archive: %+v, %v", r, err)
		}
		// What is on now, from its beginning to its end.
		r, err = past(d, "c:espn", 15*time.Minute, 30*time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Minute)
		d.expect(r.ID, Recording, "")
		time.Sleep(15 * time.Minute)
		d.expect(r.ID, Done, "")
		stop()
		if n := len(d.k.List(sam)); n != 4 {
			t.Errorf("%d recordings", n)
		}
	})
}

func TestInterruptions(t *testing.T) {
	t.Run("the server restarts in the middle", func(t *testing.T) {
		inDen(t, func(d *den) {
			id := d.in("c:abc", time.Minute, 30*time.Minute)
			time.Sleep(11 * time.Minute)
			d.stop()
			d.expect(id, Recording, "")
			time.Sleep(3 * time.Minute)
			d.start()
			time.Sleep(time.Minute)
			d.expect(id, Recording, "")
			time.Sleep(20 * time.Minute)
			d.expect(id, Partial, "Misses 3 minutes after 10 minutes. Tallylamp wasn't running then.")
		})
	})
	t.Run("the server was off all along", func(t *testing.T) {
		inDen(t, func(d *den) {
			id := d.in("c:abc", 10*time.Minute, 30*time.Minute)
			d.stop()
			time.Sleep(time.Hour)
			d.start()
			time.Sleep(time.Second)
			d.expect(id, Missed, "Tallylamp wasn't running then.")
		})
	})
	t.Run("the provider drops it, and one variant is broken", func(t *testing.T) {
		inDen(t, func(d *den) {
			id := d.in("c:abc", time.Minute, 30*time.Minute)
			time.Sleep(5 * time.Minute)
			d.reel.breakOff("live:ABC")
			time.Sleep(2 * time.Minute)
			d.expect(id, Recording, "")
			if src, _, _ := d.reel.OnAir(); src != "live:ABC2" {
				t.Errorf("goes on with %s", src)
			}
			time.Sleep(26 * time.Minute)
			d.expect(id, Done, "") // a few seconds are nobody's loss
		})
	})
	t.Run("the provider stays down", func(t *testing.T) {
		inDen(t, func(d *den) {
			d.reel.breakOff("live:ABC")
			d.reel.breakOff("live:ABC2")
			id := d.in("c:abc", time.Minute, 30*time.Minute)
			time.Sleep(32 * time.Minute)
			d.expect(id, Missed, "Couldn't reach the provider.")
			if n, _ := d.reeled(); n > 80 {
				t.Errorf("knocked %d times", n)
			}
		})
	})
	t.Run("an adult stops it", func(t *testing.T) {
		inDen(t, func(d *den) {
			id := d.in("c:abc", time.Minute, 30*time.Minute)
			time.Sleep(12 * time.Minute)
			if err := d.k.StopRunning(d.t.Context()); err != nil {
				t.Fatal(err)
			}
			d.watch(mila, "c:espn") // the line is free the moment it returns
			d.expect(id, Partial, "Ends 19 minutes early. Stopped at 12:12 AM.")
			time.Sleep(30 * time.Minute)
			d.expect(id, Partial, "Ends 19 minutes early. Stopped at 12:12 AM.")
		})
	})
	t.Run("it is stopped by hand", func(t *testing.T) {
		inDen(t, func(d *den) {
			id := d.in("c:abc", time.Minute, 30*time.Minute, func(q *api.RecordRequest) { q.PadStart = new(1) })
			if _, err := d.k.Stop(d.t.Context(), sam, id); err != errNotYet {
				t.Errorf("before it began: %v", err)
			}
			time.Sleep(12 * time.Minute)
			if r := d.expect(id, Recording, ""); r.Since != r.Start-60 {
				t.Errorf("since %d, want a minute before %d", r.Since, r.Start)
			}
			r, err := d.k.Stop(d.t.Context(), sam, id)
			if err != nil || r.State != "done" || r.Secs < 12*60-1 || r.Stop != time.Now().Unix() {
				t.Errorf("%+v, %v", r, err)
			}
			d.watch(mila, "c:espn") // the line is free the moment it returns
			time.Sleep(30 * time.Minute)
			d.expect(id, Done, "")
			if r, err := d.k.Stop(d.t.Context(), sam, id); err != nil || r.State != "done" || r.Secs < 12*60-1 {
				t.Errorf("again: %+v, %v", r, err)
			}
		})
	})
	t.Run("what is on is recorded from its start, as far as it is here", func(t *testing.T) {
		inDen(t, func(d *den) {
			d.watch(mila, "c:abc")
			on := time.Now()
			d.guide.programs["c:abc"] = []model.Program{{Title: "Jeopardy", Start: on.Add(-10 * time.Minute).Unix(), Stop: on.Add(20 * time.Minute).Unix()}}
			time.Sleep(5 * time.Minute)
			r, err := d.k.Add(d.t.Context(), sam, api.RecordRequest{Channel: "c:abc", Title: "Jeopardy", Stop: on.Add(20 * time.Minute).Unix()})
			if err != nil || r.Start != on.Unix() {
				t.Errorf("from %d, want %d; %v", r.Start, on.Unix(), err)
			}
		})
	})
	t.Run("it is stopped before there is anything of it", func(t *testing.T) {
		for name, series := range map[string]bool{"once": false, "every episode": true} {
			t.Run(name, func(t *testing.T) {
				inDen(t, func(d *den) {
					d.reel.breakOff("live:ABC")
					d.reel.breakOff("live:ABC2")
					r, err := d.k.Add(d.t.Context(), sam, api.RecordRequest{Channel: "c:abc", Title: "Now", Series: series})
					if now := time.Now().Unix(); err != nil || r.Start != now-20 || r.Stop != now+7200 {
						t.Fatalf("%+v, %v", r, err)
					}
					time.Sleep(5 * time.Second)
					if o, err := d.k.Add(d.t.Context(), sam, api.RecordRequest{Channel: "c:abc", Title: "Now"}); err != nil || o.ID != r.ID {
						t.Errorf("pressed twice: %+v, %v", o, err)
					}
					if r, err = d.k.Stop(d.t.Context(), sam, r.ID); err != nil || r.State != "missed" || r.Secs != 0 {
						t.Errorf("%+v, %v", r, err)
					}
					time.Sleep(time.Minute)
					if left := d.k.List(sam); len(left) != 0 {
						t.Errorf("it left %+v", left)
					}
				})
			})
		}
	})
	t.Run("stopped, and wanted all the same", func(t *testing.T) {
		inDen(t, func(d *den) {
			d.watch(mila, "c:abc")
			on := time.Now()
			d.guide.programs["c:abc"] = []model.Program{{Title: "Jeopardy", Start: on.Add(-10 * time.Minute).Unix(), Stop: on.Add(20 * time.Minute).Unix()}}
			time.Sleep(5 * time.Minute)
			q := api.RecordRequest{Channel: "c:abc", Title: "Jeopardy", Stop: on.Add(20 * time.Minute).Unix()}
			one, err := d.k.Add(d.t.Context(), sam, q)
			if err != nil {
				t.Fatal(err)
			}
			time.Sleep(time.Minute)
			if _, err = d.k.Stop(d.t.Context(), sam, one.ID); err != nil {
				t.Fatal(err)
			}
			time.Sleep(5 * time.Second)
			two, err := d.k.Add(d.t.Context(), sam, q)
			if err != nil || two.ID == one.ID || two.Stop != q.Stop {
				t.Fatalf("the rest of it is not recorded: %+v, %v", two, err)
			}
			time.Sleep(time.Minute)
			if o, err := d.k.Add(d.t.Context(), sam, q); err != nil || o.ID != two.ID {
				t.Errorf("and that one is asked for twice: %+v, %v", o, err)
			}
		})
	})
	t.Run("somebody takes the line from it", func(t *testing.T) {
		inDen(t, func(d *den) {
			id := d.in("c:abc", time.Minute, 30*time.Minute)
			time.Sleep(11 * time.Minute)
			d.watch(sam, "c:espn")
			time.Sleep(time.Minute)
			d.expect(id, Waiting, "Waiting for Sam to finish")
			time.Sleep(20 * time.Minute)
			d.expect(id, Partial, "Ends 20 minutes early. Sam was streaming.")
			if l := d.k.List(sam); len(l) != 1 || l[0].Secs < 9*60 || l[0].Secs > 12*60 {
				t.Errorf("says there are %d s, of ten minutes", l[0].Secs)
			}
		})
	})
	t.Run("and right after it began", func(t *testing.T) {
		inDen(t, func(d *den) {
			id := d.in("c:abc", time.Minute, 30*time.Minute)
			time.Sleep(time.Minute + 2*time.Second)
			d.expect(id, Recording, "")
			d.watch(sam, "c:espn")
			time.Sleep(6 * time.Second)
			d.expect(id, Waiting, "Waiting for Sam to finish")
		})
	})
	t.Run("a few seconds in the middle, and the archive has them", func(t *testing.T) {
		inDen(t, func(d *den) {
			id := d.in("c:arc", time.Minute, 30*time.Minute)
			time.Sleep(11 * time.Minute)
			stop := d.watch(sam, "c:espn")
			time.Sleep(12 * time.Second)
			stop()
			time.Sleep(time.Hour)
			d.expect(id, Done, "")
			if _, n := d.reeled(); n != 1 {
				t.Errorf("fetched %d times, want once", n)
			}
		})
	})
	t.Run("the picture is behind the clock: it stays for the last words", func(t *testing.T) {
		for name, next := range map[string]bool{"nothing after it": false, "another channel right after it": true} {
			t.Run(name, func(t *testing.T) {
				inDen(t, func(d *den) {
					d.reel.late = 15 * time.Second
					id := d.in("c:arc", time.Minute, 30*time.Minute)
					stop := time.Now().Add(31 * time.Minute)
					var other int64
					if next {
						other = d.in("c:abc", 31*time.Minute, 30*time.Minute)
					}
					time.Sleep(31*time.Minute + 5*time.Second)
					if next {
						d.expect(other, Recording, "")
						return
					}
					d.expect(id, Recording, "")
					time.Sleep(15 * time.Second)
					d.expect(id, Done, "")
					k, err := d.reel.Kept(t.Context(), id)
					if n := len(k.Stretches); err != nil || n != 1 || k.Stretches[0].To.Before(stop) {
						t.Errorf("it ends before %v: %+v, %v", stop, k.Stretches, err)
					}
					if d.line.Status().Use.Use != "" {
						t.Error("it still has the line")
					}
				})
			})
		}
	})
	t.Run("only the last of the padding is missing: nobody asks the archive", func(t *testing.T) {
		inDen(t, func(d *den) {
			id := d.in("c:arc", time.Minute, 30*time.Minute, func(q *api.RecordRequest) { q.PadStop = new(2) })
			time.Sleep(32*time.Minute + 45*time.Second)
			d.watch(sam, "c:espn") // 15 s before the padding ends
			time.Sleep(time.Hour)
			d.expect(id, Done, "")
			if _, n := d.reeled(); n != 0 {
				t.Errorf("fetched %d times", n)
			}
		})
	})
	t.Run("the disk fills up", func(t *testing.T) {
		inDen(t, func(d *den) {
			id := d.in("c:abc", time.Minute, 30*time.Minute)
			time.Sleep(11 * time.Minute)
			d.reel.setRoom(1 << 30)
			time.Sleep(time.Minute)
			d.expect(id, Partial, "Ends 20 minutes early. Server storage is full.")
			late := d.in("c:abc", time.Minute, 30*time.Minute)
			time.Sleep(2 * time.Minute)
			d.expect(late, Missed, "Server storage is full.")
		})
	})
	t.Run("the end moves while it runs", func(t *testing.T) {
		inDen(t, func(d *den) {
			id := d.in("c:abc", time.Minute, 10*time.Minute)
			time.Sleep(5 * time.Minute)
			if _, err := d.k.Update(d.t.Context(), sam, id, api.RecordRequest{Stop: time.Now().Add(20 * time.Minute).Unix()}); err != nil {
				t.Fatal(err)
			}
			time.Sleep(15 * time.Minute)
			d.expect(id, Recording, "")
			time.Sleep(6 * time.Minute)
			d.expect(id, Done, "")
		})
	})
}

func TestTwoAtOnce(t *testing.T) {
	inDen(t, func(d *den) {
		pad := func(q *api.RecordRequest) { q.PadStart, q.PadStop = new(5), new(5) }
		a := d.in("c:abc", 10*time.Minute, 30*time.Minute, pad)
		b := d.in("c:espn", 40*time.Minute, 30*time.Minute, pad)
		c := d.in("c:espn", 20*time.Minute, 5*time.Minute)
		if r := d.expect(c, Scheduled, ""); r.Clash != "Overlaps Jeopardy at 12:10 AM" {
			t.Errorf("clash %q", r.Clash)
		}
		if r := d.expect(b, Scheduled, ""); r.Clash != "" {
			t.Errorf("clash %q over padding", r.Clash)
		}
		time.Sleep(76 * time.Minute)
		d.expect(a, Done, "")
		d.expect(b, Done, "")
		d.expect(c, Missed, "Jeopardy was streaming.")
		if d.asked() != 0 {
			t.Error("people were asked about two recordings")
		}
	})
}

// "Record" on a program of which a stretch is booked records the whole program, also when both begin at the same moment,
// and the stretch stays. Both come from the one connection. What is booked for all of it already is the answer itself.
func TestTheWholeOfWhatIsBookedInPart(t *testing.T) {
	inDen(t, func(d *den) {
		from := time.Now().Add(10 * time.Minute).Unix()
		add := func(title string, minutes int64) api.Recording {
			t.Helper()
			r, err := d.k.Add(d.t.Context(), sam, api.RecordRequest{Channel: "c:abc", Title: title, Start: from, Stop: from + minutes*60})
			if err != nil {
				t.Fatal(err)
			}
			return r
		}
		part := add("First fifteen minutes", 15)
		whole := add("Jeopardy", 90)
		if whole.ID == part.ID || whole.Had || whole.Warn || whole.Say != "Jeopardy will be recorded." {
			t.Errorf("the whole program: %+v", whole)
		}
		if again := add("Jeopardy", 90); again.ID != whole.ID || !again.Had {
			t.Errorf("asked twice: %+v", again)
		}
		if len(d.k.List(sam)) != 2 {
			t.Errorf("%d recordings", len(d.k.List(sam)))
		}
		time.Sleep(105 * time.Minute)
		d.expect(part.ID, Done, "")
		d.expect(whole.ID, Done, "")
	})
}

// The player asks for what is on by no hour of its own: a stretch of it that somebody runs under the program's name is not
// the program.
func TestWhatIsOnWhileAStretchOfItRuns(t *testing.T) {
	inDen(t, func(d *den) {
		now := time.Now()
		d.guide.set("c:abc", model.Program{Title: "Jeopardy", Start: now.Unix(), Stop: now.Add(time.Hour).Unix()})
		short, err := d.k.Add(d.t.Context(), sam, api.RecordRequest{Channel: "c:abc", Title: "Jeopardy", Start: now.Unix(), Stop: now.Add(15 * time.Minute).Unix()})
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Minute)
		here := func(stop int64) api.Recording {
			t.Helper()
			r, err := d.k.Add(d.t.Context(), sam, api.RecordRequest{Channel: "c:abc", Title: "Jeopardy", Stop: stop, FromReel: true})
			if err != nil {
				t.Fatal(err)
			}
			return r
		}
		whole := here(now.Add(time.Hour).Unix())
		if whole.ID == short.ID || whole.Had {
			t.Errorf("the whole of what is on: %+v", whole)
		}
		if again := here(now.Add(time.Hour).Unix()); again.ID != whole.ID || !again.Had {
			t.Errorf("asked twice: %+v", again)
		}
		if len(d.k.List(sam)) != 2 {
			t.Errorf("%d recordings", len(d.k.List(sam)))
		}
	})
}

func TestAGameThatMoves(t *testing.T) {
	inDen(t, func(d *den) {
		game := func(ch, src string) model.Event {
			return model.Event{Key: "e:game", Title: "Devils at Rangers", Feeds: []model.Feed{{Channel: ch, Source: model.SourceID(src)}}}
		}
		d.guide.event = game("c:abc", "live:ABC")
		id := d.in("", time.Hour, 30*time.Minute, func(q *api.RecordRequest) { q.Event, q.Title = "e:game", "" })
		if r := d.expect(id, Scheduled, ""); r.Channel != "c:abc" || r.Card.Title != "Devils at Rangers" {
			t.Errorf("%+v", r)
		}
		time.Sleep(30 * time.Minute)
		d.guide.mu.Lock()
		d.guide.event = game("c:espn", "live:ESPN")
		d.guide.mu.Unlock()
		time.Sleep(61 * time.Minute)
		if r := d.expect(id, Done, ""); r.Channel != "c:espn" {
			t.Errorf("recorded %s", r.Channel)
		}
	})
}

func TestSeries(t *testing.T) {
	inDen(t, func(d *den) {
		show := func(in time.Duration, sub string) model.Program {
			at := time.Now().Add(in)
			return model.Program{Start: at.Unix(), Stop: at.Add(time.Hour).Unix(), Title: "The Lamp", Sub: sub}
		}
		first, second := show(2*time.Hour, "One"), show(26*time.Hour, "Two")
		d.guide.set("c:abc", first, second)
		r, err := d.k.Add(d.t.Context(), sam, api.RecordRequest{Channel: "c:abc", Title: "The Lamp", Start: first.Start, Stop: first.Stop, Series: true, PadStop: new(5)})
		if err != nil || r.Series == 0 {
			t.Fatalf("%+v, %v", r, err)
		}
		list := func() (out []string) {
			for _, r := range d.k.List(sam) {
				out = append(out, r.Card.Sub+" "+time.Unix(r.Start, 0).UTC().Format("2 15:04"))
			}
			return out
		}
		if got := list(); !slices.Equal(got, []string{"One 1 02:00", "Two 2 02:00"}) {
			t.Fatalf("scheduled %v", got)
		}
		// The guide changes its mind about the second one, and has a third.
		second.Start, second.Stop = second.Start+1800, second.Stop+1800
		third := show(50*time.Hour, "Three")
		d.guide.set("c:abc", first, second, third)
		d.k.GuideChanged(d.t.Context())
		if got := list(); !slices.Equal(got, []string{"One 1 02:00", "Two 2 02:30", "Three 3 02:00"}) {
			t.Errorf("after the guide moved %v", got)
		}
		// Cancelled once is cancelled, however often the guide comes in.
		if err := d.k.Remove(d.t.Context(), sam, d.k.List(sam)[1].ID, ""); err != nil {
			t.Fatal(err)
		}
		d.k.GuideChanged(d.t.Context())
		if got := list(); !slices.Equal(got, []string{"One 1 02:00", "Three 3 02:00"}) {
			t.Errorf("after cancelling one %v", got)
		}
		// An empty guide is a failed one, not the end of the show.
		d.guide.set("c:abc")
		d.k.GuideChanged(d.t.Context())
		if got := list(); len(got) != 2 {
			t.Errorf("after an empty guide %v", got)
		}
		// But a guide that shows something else in that hour is right.
		other := third
		other.Title = "News"
		d.guide.set("c:abc", first, second, other)
		d.k.GuideChanged(d.t.Context())
		if got := list(); !slices.Equal(got, []string{"One 1 02:00"}) {
			t.Errorf("after the third was dropped %v", got)
		}
		time.Sleep(3*time.Hour + 11*time.Minute) // after ten at night it goes on ten minutes longer
		if err := d.k.RemoveRule(d.t.Context(), sam, r.Series, ""); err != nil {
			t.Fatal(err)
		}
		if got := d.k.List(sam); len(got) != 1 || got[0].State != "done" {
			t.Errorf("ending the series left %+v", got)
		}
	})
}

func TestAddChecks(t *testing.T) {
	inDen(t, func(d *den) {
		now := time.Now()
		add := func(who model.Viewer, q api.RecordRequest) error {
			_, err := d.k.Add(d.t.Context(), who, q)
			return err
		}
		ok := api.RecordRequest{Channel: "c:abc", Title: "X", Start: now.Add(time.Hour).Unix(), Stop: now.Add(2 * time.Hour).Unix()}
		for name, c := range map[string]struct {
			mod  func(*api.RecordRequest)
			want error
		}{
			"backwards":   {func(q *api.RecordRequest) { q.Stop = q.Start - 1 }, errTimes},
			"for ever":    {func(q *api.RecordRequest) { q.Stop = q.Start + 86400 }, errTimes},
			"before time": {func(q *api.RecordRequest) { q.Start = -5 }, errTimes},
			"no channel":  {func(q *api.RecordRequest) { q.Channel = "c:nope" }, errChannel},
			"no game":     {func(q *api.RecordRequest) { q.Event = "e:nope" }, errChannel},
		} {
			q := ok
			c.mod(&q)
			if err := add(sam, q); !errors.Is(err, c.want) {
				t.Errorf("%s: %v", name, err)
			}
		}
		d.guide.hidden = "c:abc"
		if err := add(mila, ok); !errors.Is(err, errKids) {
			t.Errorf("a kid records a hidden channel: %v", err)
		}
		seen := d.in("c:abc", 3*time.Hour, time.Hour)
		if len(d.k.List(mila)) != 0 || len(d.k.List(sam)) != 1 {
			t.Error("a kid sees a recording of a hidden channel")
		}
		if err := d.k.Remove(d.t.Context(), sam, seen, ""); err != nil || len(d.k.List(sam)) != 0 {
			t.Errorf("still there after removing it: %v", err)
		}
		d.guide.hidden = ""
		late, err := d.k.put(d.t.Context(), Rec{Channel: "c:abc", Title: "Late Toon", Age: 17, State: Done, Start: time.Now(), Stop: time.Now().Add(time.Hour)})
		if err != nil || len(d.k.List(mila)) != 0 || len(d.k.List(sam)) != 1 {
			t.Errorf("a kid sees what was recorded from the night of a kids' channel, or an adult does not: %v", err)
		}
		if err := d.k.Remove(d.t.Context(), sam, late.ID, ""); err != nil {
			t.Fatal(err)
		}
		// Asking twice, a kid's must-have, and padding out of this world.
		ok.Must, ok.PadStart, ok.PadStop = true, new(-5), new(1<<30)
		if err := errors.Join(add(mila, ok), add(mila, ok)); err != nil {
			t.Fatal(err)
		}
		l := d.k.List(sam)
		if r := d.store.recs[l[0].ID]; len(l) != 1 || l[0].Must || r.PadStart != 0 || r.PadStop != mostPad {
			t.Errorf("%+v", r)
		}
		// Every recording takes the line when it begins: a kid gets three, and no rule for every night.
		at := func(n int) api.RecordRequest {
			q := ok
			q.PadStart, q.PadStop, q.Start, q.Stop = new(0), new(0), ok.Start+int64(n)*7200, ok.Stop+int64(n)*7200
			return q
		}
		every, long := at(3), at(3)
		every.Series, long.Stop = true, long.Start+5*3600
		for name, q := range map[string]api.RecordRequest{"every episode": every, "a whole day": long} {
			if err := add(mila, q); !errors.Is(err, errKids) {
				t.Errorf("a kid, %s: %v", name, err)
			}
		}
		if err := errors.Join(add(mila, at(1)), add(mila, at(2))); err != nil {
			t.Errorf("a kid's second and third: %v", err)
		}
		if err := add(mila, at(3)); !errors.Is(err, errEnough) {
			t.Errorf("a kid's fourth: %v", err)
		}
		if err := errors.Join(add(mila, at(2)), add(sam, at(3))); err != nil {
			t.Errorf("one that is there already, and a grown-up's: %v", err)
		}
	})
}

// ---- fakes ----

type fakeStore struct {
	mu    sync.Mutex
	next  int64
	recs  map[int64]Rec
	rules map[int64]Rule
	seen  []Viewing
	blind error // Viewings fails
}

func (s *fakeStore) Recordings(context.Context) (out []Rec, _ error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.recs {
		out = append(out, r)
	}
	return out, nil
}
func (s *fakeStore) SaveRecording(_ context.Context, r Rec) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.ID == 0 {
		s.next++
		r.ID = s.next
	}
	s.recs[r.ID] = r
	return r.ID, nil
}
func (s *fakeStore) DeleteRecording(_ context.Context, id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.recs, id)
	return nil
}
func (s *fakeStore) Rules(context.Context) (out []Rule, _ error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.rules {
		out = append(out, r)
	}
	return out, nil
}
func (s *fakeStore) SaveRule(_ context.Context, r Rule) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.ID == 0 {
		s.next++
		r.ID = s.next
	}
	s.rules[r.ID] = r
	return r.ID, nil
}
func (s *fakeStore) Viewings(context.Context) ([]Viewing, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.seen), s.blind
}
func (s *fakeStore) DeleteRule(_ context.Context, id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.rules, id)
	return nil
}

type fakeGuide struct {
	mu       sync.Mutex
	channels map[string]model.Channel
	programs map[string][]model.Program
	event    model.Event
	hidden   string
	locked   string
}

func (g *fakeGuide) Shut(who model.Viewer, key string) bool {
	return who.Shut && key == g.locked && key != who.Opened
}
func (g *fakeGuide) set(ch string, ps ...model.Program) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.programs[ch] = ps
}
func (g *fakeGuide) Channel(k string) (model.Channel, bool) { c, ok := g.channels[k]; return c, ok }
func (g *fakeGuide) Event(k string) (model.Event, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.event, k != "" && g.event.Key == k
}
func (g *fakeGuide) Suits(profile string, p model.Program) bool { return profile != "p2" || p.Age < 14 }
func (g *fakeGuide) Allowed(profile, key string) bool           { return profile != "p2" || key != g.hidden }
func (g *fakeGuide) Programs(ch string, from, to time.Time) (out []model.Program) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, p := range g.programs[ch] {
		if p.Stop > from.Unix() && p.Start < to.Unix() {
			out = append(out, p)
		}
	}
	return out
}

func (g *fakeGuide) Listings(ch string, from, to time.Time) []model.Program {
	return g.Programs(ch, from, to)
}

// fakePeople answer at once.
type fakePeople struct {
	on      string // what is on some screen
	line    *line.Line
	guide   *fakeGuide
	mu      sync.Mutex
	verdict play.Verdict
	by      []string
	asks    int
	moved   []string
	hold    chan struct{} // when set, the answer waits for it
	lengths map[int64]float64
}

func (p *fakePeople) Measured(_ context.Context, id int64, secs float64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.lengths == nil {
		p.lengths = map[int64]float64{}
	}
	p.lengths[id] = secs
}

func (p *fakePeople) set(v play.Verdict) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.verdict = v
}
func (p *fakePeople) Sources(ch string) (out []model.SourceID) {
	for _, v := range p.guide.channels[ch].Variants {
		out = append(out, v.Source)
	}
	return out
}
func (p *fakePeople) AskAboutRecording(context.Context, play.Due) (play.Verdict, []string) {
	p.mu.Lock()
	p.asks++
	hold := p.hold
	p.mu.Unlock()
	if hold != nil {
		<-hold
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.verdict, p.by
}
func (p *fakePeople) Watches(key string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return key == p.on
}
func (p *fakePeople) Move(screen, ch string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.moved = append(p.moved, screen+" "+ch)
}

// asked waits for everything to settle and says how often people were asked.
func (d *den) asked() int {
	synctest.Wait()
	d.people.mu.Lock()
	defer d.people.mu.Unlock()
	return d.people.asks
}

// moved are the screens that were sent somewhere.
func (d *den) moved() []string {
	synctest.Wait()
	d.people.mu.Lock()
	defer d.people.mu.Unlock()
	return slices.Clone(d.people.moved)
}

// reeled are the openings and the fetches from the archive so far.
func (d *den) reeled() (opens, fetches int) {
	synctest.Wait()
	d.reel.mu.Lock()
	defer d.reel.mu.Unlock()
	return d.reel.opens, d.reel.fetches
}

type fakeEngine struct {
	mu    sync.Mutex
	uses  []model.ExternalUse
	stops int
}

func (e *fakeEngine) set(u ...model.ExternalUse) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.uses = u
}
func (e *fakeEngine) Name() string { return "fake" }
func (e *fakeEngine) InUse(context.Context) ([]model.ExternalUse, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.uses), nil
}
func (e *fakeEngine) Stop(context.Context, string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.stops++
	e.uses = nil
	return nil
}

// fakeReel is a reel in minutes instead of megabytes: it knows what was on when.
type fakeReel struct {
	mu      sync.Mutex
	cur     *run
	runs    []*run // everything that was ever on the reel
	pins    map[int64]pinned
	broken  map[model.SourceID]bool
	room    int64
	opens   int
	fetches int
	second  bool          // something was opened while something else was open
	empty   bool          // the archive answers and has nothing
	late    time.Duration // what comes in live was on air this long before
	wg      sync.WaitGroup
}

type pinned struct {
	channel  string
	from, to time.Time
}

// run is one unbroken stretch. A fetch from the archive runs at ten times the speed.
type run struct {
	src      model.SourceID
	channel  string
	from     time.Time // broadcast time
	began    time.Time // real time
	end      time.Time // real time, zero while it runs
	speed    time.Duration
	readers  int
	over     chan struct{}
	overOnce sync.Once
}

func newReel() *fakeReel {
	return &fakeReel{pins: map[int64]pinned{}, broken: map[model.SourceID]bool{}, room: 100 << 30}
}

func (r *run) edge() time.Time {
	end := r.end
	if end.IsZero() {
		end = time.Now()
	}
	return r.from.Add(end.Sub(r.began) * r.speed)
}

func (f *fakeReel) setRoom(n int64) { f.mu.Lock(); f.room = n; f.mu.Unlock() }

func (f *fakeReel) breakOff(src model.SourceID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.broken[src] = true
	if f.cur != nil && f.cur.src == src {
		f.cur.overOnce.Do(func() { close(f.cur.over) })
	}
}

func (f *fakeReel) Join(_ context.Context, src model.SourceID, ch string, g func() (model.Grant, error)) (model.LiveReader, error) {
	f.mu.Lock()
	if c := f.cur; c != nil && c.src == src {
		c.readers++
		f.mu.Unlock()
		return &tape{reel: f, run: c}, nil
	}
	f.mu.Unlock()
	return f.start(src, ch, time.Time{}, 1, g)
}

func (f *fakeReel) start(src model.SourceID, ch string, from time.Time, speed time.Duration, g func() (model.Grant, error)) (model.LiveReader, error) {
	grant, err := g()
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.opens++
	if f.empty && !from.IsZero() {
		go grant.Release()
		return nil, model.ErrGone
	}
	for _, r := range f.runs {
		if r.end.IsZero() {
			f.second = true
		}
	}
	if f.broken[src] {
		go grant.Release()
		return nil, model.ErrUnavailable
	}
	c := &run{src: src, channel: ch, from: from, began: time.Now(), speed: speed, readers: 1, over: make(chan struct{})}
	if from.IsZero() {
		c.from = c.began.Add(-f.late)
		f.cur = c
	}
	f.runs = append(f.runs, c)
	f.wg.Go(func() {
		select {
		case <-grant.Revoked():
		case <-c.over:
		}
		f.mu.Lock()
		c.end = time.Now()
		if f.cur == c {
			f.cur = nil
		}
		f.mu.Unlock()
		grant.Release()
	})
	return &tape{reel: f, run: c}, nil
}

func (f *fakeReel) OnAir() (model.SourceID, string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.cur == nil {
		return "", "", false
	}
	return f.cur.src, f.cur.channel, true
}

func (f *fakeReel) Span(ch string) (out []model.Stretch) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range f.runs {
		if r.channel == ch {
			out = append(out, model.Stretch{From: r.from, To: r.edge()})
		}
	}
	return out
}

func (f *fakeReel) Catchup(_ context.Context, src model.SourceID, ch string, from, _ time.Time, g func() (model.Grant, error)) (model.LiveReader, error) {
	return f.start(src, ch, from, 10, func() (model.Grant, error) {
		grant, err := g()
		if err == nil {
			f.mu.Lock()
			f.fetches++
			f.mu.Unlock()
		}
		return grant, err
	})
}

func (f *fakeReel) Pin(_ context.Context, id int64, ch string, from, to time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pins[id] = pinned{ch, from, to}
	return nil
}

func (f *fakeReel) Kept(_ context.Context, id int64) (Kept, error) {
	f.mu.Lock()
	p, ok := f.pins[id]
	f.mu.Unlock()
	if !ok {
		return Kept{}, ErrNotFound
	}
	var k Kept
	for _, s := range f.Span(p.channel) {
		if a, b := latest(s.From, p.from), earliest(s.To, p.to); a.Before(b) {
			k.Stretches = append(k.Stretches, model.Stretch{From: a, To: b})
			k.Bytes += int64(b.Sub(a).Seconds()) * 500_000
		}
	}
	return k, nil
}

func (f *fakeReel) Finish(context.Context, int64) error { return nil }

func (f *fakeReel) Belong(context.Context, []Rec, func(a, b string) bool) {}

func (f *fakeReel) Unpin(_ context.Context, id int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.pins, id)
	return nil
}

func (f *fakeReel) OpenKept(context.Context, int64) (model.LiveReader, error) {
	return nil, ErrNotFound
}

func (f *fakeReel) Room() (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.room, nil
}

type tape struct {
	reel *fakeReel
	run  *run
	once sync.Once
}

func (t *tape) Playlist(context.Context, io.Writer) error { return nil }
func (t *tape) Segment(context.Context, string) (io.ReadSeekCloser, error) {
	return nil, ErrNotFound
}
func (t *tape) Window() (time.Time, time.Time) {
	t.reel.mu.Lock()
	defer t.reel.mu.Unlock()
	return t.run.from, t.run.edge()
}
func (t *tape) Quality() model.Quality { return model.Quality{} }
func (t *tape) Close() {
	t.once.Do(func() {
		t.reel.mu.Lock()
		defer t.reel.mu.Unlock()
		if t.run.readers--; t.run.readers == 0 {
			if t.reel.cur == t.run {
				t.reel.cur = nil
			}
			t.run.overOnce.Do(func() { close(t.run.over) })
		}
	})
}

// Whether a booking was asked for as a program goes by what was asked, not by what it is called: hours somebody chose and
// named after the show are a stretch of it, and the player's late "Record" is the show's own.
func TestWhatIsAskedForAsAProgram(t *testing.T) {
	inDen(t, func(d *den) {
		now := time.Now()
		start, stop := now.Add(-10*time.Minute).Unix(), now.Add(50*time.Minute).Unix()
		d.guide.set("c:abc", model.Program{Title: "Jeopardy", Start: start, Stop: stop})
		add := func(from, to int64) api.Recording {
			t.Helper()
			r, err := d.k.Add(d.t.Context(), sam, api.RecordRequest{Channel: "c:abc", Title: "Jeopardy", Start: from, Stop: to, FromReel: true})
			if err != nil {
				t.Fatal(err)
			}
			return r
		}
		byHand := add(stop-15*60, stop)
		if byHand.OfProgram {
			t.Errorf("hours of somebody's own: %+v", byHand)
		}
		player := add(0, stop) // what is on now, from where the screen is
		if !player.OfProgram || player.ID == byHand.ID || player.Start <= start {
			t.Errorf("the player's late press: %+v", player)
		}
		// New hours are somebody's own.
		later, err := d.k.Update(d.t.Context(), sam, byHand.ID, api.RecordRequest{Start: stop - 10*60, Stop: stop})
		if err != nil || later.OfProgram {
			t.Errorf("%+v %v", later, err)
		}
		d.guide.set("c:espn", model.Program{Title: "Jeopardy", Start: stop, Stop: stop + 3600})
		whole, err := d.k.Add(d.t.Context(), sam, api.RecordRequest{Channel: "c:espn", Title: "Jeopardy", Start: stop, Stop: stop + 3600})
		if err != nil || !whole.OfProgram {
			t.Fatalf("a program's own hours: %+v %v", whole, err)
		}
		moved, err := d.k.Update(d.t.Context(), sam, whole.ID, api.RecordRequest{Start: stop + 45*60, Stop: stop + 3600})
		if err != nil || moved.OfProgram {
			t.Errorf("after it was moved by hand: %+v %v", moved, err)
		}
	})
}

// A stretch named after the show that keeps everything the player's press asks for serves it, and is the show's from then
// on: the screen would go on offering "Record" otherwise, with nothing left to book.
func TestAStretchThatServesAPressIsThePrograms(t *testing.T) {
	inDen(t, func(d *den) {
		now := time.Now()
		start, stop := now.Add(-30*time.Minute).Unix(), now.Add(30*time.Minute).Unix()
		d.guide.set("c:abc", model.Program{Title: "Jeopardy", Start: start, Stop: stop})
		defer d.watch(sam, "c:abc")() // what the reel has of the program begins here
		time.Sleep(time.Minute)
		stretch, err := d.k.Add(d.t.Context(), sam, api.RecordRequest{Channel: "c:abc", Title: "Jeopardy", Start: now.Add(-5 * time.Minute).Unix(), Stop: stop, FromReel: true})
		if err != nil || stretch.OfProgram {
			t.Fatalf("%+v %v", stretch, err)
		}
		got, err := d.k.Add(d.t.Context(), sam, api.RecordRequest{Channel: "c:abc", Title: "Jeopardy", Stop: stop, FromReel: true})
		if err != nil || got.ID != stretch.ID || !got.Had || !got.OfProgram {
			t.Errorf("%+v %v", got, err)
		}
	})
}

// The episode before, still running over its end, is no answer to "Record" on the one that is on now.
func TestTheNextEpisodeIsNotTheOneThatRunsOver(t *testing.T) {
	inDen(t, func(d *den) {
		now := time.Now()
		before := d.in("c:abc", time.Minute, 29*time.Minute, func(q *api.RecordRequest) { q.PadStop = new(10) })
		time.Sleep(32 * time.Minute)
		d.guide.set("c:abc", model.Program{Title: "Jeopardy", Start: now.Add(30 * time.Minute).Unix(), Stop: now.Add(time.Hour).Unix()})
		r, err := d.k.Add(d.t.Context(), sam, api.RecordRequest{Channel: "c:abc", Title: "Jeopardy", Stop: now.Add(time.Hour).Unix(), FromReel: true})
		if err != nil || r.ID == before || r.Had {
			t.Errorf("%+v %v", r, err)
		}
	})
}

// A game is recorded on the feed that already has something booked at those hours: one connection serves both there, and
// on another feed one of the two would be lost. Not away from a feed that somebody is watching, nor onto a locked one.
func TestAGameIsRecordedBesideWhatIsBooked(t *testing.T) {
	game := model.Event{Key: "e:game", Title: "Devils at Rangers", Feeds: []model.Feed{{Channel: "c:abc", Source: "live:ABC"}, {Channel: "c:espn", Source: "live:ESPN"}}}
	for name, c := range map[string]struct {
		booked, watched, locked string
		from                    time.Duration // when the game begins, from now
		want                    string
	}{
		"nothing is booked":                 {want: "c:abc", from: time.Hour},
		"a stretch on the second feed":      {booked: "c:espn", want: "c:espn", from: time.Hour},
		"on now, nobody watching":           {booked: "c:espn", want: "c:espn"},
		"on now, the first feed is watched": {booked: "c:espn", watched: "c:abc", want: "c:abc"},
		"watched, but the game is to come":  {booked: "c:espn", watched: "c:abc", want: "c:espn", from: time.Hour},
		"the booked feed is locked":         {booked: "c:espn", locked: "c:espn", want: "c:abc", from: time.Hour},
		"booked on a channel of its own":    {booked: "c:arc", want: "c:abc", from: time.Hour},
	} {
		t.Run(name, func(t *testing.T) {
			inDen(t, func(d *den) {
				d.guide.event, d.guide.locked = game, c.locked
				now := time.Now()
				from, to := now.Add(c.from).Unix(), now.Add(c.from+3*time.Hour).Unix()
				var stretch int64
				if c.booked != "" {
					stretch = d.in(c.booked, c.from+time.Hour, 15*time.Minute, func(q *api.RecordRequest) { q.Title = "Opening quarter" })
				}
				if c.watched != "" {
					defer d.watch(sam, c.watched)()
					synctest.Wait()
				}
				who := sam
				who.Shut = c.locked != ""
				r, err := d.k.Add(d.t.Context(), who, api.RecordRequest{Channel: "c:abc", Event: game.Key, Start: from, Stop: to})
				if err != nil {
					t.Fatal(err)
				}
				if r.Channel != c.want {
					t.Errorf("on %s, want %s", r.Channel, c.want)
				}
				if c.booked == c.want && c.booked != "" {
					if s, err := d.k.Recording(d.t.Context(), stretch); err != nil || s.Clash != "" || r.Clash != "" {
						t.Errorf("both from one connection: %q and %q %v", s.Clash, r.Clash, err)
					}
				}
			})
		})
	}
}
