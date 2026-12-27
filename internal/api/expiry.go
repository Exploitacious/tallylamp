package api

// Telling the grown-ups that the provider subscription is about to end.

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/Exploitacious/tallylamp/internal/push"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// The grown-ups are told when the subscription ends in two weeks, and again in three days.
const (
	warnEarly = 14
	warnLate  = 3
)

// expiryTold is the setting that says what was told about which end, so that a screen hears it
// once and a restart does not say it again.
const expiryTold = "expiry-told"

type told struct {
	Ends    int64           `json:"ends"`
	Stage   int             `json:"stage"` // warnEarly or warnLate
	Screens map[string]bool `json:"screens,omitempty"`
	Pushed  bool            `json:"pushed,omitempty"` // to the screens that are closed
}

// warnExpiry tells each grown-up's screen once per warning, as it comes to be open, and once
// those that are closed and want to be told.
func (s *Server) warnExpiry(ctx context.Context) error {
	if s.parts.Expires == nil {
		return nil
	}
	ends := s.parts.Expires()
	if ends.IsZero() {
		return nil
	}
	zone, err := s.houseZone(ctx)
	if err != nil {
		return err
	}
	// Days by the calendar in the house: what ends at any hour of the day after tomorrow ends in
	// two days.
	day := func(t time.Time) time.Time {
		y, m, d := t.In(zone).Date()
		return time.Date(y, m, d, 0, 0, 0, 0, zone)
	}
	days := int(math.Round(day(ends).Sub(day(s.now())).Hours() / 24))
	stage := warnEarly
	switch {
	case days < 0, days > warnEarly:
		return nil
	case days <= warnLate:
		stage = warnLate
	}
	var t told
	if _, err := s.st.Setting(ctx, expiryTold, &t); err != nil {
		return err
	}
	if t.Ends != ends.Unix() || t.Stage != stage {
		t = told{Ends: ends.Unix(), Stage: stage}
	}
	when := fmt.Sprintf("in %d days", days)
	switch days {
	case 0:
		when = "today"
	case 1:
		when = "tomorrow"
	}
	on := ends.In(zone).Format("January 2")
	news := false
	for _, l := range s.hub.Listening() {
		if !l.Adult || t.Screens[l.Screen] {
			continue
		}
		s.hub.ToScreen(l.Screen, "notice", Notice{Say: "Your provider subscription ends " + when + ", on " + on + ".", Kind: "warn"})
		if t.Screens == nil {
			t.Screens = map[string]bool{}
		}
		t.Screens[l.Screen], news = true, true
	}
	if !t.Pushed && s.parts.Push != nil {
		people, err := s.st.Profiles(ctx)
		if err != nil {
			return err
		}
		for _, p := range people {
			if p.Kind == store.Adult && s.parts.Push.ToProfile(ctx, p.ID, push.Note{Title: "Provider subscription", Body: "Ends " + when + ", on " + on,
				Path: "settings/connection", Tag: "expiry", Until: ends}) > 0 {
				t.Pushed, news = true, true
			}
		}
	}
	if !news {
		return nil
	}
	return s.st.SetSetting(ctx, expiryTold, t)
}

// houseZone is the household's time zone, this machine's until one is saved.
func (s *Server) houseZone(ctx context.Context) (*time.Location, error) {
	var h House
	if _, err := s.st.Setting(ctx, HouseSetting, &h); err != nil {
		return nil, err
	}
	if z, err := time.LoadLocation(h.Zone); err == nil && h.Zone != "" {
		return z, nil
	}
	return time.Local, nil
}
