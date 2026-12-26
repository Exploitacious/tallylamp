package live

import (
	"bytes"
	"maps"
	"slices"
	"sync/atomic"
	"time"

	"github.com/Exploitacious/tallylamp/internal/media/ts"
)

// Times inside the cutter are media times in 90 kHz ticks.
const (
	second = ts.Rate

	// usualLength is long enough to keep the overhead down.
	usualLength = 4 * second
	// halfPieces come after the first ones and are half as long. A picture that is made for a screen is made of
	// whole pieces, and at the beginning there is nothing in hand to play while a long one is made. Where many
	// screens need it made, all pieces are half as long: whoever joins or goes back waits for a whole one.
	halfPieces = 4

	// maxHole is how far the picture may jump ahead before it counts as a break.
	// Below that a player stretches a frame and nobody notices.
	maxHole = second
	// maxBack is how far it may step back: some senders shuffle a frame or two.
	maxBack = 3 * second / 10
	// maxRepeat is how much of what we already have a source may send again after
	// it was interrupted. Providers keep some seconds of a channel ready for
	// whoever connects, so this is the usual case.
	maxRepeat = 60 * second
	// repeatWait is how long we let it catch up before accepting a break.
	repeatWait = 4 * time.Second
	// audioWait is how far the picture runs ahead before a segment stops waiting
	// for the rest of its sound.
	audioWait = 3 * second / 2
	// sameTimeline is how far sound and picture may be apart and still belong
	// together.
	sameTimeline = 10 * second
	// noKeyLimit is how much picture may pass without a place to cut.
	noKeyLimit = 12 * second

	maxPiece = 64 << 20 // bytes; more than ten seconds at 50 Mbps

	// maxWaiting and maxWaitingUnits bound each list of units that wait for their picture. Sound waits for ten seconds
	// (sameTimeline) at most; of the richest there is that takes 6 MB, of five tracks of the usual kind 4 MB and 2,500 units.
	// So only a sender that is broken gets there. It loses the older half of what waits.
	maxWaiting      = 16 << 20
	maxWaitingUnits = 5000
)

// startLengths are how long the first pieces of a stretch become: as short as makes sense, so that a
// picture is there soon. They need no key picture in between: waiting for the whole of the first group would
// add a second or more before anybody sees anything.
//
// hls.js cannot begin with a piece that has no key picture, as when somebody goes back there. So where a browser
// is waiting for a picture that it gets as it comes, a piece is cut without one only when none has come for soloLength.
var startLengths = [...]int64{second / 2, second / 2, second, second}

const soloLength = second

// startLength is what the piece under way should become, 0 when it is no longer one of the first.
func (c *cutter) startLength() int64 {
	if c.made > len(startLengths) {
		return 0
	}
	return startLengths[max(c.made, 1)-1]
}

// cut is a finished segment.
type cut struct {
	data    []byte
	dur     int64  // media time it covers
	lead    int64  // how far pictures inside it reach back before its start
	key     ts.Key // NotKey only within the first group of a stretch
	disc    bool   // it does not continue the one before
	arrived time.Time

	start int64 // when its first picture is due, in the stream's own time, which never wraps here
	video ts.VideoInfo
	sound ts.AudioInfo // at its beginning
	mixed bool         // further in it has other channels
	heard [2]int64     // from when to when there is sound; zero for none
	final bool         // nothing continues it

	beside int      // streams in it beside the picture and the main sound
	list   []track  // the sound tracks, subtitles and captions
	lacks  []uint16 // the sound tracks among them that are not there, or not all along (piece.lacks)

	spoken [2]int64 // the first and the last number of its packets of sound; zero for none
}

// held is a unit kept until its segment is written.
type held struct {
	kind   ts.Kind
	track  *ts.Stream // of an extra
	pts    int64
	dts    int64
	pcr    int64
	raw    []byte
	key    bool
	fields int
	sound  ts.AudioInfo
	mixed  bool
	nth    int64 // of the packets of sound that came in
	lost   bool  // something is missing in it
}

