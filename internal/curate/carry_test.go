package curate

import (
	"testing"
)

func TestKeysSurviveTheProvider(t *testing.T) {
	first := liveInput("USA | NEWS > US - HARBOR NEWS HD", "USA | NEWS > US - CNN HD", "USA | NEWS > US - WEATHER HOUSE HD", "USA | ESPN PLUS > US - ESPN+ 001 : DEVILS @ RANGERS DEC 23 – 7:00 PM ET")
	one := Run(first)
	second := liveInput("USA | NEWS > US - HARBOR NEWS NETWORK HD", "USA | NEWS > US - CNN FHD", "USA | NEWS > US - COOKING CORNER HD", "USA | ESPN PLUS > US - ESPN+ 001 : NEW JERSEY DEVILS @ NEW YORK RANGERS DEC 23 – 7:30 PM ET", "USA | NEWS > US - ALPHA NEWS HD")
	second.Previous = &one.Next
	two := Run(second)
	if got := two.Aliases["c:us:harbor-news"]; got != "c:us:harbor-news-network" {
		t.Errorf("a renamed channel: %q", got)
	}
	if got, ok := two.Aliases["c:us:weather-house"]; ok {
		t.Errorf("a row number given to another channel must not carry the favorite along: %q", got)
	}
	if two.Health.LostKeys != 1 || two.Health.NewAliases != 1 {
		t.Errorf("lost %d, bridged %d", two.Health.LostKeys, two.Health.NewAliases)
	}
	if e := two.Events[0].Key; e != "e:20261223:devils-rangers" || e != one.Events[0].Key {
		t.Errorf("event key %q", e)
	}
	// Numbers stay; the newcomer goes last although it sorts first.
	num := map[string]int{}
	for _, c := range two.Channels {
		num[c.Key] = c.Number
	}
	if num["c:us:cnn"] != one.Next.Numbers["c:us:cnn"] || num["c:us:alpha-news"] <= num["c:us:cnn"] || num["c:us:espn-plus-1"] != 0 {
		t.Errorf("numbers %v after %v", num, one.Next.Numbers)
	}

	if num["c:us:harbor-news-network"] != one.Next.Numbers["c:us:harbor-news"] {
		t.Errorf("a renamed channel lost its number: %v after %v", num, one.Next.Numbers)
	}

	third := liveInput("USA | NEWS > US - HARBOR NEWS CHANNEL NETWORK HD", "USA | NEWS > US - CNN HD")
	third.Previous = &two.Next
	three := Run(third)
	if got := three.Aliases["c:us:harbor-news"]; got != "c:us:harbor-news-channel-network" {
		t.Errorf("two renames in a row: %q", got)
	}

	// A group that is missing for one reading comes back under its old numbers.
	second.Previous = &three.Next
	for _, c := range Run(second).Channels {
		if c.Key == "c:us:alpha-news" && c.Number != num[c.Key] {
			t.Errorf("%s came back as %d, was %d", c.Key, c.Number, num[c.Key])
		}
	}
}

func TestTitleKeysSurviveABetterName(t *testing.T) {
	first := films("fr > FR - La Terre et l'Os - 2020 > aa")
	one := Run(first)
	second := films("fr > FR - La Terre et l'Os - 2020 > aa", "en > EN - Earth and Bone - 2020 > aa")
	second.Previous = &one.Next
	two := Run(second)
	if got := two.Aliases["m:la-terre-et-l-os-2020"]; got != "m:earth-and-bone-2020" {
		t.Errorf("aliases %v", two.Aliases)
	}
	// The French name comes back for a while: the key is itself again.
	first.Previous = &two.Next
	if got, ok := Run(first).Aliases["m:la-terre-et-l-os-2020"]; ok {
		t.Errorf("a living key must not lead elsewhere: %q", got)
	}
}

func TestWarnings(t *testing.T) {
	h := Health{LiveRows: 100, Channels: 90, Films: 1000, UnreadEvents: 30}
	h.compare(&Previous{Health: Health{LiveRows: 9000, Channels: 8000, Films: 1100, UnreadEvents: 2}})
	if len(h.Warnings) != 3 {
		t.Errorf("warnings %q", h.Warnings)
	}
}

func TestRunIsRepeatable(t *testing.T) {
	in := films("en > EN - Harbor - 2019 > a", "fr > FR - Port - 2019 > a", "de > DE - Hafen - 2019 > a", "de > DE - Hafen > b", "fr > FR - Port > b")
	want := showTitles(Run(in).Titles)
	for range 20 {
		if got := showTitles(Run(in).Titles); got != want {
			t.Fatalf("got %s\nthen %s", want, got)
		}
	}
}
