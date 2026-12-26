package live

import (
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Exploitacious/tallylamp/internal/media/ts"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// needs says what has to be converted before a stream can go to the disk at all: nothing, unless there
// is no place in it to cut.
type needs struct {
	video    bool
	audio    bool // the sound too: no browser plays what comes
	light    int  // the transfer function of an HDR picture
	channels int  // that sound keeps
}

// feed is the way from upstream bytes to segments. It reads the stream, measures it and
// passes the packets on to be cut as they are, whatever they hold: what a screen cannot play
// is made for that screen, later (ways.go). Only a stream that offers no place to cut goes
// through ffmpeg first. If the stream turns into something else later, it changes paths at a break.
type feed struct {
	in *ingest

	// heardAt and mediaAt are read by the guard while a write may be blocked.
	heardAt, mediaAt atomic.Int64

	quality atomic.Pointer[model.Quality] // of the source
	failed  atomic.Pointer[error]
	unsaved atomic.Int32 // segments in a row that could not be written

	mu        sync.Mutex
	src       *ts.Demuxer
	prog      *ts.Program
	cut       *cutter // set on the direct path
	conv      *converter
	needs     needs
	keyless   bool // no place to cut was found, so the picture has to be encoded again
	waitFrom  int64
	pictures  int
	connects  int
	gotMedia  bool
	meter     meter
	reported  time.Time
	restarts  int
	restarted time.Time
	noGPU     bool

	spilled spill     // what the cutters before this one left out
	said    spill     // how much of it was in the log
	sayAt   time.Time // when more of it may be
}

func newFeed(in *ingest) *feed {
	f := &feed{in: in, waitFrom: ts.NoTime}
	f.src = ts.NewDemuxer(f)
	f.src.Surround = in.r.cfg.FFmpeg != ""
	return f
}

func (f *feed) now() time.Time { return f.in.r.cfg.now() }

func (f *feed) heard() time.Time { return time.Unix(0, f.heardAt.Load()) }
func (f *feed) media() time.Time { return time.Unix(0, f.mediaAt.Load()) }

func (f *feed) failure() error {
	if p := f.failed.Load(); p != nil {
		return *p
	}
	return nil
}

func (f *feed) fail(err error) { f.failed.CompareAndSwap(nil, &err) }

// connected is called for every new connection.
func (f *feed) connected() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.connects++; f.connects == 1 {
		return
	}
	f.src.Interrupt()
	if f.cut != nil {
		f.cut.interrupted()
	}
}

func (f *feed) write(b []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.heardAt.Store(f.now().UnixNano())
	f.src.Write(b) // never fails
}

// tick keeps things moving while nothing arrives.
func (f *feed) tick() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.cut != nil {
		f.cut.tick()
	}
	if f.conv != nil {
		f.conv.tick()
	}
	f.confess()
}

// confess says in the log when a sender sent more than anybody can use and some of it was left out, once a minute at most.
func (f *feed) confess() {
	all := f.spilled
	if f.cut != nil {
		all.units, all.bytes = all.units+f.cut.spilled.units, all.bytes+f.cut.spilled.bytes
	}
	all.units += int(f.src.TooLong()) // whose size nobody knows: they had no end
	if all == f.said || f.now().Before(f.sayAt) {
		return
	}
	f.said, f.sayAt = all, f.now().Add(time.Minute)
	f.in.r.log.Warn("a channel sends more than belongs to its picture; some of it is left out", "source", f.in.src, "packets", all.units, "bytes", all.bytes)
}

// close finishes the segments under way.
func (f *feed) close() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.src.Interrupt()
	f.leave()
	f.sayAt = time.Time{}
	f.confess()
}

// leave finishes the current path.
func (f *feed) leave() {
	if f.cut != nil {
		f.cut.flush()
		f.spilled.units, f.spilled.bytes = f.spilled.units+f.cut.spilled.units, f.spilled.bytes+f.cut.spilled.bytes
		f.cut = nil
	}
	if f.conv != nil {
		f.conv.close()
		f.conv = nil
	}
}

