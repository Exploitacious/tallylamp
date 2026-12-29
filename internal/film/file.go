package film

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// file is one film: its bytes on disk, who waits for more, and the puller that
// brings them.
type file struct {
	s    *Store
	src  model.SourceID
	ext  string
	base string // path without a suffix

	mu      sync.Mutex
	data    *os.File // open while someone reads or writes
	total   int64    // zero until the provider has said
	of      int      // which file the bytes are of, by model.Range.File
	have    extents
	synced  extents // the part of have known to be on the platter
	epoch   int     // grows when the content is thrown away
	waits   map[*wait]struct{}
	readers []*Reader
	focus   int64 // where the last viewer read: what is missing after it matters most
	used    time.Time
	queued  time.Time // when Fetch asked for it; zero when not
	look    bool      // here for a glance or a listen only: nothing of it is to stay, not even when the server is cut off
	turn    bool      // the queue's current pick
	pull    *puller
	failed  error // the provider said no for good; cleared by the next open
	gone    bool
	told    time.Time

	media mediaCache
}

// wait is one read waiting for bytes.
type wait struct {
	off, need int64 // the first missing byte, and the end of what it needs
	passive   bool  // takes what comes; the puller does not steer for it
	since     time.Time
	err       error         // set before done closes when there is nothing to wait for
	done      chan struct{} // closed when it is time to look again
}

// WaitError is a read that gave up. For says what it was waiting for: "line"
// (someone else has it), "provider" (it is not answering), "disk" (there is no
// room on it) or "bytes" (they come too slowly). Err is the last refusal, a *model.Busy when the line said no.
type WaitError struct {
	For string
	Err error
}

func (e *WaitError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%v: waiting for the %s: %v", ErrWait, e.For, e.Err)
	}
	return fmt.Sprintf("%v: waiting for the %s", ErrWait, e.For)
}

func (e *WaitError) Unwrap() []error { return []error{ErrWait, e.Err} }

func (f *file) complete() bool { return f.total > 0 && f.have.reach(0) == f.total }

func (f *file) missing() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return !f.complete()
}

func (f *file) status() model.FilmStatus {
	st := model.FilmStatus{Source: f.src, Have: f.have.sum(), Total: f.total, Complete: f.complete(), Queued: !f.queued.IsZero()}
	if !st.Complete {
		st.Parts = f.have.shares(f.total)
	}
	if errors.Is(f.failed, ErrNoRoom) {
		st.Waiting = "disk"
	}
	if p := f.pull; p != nil {
		st.Fetching, st.Short = p.held, p.tight
		if p.held {
			st.BytesSec = p.speed.rate()
			if st.BytesSec > 0 && f.total > 0 && !p.tight {
				st.ETA = time.Now().Add(time.Duration(float64(f.total-st.Have) / float64(st.BytesSec) * float64(time.Second))).Truncate(time.Second)
			}
		}
		if f.wanted() {
			st.Waiting = p.waiting
		}
	}
	return st
}

// tell reports a status change. Called with the lock held; urgent changes are
// always told, progress about once a second.
func (f *file) tell(urgent bool) {
	if f.s.opt.OnChange == nil || !urgent && time.Since(f.told) < time.Second {
		return
	}
	f.told = time.Now()
	f.s.opt.OnChange(f.status())
}

// tend starts or stops the puller to match who wants the film.
func (f *file) tend() {
	want := !f.gone && !f.complete() && f.failed == nil && (f.watched() || f.turn)
	switch {
	case want && f.pull == nil && f.s.ctx.Err() == nil:
		f.pull = newPuller(f)
		f.s.wg.Add(1)
		go f.pull.run()
	case want && f.pull != nil:
		f.pull.handOver()
	case !want && f.pull != nil:
		f.pull.cancel()
	}
}

// sparing says that only a listen holds the film, so that no more of it is brought in than is asked
// for. Called with the lock held.
func (f *file) sparing() bool {
	return len(f.readers) > 0 && !slices.ContainsFunc(f.readers, func(r *Reader) bool { return r.quit == nil })
}

// quitListening ends a listen: somebody else wants the film. Called with the lock held.
func (f *file) quitListening() {
	for _, r := range f.readers {
		if r.quit != nil {
			r.quit(ErrInUse)
		}
	}
}

// joined says whether a viewer is in front of it, and not only a glance or a listen. Called with
// the lock held.
func (f *file) joined() bool {
	return slices.ContainsFunc(f.readers, func(r *Reader) bool { return !r.brief && !r.away })
}

// watched says whether somebody is in front of it. Called with the lock held.
func (f *file) watched() bool {
	return slices.ContainsFunc(f.readers, func(r *Reader) bool { return !r.away })
}

// ensure opens the data file for reading and writing.
func (f *file) ensure() error {
	if f.data != nil || f.total == 0 {
		return nil
	}
	d, err := os.OpenFile(f.base+dataSuffix, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return fmt.Errorf("film: opening the house copy: %w", err)
	}
	if err := d.Truncate(f.total); err != nil { // sparse: takes no room yet
		return errors.Join(fmt.Errorf("film: sizing the house copy: %w", err), d.Close())
	}
	f.data = d
	return nil
}

func (f *file) closeData() {
	if f.data == nil {
		return
	}
	if err := f.data.Close(); err != nil {
		f.s.log.Warn("film: closing the house copy", "err", err)
	}
	f.data = nil
}

// idle closes the data file when nobody uses it.
func (f *file) idle() {
	if len(f.readers) == 0 && f.pull == nil {
		f.closeData()
		f.media.drop()
	}
}

