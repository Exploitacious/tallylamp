package film

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"syscall"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// Timing of the puller.
const (
	openLimit   = 30 * time.Second // to answer an open; hanging up means starting from nothing
	stallLimit  = 15 * time.Second // between bytes
	enoughAhead = 5 * time.Minute  // of film: beyond it the line is asked for only as background work
	starving    = 4 * time.Second  // a wait this old gets its turn
	flushEvery  = 5 * time.Second
	askSoon     = 2 * time.Second // between requests for the line while someone waits
	askLater    = 15 * time.Second
	askWhere    = 20 * time.Millisecond // between looks whether somebody knows where they start; being asked for bytes ends it
	freeReturns = 2                     // going back more often than this within calmAfter takes a run of minRun first
	calmAfter   = 10 * time.Second
	minRun      = 1500 * time.Millisecond
	sameStream  = 16 << 20 // this far beyond where a run stopped is a return to it
	spare       = 4 << 20  // beyond what a listen has read, before the read waits for it
	spareIdle   = 20 * time.Second
	giveUpAfter = 3        // failures in a row before the line is given back between tries
	saysNo      = 2        // failures in a row before a film nothing has come of is given up
	lookEvery   = 16 << 20 // bytes between two looks at how full the disk is

	// A file whose index is at its far end is read from the start, there, and from the start
	// again, and each of those is a request a provider takes most of a second to answer. So
	// who begins at the beginning gets a little of it on the way: enough for the first
	// picture, unless the provider is so slow that this takes longer than coming back would.
	headPart = 1 << 20
	headTime = 450 * time.Millisecond
)

// Why a read was interrupted.
var (
	errMoved   = errors.New("film: a viewer needs another part")
	errRevoked = errors.New("film: the line was taken back")
	errStalled = fmt.Errorf("film: the provider stopped sending: %w", model.ErrUnavailable)
	errRaised  = errors.New("film: a viewer has joined work nobody waited for") // or work of a glance or a listen
	errEnough  = errors.New("film: enough for now, the disk has no room for all of it")
)

// puller brings one film in. At most one runs per film, and at most one in the
// store has a connection open. Fields below the line are guarded by the file's
// lock.
type puller struct {
	f      *file
	ctx    context.Context
	cancel context.CancelFunc
	wake   chan struct{} // ask again now
	done   chan struct{} // closed when it has given the line back and ended

	grant    model.Grant
	priority model.Priority // what the grant was asked for as
	failed   int            // attempts in a row without a byte

	// guarded
	held    bool // the line is ours
	brief   bool // a glance or a listen asked for it: in its name, and with its place in the line
	reading bool
	holding bool  // reading, and waiting until more is asked for
	pos     int64 // the next byte to arrive
	since   time.Time
	from    int64                   // where this read began
	first   time.Time               // when its first bytes came
	stop    context.CancelCauseFunc // interrupts the read
	moves   []move
	latency time.Duration // of an open, smoothed
	speed   meter
	waiting string // "line", "provider" or "disk" while nothing can arrive
	tight   bool   // the disk has no room for all of it
	refused error
	asks    []chan error // opens waiting to hear whether the line was granted
}

// move is a run cut short to serve another place.
type move struct {
	at   time.Time
	pos  int64 // where it stopped
	back bool  // it went back to where an earlier run had stopped
}

func newPuller(f *file) *puller {
	p := &puller{f: f, wake: make(chan struct{}, 1), done: make(chan struct{}), latency: 700 * time.Millisecond}
	p.ctx, p.cancel = context.WithCancel(f.s.ctx)
	return p
}

func (p *puller) nudge() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

