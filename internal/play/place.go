package play

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// Whose place it is.
//
// A person's place in a title belongs to the screen where somebody last did
// something about it on purpose: pressed play, paused, went somewhere, took the
// next episode. Every session knows when that was, on the server's clock (acted),
// and every write carries it; the store refuses one whose moment is older than that
// of the place it has. So a screen that wakes up, comes back to the network, goes on
// by itself or is closed changes nothing that was done elsewhere after somebody last
// touched it, whatever sessions have ended or servers restarted in between.

const (
	longWay  = 60.0             // seconds between two places that are worth a way back
	stoodFor = 10.0             // seconds watched somewhere before it counts as where they were
	lateMost = 8760 * time.Hour // a screen that says something happened longer ago has lost count. A box may well be off for weeks
	lonely   = 60.0             // seconds watched on a screen that could not save, worth noting
	sameAct  = time.Second / 2  // two reports of one act differ by the time they took to arrive
	sameLate = 10 * time.Second // and so much when one was held up on its way, or its answer never came: a screen gives up after 8 s
)

// spotNow is where a session is, as something to come back to. It needs Player.mu.
func (s *session) spotNow(now time.Time) Spot {
	return Spot{Pos: s.run.pos, Dur: s.run.dur, Where: s.who.Where, At: now}
}

// actedAt is when an act happened, going by how long ago the screen says it was.
func actedAt(now time.Time, ago float64) time.Time {
	return now.Add(-min(time.Duration(clean(ago)*float64(time.Second)), lateMost))
}

// did needs Player.mu. It takes in what somebody did on purpose. Whoever pauses in the
// first half minute has chosen to be there as much as somebody who went there.
func (s *session) did(act string, at time.Time) {
	if act == "" {
		return
	}
	if at.Sub(s.acted) > sameAct {
		s.acted, s.stamp, s.fresh = at, at, true
		s.later = false // the place is this screen's again
	}
	s.acts, s.meant = s.acts+1, true
	// They have seen enough of it to go on. Not whoever goes through a season with that key to find
	// their episode: what they passed after a few seconds is as unseen as before.
	if act == "next" && s.run.started() {
		s.run.done, s.run.again = true, 0
	}
}

// stands needs Player.mu. It keeps up where they have really been watching, before
// a beat that may take them away from there.
func (s *session) stands(moved bool, played float64, now time.Time) {
	if moved {
		s.here = 0
		return
	}
	if s.here += played; s.here >= stoodFor {
		at := s.spotNow(now)
		s.stood = &at
	}
}

// opened says what opening an item means for the place in it.
func (p *Player) opened(ctx context.Context, who model.Viewer, it *item, req api.PlayRequest, now time.Time) error {
	if !req.Again { // somebody pressed play, or start over, or a moment
		it.acted, it.meant = now, req.Target.At != nil
		return nil
	}
	// The screen goes on by itself, from what was last done there. An episode that began
	// after the countdown was let run by whoever was there; but what somebody has done on
	// another screen since they last touched this one is later than that.
	if req.Ago > 0 {
		it.acted = actedAt(now, req.Ago)
	}
	was, _, err := p.d.Store.Place(ctx, who.Profile, it.key)
	if err != nil {
		return fmt.Errorf("play: reading the place: %w", err)
	}
	if was.Screen == who.Screen && was.Acted.After(it.acted) {
		it.acted = was.Acted
	}
	return nil
}

// begins sets a new session up with what is known about the place.
func (s *session) begins(it *item) {
	s.acted, s.stamp, s.meant, s.fresh = it.acted, it.acted, it.meant, true
	s.kept, s.hadPlace = it.at, it.had
	if it.had && !it.was.Done && it.was.Pos >= startedAt {
		s.stood = &Spot{Pos: it.was.Pos, Dur: it.was.Dur, Where: it.was.Where, At: it.was.Updated}
	}
}

