package copies

import (
	"cmp"
	"slices"
	"strconv"
)

// A provider lists other movies under a movie's name, and files that were cut off. The length
// says so: each copy's own, by the provider's record or the file's header, against what the film
// should run.

// Fit is how a copy's length goes with its film's.
type Fit uint8

// How a length goes with a film's.
const (
	NoLength Fit = iota // nobody knows it, or there is nothing to hold it against
	Fits
	Off // longer or shorter than any cut of it, not by much: it plays after those that fit
	Far // another movie, or a piece of one: it never plays by itself
)

const (
	shortestFilm = 60          // seconds; a header that says less is damaged,
	longestFilm  = 5 * 60 * 60 // as is one that says more than this
	farLonger    = 1.35        // of the film's length: beyond this it is something else
	farShorter   = 0.7
	halfOf       = 0.5 // of a pair that nobody can tell apart, only what is under half is
)

// Run is what is said about the length of one copy.
type Run struct {
	Fit     Fit
	Longer  bool // of Off and Far
	Seconds int  // its own; 0: nobody knows
	Than    int  // what it is held against: the film's length, or another copy's when nobody is sure; 0: nothing to say
	Unsure  bool // nobody can say which of the lengths is the film's
}

// Length is what a film should run, by everything that is known.
type Length struct {
	Seconds int   // 0: nobody can say
	Sure    bool  // the table or most of the copies say so
	Copies  []Run // one for each length that was given, in their order

	short, long int // the shortest and the longest cut a copy is held against
	low, high   int // and those that far off is measured from: without the table's where the copies moved away from it
}

// LengthOf takes the lengths of all copies of a film in seconds, 0 where nobody knows, and the
// shortest and longest cut of it that the table has, in minutes, 0 when it has none.
//
// The film runs what the table says, unless two or more copies agree with one another, are more
// than any others, and are not far from it: then what they run. Without the table it is what most
// copies run, else the longest of them, and then nobody is sure.
func LengthOf(secs []int, least, most int) Length {
	var known []int
	for _, s := range secs {
		if plausible(s) {
			known = append(known, s)
		}
	}
	slices.Sort(known)
	lo, hi := cmp.Or(least, most)*60, cmp.Or(most, least)*60
	agreed, mid := majority(known), 0
	if len(agreed) > 0 {
		mid = agreed[(len(agreed)-1)/2]
	}
	l := Length{Sure: true}
	switch {
	case lo > 0 && mid > 0 && float64(mid) >= farShorter*float64(lo) && float64(mid) <= farLonger*float64(hi):
		l.Seconds, l.short, l.long = mid, min(lo, agreed[0]), max(hi, agreed[len(agreed)-1])
		if !fits(mid, lo, hi) { // the film runs what they run, not what the table says
			l.low, l.high = agreed[0], agreed[len(agreed)-1]
		}
	case lo > 0:
		l.Seconds, l.short, l.long = nearer(known, lo, hi), lo, hi
	case mid > 0:
		l.Seconds, l.short, l.long = mid, agreed[0], agreed[len(agreed)-1]
	case len(known) > 1:
		longest := known[len(known)-1]
		l = Length{Seconds: longest, short: longest, long: longest}
	default:
		l = Length{} // one copy, and nothing to hold it against
	}
	if l.low == 0 {
		l.low, l.high = l.short, l.long
	}
	l.Copies = make([]Run, len(secs))
	odd := 0 // the shortest that does not fit
	for i, s := range secs {
		l.Copies[i] = l.Judge(s)
		if r := l.Copies[i]; r.Than > 0 && (odd == 0 || r.Seconds < odd) {
			odd = r.Seconds
		}
	}
	// Where nobody is sure, the one that fits is told about the other as well.
	for i := range l.Copies {
		if !l.Sure && l.Copies[i].Fit == Fits {
			l.Copies[i].Than = odd
		}
	}
	return l
}

// Judge holds one more length against what the film should run: that of a file that was just opened.
func (l Length) Judge(sec int) Run {
	r := Run{Unsure: !l.Sure}
	if !plausible(sec) {
		return r
	}
	r.Seconds = sec
	if l.Seconds == 0 {
		return r
	}
	if fits(sec, l.short, l.long) {
		r.Fit = Fits
		return r
	}
	s := float64(sec)
	r.Fit, r.Longer, r.Than = Off, sec > l.long, l.Seconds
	if l.Sure && (s > farLonger*float64(l.high) || s < farShorter*float64(l.low)) || !l.Sure && s < halfOf*float64(l.Seconds) {
		r.Fit = Far
	}
	return r
}