// run brings bytes in until the film is complete or nobody wants it.
func (p *puller) run() {
	f := p.f
	defer f.s.wg.Done()
	defer close(p.done)
	flushed := time.Now()
	for p.ctx.Err() == nil {
		f.mu.Lock()
		if f.complete() || f.failed != nil {
			f.mu.Unlock()
			break
		}
		at, urgent := p.target()
		total := f.total
		idle := f.sparing() && !f.wanted() && len(p.asks) == 0
		f.mu.Unlock()
		if idle {
			p.sleep(askLater)
			continue
		}

		if total > 0 {
			err := p.look(total, enoughAhead/2) // not at every minute that is watched: each time is a new request
			if errors.Is(err, errEnough) {
				p.giveBack()
				p.sleep(askLater)
				continue
			}
			if err != nil {
				p.after(err, urgent)
				continue
			}
		}
		if err := p.claim(urgent); err != nil {
			p.pause("line", err, urgent)
			continue
		}
		if p.finding() {
			p.sleep(askWhere)
			continue
		}
		got, err := p.read(at)
		if got > 0 {
			p.failed = 0
		}
		if time.Since(flushed) > flushEvery || !errors.Is(err, errMoved) {
			if ferr := f.flush(); ferr != nil {
				f.s.log.Warn("film: could not save progress", "err", ferr)
			}
			flushed = time.Now()
		}
		p.after(err, urgent)
	}
	p.giveBack()
	if err := f.flush(); err != nil {
		f.s.log.Warn("film: could not save progress", "err", err)
	}
	f.mu.Lock()
	f.pull = nil
	done := f.complete()
	if done && !f.queued.IsZero() {
		f.queued = time.Time{}
		if err := f.save(); err != nil {
			f.s.log.Warn("film: could not save the queue", "err", err)
		}
	}
	if f.failed != nil {
		f.failWaits(f.failed)
	}
	f.tend() // someone may have come back while this one was stopping
	if f.pull != nil {
		f.pull.asks = p.asks
	} else {
		p.answer(f.failed)
	}
	f.idle()
	f.tell(true)
	alone := done && len(f.readers) == 0 && f.s.ctx.Err() == nil
	src, ext := f.src, f.ext
	f.mu.Unlock()
	f.s.schedule()
	if alone && f.s.opt.OnInfo != nil {
		f.s.wg.Go(func() { f.s.lookInside(src, ext) })
	}
}

// after decides what an ended read means.
func (p *puller) after(err error, urgent bool) {
	f := p.f
	switch {
	case err == nil, errors.Is(err, errMoved), errors.Is(err, errRaised), errors.Is(err, errEnough), p.ctx.Err() != nil:
	case errors.Is(err, errRevoked):
		p.giveBack()
		p.pause("line", err, urgent)
	case errors.Is(err, model.ErrGone), errors.Is(err, model.ErrDenied), errors.Is(err, ErrLength):
		p.fail(err)
	case errors.Is(err, ErrNoRoom):
		// Whoever is in the middle of it goes on when there is room again. Whoever has nothing
		// yet hears it at once, and so does the queue.
		if !p.playing() {
			p.fail(err)
			return
		}
		p.giveBack()
		f.mu.Lock()
		p.answer(err) // whoever wants to join them now
		f.mu.Unlock()
		p.pause("disk", err, urgent)
	case errors.Is(err, model.ErrLineBusy):
		// The provider disagrees with the line, and our own last stream is not why: the gate
		// has waited for that. Whoever has nothing of the film yet hears it at once.
		p.giveBack()
		if !p.playing() {
			f.mu.Lock()
			f.failWaits(&WaitError{For: "line", Err: err})
			f.mu.Unlock()
		}
		p.pause("line", err, urgent)
	default:
		p.failed++
		f.s.log.Debug("film: the provider failed", "source", f.src, "err", err, "try", p.failed)
		f.mu.Lock()
		if p.failed >= saysNo && f.total == 0 && f.queued.IsZero() {
			f.failed = err // whoever wants to see it has another copy to try, or a sentence to read
			f.mu.Unlock()
			return
		}
		f.mu.Unlock()
		if p.failed >= giveUpAfter {
			p.giveBack()
		}
		p.note("provider", err)
		p.sleep(min(300*time.Millisecond<<min(p.failed-1, 6), askLater))
	}
}

// fail ends the film's coming in for good.
func (p *puller) fail(err error) {
	f := p.f
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failed = err
	f.queued, f.turn = time.Time{}, false
}

// playing says whether somebody has something of the film already.
func (p *puller) playing() bool {
	p.f.mu.Lock()
	defer p.f.mu.Unlock()
	return slices.ContainsFunc(p.f.readers, func(r *Reader) bool { return r.m != nil })
}

