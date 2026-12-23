package curate

import (
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

func TestBroadcasts(t *testing.T) {
	at := time.Date(2026, 12, 25, 17, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		b                         Broadcast
		title, home, away, league string // no title: not a game
	}{
		{Broadcast{Live: true, Title: "NBA Basketball", Desc: "The New York Knicks host the San Antonio Spurs in NBA regular-season play at Madison Square Garden."}, "Spurs at Knicks", "New York Knicks", "San Antonio Spurs", "NBA"},
		{Broadcast{Live: true, Title: "NBA Basketball", Desc: "The Lakers host the 76ers in NBA regular-season play at crypto.com Arena."}, "76ers at Lakers", "Los Angeles Lakers", "Philadelphia 76ers", "NBA"},
		{Broadcast{Live: true, Title: "NFL Football", Sub: "Houston Texans at Philadelphia Eagles", Desc: "A Christmas Eve clash."}, "Texans at Eagles", "Philadelphia Eagles", "Houston Texans", "NFL"},
		{Broadcast{Live: true, Title: "College Basketball", Desc: "The No. 14 St. John's Red Storm (11-2) and the Seton Hall Pirates (12-1) men's basketball teams tip off at Prudential Center."}, "Seton Hall Pirates at St. John's Red Storm", "St. John's Red Storm", "Seton Hall Pirates", "Men's college basketball"},
		{Broadcast{Live: true, Title: "College Basketball", Desc: "The Creighton Bluejays (10-3) visit the Xavier Musketeers (9-4) at Cintas Center in Cincinnati."}, "Creighton Bluejays at Xavier Musketeers", "Xavier Musketeers", "Creighton Bluejays", ""},
		{Broadcast{Live: true, Title: "EFL Championship", Sub: "Sheffield United v Middlesbrough", Desc: "At Bramall Lane."}, "Sheffield United vs Middlesbrough", "Sheffield United", "Middlesbrough", "Championship"},
		{Broadcast{Team: true, Title: "Portland Trail Blazers at Boston Celtics", Desc: "Portland Trail Blazers at Boston Celtics @ TD Garden in Boston on NBA League Pass"}, "Trail Blazers at Celtics", "Boston Celtics", "Portland Trail Blazers", "NBA"},
		{Broadcast{Team: true, Title: "Portland Trail Blazers at Boston Celtics possible Overtime"}, "", "", "", ""},
		{Broadcast{Title: "NBA Basketball", Desc: "The New York Knicks host the San Antonio Spurs in NBA play."}, "", "", "", ""}, // a repeat
		{Broadcast{Live: true, Title: "SportsCenter", Desc: "The latest news from every corner of the sports world."}, "", "", "", ""},
		{Broadcast{Live: true, Title: "NFL Football", Sub: "TBA at TBA"}, "", "", "", ""},
		{Broadcast{Live: true, Title: "The Pat Show", Desc: "Pat brings his humor and visits the big names in sport."}, "", "", "", ""},
	} {
		c.b.Start, c.b.Stop, c.b.Feed = at, at.Add(150*time.Minute), model.Feed{Channel: "c:us:x", Source: "live:1", Label: "X"}
		got := Games(nil, []Broadcast{c.b}, at, time.UTC)
		if c.title == "" {
			if len(got) != 0 {
				t.Errorf("%q: %+v", c.b.Title+c.b.Desc, got[0])
			}
			continue
		}
		if len(got) != 1 || got[0].Title != c.title || got[0].Home.Name != c.home || got[0].Away.Name != c.away || got[0].League != c.league || !got[0].Stop.Equal(c.b.Stop) || len(got[0].Feeds) != 1 {
			t.Errorf("%q: %+v", c.b.Title+" "+c.b.Sub+" "+c.b.Desc, got)
		}
	}
}

func TestGamesMeetTheirSlots(t *testing.T) {
	at := time.Date(2026, 12, 25, 17, 0, 0, 0, time.UTC)
	slot := func(key, title, home, homeKey, away, awayKey, sport string, start time.Time) model.Event {
		return model.Event{Key: key, Title: title, Home: &model.Side{Name: home, Key: homeKey}, Away: &model.Side{Name: away, Key: awayKey}, Sport: sport, Start: start, Stop: start.Add(3 * time.Hour),
			Feeds: []model.Feed{{Channel: "c:us:slot", Source: "live:9", Label: "Slot 9"}}}
	}
	events := []model.Event{
		slot("e:20261225:knicks-spurs", "Spurs at Knicks", "New York Knicks", "t:nba:new-york-knicks", "San Antonio Spurs", "t:nba:san-antonio-spurs", "basketball", at.Add(10*time.Minute)),
		slot("e:20261225:delaware-miami-oh", "Delaware at Miami OH", "Miami OH", "t:miami-oh", "Delaware", "t:delaware", "american football", at),
		slot("e:20261225:kings-sharks", "Kings at Sharks", "San Jose Sharks", "t:nhl:san-jose-sharks", "Los Angeles Kings", "t:nhl:los-angeles-kings", "hockey", at),
	}
	game := func(channel, title, desc string, start time.Time) Broadcast {
		return Broadcast{Live: true, Title: title, Desc: desc, Start: start, Stop: start.Add(3 * time.Hour), Feed: model.Feed{Channel: channel, Source: "live:1", Label: channel}}
	}
	knicks := "The Knicks host the Spurs in NBA play."
	got := Games(events, []Broadcast{
		game("c:us:espn", "NBA Basketball", knicks, at),
		game("c:us:wjxx", "NBA Basketball", knicks, at.Add(-30*time.Minute)),
		game("c:us:bowl", "College Football", "The Miami RedHawks take on the Delaware Fightin' Blue Hens at Juan Ramon Loubriel Stadium.", at),
		game("c:us:late", "NBA Basketball", knicks, at.Add(26*time.Hour)),
		game("c:us:hoops", "NBA Basketball", "The Los Angeles Lakers host the Sacramento Kings in NBA play.", at),
	}, at, time.UTC)
	by := map[string]model.Event{}
	for _, e := range got {
		by[e.Key] = e
	}
	if len(got) != 5 || len(by) != 5 {
		t.Fatalf("%d events: %+v", len(got), by)
	}
	if f := by["e:20261225:knicks-spurs"].Feeds; len(f) != 3 || f[0].Channel != "c:us:espn" || f[2].Channel != "c:us:slot" {
		t.Errorf("feeds of the game on two channels and a slot: %+v", f)
	}
	if f := by["e:20261225:delaware-miami-oh"].Feeds; len(f) != 2 {
		t.Errorf("the bowl: %+v", f)
	}
	if f := by["e:20261225:kings-sharks"].Feeds; len(f) != 1 {
		t.Errorf("two teams called Kings: %+v", f)
	}
	if e := by["e:20261226:knicks-spurs"]; e.Title != "Spurs at Knicks" || e.Home.Key != "t:nba:new-york-knicks" {
		t.Errorf("the next day's game: %+v", e)
	}
	if len(events[0].Feeds) != 1 {
		t.Error("the events that were handed in changed")
	}
}