// piece is a segment being put together.
type piece struct {
	units   []held
	size    int
	start   int64
	end     int64 // known once it is closed
	max     int64 // latest picture so far
	back    int64 // how far pictures reach back before start
	fields  int
	key     ts.Key
	disc    bool
	arrived time.Time
	closed  time.Time
	final   bool  // the timeline ends with it or soon after
	heard   int64 // where the sound ended when this piece last got some, NoTime for none
	prog    *ts.Program
	video   ts.VideoInfo
}

// learns takes over what later pictures of a piece say about all of it: that they are made of fields, or
// that they look back past the key picture.
func (p *piece) learns(v ts.VideoInfo) {
	f := p.video
	f.Interlaced, f.LooksBack, f.FPS = v.Interlaced, v.LooksBack, v.FPS
	if f == v {
		p.video = f
	}
}

func (p *piece) add(h held) {
	p.units = append(p.units, h)
	p.size += len(h.raw)
	if h.kind == p.lead().kind && h.pts != ts.NoTime {
		p.max, p.back = max(p.max, h.pts), max(p.back, p.start-h.pts)
		p.fields += h.fields
	}
}

// lead is the unit the piece starts with. Units of its kind measure the piece.
func (p *piece) lead() held { return p.units[0] }

// cutter turns the units of one program into segments that each start with
// tables and a picture to start from. The one exception is the first group of
// pictures of a stretch: it is cut into pieces of a second, because a key picture
// may take ten seconds to come around and someone is looking at a dark screen.
// Those pieces continue each other and say that they do.
//
// Pictures decide where to cut. Sound is dealt out by its time, not by where it
// was in the stream: senders put it up to a second before or after the picture it
// belongs to, and a segment whose sound and picture cover the same stretch can be
// played, joined, kept or converted without its neighbors. A segment is
// therefore finished when the sound has caught up with its end. The other tracks are dealt
// out the same way, but nothing waits for them: a table may list one that never sends. What
// comes too late for its segment is in the next, so none of it is lost.
//
// When a source starts over (a reconnect here or further up) it usually repeats
// some seconds we have. The cutter waits for the point where it left off and
// carries on from there, so a hiccup neither shows the same ten seconds twice nor
// leaves a gap. If that point does not come, the timeline breaks and the next
// segment says so.
type cutter struct {
	out func(*cut)
	now func() time.Time
	tap ear         // hears every unit of sound first; nil for nobody
	nth int64       // the number of the last one
	src *ts.Demuxer // where the parameters come from

	// brisk says that whoever waits can begin with any piece of such a picture; nil for no.
	brisk func(ts.VideoInfo) bool

	prog  *ts.Program
	video ts.VideoInfo // what the segments of this stretch were started with
	audio ts.AudioInfo

	open    *piece
	closing []*piece // ended, waiting for their sound
	queue   waiting  // sound that waits for its picture
	stray   waiting  // sound from some other timeline; the picture may follow it there
	more    waiting  // units of the other tracks that wait for their picture

	lastMore map[uint16]held         // the last unit of each of them
	knows    map[uint16]ts.AudioInfo // what each sound track last said it is

	last      int64 // time of the last picture in stream order
	step      int64 // between two pictures
	hole      int64 // the last step that was taken for a break
	lastSound int64
	soundEnd  int64 // where the sound that was dealt out ends, NoTime if there was none
	soundStep int64
	lastKey   int64
	gop       int64
	pcrLag    int64 // from the clock to the picture sent with it, PCRRate ticks
	made      int   // pieces since the last break
	breakNext bool
	dropLead  bool
	resuming  bool
	resumeBy  time.Time
	waitFrom  int64 // time of the first picture since we wait for one to start with
	keyless   int64 // time of the first picture since the last place to cut
	stuck     bool  // this stream has no places to cut
	cc        map[uint16]uint8
	spilled   spill // what was left out because no channel sends so much
}

// spill counts units of a stream and their size.
type spill struct {
	units int
	bytes int64
}

func (s *spill) add(list []held) {
	s.units += len(list)
	for _, h := range list {
		s.bytes += int64(len(h.raw))
	}
}

// waiting is a list of units whose picture is still to come, in the order in which they came. There is one way into it, add,
// and that counts: whatever brings a unit here, no list gets longer than any channel makes it.
type waiting struct {
	units []held
	size  int
	over  *spill // takes what is let go of
}

