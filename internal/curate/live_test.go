package curate

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// line is one raw row: group and name, with "+2" for days of archive.
func liveInput(rows ...string) Input {
	in := Input{Now: time.Date(2026, 12, 23, 5, 30, 0, 0, time.UTC), Settings: Settings{Languages: []string{"en"}, Countries: []string{"US", "UK", "CA", "IE"}, Market: "Portland OR"}}
	in.Zone, _ = time.LoadLocation("America/New_York")
	cats := map[string]string{}
	for i, r := range rows {
		group, name, _ := strings.Cut(r, " > ")
		if cats[group] == "" {
			cats[group] = fmt.Sprint(len(cats) + 1)
			in.LiveCategories = append(in.LiveCategories, model.RawCategory{ID: cats[group], Name: group})
		}
		raw := model.RawLive{ID: i + 1, Name: name, EPGID: fmt.Sprint("g", i+1), CategoryIDs: []string{cats[group]}}
		if n, ok := strings.CutSuffix(name, " +2"); ok {
			raw.Name, raw.Archive, raw.ArchiveDays = n, true, 2
		}
		in.Live = append(in.Live, raw)
	}
	return in
}

// show writes the channels of a run one per line: key, name, type and variant labels.
func show(out Output) string {
	var b strings.Builder
	for _, c := range out.Channels {
		var v []string
		for _, x := range c.Variants {
			v = append(v, x.Label)
		}
		fmt.Fprintf(&b, "%s = %s (%s) %s\n", c.Key, c.Name, c.Type, strings.Join(v, ", "))
	}
	return b.String()
}

func TestChannels(t *testing.T) {
	for name, c := range map[string]struct {
		rows []string
		want string
	}{
		"qualities fold, best first, archive before none": {
			[]string{"USA | NEWS > US - CNN HD", "USA | NEWS > US - CNN UHD+ ◉ +2", "USA | NEWS > US -  CNN HD ◉  +2", "USA | NEWS > US - CNN SD", "USA | NEWS > US - CNN [BK] HD", "USA | NEWS > US - CNN HEVC◉", "USA | NEWS > US - CNN ᴿᴬᵂ 60FPS"},
			"c:us:cnn = CNN (linear) UHD+, HD, HD 2, 60 fps, HEVC, SD, HD Backup\n",
		},
		"numbers and qualifiers are different channels": {
			[]string{"USA | SPORTS > US - ESPN HD", "USA | SPORTS > US - ESPN 2 HD", "USA | SPORTS > US - ESPN2 FHD", "USA | SPORTS > US - ESPN+ HD", "USA | NEWS > US - CNN HD", "USA | NEWS > US - CNN INTERNATIONAL HD"},
			"c:us:cnn = CNN (linear) HD\nc:us:cnn-international = CNN International (linear) HD\nc:us:espn = ESPN (linear) HD\nc:us:espn2 = ESPN2 (linear) FHD, HD\nc:us:espn-plus = ESPN+ (linear) HD\n",
		},
		"coasts are variants of one name": {
			[]string{"USA | ENTERTAINMENT > US - BRAVO WEST HD", "USA | ENTERTAINMENT > US - BRAVO HD", "USA | ENTERTAINMENT > US - QUORUM TV EAST HD", "USA | ENTERTAINMENT > US - QUORUM TV WEST HD"},
			"c:us:bravo = Bravo (linear) HD, West HD\nc:us:quorum-tv = Quorum TV (linear) East HD, West HD\n",
		},
		"a coast that is part of the name stays": {
			[]string{"CA | SPORTS > CA - SPORTSNET EAST HD", "CA | SPORTS > CA - SPORTSNET WEST HD", "USA | ENTERTAINMENT > US - WILD WEST HD"},
			"c:us:wild-west = Wild West (linear) HD\nc:ca:sportsnet-east = Sportsnet East (linear) HD\nc:ca:sportsnet-west = Sportsnet West (linear) HD\n",
		},
		"local stations in every order": {
			[]string{"USA | NBC > US - NBC 08 PORTLAND OR (KZQA) FHD", "USA | PBS > US - PBS (WZNC) NC CHAPEL HILL HD", "USA | ABC > US - ABC 40/29 FORT SMITH AR (KZHB-DT2) HD", "USA | UNIVISION > US - UNIVISION 23 HD [MIAMI FLORIDA]", "USA | NEWS > US - THE SPOT 66 (WZPX) TAMPA HD", "USA | TELEMUNDO > LAT - TELEMUNDO [CHICAGO] HD"},
			"c:us:kzqa = NBC 8 Portland (local) FHD\nc:us:kzhb = ABC 40/29 Fort Smith (local) HD\nc:us:wznc = PBS Chapel Hill (local) HD\nc:us:telemundo-chicago = Telemundo Chicago (local) HD\nc:us:wzpx = The Spot 66 Tampa (local) HD\nc:us:univision-23-miami = Univision 23 Miami (local) HD\n",
		},
		"a station of a network nobody knows": {
			[]string{"USA | LOCAL > US - QRX 20 PORTLAND OR (KQRX) HD"},
			"c:us:kqrx = QRX 20 Portland (local) HD\n",
		},
		"one call sign, two networks": {
			[]string{"USA | CBS > US - CBS 22 SOUTH BEND IN (WZBT) FHD", "USA | FOX > US - FOX 22 SOUTH BEND IN (WZBT) HD"},
			"c:us:wzbt-cbs = CBS 22 South Bend (local) FHD\nc:us:wzbt-fox = Fox 22 South Bend (local) HD\n",
		},
		"loops, teams and numbered streams": {
			[]string{"USA | 24/7 > US - THE QUIET HARBOR FHD", "USA | 24/7 > US - QUIET HARBOR HD", "EU | UK | 24/7 > UK - LOOP TV 24/7 | HARBOR MOVIES HD", "USA | NHL > US - NHL TEAMS - BOSTON BRUINS ", "USA | MLB > US - MLB TEAMS : TEXAS RANGERS", "EU | UK | PREMIER LEAGUE > EPL - ARSENAL FHD", "USA | PPV > US - SLING PPV 2 SPANISH FHD", "USA | PREMIUM > US - HBO MAX ON-DEMAND 7 HD"},
			"c:us:hbo-max-on-demand-7 = HBO Max On-Demand 7 (loop) HD\nc:us:quiet-harbor = The Quiet Harbor (loop) FHD, HD\nc:us:nhl-boston-bruins = Boston Bruins (team) Standard\nc:us:mlb-texas-rangers = Texas Rangers (team) Standard\nc:uk:harbor-movies = Harbor Movies (loop) HD\nc:uk:arsenal = Arsenal (team) FHD\nc:us:sling-ppv-2-spanish = Sling PPV 2 Spanish (slot) FHD\n",
		},
		"slots keep their place whatever is on": {
			[]string{"USA | ESPN PLUS > US - ESPN+ 007 : NO EVENT", "USA | NBA > US - NBA GAME 01 : ", "USA | NBA IN ARENA > US - NBA GAME 01 : ", "VIP | LIGUE 1 > FR - NO MATCH", "VIP | LIGUE 1 > FR - NO MATCH", "VIP | LIGUE 1 > FR - NO MATCH", "USA | APPLE TV F1 PPV > US - APPLE F1 02 : "},
			"c:us:espn-plus-7 = ESPN+ 7 (slot) Standard\nc:us:nba-nba-game-1 = NBA Game 1 (NBA) (slot) Standard\nc:us:nba-in-arena-nba-game-1 = NBA Game 1 (NBA in Arena) (slot) Standard\nc:us:apple-f1-2 = Apple F1 2 (slot) Standard\nc:fr:ligue-1-fr-1 = Ligue 1 FR 1 (slot) Standard\nc:fr:ligue-1-fr-2 = Ligue 1 FR 2 (slot) Standard\nc:fr:ligue-1-fr-3 = Ligue 1 FR 3 (slot) Standard\n",
		},
		"a numbered list's label, repeated from its group": {
			[]string{"VIP | 2 STAR RELAX > 2 STAR - HARBOR RAIN 4K", "VIP | 2 STAR RELAX > 2 STAR - FIREPLACE 4K", "USA | NEWS > 9 LIVES - RESCUE HD"},
			"c:us:9-lives-rescue = 9 Lives - Rescue (linear) HD\nc:int:fireplace = Fireplace (loop) UHD\nc:int:harbor-rain = Harbor Rain (loop) UHD\n",
		},
		"other providers' habits": {
			[]string{"USA NEWS > US: CNN FHD", "USA NEWS > |US| HLN HD", "UK| SPORT > UK| Sky Sports Golf 4K", "USA NEWS > CRIME 360: THE HUNT"},
			"c:us:cnn = CNN (linear) FHD\nc:us:hln = HLN (linear) HD\nc:us:crime-360-the-hunt = Crime 360: The Hunt (linear) Standard\nc:uk:sky-sports-golf = Sky Sports Golf (linear) UHD\n",
		},
	} {
		out := Run(liveInput(c.rows...))
		if got := show(out); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", name, got, c.want)
		}
		for _, r := range liveInput(c.rows...).Live { // T5: nothing without a way back
			if key := out.Rows[model.SourceID(fmt.Sprint("live:", r.ID))]; !slices.ContainsFunc(out.Channels, func(c model.Channel) bool { return c.Key == key }) {
				t.Errorf("%s: %q leads to %q, which is no channel", name, r.Name, key)
			}
		}
	}
}