// Program implements ts.Handler.
func (f *feed) Program(p *ts.Program) {
	goesOn := f.prog != nil && f.prog.SameMain(p)
	if f.prog = p; goesOn {
		if f.cut != nil {
			f.cut.Program(p)
		}
		return
	}
	f.meter = meter{}
	f.leave()
}

// Unit implements ts.Handler.
func (f *feed) Unit(u *ts.Unit) {
	radio := f.prog.Video == nil
	starts := u.Kind == ts.Video && u.Key != ts.NotKey && u.Params || radio && u.Kind == ts.Audio && f.src.AudioInfo().Rate > 0
	if u.Kind == ts.Video || radio && u.Kind == ts.Audio {
		f.pictures++
		f.mediaAt.Store(f.now().UnixNano())
		if !f.gotMedia {
			f.gotMedia = true
			f.in.event(Bytes, nil)
		}
	}
	f.meter.add(u, radio)
	if starts || f.keyless && u.Kind == ts.Video && f.pictures%25 == 0 {
		f.measure()
	}
	if f.conv != nil && f.conv.dead() {
		f.again()
	}
	if f.failure() != nil {
		return
	}
	if starts {
		if want := f.judge(); f.cut == nil && f.conv == nil || want != f.needs {
			f.take(want)
		}
	}
	f.pass(u, starts)
}

// pass sends a unit down the path that was chosen.
func (f *feed) pass(u *ts.Unit, starts bool) {
	switch {
	case f.cut != nil:
		f.cut.Unit(u)
		if f.cut.stuck && !f.keyless {
			f.keyless = true
			f.take(f.judge())
		}
	case f.conv != nil:
		f.conv.send(u, starts)
	case !starts && f.prog.Video != nil && u.Kind == ts.Video && f.failure() == nil:
		// No path yet and no key picture either. A stream that never has one would
		// wait here for ever.
		if f.waitFrom == ts.NoTime || u.DTS < f.waitFrom {
			f.waitFrom = u.DTS
		}
		if u.DTS-f.waitFrom > noKeyLimit && !f.keyless {
			f.keyless = true
			f.take(f.judge())
		}
	}
}

// judge decides whether this stream can go to the disk as it comes. All of them can that have key pictures
// we know how to find. What has none, or is in a format we do not read, is converted once, here, for
// all, into what every browser plays, and its other tracks are left out.
func (f *feed) judge() needs {
	v, a := f.src.VideoInfo(), f.src.AudioInfo()
	var n needs
	if f.prog.Video == nil || !f.keyless && (v.Codec == ts.H264 || v.Codec == ts.HEVC || v.Codec == ts.MPEG2) {
		return n
	}
	if n.video = true; v.HDR {
		n.light = v.Transfer
	}
	if p := f.prog.Audio; p != nil {
		switch p.Codec {
		case ts.AAC:
			n.audio = a.Rate != 0 && (a.Object != 2 || a.Channels == 0)
		case ts.AC3, ts.EAC3:
		default:
			n.audio = true
		}
		if n.audio {
			if n.channels = 2; a.Channels > 2 {
				n.channels = 6
			}
		}
	}
	return n
}

// take switches to the path for n.
func (f *feed) take(n needs) {
	f.leave()
	f.needs, f.waitFrom = n, ts.NoTime
	how := direct
	switch {
	case n == needs{}:
		f.cut = newCutter(f.src, f.now, f.publish)
		f.cut.tap, f.cut.brisk = &f.in.taps, f.in.brisk
		f.cut.Program(f.prog)
	case f.in.r.cfg.FFmpeg == "":
		f.fail(ErrNoConverter)
		return
	default:
		how = bySoftware
		if f.in.r.gpu() != "" && !f.noGPU {
			how = byGPU
		}
		if !f.in.started() {
			f.in.event(Converting, nil)
		}
		c, err := startConverter(f, n, how)
		if err != nil {
			f.in.r.log.Error("cannot start ffmpeg", "err", err) // our own path and an errno
			f.fail(ErrNoConverter)
			return
		}
		f.conv = c
	}
	f.in.r.mu.Lock()
	f.in.path = how
	f.in.r.mu.Unlock()
}

