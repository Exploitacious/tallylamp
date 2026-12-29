package play

import (
	"maps"
	"slices"
	"time"
)

// Replacing is for the moment somebody puts a file in place of everything people decided (POST /api/import). What
// plays, and what is asked or promised, is somebody's of the household before: from here on nothing of it is written,
// so that it can't go over the file's places, history and choices. It returns once what was being written has been.
// The function it returns is called when that is over, with whether the file was taken in: then all of it ends, and a
// request that is still under way gets nothing, else it goes on as it was.
func (p *Player) Replacing() (done func(replaced bool)) {
	p.mu.Lock()
	p.replacing = true
	p.mu.Unlock()
	// From now on mayWrite says no. Whoever it had said yes to is waited for here, so that the file goes in after them.
	p.writing.Lock()
	p.writing.Unlock()
	return func(replaced bool) {
		p.mu.Lock()
		p.replacing = false
		if !replaced {
			p.mu.Unlock()
			return
		}
		p.epoch++
		var ends []*session
		for _, s := range p.sessions {
			p.hushed[s.id] = time.Now() // also a beat of it that comes late writes nothing
			ends = append(ends, s)
		}
		open := slices.Collect(maps.Values(p.prompts))
		var waits []*waiter
		for _, w := range p.waits {
			waits = append(waits, w)
		}
		clear(p.waits)
		clear(p.shown)
		clear(p.agreed)
		clear(p.nos)
		clear(p.began)
		p.stopped = nil
		p.mu.Unlock()
		for _, w := range waits {
			w.done()
		}
		for _, s := range ends {
			p.finish(s, "")
		}
		// What plays ends before the questions are closed. Whoever asked about a session then sees that it is over;
		// the other way round they read "nobody answered", which stops a screen or sets up a reminder.
		for _, pr := range open {
			select {
			case pr.answer <- answer{}:
			default:
			}
		}
	}
}

// household is which one there is: it changes when a file replaces it.
func (p *Player) household() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.epoch
}

// void needs p.mu. A file is replacing, or has replaced, the household a session belongs to.
func (p *Player) void(s *session) bool { return p.replacing || s.epoch != p.epoch }

// mayWrite holds a file off for as long as something of the household of epoch is being written: looking first and
// writing after would let the file go in between. ok is false when a file is replacing that household, or has, and
// nothing is to be written then. Never take it twice on one path: a file that waits in between would stop the second.
func (p *Player) mayWrite(epoch int) (release func(), ok bool) {
	p.writing.RLock()
	p.mu.Lock()
	ok = !p.replacing && epoch == p.epoch
	p.mu.Unlock()
	if !ok {
		p.writing.RUnlock()
		return nil, false
	}
	return p.writing.RUnlock, true
}
