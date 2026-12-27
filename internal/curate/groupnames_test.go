package curate

import "testing"

func TestGroupNames(t *testing.T) {
	names := map[string]string{
		"USA | ENTERTAINMENT":   "Entertainment",
		"US| SPORTS HD":         "Sports HD",
		"USA | NEWS":            "News (USA)", // read alike without their countries
		"UK | NEWS":             "News (UK)",
		"UK ▎ DOCUMENTARY":      "Documentary",
		"VIP | US | 4K":         "4K",
		"[EN] | MUSIC":          "Music",
		"USA LOCALS":            "Locals",
		"##### KIDS #####":      "Kids",
		"24/7 | COMEDY":         "24/7 | Comedy", // that is what is in it
		"NHL - TEAMS":           "NHL - Teams",
		"IN CONCERT":            "In Concert", // no country without something that sets it apart
		"USA |":                 "USA",
		"My Provider ★ Movies":  "Movies", // its own rule
		"MY PROVIDER ★ SERIES":  "Series",
		"Regional":              "Regional",
		"FR | CINÉMA":           "Cinéma",
		"US | WEEKEND":          "US | WEEKEND", // three alike, and two with one country: nothing tells them apart
		"USA | VIP | WEEKEND":   "Weekend (USA)",
		"US | HD | WEEKEND HD":  "HD | Weekend HD",
		"USA | US | WEEKEND":    "USA | US | WEEKEND",
		"Peacock: Live & Plus+": "Peacock: Live & Plus+",
	}
	var raw []string
	for n := range names {
		raw = append(raw, n)
	}
	got := GroupNames(raw, []string{"My Provider", "my provider ★"})
	for n, want := range names {
		if got[n] != want {
			t.Errorf("%q reads %q, want %q", n, got[n], want)
		}
	}
	if got := GroupNames([]string{"USA | NEWS"}, nil)["USA | NEWS"]; got != "News" {
		t.Errorf("alone it is %q", got)
	}
}
