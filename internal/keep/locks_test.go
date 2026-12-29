package keep

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/play"
)

// On a screen where nobody typed the PIN a recording of a locked channel is there, and says
// nothing about what it is.
func TestRecordingsOfALockedChannel(t *testing.T) {
	inDen(t, func(d *den) {
		id := d.in("c:abc", 3*time.Hour, time.Hour)
		d.guide.locked = "c:abc"
		shut := sam
		shut.Shut = true
		open := d.k.List(sam)[0]
		l := d.k.List(shut)
		if len(l) != 1 || l[0].Card.Title != "Locked" || l[0].Card.Lock != api.LockShut || l[0].Card.Sub != l[0].Name || l[0].About != "" || l[0].Plan != "" {
			t.Fatalf("shut: %+v", l)
		}
		if open.Card.Title == "Locked" || open.Card.Lock != api.LockOpen {
			t.Errorf("on a grown-up's own screen: %+v", open.Card)
		}
		with := shut
		with.Opened = keyOf(id) // the PIN was typed for this one
		if got := d.k.List(with)[0].Card.Title; got != open.Card.Title {
			t.Errorf("opened, it is %q", got)
		}
		q := api.RecordRequest{Channel: "c:abc", Title: "x", Start: time.Now().Add(9 * time.Hour).Unix(), Stop: time.Now().Add(10 * time.Hour).Unix()}
		if _, err := d.k.Add(t.Context(), shut, q); !errors.Is(err, play.ErrShut) {
			t.Errorf("recording it: %v", err)
		}
		if _, err := d.k.Update(t.Context(), shut, id, q); !errors.Is(err, play.ErrShut) {
			t.Errorf("changing it: %v", err)
		}
		if _, err := d.k.TrySeries(shut, api.SeriesRule{Channel: "c:abc", Title: "The Show"}, false); !errors.Is(err, play.ErrShut) {
			t.Errorf("trying a series: %v", err)
		}
		if _, err := d.k.AddSeries(t.Context(), sam, api.SeriesRule{Channel: "c:abc", Title: "The Show"}, false); err != nil {
			t.Fatal(err)
		}
		if s := d.k.Series(shut, false); len(s) != 1 || s[0].Title != "Locked" || s[0].Rule.Title != "Locked" || s[0].Say != "" {
			t.Errorf("its series: %+v", s)
		}
	})
}