// save writes the map, listing only what is safely on disk.
func (f *file) save() error {
	if f.gone {
		return nil
	}
	b, err := json.Marshal(meta{Source: f.src, Ext: f.ext, Total: f.total, Of: f.of, Have: f.synced, Used: f.used, Queued: f.queued, Look: f.look})
	if err != nil {
		return err
	}
	tmp := f.base + tempSuffix
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return fmt.Errorf("film: saving the map: %w", err)
	}
	if err := os.Rename(tmp, f.base+metaSuffix); err != nil {
		return fmt.Errorf("film: saving the map: %w", err)
	}
	return nil
}

// flush puts the bytes on disk, then the map that promises them. Called without
// the lock.
func (f *file) flush() error {
	f.mu.Lock()
	d, have, epoch := f.data, slices.Clone(f.have), f.epoch
	f.mu.Unlock()
	if d == nil {
		return nil
	}
	err := d.Sync()
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.gone { // deleted meanwhile
		return nil
	}
	if err != nil {
		return fmt.Errorf("film: writing the house copy: %w", err)
	}
	if f.epoch != epoch {
		return nil
	}
	f.synced = have
	return f.save()
}

// accept checks an answer from the provider against what is known. A different
// length means a different file, and so does another number of the file (of, model.Range.File): what is
// here is worthless.
func (f *file) accept(total int64, of int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if total <= 0 {
		return ErrLength
	}
	if f.total == total && (of <= 0 || of == f.of) {
		return f.ensure()
	}
	changed := f.total != 0
	if changed {
		f.closeData()
		if err := os.Remove(f.base + dataSuffix); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("film: discarding a changed file: %w", err)
		}
		f.have, f.synced, f.focus = nil, nil, 0
		f.epoch++
		f.media.drop()
	}
	f.total, f.of = total, of
	if err := f.ensure(); err != nil {
		return err
	}
	if err := f.save(); err != nil {
		return err
	}
	if changed {
		f.s.log.Warn("film: the provider's file changed, starting over", "source", f.src)
		f.failWaits(ErrChanged)
	} else {
		f.wake(true)
	}
	return nil
}

// wake lets waits look again: those whose bytes are here, or all of them.
func (f *file) wake(all bool) {
	for w := range f.waits {
		w.off = f.have.reach(w.off) // part of it may have come: it waits for the rest
		if all || w.off >= min(w.need, f.total) {
			close(w.done)
			delete(f.waits, w)
		}
	}
}

func (f *file) failWaits(err error) {
	for w := range f.waits {
		w.err = err
	}
	f.wake(true)
}

// wanted says whether anyone waits for bytes the puller should go and get.
func (f *file) wanted() bool {
	for w := range f.waits {
		if !w.passive {
			return true
		}
	}
	return false
}

// how says what a read does about missing bytes.
type how int

const (
	pullIt  how = iota // wait, and ask the puller to come here
	insist             // the same, without giving up
	passive            // wait, but let the puller go where viewers need it
	noWait             // fail with ErrNotHere
)

// read copies the bytes at off that are here into p, waiting until at least
// least of them are, or gone is closed. Past the end it returns io.EOF.
func (f *file) read(ctx context.Context, gone <-chan struct{}, epoch int, p []byte, least int, off int64, h how) (int, error) {
	var deadline <-chan time.Time
	for {
		w, n, err := f.tryRead(epoch, p, least, off, h)
		if w == nil {
			return n, err
		}
		if deadline == nil && h == pullIt {
			t := time.NewTimer(f.s.opt.Wait)
			defer t.Stop()
			deadline = t.C
		}
		select {
		case <-w.done:
			err = w.err
		case <-ctx.Done():
			err = context.Cause(ctx)
		case <-gone:
			err = ErrClosed
		case <-f.s.ctx.Done():
			err = ErrClosed
		case <-deadline:
			err = f.why()
		}
		if err != nil {
			f.mu.Lock()
			delete(f.waits, w)
			f.mu.Unlock()
			return 0, err
		}
	}
}

// tryRead reads what is here, or returns a registered wait.
func (f *file) tryRead(epoch int, p []byte, least int, off int64, h how) (*wait, int, error) {
	f.mu.Lock()
	switch {
	case f.gone:
		f.mu.Unlock()
		return nil, 0, ErrClosed
	case f.epoch != epoch:
		f.mu.Unlock()
		return nil, 0, ErrChanged
	case f.total > 0 && off >= f.total:
		f.mu.Unlock()
		return nil, 0, io.EOF
	}
	need := off + int64(max(least, 1))
	if f.total > 0 {
		need = min(need, f.total)
	}
	reach := f.have.reach(off)
	if reach >= need {
		d := f.data
		if h == pullIt || h == insist {
			f.focus = need
		}
		f.mu.Unlock()
		if d == nil {
			return nil, 0, ErrClosed
		}
		n, err := d.ReadAt(p[:min(int64(len(p)), reach-off)], off)
		if err == nil && n < least {
			err = io.EOF
		}
		if err != nil && err != io.EOF {
			err = fmt.Errorf("film: reading the house copy: %w", err)
		}
		return nil, n, err
	}
	defer f.mu.Unlock()
	if h == noWait {
		return nil, 0, ErrNotHere
	}
	if f.failed != nil {
		return nil, 0, f.failed
	}
	w := &wait{off: reach, need: need, passive: h == passive, since: time.Now(), done: make(chan struct{})}
	f.waits[w] = struct{}{}
	if f.pull != nil && !w.passive {
		f.pull.steer()
	}
	return w, 0, nil
}

// why explains a read that waited too long.
func (f *file) why() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.pull == nil || f.pull.waiting == "" {
		return &WaitError{For: "bytes"}
	}
	return &WaitError{For: f.pull.waiting, Err: f.pull.refused}
}
