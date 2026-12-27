package api

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/auth"
	"github.com/Exploitacious/tallylamp/internal/push"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// pushes is a PushService that writes down who was told what.
type pushes struct {
	told []string
	got  int // screens that are closed and want to be told
}

func (p *pushes) Key() string                              { return "" }
func (p *pushes) On(context.Context, string) (bool, error) { return false, nil }
func (p *pushes) Keep(context.Context, store.Push) error   { return nil }
func (p *pushes) Forget(context.Context, string) error     { return nil }
func (p *pushes) ToProfile(_ context.Context, profile string, n push.Note) int {
	p.told = append(p.told, profile+": "+n.Body)
	return p.got
}

func TestGrownUpsHearThatTheSubscriptionEnds(t *testing.T) {
	var ends time.Time
	phones := &pushes{got: 1}
	w := newWorld(t, false, func(c *Config, _ *auth.Options) {
		c.Parts.Expires = func() time.Time { return ends }
		c.Parts.Push = phones
	})
	// Noon on the first of a month, in the house.
	if err := w.st.SetSetting(ctx, HouseSetting, map[string]string{"zone": "America/New_York"}); err != nil {
		t.Fatal(err)
	}
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, ny)
	w.s.now = func() time.Time { return now }
	listen := func(profile string, adult bool) func() []string {
		_, d := w.screen(profile)
		sub, _, _, _, _ := w.s.hub.subscribe(d.ID, profile, adult, "")
		return func() []string {
			var out []string
			for {
				select {
				case f := <-sub.queue:
					var n Notice
					if err := json.Unmarshal(f.data, &n); err != nil {
						t.Fatal(err)
					}
					out = append(out, n.Say)
				default:
					return out
				}
			}
		}
	}
	sam, mila := listen(w.sam.ID, true), listen(w.mila.ID, false)
	check := func(when string, at time.Time, want ...string) {
		t.Helper()
		now = at
		for range 3 { // said once, however often it is looked at
			if err := w.s.warnExpiry(ctx); err != nil {
				t.Fatal(err)
			}
		}
		if got := sam(); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", when, got, want)
		}
	}
	check("nobody said when", now)
	ends = time.Date(2026, 12, 20, 3, 0, 0, 0, ny)
	check("19 days before", now)
	check("two weeks before", time.Date(2026, 12, 6, 0, 5, 0, 0, ny), "Your provider subscription ends in 14 days, on December 20.")
	check("the next day", time.Date(2026, 12, 7, 12, 0, 0, 0, ny))
	later := listen(w.sam.ID, true)
	check("another screen of a grown-up opens", time.Date(2026, 12, 8, 12, 0, 0, 0, ny))
	if got := later(); !slices.Equal(got, []string{"Your provider subscription ends in 12 days, on December 20."}) {
		t.Errorf("the screen that opened later: %q", got)
	}
	check("three days before", time.Date(2026, 12, 17, 23, 0, 0, 0, ny), "Your provider subscription ends in 3 days, on December 20.")
	check("the day before", time.Date(2026, 12, 19, 8, 0, 0, 0, ny))
	check("over", time.Date(2026, 12, 21, 8, 0, 0, 0, ny))
	if got := mila(); len(got) != 0 {
		t.Errorf("a child was told %q", got)
	}
	want := []string{w.sam.ID + ": Ends in 14 days, on December 20", w.sam.ID + ": Ends in 3 days, on December 20"}
	if !slices.Equal(phones.told, want) {
		t.Errorf("phones: %q, want %q", phones.told, want)
	}
	// Paid again: nothing to say until the next end comes near.
	ends = time.Date(2027, 1, 20, 3, 0, 0, 0, ny)
	check("renewed", time.Date(2026, 12, 21, 9, 0, 0, 0, ny))
	check("and on the last day of the next one", time.Date(2027, 1, 20, 1, 0, 0, 0, ny), "Your provider subscription ends today, on January 20.")
}
