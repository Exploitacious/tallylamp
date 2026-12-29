package catalog

import (
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

var anchor = time.Date(2026, 12, 23, 1, 30, 0, 0, time.UTC)

func build(t *testing.T, s Scale, now time.Time) *Catalog {
	t.Helper()
	c, err := Build(Options{Scale: s, Seed: 1, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// Tests elsewhere name channels and titles, so the same seed must always give
// the same ones; only event dates follow the clock.
func TestSameSeedSameNames(t *testing.T) {
	a, b := build(t, Demo, anchor), build(t, Demo, anchor.Add(72*time.Hour))
	if len(a.Channels) != len(b.Channels) || len(a.Movies) != len(b.Movies) || len(a.Series) != len(b.Series) {
		t.Fatal("size depends on the clock")
	}
	for i, ch := range a.Channels {
		if ch.Slot == nil && ch.Name != b.Channels[i].Name {
			t.Fatalf("channel %d: %q then %q", i, ch.Name, b.Channels[i].Name)
		}
	}
	for i, m := range a.Movies {
		if m.Film.Title != b.Movies[i].Film.Title {
			t.Fatalf("movie %d: %q then %q", i, m.Name, b.Movies[i].Name)
		}
	}
}

func TestDemoHasTheMess(t *testing.T) {
	c := build(t, Demo, anchor)
	want := map[string]*regexp.Regexp{
		"divider":             regexp.MustCompile(`^#{4,5} .* #{4,5}`),
		"quality copies":      regexp.MustCompile(`^US - MERIDIAN NEWS (UHD\+|UHD|HD)`),
		"affiliate":           regexp.MustCompile(`^US - NVC \d+ .+ \([KW][A-Z]{3}`),
		"dated event":         regexp.MustCompile(`[A-Z]{3} \d{1,2} – \d{1,2}:\d\d [AP]M ET / .*UK$`),
		"tournament mat":      regexp.MustCompile(`Wrestling - .+ \(Mat \d\) - \d+/\d+ \d\d:\d\d ET`),
		"no event":            regexp.MustCompile(`: NO EVENT`),
		"empty slot":          regexp.MustCompile(`\d\d : $`),
		"team feed":           regexp.MustCompile(` TEAMS - `),
		"24/7 loop":           regexp.MustCompile(`24/7 \| `),
		"catch-up mark":       regexp.MustCompile(`◉`),
		"language prefix":     regexp.MustCompile(`^CAFR - `),
		"odd HEVC channel":    regexp.MustCompile(OddHEVC),
		"odd AC-3 channel":    regexp.MustCompile(OddAC3),
		"odd interlaced feed": regexp.MustCompile(OddInterlaced),
	}
	for _, ch := range c.Channels {
		for what, re := range want {
			if re.MatchString(ch.Name) {
				delete(want, what)
			}
		}
	}
	for what := range want {
		t.Errorf("no %s among %d live rows", what, len(c.Channels))
	}
	if n := len(c.Channels); n < 380 || n > 480 || len(c.Films) != 604 || len(c.Shows) != 150 {
		t.Errorf("demo size: %d live, %d films, %d shows", n, len(c.Films), len(c.Shows))
	}
	// Copies of a film in different languages share one poster hash.
	shared := map[string]map[string]bool{}
	for _, m := range c.Movies {
		if shared[m.Film.Art] == nil {
			shared[m.Film.Art] = map[string]bool{}
		}
		shared[m.Film.Art][m.Lang] = true
	}
	multi := 0
	for _, langs := range shared {
		if len(langs) > 1 {
			multi++
		}
	}
	if multi < 50 {
		t.Errorf("only %d films have copies in several languages", multi)
	}
}

func TestFullSize(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the full catalog")
	}
	c := build(t, Full, anchor)
	if len(c.Channels) != 9306 || len(c.Movies) != 157000 || len(c.Series) != 51000 {
		t.Fatalf("full size: %d live, %d movies, %d series", len(c.Channels), len(c.Movies), len(c.Series))
	}
	from, to := c.GuideWindow()
	programs := 0
	for _, ch := range c.Channels {
		c.Programmes(ch, ch.Name, from, to, func(Programme) { programs++ })
	}
	if programs < 120000 || programs > 160000 {
		t.Errorf("guide has %d programs, want about 140,000", programs)
	}
	ids := map[int]bool{}
	for _, ch := range c.Channels {
		ids[ch.ID] = true
		if strings.ContainsAny(ch.Name, "\n\t") {
			t.Fatalf("row name with a control character: %q", ch.Name)
		}
	}
	if len(ids) != len(c.Channels) {
		t.Error("live ids repeat")
	}
}

func TestEpisodes(t *testing.T) {
	c := build(t, Demo, anchor)
	s := c.Series[0]
	eps := c.Episodes(s)
	if len(eps) == 0 {
		t.Fatal("a series with no episodes")
	}
	got, ep := c.SeriesOfEpisode(eps[len(eps)-1].ID)
	if got != s || ep == nil || ep.Number != eps[len(eps)-1].Number {
		t.Fatalf("episode %d does not lead back to its series", eps[len(eps)-1].ID)
	}
	if _, ep := c.SeriesOfEpisode(1); ep != nil {
		t.Error("an unknown episode id must find nothing")
	}
}

// TestNightly holds the talk show to what the recorder is tried against: new on four nights at eleven of
// the house's clock, with the same host on Mondays, repeated, and never marked.
func TestNightly(t *testing.T) {
	zone, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	c, err := Build(Options{Now: time.Date(2027, 1, 4, 12, 0, 0, 0, time.UTC), Zone: zone})
	if err != nil {
		t.Fatal(err)
	}
	var ch *Channel
	for _, x := range c.Channels {
		if x.Brand != nil && x.Brand.Name == NightlyBrand {
			ch = x
			break
		}
	}
	if ch == nil {
		t.Fatalf("the demo has no %s", NightlyBrand)
	}
	var at []string
	last := time.Time{}
	from := time.Date(2027, 1, 4, 5, 0, 0, 0, zone)
	c.Programmes(ch, ch.Name, from, from.Add(48*time.Hour), func(p Programme) {
		if p.Start.Before(last) {
			t.Errorf("%s at %v overlaps the one before", p.Title, p.Start)
		}
		last = p.Stop
		if p.Title == NightlyShow && !p.Start.Before(from) {
			at = append(at, p.Start.In(zone).Format("Mon 15:04"))
			if p.New || p.Repeat {
				t.Error("it is marked")
			}
		}
	})
	want := []string{"Mon 10:00", "Mon 17:00", "Mon 23:00", "Tue 00:45", "Tue 10:00", "Tue 17:00", "Tue 23:00", "Wed 00:45"}
	if !slices.Equal(at, want) {
		t.Errorf("on at %q, want %q", at, want)
	}
}

// Groups for adults are there when asked for, behind everything else: every other row keeps its number and its programs.
func TestGroupsForAdultsMoveNothing(t *testing.T) {
	plain := build(t, Demo, anchor)
	with, err := Build(Options{Scale: Demo, Now: anchor, Zone: time.UTC, Late: true})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(with.LiveCategories) - len(plain.LiveCategories); n != 2 {
		t.Errorf("%d more groups, want 2", n)
	}
	for i, ch := range with.Channels {
		if i >= len(plain.Channels) {
			if !ch.Adult {
				t.Errorf("%s is not marked", ch.Name)
			}
		} else if was := plain.Channels[i]; ch.Name != was.Name || ch.ID != was.ID || ch.Num != was.Num {
			t.Fatalf("%s was %s", ch.Name, was.Name)
		}
	}
}

// The second guide has programs for channels of which the provider's says nothing, by plain names, each once.
func TestTheSecondGuideKnowsMore(t *testing.T) {
	c := build(t, Demo, anchor)
	names := map[string]Listed{}
	for _, x := range c.Another() {
		if _, twice := names[x.Name]; twice {
			t.Errorf("%s is there twice", x.Name)
		}
		names[x.Name] = x
	}
	more := 0
	for _, ch := range c.Channels {
		x, ok := names[plainName(ch.Name)]
		if !ok || ch.Guide == GuideReal {
			continue
		}
		n := 0
		c.AnotherDay(x, anchor, anchor.Add(6*time.Hour), func(p Programme) {
			if p.Title != ch.Name {
				n++
			}
		})
		if n > 1 {
			more++
		}
	}
	if more < 10 {
		t.Errorf("it knows what is on for %d channels the provider has nothing of", more)
	}
}

// An awkward provider still answers, and an empty one is no error.
func TestAwkwardAndEmpty(t *testing.T) {
	c, err := Build(Options{Awkward: true})
	if err != nil {
		t.Fatal(err)
	}
	seen, twice, empty := map[int]bool{}, 0, 0
	for _, ch := range c.Channels {
		if seen[ch.ID] {
			twice++
		}
		if seen[ch.ID] = true; ch.Name == "" {
			empty++
		}
	}
	long, backwards := 0, 0
	from, to := c.GuideWindow()
	for _, ch := range c.Channels[:60] {
		c.Programmes(ch, ch.Name, from, to, func(p Programme) {
			if p.Stop.Sub(p.Start) >= 40*time.Hour {
				long++
			}
			if p.Stop.Before(p.Start) {
				backwards++
			}
		})
	}
	most := 0
	for _, s := range c.Series {
		most = max(most, len(c.Episodes(s)))
	}
	if twice == 0 || empty == 0 || long == 0 || backwards == 0 || most < awkwardEpisodes {
		t.Errorf("%d rows twice, %d without a name, %d programs of 40 hours, %d that end before they begin, %d episodes", twice, empty, long, backwards, most)
	}
	if c, err = Build(Options{Scale: Empty}); err != nil || len(c.Channels)+len(c.Movies)+len(c.Series) != 0 {
		t.Errorf("an empty provider: %v", err)
	}
}
