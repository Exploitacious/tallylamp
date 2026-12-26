package live

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"time"
)

// Who gets something converted, and when. Three questions are answered here and nowhere else:
//
//   - Who waits for it? Every request that does is counted (wait), whoever's it is: a screen on the channel, one that
//     plays a stretch of the past or a recording. Nothing that somebody waits for is ever stopped, except to be made
//     anew, smaller, and then they wait for that.
//   - Who will ask for it soon? Every screen that watches a shelf stands somewhere on it (Reader.reaches). What is made
//     ahead of a screen goes on until no screen that needs it is near.
//   - Whose turn is it? Each conversion is an ffmpeg, and a machine runs only so many of those at once (places). The others
//     stand in line: first what somebody waits for, and of that first what is for the screen that runs dry first.

// ErrBehind: a request waited as long as it may for something that is being made. The work goes on, and whoever
// asks again finds it further along or done.
var ErrBehind = fmt.Errorf("live: converting a segment took too long: %w", context.DeadlineExceeded)

// errDropped is why something is not there that was being made and that nobody needed any more, or not like that.
var errDropped = errors.New("live: nobody waits for it any more")

const (
	// atOnceLeast is how many pictures are converted at the same time, and one more for every so many cores beyond the
	// first: each uses several already.
	atOnceLeast  = 2
	coresForMore = 8
	// voicesMost bounds how many voices are made at the same time. Each takes one core for a moment.
	voicesMost = 8
	// lenient is how many segments a screen may step back, or be ahead of itself, before what was got ready for where it
	// was is given up: some players look at a segment twice, or at the one before.
	lenient = 3
)

func picturesAtOnce() int { return max(atOnceLeast, runtime.GOMAXPROCS(0)/coresForMore) }
func voicesAtOnce() int   { return min(max(atOnceLeast, runtime.GOMAXPROCS(0)/2), voicesMost) }

// places are the conversions of one kind that run, and the line of those that do not yet. Guarded by Reel.mu.
//
// No more than many run for somebody who waits. What is made ahead of a screen begins only while fewer than that run in
// all, so it never keeps anybody waiting: at the very worst twice as many run, when all of it had just begun.
type places struct {
	many int
	line []*rendition // in the order in which they came
	run  []*rendition
}

// fill gives the places that are free to whoever needs them most. The caller holds mu.
func (p *places) fill(now time.Time) {
	for len(p.line) > 0 {
		at := -1
		var due time.Time
		var waited bool
		for i, q := range p.line {
			when, w := q.need(now)
			if at < 0 || w && !waited || w == waited && when.Before(due) {
				at, due, waited = i, when, w
			}
		}
		running := 0
		for _, q := range p.run {
			if q.waited() {
				running++
			}
		}
		if waited && (running >= p.many || len(p.run) >= 2*p.many) || !waited && len(p.run) >= p.many {
			return
		}
		q := p.line[at]
		p.line = slices.Delete(p.line, at, at+1)
		p.run = append(p.run, q)
		close(q.placed)
	}
}

// fill looks whether anybody's turn has come. The caller holds mu.
func (r *Reel) fill() {
	now := r.cfg.now()
	r.pictures.fill(now)
	r.voices.fill(now)
}

// place waits for q's turn to run an ffmpeg, and returns what gives the place back.
func (r *Reel) place(ctx context.Context, p *places, q *rendition) (leave func(), err error) {
	r.mu.Lock()
	q.in, p.line = p, append(p.line, q)
	p.fill(r.cfg.now())
	r.mu.Unlock()
	leave = func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		same := func(o *rendition) bool { return o == q }
		p.line, p.run = slices.DeleteFunc(p.line, same), slices.DeleteFunc(p.run, same)
		p.fill(r.cfg.now())
	}
	select {
	case <-q.placed:
		return leave, nil
	case <-ctx.Done():
		leave()
		return nil, errDropped
	}
}

// ---- who waits ----

// wait is one request that waits for something that is being made.
type wait struct {
	q   *rendition
	rd  *Reader
	due time.Time // when its screen has nothing left to play, or had
}

// waitFor counts a request among those that wait for q, nil for nothing. The caller holds mu, and has since q was looked
// up. Whoever gets a wait calls until or leave.
func (rd *Reader) waitFor(q *rendition) *wait {
	if q == nil {
		return nil
	}
	w := &wait{q, rd, rd.due}
	q.waits = append(q.waits, w)
	rd.r.fill() // it may be its turn now
	return w
}

// until waits for what is made, as long as ctx allows and its screen is there.
func (w *wait) until(ctx context.Context) error {
	if w == nil {
		return nil
	}
	defer w.leave()
	if w.q.finished() {
		return w.q.err
	}
	select {
	case <-w.q.ready:
		if w.q.err != nil && w.rd.left() {
			return ErrClosed // it was dropped because of that
		}
		return w.q.err
	case <-w.rd.gone:
		return ErrClosed
	case <-ctx.Done():
		return context.Cause(ctx)
	}
}

// leave ends the wait. What nobody waits for and nobody is near is stopped. Calling it again does nothing.
func (w *wait) leave() {
	if w == nil {
		return
	}
	r := w.rd.r
	r.mu.Lock()
	defer r.mu.Unlock()
	w.q.waits = slices.DeleteFunc(w.q.waits, func(o *wait) bool { return o == w })
	w.q.spare()
	r.fill()
}

