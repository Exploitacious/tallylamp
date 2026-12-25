package origin

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// The table in the binary, by works that everybody knows.
func TestTheTable(t *testing.T) {
	got, err := loaded()
	if err != nil {
		t.Fatal(err)
	}
	if len(got.hash) < 300_000 || len(file) > 2_000_000 {
		t.Errorf("%d names in %d bytes", len(got.hash), len(file))
	}
	for _, c := range []struct {
		kind model.TitleKind
		name string
		year int
		want string
	}{
		{model.Film, "Parasite", 2019, "ko"},
		{model.Film, "Gisaengchung", 2019, "ko"},
		{model.Film, "The Godfather", 1972, "en"},
		{model.Film, "Godfather", 1972, "en"},
		{model.Film, "The Godfather Part II", 1974, "en"},
		{model.Film, "The Godfather 2", 1974, "en"},
		{model.Film, "Spirited Away", 2001, "ja"},
		{model.Film, "Spirited Away", 2002, "ja"}, // a list goes by the year it came to America
		{model.Film, "Spirited Away", 2009, ""},
		{model.Film, "Spirited Away", 0, "ja"},
		{model.Film, "Amélie", 2001, "fr"},
		{model.Show, "Squid Game", 2021, "ko"},
		{model.Show, "Money Heist", 2017, "es"},
		{model.Show, "La casa de papel", 2017, "es"},
		{model.Show, "Breaking Bad", 2008, "en"},
		{model.Show, "Dark", 2017, "de"},
		{model.Film, "Harbor Dogs of Nowhere", 2019, ""},
		{model.Film, "", 2019, ""},
	} {
		if got := Of(c.kind, c.year, c.name); got != c.want {
			t.Errorf("%s %q %d is %q, want %q", c.kind, c.name, c.year, got, c.want)
		}
	}
}

// The first name that the table has decides: another one is not asked when works of the first
// disagree, because it may be another film's.
func TestOtherNames(t *testing.T) {
	if got := Of(model.Film, 2019, "Harbor Dogs of Nowhere", "Gisaengchung"); got != "ko" {
		t.Errorf("by its other name: %q", got)
	}
	if got := Of(model.Film, 1972, "The Godfather", "Gisaengchung"); got != "en" {
		t.Errorf("by its first name: %q", got)
	}
}

func TestPack(t *testing.T) {
	works := []Work{
		{model.Film, []string{"The Harbor", "Le Port"}, []int{1990}, []string{"fr"}},
		{model.Film, []string{"Harbor"}, []int{1992}, []string{"en"}},
		{model.Film, []string{"Two Rivers"}, []int{2001}, []string{"ko"}},
		{model.Film, []string{"Two Rivers"}, []int{2001}, []string{"ja"}},
		{model.Film, []string{"Three Rivers"}, []int{2001}, []string{"ko"}},
		{model.Film, []string{"Three Rivers"}, []int{2001}, []string{"ja", "ko"}},
		{model.Film, []string{"Night Bus"}, []int{2010}, []string{"da", "en"}},
		{model.Show, []string{"Night Bus"}, []int{2010}, []string{"da"}},
		{model.Show, []string{"Late Ferry"}, []int{2018}, []string{"zh"}},
		{model.Show, []string{"Late Ferry"}, []int{2017}, []string{"en"}},
		{model.Film, []string{"Long Winter"}, []int{2012}, nil},
		{model.Film, []string{"Long Winter"}, []int{2012}, []string{"pl"}},
		{model.Film, []string{"Short Winter"}, []int{2012}, nil},
		{model.Film, []string{"Old Reel"}, nil, []string{"ru"}},
	}
	for i := range 4000 { // enough for steps of all sizes
		works = append(works, Work{model.Show, []string{fmt.Sprint("Number ", i*i)}, []int{1900 + i%100}, []string{[]string{"tr", "en"}[i%2]}})
	}
	b, err := Pack(works)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := Pack(works); err != nil || !bytes.Equal(b, again) {
		t.Errorf("the same works make another file (%v)", err)
	}
	tab, err := unpack(string(b))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		kind model.TitleKind
		name string
		year int
		want string
	}{
		{model.Film, "Harbor", 1990, "fr"},
		{model.Film, "Harbor", 1992, "en"},
		{model.Film, "Harbor", 1989, "fr"},
		{model.Film, "Harbor", 1991, ""}, // both are a year off
		{model.Film, "Harbor", 1993, "en"},
		{model.Film, "Harbor", 1994, ""},
		{model.Film, "Night Bus", 1960, ""},
		{model.Show, "Late Ferry", 2018, "zh"},
		{model.Show, "Late Ferry", 2019, ""}, // which of the two?
		{model.Film, "Harbor", 0, ""},
		{model.Film, "Le port", 0, "fr"},
		{model.Film, "Two Rivers", 2001, ""},
		{model.Film, "Three Rivers", 2001, "ko"},
		{model.Film, "Night Bus", 2010, "en"},
		{model.Show, "Night Bus", 2010, "da"},
		{model.Film, "Long Winter", 2012, ""},
		{model.Film, "Short Winter", 2012, ""},
		{model.Film, "Old Reel", 0, "ru"},
		{model.Film, "Old Reel", 1931, ""},
		{model.Show, "Number 15992001", 1999, "en"},
		{model.Show, "Harbor", 1990, ""},
	} {
		if got, _ := tab.of(key(c.kind, c.name), c.year); got != c.want {
			t.Errorf("%s %q %d is %q, want %q", c.kind, c.name, c.year, got, c.want)
		}
	}
	for cut := 0; cut < len(b); cut += 11 { // a damaged file is an error, never a crash
		if _, err := unpack(string(b[:cut])); err == nil && cut < len(b)-8 {
			t.Fatalf("%d of %d bytes were taken for a table", cut, len(b))
		}
	}
}

func BenchmarkOf(b *testing.B) {
	for b.Loop() {
		Of(model.Film, 1974, "The Godfather Part II")
	}
}
