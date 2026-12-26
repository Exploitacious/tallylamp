package catalog

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/guide"
	"github.com/Exploitacious/tallylamp/internal/model"
)

func night(t *testing.T, progs string) *guide.Guide {
	t.Helper()
	g, err := guide.Parse(context.Background(), strings.NewReader(`<tv>`+progs+`</tv>`))
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func toons(name string, g *guide.Guide) *Snapshot {
	chans := []model.Channel{{Key: "c:us:toons", Name: name, Country: "US", Hue: model.HueKids, Type: model.Linear, EPGIDs: []string{"1"}, Variants: []model.Variant{{Source: "live:1"}}}}
	s := join(chans, nil, g, nil, nil)
	return &Snapshot{Live: &Live{Channels: chans, Plain: chans}, Guide: s.merged, shows: s, epg: s.epg}
}

// A children's channel is open to a kid while what is on is for them.
func TestTheNightOfAKidsChannel(t *testing.T) {
	at := func(h int) time.Time { return time.Date(2026, 12, 23, h, 30, 0, 0, time.UTC) }
	p := func(from, to, title, rating string) string {
		return `<programme channel="1" start="202612230` + from + `0000 +0000" stop="202612230` + to + `0000 +0000"><title>` + title + `</title><rating system="VCHIP"><value>` + rating + `</value></rating></programme>`
	}
	s := toons("Harbor Toons", night(t, p("1", "2", "Pups", "TV-Y7")+p("2", "3", "Old Cartoon", "TV-PG")+p("3", "4", "Family Guy", "TV-PG")+p("4", "5", "Dark", "TV-14")+p("5", "6", "Darker", "TV-MA")+p("6", "7", "Nobody Said", "?")))
	for hour, want := range map[int][2]bool{1: {true, true}, 2: {true, true}, 3: {false, true}, 4: {false, true}, 5: {false, false}, 6: {true, true}, 8: {true, true}} {
		kid, _ := s.OpenAt(Kids, 0, at(hour).Unix())
		older, _ := s.OpenAt(Family, 0, at(hour).Unix())
		if kid != want[0] || older != want[1] {
			t.Errorf("at %d: kids %v, family %v", hour, kid, older)
		}
	}
	if _, until := s.OpenAt(Kids, 0, at(3).Unix()); !time.Unix(until, 0).Equal(time.Date(2026, 12, 23, 6, 0, 0, 0, time.UTC)) {
		t.Errorf("open again at %v", time.Unix(until, 0).UTC())
	}
	// Without listings, a channel that is known to change hands at night is closed then.
	s = toons("Cartoon Network", nil)
	for hour, want := range map[int]bool{15: true, 21: true, 23: false, 3: false, 10: false, 11: true} { // UTC: 5 PM in New York is 22
		if ok, _ := s.OpenAt(Kids, 0, at(hour).Unix()); ok != want {
			t.Errorf("unknown at %d: %v", hour, ok)
		}
	}
}

func TestGuidePause(t *testing.T) {
	now := time.Date(2026, 12, 23, 6, 0, 0, 0, time.UTC)
	until := func(d time.Duration) *guide.Guide {
		stamp := func(t time.Time) string { return t.Format("20060102150405 -0700") }
		return night(t, `<programme channel="1" start="`+stamp(now.Add(-time.Hour))+`" stop="`+stamp(now.Add(d))+`"><title>A</title></programme>`)
	}
	for left, want := range map[time.Duration]time.Duration{20 * time.Hour: 4 * time.Hour, 9 * time.Hour: 3 * time.Hour, time.Hour: 20 * time.Minute, -30 * time.Minute: 20 * time.Minute} {
		if got := guidePause(until(left), now, 4*time.Hour); got != want {
			t.Errorf("%v left: again in %v", left, got)
		}
	}
	if got := guidePause(nil, now, 4*time.Hour); got != 4*time.Hour {
		t.Errorf("no listings at all: %v", got)
	}
}
