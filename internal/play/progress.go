package play

import (
	"math"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
)

const (
	startedAfter  = 30.0 // seconds watched before a title counts as started
	startedAt     = 30.0 // or this far in on purpose, after a few seconds there
	startedThere  = 5.0
	finishedPart  = 0.92 // of the running time
	creditsLast   = 40.0 // the credits of something are taken to be this long at most
	creditsPart   = 8.0  // and no more than an eighth of it, so a short episode keeps its ending
	rewatchAfter  = 60.0 // seconds watched after going back before a finished title is unfinished again
	liveHistory   = 120.0
	seekTolerance = 5.0
	pastOffer     = 15.0 // the next program is offered this long before the end of one
	pastDone      = 45.0 // this close to its end, a program from the past has been watched
)

// watching is how far one session has come. For live things pos is unix time.
type watching struct {
	live    bool
	pos     float64
	dur     float64
	credits float64
	watched float64
	done    bool
	again   float64 // seconds watched before the end since it was finished
	beaten  bool    // a beat has arrived
}

// beat takes in one report and says whether the person moved on purpose.
func (w *watching) beat(b api.Beat, since time.Duration) (moved bool) {
	// A screen can only have watched as long as time has passed, at 2x at most.
	played := min(clean(b.Played), since.Seconds()*2+seekTolerance)
	pos := clean(b.Pos)
	moved = w.beaten && math.Abs(pos-(w.pos+played)) > seekTolerance+played
	w.beaten = true
	w.pos, w.watched = pos, w.watched+played
	if w.live {
		return moved
	}
	end := w.end()
	switch {
	case b.State == "ended" || (end > 0 && pos >= end):
		w.done, w.again = true, 0
	case w.done:
		if w.again += played; w.again >= rewatchAfter {
			w.done = false
		}
	}
	return moved
}

// end is where a title counts as watched.
func (w *watching) end() float64 { return seenFrom(w.dur, w.credits) }

// seenFrom is the one rule for "watched", for a title of any length: at 92 percent, or
// where the next one is offered when that comes first. So what led to an offer always
// counts. credits is where the file says they start, 0 when it does not.
func seenFrom(dur, credits float64) float64 {
	if credits <= dur/2 {
		credits = guessCredits(dur)
	}
	return min(dur*finishedPart, credits)
}

// guessCredits is where the next one is offered when the file does not say where the
// credits start. The app goes by the answer and never works it out by itself.
func guessCredits(dur float64) float64 {
	return dur - min(creditsLast, dur/creditsPart)
}

// started: enough was seen for the place to be worth keeping. Opening something by
// mistake leaves no trace; jumping to a scene and closing does.
func (w *watching) started() bool {
	return w.watched >= startedAfter || (w.pos >= startedAt && w.watched >= startedThere) || w.done
}

// inHistory: channels have to be watched for two minutes, so surfing is not history.
func (w *watching) inHistory() bool {
	if w.live {
		return w.watched >= liveHistory
	}
	return w.started()
}

func clean(x float64) float64 {
	if math.IsNaN(x) || math.IsInf(x, 0) || x < 0 {
		return 0
	}
	return x
}