// add puts units at the end. When that is too much it lets go of the older half.
func (w *waiting) add(list ...held) {
	for _, h := range list {
		w.units, w.size = append(w.units, h), w.size+len(h.raw)
	}
	if w.size <= maxWaiting && len(w.units) <= maxWaitingUnits {
		return
	}
	n := 0
	for ; w.size > maxWaiting/2 || len(w.units)-n > maxWaitingUnits/2; n++ {
		w.size -= len(w.units[n].raw)
	}
	w.over.add(w.units[:n])
	w.units = slices.Clone(w.units[n:]) // or the memory would stay
}

// take hands out all of it, and nothing waits any more.
func (w *waiting) take() []held {
	list := w.units
	w.units, w.size = nil, 0
	return list
}

// next hands out the first.
func (w *waiting) next() held {
	h := w.units[0]
	w.units[0] = held{} // or the memory would stay
	w.units, w.size = w.units[1:], w.size-len(h.raw)
	return h
}

// keep asks of each unit whether it has to wait on. The others are gone.
func (w *waiting) keep(fn func(held) bool) {
	w.units = slices.DeleteFunc(w.units, func(h held) bool {
		if fn(h) {
			return false
		}
		w.size -= len(h.raw)
		return true
	})
}

// guard keeps the pieces that are being put together within bounds: one without an end is ended, and pieces
// that would wait for their sound together with too many others do not.
func (c *cutter) guard() {
	if c.open != nil && c.open.size > maxPiece {
		c.snap()
	}
	size := 0
	for _, p := range c.closing {
		size += p.size
	}
	for size > maxPiece {
		size -= c.closing[0].size
		c.finish(1)
	}
}

func newCutter(src *ts.Demuxer, now func() time.Time, out func(*cut)) *cutter {
	c := &cutter{
		out: out, now: now, src: src,
		last: ts.NoTime, lastSound: ts.NoTime, soundEnd: ts.NoTime, lastKey: ts.NoTime, keyless: ts.NoTime, waitFrom: ts.NoTime,
		step: second / 25, pcrLag: 7 * ts.PCRRate / 10,
		cc: map[uint16]uint8{}, lastMore: map[uint16]held{}, knows: map[uint16]ts.AudioInfo{},
	}
	c.queue.over, c.stray.over, c.more.over = &c.spilled, &c.spilled, &c.spilled
	return c
}

// ear is what a cutter lets listen in.
type ear interface {
	hear(u *ts.Unit, nth int64)
	broke() // the timeline ends here
}

// packets counts the packets of sound that come in, on all channels together, so that no two that this
// process has seen share a number.
var packets atomic.Int64

// Program implements ts.Handler. New streams never continue the old ones, unless only the tracks beside
// the picture and the main sound changed.
func (c *cutter) Program(p *ts.Program) {
	if c.prog != nil && c.prog.SameMain(p) {
		if c.prog = p; c.open != nil {
			c.open.prog = p
		}
		gone := func(pid uint16) bool {
			return (p.Audio == nil || p.Audio.PID != pid) && !slices.ContainsFunc(p.More, func(s *ts.Stream) bool { return s.PID == pid })
		}
		maps.DeleteFunc(c.lastMore, func(pid uint16, _ held) bool { return gone(pid) })
		maps.DeleteFunc(c.knows, func(pid uint16, _ ts.AudioInfo) bool { return gone(pid) })
		return
	}
	if c.prog != nil {
		c.flush()
	}
	c.prog = p
	c.queue.take()
	c.stray.take()
	c.more.take()
	clear(c.knows)
}

// Unit implements ts.Handler.
func (c *cutter) Unit(u *ts.Unit) {
	defer c.guard()
	switch {
	case u.Kind == ts.Video:
		c.picture(u)
	case u.Kind == ts.Audio && c.prog.Video == nil:
		c.overhear(u)
		// Radio: every packet of sound is a place to cut.
		r := *u
		r.Key, r.Params, r.Fields = ts.ClosedKey, true, 0
		c.picture(&r)
	case u.Kind == ts.Audio:
		c.overhear(u)
		c.sound(u)
	case u.Kind == ts.Extra:
		c.extra(u)
	case c.open != nil && !c.resuming:
		c.open.add(c.hold(u))
	}
}