// placeNow needs Player.mu. It is what to save about the place, if anything. now: also
// when it has not moved.
func (s *session) placeNow(now bool, at time.Time) (Place, bool) {
	w, it := s.run, s.item
	pl := Place{Key: it.key, Pos: w.pos, Dur: w.dur, Done: w.done, Next: it.next, Where: s.who.Where, Updated: at,
		Screen: s.who.Screen, Acted: s.stamp, Fresh: s.fresh, Meant: s.meant && w.pos < startedAt}
	past := it.way == wayCatchup || it.way == wayReel // a program that has been on has a place like a film
	if past {
		pl.Dur, pl.Done = 0, !it.to.IsZero() && w.pos >= float64(it.to.Unix())-pastDone
	}
	switch {
	case !w.beaten, w.live && !past, s.later:
		return pl, false
	case s.acts == 0 && w.watched < startedThere && !w.done:
		return pl, false // opened, and nothing else: closing it again at once changes nothing
	case !s.hadPlace && !w.started():
		return pl, false
	case past && !s.hadPlace && w.watched < startedAfter:
		return pl, false
	case !now && pl.Pos == s.kept:
		return pl, false
	}
	if s.fresh && s.stood != nil && s.stood.Pos >= startedAt && math.Abs(s.stood.Pos-w.pos) >= longWay {
		pl.Left = s.stood
	}
	return pl, true
}

// saved needs Player.mu. It takes in what became of a place.
func (s *session) saved(pl Place, later bool) {
	if later {
		s.later, s.alone = true, s.run.watched
		return
	}
	s.kept, s.hadPlace = pl.Pos, true
	if pl.Left != nil {
		s.stood = nil // noted; the next one is where they settle
	}
	if pl.Acted.Equal(s.stamp) {
		s.fresh = false
		if pl.Done && pl.Updated.After(s.stamp) {
			s.stamp = pl.Updated // as the store has it: watching to the end is as good as an act
		}
	}
}

// leaves needs Player.mu. A screen on which somebody went on watching, although the
// place had been taken elsewhere, leaves a note of where it was.
func (s *session) leaves(now time.Time) (Spot, bool) {
	return s.spotNow(now), s.later && !s.run.live && !s.run.done && s.run.watched-s.alone >= lonely
}

// lateBeat takes in a beat whose session is over: it was held up on the way, or the
// server was started again in between, or the screen played on from its memory while it
// could not reach the house. All it can still say is where the screen was, and when.
//
// Without Late it speaks for an act only, because it may be one that later ones overtook.
// With Late it has a time of its own, and the store sorts it in: nothing that was heard
// from this screen after it, or done on another one since, gives way to it.
func (p *Player) lateBeat(ctx context.Context, epoch int, who model.Viewer, b api.Beat) error {
	kind, _, _ := strings.Cut(b.Key, ":")
	if b.Act == "" && clean(b.Late) == 0 || (kind != "m" && kind != "s" && kind != "r") || !p.d.Catalog.Allowed(who.Profile, b.Key) {
		return nil // nobody did anything there that is not known
	}
	was, had, err := p.d.Store.Place(ctx, who.Profile, b.Key)
	if err != nil {
		return fmt.Errorf("play: reading the place: %w", err)
	}
	now := time.Now()
	pl := Place{Key: b.Key, Pos: clean(b.Pos), Dur: was.Dur, Where: who.Where, Updated: actedAt(now, b.Late), Screen: who.Screen, Fresh: true, Meant: b.Act != ""}
	if b.Act != "" || clean(b.Ago) > 0 { // else nobody knows when, and it moves only what is this screen's already
		pl.Acted = actedAt(now, b.Ago)
	}
	mine := had && was.Screen == who.Screen
	switch apart := pl.Acted.Sub(was.Acted); {
	case mine && apart.Abs() < sameLate && (apart > 0 || clean(b.Late) > 0), mine && apart < 0 && b.Act == "":
		// The same act, dated anew because it arrives a second time, or nobody did anything since. With a
		// date of its own a session that this screen has begun meanwhile would find its place taken.
		pl.Acted = was.Acted
	case had && apart > 0 && b.Act != "" && was.Updated.After(pl.Updated):
		pl.Updated = was.Updated // a newer act counts, whatever was only watched since
	}
	if !had {
		// Nothing of it was worth a place, by what was heard. What was watched since may be, and so may
		// a scene they went to: how much was watched before that, the session knew that is gone.
		w := watching{pos: pl.Pos, watched: clean(b.Played), done: b.State == "ended"}
		if clean(b.Late) == 0 || !w.started() && (b.Act == "" || w.pos < startedAt) {
			return nil
		}
		it, err := p.resolve(ctx, who, api.Target{Key: b.Key}, View{})
		if _, no := errors.AsType[*Problem](err); no || err == nil && it.key != b.Key {
			return nil // it is no title of ours, or not one for this person
		}
		if err != nil {
			return fmt.Errorf("play: looking for what a late place is in: %w", err)
		}
		pl.Dur = it.dur
		if it.way == wayKept { // known once it is over, without opening it
			pl.Dur, _ = p.d.Recordings.Length(ctx, it.rec.ID)
		}
	}
	pl.Done = b.State == "ended" || b.Act == "next" || (pl.Dur > 0 && pl.Pos >= seenFrom(pl.Dur, 0))
	// Only now, not while the title is looked up: a file waits for whoever holds this.
	release, ok := p.mayWrite(epoch)
	if !ok {
		return nil // what was read and what it says are of the household before
	}
	defer release()
	later, err := p.d.Store.SavePlace(ctx, who.Profile, pl)
	if err != nil {
		return fmt.Errorf("play: saving a late place: %w", err)
	}
	if !later && pl.Done && b.Key[0] != 'r' && p.d.Watcher != nil {
		p.d.Watcher.Watched(ctx, who, b.Key)
	}
	p.changed(who, "progress", b.Key, true)
	return nil
}

