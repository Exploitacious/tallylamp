package line

import (
	"testing"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// What was watched privately stays private when the last of those screens has gone and the line still has its stream:
// whoever writes the house log then would name it.
func TestAPrivateStreamStaysPrivateWhenNobodyIsLeftOnIt(t *testing.T) {
	world(t, func(t *testing.T, _ *house, l *Line) {
		hidden := sam
		hidden.Private = true
		must(t, l, person(hidden, espn))
		is := func(want bool, what string) {
			t.Helper()
			if got := l.Status().Use.Private; got != want {
				t.Errorf("%s: private %v, want %v", what, got, want)
			}
		}
		is(true, "claimed privately")
		l.Watching(espn, nil)
		is(true, "they left")
		l.Watching(espn, []model.Viewer{mila})
		is(false, "somebody watches it openly")
		l.Watching(espn, nil)
		is(false, "and left")
		l.Watching(espn, []model.Viewer{hidden}) // the switch, turned on while it plays
		l.Watching(espn, nil)
		is(true, "turned private and left")
	})
}
