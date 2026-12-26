package play

import (
	"testing"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// That a screen could not decode a source is remembered for that screen, and only when it says so.
func TestTroubleStaysWithTheScreen(t *testing.T) {
	p := &Player{fragile: map[[2]string]bool{}}
	for _, c := range []struct {
		screen, src string
		now, want   bool
	}{
		{"tv", "live:1", false, false},
		{"tablet", "live:1", true, true},
		{"tablet", "live:1", false, true}, // when it comes back to the channel
		{"tablet", "live:2", false, false},
		{"tv", "live:1", false, false},
		{"tv", "", true, true}, // a recording has no source
		{"tv", "", false, false},
	} {
		if got := p.careful(c.screen, model.SourceID(c.src), c.now); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}
