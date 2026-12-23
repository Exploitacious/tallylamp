package live

import (
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Exploitacious/tallylamp/internal/media/ts"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// needs says what has to be converted before every browser can play a stream.
type needs struct {
	video, audio bool
	light        int // the transfer function of an HDR picture, when that has to be converted
	channels     int // that sound keeps when it is converted here
}

// feed is the way from upstream bytes to segments. It reads the stream, measures
// it, decides once it has seen a key picture whether the packets can go to disk as
// they are, and sends them down that path or through ffmpeg. If the stream turns
// into something else later, it changes paths at a break.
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
	pending   []ts.Unit // what came since an open key picture, until the path is known
	pictures  int
	connects  int
	gotMedia  bool
	meter     meter
	reported  time.Time
	restarts  int
	restarted time.Time
	noGPU     bool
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
}

// close finishes the segments under way.
func (f *feed) close() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.src.Interrupt()
	f.leave()
}

// leave finishes the current path.
func (f *feed) leave() {
	if f.cut != nil {
		f.cut.flush()
		f.cut = nil
	}
	if f.conv != nil {
		f.conv.close()
		f.conv = nil
	}
}

// Program implements ts.Handler.
func (f *feed) Program(p *ts.Program) {
	f.prog = p
	f.in.r.mu.Lock()
	f.in.texts = p.Texts
	f.in.r.mu.Unlock()
	f.meter, f.pending = meter{}, nil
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
	if f.failure() != nil {
		return
	}
	if f.conv != nil && f.conv.dead() {
		f.again()
	}
	undecided := f.cut == nil && f.conv == nil
	if undecided && (len(f.pending) > 0 || starts && u.Key == ts.OpenKey && !radio && f.prog.Video.Codec == ts.H264) {
		f.hold(u, starts)
		return
	}
	if starts {
		if want := f.judge(); undecided || want != f.needs {
			f.take(want)
		}
	}
	f.pass(u, starts)
}

// hold keeps back what follows an open key picture until it is clear whether a
// decoder can start there, which the next few pictures tell. It takes a third of
// a second of media at most, and saves a false start.
func (f *feed) hold(u *ts.Unit, starts bool) {
	if starts && len(f.pending) > 0 {
		f.settle()
		f.pass(u, starts)
		return
	}
	c := *u
	c.Raw = append([]byte(nil), u.Raw...)
	f.pending = append(f.pending, c)
	pictures := 0
	for _, p := range f.pending {
		if p.Kind == ts.Video {
			pictures++
		}
	}
	if pictures > 8 || len(f.pending) > 100 || f.src.VideoInfo().LooksBack {
		f.settle()
	}
}

// settle chooses the path and sends what was held down it.
func (f *feed) settle() {
	held := f.pending
	f.pending = nil
	f.take(f.judge())
	for i := range held {
		u := &held[i]
		f.pass(u, u.Kind == ts.Video && u.Key != ts.NotKey && u.Params)
	}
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

// judge decides what this stream needs before it goes to the disk. Every browser we care
// about plays 8-bit 4:2:0 progressive H.264 with AAC-LC. HEVC and Dolby sound play on some
// screens and are better there than anything made from them, so they are kept as they are and
// made into something else for the screens that need it (ways.go). Everything beyond is converted
// once, here, for all. Streams that look back past their key pictures play straight through but
// break when somebody rewinds or joins, so they are converted too when that is possible.
func (f *feed) judge() needs {
	v, a := f.src.VideoInfo(), f.src.AudioInfo()
	var n needs
	if f.prog.Video != nil {
		switch n.video = f.keyless || v.Interlaced || v.Chroma != 1; v.Codec {
		case ts.H264:
			n.video = n.video || v.Depth != 8 || (v.LooksBack || f.in.r.converts(f.in.src)) && f.in.r.cfg.FFmpeg != ""
		case ts.HEVC:
			n.video = n.video || v.Depth > 10
		default:
			n.video = true
		}
		if n.video && v.HDR {
			n.light = v.Transfer
		}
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
		f.cut.tap = &f.in.taps
		f.cut.Program(f.prog)
	case f.in.r.cfg.FFmpeg == "":
		f.fail(ErrNoConverter)
		return
	default:
		how = bySoftware
		if n.video && f.in.r.gpu() != "" && !f.noGPU {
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
