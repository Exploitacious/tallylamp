package text

import "testing"

func TestDevicesInSentences(t *testing.T) {
	for _, c := range [][3]string{ // the name, inside a sentence, where it is on
		{"Living room TV", "the living room TV", "in the living room"},
		{"living room tv", "the living room tv", "in the living room"},
		{"The living room TV", "the living room TV", "in the living room"},
		{"The TV", "the TV", "on the TV"},
		{"TV", "the TV", "on the TV"},
		{"TV upstairs", "the TV upstairs", "on the TV upstairs"},
		{"Upstairs TV", "the upstairs TV", "upstairs"},
		{"Kids' room TV", "the kids' room TV", "in the kids' room"},
		{"Kids TV", "the kids TV", "on the kids TV"},
		{"Kitchen iPad", "the kitchen iPad", "in the kitchen"},
		{"Kitchen", "the kitchen", "in the kitchen"},
		{"Samsung TV", "the Samsung TV", "on the Samsung TV"},
		{"Shield", "the Shield", "on the Shield"},
		{"NVIDIA Shield", "the NVIDIA Shield", "on the NVIDIA Shield"},
		{"LG", "the LG", "on the LG"},
		{"Mila's phone", "Mila's phone", "on Mila's phone"},
		{"Mila’s iPad", "Mila’s iPad", "on Mila’s iPad"},
		{"Chris' TV", "Chris' TV", "on Chris' TV"},
		{"My TV", "my TV", "on my TV"},
		{"This computer", "this computer", "on this computer"},
		{"  Bed   room ", "the bed room", "in the bed room"},
		{"Another app", "the other app", "on another app"},
		{"", "the other app", "on another app"},
		{"the", "the", "on the"}, // nobody calls it that, and nothing breaks when they do
	} {
		if got := InSentence(c[0]); got != c[1] {
			t.Errorf("InSentence(%q) = %q, want %q", c[0], got, c[1])
		}
		if got := WhereOn(c[0]); got != c[2] {
			t.Errorf("WhereOn(%q) = %q, want %q", c[0], got, c[2])
		}
	}
	for name, want := range map[string]string{"The TV": "On the TV", "Living room TV": "On in the living room", "Upstairs TV": "On upstairs", "Mila's phone": "On Mila's phone", "": "On another app"} {
		if got := OnWhere(name, false); got != want {
			t.Errorf("OnWhere(%q) = %q, want %q", name, got, want)
		}
	}
	for name, want := range map[string]string{"Desk": "On Desk", "Kitchen iPad": "On in the kitchen"} {
		if got := OnWhere(name, true); got != want {
			t.Errorf("our %q: %q, want %q", name, got, want)
		}
	}
}
