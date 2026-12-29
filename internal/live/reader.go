package live

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/media/hls"
	"github.com/Exploitacious/tallylamp/internal/media/ts"
	"github.com/Exploitacious/tallylamp/internal/model"
)

const (
	// target is the target duration we announce unless a channel's own keyframes
	// are further apart. Segments end at the keyframe nearest to four seconds, so
	// this holds for keyframes up to six seconds apart.
	target = 6
	// firstWait bounds the wait for the first segment. The ingest gives up
	// earlier than that and says why; this is for when even that fails.
	firstWait = 45 * time.Second
	// nativeStart is how many segments the first playlist has for a browser's own
	// HLS player. Chrome's gives up for good on a shorter one, and Apple's is
	// written for playlists that hold a few.
	nativeStart = 3
	// nextWait bounds how long a playlist request may ask us to hold it for the
	// next segment. Players give up at ten seconds.
	nextWait = 8 * time.Second
)

// Reader is one screen's view of a channel: live with everything behind it, or a
// stretch of the past. It implements model.LiveReader and model.LiveScreen.
type Reader struct {
	r    *Reel
	sh   *shelf
	in   *ingest // nil when nothing more will come
	pin  *Pin    // set when the reader shows a stretch rather than the channel
	kept bool    // a recording outside the reel

	// Guarded by Reel.mu.
	closed bool
	lo, hi time.Time // what it was kept to (Within): zero for no bound
	born   int64     // the number of the first segment that was finished after it came
	native bool      // played by the browser itself rather than by hls.js
	target int       // never goes down: a player may rely on what it was told
	open   bool      // a segment that does not decode alone was listed
	at     int64     // the latest moment that was asked for, unix microseconds
	from   *segment  // where this screen will begin, while the picture for that is being made

	begins *segment      // where it is expected to begin, before it has asked for anything
	asks   *segment      // the last one that was asked for
	due    time.Time     // when it had or will have nothing left to play before that one
	fed    *segment      // the last one it was given
	dry    time.Time     // when it will have played that
	gone   chan struct{} // closed with it

	only    uint16           // the sound track it asked for alone, 0 for all of them
	choices map[choice]track // what it gets then

	ask   copies.Ask
	asked bool            // For was called; without it everything goes out as it is
	ways  map[*inside]way // decided so far
	mp4   bool            // everything goes out in fragments
	begun bool            // the first playlist was sent

	heading chan struct{}      // held by whoever makes one of those below
	heads   map[int64]*opening // by stretch
}

// reader adds a screen to a shelf. The caller holds mu and says what it plays of it.
func (r *Reel) reader(sh *shelf) *Reader {
	rd := &Reader{r: r, sh: sh, born: math.MaxInt64, gone: make(chan struct{}), heading: make(chan struct{}, 1)}
	sh.on = append(sh.on, rd)
	return rd
}

var (
	_ model.LiveReader = (*Reader)(nil)
	_ model.LiveScreen = (*Reader)(nil)
)

// Playlist implements model.LiveReader.
func (rd *Reader) Playlist(ctx context.Context, w io.Writer) error {
	return rd.PlaylistFor(ctx, w, -1, false)
}

// PlaylistFor implements model.LiveScreen.
func (rd *Reader) PlaylistFor(ctx context.Context, w io.Writer, msn int64, skip bool) error {
	return rd.PlaylistWith(ctx, w, 0, msn, skip)
}

