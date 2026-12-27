package store

import (
	"context"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// A reminder's key is its channel and its start. A reading of the lists follows the channel, and leaves two
// reminders on one channel as two.
func TestReconcileKeepsTwoRemindersOfAChannel(t *testing.T) {
	s, _ := open(t)
	ctx := context.Background()
	for _, start := range []string{"100", "200"} {
		ok(t, s.SetReminder(ctx, Reminder{Profile: "sam", Key: "c:us:old@" + start, Channel: "c:us:old", Title: "News " + start, Start: 100, Snap: Snap{Sources: []model.SourceID{"live:1"}}}))
	}
	got(s.Reconcile(ctx, index{has: map[string]bool{"c:us:new": true}, keyOf: map[model.SourceID]string{"live:1": "c:us:new"}}))(t)
	all := got(s.Reminders(ctx, "sam"))(t)
	must(t, len(all) == 2 && all[0].Channel == "c:us:new" && all[1].Channel == "c:us:new", "%+v", all)
}
