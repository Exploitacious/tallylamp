package curate

import (
	"testing"
	"time"
)

func testClock(now string) clock {
	t, err := time.Parse(time.RFC3339, now)
	if err != nil {
		panic(err)
	}
	ny, _ := time.LoadLocation("America/New_York")
	return clock{zones: rules().zones, now: t, home: ny}
}

func TestStart(t *testing.T) {
	for _, c := range []struct{ now, in, want, rest string }{
		{"2026-12-23T05:30:00Z", "HAWKS @ OWLS DEC 22 – 7:00 PM ET / DEC 23 – 12:00 AM UK", "2026-12-23T00:00:00Z", "HAWKS @ OWLS /"},
		{"2026-12-23T05:30:00Z", "HAWKS @ OWLS DEC 22 – 7:00 PM ET / 12:00 AM UK", "2026-12-23T00:00:00Z", "HAWKS @ OWLS /"},
		{"2026-12-23T05:30:00Z", "Title - 12/12 10:01 ET - 12/12 15:01 UK", "2026-12-12T15:01:00Z", "Title - -"},
		{"2026-12-23T05:30:00Z", "Title - 11/12 23:07 ET - 12/12 04:07 UK", "2026-12-12T04:07:00Z", ""}, // day first: only it agrees
		{"2026-12-23T05:30:00Z", "Title - 12/11 23:07 ET - 12/12 04:07 UK", "2026-12-12T04:07:00Z", ""}, // month first: only it agrees
		{"2026-12-23T05:30:00Z", "Title 12/25 19:30 ET", "2026-12-26T00:30:00Z", ""},                    // no 25th month
		{"2026-12-30T05:30:00Z", "Bowl JAN 2 – 8:00 PM ET", "2027-01-03T01:00:00Z", ""},                 // over the new year
		{"2027-01-02T05:30:00Z", "Show DEC 31 – 9:00 PM ET", "2027-01-01T02:00:00Z", ""},                // and back
		{"2026-07-01T05:30:00Z", "Match JUL 4 – 3:00 PM UK / 10:00 AM ET", "2026-07-04T14:00:00Z", ""},  // summer time
		{"2026-12-23T05:30:00Z", "Match 26 DEC 2026 15:00 GMT", "2026-12-26T15:00:00Z", ""},
		{"2026-12-23T05:30:00Z", "Match 2026-12-26 15:00 CET", "2026-12-26T14:00:00Z", ""},
		{"2026-12-23T05:30:00Z", "DEC 24TH @ 9PM PT: Night", "2026-12-25T05:00:00Z", ": Night"},
		{"2026-12-23T05:30:00Z", "NOON SHOW DEC 24 12:00 PM ET", "2026-12-24T17:00:00Z", ""},
		{"2026-12-23T05:30:00Z", "Extra DEC 24 7.30PM", "2026-12-25T00:30:00Z", ""}, // no zone: the household's
		{"2026-12-23T05:30:00Z", "Show 3:00 PM ET / 8:00 PM UK", "", "Show /"},      // no date
		{"2026-12-23T05:30:00Z", "NO EVENT", "", "NO EVENT"},
		{"2026-12-23T05:30:00Z", "Feb 30 bake off FEB 30 – 1:00 PM ET", "", ""},
		{"2026-12-23T05:30:00Z", "Take 25:61 of 13:99 PM", "", "Take 25:61 of 13:99 PM"},
	} {
		k := testClock(c.now)
		rest, ms := moments(c.in)
		got, ok := k.start(ms)
		if s := got.Format(time.RFC3339); ok != (c.want != "") || ok && s != c.want {
			t.Errorf("%q = %s %v, want %q", c.in, s, ok, c.want)
		}
		if c.rest != "" && rest != c.rest {
			t.Errorf("%q leaves %q, want %q", c.in, rest, c.rest)
		}
	}
}

func TestRulesAreWellFormed(t *testing.T) {
	for _, p := range rules().problems {
		t.Error(p)
	}
}

func TestProper(t *testing.T) {
	for in, want := range map[string]string{
		"SAINT MARY'S OF THE WOODS":   "Saint Mary's of the Woods",
		"THE PAT MCAFEE SHOW":         "The Pat McAfee Show",
		"KTVK 3 LOS ANGELES":          "KTVK 3 Los Angeles",
		"PHILADELPHIA 76ERS":          "Philadelphia 76ers",
		"NOW 80S & 1ST TEST":          "Now 80s & 1st Test",
		"ALABAMA A&M":                 "Alabama A&M",
		"UFC 336: FIGHT PASS PRELIMS": "UFC 336: Fight Pass Prelims",
		"ROCKY III":                   "Rocky III",
		"L'HOMME QUI RIT":             "L'Homme Qui Rit",
		"DON'T LOOK UP":               "Don't Look Up",
		"SPECTRUM SPORTSNET LA":       "Spectrum SportsNet LA",
		"BeIN SPORTS XTRA":            "beIN Sports Xtra",
		"AMC Thrillers":               "AMC Thrillers",
		"Dances with Wolves":          "Dances with Wolves",
		"NO TIME TO DIE":              "No Time to Die",
		"MCDONALD & DODDS":            "McDonald & Dodds",
		"MÈRE ET FILS":                "Mère et Fils",
		"ЖДУН":                        "Ждун",
		"WWE SmackDown":               "WWE SmackDown",
	} {
		if got := rules().proper(in); got != want {
			t.Errorf("proper(%q) = %q, want %q", in, got, want)
		}
	}
}