// PlaylistWith implements model.LiveScreen.
func (rd *Reader) PlaylistWith(ctx context.Context, w io.Writer, sound int, msn int64, skip bool) error {
	long := firstWait
	if msn >= 0 {
		long = nextWait
	}
	by := time.Now().Add(long)
	timer := time.NewTimer(long)
	defer timer.Stop()
	soon := time.NewTicker(exactLook / 5)
	defer soon.Stop()
	late, asked := false, false
	for {
		r := rd.r
		r.mu.Lock()
		rd.only = uint16(sound)
		segs, ended := rd.list()
		if rd.closed {
			if !asked || len(segs) == 0 {
				r.mu.Unlock()
				return ErrClosed
			}
			// The screen was stopped while its request waited here for what comes next. Nothing does,
			// which is no error: it gets the end of the list.
			ended = true
		}
		asked = true
		seq, last := rd.numbers(segs)
		started := rd.in == nil || rd.in.first >= 0 && (!rd.native || rd.in.last-rd.in.first+1 >= nativeStart) ||
			rd.pin != nil && (!rd.native || len(segs) >= nativeStart)
		// A request for something further ahead than the next segment is a mistake
		// and is answered as it stands.
		if len(segs) > 0 && started && (late || ended || msn <= last || msn > last+2) {
			at := rd.next(segs, ended, msn)
			how, err := rd.way(segs[at])
			if err != nil {
				r.mu.Unlock()
				return err
			}
			ready := true
			if !rd.closed {
				if rd.asks == nil {
					rd.begins = segs[at]
				}
				if rd.due.IsZero() {
					rd.due = r.cfg.now()
				}
				if _, near := rd.reaches(segs[at], 0); near {
					r.prepare(rd.sh, segs[at], how) // before it is asked for
				}
				if !rd.begun {
					// The first answer means that there is a picture, so it waits for this one too.
					var s *segment
					var made *wait
					rd.from = segs[at] // the edge moves on meanwhile, and quickly at first
					if s, made, ready = rd.unready(segs[at:]); made != nil {
						r.mu.Unlock()
						if err := rd.first(ctx, s, made, by); err != nil {
							return err
						}
						continue
					}
				}
			}
			if ready || ended || late {
				p := rd.describe(segs, seq, ended)
				p.Delta = skip
				if at := p.At; sound > 0 && rd.ask.Caps.TS { // everybody else has one anyway
					p.At = func(i int) hls.Segment {
						one := at(i)
						one.Name = strings.TrimSuffix(one.Name, inStream) + "-" + strconv.Itoa(sound) + inStream
						return one
					}
				}
				rd.begun, rd.from = true, nil
				r.mu.Unlock()
				if _, err := w.Write(p.AppendTo(nil)); err != nil {
					return fmt.Errorf("live: sending a playlist: %w", err)
				}
				return nil
			}
		} else if ended || late {
			err := ErrNoPicture
			if rd.in != nil && rd.in.err != nil {
				err = rd.in.err
			}
			r.mu.Unlock()
			return err
		}
		changed := r.changed
		r.mu.Unlock()
		select {
		case <-changed:
		case <-soon.C:
			rd.settle()
		case <-timer.C:
			late = true
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// inHand is how much of a channel whose picture is made for a screen there is before the screen is told. The
// first pieces are over sooner than the next one is made, and it would stand still right after it began.
const inHand = 9 * second / 10

// unready is the first of the segments a player begins with whose picture is still being made, and what it waits for.
// ready is false when not enough of them have come in yet. The caller holds mu.
func (rd *Reader) unready(segs []*segment) (_ *segment, made *wait, ready bool) {
	left := int64(inHand)
	for _, s := range segs {
		w, err := rd.way(s)
		if err != nil {
			return nil, nil, true // it is told when it asks for that one
		}
		picture, _ := rd.r.prepare(rd.sh, s, w)
		if picture == nil {
			return nil, nil, true
		}
		if rd.asks = s; !picture.finished() {
			return s, rd.waitFor(picture), false
		}
		if left -= s.dur; left <= 0 {
			rd.prepareAfter(s)
			return nil, nil, true
		}
	}
	return nil, nil, false
}

// first waits for a picture that has to be made before this screen can begin. That it takes long says something about
// this machine only from when its turn has come; until then it stands in line behind others, though not after by.
func (rd *Reader) first(ctx context.Context, s *segment, w *wait, by time.Time) error {
	turn, over := context.WithDeadlineCause(ctx, by, ErrBehind)
	defer over()
	select {
	case <-w.q.placed:
		over()
		turn, over = context.WithTimeoutCause(ctx, smallWait, errTooSlow)
		defer over()
	case <-w.q.ready:
	case <-w.rd.gone:
	case <-turn.Done():
	}
	err := w.until(turn)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	rd.r.mu.Lock()
	defer rd.r.mu.Unlock()
	if errors.Is(err, errDropped) { // it is made anew, smaller
		return nil
	}
	if errors.Is(err, errTooSlow) && s.in != nil {
		if rd.r.giveUp(s.in) {
			rd.r.remake(rd.sh, s.in)
		}
		rd.ways, rd.mp4 = nil, false // nothing has been sent yet
		_, err = rd.way(s)           // there may be another, or it says why not
		return err
	}
	rd.begun = rd.begun || err != nil // the next request does not wait for it again
	return err
}

// errTooSlow: a conversion had its turn, and took longer than somebody waits for a first picture.
var errTooSlow = errors.New("live: this machine takes too long to convert it")

// Within keeps a reader to what begins from from on and before to, for somebody who may not have the rest: nothing
// else is listed, and none of it is handed out by its number either. A zero time is no bound.
func (rd *Reader) Within(from, to time.Time) {
	rd.r.mu.Lock()
	defer rd.r.mu.Unlock()
	rd.lo, rd.hi = from, to
}

// outside reports whether a segment is one that Within leaves out. The caller holds mu.
func (rd *Reader) outside(s *segment) bool {
	return !rd.lo.IsZero() && s.from().Before(rd.lo) || !rd.hi.IsZero() && !s.from().Before(rd.hi)
}

// list returns what this reader may play and whether that is all there will be.
// The caller holds mu; the slice stays valid without it.
func (rd *Reader) list() (segs []*segment, ended bool) {
	segs, ended = rd.all()
	// Segments are in the order of their time, so what is left is one piece of the list.
	for len(segs) > 0 && rd.outside(segs[0]) {
		segs = segs[1:]
	}
	for len(segs) > 0 && rd.outside(segs[len(segs)-1]) {
		segs = segs[:len(segs)-1]
	}
	return segs, ended
}

// all is list before Within. The caller holds mu.
func (rd *Reader) all() (segs []*segment, ended bool) {
	switch {
	case rd.kept:
		return rd.sh.segs, true
	case rd.pin != nil:
		segs = rd.pin.segs[:len(rd.pin.segs):len(rd.pin.segs)]
		ended = rd.in == nil || rd.in.state == over
		if n := len(segs); n > 0 && !segs[n-1].to().Before(rd.pin.to) {
			ended = true
		}
		return segs, ended
	}
	last := int64(math.MaxInt64)
	if ended = rd.in.state == over; ended {
		last = rd.in.last
	}
	return rd.sh.tail(last, rd.r.cfg.now().Add(-rd.r.cfg.Hours)), ended
}

// numbers returns the media sequence numbers of the first and last segment. The
// live window uses the numbers of the files, which never change. A stretch may
// leave some out, so it counts from zero.
func (rd *Reader) numbers(segs []*segment) (first, last int64) {
	if len(segs) == 0 {
		return 0, -1
	}
	if rd.pin != nil || rd.kept {
		return 0, int64(len(segs)) - 1
	}
	return segs[0].n, segs[len(segs)-1].n
}

// describe says how to write the playlist. The caller holds mu.
func (rd *Reader) describe(segs []*segment, seq int64, ended bool) hls.Playlist {
	longest := int64(0)
	for _, s := range segs {
		longest = max(longest, s.dur)
		w, _ := rd.way(s) // the one that matters has been asked for before
		// A converted picture always starts clean, whatever it was made from.
		rd.open = rd.open || s.key != ts.ClosedKey && w.rung == nil
	}
	rd.target = max(rd.target, hls.Target(ticks(longest)))
	if !ended {
		rd.target = max(rd.target, target)
	}
	p := hls.Playlist{
		Seq: seq, Target: rd.target, Count: len(segs), Ended: ended, Block: true,
		Independent: !rd.open,
	}
	disc := func(i int) int64 { return segs[i].disc }
	switch {
	case rd.pin == nil && !rd.kept:
		if !ended {
			p.Start = -rd.behind(segs)
		}
	case ended:
		p.Kind, p.FromStart = hls.VOD, true
	default:
		p.Kind, p.FromStart = hls.Event, true
	}
	if rd.pin != nil {
		if len(segs) > 0 {
			// The moment that was asked for is somewhere in the first segment.
			p.Start = max(0, rd.pin.from.Sub(segs[0].from()).Seconds())
		}
		breaks := numberBreaks(segs)
		disc = func(i int) int64 { return breaks[i] }
	}
	p.At = func(i int) hls.Segment {
		s := segs[i]
		out := hls.Segment{Name: s.file(), Duration: ticks(s.dur), Wall: s.from(), Disc: disc(i)}
		if rd.mp4 && s.in != nil {
			out.Name, out.Map = strconv.FormatInt(s.n, 10)+inFragment, openingName(s.disc)
		}
		return out
	}
	return p
}

// behind is how far from the edge a player should begin, in seconds: two target
// durations, but never before this ingest. The window may reach back to a
// recording from hours ago, and without this a player that likes to start three
// segments from the end would begin in it.
func (rd *Reader) behind(segs []*segment) float64 {
	var have int64
	far := float64(2 * max(rd.target, target)) // it may be asked before anything was described
	for i := len(segs) - 1; i >= 0 && segs[i].n >= rd.in.first; i-- {
		have += segs[i].dur
		if rd.from != nil && segs[0].n <= rd.from.n {
			if segs[i] == rd.from {
				break
			}
			continue
		}
		if ticks(have).Seconds() >= far && segs[i].key != ts.NotKey {
			break
		}
	}
	// A hair inside the segment, so that rounding cannot land in the one before.
	return ticks(have).Seconds() - 0.01
}

// next guesses which segment a player asks for after reading a playlist: the one
// to begin with after its first, the newest after that. The caller holds mu.
func (rd *Reader) next(segs []*segment, ended bool, msn int64) int {
	switch {
	case msn >= 0:
		return len(segs) - 1
	case ended || rd.pin != nil || rd.kept:
		return 0
	}
	at, left := len(segs)-1, rd.behind(segs)
	for at > 0 && left > ticks(segs[at].dur).Seconds() {
		left -= ticks(segs[at].dur).Seconds()
		at--
	}
	return at
}

// Behind is where a player should begin, in seconds from the live edge, as the
// playlist says it. It is 0 when nothing is there yet or nothing more will come.
func (rd *Reader) Behind() float64 {
	rd.r.mu.Lock()
	defer rd.r.mu.Unlock()
	segs, ended := rd.list()
	if ended || rd.pin != nil || len(segs) == 0 || rd.in.first < 0 {
		return 0
	}
	rd.describe(segs, 0, ended)
	return rd.behind(segs)
}

// Segment implements model.LiveReader. The name is checked against the shelf and
// never used as a path. A segment that goes out as it lies on the disk is a file, the rest is put
// together here.
func (rd *Reader) Segment(ctx context.Context, name string) (io.ReadSeekCloser, error) {
	n, only, kind := parseName(name)
	if kind == "" {
		return nil, fmt.Errorf("live: no such segment: %w", fs.ErrNotExist)
	}
	r := rd.r
	r.mu.Lock()
	if rd.closed {
		r.mu.Unlock()
		return nil, ErrClosed
	}
	var s *segment
	if kind == opens {
		s = rd.beginning(n)
	} else {
		if s = rd.sh.find(n); s != nil && rd.outside(s) {
			s = nil
		}
	}
	if s == nil {
		r.mu.Unlock()
		return nil, fmt.Errorf("live: no such segment: %w", fs.ErrNotExist)
	}
	s.refs++
	rd.sh.used = r.cfg.now()
	if kind != opens {
		rd.went(s)
	}
	r.mu.Unlock()
	release := func() {
		r.mu.Lock()
		s.refs--
		r.mu.Unlock()
	}
	ctx, over := context.WithTimeoutCause(ctx, smallWait, ErrBehind) // for all it may have to wait for together
	defer over()
	for {
		f, err := rd.send(ctx, s, only, kind, release)
		if errors.Is(err, errDropped) && ctx.Err() == nil {
			continue // it is made anew, smaller
		}
		if _, file := f.(*openSegment); !file {
			release()
		}
		if err != nil {
			return nil, err
		}
		if kind != opens {
			r.mu.Lock()
			rd.gave(s)
			r.mu.Unlock()
		}
		return f, nil
	}
}

// send is one try to give a screen a segment, or the beginning of a stretch. A file calls release when it is closed.
func (rd *Reader) send(ctx context.Context, s *segment, only uint16, kind string, release func()) (io.ReadSeekCloser, error) {
	if kind == opens {
		o, err := rd.openingFor(ctx, s)
		if err != nil {
			return nil, err
		}
		return served{bytes.NewReader(o.data)}, nil
	}
	r := rd.r
	r.mu.Lock()
	if rd.closed { // since the request came: what is begun now, nobody would stop
		r.mu.Unlock()
		return nil, ErrClosed
	}
	rd.only = only
	w, err := rd.way(s)
	if err != nil {
		r.mu.Unlock()
		return nil, err
	}
	picture, sound := r.prepare(rd.sh, s, w)
	p := parts{s: s, picture: s.path(), all: w.all, only: w.only, since: ts.NoTime}
	rd.turns(&p, w)
	if p.after != nil {
		p.after.refs++
		defer func() {
			r.mu.Lock()
			p.after.refs--
			r.mu.Unlock()
		}()
	}
	if picture == nil || picture.finished() {
		rd.prepareAfter(s)
	}
	if w.file(s) && sound == nil {
		r.mu.Unlock()
		f, err := os.Open(s.path())
		if err != nil {
			return nil, fmt.Errorf("live: opening a segment: %w", err)
		}
		return &openSegment{File: f, release: release}, nil
	}
	image, tone := rd.waitFor(picture), rd.waitFor(sound)
	r.mu.Unlock()
	defer image.leave()
	defer tone.leave()
	b, err := rd.put(ctx, p, w, image, tone)
	if err != nil {
		return nil, err
	}
	return served{bytes.NewReader(b)}, nil
}

// turns finds out where the track that this screen chose and the main sound took turns last. The caller holds mu.
func (rd *Reader) turns(p *parts, w way) {
	if w.only.PID == p.s.mainSound().PID {
		return
	}
	for n := p.s.n - 1; ; n-- {
		b := rd.sh.find(n)
		if b == nil || b.disc != p.s.disc || p.s.start-b.start > sameTimeline { // nothing comes later than that
			return
		}
		before, err := rd.way(b)
		if err == nil && before.voice != nil {
			if w.voice == nil || n < p.s.n-1 {
				_, end := b.frames(nil, *before.voice)
				p.since = int64(float64(end) * before.voice.frame())
			}
			return
		}
		if w.voice != nil && n == p.s.n-1 {
			p.after = b
		}
	}
}

// put waits for what a segment is made from and puts it together.
func (rd *Reader) put(ctx context.Context, p parts, w way, picture, sound *wait) ([]byte, error) {
	s := p.s
	if picture != nil {
		if err := picture.until(ctx); err != nil {
			return nil, err
		}
		p.picture = picture.q.path
		rd.r.mu.Lock()
		if !rd.closed && rd.asks == s { // not before: this one has the machine for itself as long as somebody waits for it
			rd.prepareAfter(s)
		}
		rd.r.mu.Unlock()
	} else if w.rung != nil && w.rung.height == 0 {
		p.picture = ""
	}
	if sound != nil {
		err := sound.until(ctx)
		if err != nil && (w.voice != nil || ctx.Err() != nil) {
			return nil, err
		}
		if err == nil { // one that could not be mended is tried as it is
			p.sung = sound.q.sung
		}
	}
	if !w.mp4 {
		if p.sung == nil && w.file(s) {
			return os.ReadFile(p.picture)
		}
		return p.stream()
	}
	r := rd.r
	r.mu.Lock()
	first := rd.beginning(s.disc)
	if first != nil {
		first.refs++
	}
	r.mu.Unlock()
	if first == nil {
		return nil, fmt.Errorf("live: nothing begins this stretch: %w", fs.ErrNotExist)
	}
	o, err := rd.openingFor(ctx, first)
	r.mu.Lock()
	first.refs--
	r.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return p.fragment(o)
}

// Names of what a playlist lists: a segment by its number, or for fragments of MP4 the beginning they
// share by the number of their stretch.
const (
	inStream   = ".ts"
	inFragment = ".m4s"
	opens      = ".mp4"
)

func openingName(disc int64) string { return "i" + strconv.FormatInt(disc, 10) + opens }

// parseName reads such a name. only is the sound track that is wanted alone, 0 for all there are.
func parseName(name string) (n int64, only uint16, kind string) {
	for _, k := range []string{inStream, inFragment, opens} {
		num, ok := strings.CutSuffix(name, k)
		if !ok {
			continue
		}
		if k == opens {
			if num, ok = strings.CutPrefix(num, "i"); !ok {
				return 0, 0, ""
			}
		}
		if front, pid, ok := strings.Cut(num, "-"); ok && k == inStream {
			v, err := strconv.ParseUint(pid, 10, 13)
			if err != nil {
				return 0, 0, ""
			}
			num, only = front, uint16(v)
		}
		if n, err := strconv.ParseInt(num, 10, 64); err == nil && n >= 0 {
			return n, only, k
		}
	}
	return 0, 0, ""
}

// beginning is the first segment there still is of a stretch that a decoder can start with. The caller
// holds mu.
func (rd *Reader) beginning(disc int64) *segment {
	i, _ := slices.BinarySearchFunc(rd.sh.segs, disc, func(s *segment, d int64) int { return cmp.Compare(s.disc, d) })
	for ; i < len(rd.sh.segs) && rd.sh.segs[i].disc == disc; i++ {
		if rd.sh.segs[i].key != ts.NotKey {
			return rd.sh.segs[i]
		}
	}
	for _, s := range rd.sh.retired {
		if s.disc == disc && s.key != ts.NotKey {
			return s
		}
	}
	return nil
}

// voicedWait bounds how long the beginning of a stretch waits for its sound.
const voicedWait = 3 * time.Second

// voiced finds the segment that says what sound a stretch has, which is s itself unless it is a moment
// without any: a sender that is far ahead with its sound sends that of the first pictures before
// anybody listens. A player is told only once what to expect, so this waits for the next. The caller
// gives back what it gets. nil when there is no sound.
func (rd *Reader) voiced(ctx context.Context, s *segment, w way) (*segment, way) {
	r := rd.r
	timer := time.NewTimer(voicedWait)
	defer timer.Stop()
	for {
		r.mu.Lock()
		silent := 0
		for i := range rd.sh.segs {
			x := rd.sh.segs[i]
			if x.disc != s.disc || x.n < s.n || x.in == nil {
				continue
			}
			if x.heard[1] == 0 && x != s {
				silent++
			}
			if x.heard[1] == 0 || x.in.Sound == "" {
				continue
			}
			if x != s {
				if way, err := rd.way(x); err == nil {
					w = way
				}
			}
			x.refs++
			r.mu.Unlock()
			return x, w
		}
		changed := r.changed
		done := silent > 1 || rd.closed || rd.sh.disc > s.disc || s.final
		r.mu.Unlock()
		if done {
			return nil, w
		}
		select {
		case <-changed:
		case <-timer.C:
			return nil, w
		case <-ctx.Done():
			return nil, w
		}
	}
}

// openingFor makes the beginning of the stretch that s begins, once for this screen.
func (rd *Reader) openingFor(ctx context.Context, s *segment) (*opening, error) {
	select {
	case rd.heading <- struct{}{}:
		defer func() { <-rd.heading }()
	case <-ctx.Done():
		return nil, context.Cause(ctx)
	}
	if o := rd.heads[s.disc]; o != nil {
		return o, nil
	}
	if s.in == nil {
		return nil, fmt.Errorf("live: an old segment has no fragments: %w", fs.ErrNotExist)
	}
	r := rd.r
	r.mu.Lock()
	if rd.closed {
		r.mu.Unlock()
		return nil, ErrClosed
	}
	w, err := rd.way(s)
	var made *wait
	if err == nil {
		picture, _ := r.prepare(rd.sh, s, w)
		made = rd.waitFor(picture)
	}
	r.mu.Unlock()
	if err != nil {
		return nil, err
	}
	picture := s.path()
	if made != nil {
		if err := made.until(ctx); err != nil {
			return nil, err
		}
		picture = made.q.path
	}
	sound := s
	if s.heard[1] == 0 {
		sound, w = rd.voiced(ctx, s, w)
		if ctx.Err() != nil {
			return nil, context.Cause(ctx)
		}
		if sound != nil {
			defer func() {
				rd.r.mu.Lock()
				sound.refs--
				rd.r.mu.Unlock()
			}()
		}
	}
	o, err := openingOf(s, picture, sound, w.voice)
	if err != nil {
		return nil, err
	}
	if rd.heads == nil {
		rd.heads = map[int64]*opening{}
	}
	rd.heads[s.disc] = o
	return o, nil
}

// openSegment is a file that keeps its segment from being evicted until closed.
type openSegment struct {
	*os.File
	release func()
}

func (o *openSegment) Close() error {
	err := o.File.Close()
	if o.release != nil {
		o.release()
		o.release = nil
	}
	return err
}

// ---- the way to this screen ----

// For says what the screen can do and what its person wants. Call it before the first playlist: what the
// screen gets is decided when the first segment shows what comes in.
func (rd *Reader) For(a copies.Ask) {
	rd.r.mu.Lock()
	defer rd.r.mu.Unlock()
	rd.ask, rd.asked, rd.ways, rd.choices, rd.native = a, true, nil, nil, a.Caps.NativeHLS
	if rd.in != nil {
		rd.in.gather()
	}
}

// choice is a stretch and the sound track that was asked for in it.
type choice struct {
	disc int64
	pid  uint16
}

// chosen is the sound track that this screen gets all through a stretch when it asked for one alone. A player sets up its
// decoders once, for a PID and a format, and to do it again it needs a key picture. So where the station does not send the
// track, nothing may change for the player: the main sound stands in on the same PID and in the same format (track.voice),
// from the very next segment on, and the list has no break. What that is, is settled when the stretch is first looked
// at, by what is known of the track then: a table may name it for one program and not for the next, and only its sound says
// what it is like. The main sound is chosen where the source has never named the PID, and for a screen that gets that
// alone (way.all). The caller holds mu.
func (rd *Reader) chosen(s *segment, all bool) track {
	key := choice{s.disc, rd.only}
	if t, ok := rd.choices[key]; ok {
		return t
	}
	t, named := s.named(rd.only)
	for _, here := range []bool{true, false} { // in this stretch, then in the others
		for i := len(rd.sh.segs) - 1; i >= 0 && t.Rate == 0; i-- {
			x := rd.sh.segs[i]
			is, ok := x.named(rd.only)
			if !ok || (x.disc == s.disc) != here || x.mainSound().PID != s.mainSound().PID { // another source has other numbers
				continue
			}
			if !named || is.Rate > 0 && is.Codec == t.Codec {
				t, named = is, true
			}
		}
	}
	if !named || !all {
		t = s.mainSound()
	} else if t.Rate == 0 { // nobody has heard it yet: most likely it is like the main one
		t.Rate = s.mainSound().Rate
	}
	if rd.choices == nil {
		rd.choices = map[choice]track{}
	}
	rd.choices[key] = t
	return t
}

// heard is the PID of the sound track that this screen hears in a segment, 0 when nobody knows. The caller holds mu.
func (rd *Reader) heard(s *segment) uint16 {
	if w, err := rd.way(s); err == nil && w.only.PID != 0 && w.voice == nil {
		return w.only.PID
	}
	return s.mainSound().PID
}

// Sound implements model.LiveScreen.
func (rd *Reader) Sound(at time.Time) int {
	rd.r.mu.Lock()
	defer rd.r.mu.Unlock()
	segs, _ := rd.list()
	if len(segs) == 0 {
		return 0
	}
	i := len(segs)
	if !at.IsZero() {
		i, _ = slices.BinarySearchFunc(segs, at.UnixMicro(), func(s *segment, at int64) int { return cmp.Compare(s.wall, at+1) })
	}
	return int(rd.heard(segs[max(i-1, 0)]))
}

// RecordingSound counts only the segments in the playlist. A gap in reception takes no time to play.
func (rd *Reader) RecordingSound(pos time.Duration) int {
	rd.r.mu.Lock()
	defer rd.r.mu.Unlock()
	segs, _ := rd.list()
	for i, s := range segs {
		if pos < ticks(s.dur) || i == len(segs)-1 {
			return int(rd.heard(s))
		}
		pos -= ticks(s.dur)
	}
	return 0
}

// way decides how a segment gets to this screen. The caller holds mu.
func (rd *Reader) way(s *segment) (way, error) {
	w, err := rd.usual(s)
	if err == nil && rd.only != 0 {
		if w.only = rd.chosen(s, w.all); w.only.PID != s.mainSound().PID {
			w.voice = nil // that was for the main sound, and this screen listens to another
			if !s.has(w.only) && rd.r.cfg.FFmpeg != "" {
				w.voice = w.only.voice()
			}
		}
	}
	// A browser that comes to the beginning of a stretch later may want to start with a piece that has no key
	// picture, and cannot. One that has watched since then has it already, and began before it.
	if err == nil && s.key == ts.NotKey && s.n < rd.born && w.rung == nil && !w.mp4 && rd.asked && !rd.ask.Caps.TS && s.in != nil && s.in.Video != "" && rd.r.cfg.FFmpeg != "" {
		w.rung = anew(rd.ask)
	}
	return w, err
}

// usual is the way of a kind of content to this screen, decided once. The caller holds mu.
func (rd *Reader) usual(s *segment) (way, error) {
	if !rd.asked {
		return way{}, nil
	}
	if w, ok := rd.ways[s.in]; ok {
		return w, nil
	}
	kbps := 0
	if s.quality != nil {
		kbps = s.quality.Kbps
	}
	w, err := rd.r.decide(rd.ask, s.in, kbps, rd.ways == nil, rd.mp4)
	if err != nil {
		return w, err
	}
	if rd.ways == nil {
		rd.ways, rd.mp4 = map[*inside]way{}, w.mp4
	}
	rd.ways[s.in] = w
	return w, nil
}

// voices are what this screen would need made of Dolby sound, or of MP2, for a head start: before the first segment
// is there. The caller holds mu.
func (rd *Reader) voices(mp2 bool) []voice {
	hears := rd.ask.Caps.AC3 && rd.ask.Caps.EAC3
	if mp2 {
		hears = rd.ask.Caps.MP2
	}
	if !rd.asked || rd.closed || hears && !rd.ask.Safe {
		return nil
	}
	n := len(rd.sh.segs)
	if rd.ask.Loud() && (n == 0 || rd.sh.segs[n-1].in == nil || rd.sh.segs[n-1].in.Roomy) {
		return []voice{surround}
	}
	return []voice{stereo}
}

// Gets says what this screen is sent, going by the newest segment.
func (rd *Reader) Gets() Gets {
	rd.r.mu.Lock()
	defer rd.r.mu.Unlock()
	segs, _ := rd.list()
	if len(segs) == 0 {
		return Gets{}
	}
	s := segs[len(segs)-1]
	w, err := rd.way(s)
	if err != nil {
		return Gets{}
	}
	at := step{}
	if w.rung != nil {
		at, _ = rd.r.steps(w.rung, s.in)
	}
	return w.gets(at, s.in)
}

// Main is the playlist of playlists for a player that has to be told beforehand what it gets: Apple's wants
// to know that a picture is HDR. nil when the first playlist is the only one.
func (rd *Reader) Main() []byte {
	r := rd.r
	r.mu.Lock()
	segs, _ := rd.list()
	if !rd.native || !rd.mp4 || len(segs) == 0 {
		r.mu.Unlock()
		return nil
	}
	s := segs[len(segs)-1]
	w, err := rd.way(s)
	first := rd.beginning(s.disc)
	kbps := 0
	if s.quality != nil {
		kbps = s.quality.Kbps
	}
	r.mu.Unlock()
	if err != nil || first == nil {
		return nil
	}
	ctx, over := context.WithTimeoutCause(context.Background(), smallWait, ErrBehind)
	defer over()
	o, err := rd.openingFor(ctx, first)
	if err != nil {
		r.log.Warn("cannot say beforehand what a channel is made of", "why", kind(err))
		return nil
	}
	codecs := o.video.String
	if o.sound != "" {
		codecs += "," + o.sound
	}
	shine := "SDR"
	switch {
	case w.rung != nil:
	case s.in.Transfer == 16:
		shine = "PQ"
	case s.in.Transfer == 18:
		shine = "HLG"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "#EXTM3U\n#EXT-X-VERSION:7\n#EXT-X-STREAM-INF:BANDWIDTH=%d,CODECS=\"%s\",RESOLUTION=%dx%d", max(kbps, 1000)*1500, codecs, s.in.Width, s.in.Height)
	if s.in.FPS > 0 {
		fmt.Fprintf(&b, ",FRAME-RATE=%.3f", s.in.FPS)
	}
	fmt.Fprintf(&b, ",VIDEO-RANGE=%s,CLOSED-CAPTIONS=NONE\n%s\n", shine, listName)
	return []byte(b.String())
}

// listName is what Main calls the playlist of segments.
const listName = "live.m3u8"

// Window implements model.LiveReader. The edge is never ahead of the clock.
func (rd *Reader) Window() (start, edge time.Time) {
	rd.r.mu.Lock()
	defer rd.r.mu.Unlock()
	segs, _ := rd.list()
	if len(segs) == 0 {
		return
	}
	start, edge = segs[0].from(), segs[len(segs)-1].to()
	if now := rd.r.cfg.now(); edge.After(now) {
		edge = now
	}
	return start, edge
}

// Quality implements model.LiveReader: what the source really sends. Gets is what becomes of it here.
func (rd *Reader) Quality() model.Quality {
	rd.r.mu.Lock()
	defer rd.r.mu.Unlock()
	if rd.in != nil {
		return rd.in.quality
	}
	if segs, _ := rd.list(); len(segs) > 0 && segs[len(segs)-1].quality != nil {
		return *segs[len(segs)-1].quality
	}
	return model.Quality{}
}

// Rate is how many different pictures a second reach the eye here. Each field of interlaced video is one,
// whether they are woven here or by the screen. 0 while nobody knows.
func (rd *Reader) Rate() float64 {
	q := rd.Quality()
	rd.r.mu.Lock()
	defer rd.r.mu.Unlock()
	rate := q.FPS
	if q.Interlace {
		rate *= 2
	}
	segs, _ := rd.list()
	if len(segs) == 0 || q.Video == "" {
		return 0
	}
	s := segs[len(segs)-1]
	if w, err := rd.way(s); err == nil && w.rung != nil {
		if w.rung.height == 0 {
			return 0
		}
		if at, _ := rd.r.steps(w.rung, s.in); at.halve && rate > 31 {
			rate /= 2
		}
	}
	return rate
}

// Path says what happens to the stream on its way: "as is", "repackaged", "audio converted", "converted" or
// "converted (GPU)".
func (rd *Reader) Path() string {
	rd.r.mu.Lock()
	defer rd.r.mu.Unlock()
	var w way
	if segs, _ := rd.list(); len(segs) > 0 {
		w, _ = rd.way(segs[len(segs)-1]) // it plays, so there is one
	}
	picture := w.rung != nil && w.rung.height > 0
	switch {
	case picture && rd.r.gpu() != "", rd.in != nil && rd.in.path == byGPU:
		return "converted (GPU)"
	case picture, rd.in != nil && rd.in.path != direct:
		return "converted"
	case w.voice != nil:
		return "audio converted"
	case w.rung != nil:
		return "audio only"
	case w.mp4:
		return "repackaged"
	}
	return "as is"
}

// Tracks are the sound tracks, the subtitles and the captions the sender names, the main sound first. A screen that
// takes the stream as it came has them all; the others get the main sound, and the captions in the picture.
func (rd *Reader) Tracks() []model.Track {
	rd.r.mu.Lock()
	defer rd.r.mu.Unlock()
	segs, _ := rd.list()
	if len(segs) == 0 || segs[len(segs)-1].in == nil {
		return nil
	}
	in := segs[len(segs)-1].in
	if len(in.Tracks) == 0 && in.Sound != "" { // from a version that did not note them
		return []model.Track{{Kind: "audio", Codec: in.Sound, Channels: in.Channels, Default: true}}
	}
	var out []model.Track
	for i, t := range in.Tracks {
		m := model.Track{ID: int(t.PID), Kind: "audio", Codec: t.Codec, Lang: t.Lang, Role: t.Role, Page: t.Page, Channels: t.Channels}
		switch t.Codec {
		case ts.DVBSub:
			m.Kind = "image"
		case ts.Teletext, ts.CEA608, ts.CEA708:
			m.Kind = "text"
		default:
			m.Default = i == 0
		}
		out = append(out, m)
	}
	return out
}

// Err is why the ingest behind this reader ended, or nil while it runs, when it
// was not needed any more, and for the past.
func (rd *Reader) Err() error {
	rd.r.mu.Lock()
	defer rd.r.mu.Unlock()
	if rd.in == nil {
		return nil
	}
	return rd.in.err
}

// Close implements model.LiveReader. When the last reader of a channel goes, its
// ingest stops after a short grace.
func (rd *Reader) Close() {
	r := rd.r
	r.mu.Lock()
	defer r.mu.Unlock()
	if rd.closed {
		return
	}
	rd.closed = true
	close(rd.gone)
	r.wake() // a playlist request may be waiting on this reader
	rd.sh.on = slices.DeleteFunc(rd.sh.on, func(o *Reader) bool { return o == rd })
	rd.sh.drop() // also when others go on: what was made for this one alone is for nobody
	r.fill()
	rd.sh.used = r.cfg.now()
	if rd.kept {
		if len(rd.sh.on) == 0 {
			r.forgetKept(rd.sh)
		}
		return
	}
	if rd.pin != nil {
		for _, s := range rd.pin.segs {
			s.pins--
		}
		delete(r.pins, rd.pin)
	}
	if rd.in != nil {
		r.detach(rd.in, rd)
	}
}
