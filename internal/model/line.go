package model

import (
	"context"
	"time"
)

// This file is the line as its closest neighbours see it: the player, which
// tells people about it, and the recorder. Everyone else needs only Line.

// LineState is what the lamp shows. Unknown is never shown, or treated, as free.
type LineState string

const (
	LineFree    LineState = "free"
	LineBusy    LineState = "busy"
	LineUnknown LineState = "unknown"
)

// LineStep is how far the holder's own opening has come.
type LineStep string

const (
	StepGranted  LineStep = "granted"  // may open, has not yet
	StepOpening  LineStep = "opening"  // the request is out
	StepChanging LineStep = "changing" // the last stream still counts at the provider; it is asked again in a moment
	StepBytes    LineStep = "bytes"    // the first bytes arrived
)

// LineStatus is everything known about the line at one moment. It is a copy.
type LineStatus struct {
	State   LineState
	Use     LineUse       // the holder; zero when nobody is known to have it
	Grant   string        // id of our grant, "" when another app or nobody has it
	Step    LineStep      // only while we hold it
	Asked   time.Time     // when our request last went out, only while we hold it
	Bytes   time.Time     // when the first bytes for it came
	Next    *Claim        // who gets it as soon as the holder has let go
	Others  []ExternalUse // other apps on the line: blocking it, or sharing our channel
	Sees    bool          // the engine can tell us about other apps at all
	Checked time.Time     // when the engine last answered
	Back    time.Time     // when it last answered after it had not: it may have just been started
	Problem string        // for the log and the nerd panel, never a sentence for people
	Ended   []LineEnd     // the last few grants that were taken away, newest last
	Taken   *Taken        // set while what we have on the line was taken from another app, or a screen that comes first, which is kept out
}

// LineEnd is a grant that was taken away.
type LineEnd struct {
	Grant  string
	Source SourceID
	Reason string
	By     Viewer
	At     time.Time
	Forced bool  // the holder did not let go in time and was cut off
	For    Claim // what it was taken for; zero when somebody only stopped it
	// To is the other app that wanted the line and got it from the engine, without
	// asking us. By and Reason are then not a person's.
	To *ExternalUse
}

// LineRecording is a recording that depends on the current holder's stream.
type LineRecording struct {
	Title string
	Until time.Time
	Must  bool // it gives way to nobody, also not to a screen that comes first
}

// LineDesk is the whole coordinator. Watching, Recording and Yield describe the
// current holder and do nothing when it no longer has that source, so a late
// call can never touch the next holder.
type LineDesk interface {
	Line
	Status() LineStatus
	// Changed is closed at the next change of Status. Take it before reading Status.
	Changed() <-chan struct{}
	// Watching replaces who is watching the holder's stream.
	Watching(src SourceID, who []Viewer)
	// Recording says a recording runs on the holder's stream; nil ends it.
	Recording(src SourceID, r *LineRecording)
	// Yield says the holder gives way to any person or recording without a question.
	Yield(src SourceID, yes bool)
	// Care keeps the view of other apps fresh until the returned func is called.
	Care() func()
	// Look asks the engine now and returns once the answer is in, or ctx ends.
	Look(ctx context.Context)
	// Stop ends whatever has the line, other apps included. The caller has
	// already checked that this person may.
	Stop(ctx context.Context, by Viewer, reason string) error
	// LetIn stops keeping out whoever the holder's stream was taken from. A screen that comes
	// first gets the line when it asks, and for an app the engine ends the stream when it wants
	// something. Until then it goes on.
	LetIn(src SourceID)
	// GiveBack ends the holder's stream for whoever it was taken from. Nothing of ours is
	// kept from them any more.
	GiveBack(grant string, by Viewer, reason string)
}
