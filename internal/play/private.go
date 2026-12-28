package play

import (
	"slices"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// Watching privately (docs/LINE.md). Nothing of such a session is written down: no place, no history, no
// tracks, no last channel. Others who need to know that the line is taken read that something is on, and not
// what; a grown-up can still end it.

// privateMark begins the id of a session that was private from its first moment, so that a beat of it that was
// held up until the session was over, also over a restart, still writes nothing.
const privateMark = "p."

var errKidPrivate = &Problem{403, "not_allowed", "Private viewing isn't available on a child's profile."}

// Private makes what a screen plays now private, when its switch is turned on. Turned off, what plays stays as it
// is, and what is played next is written down again.
func (p *Player) Private(screen string, on bool) {
	if !on {
		return
	}
	// What was said to be playing is taken back: a service told "playing" would go on saying so.
	type said struct {
		who     model.Viewer
		key     string
		percent float64
	}
	var takeBack []said
	p.mu.Lock()
	for _, s := range p.sessions {
		if s.who.Screen == screen && s.who.Adult && !s.private {
			s.private = true
			p.hushed[s.id] = time.Now()
			if s.noticed == "playing" {
				x := said{who: s.who, key: s.item.key}
				if s.run.dur > 0 {
					x.percent = s.run.pos / s.run.dur * 100
				}
				takeBack = append(takeBack, x)
			}
		}
	}
	p.mu.Unlock()
	if p.d.Watcher != nil {
		for _, x := range takeBack {
			p.d.Watcher.Playing(x.who, x.key, "paused", x.percent)
		}
	}
	p.tellScreens()
	p.describe()
}

// hush needs p.mu. It reports whether a session that may be over was private.
func (p *Player) hush(id string) bool {
	for k, at := range p.hushed {
		if time.Since(at) > lateMost {
			delete(p.hushed, k)
		}
	}
	_, ok := p.hushed[id]
	return ok || strings.HasPrefix(id, privateMark)
}

// wasPrivate reports whether the session of a screen that is being replaced was private. It may be over by now:
// then its id says so, or the note of those that were.
func (p *Player) wasPrivate(screen, id string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if s := p.sessions[id]; s != nil {
		return s.who.Screen == screen && s.private
	}
	return p.hush(id)
}

// onIt says whether a screen is one of those on the line.
func onIt(who model.Viewer, use model.LineUse) bool {
	return who.Screen != "" && slices.ContainsFunc(use.Viewers, func(v model.Viewer) bool { return v.Screen == who.Screen })
}

// hidden: what has the line is watched privately, and not by who.
func hidden(who model.Viewer, use model.LineUse) bool { return use.Private && !onIt(who, use) }

// anotherScreen is what a screen that watches privately goes by beside people who watch the same openly: that
// it would be stopped with them is said, and not that it is on this.
const anotherScreen = "another device"

// veiled is what has the line as who may hear of its viewers.
func veiled(who model.Viewer, use model.LineUse) model.LineUse {
	if use.Private {
		return use // what it is goes unsaid, so who it is may be said
	}
	for i, v := range use.Viewers {
		if v.Private && v.Screen != who.Screen {
			use.Viewers = slices.Clone(use.Viewers)
			use.Viewers[i] = model.Viewer{Screen: v.Screen, Where: anotherScreen, Name: anotherScreen, Adult: v.Adult, First: v.First, Addr: v.Addr, Private: true}
		}
	}
	return use
}
