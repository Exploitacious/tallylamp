package line

import (
	"context"
	"slices"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// ---- what was taken from the TV, and how it gets it back ----

// A TV app cannot be asked for the line, and once an adult has taken it, it cannot get it
// back by asking either: our stream is opened in our own name, where the engine does not
// end it for the app. So we find out whether somebody is standing in front of that TV,
// from what the engine turned away, and the player says so and ends it in time. A screen of
// ours that comes first is the same TV with our app on it: what was taken from it is out of its
// reach, and out of that of an app on it, and its wish is seen here.

const (
	knockEvery = 5 * time.Second
	knockLimit = 8 * time.Second // the first answer can be a log of some megabytes
)

type doorman struct {
	opener model.HouseOpener
	asking bool
	last   time.Time               // when the engine was asked who it turned away
	opened map[model.SourceID]bool // by us since then: a refusal of one of these is our own
}

// took notes from whom an adult takes the line.
func (l *Line) took(t model.Taken, now time.Time) {
	t.At = now
	l.taken, l.firmBy = &t, now.Add(firmFor)
	l.door.opened, l.door.last = map[model.SourceID]bool{}, time.Time{}
}

// asks: whoever the line is kept from has asked for something and was turned away. sure is a
// press on a screen of ours.
func (l *Line) asks(src model.SourceID, sure bool, now time.Time) {
	t := l.taken
	if !t.Waiting(now) {
		t.Since, t.Sure = now, false
	}
	t.Asked, t.Wants, t.Sure = now, src, t.Sure || sure
}

// keptBy: a new grant. One that the app may end keeps nothing from it.
func (l *Line) keptBy(g *grant) {
	if !g.firm {
		l.taken = nil
	}
	if l.taken != nil {
		l.door.opened[g.claim.Source] = true
	}
}

// keeping is the Taken of a status: only while something of ours is in the app's way.
func (l *Line) keeping() *model.Taken {
	if l.taken == nil || l.holder == nil || !l.holder.kept() {
		return nil
	}
	t := *l.taken
	t.Told = t.Told || !t.Asked.IsZero()
	t.Yields = t.Screen != "" || l.tvDoor()
	return &t
}

// tvDoor: a stream can be opened in the TV app's name.
func (l *Line) tvDoor() bool { return l.door.opener != nil && l.door.opener.AsTV() != nil }

// nextKnock is when to ask the engine whom it turned away, zero for not at all.
func (l *Line) nextKnock() time.Time {
	if _, ok := l.engine.(model.Doorman); !ok || l.door.asking || l.phase != held || l.keeping() == nil {
		return time.Time{}
	}
	return l.door.last.Add(knockEvery)
}

func (l *Line) knock() {
	engine, taken := l.engine.(model.Doorman), l.taken
	l.door.asking, l.door.last = true, time.Now()
	l.wg.Go(func() {
		ctx, cancel := context.WithTimeout(l.ctx, knockLimit)
		defer cancel()
		asked, told, err := engine.TurnedAway(ctx)
		l.do(func() {
			l.door.asking = false
			if l.taken != taken { // it was given back, or taken again
				return
			}
			if err != nil {
				l.log.Debug("line: the engine could not say whom it turned away", "error", err) // may name an address
				told = false
			}
			l.taken.Told = told || l.taken.Screen != ""
			asked = slices.DeleteFunc(asked, func(s model.SourceID) bool { return l.door.opened[s] })
			if len(asked) > 0 {
				l.asks(asked[len(asked)-1], false, time.Now())
			}
		})
	})
}

// LetIn implements model.LineDesk. The stream is opened again for it, in the app's own name;
// an app that is waiting gets a moment in which it comes on instead. Without such a name only a screen
// of ours can be let in, and nothing has to be opened again for that.
func (l *Line) LetIn(src model.SourceID) {
	l.onHolder(src, func(g *grant) {
		if g.kept() {
			l.letIn(g, l.taken == nil || !l.taken.Told || l.taken.Waiting(time.Now()))
		}
	})
}

// letIn has a holder's stream opened again where the TV app can have it. waits: somebody may be waiting
// for that.
func (l *Line) letIn(g *grant, waits bool) {
	door := l.tvDoor()
	if !door && (l.taken == nil || l.taken.Screen == "") {
		return
	}
	g.let.Store(true)
	l.taken, l.firmBy, l.box = nil, time.Time{}, ownBox{}
	if !door {
		return
	}
	if waits {
		l.wasCut(g, quietFor)
	}
	l.answers = append(l.answers, func() {
		g.mu.Lock()
		b := g.opened
		g.mu.Unlock()
		if b != nil {
			l.wg.Go(func() { b.Close() }) // whoever reads it opens it again
		}
	})
}

// GiveBack implements model.LineDesk.
func (l *Line) GiveBack(id string, by model.Viewer, reason string) {
	l.do(func() {
		l.taken, l.firmBy, l.box = nil, time.Time{}, ownBox{}
		if l.phase == held && l.holder.id == id {
			l.revoke(model.Claim{Who: by, Reason: reason})
		}
	})
}
