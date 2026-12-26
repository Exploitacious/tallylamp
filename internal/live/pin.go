package live

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/Exploitacious/tallylamp/internal/media/ts"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// Pin keeps a stretch of a channel from being evicted: what is there already and
// whatever is recorded inside it later. It is how a recording works, whether it is
// decided on before, during or after the program.
type Pin struct {
	r        *Reel
	channel  string
	from, to time.Time
	only     *shelf     // set for a reader, which can show one shelf
	reader   *Reader    // and which one
	segs     []*segment // guarded by Reel.mu
}

// Pin protects a channel between two moments. Release it when done.
func (r *Reel) Pin(channel string, from, to time.Time) *Pin {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.pin(channel, from, to, nil)
}

// pin needs mu.
func (r *Reel) pin(channel string, from, to time.Time, only *shelf) *Pin {
	p := &Pin{r: r, channel: channel, from: from, to: to, only: only}
	r.pins[p] = struct{}{}
	for _, sh := range r.shelvesOf(channel) {
		for _, s := range sh.segs {
			p.offer(sh, s)
		}
	}
	return p
}

// shelvesOf lists the shelves of a channel, the live one first, then the archive's
// newest first. The caller holds mu.
func (r *Reel) shelvesOf(channel string) []*shelf {
	var out []*shelf
	for _, sh := range r.shelves {
		if sh.channel == channel {
			out = append(out, sh)
		}
	}
	slices.SortFunc(out, func(a, b *shelf) int {
		if (a.past == 0) != (b.past == 0) {
			return cmp.Compare(min(a.past, 1), min(b.past, 1))
		}
		return cmp.Compare(b.past, a.past)
	})
	return out
}

// take protects one segment. The caller holds mu.
func (p *Pin) take(s *segment) {
	s.pins++
	p.segs = append(p.segs, s)
}

// offer takes a segment that falls into the stretch. The caller holds mu.
func (p *Pin) offer(sh *shelf, s *segment) {
	if sh.channel == p.channel && (p.only == nil || p.only == sh) && s.to().After(p.from) && s.from().Before(p.to) {
		if s.key == ts.NotKey && !slices.ContainsFunc(p.segs, func(o *segment) bool { return o.home == sh }) {
			for _, b := range sh.group(s) {
				p.take(b) // a recording has to start with a picture
			}
		}
		p.take(s)
	}
}

// Extend moves the end, for a program that runs long. What was recorded past the
// old end and is still there is taken in.
func (p *Pin) Extend(to time.Time) {
	p.r.mu.Lock()
	defer p.r.mu.Unlock()
	if !to.After(p.to) {
		return
	}
	p.to = to
	have := map[*segment]bool{}
	for _, s := range p.segs {
		have[s] = true
	}
	for _, sh := range p.r.shelvesOf(p.channel) {
		for _, s := range sh.segs {
			if !have[s] {
				p.offer(sh, s)
			}
		}
	}
}

// Have lists what is protected as continuous time, newest first, and its size.
func (p *Pin) Have() ([]model.Stretch, int64) {
	p.r.mu.Lock()
	defer p.r.mu.Unlock()
	segs := inOrder(p.segs)
	var n int64
	for _, s := range segs {
		n += s.bytes
	}
	return stretches(segs), n
}

// inOrder sorts segments that may come from several shelves by when they were on
// air, and leaves out what is there twice.
func inOrder(segs []*segment) []*segment {
	have := map[*segment]bool{}
	for _, s := range segs {
		have[s] = true
	}
	segs = slices.Clone(segs)
	slices.SortStableFunc(segs, func(a, b *segment) int { return cmp.Compare(a.wall, b.wall) })
	out := segs[:0]
	for _, s := range segs {
		if n := len(out); n > 0 && s.home != out[n-1].home {
			if on := out[n-1]; on.home.goesOn(on, have) {
				continue // one shelf is good as long as it goes on: pieces of two of them do not meet
			}
			if last := out[n-1].to(); !s.to().After(last.Add(joint)) || s.from().Add(ticks(s.dur)/2).Before(last) {
				continue // most of it is covered by the other shelf
			}
		}
		out = append(out, s)
	}
	return out
}

// goesOn says whether what follows a segment without a break is there too.
func (sh *shelf) goesOn(s *segment, have map[*segment]bool) bool {
	next := sh.find(s.n + 1)
	return next != nil && have[next] && next.disc == s.disc
}

// joint is how close two pieces have to be to count as touching.
const joint = 300 * time.Millisecond

// Release gives the segments back to the reel, which evicts them in their turn.
// Calling it again does nothing.
func (p *Pin) Release() {
	p.r.mu.Lock()
	defer p.r.mu.Unlock()
	for _, s := range p.segs {
		s.pins--
	}
	p.segs = nil
	delete(p.r.pins, p)
}