// claim makes sure the line is ours.
func (p *puller) claim(urgent bool) error {
	f := p.f
	pri := priority(urgent)
	if p.grant != nil {
		select {
		case <-p.grant.Revoked():
			p.giveBack()
		default:
			if p.priority >= pri && !p.isLent() {
				return nil
			}
			p.giveBack() // it was granted as background work, which anyone may stop, or to a glance or a listen
		}
	}
	for {
		g, brief, err := p.ask(pri)
		if err == nil && g == nil {
			err = errors.New("film: no grant and no reason")
		}
		f.mu.Lock()
		if brief && f.joined() { // a viewer came while it was asked for: the line is theirs to ask for
			f.mu.Unlock()
			if g != nil {
				g.Release()
			}
			continue
		}
		defer f.mu.Unlock()
		if err != nil {
			p.answer(err)
			return err
		}
		p.grant, p.held, p.brief, p.priority = g, true, brief, pri
		p.waiting, p.refused = "", nil
		p.answer(nil)
		return nil
	}
}

// lent says that the line we hold was asked for by a glance or a listen, and that a viewer has
// come. They must not watch on such a grant: it is the least of all, so anyone may take the line
// from them without a question, and the house is told nothing of it. Called with the lock held.
func (p *puller) lent() bool { return p.held && p.brief && p.f.joined() }

func (p *puller) isLent() bool {
	p.f.mu.Lock()
	defer p.f.mu.Unlock()
	return p.lent()
}

// handOver ends the read under way when the line has to be asked for anew. Called with the lock held.
func (p *puller) handOver() {
	if !p.lent() {
		return
	}
	if p.reading {
		p.stop(errRaised)
	}
	p.nudge()
}

func priority(urgent bool) model.Priority {
	if urgent {
		return model.PriPerson
	}
	return model.PriFetch
}

// answer tells opens whether the line was granted. Called with the lock held.
func (p *puller) answer(err error) {
	for _, c := range p.asks {
		c <- err
	}
	p.asks = nil
}

// ask calls for the line on behalf of the viewer who came last, or of an earlier
// one when that viewer's session is over, or of the queue. A glance or a listen is
// asked for only when nobody else wants the film; brief says that it was.
func (p *puller) ask(pri model.Priority) (g model.Grant, brief bool, err error) {
	p.f.mu.Lock()
	readers := slices.DeleteFunc(slices.Clone(p.f.readers), func(r *Reader) bool { return r.away })
	p.f.mu.Unlock()
	if slices.ContainsFunc(readers, func(r *Reader) bool { return !r.brief }) {
		readers = slices.DeleteFunc(readers, func(r *Reader) bool { return r.brief })
	}
	err = ErrClosed
	for _, r := range slices.Backward(readers) {
		var busy *model.Busy
		if g, err = r.line(pri); err == nil || errors.As(err, &busy) {
			return g, r.brief, err
		}
	}
	if len(readers) == 0 && p.f.s.opt.Background != nil {
		g, err = p.f.s.opt.Background(p.ctx, p.f.src)
		return g, false, err
	}
	return nil, false, err
}

func (p *puller) giveBack() {
	if p.grant != nil {
		p.grant.Release()
		p.grant = nil
		p.f.mu.Lock()
		p.held = false
		p.f.mu.Unlock()
	}
}

func (p *puller) note(what string, err error) {
	p.f.mu.Lock()
	p.waiting, p.refused = what, err
	p.f.tell(true)
	p.f.mu.Unlock()
}

// pause waits before the line is asked for again: a little while someone needs
// bytes, longer otherwise.
func (p *puller) pause(what string, err error, urgent bool) {
	p.note(what, err)
	d := askLater
	if urgent {
		d = askSoon
	}
	p.sleep(d)
}

func (p *puller) sleep(d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
	case <-p.wake:
	case <-p.ctx.Done():
	}
}

