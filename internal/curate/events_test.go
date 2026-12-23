package curate

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// showEvents writes events one per line: key, start in New York, title, league or
// sport, note, feeds.
func showEvents(out Output) string {
	ny, _ := time.LoadLocation("America/New_York")
	var b strings.Builder
	for _, e := range out.Events {
		at := "-"
		if !e.Start.IsZero() {
			at = e.Start.In(ny).Format("Jan 2 15:04")
		}
		var f []string
		for _, x := range e.Feeds {
			f = append(f, x.Label)
		}
		what := e.League
		if what == "" {
			what = e.Sport
		}
		fmt.Fprintf(&b, "%s @ %s = %s [%s] {%s} %s", e.Key, at, e.Title, what, e.Note, strings.Join(f, "; "))
		if e.Stale {
			b.WriteString(" stale")
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func TestEvents(t *testing.T) {
	for name, c := range map[string]struct {
		rows []string
		want string
	}{
		"one game on several slots, in any spelling": {
			[]string{
				"USA | ESPN PLUS > US - ESPN+ 132 : NEW JERSEY DEVILS @ NEW YORK RANGERS DEC 23 – 7:00 PM ET / DEC 24 – 12:00 AM UK",
				"USA | NHL > US - NHL GAME 03 : DEVILS @ RANGERS DEC 23 – 7:00 PM ET / 12:00 AM UK",
				"CA | SN+ > CA - SN+ 12 : NEW JERSEY @ NEW YORK RANGERS DEC 23 – 7:00 PM ET / DEC 24 – 12:00 AM UK",
				"USA | ESPN PLUS > US - ESPN+ 133 : HOCKEY – DEVILS @ RANGERS (RANGERS BROADCAST) DEC 23 – 6:58 PM ET / 11:58 PM UK",
			},
			"e:20261223:devils-rangers @ Dec 23 19:00 = Devils at Rangers [NHL] {} NHL Game 3; ESPN+ 132; ESPN+ 133, Rangers Broadcast; SN+ 12\n",
		},
		"one show in more words, said twice, or in another language": {
			[]string{
				"CA | PRIME PPV > CA - PRIME PPV 50 : AEW DYNAMITE: HOLIDAY BASH – DEC 23 – 7:50 PM ET / DEC 24 – 12:50 AM UK",
				"CA | PRIME PPV > CA - PRIME PPV 40 : AEW: DYNAMITE-HOLIDAY BASH 2026 – DEC 23 – 8:00 PM ET / DEC 24 – 1:00 AM UK",
				"EU | UK | PDC DARTS > UK - PDC DARTS 07 : 2026/27 HARBOR MASTERS | DAY 2 – AFTERNOON SESSION: 2026/27 HARBOR MASTERS | ENGLISH – DEC 23 – 07:30 AM ET / 12:30 PM UK",
				"USA | PARAMOUNT > US - PARAMOUNT 55 : UFC FIGHT NIGHT ENGLISH DEC 24 – 5:00 PM ET / 10:00 PM UK",
				"USA | PARAMOUNT > US - PARAMOUNT 56 : UFC FIGHT NIGHT EM PORTUGUES DEC 24 – 5:00 PM ET / 10:00 PM UK",
			},
			"e:20261223:2026-27-harbor-masters-day-2-afternoon-session @ Dec 23 07:30 = 2026/27 Harbor Masters: Day 2, Afternoon Session [PDC Darts] {} PDC Darts 7, English\n" +
				"e:20261223:aew-dynamite-holiday-bash @ Dec 23 19:50 = AEW Dynamite: Holiday Bash [AEW] {} Prime PPV 50; Prime PPV 40\n" +
				"e:20261224:ufc-fight-night @ Dec 24 17:00 = UFC Fight Night [UFC] {} Paramount 55, English; Paramount 56, Portuguese\n",
		},
		"mats and languages are feeds of one meet": {
			[]string{
				"USA | FLO SPORTS TV > US - FLO 030 : Wrestling - Millbrook Holiday Duals (Mat 1) - 23/12 09:00 ET - 23/12 14:00 UK",
				"USA | FLO SPORTS TV > US - FLO 031 : Wrestling - Millbrook Holiday Duals (Mat 2) - 23/12 09:01 ET - 23/12 14:01 UK",
				"EU | UK | PDC DARTS > UK - PDC DARTS 01 : 2026/27 WORLD CHAMPIONSHIPS | DAY 12 – ENGLISH – DEC 23 – 02:00 PM ET / 07:00 PM UK",
				"EU | UK | PDC DARTS > UK - PDC DARTS 02 : 2026/27 WORLD CHAMPIONSHIPS | DAY 12 – ITALIAN – DEC 23 – 02:00 PM ET / 07:00 PM UK",
			},
			"e:20261223:millbrook-holiday-duals @ Dec 23 09:00 = Millbrook Holiday Duals [wrestling] {} Flo 30, Mat 1; Flo 31, Mat 2\n" +
				"e:20261223:2026-27-world-championships-day-12 @ Dec 23 14:00 = 2026/27 World Championships: Day 12 [PDC Darts] {} PDC Darts 1, English; PDC Darts 2, Italian\n",
		},
		"competition, qualifier and rank": {
			[]string{
				"CA | DAZN PPV > CA - DAZN 37 : PREMIER LEAGUE – ASTON VILLA VS. FULHAM DEC 26 – 9:30 AM ET / 2:30 PM UK",
				"CA | DAZN PPV > CA - DAZN 28 : MOST VALUABLE PROMOTIONS – ADA QUILL VS. MARLOW – WEIGH-IN DEC 23 – 9:00 AM ET / 2:00 PM UK",
				"CA | DAZN PPV > CA - DAZN 29 : ADA QUILL @ MARLOW DEC 24 – 2:00 PM ET / 7:00 PM UK",
				"USA | BTN+ > US - BTN+ 2 HD : BASKETBALL (W) W. MICHIGAN @ #19 ILLINOIS DEC 23 – 11:50 AM ET / 4:50 PM UK",
				"USA | ESPN PLUS > US - ESPN+ 007 : WRIGHT STATE @ MIAMI (OH) DEC 23 – 12:00 PM ET / 5:00 PM UK",
				"USA | ESPN PLUS > US - ESPN+ 008 : FOOTBALL – THE PAT MCAFEE SHOW DEC 23 – 12:00 PM ET / 5:00 PM UK",
			},
			"e:20261223:ada-quill-marlow-weigh-in @ Dec 23 09:00 = Ada Quill vs Marlow: Weigh-In [boxing] {Most Valuable Promotions} DAZN 28\n" +
				"e:20261223:illinois-w-michigan @ Dec 23 11:50 = W. Michigan at Illinois [Women's college basketball] {} BTN+ 2\n" +
				"e:20261223:the-pat-mcafee-show @ Dec 23 12:00 = The Pat McAfee Show [american football] {} ESPN+ 8\n" +
				"e:20261223:miami-oh-wright-state @ Dec 23 12:00 = Wright State at Miami (OH) [] {} ESPN+ 7\n" +
				"e:20261224:ada-quill-marlow @ Dec 24 14:00 = Ada Quill vs Marlow [boxing] {} DAZN 29\n" +
				"e:20261226:aston-villa-fulham @ Dec 26 09:30 = Aston Villa vs Fulham [Premier League] {} DAZN 37\n",
		},
		"a time without a day": {
			[]string{
				"CA | DAZN PPV > CA - DAZN 11 : INTER VS. LAZIO DEC 23 – 3:00 PM ET / 8:00 PM UK",
				"USA | PARAMOUNT+ > US - PARAMOUNT 03 : INTER VS LAZIO – 3:00 PM ET / 8:00 PM UK",              // the day is on another slot
				"USA | PARAMOUNT+ > US - PARAMOUNT 04 : BOLTON WANDERERS VS BURNLEY – 8:40 AM ET / 1:40 PM UK", // some later day
				"USA | VICTORY + > US - VICTORY+ 01 : HARLOW VS MILLBROOK – 3:55 PM ET / 8:55 PM UK",           // the only one: today
			},
			"e:20261223:inter-lazio @ Dec 23 15:00 = Inter vs Lazio [soccer] {} Paramount 3; DAZN 11\n" +
				"e:20261223:harlow-millbrook @ Dec 23 15:55 = Harlow vs Millbrook [] {} Victory+ 1\n" +
				"e:undated:bolton-wanderers-burnley @ - = Bolton Wanderers vs Burnley [soccer] {8:40 AM ET} Paramount 4\n",
		},
		"between two dated neighbors there is one day": {
			[]string{
				"USA | PEACOCK > US - PEACOCK 01 : MILLBROOK VS HARLOW DEC 24 – 9:00 PM ET / DEC 25 – 2:00 AM UK",
				"USA | PEACOCK > US - PEACOCK 02 : REDWATER VS YARROW – 3:00 PM ET / 8:00 PM UK",
				"USA | PEACOCK > US - PEACOCK 03 : COLTON VS BRAMLEY DEC 25 – 9:00 PM ET / DEC 26 – 2:00 AM UK",
			},
			"e:20261224:harlow-millbrook @ Dec 24 21:00 = Millbrook vs Harlow [] {} Peacock 1\n" +
				"e:20261225:redwater-yarrow @ Dec 25 15:00 = Redwater vs Yarrow [] {} Peacock 2\n" +
				"e:20261225:bramley-colton @ Dec 25 21:00 = Colton vs Bramley [] {} Peacock 3\n",
		},
		"leftovers are stale, many games at once are a multiview": {
			[]string{
				"EU | IRELAND > IE - LOI TV 01 : MILLBROOK UNITED @ HARLOW TOWN – SEP 4 – 7:30 PM UK / 2:30 PM ET",
				"USA | ESPN PLUS > US - ESPN+ 161 : NHL – BUF @ PIT / NJ @ NYR DEC 23 – 7:03 PM ET / DEC 24 – 12:03 AM UK",
				"USA | ESPN PLUS > US - ESPN+ 162 : NHL – BUF @ PIT / BOS @ NYI DEC 23 – 7:03 PM ET / DEC 24 – 12:03 AM UK",
			},
			"e:20260904:harlow-town-millbrook-united @ Sep 4 14:30 = Millbrook United vs Harlow Town [League of Ireland] {} LOI TV 1 stale\n" +
				"e:20261223:nhl-multiview @ Dec 23 19:05 = NHL multiview [NHL] {} ESPN+ 161, BUF at PIT, NJ at NYR; ESPN+ 162, BUF at PIT, BOS at NYI\n",
		},
		"slots kept for a channel, and empty ones, are no events": {
			[]string{"USA | NCAAF > US - NCAAF 01 : ESPN", "USA | NCAAF > US - NCAAF 02 : ", "USA | ESPN PLUS > US - ESPN+ 501 : NO EVENT SCHEDULED"},
			"",
		},
	} {
		if got := showEvents(Run(liveInput(c.rows...))); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", name, got, c.want)
		}
	}
}

func TestFamilyClockIsStraightened(t *testing.T) {
	// One list states every start five hours early, zone and all.
	games := [][2]string{{"BLUES", "LIGHTNING"}, {"BRUINS", "ISLANDERS"}, {"SABRES", "PENGUINS"}, {"JETS", "PREDATORS"}, {"FLAMES", "STARS"}, {"KINGS", "WILD"}}
	var rows []string
	for i, g := range games {
		rows = append(rows, fmt.Sprintf("USA | NHL > US - NHL GAME %02d : %s @ %s DEC 23 – 7:00 PM ET / 12:00 AM UK", i+1, g[0], g[1]))
		rows = append(rows, fmt.Sprintf("CA | PRIME PPV > CA - PRIME %02d : %s @ %s – DEC 23 – 1:58 PM ET / 6:58 PM UK", i+1, g[0], g[1]))
	}
	rows = append(rows, "CA | PRIME PPV > CA - PRIME 07 : MILLBROOK @ HARLOW – DEC 23 – 2:58 PM ET / 7:58 PM UK")
	out := Run(liveInput(rows...))
	if len(out.Events) != 7 {
		t.Fatalf("%d events:\n%s", len(out.Events), showEvents(out))
	}
	i := slices.IndexFunc(out.Events, func(e2 model.Event) bool { return e2.Title == "Millbrook at Harlow" })
	if i < 0 || out.Events[i].Start.Format(time.RFC3339) != "2026-12-24T01:00:00Z" {
		t.Errorf("the game only this list has was not moved:\n%s", showEvents(out))
	}
}

func TestSidesAndTeams(t *testing.T) {
	out := Run(liveInput("USA | NHL > US - NHL GAME 03 : DEVILS @ RANGERS DEC 23 – 7:00 PM ET", "USA | NHL > US - NHL TEAMS - NEW YORK RANGERS", "PPV > PPV - BOXING 01 : QUILL V MARLOW DEC 24 9:00 PM ET"))
	e := out.Events[0]
	if e.Away.Key != "t:nhl:new-jersey-devils" || e.Home.Key != "t:nhl:new-york-rangers" || e.Home.Name != "New York Rangers" {
		t.Errorf("sides %+v %+v", e.Away, e.Home)
	}
	if b := out.Events[1]; b.Home.Key != "" || b.Title != "Quill vs Marlow" {
		t.Errorf("boxers are not teams: %+v", b)
	}
	i := slices.IndexFunc(out.Teams, func(t Team) bool { return t.Key == "t:nhl:new-york-rangers" })
	if i < 0 || !slices.Equal(out.Teams[i].Channels, []string{"c:us:nhl-new-york-rangers"}) {
		t.Errorf("team %+v", out.Teams[i])
	}
}