func (c *cutter) overhear(u *ts.Unit) {
	if c.tap != nil {
		c.nth = packets.Add(1)
		c.tap.hear(u, c.nth)
	}
}

func (c *cutter) hold(u *ts.Unit) held {
	h := hold(u)
	if u.Kind == ts.Audio {
		h.nth = c.nth
		if u.Sound.Rate > 0 && c.prog.Audio != nil {
			c.knows[c.prog.Audio.PID] = u.Sound
		}
	}
	return h
}

func hold(u *ts.Unit) held {
	return held{
		kind: u.Kind, track: u.Track, pts: u.PTS, dts: u.DTS, pcr: u.PCR,
		raw: append([]byte(nil), u.Raw...), key: u.Key != ts.NotKey && u.Params, fields: u.Fields,
		sound: u.Sound, mixed: u.Mixed, lost: u.Lost,
	}
}

func (c *cutter) picture(u *ts.Unit) {
	if u.DTS == ts.NoTime {
		if c.open != nil && !c.resuming {
			c.open.add(c.hold(u))
		}
		return
	}
	if c.last != ts.NoTime && !c.resuming {
		switch d := u.DTS - c.last; {
		case d < -maxBack && d >= -maxRepeat && c.open != nil:
			c.interrupted()
		case d < -maxBack, d > maxHole && abs(d-c.hole) > d/10:
			c.hole = d
			c.snap()
		case d > 0:
			// A hole that comes twice is no hole: some stations send a still picture
			// every few seconds.
			c.step = d
		}
	}
	c.last = u.DTS
	if u.PCR != ts.NoTime {
		c.pcrLag = u.DTS*300 - u.PCR
	}
	c.watchKeys(u)

	starts := u.Key != ts.NotKey && u.Params
	if c.resuming && !c.resume(u, starts) {
		return
	}
	switch {
	case c.open == nil:
		if c.waitFrom == ts.NoTime || u.DTS < c.waitFrom {
			c.waitFrom = u.DTS
		}
		if !starts || u.Lost && u.DTS-c.waitFrom < 2*second {
			return
		}
		c.begin(u, u.PTS)
	case starts && c.changed():
		c.shut(u.PTS)
		c.finalize()
		c.breakNext = true
		c.begin(u, u.PTS)
	case starts && c.ripe(u):
		c.shut(u.PTS)
		c.begin(u, u.PTS)
	case c.open.size > maxPiece:
		c.snap()
		return
	case c.dropLead && u.PTS < c.open.start:
		return // needs pictures from before the break
	case starts && u.PTS > c.open.start:
		c.dropLead = false
	case c.early(u):
		end := c.open.max + c.step
		c.shut(end)
		c.begin(u, end)
		c.dropLead = true // still the first group
	}
	if starts {
		if c.lastKey != ts.NoTime && u.PTS > c.lastKey {
			c.gop = u.PTS - c.lastKey
		}
		c.lastKey = u.PTS
	}
	c.open.add(c.hold(u))
	c.open.learns(c.src.VideoInfo())
	c.deal()
}

// watchKeys notices streams that offer no place to cut.
func (c *cutter) watchKeys(u *ts.Unit) {
	if u.Key != ts.NotKey && u.Params || c.keyless == ts.NoTime || u.DTS < c.keyless {
		c.keyless = u.DTS
	}
	if u.DTS-c.keyless > noKeyLimit {
		c.stuck = true
	}
}

// ripe decides whether to cut at this picture.
func (c *cutter) ripe(u *ts.Unit) bool {
	length := u.PTS - c.open.start
	if want := c.startLength(); want > 0 {
		return length >= want*4/5
	}
	// Stop at whichever key picture is nearest to the usual length.
	want := int64(usualLength)
	if c.made <= len(startLengths)+halfPieces || !everybodys(c.open.video) {
		want /= 2
	}
	return length+c.gop/2 >= want
}

