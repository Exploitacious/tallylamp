package line

import (
	"slices"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// ---- a screen that always comes first ----

// The TV in the living room has the line whenever somebody in front of it wants something: nobody
// there wants to negotiate with a phone upstairs (docs/LINE.md, "A screen that comes first"). An app
// outside gets that from the engine, which ends our stream for it. A screen of our own gets it here.

// first is another screen that comes first among those that watch, nil when there is none.
func (g *grant) first(who model.Viewer) *model.Viewer {
	others := g.othersThan(who)
	if i := slices.IndexFunc(others, func(v model.Viewer) bool { return v.First }); i >= 0 {
		return &others[i]
	}
	return nil
}

// keptFrom: a grown-up took this from that very screen, so until the program is over it has to
// ask like any other.
func (g *grant) keptFrom(who model.Viewer) bool { return g.kept() && g.line.taken.Keeps(who) }

// yieldsToFirst says whether whoever has the line gives it to a screen that comes first without
// being asked. Among such screens the newest wish wins. A film that needs the rest of itself is
// no new wish: two of them would take the line from each other all evening.
func (g *grant) yieldsToFirst(c model.Claim) bool {
	switch {
	case !c.First || c.Priority != model.PriPerson || g.keptFrom(c.Who):
		return false
	case g.recording != nil && g.recording.Must:
		return false
	}
	return g.first(c.Who) == nil || c.Pressed.After(g.claim.Pressed)
}

// tookFrom is what a grown-up takes from a screen that comes first with this claim, nil when it is
// no such thing: what that screen has let somebody have is not taken with a confirmation, and between two of them
// there is nothing to hold on to.
func (g *grant) tookFrom(c model.Claim) *model.Taken {
	v := g.first(c.Who)
	if v == nil || !c.Take || !c.Who.Adult || c.Who.First {
		return nil
	}
	others := slices.DeleteFunc(slices.Clone(g.othersThan(c.Who)), func(o model.Viewer) bool { return !o.First || o.Screen == v.Screen })
	return &model.Taken{Screen: v.Screen, Others: others, By: c.Who, Told: true, From: model.ExternalUse{
		Source: g.claim.Source, Channel: g.claim.Channel, Key: g.claim.Key, Title: g.claim.Title, Client: v.Where, Addr: v.Addr, Started: g.at,
	}}
}

// elsewhere are the apps that would lose a picture somebody else is looking at. One on the box of
// the screen that asks is not: whoever sits there has just left it for us. For a screen that woke up
// by itself or a film retrying for more bytes nobody has left anything.
func elsewhere(c model.Claim, uses []model.ExternalUse) []model.ExternalUse {
	if !c.Take && (!c.First || c.Pressed.IsZero()) {
		return uses
	}
	return slices.DeleteFunc(slices.Clone(uses), c.Who.SameBox)
}

// ownBox is the box where somebody has just gone from another app to ours. That app may not have
// noticed and try to get its stream back, and with ours opened in its user's name it would. It is kept
// out until it has surely given up, and nobody has to be told: it is let in at once when the screen is silent.
// Not longer, because what is kept from it is kept from every other TV on the same login.
type ownBox struct {
	screen string
	until  time.Time
}

// unbox ends that when its time has come.
func (l *Line) unbox(now time.Time) {
	if l.box.screen == "" || now.Before(l.box.until) {
		return
	}
	l.box = ownBox{}
	if g := l.holder; l.phase == held && g.kept() && l.taken == nil && !now.Before(l.firmBy) {
		l.letIn(g, false)
	}
}

func (b ownBox) holds(who model.Viewer, now time.Time) bool {
	return b.screen != "" && b.screen == who.Screen && now.Before(b.until)
}

// sooner puts claims in the order they are answered in: the one the holder stopped for, then by
// rank, then screens that come first, the newest wish of theirs before the others.
func sooner(a, b *request) int {
	switch {
	case a.won != b.won:
		return order(a.won)
	case a.claim.Priority != b.claim.Priority:
		return int(b.claim.Priority) - int(a.claim.Priority)
	case a.claim.First != b.claim.First:
		return order(a.claim.First)
	case a.claim.First:
		return b.claim.Pressed.Compare(a.claim.Pressed)
	}
	return 0
}

func order(first bool) int {
	if first {
		return -1
	}
	return 1
}
