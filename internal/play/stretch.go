package play

import (
	"slices"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// On through the archive. A stretch of the past has an end, and a beginning: what is asked for to go on beyond
// either, across programs, up to where live is.

// stepBack is how far one step back goes when it has to come from the provider: its archive is sent from the
// beginning of a stretch, and whoever goes back wants to be at its end.
const stepBack = 10 * time.Minute

// nearLive is how close to now a stretch ends for what follows it to be the channel as it is now: a stretch
// of a minute or two from the archive would only trail behind it.
const nearLive = 2 * time.Minute

// around says what comes before and after what a session shows. from and to are the stretch; to is zero for a
// channel as it is now, of which from is where its reel begins.
func (p *Player) around(channel, key string, days int, from, to time.Time) (before, after *api.Stretch) {
	now := time.Now()
	kept := now.Add(-time.Duration(days) * 24 * time.Hour)
	spans := p.d.Live.Span(channel)
	has := func(at time.Time) int {
		return slices.IndexFunc(spans, func(s model.Stretch) bool { return !at.Before(s.From) && at.Before(s.To) })
	}
	if !from.IsZero() {
		start := time.Time{}
		if i := has(from.Add(-time.Second)); i >= 0 && from.Sub(spans[i].From) >= time.Minute {
			start = spans[i].From
			if first := from.Add(-catchupMax); start.Before(first) {
				start = first
			}
		} else if days > 0 && from.After(kept.Add(time.Minute)) {
			start = from.Add(-stepBack)
			if start.Before(kept) {
				start = kept
			}
		}
		if !start.IsZero() {
			before = &api.Stretch{Target: api.Target{Key: key, Start: start.Add(time.Second - 1).Unix(), Stop: from.Unix()}, At: from.Unix()}
		}
	}
	if !to.IsZero() {
		if to.Before(now.Add(-nearLive)) && (has(to.Add(time.Second)) >= 0 || days > 0 && to.After(kept)) {
			end := to.Add(catchupMax)
			if end.After(now) {
				end = now // what has not been on is no part of a stretch
			}
			after = &api.Stretch{Target: api.Target{Key: key, Start: to.Unix(), Stop: end.Unix()}, At: to.Unix()}
		} else {
			after = &api.Stretch{Target: api.Target{Key: key}, At: now.Unix(), Live: true}
		}
	}
	return before, after
}

// offers puts what comes before and after a stretch into what a session says about live, and notes it, so that the
// next play can be known for it (beside.go).
func (p *Player) offers(s *session, l *api.LiveInfo, it *item, channel string, days int) {
	if l == nil {
		return
	}
	switch it.way {
	case wayCatchup, wayReel:
		l.Before, l.After = p.around(channel, it.key, days, it.from, it.to)
	case wayLive:
		if l.WindowStart < l.Edge {
			l.Before, _ = p.around(channel, it.key, days, time.Unix(l.WindowStart, 0), time.Time{})
		}
	}
	var offered []api.Target
	for _, x := range []*api.Stretch{l.Before, l.After} {
		if x != nil {
			offered = append(offered, x.Target)
		}
	}
	p.mu.Lock()
	s.offered = offered
	p.mu.Unlock()
}
