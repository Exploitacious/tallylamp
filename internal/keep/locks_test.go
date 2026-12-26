package keep

import (
	"errors"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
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
		if open.Card.Title == "Locked" || open.Card.Lock != "" {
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