func TestDividersAreKeptApart(t *testing.T) {
	out := Run(liveInput("USA | NEWS > ##### US - NEWS #####", "USA | NEWS >  #### NEWS ####", "USA | NEWS > US - CNN HD"))
	if len(out.Channels) != 1 || len(out.Dividers) != 2 || out.Rows["live:1"] != "c:us:divider-news" || out.Rows["live:2"] != "c:us:divider-news-2" {
		t.Errorf("channels %d, dividers %+v, rows %v", len(out.Channels), out.Dividers, out.Rows)
	}
}

func TestOtherCoastListingsStayOut(t *testing.T) {
	rows := []string{"USA | ENTERTAINMENT > US - BRAVO WEST HD", "USA | ENTERTAINMENT > US - BRAVO EAST HD"}
	in := liveInput(rows...)
	if c := Run(in).Channels[0]; !slices.Equal(c.EPGIDs, []string{"g2"}) || c.Variants[0].Label != "East HD" {
		t.Errorf("in the east: %v %v", c.EPGIDs, c.Variants[0].Label)
	}
	in.Zone, _ = time.LoadLocation("America/Los_Angeles")
	if c := Run(in).Channels[0]; !slices.Equal(c.EPGIDs, []string{"g1"}) || c.Variants[0].Label != "West HD" {
		t.Errorf("in the west: %v %v", c.EPGIDs, c.Variants[0].Label)
	}
}

// A provider lists rows whose name is empty now and then. They play like any other, and somebody has to be able to say which.
func TestAChannelWithoutAName(t *testing.T) {
	out := Run(liveInput("USA | NEWS >  ", "USA | NEWS > US - CNN HD"))
	names := show(out)
	if !strings.Contains(names, "= Channel 1 ") || !strings.Contains(names, "= CNN ") {
		t.Errorf("got\n%s", names)
	}
}
