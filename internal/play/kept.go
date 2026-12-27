package play

import (
	"context"
	"fmt"
	"slices"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// This file is what is special about playing a recording. It begins a little before its program and
// goes on after it, and a person who presses play means the program.

const sayRunsOn = "Scheduled end time reached. The program may still be on."

const worthNaming = 15.0 // seconds in front of or behind a program that the bar shows as a part of their own

// beside looks up what comes before and after a recording.
func (p *Player) beside(ctx context.Context, profile string, it *item) error {
	sh, ok := p.d.Recordings.(Shelf)
	if !ok {
		return nil
	}
	var err error
	if it.prev, it.next, err = sh.Beside(ctx, profile, it.rec.ID); err != nil {
		return fmt.Errorf("play: looking for the other episodes: %w", err)
	}
	return nil
}

// atProgram makes a recording begin where its program does. What was recorded in front of it is still
// there to go back to. A place somebody left is kept.
func (p *Player) atProgram(s *session, it *item, r model.LiveReader) {
	start, edge := r.Window()
	if start.IsZero() {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	it.lead = max(0, float64(it.rec.Start)-float64(start.UnixMilli())/1000)
	it.whole = edge.Sub(start).Seconds()
	it.dur = it.lead + float64(it.rec.Stop-it.rec.Start)
	s.run.dur = it.dur
	if it.at == 0 {
		it.at = it.lead
	}
	if it.next != "" && it.whole-it.dur >= worthNaming {
		it.gap = sayRunsOn // nothing starts by itself while the program may still be on
	}
}

// goesOn is from where on the next recording is offered; 0 for at the end.
func (it *item) goesOn() float64 {
	if it.gap == sayRunsOn {
		return it.dur
	}
	return 0
}

// parts names the program and what lies around it, for the bar.
func (it *item) parts() []model.Chapter {
	before, after := it.lead >= worthNaming, it.rec.State != "recording" && it.whole-it.dur >= worthNaming
	if !before && !after {
		return nil
	}
	out := []model.Chapter{{Start: it.lead, Name: it.title}}
	if before {
		out = slices.Insert(out, 0, model.Chapter{Name: "Before the program"})
	}
	if after {
		out = append(out, model.Chapter{Start: it.dur, Name: "After the program"})
	}
	return out
}

// Watches reports whether a key is on some screen here now.
func (p *Player) Watches(key string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, s := range p.sessions {
		if s.item.key == key && !s.ended {
			return true
		}
	}
	return false
}