// lastWord takes in the last beat of a session that is about to be replaced.
func (p *Player) lastWord(ctx context.Context, who model.Viewer, id string, b *api.Beat) {
	if b == nil || id == "" {
		return
	}
	if _, err := p.Beat(ctx, who, id, *b); err != nil {
		p.log.Error("play: saving the place before something else", "error", err)
	}
}

// about adds to a session what is known about the place, and about what comes next.
func (p *Player) about(s *session, out *api.Session) *api.Session {
	p.mu.Lock()
	it := *s.item
	p.mu.Unlock()
	if out.Next != nil {
		out.NextNote = it.gap
	}
	if it.way != wayFilm && it.way != wayKept {
		return out
	}
	at, ok := Spot{Pos: it.was.Pos, Dur: it.was.Dur, Where: it.was.Where, At: it.was.Updated}, it.had
	if !ok || at.Pos < startedAt || math.Abs(at.Pos-it.at) < longWay {
		ctx, cancel := context.WithTimeout(p.ctx, saveLimit)
		defer cancel()
		var err error
		if at, ok, err = p.d.Store.Before(ctx, s.who.Profile, it.key); err != nil {
			p.log.Error("play: reading where they were", "error", err) // it plays without
		}
	}
	if ok && math.Abs(at.Pos-it.at) >= longWay && !(it.timed && copies.OtherLength(at.Dur, out.Duration)) {
		out.Before = &api.Progress{Pos: math.Round(at.Pos), Dur: math.Round(at.Dur), Updated: at.At.Unix(), Where: at.Where}
	}
	return out
}

// whereFrom is where to begin: where the target says, else where this person was.
// A finished film starts over.
func (p *Player) whereFrom(ctx context.Context, profile string, it *item, at *float64) error {
	pl, ok, err := p.d.Store.Place(ctx, profile, it.key)
	if err != nil {
		return fmt.Errorf("play: reading the place: %w", err)
	}
	it.was, it.had = pl, ok && !pl.Done && pl.Pos >= 1
	if at != nil {
		it.at = max(0, *at)
	} else if it.had {
		it.at = pl.Pos
	}
	if ok {
		return p.otherPlaces(ctx, profile, it, pl)
	}
	return nil
}
