package play

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// Another app on the same box plays it (docs/API.md, "Another app plays it"): VLC, say. It gets an address
// that needs no cookie and sends no beats, so the session lives by what is fetched, and only while whoever
// asked for it is still the one on that screen.

const (
	// liveUnfetched is how long a channel that nothing was fetched of goes on: it holds the line. The
	// rest can be paused for longer before the other app finds its address gone.
	liveUnfetched = 2 * time.Minute
	restUnfetched = 10 * time.Minute
	rightsEvery   = 5 * time.Second // how often it is looked whether they are still there
)

// Screens may be implemented by a Hub: who is on a screen now and what is shut there, whether or not the app is
// open on it. ok is false when nobody is.
type Screens interface {
	On(screen string) (who model.Viewer, ok bool)
}

// outside is what a screen can do when it hands something to another app: the screen's own loudspeakers and
// display, and a player that takes every format as it is.
func outside(c api.Caps) api.Caps {
	c.MKV, c.TS, c.HEVC, c.HEVC10, c.AV1, c.AC3, c.EAC3, c.DTS, c.TrueHD, c.MP2 = true, true, true, true, true, true, true, true, true, true
	c.Pictures, c.Interlaced, c.AVC10, c.DV, c.NativeHLS, c.MSE = true, true, true, true, false, false
	if !c.HDR {
		c.MapsHDR = true
	}
	for _, codec := range []string{"mpeg2", "vc1", "vp9", "mpeg4", "divx"} {
		if !slices.Contains(c.Codecs, codec) {
			c.Codecs = append(slices.Clone(c.Codecs), codec)
		}
	}
	return c
}

// unfetched is how long a session lives without a sign of life.
func (s *session) unfetched() time.Duration {
	switch {
	case !s.external:
		return idleAfter
	case s.item.way == wayLive:
		return liveUnfetched
	}
	return restUnfetched
}

// upTo ends a stretch where it stops being for a child. Even a player that sends beats
// can read ahead of them. The fallback on the disk ends there too.
func (p *Player) upTo(who model.Viewer, it *item) {
	if who.Adult || it.way != wayCatchup && it.way != wayReel {
		return
	}
	first, _ := p.notForThem(who.Profile, it.channel(), it.from, it.to)
	if first.IsZero() || !first.After(it.from) {
		return // nothing, or from the start, which resolve has refused
	}
	it.to, it.dur = first, first.Sub(it.from).Seconds()
	if here := it.here; here != nil && !first.After(here.from) {
		it.here = nil // what is on the disk begins only after that
	} else if here != nil && here.to.After(first) {
		cut := *here
		cut.to, cut.dur = first, first.Sub(cut.from).Seconds()
		it.here = &cut
	}
}

// notForThem walks what a channel showed or will show between two moments: first is when something that is not for a
// profile began, over when the last of that ended. Both are zero when everything was for them. What holds changes
// only where a program begins or ends and, on channels that are shared with grown-ups by the hour, on the hour.
func (p *Player) notForThem(profile, channel string, from, to time.Time) (first, over time.Time) {
	g, ok := p.d.Catalog.(Guardian)
	if !ok || !from.Before(to) {
		return first, over
	}
	edges := []time.Time{from, to}
	for at := from.Truncate(time.Hour).Add(time.Hour); at.Before(to); at = at.Add(time.Hour) {
		edges = append(edges, at)
	}
	for _, pr := range p.d.Catalog.Programs(channel, from, to) {
		for _, at := range []time.Time{time.Unix(pr.Start, 0), time.Unix(pr.Stop, 0)} {
			if at.After(from) && at.Before(to) {
				edges = append(edges, at)
			}
		}
	}
	slices.SortFunc(edges, time.Time.Compare)
	for i, at := range edges[:len(edges)-1] {
		// The middle: a list of programs and the hours may not agree on the very second.
		if open, _ := g.OpenAt(profile, channel, at.Add(edges[i+1].Sub(at)/2)); open {
			continue
		}
		if first.IsZero() {
			first = at
		}
		over = edges[i+1]
	}
	return first, over
}

