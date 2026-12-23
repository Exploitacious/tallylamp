package live

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/Exploitacious/tallylamp/internal/media/ts"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// The provider's archive (catch-up). A program from it is an ordinary ingest that is
// not in a hurry to end: the stream arrives as fast as the line allows, is cut and
// written like any other, and plays from the disk while the rest comes in. When all
// of it is here the line is free again, usually long before the program is over.
//
// The archive takes a start in whole minutes and counts from there, so the moment
// each segment was on air is known: the minute that was asked for, plus the media
// time since.

const (
	// archiveLag is how long after a moment the archive is taken to have it.
	archiveLag = 45 * time.Second
	// A program that is still on is brought in piece by piece: the next piece is worth
	// opening the source for when it is this long, or this long and the viewer is close
	// to the end of what is here.
	bigPiece   = 10 * time.Minute
	smallPiece = time.Minute
	closeToEnd = 3 * time.Minute
	// endSlack is how much may be missing at the end of a program that is complete.
	endSlack = 10 * time.Second
	// The archive starts on a minute, so what comes first can be up to 59 s from before
	// the moment that was asked for. It is not shown: the playlist begins with the moment
	// itself. It comes in faster than it plays, and how fast is known after exactLook. When
	// getting there takes longer than exactWait from the first piece on, a viewer starts with
	// what is here, a little early, rather than look at nothing. The same when the archive
	// took so long to answer that exactBy has gone by since it was asked: whoever waits gives
	// up soon after.
	exactLook = 2500 * time.Millisecond
	exactWait = 12 * time.Second
	exactBy   = 18 * time.Second
	pastPoll  = 5 * time.Second
)

var errWhole = errors.New("live: all of it is here")

// past is what an ingest from the archive knows about time.
type past struct {
	from  time.Time // the minute the stream is asked for first
	start time.Time // the moment the viewer asked for
	to    time.Time // guarded by Reel.mu
	here  bool      // it can begin without the line
	begun time.Time // when the first of it came in; guarded by Reel.mu

	// Used only by whoever adds segments, under feed.mu, and by pullPast between
	// connections.
	base   time.Time // where the current connection begins
	opened time.Time // when it was opened
	fresh  bool      // nothing of it has been seen yet
	at     time.Time // when the segment being added was on air
	next   time.Time // and the one after it
}

// enoughHere is how much of a stretch has to be on the disk already to play it
// before the line is asked for the rest.
const enoughHere = 2 * time.Minute

// Catchup brings a stretch of a channel in from the provider's archive. The reader
// begins with the segment that holds from; its playlist grows until the stretch is
// complete. What an earlier visit left here is not fetched again. g may be called more than
// once, and not before Catchup returns when enough is here: a program that is still
// on is fetched in several goes, and the line is free in between.
func (r *Reel) Catchup(ctx context.Context, src model.SourceID, channel string, from, to time.Time, g func() (model.Grant, error)) (*Reader, error) {
	if !from.Before(to) {
		return nil, ErrNotHere
	}
	p := &past{from: from.Truncate(time.Minute), start: from, to: to}
	r.mu.Lock()
	for _, sh := range r.shelvesOf(channel) {
		for _, s := range stretches(sh.segs) {
			if sh.past != 0 && !from.Before(s.From) && from.Before(s.To) {
				p.from, p.here = time.Unix(sh.past, 0), s.To.Sub(from) >= min(enoughHere, to.Sub(from)-endSlack)
			}
		}
	}
	r.mu.Unlock()
	p.next = p.from
	rd, err := r.bring(ctx, &ingest{
		r: r, key: string(src) + "@" + shelfKey(channel, p.from.Unix()), src: src, channel: channel, first: -1, past: p,
	}, g)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if pin := rd.pin; !pin.from.Equal(from) || !pin.to.Equal(to) { // joined one that somebody began elsewhere
		for _, s := range pin.segs {
			s.pins--
		}
		delete(r.pins, pin)
		rd.pin = r.pin(channel, from, to, rd.sh)
		rd.pin.reader = rd
		if to.After(rd.in.past.to) {
			rd.in.past.to = to
		}
	}
	return rd, nil
}

// settle lets a reader of a stretch from the archive begin early when the exact moment
// has not come in yet.
func (rd *Reader) settle() {
	rd.r.mu.Lock()
	defer rd.r.mu.Unlock()
	if rd.in == nil || rd.in.past == nil || rd.pin == nil || len(rd.pin.segs) > 0 || len(rd.sh.segs) == 0 {
		return
	}
	begun, last := rd.in.past.begun, rd.sh.segs[len(rd.sh.segs)-1]
	now := rd.r.cfg.now()
	since := now.Sub(begun)
	if begun.IsZero() || since < exactLook {
		return
	}
	if came := last.to().Sub(rd.in.past.from); came > 0 && since < exactWait && now.Sub(rd.in.since) < exactBy {
		// The segment that holds the moment has to be complete.
		missing := rd.pin.from.Sub(last.to()) + ticks(last.dur)
		if since+time.Duration(float64(missing)/float64(came)*float64(since)) <= exactWait {
			return
		}
	}
	if gap := rd.pin.from.Sub(last.to()); gap < 0 || gap > time.Minute {
		return
	}
	first := max(0, len(rd.sh.segs)-1)
	for first > 0 && rd.sh.segs[first].key == ts.NotKey {
		first--
	}
	rd.pin.from = rd.sh.segs[first].from()
	for _, s := range rd.sh.segs[first:] {
		rd.pin.offer(rd.sh, s)
	}
	rd.r.wake()
}

