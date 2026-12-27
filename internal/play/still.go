package play

import (
	"context"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
)

// "Still watching?" is asked of a screen, once, however many pictures it has: one press anywhere counts for all of
// them, and without an answer all of them stop.

// sitting is what the pictures of one screen say about whether somebody is there.
type sitting struct {
	pictures []*session
	touched  time.Time // the last sign of a person at any of them
	after    time.Duration
	playing  bool
	asked    bool
}

// sits needs p.mu. It adds a session to what is known of its screen.
func sits(all map[string]*sitting, s *session) {
	x := all[s.who.Screen]
	if x == nil {
		x = &sitting{}
		all[s.who.Screen] = x
	}
	x.pictures = append(x.pictures, s)
	if s.touchAt.After(x.touched) {
		x.touched = s.touchAt
	}
	if s.still > 0 && (x.after == 0 || s.still < x.after) {
		x.after = s.still
	}
	x.playing = x.playing || s.pausedAt.IsZero()
	x.asked = x.asked || s.asked
}

func (x *sitting) due(now time.Time) bool {
	return x.after > 0 && x.playing && !x.asked && now.Sub(x.touched) >= x.after
}

// askStillWatching asks a screen where nothing has been pressed for a long time, and stops everything on it when nobody
// answers.
func (p *Player) askStillWatching(screen string, x *sitting) {
	ctx, cancel := context.WithCancel(p.ctx)
	p.mu.Lock()
	for _, s := range x.pictures {
		s.asked = true
	}
	p.stills[screen] = cancel
	since := time.Now()
	p.mu.Unlock()
	p.spawn(func() {
		defer cancel()
		a := p.ask(ctx, []string{screen}, api.Prompt{
			Title: sayStill, Options: []api.PromptOption{{ID: "keep", Label: sayYes}}, Default: "stop",
		}, touchFor)
		p.mu.Lock()
		now := p.pictures(screen, nil)
		alive := a.option == "keep"
		for _, s := range now {
			s.asked = false
			alive = alive || s.touchAt.After(since) // coming back to life counts as an answer
		}
		if alive {
			for _, s := range now {
				s.there = s.there || a.option == "keep"
				s.touchAt = time.Now()
				if !s.pausedAt.IsZero() {
					s.pausedAt = time.Now()
				}
			}
		}
		over := ctx.Err() != nil
		p.mu.Unlock()
		if alive || over {
			return
		}
		for _, s := range now {
			p.finish(s, s.item.title+" stopped. "+sayPlaceHeld)
		}
	})
}