// Export puts what is protected so far into dir, which must not exist yet, as a
// recording that no longer depends on the reel. On one filesystem this is a hard
// link for each segment: instant, and no extra space while the reel still has it.
// Either all of it is there under that name or none.
func (p *Pin) Export(ctx context.Context, dir string) error {
	p.r.mu.Lock()
	segs := inOrder(p.segs)
	p.r.mu.Unlock()
	if len(segs) == 0 {
		return errors.New("live: nothing was recorded in that time")
	}
	if _, err := os.Lstat(dir); err == nil {
		return fmt.Errorf("live: keeping a recording: %w", os.ErrExist)
	}
	part := dir + ".part"
	if err := os.RemoveAll(part); err != nil {
		return fmt.Errorf("live: clearing an unfinished recording: %w", err)
	}
	if err := os.MkdirAll(part, 0o755); err != nil {
		return fmt.Errorf("live: making a recording directory: %w", err)
	}
	err := func() error {
		out := &shelf{dir: part, channel: p.channel}
		kept := make([]*segment, len(segs))
		breaks := numberBreaks(segs)
		for i, s := range segs {
			if err := ctx.Err(); err != nil {
				return err
			}
			k := &segment{home: out, n: int64(i), disc: breaks[i], wall: s.wall, dur: s.dur, lead: s.lead, bytes: s.bytes, key: s.key, quality: s.quality,
				in: s.in, start: s.start, heard: s.heard, mixed: s.mixed, final: s.final}
			if err := linkOrCopy(s.path(), k.path()); err != nil {
				return fmt.Errorf("live: keeping a segment: %w", err)
			}
			kept[i] = k
		}
		if err := out.rewrite(kept, int64(len(kept)), breaks[len(breaks)-1]); err != nil {
			return fmt.Errorf("live: %w", err)
		}
		if err := os.Rename(part, dir); err != nil {
			return fmt.Errorf("live: finishing a recording: %w", err)
		}
		return nil
	}()
	if err != nil {
		return errors.Join(err, os.RemoveAll(part))
	}
	return nil
}

// numberBreaks numbers the breaks of a list that may leave segments out: a
// missing segment is a break like any other.
func numberBreaks(segs []*segment) []int64 {
	out := make([]int64, len(segs))
	for i := 1; i < len(segs); i++ {
		out[i] = out[i-1]
		if segs[i].home != segs[i-1].home || segs[i].disc != segs[i-1].disc || segs[i].n != segs[i-1].n+1 {
			out[i]++
		}
	}
	return out
}

func linkOrCopy(from, to string) error {
	if os.Link(from, to) == nil {
		return nil
	}
	// Another filesystem, or one without links.
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}

// Kept describes a recording made by Export.
type Kept struct {
	Channel   string
	Stretches []model.Stretch // newest first; more than one means something is missing in between
	Bytes     int64
	Quality   model.Quality
}

// ReadKept looks into a recording.
func ReadKept(dir string) (Kept, error) {
	sh, err := loadShelf(filepath.Clean(dir), false)
	if err != nil {
		return Kept{}, fmt.Errorf("live: %w", err)
	}
	k := Kept{Channel: sh.channel, Stretches: stretches(sh.segs)}
	for _, s := range sh.segs {
		k.Bytes += s.bytes
		if s.quality != nil {
			k.Quality = *s.quality
		}
	}
	return k, nil
}

// OpenKept returns a reader for a recording made by Export.
func (r *Reel) OpenKept(dir string) (*Reader, error) {
	dir = filepath.Clean(dir)
	sh, err := loadShelf(dir, false)
	if err != nil {
		return nil, fmt.Errorf("live: %w", err)
	}
	if len(sh.segs) == 0 {
		return nil, fmt.Errorf("%w: the recording is empty", ErrNotHere)
	}
	sh.name = shelfName("kept " + dir) // its small copies need a place of their own
	r.mu.Lock()
	defer r.mu.Unlock()
	if have := r.kept[dir]; have != nil {
		sh = have // two people watching share the small copies
	} else {
		r.kept[dir] = sh
	}
	sh.readers++
	return &Reader{r: r, sh: sh, kept: true, born: math.MaxInt64}, nil
}

// Past returns a reader for a stretch of a channel that is on the disk, from its
// first moment. If the channel is on and to is still ahead, the playlist grows
// until then: watching a recording from the start while it is being made. The
// stretch cannot be evicted while the reader is open.
func (r *Reel) Past(channel string, from, to time.Time) (*Reader, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil, ErrClosed
	}
	sh := r.holding(channel, from, to)
	in := r.onAir
	if in == nil || in.state != running || in.channel != channel || !to.After(r.cfg.now()) || sh != nil && sh != in.sh {
		in = nil
	}
	switch {
	case in != nil:
		rd := r.attach(in)
		rd.pin = r.pin(channel, from, to, in.sh)
		return rd, nil
	case sh == nil:
		return nil, ErrNotHere
	}
	sh.readers++
	return &Reader{r: r, sh: sh, pin: r.pin(channel, from, to, sh), born: math.MaxInt64}, nil
}

// holding finds the shelf to show a stretch from: the one that has its beginning,
// else the one that has something of it soonest. The caller holds mu.
func (r *Reel) holding(channel string, from, to time.Time) *shelf {
	var best *shelf
	var at time.Time
	for _, sh := range r.shelvesOf(channel) {
		for _, s := range sh.segs {
			if !s.to().After(from) || !s.from().Before(to) {
				continue
			}
			if best == nil || s.from().Before(at) && at.After(from) {
				best, at = sh, s.from()
			}
			break // the first one is the earliest
		}
	}
	return best
}