// place works out when a segment was on air. False: that time is on the shelf
// already, because the source was opened again a little before where it broke off.
func (in *ingest) place(k *cut) bool {
	p := in.past
	if p.fresh && !k.arrived.Before(p.opened) {
		if p.fresh = false; k.disc {
			p.next = p.base
		}
	}
	p.at = p.next
	p.next = p.at.Add(ticks(k.dur))
	if have := in.edge(); !have.IsZero() && !p.next.After(have.Add(joint)) {
		in.gap = true // whatever comes next does not continue the one before
		return false
	}
	in.r.mu.Lock()
	if p.begun.IsZero() {
		p.begun = in.r.cfg.now()
	}
	in.r.mu.Unlock()
	return true
}

// edge is where the shelf ends, zero when it is empty.
func (in *ingest) edge() time.Time {
	in.r.mu.Lock()
	defer in.r.mu.Unlock()
	if n := len(in.sh.segs); n > 0 {
		return in.sh.segs[n-1].to()
	}
	return time.Time{}
}

func (in *ingest) whole() bool { return !in.edge().Before(in.until()) }

// until is the end of the stretch.
func (in *ingest) until() time.Time {
	in.r.mu.Lock()
	defer in.r.mu.Unlock()
	return in.past.to
}

// viewed is the latest moment any reader has asked for.
func (in *ingest) viewed() time.Time {
	r := in.r
	r.mu.Lock()
	defer r.mu.Unlock()
	at := in.past.start
	for p := range r.pins {
		if p.reader != nil && p.reader.in == in {
			at = later(at, time.UnixMicro(p.reader.at))
		}
	}
	return at
}

// pullPast brings the stretch in. When it returns, no upstream connection is open.
func (in *ingest) pullPast(ctx context.Context, f *feed, again func() (model.Grant, error)) error {
	r, p := in.r, in.past
	in.event(Opening, nil)
	held, empty := !p.here, 0
	pause := time.Duration(0)
	for {
		if err := sleep(ctx, pause); err != nil {
			return err
		}
		pause = 0
		at, to := later(in.edge(), p.from), in.until()
		if !at.Before(to) {
			return nil
		}
		until := to
		if last := r.cfg.now().Add(-archiveLag); until.After(last) {
			until = last // the program is still on, or was a moment ago
		}
		if have := until.Sub(at); until.Before(to) && !in.edge().IsZero() &&
			have < bigPiece && (have < smallPiece || at.Sub(in.viewed()) > closeToEnd) {
			if held {
				in.release()
				held = false
			}
			pause = pastPoll
			continue
		}
		if !until.After(at) {
			until = at.Add(smallPiece) // a program that has only just begun: the archive decides
		}
		if !held {
			grant, err := again()
			if err != nil {
				if ctx.Err() != nil {
					return context.Cause(ctx)
				}
				var no *model.Busy
				if !errors.As(err, &no) {
					return err // the session it was for is over
				}
				pause = pastPoll
				continue
			}
			in.take(grant)
			held = true
		}
		p.base, p.opened, p.fresh = at.Truncate(time.Minute), r.cfg.now(), true
		err := in.connect(ctx, f, func(ctx context.Context) (io.ReadCloser, error) {
			return r.cfg.Open.OpenCatchup(ctx, in.src, p.base, until.Sub(p.base))
		})
		switch why := f.failure(); {
		case errors.Is(err, errWhole):
			return nil
		case ctx.Err() != nil:
			return context.Cause(ctx)
		case why != nil:
			return why
		}
		ended := errors.Is(err, io.EOF)
		if ended && !until.Before(to) {
			// The last pieces wait for the next connection to continue them. There is none.
			f.close()
			if !in.edge().Before(to.Add(-endSlack)) {
				return nil
			}
		}
		r.log.Info("the archive broke off", "source", in.src, "why", kind(err))
		if in.edge().After(at) {
			empty = 0
			continue
		}
		if errors.Is(err, model.ErrLineBusy) {
			if !in.started() {
				return err
			}
			in.release() // somebody we cannot see has it; what is here plays on
			held, pause = false, pastPoll
			continue
		}
		if !in.started() && (errors.Is(err, model.ErrGone) || errors.Is(err, model.ErrDenied)) {
			return err
		}
		// A few empty answers in a row: the archive has no more than this.
		if empty++; empty > 2 || empty >= saysNo && !in.started() {
			switch {
			case in.started() && ended:
				return nil
			case in.started():
				return ErrLost
			}
			return nothing(err)
		}
		pause = time.Duration(empty) * time.Second
	}
}