// target picks where to read next. Called with the lock held.
func (p *puller) target() (at int64, urgent bool) {
	f := p.f
	if w := p.pick(); w != nil {
		return w.off, true
	}
	end := f.total
	if end == 0 {
		return 0, p.short()
	}
	at = f.have.reach(f.focus)
	if at >= end {
		at = f.have.reach(0)
	}
	return at, p.short()
}

// pick chooses the wait to serve: the newest, since a viewer who seeks has
// forgotten where they were, unless another has gone hungry.
func (p *puller) pick() *wait {
	var newest, oldest *wait
	for w := range p.f.waits {
		if w.passive {
			continue
		}
		if newest == nil || w.since.After(newest.since) || w.since.Equal(newest.since) && w.off < newest.off {
			newest = w
		}
		if oldest == nil || w.since.Before(oldest.since) {
			oldest = w
		}
	}
	if newest == nil {
		return nil
	}
	if time.Since(oldest.since) > starving {
		newest = oldest
	}
	// Start at the earliest wait close behind it: one open serves both.
	best := newest
	for w := range p.f.waits {
		if !w.passive && w.off < best.off && p.near(w.off, newest.off) {
			best = w
		}
	}
	return best
}

// finding says that somebody who starts in the middle has all they asked for so far, and is working out from
// the index where the middle is. Whatever is opened now would be the wrong place, and closed again for theirs.
func (p *puller) finding() bool {
	f := p.f
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.total > 0 && len(f.readers) == 1 && !f.wanted() && f.readers[0].m == nil && f.readers[0].place > 0
}

// near says whether reading on from pos reaches off sooner than a new open would.
func (p *puller) near(pos, off int64) bool {
	if off < pos {
		return false
	}
	rate := max(p.speed.rate(), 1<<20)
	return off-pos <= max(1<<20, int64(float64(rate)*p.latency.Seconds()*1.2))
}

// steer interrupts the open read when the waits are better served from
// somewhere else. Called with the lock held, whenever a wait appears and as
// bytes arrive.
func (p *puller) steer() {
	if !p.reading {
		p.nudge()
		return
	}
	w := p.pick()
	if w == nil {
		return
	}
	if p.near(p.pos, w.off) {
		if p.holding {
			p.nudge()
		}
		return
	}
	if p.holding { // no bytes are arriving to ask again
		p.stop(errMoved)
		return
	}
	now := time.Now()
	if p.heading(now) {
		return // bytes arriving will ask again
	}
	run := now.Sub(p.since)
	// A viewer who seeks goes somewhere new, and at once. Two streams of reads
	// far apart (sound at one end of a file, pictures at the other) would send us
	// back and forth: after a few returns each run must first read ahead a while.
	p.moves = slices.DeleteFunc(p.moves, func(m move) bool { return now.Sub(m.at) > calmAfter })
	back, returns := false, 0
	for _, m := range p.moves {
		back = back || w.off >= m.pos && w.off-m.pos < sameStream
		if m.back {
			returns++
		}
	}
	if back && returns >= freeReturns && run < minRun {
		return // bytes arriving will ask again
	}
	for v := range p.f.waits { // serve who is close before leaving, but not forever
		if !v.passive && p.near(p.pos, v.off) && time.Since(w.since) < starving {
			return
		}
	}
	p.moves = append(p.moves, move{now, p.pos, back})
	p.stop(errMoved)
}

// heading: this read is at the beginning of the file, where somebody will start watching as
// soon as the index is here, and has not brought in enough of it yet. A player that opens the
// file itself reads the beginning wherever it starts. Called with the lock held.
func (p *puller) heading(now time.Time) bool {
	if p.from != 0 || p.pos >= headPart || p.first.IsZero() || now.Sub(p.first) >= headTime {
		return false
	}
	return slices.ContainsFunc(p.f.readers, func(r *Reader) bool { return r.m == nil && !r.away && (r.place == 0 || r.direct) })
}

// short says whether a viewer has less than enoughAhead of film in the house.
// Called with the lock held.
func (p *puller) short() bool { return p.shortOf(enoughAhead) }

func (p *puller) shortOf(ahead time.Duration) bool {
	for _, r := range p.f.readers {
		if r.away || r.quit != nil && r.m != nil { // who listens is not short of film once it knows where
			continue
		}
		if r.m == nil || p.f.ahead(r.m, r.place) < min(ahead, r.m.info.Duration-r.place) {
			return true
		}
	}
	return false
}

