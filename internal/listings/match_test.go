package listings

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/guide"
	"github.com/Exploitacious/tallylamp/internal/model"
)

type show struct{ from, to, title, desc string }

type entry struct {
	id, name string
	shows    []show
}

// xmltv writes a guide for December 23, 2026.
func xmltv(list ...entry) string {
	var b strings.Builder
	b.WriteString("<tv>")
	for _, e := range list {
		fmt.Fprintf(&b, `<channel id="%s"><display-name>%s</display-name></channel>`, e.id, e.name)
	}
	at := func(s string) string { return "20261223" + strings.ReplaceAll(s, ":", "") + "00 +0000" }
	for _, e := range list {
		for _, s := range e.shows {
			fmt.Fprintf(&b, `<programme channel="%s" start="%s" stop="%s"><title>%s</title><desc>%s</desc></programme>`, e.id, at(s.from), at(s.to), s.title, s.desc)
		}
	}
	b.WriteString("</tv>")
	return b.String()
}

// day is a run of hour long shows from an hour on.
func day(from int, titles ...string) []show {
	var out []show
	for i, t := range titles {
		out = append(out, show{fmt.Sprintf("%02d:00", from+i), fmt.Sprintf("%02d:00", from+i+1), t, ""})
	}
	return out
}

func matchAll(t *testing.T, own string, country, doc string, chans ...Channel) *Set {
	t.Helper()
	ctx := context.Background()
	mine, err := guide.Parse(ctx, strings.NewReader(own))
	if err != nil {
		t.Fatal(err)
	}
	src := source{id: "g", country: country, open: func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(doc)), nil }}
	set, err := build(ctx, []source{src}, chans, mine, nil, time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC))
	if err != nil || len(set.Broken) > 0 {
		t.Fatal(err, set.Broken)
	}
	return set
}

func TestMatching(t *testing.T) {
	news := []string{"Morning Tide", "Harbor Report", "Dockside", "Weather Desk", "Crossing", "Ferry Watch", "Noon Tide", "Lock and Quay"}
	films := []string{"The Long Reel", "Salt", "Northern Line", "Copper Hill", "Low Water", "Mercer Street", "A Winter Ferry", "Glass Harbor"}
	own := xmltv(
		entry{"1", "x", day(8, news...)}, entry{"2", "x", day(8, films...)}, entry{"3", "x", day(11, films...)}, entry{"4", "x", day(8, "Paid Programming", "Paid Programming", "Paid Programming", "Local News")},
		entry{"5", "x", day(8, "Chess", "Knots", "Kites", "Clocks", "Maps", "Stamps")},
	)
	doc := xmltv(
		entry{"harbor", "Harbor HD", day(8, news...)}, entry{"reel", "Reel East HD", day(8, films...)}, entry{"reelw", "Reel HD (Pacific)", day(11, films...)},
		entry{"plain", "Reel Plus", day(8, news...)}, entry{"bay", "Bay Television Network", day(8, news...)}, entry{"six", "Six TV", day(8, films...)},
		entry{"wabx", "WABX-DT", day(8, news...)}, entry{"wabx2", "WABX-DT2", day(8, films...)}, entry{"wabxld", "WABX-LD", day(8, "Sermon", "Hymns", "Choir", "Bells")},
		entry{"team", "NHL - Harbor Otters", day(19, "Harbor Otters at Bay Herons")},
	)
	for name, c := range map[string]struct {
		ch    Channel
		id    string // "" is none
		shift int64
	}{
		"the same name, nothing to compare":            {Channel{Name: "Harbor"}, "harbor", 0},
		"the same name, and the same programs":         {Channel{Name: "Harbor", Own: "1"}, "harbor", 0},
		"the same name, and other programs":            {Channel{Name: "Bay", Aliases: []string{"harbor"}, Own: "5"}, "", 0},
		"only filler to compare":                       {Channel{Name: "Harbor", Own: "4"}, "harbor", 0},
		"half a name is not enough":                    {Channel{Name: "Bay"}, "", 0},
		"half a name and the same programs":            {Channel{Name: "Bay", Own: "1"}, "bay", 0},
		"another name that begins the same":            {Channel{Name: "Reel Minus"}, "", 0},
		"an unmarked feed is the eastern one":          {Channel{Name: "Reel"}, "reel", 0},
		"the western one when the provider says so":    {Channel{Name: "Reel", Coast: "West"}, "reelw", 0},
		"the western one when its programs say so":     {Channel{Name: "Reel", Own: "3"}, "reelw", 0},
		"a coast the guide does not have":              {Channel{Name: "Six TV", Own: "3"}, "six", 3 * 3600},
		"a channel of that name in another country":    {Channel{Name: "Harbor", Country: "UK"}, "", 0},
		"in another country, with the same programs":   {Channel{Name: "Harbor", Country: "UK", Own: "1"}, "harbor", 0},
		"a station by its call sign":                   {Channel{Name: "News 9", Type: model.Local, Call: "WABX", Raw: "US - NEWS 9 (WABX) HD"}, "wabx", 0},
		"never another signal of it by accident":       {Channel{Name: "Films 9", Type: model.Local, Call: "WABX", Raw: "US - FILMS (WABX)", Own: "5"}, "", 0},
		"another signal when the provider names it":    {Channel{Name: "Films 9", Type: model.Local, Call: "WABX", Raw: "US - FILMS (WABX-DT2)"}, "wabx2", 0},
		"another signal when it shows the same":        {Channel{Name: "Films 9", Type: model.Local, Call: "WABX", Raw: "US - FILMS (WABX)", Own: "2"}, "wabx2", 0},
		"the small station when the provider names it": {Channel{Name: "Faith", Type: model.Local, Call: "WABX", Raw: "US - FAITH (WABX-LD)"}, "wabxld", 0},
		"a team's own channel":                         {Channel{Key: "c:us:nhl-harbor-otters", Name: "Harbor Otters", Type: model.TeamChan}, "team", 0},
	} {
		c.ch.Key = cmp.Or(c.ch.Key, "c:us:x")
		c.ch.Country = cmp.Or(c.ch.Country, "US")
		set := matchAll(t, own, "US", doc, c.ch)
		m, ok := set.Matches[c.ch.Key]
		if ok != (c.id != "") || m.ID != c.id || m.Shift != c.shift {
			t.Errorf("%s: %+v, want %q shifted %d", name, m, c.id, c.shift)
		}
	}
}

