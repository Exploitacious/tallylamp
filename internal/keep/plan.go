package keep

import (
	"slices"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/play"
)

// slot is when a recording really runs, and what it collides with.
type slot struct {
	from, to time.Time
	clash    *Rec // it wants the line at the same time and comes first
	later    bool // and the archive has this one, so nothing is lost
}

// plan works out the slots of everything still to be recorded. There is one line, so two channels
// cannot overlap; padding gives way before anything else does. archived are those the provider's
// archive will have.
func plan(recs []Rec, archived map[int64]bool) map[int64]slot {
	var todo []Rec
	for _, r := range recs {
		if r.open() && !r.Archive {
			todo = append(todo, r)
		}
	}
	// Who comes first when two really overlap: a must-have one, then the one that is already
	// running, then one that cannot be had from the archive, then the one that was asked for first.
	slices.SortFunc(todo, func(a, b Rec) int {
		if a.Must != b.Must {
			return either(a.Must)
		}
		if ra, rb := a.State == Recording, b.State == Recording; ra != rb {
			return either(ra)
		}
		if archived[a.ID] != archived[b.ID] {
			return either(archived[b.ID])
		}
		if c := a.Created.Compare(b.Created); c != 0 {
			return c
		}
		return int(a.ID - b.ID)
	})
	slots := make([]slot, len(todo))
	for i, r := range todo {
		slots[i] = slot{from: r.Start.Add(-r.PadStart), to: r.Stop.Add(r.PadStop)}
		for j, o := range todo[:i] {
			if o.Channel != r.Channel && r.Start.Before(o.Stop) && o.Start.Before(r.Stop) && !slots[j].later {
				slots[i].clash, slots[i].later = &todo[j], archived[r.ID]
				break
			}
		}
	}
	out := map[int64]slot{}
	for i, r := range todo {
		s := slots[i]
		for j, o := range todo {
			switch {
			case i == j || o.Channel == r.Channel || slots[j].later || s.later:
			case r.Start.Before(o.Stop) && o.Start.Before(r.Stop):
			case !o.Start.Before(r.Stop): // o comes after r
				if meet := latest(r.Stop, o.Start.Add(-o.PadStart)); meet.Before(s.to) {
					s.to = meet
				}
			default: // o comes before r
				if o.Stop.After(s.from) {
					s.from = o.Stop
				}
			}
		}
		out[r.ID] = s
	}
	return out
}

func either(first bool) int {
	if first {
		return -1
	}
	return 1
}

func latest(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func earliest(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// ---- how it went ----

const (
	enough = 30 * time.Second // this much missing in total is nobody's loss
	joint  = 3 * time.Second  // stretches this close are one
)

// judge compares what was asked for with what is there. why is the reason known
// for anything missing, a sentence or empty.
func judge(r Rec, k Kept, why string) (State, string) {
	var have time.Duration
	var first, last, hole time.Time
	var gap time.Duration
	spans := slices.Clone(k.Stretches)
	slices.SortFunc(spans, func(a, b model.Stretch) int { return a.From.Compare(b.From) })
	for _, s := range spans {
		from, to := latest(s.From, r.Start), earliest(s.To, r.Stop)
		if !last.IsZero() {
			from = latest(from, last)
		}
		if !from.Before(to) {
			continue
		}
		if first.IsZero() {
			first = from
		} else if d := from.Sub(last); d > joint {
			gap += d
			hole = last
		}
		have += to.Sub(from)
		last = to
	}
	if have <= 0 {
		if why == "" {
			why = noteNothing
		}
		return Missed, why
	}
	if r.Stop.Sub(r.Start)-have <= enough {
		return Done, ""
	}
	var say []string
	if d := first.Sub(r.Start); d > enough {
		say = append(say, noteLate(d))
	}
	if gap > joint {
		say = append(say, noteGap(gap, hole.Sub(r.Start)))
	}
	if d := r.Stop.Sub(last); d > enough {
		say = append(say, noteEarly(d))
	}
	if len(say) == 0 {
		say = append(say, noteGap(r.Stop.Sub(r.Start)-have, 0))
	}
	if why != "" {
		say = append(say, why)
	}
	return Partial, strings.Join(say, " ")
}

// held is since when there is anything of a recording, and how much there is.
func held(r Rec, k Kept) (since time.Time, have time.Duration) {
	from := r.Start.Add(-r.PadStart)
	last := from
	spans := slices.Clone(k.Stretches)
	slices.SortFunc(spans, func(a, b model.Stretch) int { return a.From.Compare(b.From) })
	for _, s := range spans {
		a, b := latest(s.From, last), earliest(s.To, r.Stop.Add(r.PadStop))
		if !a.Before(b) {
			continue
		}
		if have == 0 {
			since = a
		}
		have += b.Sub(a)
		last = b
	}
	return since, have
}

// missing is the first stretch of a recording that is not there yet. What comes after the end counts too:
// it is there because programs run over.
func missing(r Rec, k Kept) (from, to time.Time, ok bool) {
	from, end := r.Start, r.Stop.Add(r.PadStop)
	spans := slices.Clone(k.Stretches)
	slices.SortFunc(spans, func(a, b model.Stretch) int { return a.From.Compare(b.From) })
	for _, s := range spans {
		if s.From.After(from.Add(joint)) {
			return from, earliest(s.From, end), from.Before(end)
		}
		from = latest(from, s.To)
	}
	return from, end, end.Sub(from) > joint
}

// ---- words of the recorder's own ----

const (
	noteNothing  = "No video was received."
	noteFull     = "Server storage is full."
	noteOff      = "Tallylamp wasn't running then."
	noteSkipped  = "Skipped."
	noteExpired  = "It expired from catch-up before it could be saved."
	noteNoSource = "This channel is no longer available."
	noteDown     = "Couldn't reach the provider."
	noteNoHelp   = "Catch-up doesn't have it either."
)

func noteLate(d time.Duration) string  { return "Starts " + about(d) + " late." }
func noteEarly(d time.Duration) string { return "Ends " + about(d) + " early." }
func noteGap(d, at time.Duration) string {
	if at <= 0 {
		return "Misses " + about(d) + "."
	}
	return "Misses " + about(d) + " after " + about(at) + "."
}
func noteWaiting(who string) string   { return "Waiting for " + who + " to finish" }
func noteLost(who string) string      { return capital(who) + " was streaming." }
func noteBusy(who string) string      { return capital(who) + " is streaming." }
func noteStopped(at time.Time) string { return "Stopped at " + stamp(at) + "." }
func noteTaken(at time.Time, who string) string {
	return capital(who) + " started streaming at " + stamp(at) + "."
}

// noteRest is on a recording that was interrupted and whose channel has an archive.
func noteRest(why string) string {
	return strings.TrimSpace(why + " The rest is saved from catch-up later.")
}

// noteClash names what a recording overlaps, and when. A name that ends with that time, as those that were made of a channel
// and its hour do, is not followed by it again.
func noteClash(title, at string) string {
	if strings.HasSuffix(title, " "+at) {
		return "Overlaps " + title
	}
	return "Overlaps " + title + " at " + at
}

// capital begins a sentence: "something else" may.
func capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func about(d time.Duration) string { return play.Minutes(d) }