func plausible(sec int) bool { return sec >= shortestFilm && sec <= longestFilm }

// fits says whether a length goes with the cuts from short to long: from 6 percent and 3 minutes under
// the shortest to 3 percent and 4 minutes over the longest.
func fits(sec, short, long int) bool {
	return float64(sec) >= 0.94*float64(short)-180 && float64(sec) <= 1.03*float64(long)+240
}

// agree says whether two lengths, the shorter first, are of one cut: each fits the other.
func agree(a, b int) bool {
	return float64(a) >= 0.94*float64(b)-180 && float64(b) <= 1.03*float64(a)+240
}

// majority is the lengths that agree with one another, when they are two or more and more than
// any others. s is sorted.
func majority(s []int) []int {
	end := func(i int) int { // past the last that agrees with the i-th
		j := i + 1
		for j < len(s) && agree(s[i], s[j]) {
			j++
		}
		return j
	}
	from, to := 0, 0
	for i := range s {
		if j := end(i); j-i >= to-from {
			from, to = i, j
		}
	}
	if to-from < 2 {
		return nil
	}
	for i := range s {
		if j := end(i); j-i >= to-from && j <= from {
			return nil // as many others agree on another length
		}
	}
	return s[from:to]
}

// nearer is which of the table's two cuts the copies are mostly of; the shorter one when in doubt.
func nearer(known []int, lo, hi int) int {
	n := 0
	for _, s := range known {
		if s*2 > lo+hi {
			n++
		} else {
			n--
		}
	}
	if n > 0 {
		return hi
	}
	return lo
}

// OtherLength says whether two lengths in seconds are so far apart that they are not of one film: a
// place that was kept in one of them means nothing in the other. Whichever way round: 83 minutes and
// 116 are as far apart as 116 and 83. Of short things, what fits as a cut of the other is not far.
func OtherLength(a, b float64) bool {
	short, long := min(a, b), max(a, b)
	return plausible(int(short)) && plausible(int(long)) && long > farLonger*short && long > 1.03*short+240
}

// Span is a length as people read it: "1 hour 56 minutes".
func Span(sec int) string {
	m := (sec + 30) / 60
	hours, minutes := many(m/60, "hour"), many(m%60, "minute")
	switch {
	case m < 60:
		return minutes
	case m%60 == 0:
		return hours
	}
	return hours + " " + minutes
}

func many(n int, of string) string {
	if n != 1 {
		of += "s"
	}
	return strconv.Itoa(n) + " " + of
}

// SayAsksAdult is what a child is told who picks another movie, or has nothing else to play.
const SayAsksAdult = "This may be another movie. An adult can play it."

// Says is the sentence on a copy whose length does not fit, "" when there is nothing to say.
func (r Run) Says() string {
	if r.Than == 0 {
		return ""
	}
	own, other := Span(r.Seconds), Span(r.Than)
	switch {
	case r.Unsure:
		return "Runs " + own + ", another version " + other + ": one of them may be another movie."
	case r.Fit == Far && r.Longer:
		return "Runs " + own + " instead of " + other + ": probably another movie."
	case r.Fit == Far:
		return "Runs " + own + " instead of " + other + ": probably not the whole movie."
	case r.Longer:
		return "Runs " + own + " instead of " + other + ": a longer cut or another movie."
	}
	return "Runs " + own + " instead of " + other + ": it may be cut short."
}

// Where the length stands in the order's key.
const (
	keyFar = 2
	keyOff = 3
)

// reason is why, with the two places of the length in front of what why counts.
func reason(at int, first, second *Choice, n int, w Wish, s Screen) string {
	switch {
	case (at == keyFar || at == keyOff) && second.Run.Unsure:
		return "Another version is shorter, and may not be the whole movie."
	case at == keyFar && second.Run.Longer:
		return "Another version runs far longer: it is probably another movie."
	case at == keyFar:
		return "Another version is far shorter: it is probably not the whole movie."
	case at == keyOff && second.Run.Longer:
		return "Another version runs longer than this movie does."
	case at == keyOff:
		return "Another version runs shorter than this movie does."
	case at > keyOff:
		at -= keyOff - keyFar + 1
	}
	return why(at, first, second, n, w, s)
}
