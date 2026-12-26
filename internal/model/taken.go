package model

import (
	"context"
	"slices"
	"time"
)

// Taken is the line while it is kept from the TV that had it, be it another app or a screen
// here that always comes first: an adult took it for something else (docs/LINE.md, "Taken from the TV").
type Taken struct {
	From ExternalUse // what was stopped, as the engine listed it; of a screen here, what it showed
	// Screen is the id of the screen here it was taken from, "" when it was another app.
	Screen string
	Others []Viewer // more screens that come first and watched the same, on other boxes
	By     Viewer
	At     time.Time
	// Told: whoever is turned away is seen. A screen of ours always is; of an app the engine
	// has to say so, and without that nobody knows whether it wants the line back.
	Told  bool
	Since time.Time // since when they have been asking without a pause
	Asked time.Time // when they were last turned away; zero: not at all
	Wants SourceID  // what they asked for
	Sure  bool      // somebody pressed for it on a screen here; an app may only be trying by itself
	// Yields: once they are let in, they get the line when they ask, and nobody has to do anything.
	Yields bool
}

// Keeps says whether the line is kept from this screen: it was taken from it, or from an app that
// may be on the same box. Where nobody knows on which box that app is, it may be this one: whoever turns
// from one app of the TV to the other is not to get around what a grown-up has just decided. Another
// screen that comes first has nothing to do with it.
func (t *Taken) Keeps(who Viewer) bool {
	switch {
	case t == nil || !who.First:
		return false
	case t.Screen != "":
		return t.Screen == who.Screen || who.SameBox(t.From) || slices.ContainsFunc(t.Others, func(v Viewer) bool {
			return v.Screen == who.Screen || who.SameBox(ExternalUse{Addr: v.Addr})
		})
	}
	return who.Addr == "" || t.From.Addr == "" || who.SameBox(t.From)
}

// StillAsks is how long after a request that was turned away an app counts as waiting: it
// tries again every few seconds, and each try is refused after some more.
const StillAsks = 45 * time.Second

// Waiting: somebody in front of the app is waiting for the line now.
func (t *Taken) Waiting(now time.Time) bool {
	return t != nil && !t.Asked.IsZero() && now.Sub(t.Asked) < StillAsks
}

// Doorman may be implemented by an Engine: what other apps asked for and were refused,
// because every connection was in use. told is false when that cannot be known.
type Doorman interface {
	// TurnedAway lists it since the last call. The first call after a while only begins.
	TurnedAway(ctx context.Context) (asked []SourceID, told bool, err error)
}