// again replaces a converter that died. A GPU gets one chance; after that, and
// for everything else, software does. Dying over and over is the stream's fault
// and ends the ingest.
func (f *feed) again() {
	how := f.conv.how
	f.conv.close()
	f.conv = nil
	if how == byGPU {
		f.noGPU = true
		f.in.r.gpuFails.Add(1)
		return // take is called again at the next key picture
	}
	if f.now().Sub(f.restarted) > 2*time.Minute {
		f.restarts = 0
	}
	f.restarts, f.restarted = f.restarts+1, f.now()
	if f.restarts > 3 {
		f.fail(ErrNoConverter)
	}
}

// publish is called by the cutter of either path.
func (f *feed) publish(k *cut) {
	q := f.quality.Load()
	if q == nil {
		q = &model.Quality{}
	}
	if f.in.publish(k, q) == nil {
		f.unsaved.Store(0)
	} else if f.unsaved.Add(1) >= 5 {
		f.fail(ErrDisk)
	}
}

// measure turns what was read into the quality people see.
func (f *feed) measure() {
	v, a := f.src.VideoInfo(), f.src.AudioInfo()
	q := model.Quality{Measured: true, Width: v.Width, Height: v.Height, Video: v.Codec, Depth: v.Depth, HDR: v.HDR, Interlace: v.Interlaced}
	if v.HDR {
		q.Range = rangeOf(v.Transfer)
	}
	if p := f.prog.Audio; p != nil {
		q.Audio, q.Channels = p.Codec, a.Channels
	}
	q.FPS, q.Kbps = f.meter.rates()
	if q.FPS == 0 {
		q.FPS = round(v.FPS)
	}
	old := f.quality.Load()
	if old != nil {
		same := *old
		same.Kbps = q.Kbps
		drift := math.Abs(float64(q.Kbps-old.Kbps)) > 0.2*float64(old.Kbps)
		if same == q && !(drift && f.now().Sub(f.reported) > 10*time.Second) && old.Kbps != 0 {
			return
		}
	}
	f.quality.Store(&q)
	f.reported = f.now()
	f.in.r.mu.Lock()
	f.in.quality = q
	f.in.r.mu.Unlock()
	if q.Kbps > 0 {
		f.in.r.cfg.OnQuality(f.in.src, f.in.channel, q)
	}
}

// meter measures frame and bit rate over ten seconds of media at a time.
type meter struct {
	from, last int64
	on         bool
	fields     int
	lastFields int
	bytes      int64
	fps        float64
	kbps       int
}

func (m *meter) add(u *ts.Unit, radio bool) {
	if u.Kind == ts.Extra {
		return // it is about what everybody gets
	}
	m.bytes += int64(len(u.Raw))
	if u.DTS == ts.NoTime || u.Kind != ts.Video && !radio {
		return
	}
	if d := u.DTS - m.last; m.on && (d < 0 || d > maxHole) {
		*m = meter{fps: m.fps, kbps: m.kbps}
	}
	if !m.on {
		m.on, m.from, m.bytes = true, u.DTS, int64(len(u.Raw))
	}
	m.last, m.lastFields = u.DTS, u.Fields
	m.fields += u.Fields
	if m.age() >= 10*second {
		m.settle()
		*m = meter{fps: m.fps, kbps: m.kbps, on: true, from: u.DTS, last: u.DTS, fields: u.Fields, lastFields: u.Fields}
	}
}

func (m *meter) age() int64 { return m.last - m.from }

func (m *meter) settle() {
	d := seconds(m.age())
	m.fps = round(float64(m.fields-m.lastFields) / 2 / d)
	m.kbps = int(float64(m.bytes) * 8 / 1000 / d)
}

// rates returns the last full measurement, or a first impression.
func (m *meter) rates() (fps float64, kbps int) {
	if m.kbps == 0 && m.age() > second/2 {
		early := *m
		early.settle()
		return early.fps, early.kbps
	}
	return m.fps, m.kbps
}

func round(f float64) float64 { return math.Round(f*1000) / 1000 }
