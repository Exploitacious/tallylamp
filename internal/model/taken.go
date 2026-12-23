package model

import (
	"context"
	"time"
)

// Taken is the line while it is kept from another app that had it: an adult took it for
// something here (docs/LINE.md, "Taken from the TV").
type Taken struct {
	From ExternalUse // what was stopped, as the engine listed it
	By   Viewer
	At   time.Time
	// Told: the engine says who it turns away. Without that nobody knows whether the app
	// wants the line back.
	Told  bool
	Since time.Time // since when somebody outside has been asking without a pause
	Asked time.Time // when somebody outside was last seen to be turned away; zero: not at all
	Wants SourceID  // what they asked for
	// Yields: once it is let in, the engine itself gives the app the line when it asks.
	Yields bool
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