// left says that the screen was closed.
func (rd *Reader) left() bool {
	select {
	case <-rd.gone:
		return true
	default:
		return false
	}
}

// waited says that somebody waits for it. The caller holds mu, as for all that follow.
func (q *rendition) waited() bool {
	return slices.ContainsFunc(q.waits, func(w *wait) bool { return !w.rd.closed })
}

// need says how urgent it is: whether somebody waits for it, and when the first of the screens it is for runs dry.
func (q *rendition) need(now time.Time) (due time.Time, waited bool) {
	for _, w := range q.waits {
		if !w.rd.closed && (!waited || w.due.Before(due)) {
			due, waited = w.due, true
		}
	}
	if waited {
		return due, true
	}
	due = now.Add(time.Hour)
	for rd, between := range q.screens(0) {
		if at := later(rd.dry, now).Add(ticks(between)); at.Before(due) {
			due = at
		}
	}
	return due, false
}

// screens are those that will ask for it soon, each with how much it has to play until then.
func (q *rendition) screens(lenient int64) func(yield func(*Reader, int64) bool) {
	return func(yield func(*Reader, int64) bool) {
		if q.of.home == nil {
			return
		}
		for _, rd := range q.of.home.on {
			if between, near := rd.reaches(q.of, lenient); near && rd.needs(q.of, q.name) && !yield(rd, between) {
				return
			}
		}
	}
}

// spare stops it when nobody waits for it and nobody is near. It says whether it did.
func (q *rendition) spare() bool {
	if q.finished() || q.waited() {
		return false
	}
	for range q.screens(lenient) {
		return false
	}
	q.halt()
	return true
}

// halt stops it. Whoever asks for it later has it made anew.
func (q *rendition) halt() {
	q.stop()
	if q.in != nil {
		q.in.line = slices.DeleteFunc(q.in.line, func(o *rendition) bool { return o == q })
	}
	if q.of.small[q.name] == q {
		delete(q.of.small, q.name)
	}
}

// drop stops everything that is being made of a shelf and that nobody waits for or is near: whoever has gone
// somewhere else needs the machine for that.
func (sh *shelf) drop() {
	for _, s := range slices.Concat(sh.segs, sh.retired) {
		for _, q := range s.small {
			q.spare()
		}
	}
}

// remake stops what is being made of pictures like these in a size that this machine turned out to be too slow for. Whoever
// waits for one of them, or comes to it, has it made in the size that is tried now.
func (r *Reel) remake(sh *shelf, in *inside) {
	for _, s := range slices.Concat(sh.segs, sh.retired) {
		if s.in == nil || r.kindOf(s.in) != r.kindOf(in) {
			continue
		}
		for name, q := range s.small {
			g := rungs[name]
			if g == nil || q.finished() || q.size == (step{}) {
				continue // it is no picture, or done, or has not begun
			}
			if size, ok := r.steps(g, s.in); !ok || size != q.size {
				q.halt()
			}
		}
	}
}

// ---- where a screen is ----

// reaches says how much a screen has to play from what it asked for last until a segment begins, and whether that is
// little enough for the segment to be made ready. more is how many segments further off it may be.
func (rd *Reader) reaches(s *segment, more int64) (between int64, near bool) {
	at := rd.asks
	if at == nil {
		at = rd.begins
	}
	if rd.closed || at == nil || s.n < at.n-min(more, 1) || rd.past(s) {
		return 0, false
	}
	for n := at.n + 1 + more; n < s.n; n++ {
		b := rd.sh.find(n)
		if b == nil {
			return between, false
		}
		if between += b.dur; between >= ahead {
			return between, false
		}
	}
	return between, true
}

// past says that a segment comes after the end of what this screen plays.
func (rd *Reader) past(s *segment) bool { return rd.pin != nil && !s.from().Before(rd.pin.to) }

// needs says whether what goes by this name has to be made of a segment for this screen.
func (rd *Reader) needs(s *segment, name string) bool {
	w, err := rd.way(s)
	if err != nil {
		return false
	}
	picture, sound := rd.r.toMake(s, w)
	return name == picture || name == sound
}

// went notes which segment a screen asks for, and when it will have nothing left to play.
func (rd *Reader) went(s *segment) {
	was, now := rd.asks, rd.r.cfg.now()
	switch {
	case was == s && rd.fed != s: // it asks again for what it could not be given, and has waited since
	case rd.fed != nil && s.n == rd.fed.n+1:
		rd.due = rd.dry
	default: // it has nothing of where it goes
		rd.due = now
	}
	rd.at, rd.asks = max(rd.at, s.wall), s
	if was != nil && s.n != was.n && s.n != was.n+1 {
		rd.sh.drop()
	}
}

// gave notes that a screen has been given a segment.
func (rd *Reader) gave(s *segment) {
	now := rd.r.cfg.now()
	if rd.fed == nil || s.n != rd.fed.n+1 || rd.dry.Before(now) {
		rd.dry = now
	}
	rd.dry, rd.fed = rd.dry.Add(ticks(s.dur)), s
}
