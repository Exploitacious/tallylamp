package play

import "time"

// Replacing is for the moment somebody puts a file in place of everything people decided (POST /api/import). What
// plays, and what is asked or promised, is somebody's of the household before: from here on nothing of it is written,
// so that it can't go over the file's places, history and choices. The function it returns is called when that is over,
// with whether the file was taken in: then all of it ends, else it goes on as it was.
func (p *Player) Replacing() (done func(replaced bool)) {
	p.mu.Lock()
	p.replacing = true
	for _, s := range p.sessions {
		s.void = true
	}
	p.mu.Unlock()
	return func(replaced bool) {
		p.mu.Lock()
		p.replacing = false
		if !replaced {
			for _, s := range p.sessions {
				s.void = false
			}
			p.mu.Unlock()
			return
		}
		// Open questions first: one that lost its session would count as "let them".
		for _, pr := range p.prompts {
			select {
			case pr.answer <- answer{}:
			default:
			}
		}
		var ends []*session
		for _, s := range p.sessions {
			s.void = true
			p.hushed[s.id] = time.Now() // also a beat of it that comes late writes nothing
			ends = append(ends, s)
		}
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
	}
}