// What somebody pressed is what the PIN is typed for on a screen that asks every time: the recording, the
// channel it is of, or the game. Each of them lets through whatever can be done with a recording, and a refusal
// names one that does.
func TestThePINForWhatWasPressed(t *testing.T) {
	const game = "e:20261226:harbor-tide"
	inDen(t, func(d *den) {
		d.guide.event = model.Event{Key: game, Title: "Harbor at Tide", Feeds: []model.Feed{{Channel: "c:abc"}}}
		id := d.in("c:abc", 3*time.Hour, time.Hour, func(q *api.RecordRequest) { q.Event = game })
		begun := d.in("c:abc", 0, time.Hour)
		rule, err := d.k.AddSeries(d.t.Context(), sam, api.SeriesRule{Channel: "c:abc", Title: "The Show"}, false)
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Minute)
		d.guide.locked = "c:abc"
		room := sam
		room.Shut = true
		later := api.RecordRequest{Channel: "c:abc", Title: "x", Start: time.Now().Add(9 * time.Hour).Unix(), Stop: time.Now().Add(10 * time.Hour).Unix()}
		of := later
		of.Channel, of.Event = game, game // as the app sends it
		show := api.SeriesRule{Channel: "c:abc", Title: "Another Show"}
		for name, c := range map[string]struct {
			keys []string // what lets it through, the one of the answer first
			do   func(who model.Viewer) error
		}{
			"keeping it":       {[]string{keyOf(id), "c:abc", game}, func(who model.Viewer) error { _, err := d.k.Hold(d.t.Context(), who, id, true); return err }},
			"changing it":      {[]string{keyOf(id), "c:abc", game}, func(who model.Viewer) error { _, err := d.k.Update(d.t.Context(), who, id, later); return err }},
			"stopping one":     {[]string{keyOf(begun), "c:abc"}, func(who model.Viewer) error { _, err := d.k.Stop(d.t.Context(), who, begun); return err }},
			"recording":        {[]string{"c:abc"}, func(who model.Viewer) error { _, err := d.k.Add(d.t.Context(), who, later); return err }},
			"recording a game": {[]string{game, "c:abc"}, func(who model.Viewer) error { _, err := d.k.Add(d.t.Context(), who, of); return err }},
			"trying a series":  {[]string{"c:abc"}, func(who model.Viewer) error { _, err := d.k.TrySeries(who, show, false); return err }},
			"making a series":  {[]string{"c:abc"}, func(who model.Viewer) error { _, err := d.k.AddSeries(d.t.Context(), who, show, false); return err }},
			"changing a series": {[]string{"c:abc"}, func(who model.Viewer) error {
				_, err := d.k.EditSeries(d.t.Context(), who, rule.ID, api.SeriesRule{Channel: "c:abc", Title: "The Show", Every: true}, false)
				return err
			}},
			"moving a series": {[]string{"c:abc"}, func(who model.Viewer) error {
				_, err := d.k.EditSeries(d.t.Context(), who, rule.ID, api.SeriesRule{Channel: "c:espn", Title: "The Show"}, false)
				return err
			}},
			"one all the same": {[]string{"c:abc"}, func(who model.Viewer) error { _, err := d.k.Anyway(d.t.Context(), who, rule.ID, 1); return err }},
		} {
			d.k.changeRuleChannel(t, rule.ID, "c:abc") // one of them has moved it
			_, body := play.Explain(c.do(room))
			if body.Code != "locked" || body.Key != c.keys[0] {
				t.Errorf("%s without the PIN: %+v, want the key %s", name, body, c.keys[0])
			}
			for _, key := range c.keys {
				with := room
				with.Opened = key
				if err := c.do(with); errors.Is(err, play.ErrShut) {
					t.Errorf("%s with the PIN for %s: %v", name, key, err)
				}
				d.k.changeRuleChannel(t, rule.ID, "c:abc")
			}
			with := room
			with.Opened = "c:espn"
			if name == "moving a series" { // to that very channel, by somebody who has just had the PIN for it
				continue
			}
			if !errors.Is(c.do(with), play.ErrShut) {
				t.Errorf("%s with the PIN for something else", name)
			}
		}
		// Taking away is asked for as well.
		d.k.changeRuleChannel(t, rule.ID, "c:abc")
		for _, c := range []struct { // in this order: the series takes its recordings along
			name string
			do   func(who model.Viewer) error
		}{
			{"a recording", func(who model.Viewer) error { return d.k.Remove(d.t.Context(), who, id, "") }},
			{"a series", func(who model.Viewer) error { return d.k.RemoveRule(d.t.Context(), who, rule.ID, "") }},
		} {
			if !errors.Is(c.do(room), play.ErrShut) {
				t.Errorf("deleting %s without the PIN", c.name)
			}
			with := room
			with.Opened = "c:abc"
			if err := c.do(with); err != nil {
				t.Errorf("deleting %s with it: %v", c.name, err)
			}
		}
	})
}

func (k *Keeper) changeRuleChannel(t *testing.T, id int64, channel string) {
	t.Helper()
	if _, err := k.changeRule(context.Background(), id, func(r *Rule) { r.Channel = channel }); err != nil {
		t.Fatal(err)
	}
}

// A game that is also on a channel nobody locked is recorded there.
func TestAGameIsRecordedWhereItIsOpen(t *testing.T) {
	inDen(t, func(d *den) {
		d.guide.event = model.Event{Key: "e:x", Title: "Harbor at Tide", Feeds: []model.Feed{{Channel: "c:abc"}, {Channel: "c:espn"}}}
		d.guide.locked = "c:abc"
		room := sam
		room.Shut = true
		q := api.RecordRequest{Channel: "e:x", Event: "e:x", Start: time.Now().Add(time.Hour).Unix(), Stop: time.Now().Add(2 * time.Hour).Unix()}
		if r, err := d.k.Add(d.t.Context(), room, q); err != nil || r.Channel != "c:espn" || r.Event != "e:x" {
			t.Errorf("%+v %v", r, err)
		}
		// Where its channel is shut the list does not say which game it is.
		d.guide.locked = "c:espn"
		if l := d.k.List(room); len(l) != 1 || l[0].Card.Title != "Locked" || l[0].Event != "" {
			t.Errorf("shut: %+v", l)
		}
	})
}