func (p *puller) urgent() bool {
	p.f.mu.Lock()
	defer p.f.mu.Unlock()
	return p.f.wanted() || p.short()
}

// read opens the provider at from and stores what comes until the end, a long
// stretch that is already here, or an interruption.
func (p *puller) read(from int64) (got int64, err error) {
	f := p.f
	select {
	case f.s.line <- struct{}{}:
	case <-p.ctx.Done():
		return 0, p.ctx.Err()
	case <-p.grant.Revoked():
		return 0, errRevoked
	}
	defer func() { <-f.s.line }()

	ctx, stop := context.WithCancelCause(p.ctx)
	defer stop(nil)
	revoked := p.grant.Revoked()
	go func() {
		select {
		case <-revoked:
			stop(errRevoked)
		case <-ctx.Done():
		}
	}()
	began := time.Now()
	f.mu.Lock()
	if at, _ := p.target(); at != from { // somebody asked for another place, or learned theirs, while we waited for the line
		f.mu.Unlock()
		return 0, errMoved
	}
	p.reading, p.pos, p.since, p.stop = true, from, began, stop
	p.from, p.first = from, time.Time{}
	p.speed.start(began)
	f.mu.Unlock()
	defer func() {
		f.mu.Lock()
		p.reading = false
		f.mu.Unlock()
		if err != nil {
			if cause := context.Cause(ctx); cause != nil {
				err = cause
			}
		}
	}()

	stall := time.AfterFunc(openLimit, func() { stop(errStalled) })
	defer stall.Stop()
	rg, err := f.s.opt.Upstream.OpenFilm(ctx, f.src, f.ext, from)
	if err != nil {
		return 0, fmt.Errorf("film: opening: %w", err)
	}
	defer func() {
		if cerr := rg.Body.Close(); cerr != nil && err == nil {
			f.s.log.Debug("film: closing the provider's answer", "err", cerr)
		}
	}()
	if rg.Start > from {
		return 0, fmt.Errorf("film: asked for byte %d, got %d", from, rg.Start)
	}
	if err := f.accept(rg.Total, rg.File); err != nil {
		return 0, err
	}
	pos := rg.Start // a provider that ignores ranges starts over at zero
	if err := p.look(rg.Total, enoughAhead); err != nil {
		return 0, err
	}
	took := time.Since(began)
	f.mu.Lock()
	epoch, data := f.epoch, f.data
	p.latency = (p.latency*2 + took) / 3
	p.waiting, p.refused = "", nil
	p.pos = pos
	f.tell(true)
	f.mu.Unlock()

	buf := make([]byte, 256<<10)
	flushed, looked := time.Now(), pos
	for ctx.Err() == nil {
		if p.hold(ctx, stall, pos) {
			continue
		}
		if ctx.Err() != nil {
			break
		}
		stall.Reset(stallLimit)
		n, rerr := rg.Body.Read(buf)
		if n > 0 {
			if pos+int64(n) > rg.Total {
				return got, errors.New("film: more bytes than the file has")
			}
			if err := p.write(data, buf[:n], pos); err != nil {
				return got, err
			}
			pos += int64(n)
			got += int64(n)
			if !p.arrived(epoch, pos, int64(n)) {
				return got, nil
			}
			if pos-looked >= lookEvery {
				looked = pos
				if err := p.look(rg.Total, enoughAhead); err != nil {
					return got, err
				}
			}
		}
		if pos == rg.Total {
			return got, nil
		}
		if rerr != nil {
			if rerr == io.EOF {
				rerr = io.ErrUnexpectedEOF
			}
			return got, fmt.Errorf("film: reading from the provider: %w", rerr)
		}
		if p.priority < model.PriPerson && p.urgent() || p.brief && p.isLent() {
			return got, errRaised
		}
		if time.Since(flushed) > flushEvery {
			if err := f.flush(); err != nil {
				return got, err
			}
			flushed = time.Now()
		}
	}
	return got, ctx.Err()
}