// early decides whether to cut before this picture although it is not a key
// picture. Pictures are sent in another order than they are shown, so this needs a
// point where everything shown before it was also sent before it.
func (c *cutter) early(u *ts.Unit) bool {
	p := c.open
	have := p.max + c.step - p.start
	want := c.startLength()
	return c.dropLead && want > 0 && have >= want &&
		u.PTS > p.max && abs(have-int64(p.fields)*c.step/2) < c.step/2 &&
		(have >= soloLength || c.brisk != nil && c.brisk(p.video))
}

// changed reports whether a decoder set up for this stretch has to be set up
// again. Another number of channels is no reason to break the timeline: American
// stations go from a program in 5.1 to commercials in stereo and back all evening. What
// becomes of that is decided where it matters, for each screen (see voice).
func (c *cutter) changed() bool {
	v, a := c.src.VideoInfo(), c.src.AudioInfo()
	v.FPS, v.Interlaced, v.LooksBack = c.video.FPS, c.video.Interlaced, c.video.LooksBack
	if c.audio.Rate == 0 {
		c.audio = a
	}
	a.Channels, a.Object = c.audio.Channels, c.audio.Object
	return v != c.video || a.Rate != 0 && a != c.audio
}

func (c *cutter) begin(u *ts.Unit, start int64) {
	p := &piece{start: start, max: start, key: u.Key, arrived: c.now(), prog: c.prog}
	c.dropLead, c.waitFrom = false, ts.NoTime
	if c.made == 0 || c.breakNext {
		p.disc, c.breakNext, c.dropLead, c.made = true, false, true, 0
		c.audio = c.src.AudioInfo()
		c.gop = 0
		c.startSound(p.start)
	}
	c.video = c.src.VideoInfo()
	p.video = c.video
	c.made++
	c.open = p
}

// startSound throws away the sound from before a break. The packet nearest to
// the first picture is the first one kept.
func (c *cutter) startSound(start int64) {
	all := append(c.stray.take(), c.queue.take()...)
	first := 0
	for i, h := range all {
		if h.pts < start && (i+1 == len(all) || abs(all[i+1].pts-start) <= start-h.pts) {
			first = i + 1
		}
	}
	for _, h := range all[first:] {
		if abs(h.pts-start) < sameTimeline {
			c.queue.add(h)
		}
	}
	c.lastSound, c.soundEnd = ts.NoTime, ts.NoTime
	c.more.keep(func(h held) bool { return h.pts >= start && h.pts-start < sameTimeline })
	clear(c.lastMore)
}

func seconds(t int64) float64 { return float64(t) / second }