// bounded may be implemented by a LiveReader: it lists and serves only what begins between two moments, a zero
// one being no bound.
type bounded interface{ Within(from, to time.Time) }

const (
	wayBack    = 48 * time.Hour  // further back than any reel reaches
	archiveOff = 2 * time.Minute // the archive begins on a whole minute, before the moment that was asked for
)

// keptTo keeps what a child is given of a channel to what is for them. Another app sends no beats, so nothing would
// notice it going back into what was on before, and a page could ask for a piece of it by its number.
func (p *Player) keptTo(s *session, it *item, channel string, r model.LiveReader) error {
	if s.who.Adult || it.way == wayKept || it.way == wayFilm {
		return nil
	}
	now := time.Now()
	from, to := now.Add(-wayBack), now
	if start, _ := r.Window(); !start.IsZero() && start.Before(from) {
		from = start
	}
	var until time.Time
	if it.way != wayLive {
		from, to, until = it.from.Add(-archiveOff), it.from, it.to
	}
	_, over := p.notForThem(s.who.Profile, channel, from, to)
	if over.Before(from) {
		over = from // the same shelf can hold earlier segments outside the hours we checked
	}
	b, ok := r.(bounded)
	if !ok {
		return fmt.Errorf("play: a reader that cannot be kept to what a child may see: %T", r)
	}
	b.Within(over, until)
	return nil
}

// allowedOutside looks whether the sessions that other apps play still may: whoever asked for one is still on that
// screen, what it shows has not been locked there since, and what is on now is still for them.
func (p *Player) allowedOutside(now time.Time) {
	screens, ok := p.d.Hub.(Screens)
	if !ok {
		return
	}
	p.mu.Lock()
	var look []*session
	for _, s := range p.sessions {
		if s.external && !s.ended && s.open && now.Sub(s.checked) >= rightsEvery {
			s.checked = now
			look = append(look, s)
		}
	}
	p.mu.Unlock()
	for _, s := range look {
		p.mu.Lock()
		it, x, let := s.item, s.playing(), s.entitled()
		p.mu.Unlock()
		who, on := screens.On(s.who.Screen)
		switch {
		case !on || who.Profile != s.who.Profile || s.who.Adult && !who.Adult:
			p.finish(s, "Somebody else is on this screen now")
		case !let && (p.shut(who, x.channel) || it.way == wayKept && p.shut(who, it.key)): // as a beat does
			p.finish(s, "A grown-up locked this")
		case !who.Adult && (!p.d.Catalog.Allowed(who.Profile, it.key) || it.way == wayKept && !p.d.Recordings.May(who, it.rec.ID)):
			p.finish(s, "This is for grown-ups")
		case (it.way == wayLive) && p.guard(who, x.channel, it.title, now) != nil:
			p.finish(s, "What comes now is for grown-ups")
		}
	}
}

// fetching counts every piece of media that goes out as a sign of life, for a session that sends no other. A
// connection that stands open and takes nothing is none (docs/LINE.md rule 12).
type fetching struct {
	http.ResponseWriter
	session context.Context
	sign    func()
}

func (f *fetching) WriteHeader(status int) {
	if status >= 300 {
		f.sign = nil // an error body is not media
	}
	f.ResponseWriter.WriteHeader(status)
}

func (f *fetching) Write(b []byte) (int, error) {
	// Another viewer can keep the same file open after this session was revoked.
	if err := f.session.Err(); err != nil {
		return 0, err
	}
	n, err := f.ResponseWriter.Write(b)
	if n > 0 && f.sign != nil {
		f.sign()
	}
	return n, err
}

// Unwrap lets http.ResponseController reach the connection.
func (f *fetching) Unwrap() http.ResponseWriter { return f.ResponseWriter }
