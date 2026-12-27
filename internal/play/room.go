package play

// When the disk is so full that the reel is shorter than the household set it, a screen is told once.

// tight may be implemented by a Live: the disk, and not the settings, says how far back the reel goes.
type tight interface{ Tight() bool }

// room is the sentence for a screen that has not heard it, "" otherwise. It is heard again after there was
// room in between.
func (p *Player) room(s *session, it *item) string {
	t, ok := p.d.Live.(tight)
	if !ok || it.way != wayLive && it.way != wayReel {
		return ""
	}
	short := t.Tight()
	p.mu.Lock()
	defer p.mu.Unlock()
	if !short {
		clear(p.toldRoom)
		return ""
	}
	if s.external || p.toldRoom[s.who.Screen] {
		return ""
	}
	p.toldRoom[s.who.Screen] = true
	return sayNoRoom
}
