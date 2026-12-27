package play

import (
	"slices"
	"time"
)

// A session whose app is gone lives for idleAfter, so that a network that was away for a moment ends nobody's
// evening. On the box where somebody has just pressed play in another app of ours, or in the same one let in
// anew, that is a question about a picture nobody sees: "Sam is watching ESPN on Living room TV", asked in the
// living room. There it gives way.

const (
	// missedBeat: a screen beats every 5 s, so nothing for this long and no event stream is an app that was ended.
	missedBeat = 7 * time.Second
	lookAgain  = 250 * time.Millisecond
)

// leftBehind ends what an app that is gone still has on the line, when it ran at the address this press came
// from. Whether it is gone may take until the beat that does not come; whoever pressed waits for that, a few
// seconds at most, instead of reading who has the line.
func (p *Player) leftBehind(s *session) {
	it := s.item
	if s.who.Near == "" || it.way == wayReel || it.way == wayKept {
		return
	}
	pressed := time.Now()
	for told := false; ; told = true {
		st := p.d.Line.Status()
		if st.Grant == "" || slices.ContainsFunc(it.tries, func(x try) bool { return x.src == st.Use.Source }) {
			return // nothing of ours is in the way, or it is the same and is joined
		}
		linked := map[string]bool{}
		for _, v := range p.d.Hub.Online() {
			linked[v.Screen] = true
		}
		now := time.Now()
		var gone []*session
		waits := false
		p.mu.Lock()
		on := p.onUse(st.Use)
		for _, o := range on {
			if o == s || o.who.Screen == s.who.Screen || o.who.Near != s.who.Near || !o.open || o.external {
				continue
			}
			switch quiet := now.Sub(o.seenAt); {
			case quiet >= awayAfter || quiet >= missedBeat && !linked[o.who.Screen]:
				gone = append(gone, o)
			case !linked[o.who.Screen] && o.seenAt.Before(pressed): // else it is there after all
				waits = true
			}
		}
		p.mu.Unlock()
		for _, o := range gone {
			p.log.Info("play: ended what an app that is gone had on, for one at the same address")
			p.finish(o, "")
		}
		if !waits || len(on) > 1 { // with somebody else on it there is a question anyway
			return
		}
		if !told {
			p.stageTo(s, "line", sayChanging)
		}
		if sleep(s.ctx, lookAgain); s.ctx.Err() != nil {
			return
		}
	}
}
