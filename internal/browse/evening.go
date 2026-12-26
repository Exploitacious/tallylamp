package browse

import (
	"cmp"
	"regexp"
	"slices"

	"github.com/Exploitacious/tallylamp/internal/text"
)

// This file is the arithmetic of the row "On for you": which showings of an evening somebody gets,
// out of all that fit them. Where they come from, and how well each fits, is in onforyou.go.

// Kinds of showings, for a row that is not all of one.
const (
	aFilm = iota
	aShow
	aGame
	aNews
	kindsOf
)

// showing is something on TV that somebody could want.
type showing struct {
	what        string // the same for every showing of one thing
	channel     int32
	start, stop int64
	kind        int
	fits        float64 // how well, 0 to 1; above that is what they asked for themselves
	like        string  // the reason it is there, so that one reason does not fill the row
	back        bool    // it can be started over
}

const (
	eveningMost = 14
	eveningFew  = 4 // with fewer it is no row
	allEvening  = 2 // a show that is on more often than this is on every evening, and no news
	perChannel  = 2
	perKind     = 2 // of news; the others may have most of the row, see variety
	perReason   = 3

	nearlyOver = 10 * 60
	missed     = 20 * 60 // of a film: who comes later has lost the thread
	soonEnough = 0.75    // hours: until then it makes no difference how soon
	calmFor    = 15 * 60 // the order goes by a clock that moves this often, so that it holds still
)

// late reports whether so much of a showing is over that it has to be started over.
func (s *showing) late(now int64) bool {
	gone := now - s.start
	switch s.kind {
	case aFilm:
		return gone > missed
	case aShow:
		return gone*2 > s.stop-s.start
	}
	return false // a game and the news can be joined
}

// timely is how good the hour of a showing is, 0 to 1; 0 is too late. What begins soon is best,
// then what has just begun.
func (s *showing) timely(now int64) float64 {
	if s.stop-now < nearlyOver || s.late(now) && !s.back {
		return 0
	}
	at := now - now%calmFor
	if s.start > at {
		return max(1-0.16*max(float64(s.start-at)/3600-soonEnough, 0), 0.05)
	}
	gone := min(float64(at-s.start)/float64(s.stop-s.start), 1)
	if s.late(now) {
		return 0.8 - 0.4*gone // it takes longer than what is left of it
	}
	return 1 - 0.4*gone
}

// dealEvening chooses from the showings and puts them in order, by their places in the list. Of one
// thing it takes the best showing, and it would rather go on with something else than with a third of a kind.
func dealEvening(now int64, all []showing) []int {
	type card struct {
		at    int
		score float64
	}
	runs := map[string]int{}
	for i := range all {
		runs[all[i].what]++
	}
	best := map[string]card{}
	for i := range all {
		fits := all[i].fits
		if all[i].kind == aShow && fits <= 1 {
			fits -= min(0.05*float64(max(runs[all[i].what]-allEvening, 0)), 0.2)
		}
		c := card{i, fits * all[i].timely(now)}
		if c.score <= 0 {
			continue
		}
		b, ok := best[all[i].what]
		if !ok || cmp.Or(cmp.Compare(c.score, b.score), cmp.Compare(all[b.at].start, all[i].start), cmp.Compare(all[b.at].channel, all[i].channel)) > 0 {
			best[all[i].what] = c
		}
	}
	deck := make([]card, 0, len(best))
	for _, c := range best {
		deck = append(deck, c)
	}
	slices.SortFunc(deck, func(a, b card) int {
		return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(all[a.at].start, all[b.at].start), cmp.Compare(all[a.at].what, all[b.at].what))
	})
	const variety = 0.035 // what every earlier card of a kind takes from the next one
	var out []int
	channels, reasons, kinds := map[int32]int{}, map[string]int{}, [kindsOf]int{}
	for len(out) < eveningMost {
		next, top := -1, 0.0
		for k := range deck {
			s := &all[deck[k].at]
			if deck[k].score == 0 || channels[s.channel] == perChannel || s.kind == aNews && kinds[aNews] == perKind || s.fits <= 1 && s.like != "" && reasons[s.like] == perReason {
				continue
			}
			if score := deck[k].score - variety*float64(kinds[s.kind]); next < 0 || score > top {
				next, top = k, score
			}
		}
		if next < 0 {
			break
		}
		s := &all[deck[next].at]
		channels[s.channel]++
		reasons[s.like]++
		kinds[s.kind]++
		out = append(out, deck[next].at)
		deck[next].score = 0
	}
	if len(out) < eveningFew {
		return nil
	}
	return out
}

// nothingOn finds listings that are no program: hours that were sold, and those nobody has filled in.
var nothingOn = regexp.MustCompile(`\b(?:paid program|paid presentation|infomercial|teleshopping|home shopping)|^(?:to be announced|tba|sign ?off|off ?air|close ?down|no information.*|local program\w*|regular program\w*|various programs?|programs?|programming|movies?|films?|series|shows?|news|sports?)$`)

// filler reports whether a listing says nothing about what is on.
func filler(title string) bool {
	f := text.Fold(title)
	return f == "" || nothingOn.MatchString(f)
}