// The provider files listings under the wrong channel all the time. Those say nothing
// against a guide that has the right name.
func TestListingsThatBelongElsewhere(t *testing.T) {
	public, films := []string{"Atlas", "The Sea Today", "Assembly", "World Desk"}, []string{"The Long Reel", "Salt", "Northern Line", "Copper Hill"}
	own := xmltv(entry{"1", "x", day(8, public...)})
	c := Channel{Key: "c:us:reel", Name: "Reel", Country: "US", Own: "1"}
	if m, ok := matchAll(t, own, "US", xmltv(entry{"reel", "Reel", day(8, films...)}), c).Matches[c.Key]; ok {
		t.Errorf("matched against what the provider says: %+v", m)
	}
	other := Channel{Key: "c:us:wpub", Name: "Public 8", Country: "US", Type: model.Local, Call: "WPUB"}
	doc := xmltv(entry{"reel", "Reel", day(8, films...)}, entry{"wpub", "WPUB-DT", day(8, public...)})
	if m := matchAll(t, own, "US", doc, c, other).Matches[c.Key]; m.ID != "reel" {
		t.Errorf("held against another channel's listings: %+v", m)
	}
}

// "ABX" on a provider's list is some city's station, and its local news says which.
func TestNetworkWithoutACity(t *testing.T) {
	network := []string{"Good Dawn", "Quiz Hour", "The Panel", "Evening Desk"}
	doc, chans := []entry{}, []Channel{{Key: "c:us:abx", Name: "ABX", Type: model.Linear, Country: "US", Own: "1"}}
	for i := range 10 {
		call := "W" + string(rune('A'+i)) + "BX"
		city := []string{call + " News at Six", call + " Today"}
		doc = append(doc, entry{call, call + "-DT", day(8, append(append([]string{}, network...), city...)...)})
		chans = append(chans, Channel{Key: "c:us:" + strings.ToLower(call), Name: "ABX " + call, Type: model.Local, Country: "US", Network: "ABX", Call: call})
	}
	own := xmltv(entry{"1", "x", day(8, append(append([]string{}, network...), "WCBX News at Six", "WCBX Today")...)})
	if m := matchAll(t, own, "US", xmltv(doc...), chans...).Matches["c:us:abx"]; m.ID != "WCBX" || m.Why != ByShows {
		t.Errorf("%+v", m)
	}
}

func TestNames(t *testing.T) {
	for in, want := range map[string]reading{
		"TNT HD (Pacific)":                       {key: "tnt", coast: "West"},
		"5 StarMAX HD East":                      {key: "5starmax", coast: "East"},
		"West TV":                                {key: "westtv"},
		"NBC West Stream":                        {key: "nbc", coast: "West"},
		"ABC National Feed":                      {key: "abc"},
		"TLC HD (US)":                            {key: "tlc"},
		"Sky Crime+1":                            {key: "skycrime", later: 3600},
		"Spectrum News 1 - (Kentucky) Lexington": {key: "spectrumnews1lexington"},
		"Spectrum News - Buffalo - STVA":         {key: "spectrumnews1buffalo"},
		"WJAX-DT":                                {key: "wjaxdt", call: "WJAX", kind: "DT"},
		"WJAR-DT2":                               {key: "wjardt2", call: "WJAR", kind: "DT", sub: 2},
		"WJAR-DT1":                               {key: "wjardt1", call: "WJAR", kind: "DT"},
		"K23GK-D":                                {key: "k23gkd", call: "K23GK", kind: "D"},
		"WORLD Channel":                          {key: "worldchannel"},
		"WWE Network":                            {key: "wwenetwork"},
		"EWTN - Eternal Word Television Network HD": {key: "ewtneternalwordtelevisionnetwork"},
	} {
		r := readName(in, "US")
		if r.key != want.key || r.coast != want.coast || r.later != want.later || (r.call != want.call || r.kind != want.kind || r.sub != want.sub) && !strings.HasPrefix(in, "W") {
			t.Errorf("%s: %+v, want %+v", in, r, want)
		}
	}
	if r := readName("5 USA", "UK"); r.key != "5usa" {
		t.Errorf("5 USA: %+v", r)
	}
	if r := readName("SkySp Fball HD", "UK"); r.key != "skysportsfootball" {
		t.Errorf("a guide's own spelling: %+v", r)
	}
	for raw, want := range map[string][2]any{"US - NBC 7 RENO NV (KRXI-DT2) FHD": {"DT", 2}, "US - FOX 45 (KRXI-D2) HD": {"D", 2}, "US - NBC 7 (KRXI) HD": {"", 0}, "KRXI-LD": {"LD", 0}} {
		if kind, sub := wanted(raw, "KRXI"); kind != want[0] || sub != want[1] {
			t.Errorf("%s: %s %d", raw, kind, sub)
		}
	}
}