// Two recordings want the same hour, and one is of a channel that is locked here, or not for a child. The other
// says that something is in the way, and not what.
func TestTheOneInTheWayHasNoNameWhereItIsShut(t *testing.T) {
	inDen(t, func(d *den) {
		d.in("c:abc", 3*time.Hour, time.Hour, must, func(q *api.RecordRequest) { q.Title = "Forbidden Evening" })
		id := d.in("c:espn", 3*time.Hour, time.Hour, func(q *api.RecordRequest) { q.Title = "Harbor Pups" })
		d.guide.set("c:espn", model.Program{Start: time.Now().Add(3 * time.Hour).Unix(), Stop: time.Now().Add(4 * time.Hour).Unix(), Title: "The Show"})
		room, open := sam, sam
		room.Shut = true
		with := room
		with.Opened = "c:abc"
		said := func(who model.Viewer) string {
			t.Helper()
			var all []any
			put := func(v any, err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
				all = append(all, v)
			}
			all = append(all, d.k.List(who))
			q := api.RecordRequest{Channel: "c:espn", Title: "Harbor Pups", Start: time.Now().Add(3 * time.Hour).Unix(), Stop: time.Now().Add(4 * time.Hour).Unix()}
			r, err := d.k.Add(d.t.Context(), who, q)
			put(r, err)
			if who.Adult {
				r, err = d.k.Update(d.t.Context(), who, id, q)
				put(r, err)
				r, err = d.k.Hold(d.t.Context(), who, id, false)
				put(r, err)
				s, err := d.k.AddSeries(d.t.Context(), who, api.SeriesRule{Channel: "c:espn", Title: "The Show"}, false)
				put(s, err)
				if len(s.Coming) == 0 {
					t.Fatal("the series has nothing on the way")
				}
				if err := d.k.RemoveRule(d.t.Context(), who, s.ID, ""); err != nil {
					t.Fatal(err)
				}
			}
			if next, _ := d.k.Upcoming(); strings.Contains(next.Clash+next.Plan, "Overlaps") {
				t.Errorf("the next one, which the lamp has for everybody who may hear of it: %+v", next)
			}
			b, err := json.Marshal(all)
			put(nil, err)
			return string(b)
		}
		if s := said(open); !strings.Contains(s, "Overlaps Forbidden Evening") || !strings.Contains(s, "Forbidden Evening has priority") {
			t.Fatalf("the test needs two that want the same hour: %s", s)
		}
		d.guide.locked, d.guide.hidden = "c:abc", "c:abc"
		for name, who := range map[string]model.Viewer{"a shared screen": room, "a child": mila} {
			s := said(who)
			if strings.Contains(s, "Forbidden") {
				t.Errorf("%s: %s", name, s)
			}
			if !strings.Contains(s, "Overlaps another recording") {
				t.Errorf("%s hears nothing of it: %s", name, s)
			}
		}
		if s := said(with); !strings.Contains(s, "Overlaps Forbidden Evening") {
			t.Errorf("with the PIN for it: %s", s)
		}
	})
}

// Behind a lock a recording still says that it lost its time to another one, and names nothing.
func TestALockedRecordingStillSaysItHasNoRoom(t *testing.T) {
	inDen(t, func(d *den) {
		d.in("c:espn", 3*time.Hour, time.Hour)
		lost := d.in("c:abc", 3*time.Hour, time.Hour, func(q *api.RecordRequest) { q.Title = "Quiz Night" })
		d.guide.locked = "c:abc"
		shut := sam
		shut.Shut = true
		for _, r := range d.k.List(shut) {
			if r.ID != lost {
				continue
			}
			if r.Card.Title != "Locked" || r.Clash != "Overlaps another recording" || r.Plan != "Only one can be recorded, and the other one has priority." {
				t.Errorf("%q: %q %q", r.Card.Title, r.Clash, r.Plan)
			}
			return
		}
		t.Error("it is not in the list")
	})
}
