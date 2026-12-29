package play

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"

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
	over, ended := p.d.Recordings.Length(p.ctx, it.rec.ID)
	p.mu.Lock()
	defer p.mu.Unlock()
	it.lead = max(0, float64(it.rec.Start)-float64(start.UnixMilli())/1000)
	it.whole = edge.Sub(start).Seconds()
	it.dur = it.lead + float64(it.rec.Stop-it.rec.Start)
	if ended {
		// Over, it is as long as there is of it: one that broke off ends where it did, and a hole is no time in it.
		it.whole = over + max(0, edge.Sub(time.Unix(it.rec.Stop, 0)).Seconds())
		it.dur = min(it.dur, over)
	}
	s.run.dur = it.dur
	if it.at == 0 {
		it.at = it.lead
	}
	if it.next != "" && it.whole-it.dur >= worthNaming {
		it.gap = sayRunsOn // nothing starts by itself while the program may still be on
	}
}

// Measured is told how long a recording that is over turned out to be (keep.People). A place in one is a place in what is
// there: the position stays, and what is past the end by then counts as watched, by the rule for everything.
func (p *Player) Measured(ctx context.Context, id int64, secs float64) {
	key := "r:" + strconv.FormatInt(id, 10)
	seen := func(pos float64) bool { return pos >= seenFrom(secs, 0) }
	p.mu.Lock()
	for _, s := range p.sessions {
		if s.item.key == key { // begun while it was still to grow
			s.item.dur, s.run.dur = secs, secs
			s.run.done = s.run.done || seen(s.run.pos)
		}
	}
	p.mu.Unlock()
	moved, err := p.d.Store.Measure(ctx, key, secs, seen)
	if err != nil {
		p.log.Error("play: giving places the length of a recording", "id", id, "error", err)
	}
	for _, profile := range moved {
		p.changed(model.Viewer{Profile: profile}, "progress", key, true)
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