// look makes room for the rest of the film, before it comes in and on the way: others write to
// the disk too. A queued film has to fit the budget and the disk. One that somebody watches may
// be larger than the budget, never than the disk: when there is no room for all of it, only what
// is watched next comes in, as long as nobody has that much of it ahead.
func (p *puller) look(total int64, ahead time.Duration) error {
	f := p.f
	f.mu.Lock()
	missing := total - f.have.sum()
	watched := len(f.readers) > 0
	brief := watched && f.queued.IsZero() && !slices.ContainsFunc(f.readers, func(r *Reader) bool { return !r.brief })
	f.mu.Unlock()
	if brief {
		if !f.s.roomForLittle() {
			return ErrNoRoom
		}
		return nil
	}
	budget, disk := f.s.room(f, missing, missing)
	all := disk && (budget || watched)
	if !all {
		if !watched {
			return ErrNoRoom
		}
		if _, disk = f.s.room(f, 0, lookEvery); !disk {
			return ErrNoRoom
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	p.tight = !all
	if p.tight && !f.wanted() && !p.shortOf(ahead) {
		return errEnough
	}
	return nil
}

// hold waits, with the read open, while a listen has not asked for what comes next: it is to fetch
// no more than it looks at. It says whether it waited; after spareIdle it gives the read up.
func (p *puller) hold(ctx context.Context, stall *time.Timer, pos int64) bool {
	f := p.f
	f.mu.Lock()
	// Far past what was last asked for, or far short of it: the reads have gone on in what is here
	// already, and going on from here would bring in all that lies between.
	p.holding = f.sparing() && !f.wanted() && (pos >= f.focus+spare || f.focus >= pos+spare)
	holding := p.holding
	f.mu.Unlock()
	if !holding {
		return false
	}
	stall.Stop()
	t := time.NewTimer(spareIdle)
	defer t.Stop()
	select {
	case <-p.wake:
	case <-ctx.Done():
	case <-t.C:
		p.stop(errEnough)
	}
	f.mu.Lock()
	p.holding = false
	f.mu.Unlock()
	return true
}

func (p *puller) write(d io.WriterAt, b []byte, at int64) error {
	_, err := d.WriteAt(b, at)
	if errors.Is(err, syscall.ENOSPC) && !p.listening() { // no film is deleted for a listen
		if _, ok := p.f.s.room(p.f, 0, int64(len(b))+1); ok {
			_, err = d.WriteAt(b, at)
		}
	}
	if errors.Is(err, syscall.ENOSPC) { // a quota, or somebody who filled it since the last look
		return ErrNoRoom
	}
	if err != nil {
		return fmt.Errorf("film: writing the house copy: %w", err)
	}
	return nil
}

func (p *puller) listening() bool {
	p.f.mu.Lock()
	defer p.f.mu.Unlock()
	return p.f.sparing()
}

// arrived records n new bytes ending at pos and says whether to read on from
// there.
func (p *puller) arrived(epoch int, pos, n int64) bool {
	f := p.f
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.epoch != epoch || f.gone {
		return false
	}
	f.have.add(pos-n, pos)
	p.pos = pos
	if p.first.IsZero() {
		p.first = time.Now()
	}
	p.speed.add(n, time.Now())
	f.wake(false)
	if f.wanted() {
		p.steer()
	} else if !p.near(pos, f.have.reach(pos)) {
		return false // the rest of this stretch is here already
	}
	f.tell(false)
	return true
}

// meter measures speed over the last few seconds.
type meter struct {
	at    time.Time
	bytes int64
	bps   float64
}

func (m *meter) start(now time.Time) { m.at, m.bytes = now, 0 }

func (m *meter) add(n int64, now time.Time) {
	m.bytes += n
	d := now.Sub(m.at)
	if d < 250*time.Millisecond {
		return
	}
	inst := float64(m.bytes) / d.Seconds()
	if m.bps == 0 {
		m.bps = inst
	} else {
		k := min(0.2+d.Seconds()/5, 1)
		m.bps += (inst - m.bps) * k
	}
	m.at, m.bytes = now, 0
}

func (m *meter) rate() int64 { return int64(m.bps) }
