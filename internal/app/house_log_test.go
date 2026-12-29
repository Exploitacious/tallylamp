package app

import (
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// The house log settles arguments between grown-ups. A child is in it as one of the kids,
// without a name, and without a screen that has the name in it.
func TestTheHouseLog(t *testing.T) {
	sam := model.Viewer{Name: "Sam", Where: "Desk", Adult: true}
	theo := model.Viewer{Name: "Theo", Where: "Theo's tablet"}
	mila := model.Viewer{Name: "Mila", Where: "Mila's phone"}
	tv := model.Viewer{Name: "Living room TV", Where: "Living room TV", External: true}
	for _, c := range []struct {
		on         []model.Viewer
		who, where string
	}{
		{[]model.Viewer{sam}, "Sam", "Desk"},
		{[]model.Viewer{tv}, "Living room TV", ""},
		{[]model.Viewer{theo, mila}, "Children", ""},
		{[]model.Viewer{theo, tv}, "Children and the living room TV", ""},
		{[]model.Viewer{sam, theo, tv}, "Sam, Children and the living room TV", "Desk"},
	} {
		var on watchers
		on.add(model.LineUse{Viewers: c.on})
		if e := entry(model.LineUse{Viewers: c.on}, on); e.Who != c.who || e.Where != c.where {
			t.Errorf("%q on %q, want %q on %q", e.Who, e.Where, c.who, c.where)
		}
	}
	// The TV has a channel, a child joins, the TV goes and the child stays: one stretch, one entry.
	was := func(u model.LineUse, grant string) model.LineStatus {
		u.Source, u.Title = "live:7", "Tumble"
		return model.LineStatus{Grant: grant, Use: u}
	}
	alone := was(model.LineUse{Use: model.UseExternal, External: &model.ExternalUse{Client: "Living room TV"}, Viewers: []model.Viewer{tv}}, "")
	both := was(model.LineUse{Use: model.UseLive, Viewers: []model.Viewer{theo, tv}}, "g1")
	kid := was(model.LineUse{Use: model.UseLive, Viewers: []model.Viewer{theo}}, "g1")
	if a := holding(alone); a == "" || holding(both) != a || holding(kid) != a {
		t.Errorf("one stretch is three: %q, %q, %q", a, holding(both), holding(kid))
	}
	var on watchers
	for i, st := range []model.LineStatus{alone, both, kid} {
		if more := on.add(st.Use); more != (i < 2) {
			t.Errorf("step %d: somebody new: %v", i, more)
		}
	}
	if got := on.names(); got != "Children and the living room TV" {
		t.Errorf("who was there: %q", got)
	}

	person := model.Claim{Priority: model.PriPerson, Title: "CNN"}
	for want, e := range map[string]model.LineEnd{
		"Sam switched to CNN":                   {By: sam, For: person, Reason: "Sam switched to CNN. Your place is saved."},
		"Children switched to CNN":              {By: theo, For: person},
		"Living room TV started streaming":      {To: &model.ExternalUse{Client: "Living room TV"}},
		"A recording started":                   {For: model.Claim{Priority: model.PriRecording, Title: "Jeopardy"}},
		"Sam returned the connection to the TV": {By: sam, Reason: "Sam returned the connection to the TV. Your place is saved."},
		"Sam turned it off":                     {By: sam, Reason: "Sam turned it off. Your place is saved."},
	} {
		e.At = time.Now()
		if got := whyEnded(model.LineStatus{Ended: []model.LineEnd{e}}); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	// A game goes by its channel as well: that is what may be locked, and the game is in no list tomorrow.
	const game, slot = "e:20261226:harbor-tide", "c:us:slot-1"
	if e := entry(model.LineUse{Title: "Harbor at Tide", Key: game, Channel: slot}, on); e.Key != game || e.Channel != slot {
		t.Errorf("%+v", e)
	}
	for want, c := range map[string]model.Claim{slot: {Key: game, Channel: slot}, "m:dune-2021": {Key: "m:dune-2021"}} {
		if got := cameAfter(model.LineStatus{Ended: []model.LineEnd{{By: sam, For: c, At: time.Now()}}}); got != want {
			t.Errorf("after it came %q, want %q", got, want)
		}
	}
}
