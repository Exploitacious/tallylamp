package play

import (
	"context"
	"math"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// How long a source gets is not a constant: a small engine on a busy box takes 8 s to
// answer what another one answers in one. Giving every source the same few seconds means
// that on a slow engine each is given up in turn, the next starts from nothing, and
// nothing ever plays. So the house learns what its engine usually takes, and the first
// source gets at least twice that.

const (
	leastTry   = 6 * time.Second  // no source gets less, unless it says no
	unknownTry = 10 * time.Second // the first times, when nothing is known yet
	mostTry    = 16 * time.Second // there has to be time for another one
	takeExtra  = 6 * time.Second  // the engine has to end somebody's stream first
	wakeExtra  = 8 * time.Second  // an engine that was just started
	wakeFor    = 3 * time.Minute  // how long it counts as that
	slowLeast  = 4 * time.Second  // nobody hears that it is slow before this
	longWait   = 12 * time.Second // and then there are other words for it
	paceName   = "pace"           // what the household's store keeps it under
)

// pace is how long an engine takes from a request to its first bytes.
type pace struct {
	Usual  float64 `json:"usual"`  // seconds, smoothed
	Spread float64 `json:"spread"` // how far single answers are from that, smoothed
	Known  bool    `json:"known"`
	Silent int     `json:"silent,omitempty"` // times in a row that nothing came at all
}

// answered takes in one answer. It believes slow answers sooner than quick ones: too
// much patience costs a few seconds with a broken source, too little costs the picture.
func (c pace) answered(d time.Duration) pace {
	s := min(max(d.Seconds(), 0.05), 30)
	if !c.Known {
		return pace{Usual: s, Spread: s / 2, Known: true}
	}
	weight := 0.15
	if s > c.Usual {
		weight = 0.35
	}
	c.Spread += (math.Abs(s-c.Usual) - c.Spread) / 4
	c.Usual += (s - c.Usual) * weight
	c.Silent = 0
	return c
}

// silent takes in that nothing came from anywhere: maybe the provider is down, maybe we
// were too quick for it.
func (c pace) silent() pace {
	c.Silent = min(c.Silent+1, 3)
	return c
}

// first is how long the first source may take, without the reasons there may be for more.
func (c pace) first() time.Duration {
	d := unknownTry
	if c.Known {
		d = max(leastTry, seconds(max(2*c.Usual, c.Usual+4*c.Spread)))
	}
	return d + d*time.Duration(c.Silent)/2
}

// slow is when an answer is late enough to say so.
func (c pace) slow() time.Duration { return max(slowLeast, seconds(1.5*c.Usual)) }

func seconds(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }

// tryFor is how long to wait for the first bytes of a source when there are others: long
// enough for this engine at this moment, and never so long that the next has no chance.
// Rather than start one that cannot be expected to answer in what is left, this one gets it all.
func (c pace) tryFor(left, extra time.Duration) time.Duration {
	d := min(c.first()+extra, mostTry+extra)
	if left-d < max(leastTry, seconds(1.2*c.Usual)) {
		return left
	}
	return d
}

// paceOf reads what is known about one way of opening. The first time it is asked it reads
// what was learned before the last restart.
func (p *Player) paceOf(w way) pace {
	p.paceRead.Do(func() {
		ctx, cancel := context.WithTimeout(p.ctx, saveLimit)
		defer cancel()
		had := map[string]pace{}
		if _, err := p.d.Store.Setting(ctx, paceName, &had); err != nil {
			p.log.Error("play: reading how quick the engine is", "error", err) // it is learned again
			return
		}
		p.mu.Lock()
		p.paces = had
		p.mu.Unlock()
	})
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.paces[w.pace()]
}

// learn changes it, and keeps it.
func (p *Player) learn(w way, change func(pace) pace) {
	p.paceOf(w) // what was there has to be in before something is added
	p.mu.Lock()
	next := make(map[string]pace, len(p.paces)+1)
	for k, v := range p.paces {
		next[k] = v
	}
	next[w.pace()] = change(next[w.pace()])
	p.paces = next
	p.mu.Unlock()
	ctx, cancel := context.WithTimeout(p.ctx, saveLimit)
	defer cancel()
	if err := p.d.Store.SetSetting(ctx, paceName, next); err != nil && ctx.Err() == nil {
		p.log.Error("play: keeping how quick the engine is", "error", err)
	}
}

func (w way) pace() string {
	switch w {
	case wayCatchup:
		return "archive"
	case wayFilm:
		return "film"
	}
	return "live"
}

// extra is what makes an engine slower right now than it usually is.
func extra(st model.LineStatus, took bool, now time.Time) time.Duration {
	var d time.Duration
	if took {
		d += takeExtra
	}
	if !st.Back.IsZero() && now.Sub(st.Back) < wakeFor {
		d = max(d, wakeExtra)
	}
	return d
}