func abs(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// shut ends the open piece and puts it in the line for its sound.
func (c *cutter) shut(end int64) {
	p := c.open
	if c.audio.Rate == 0 {
		c.audio = c.src.AudioInfo()
	}
	p.end, p.closed, p.heard = end, c.now(), c.soundEnd
	c.closing = append(c.closing, p)
	c.open = nil
	c.deal()
}

// snap ends the timeline here: the next piece starts a new one.
func (c *cutter) snap() {
	if p := c.open; p != nil {
		c.shut(p.max + c.step)
	}
	c.finalize()
	if c.tap != nil {
		c.tap.broke()
	}
	c.resuming, c.breakNext = false, true
	c.last, c.lastKey, c.keyless, c.waitFrom, c.lastSound = ts.NoTime, ts.NoTime, ts.NoTime, ts.NoTime, ts.NoTime
}

// finalize marks the pieces that no other piece of their timeline follows.
func (c *cutter) finalize() {
	for _, p := range c.closing {
		p.final = true
	}
}

// interrupted is called when the source starts over: by the cutter when time
// steps back, by the ingest after a reconnect.
func (c *cutter) interrupted() {
	if c.open == nil {
		c.snap()
		return
	}
	c.resuming, c.resumeBy = true, c.now().Add(repeatWait)
}

// resume looks for the place where the source left off. It reports whether u is
// to be handled as usual.
func (c *cutter) resume(u *ts.Unit, starts bool) bool {
	p := c.open
	end := p.max + c.step
	if u.PTS > end+maxHole || u.PTS < end-maxRepeat || c.now().After(c.resumeBy) || starts && c.changed() {
		last := c.last
		c.snap()
		c.last, c.keyless = last, last
		return true
	}
	if !starts {
		return false
	}
	at := -1
	for i, h := range p.units {
		if h.kind == u.Kind && h.key && abs(h.pts-u.PTS) <= c.step/2 {
			at = i
		}
	}
	switch {
	case at >= 0:
		// This very picture is in the open piece. Everything from it on is about to
		// come again and whole, so continue from here as if nothing happened.
		c.rewind(at)
	case u.PTS < end-c.step/2:
		return false // still before the point where it left off
	case u.PTS > end+c.step*3:
		last := c.last
		c.snap()
		c.last, c.keyless = last, last
		return true
	}
	c.resuming = false
	c.queue.add(c.stray.take()...)
	return true
}

// rewind drops the pictures of the open piece from unit at on. Its sound stays:
// what comes again is recognized by its time.
func (c *cutter) rewind(at int) {
	p := c.open
	keep := p.units[:at:at]
	for _, h := range p.units[at:] {
		if h.kind == ts.Extra || h.kind == ts.Audio && p.lead().kind == ts.Video {
			keep = append(keep, h)
		}
	}
	p.units, p.size, p.max, p.back, p.fields = nil, 0, p.start, 0, 0
	if at > 0 {
		for _, h := range keep {
			p.add(h)
		}
		return
	}
	// Nothing of the picture is left, but the piece keeps its place in line. Its
	// sound is dealt out again.
	c.dropLead = p.disc
	var sound, more []held
	for _, h := range keep {
		switch {
		case h.kind == ts.Audio:
			sound = append(sound, h)
		case h.pts != ts.NoTime: // what has no time is lost with the pictures it came with
			if more = append(more, h); h.pts <= c.lastMore[h.track.PID].pts {
				c.lastMore[h.track.PID] = held{pts: h.pts - 1}
			}
		}
	}
	if len(sound) > 0 {
		c.lastSound = sound[0].pts - 1
	}
	c.queue.add(append(sound, c.queue.take()...)...)
	c.more.add(append(more, c.more.take()...)...)
}

// extra takes a unit of another track.
func (c *cutter) extra(u *ts.Unit) {
	h := hold(u)
	if u.Sound.Rate > 0 {
		c.knows[u.Track.PID] = u.Sound
	}
	if h.pts == ts.NoTime { // teletext need not say when it is due: it belongs behind the one before it
		i := len(c.more.units) - 1
		for i >= 0 && c.more.units[i].track.PID != h.track.PID {
			i--
		}
		if i < 0 {
			if c.open != nil && !c.resuming {
				c.open.add(h)
			}
			return
		}
		h.pts = c.more.units[i].pts
	}
	c.more.add(h)
	if !c.resuming {
		c.dealMore()
	}
}

// dealMore hands the units of the other tracks to the pieces that show their time.
func (c *cutter) dealMore() {
	c.more.keep(func(h held) (waits bool) {
		pid := h.track.PID
		if last, ok := c.lastMore[pid]; ok && last.pts-h.pts < maxRepeat &&
			(h.pts < last.pts || h.pts == last.pts && (h.track.Sound() || bytes.Equal(ts.Data(nil, h.raw), ts.Data(nil, last.raw)))) {
			return false // sent again; of subtitles several may be due at once
		}
		var to *piece
		for _, p := range c.closing {
			if h.pts < p.end {
				to = p
				break
			}
		}
		if to == nil {
			if c.open == nil || h.pts > c.open.max && h.pts-c.open.max < sameTimeline {
				return true // the picture is still to come
			}
			to = c.open
		}
		switch {
		case abs(h.pts-to.start) >= sameTimeline+to.max-to.start && h.track.Sound():
			return true // from some other timeline; the picture may follow it there
		case to.disc && h.pts < to.start:
			return false // from before anybody saw anything
		}
		to.add(h)
		if c.lastMore[pid] = h; h.track.Sound() { // its time is enough
			c.lastMore[pid] = held{pts: h.pts}
		}
		return false
	})
}

func (c *cutter) sound(u *ts.Unit) {
	h := c.hold(u)
	if h.pts == ts.NoTime {
		if c.lastSound == ts.NoTime {
			return
		}
		h.pts = c.lastSound + 1
	}
	ours := c.last != ts.NoTime && abs(h.pts-c.last) < sameTimeline
	for _, p := range c.closing {
		ours = ours || abs(h.pts-p.end) < sameTimeline
	}
	if !ours || c.resuming {
		c.stray.add(h)
		return
	}
	c.queue.add(h)
	c.deal()
}

// deal hands the waiting sound to the pieces it belongs to and finishes the
// pieces that have all of theirs.
func (c *cutter) deal() {
	c.dealMore()
	for len(c.queue.units) > 0 {
		h := c.queue.units[0]
		if c.lastSound != ts.NoTime && h.pts <= c.lastSound && c.lastSound-h.pts < maxRepeat {
			c.mend(c.queue.next()) // sent again
			continue
		}
		if len(c.closing) > 0 {
			if p := c.closing[0]; h.pts < p.end && h.pts > p.start-sameTimeline {
				c.give(p)
				continue
			}
			c.finish(1)
			continue
		}
		if c.open == nil || h.pts > c.open.max {
			return
		}
		c.give(c.open)
	}
	for len(c.closing) > 0 {
		p := c.closing[0]
		if p.prog.Audio != nil && p.prog.Video != nil && (c.open == nil || c.open.max < p.end+audioWait+c.step) {
			return
		}
		c.finish(1)
	}
}

// mend puts a whole unit in the place of one that broke off where the source was interrupted.
func (c *cutter) mend(h held) {
	if h.lost || h.pts != c.lastSound {
		return
	}
	all := c.closing
	if c.open != nil {
		all = append(all[:len(all):len(all)], c.open)
	}
	for _, p := range all {
		for i, was := range p.units {
			if was.kind == ts.Audio && was.pts == h.pts && was.lost {
				p.size += len(h.raw) - len(was.raw)
				p.units[i] = h
			}
		}
	}
}

// give puts the first unit of the queue into a piece.
func (c *cutter) give(p *piece) {
	h := c.queue.next()
	p.add(h)
	if d := h.pts - c.lastSound; c.lastSound != ts.NoTime && d > 0 && d < second {
		c.soundStep = d
	}
	c.lastSound, c.soundEnd = h.pts, h.pts+c.soundStep
	p.heard = c.soundEnd
}

// tick does what must not wait for the next packet.
func (c *cutter) tick() {
	if c.resuming && c.now().After(c.resumeBy) {
		c.snap()
	}
	for len(c.closing) > 0 && c.now().Sub(c.closing[0].closed) > 2*time.Second {
		c.finish(1)
	}
}

// flush finishes everything: no more will come.
func (c *cutter) flush() {
	c.snap()
	c.finish(len(c.closing))
}

// finish writes the first n closing pieces.
func (c *cutter) finish(n int) {
	done := c.closing[:n]
	c.closing = c.closing[n:]
	for _, p := range done {
		if p.final && p.prog.Audio != nil && p.prog.Video != nil && p.heard != ts.NoTime {
			c.trim(p, p.heard)
		}
		if len(p.units) == 0 || p.end <= p.start {
			c.breakNext = c.breakNext || p.disc
			continue
		}
		k := &cut{
			data: c.write(p), dur: p.end - p.start, lead: p.back, key: p.key, disc: p.disc, arrived: p.arrived,
			start: p.start, video: p.video, final: p.final,
		}
		p.sounds(k)
		k.beside, k.list, k.lacks = len(p.prog.More), tracksOf(p.prog, c.knows), p.lacks()
		c.out(k)
	}
}

// sounds says what is to be heard in a piece.
func (p *piece) sounds(k *cut) {
	from := int64(ts.NoTime)
	for _, h := range p.units {
		if h.kind != ts.Audio || h.pts == ts.NoTime {
			continue
		}
		if from == ts.NoTime {
			from = h.pts
			k.spoken[0] = h.nth
		}
		k.spoken[1] = h.nth
		if h.sound.Rate == 0 {
			continue
		}
		if k.sound.Rate == 0 {
			k.sound = h.sound
		}
		k.mixed = k.mixed || h.mixed || h.sound != k.sound
	}
	if from == ts.NoTime {
		return
	}
	if k.sound.Codec == "" && p.prog.Audio != nil {
		k.sound.Codec = p.prog.Audio.Codec // it is there, and says nothing we can read
	}
	if k.heard = [2]int64{from, p.heard}; p.prog.Video == nil || p.heard <= from {
		k.heard[1] = p.end
	}
}

// maxSilence is how much sound of another track may be missing in a piece that has it from the main one.
const maxSilence = second

// lacks lists the sound tracks that the table names beside the main one and that are not heard in a piece: a station
// may name one it never sends, or send it for some programs only. That is measured against the main sound: where that
// is missing too, there is nothing to take in its place.
func (p *piece) lacks() (out []uint16) {
	type pace struct{ last, step, heard int64 }
	all := map[uint16]*pace{}
	for _, h := range p.units {
		if h.pts == ts.NoTime || h.kind != ts.Audio && (h.kind != ts.Extra || !h.track.Sound()) {
			continue
		}
		pid := ts.Packet(h.raw).PID()
		t := all[pid]
		if t == nil {
			all[pid] = &pace{last: h.pts, step: second / 50}
			continue
		}
		if d := h.pts - t.last; d > 0 && d < maxSilence {
			t.step, t.heard = d, t.heard+d
		}
		t.last = h.pts
	}
	if p.prog.Audio == nil || p.prog.Video == nil || all[p.prog.Audio.PID] == nil {
		return nil
	}
	want := min(all[p.prog.Audio.PID].heard, p.end-p.start)
	for _, s := range p.prog.More {
		if !s.Sound() {
			continue
		}
		if t := all[s.PID]; t == nil || want-t.heard-t.step > maxSilence {
			out = append(out, s.PID)
		}
	}
	return out
}

// trim ends a piece where its sound ends. When a source breaks off, its last
// pictures have usually arrived and their sound has not. A player counts only what
// it has both of, so it would sit in front of a segment that never becomes
// complete and not go on to the next: hls.js 1.7 stops there for good.
func (c *cutter) trim(p *piece, end int64) {
	if p.end <= end+c.step {
		return
	}
	// Pictures are not sent in the order they are shown, so stop at the last one
	// that leaves no gap among those before it (compare early).
	last, upTo := -1, p.start
	high, fields := p.start, 0
	for i, h := range p.units {
		if h.kind != ts.Video || h.pts == ts.NoTime {
			continue
		}
		high, fields = max(high, h.pts), fields+h.fields
		have := high + c.step - p.start + p.back
		if high < end && abs(have-int64(fields)*c.step/2) < c.step/2 {
			last, upTo = i, high+c.step
		}
	}
	units := p.units
	p.units, p.size, p.end = nil, 0, upTo
	for i, h := range units {
		if last >= 0 && (h.kind != ts.Video || i <= last) {
			p.units = append(p.units, h)
			p.size += len(h.raw)
		}
	}
}

// write lays a piece out as a transport stream: tables, a mark that says
// decoding can start here and what time it is, then the packets as they came.
// Only the continuity counters are ours, because packets were left out and moved.
func (c *cutter) write(p *piece) []byte {
	b := make([]byte, 0, p.size+8*ts.PacketSize)
	b = append(b, p.prog.Whole()...)
	first := p.lead()
	head := ts.Packet(first.raw)
	clocked := head.PID() == p.prog.PCR
	_, hasClock := head.PCR()
	if p.disc || !head.RandomAccess() || clocked && !hasClock {
		pcr := int64(ts.NoTime)
		if clocked {
			if pcr = first.pcr; pcr == ts.NoTime {
				pcr = first.dts*300 - c.pcrLag
			}
			const wrap = 1 << 33 * 300
			pcr = (pcr%wrap + wrap) % wrap
		}
		b = append(b, ts.Marker(head.PID(), pcr, p.disc)...)
	}
	for _, h := range p.units {
		b = append(b, h.raw...)
	}
	for at := 0; at < len(b); at += ts.PacketSize {
		k := ts.Packet(b[at : at+ts.PacketSize])
		pid := k.PID()
		if k.HasPayload() {
			c.cc[pid]++
		}
		k.SetCC(c.cc[pid])
	}
	return b
}
