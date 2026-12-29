package store

import "testing"

// A recording that turns out shorter than its program: everybody's place keeps its position and gets the real length, and
// what is past the end by then counts as watched.
func TestAPlaceGetsTheRealLength(t *testing.T) {
	s, c := open(t)
	ok(t, s.CreateProfile(ctx, Profile{ID: "ada", Name: "Ada", Kind: Adult, Color: "docs"}))
	save := func(who string, pos float64) {
		_, err := s.SaveProgress(ctx, who, Progress{Key: "r:5", Pos: pos, Dur: 901, Meant: true, Screen: "tv", Updated: c.now(), Acted: c.now()})
		ok(t, err)
	}
	save("sam", 39)
	save("ada", 600)
	seen := func(pos float64) bool { return pos >= 67 }
	moved, err := s.Measure(ctx, "r:5", 73, seen)
	ok(t, err)
	must(t, len(moved) == 2, "moved %v", moved)
	sam := got(s.Progress(ctx, "sam", "r:5"))(t)
	must(t, sam.Pos == 39 && sam.Dur == 73 && !sam.Finished, "sam: %+v", sam)
	ada := got(s.Progress(ctx, "ada", "r:5"))(t)
	must(t, ada.Pos == 73 && ada.Dur == 73 && ada.Finished, "ada: %+v", ada)
	must(t, got(s.SeenMarks(ctx, "ada"))(t)["r:5"].Seen && !got(s.SeenMarks(ctx, "sam"))(t)["r:5"].Seen, "who has watched it")
	cards := got(s.CardPlaces(ctx, "sam", []string{"r:5"}))(t)
	must(t, cards["r:5"].Dur == 73, "on a card: %+v", cards["r:5"])

	// Told again, nothing is written.
	moved, err = s.Measure(ctx, "r:5", 73.4, seen)
	ok(t, err)
	must(t, len(moved) == 0, "moved again: %v", moved)
}
