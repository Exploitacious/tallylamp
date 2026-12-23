package text

import (
	"strings"
	"testing"
)

func TestFold(t *testing.T) {
	for in, want := range map[string]string{
		"SAINT MARY'S  @ Québec": "saint marys quebec",
		"Saint Mary’s":           "saint marys",
		"AMC+":                   "amc plus",
		"A&E East":               "a and e east",
		"C-SPAN 2":               "c span 2",
		"Conan O'Brien, d'une":   "conan obrien d une",
		"S.W.A.T. (2017)":        "swat 2017",
		"Dr. Who":                "dr who",
		"St. Louis":              "st louis",
		"10,000 BC":              "10000 bc",
		"1,2,3 Go":               "1 2 3 go",
		"Straße Łódź Ægir":       "strasse lodz aegir",
		"İstanbul'da Işık":       "istanbulda isik",
		"ᴿᴬᵂ HD²":                "raw hd2",
		"\u200eFR – l\u2019Été":  "fr l ete",
		"ﺩﺭاﻣﺎ":                  "دراما",
		"مُسَلْسَل أحمد":         "مسلسل احمد",
		"Μυστήριο":               "μυστηριο",
		"हिन्दी":                 "हिन्दी",
		"ドラマ":                    "ドラマ",
		"Ke$ha $5":               "kesha 5",
		"  ##### NEWS #####  ":   "news",
		"":                       "",
	} {
		if got := Fold(in); got != want {
			t.Errorf("Fold(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSlugLongNamesStayDistinct(t *testing.T) {
	a := Slug(Fold(strings.Repeat("the proud lady looked down on the guard ", 4) + "one"))
	b := Slug(Fold(strings.Repeat("the proud lady looked down on the guard ", 4) + "two"))
	if a == b || len(a) > maxSlug || len(b) > maxSlug || strings.Contains(a, "--") {
		t.Errorf("slugs %q %q", a, b)
	}
	if got := Slug(Fold("Spider-Man: No Way Home")); got != "spider-man-no-way-home" {
		t.Errorf("slug %q", got)
	}
	_ = Slug(strings.Repeat("ドラマ", 40)) // cut inside a rune must not panic or split it
	if s := Slug(strings.Repeat("ドラマ", 40)); !strings.Contains(s, "-") || strings.ContainsRune(s, '\uFFFD') {
		t.Errorf("slug %q", s)
	}
}

func TestRoman(t *testing.T) {
	for in, want := range map[string]int{"ii": 2, "iv": 4, "ix": 9, "xxvii": 27, "x": 0, "v": 0, "iiii": 0, "vix": 0, "dix": 0, "xl": 0} {
		if got, _ := Roman(in); got != want {
			t.Errorf("Roman(%q) = %d, want %d", in, got, want)
		}
	}
}
