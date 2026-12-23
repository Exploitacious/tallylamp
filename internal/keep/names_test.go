package keep

import (
	"testing"

	"github.com/Exploitacious/tallylamp/internal/model"
)

func TestTheSameShow(t *testing.T) {
	for _, c := range []struct {
		a, b string
		same bool
	}{
		{"The Daily Show", "the daily show", true},
		{"The Daily Show", "Daily Show", true},
		{"The Daily Show", "Daily Show, The", true},
		{"The Daily Show", "The Daily Show!", true},
		{"The Daily Show", "The  Daily-Show", true},
		{"The Daily Show", "The Daily Show With Jon Stewart", true},
		{"Daily show with john stewart", "The Daily Show", true},
		{"The Daily Show with Trevor Noah", "The Daily Show with Jon Stewart", true},
		{"The Daily Show", "The Daily Show (2026)", true},
		{"The Daily Show 2025", "The Daily Show", true},
		{"The Daily Show (1996)", "The Daily Show (2026)", false},
		{"The Daily Show", "The Daily Show (New)", true},
		{"The Daily Show", "Live: The Daily Show", true},
		{"The Daily Show", "The Daily Show - New", true},
		{"The Daily Show", "The Daily Show: Ears Edition", false},
		{"The Daily Show with Jon Stewart", "The Daily Show: Ears Edition", false},
		{"The Daily Show", "The Daily Show Presents: A Night Out", false},
		{"The Daily Show", "The Nightly Show", false},
		{"The Tonight Show", "The Tonight Show Starring Jimmy Fallon", true},
		{"Today", "Today With Hoda & Jenna", false},
		{"Dancing with the Stars", "Dancing", false},
		{"Keeping Up with the Kardashians", "Keeping Up", false},
		{"S.W.A.T.", "SWAT", true},
		{"Law & Order", "Law and Order", true},
		{"Law & Order", "Law & Order: Organized Crime", false},
		{"1923", "1923", true},
		{"1923", "1883", false},
		{"Space 1999", "Space", true}, // on one channel that is a risk worth taking
		{"The Office (US)", "The Office", true},
		{"", "", false},
	} {
		if got := showOf(c.a).is(showOf(c.b)); got != c.same {
			t.Errorf("%q and %q: %v", c.a, c.b, got)
		}
		if got := showOf(c.b).is(showOf(c.a)); got != c.same {
			t.Errorf("%q and %q the other way round: %v", c.b, c.a, got)
		}
	}
	for in, want := range map[string][2]string{
		"Daily Show with John Stewart": {"Daily Show", "John Stewart"},
		"The Late Lamp":                {"The Late Lamp", ""},
		"Dancing with the Stars":       {"Dancing with the Stars", ""},
	} {
		if name, who := Presented(in); name != want[0] || who != want[1] {
			t.Errorf("%q is %q with %q", in, name, who)
		}
	}
}

func TestWhoAProgramNames(t *testing.T) {
	for _, c := range []struct {
		p    model.Program
		want []string
		ok   bool
	}{
		{model.Program{Desc: "Jon Stewart hosts. Guest: a senator."}, []string{"Jon Stewart"}, true},
		{model.Program{Desc: "Jon Stewart hosts. Guest: a senator."}, []string{"john stewart"}, true},
		{model.Program{Cast: "Desi Lydic, Jon Stewart"}, []string{"Jon Stewart"}, true},
		{model.Program{Title: "The Daily Show With Jon Stewart"}, []string{"Jon Stewart"}, true},
		{model.Program{Sub: "Rangers at Devils"}, []string{"Sabres", "Devils"}, true},
		{model.Program{Desc: "Martha Stewart cooks."}, []string{"Jon Stewart"}, false},
		{model.Program{Desc: "Joe Stewart cooks."}, []string{"Jon Stewart"}, false}, // three letters are too few to guess
		{model.Program{Desc: "Stewart and Jon"}, []string{"Jon Stewart"}, false},
		{model.Program{Desc: "An hour of news."}, []string{"new"}, false},
		{model.Program{Sub: "Jon", Desc: "Stewart"}, []string{"Jon Stewart"}, false},
		{model.Program{Desc: "News satire."}, []string{"  "}, false},
	} {
		if got := names(c.p, c.want); got != c.ok {
			t.Errorf("%+v names %q: %v", c.p, c.want, got)
		}
	}
}
