package line

import (
	"slices"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// ---- a second picture on one screen ----

// standsAside says whether the holder may give way to a picture that stands beside others on its
// screen. It is decided here, with the line's own state, because between a look before and the claim
// somebody else may have taken the line. Such a picture takes the line from nobody: not from another
// screen, not from a recording, and not from another picture of its own screen, but for the one it takes
// the place of. What is brought in for later, and our own stream with nobody left on it, are nobody's.
func (g *grant) standsAside(c model.Claim) bool {
	switch {
	case g.claim.Priority == model.PriFetch:
		return true
	case g.recording != nil || len(g.othersThan(c.Who)) > 0:
		return false
	}
	return len(g.viewers) == 0 || g.id == c.Instead
}

// private: all of the screens on it watch privately, or all of those did that were last on it: what they were on is
// no less theirs when they have gone and we still have the stream. A recording is the house's.
func private(g *grant) bool {
	return g.recording == nil && g.private
}

// sees notes who is on a grant now.
func (g *grant) sees(who []model.Viewer) {
	g.viewers = who
	if len(who) > 0 {
		g.private = !slices.ContainsFunc(who, func(v model.Viewer) bool { return !v.Private })
	}
}
