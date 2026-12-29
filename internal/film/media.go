package film

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Exploitacious/tallylamp/internal/media/mkv"
	"github.com/Exploitacious/tallylamp/internal/media/mp4"
	"github.com/Exploitacious/tallylamp/internal/media/ts"
	"github.com/Exploitacious/tallylamp/internal/media/vtt"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// media is what is known about a film's insides, shared by everyone watching it.
type media struct {
	info   model.FilmInfo
	tracks []*track      // every track, in file order; ids match info.Tracks
	demux  demuxer       // nil when only ffmpeg can take the file apart
	index  *index        // nil together with demux
	why    string        // in plain words, when demux is nil
	origin time.Duration // the file's own time at the start of the film
	tag    string        // MP4: the four letters of the picture's description, when a browser can open the file itself

	// refused says that a player that opens the file stops before the first picture (reads.go).
	refused bool

	// leans is set for H.264 whose keyframes are followed by pictures that need
	// the group before (open groups of pictures). Chrome stops with an error
	// when it starts decoding at such a keyframe, as every seek does.
	leans atomic.Bool
}

// track is one track as the packager sees it.
type track struct {
	id       int
	kind     mp4.Kind
	codec    string
	lang     string // BCP 47 or ISO 639
	name     string
	def      bool
	forced   bool
	picture  bool    // subtitles stored as pictures
	out      mp4.Out // how to write it; Config is empty when this server cannot
	str      string  // RFC 6381
	frame    int64   // sound: length of a frame in out.Timescale units
	channels int
	video    mp4.VideoConfig
	raw      raw
	num      int    // the number the file itself gives it, which its player knows it by
	role     string // whom it is for, as in model.Track
	unread   bool   // the reader of a player that opens the file finds no such track (reads.go)
}

// raw is how a sound track is named and configured in Matroska, the wrapping its
// frames go to ffmpeg in. id is empty when they cannot.
type raw struct {
	id      string
	private []byte
	rate    float64
}

// aside says that nobody means this track who has not asked for it: a commentary, or the picture described.
func (t *track) aside() bool { return t.role == ts.Commentary || t.role == ts.Described }

// roleOf is whom a track is for, by what the file marks and by its name: many say only there that it
// is a commentary.
func roleOf(name string, commentary, described, hearing bool) string {
	switch {
	case commentary || strings.Contains(strings.ToLower(name), "commentary"):
		return ts.Commentary
	case described:
		return ts.Described
	case hearing:
		return ts.ForHearing
	}
	return ""
}

// packable says whether the track's frames can go into a segment untouched.
func (t *track) packable() bool { return len(t.out.Config) > 0 }

// frame is one coded frame. Times are in the track's output timescale and count
// from the start of the film.
type frame struct {
	at   int64
	dur  int64 // zero when unknown
	key  bool
	data []byte
}

// demuxer takes frames out of a file. What it returns is a pure function of the
// file's bytes: the same arguments give the same frames whenever they are asked.
type demuxer interface {
	// ready prepares for the calls below: it makes the list of cuts, or starts it.
	ready() error
	// frames returns what want asks for of segment k: video in decode order,
	// sound in time order.
	frames(ctx context.Context, src source, k int, want want) (video, sound []frame, err error)
	// text returns the cues of a track that are on screen during segment k.
	text(ctx context.Context, src source, k int, t *track) ([]vtt.Cue, error)
}

// want is what to take out of a segment.
type want struct {
	video bool
	sound *track
	// lead and trail stretch the sound beyond the segment, for a decoder to
	// warm up and an encoder to look ahead. Lead is taken only from bytes that
	// are here already. With either, frames before the film's zero stay in.
	lead, trail time.Duration
}

// source reads the house copy on behalf of one request.
type source interface {
	mkv.Source
	ReadAt(p []byte, off int64) (int, error)
	still() source // fails with ErrNotHere instead of waiting
}

// cut is one segment: from a keyframe up to the next cut.
type cut struct {
	start, end  time.Duration
	pos         int64 // where to begin reading
	first, last int   // MP4: samples of the video track, half open
}

// index is the list of cuts. It is complete at once when the file has an index,
// and grows as bytes arrive when it does not.
type index struct {
	mu   sync.Mutex
	cuts []cut
	done bool
	err  error         // why it stopped before the end; then done stays false for readers
	more chan struct{} // closed and replaced when something changed
	soon bool          // the file has an index and it is on its way
	peak int64         // bits per second of the busiest segment, 0 when unknown
	// closed says whether every cut can be decoded without the one before.
	// Unknown counts as no.
	closed bool
}

func newIndex() *index { return &index{more: make(chan struct{})} }

func (x *index) add(cuts ...cut) {
	x.mu.Lock()
	x.cuts = append(x.cuts, cuts...)
	close(x.more)
	x.more = make(chan struct{})
	x.mu.Unlock()
}

func (x *index) finish(err error) {
	x.mu.Lock()
	x.done, x.err = true, err
	close(x.more)
	x.more = make(chan struct{})
	x.mu.Unlock()
}

// expect says that the list will be whole soon.
func (x *index) expect() {
	x.mu.Lock()
	x.soon = true
	x.mu.Unlock()
}

func (x *index) expected() bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.soon && !x.done
}

func (x *index) measure(peak int64, closed bool) {
	x.mu.Lock()
	x.peak, x.closed = peak, closed
	x.mu.Unlock()
}

func (x *index) measured() (peak int64, closed bool) {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.peak, x.closed
}

// covers returns the cuts when they reach the moment at.
func (x *index) covers(at time.Duration) ([]cut, bool) {
	cuts, done, _ := x.list()
	return cuts, len(cuts) > 0 && (done || at < cuts[len(cuts)-1].end)
}

// list returns the cuts so far. The slice is only ever appended to.
func (x *index) list() (cuts []cut, done bool, more <-chan struct{}) {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.cuts, x.done && x.err == nil, x.more
}

func (x *index) broken() error {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.err
}

// atLeast waits until there are n cuts or the index is complete.
func (x *index) atLeast(ctx context.Context, n int) ([]cut, bool, error) {
	for {
		cuts, done, more := x.list()
		if done && len(cuts) == 0 {
			return nil, true, errors.New("film: no pictures in the file")
		}
		if len(cuts) >= n || done {
			return cuts, done, nil
		}
		if err := x.broken(); err != nil {
			return nil, false, err
		}
		select {
		case <-more:
		case <-ctx.Done():
			return nil, false, context.Cause(ctx)
		}
	}
}

// find returns the cut that shows the moment at.
func find(cuts []cut, at time.Duration) int {
	i := sort.Search(len(cuts), func(i int) bool { return cuts[i].start > at })
	return max(i-1, 0)
}

// Segment lengths. The first few are short so the picture comes fast.
const (
	quickCuts  = 3
	quickCut   = 2 * time.Second
	normalCut  = 4 * time.Second
	coarseGap  = 90 * time.Second // an index sparser than this is no index
	timeJitter = 1500 * time.Microsecond
)

// long says whether a segment that would be the nth is long enough to end.
func long(n int, d time.Duration) bool {
	if n < quickCuts {
		return d >= quickCut
	}
	return d >= normalCut
}

// point is a keyframe: when it is shown and where reading for it begins.
type point struct {
	at     time.Duration
	pos    int64
	sample int
}

// group turns keyframes into cuts that follow n earlier ones.
func group(points []point, end time.Duration, samples, n int) []cut {
	var cuts []cut
	start := 0
	for i := 1; i <= len(points); i++ {
		if i < len(points) && !long(n+len(cuts), points[i].at-points[start].at) {
			continue
		}
		c := cut{start: points[start].at, end: end, pos: points[start].pos, first: points[start].sample, last: samples}
		if i < len(points) {
			c.end, c.last = points[i].at, points[i].sample
		}
		cuts = append(cuts, c)
		start = i
	}
	return cuts
}

// ticks converts a time to a timescale.
func ticks(d time.Duration, scale uint32) int64 {
	return mp4.Rescale(int64(d), int64(scale), int64(time.Second))
}

func dur(t int64, scale uint32) time.Duration {
	return time.Duration(mp4.Rescale(t, int64(time.Second), int64(scale)))
}

// mediaCache keeps a film's index while someone has it open.
type mediaCache struct {
	turn chan struct{} // held by whoever is reading the index
	m    *media
	stop context.CancelFunc
}

// drop forgets the index. Called with the file's lock held.
func (c *mediaCache) drop() {
	if c.stop != nil {
		c.stop()
	}
	*c = mediaCache{turn: c.turn}
}

// probe learns what a film is made of, for a viewer who starts at at. The first
// caller reads the index, the others wait for it.
func (r *Reader) probe(ctx context.Context, h how, at time.Duration) (*media, error) {
	f := r.f
	f.mu.Lock()
	if f.media.turn == nil {
		f.media.turn = make(chan struct{}, 1)
	}
	turn := f.media.turn
	f.mu.Unlock()
	select {
	case turn <- struct{}{}:
	case <-ctx.Done():
		return nil, context.Cause(ctx)
	}
	defer func() { <-turn }()

	f.mu.Lock()
	m := f.media.m
	same := f.epoch == r.epoch
	f.mu.Unlock()
	if !same {
		return nil, ErrChanged
	}
	if m != nil {
		return m, nil
	}
	life, stop := context.WithCancel(f.s.ctx)
	m, err := r.inspect(ctx, life, h, at)
	f.mu.Lock()
	defer f.mu.Unlock()
	if err == nil && f.epoch != r.epoch {
		err = ErrChanged
	}
	if err != nil {
		stop()
		return nil, err
	}
	f.media.m, f.media.stop = m, stop
	if f.s.opt.OnInfo != nil && f.of != model.UnsureFile {
		go f.s.opt.OnInfo(f.src, m.info)
	}
	return m, nil
}

// inspect reads the head of the file, and its index wherever that is. life ends
// when the last viewer leaves.
func (r *Reader) inspect(ctx, life context.Context, h how, at time.Duration) (*media, error) {
	src := r.source(ctx, h)
	size, err := r.size(ctx, h)
	if err != nil {
		return nil, err
	}
	var head [12]byte
	if _, err := src.ReadAt(head[:], 0); err != nil {
		return nil, err
	}
	var m *media
	switch {
	case head[0] == 0x1A && head[1] == 0x45:
		// A player that opens the file itself wants the index before the first picture, so
		// nothing is cut from the head for it.
		early := h == pullIt && at < quickCut && !r.direct
		m, err = openMKV(src, r.lasting(life, insist), r.lasting(life, passive), size, early)
	case slices.Contains([]string{"ftyp", "moov", "mdat", "free", "skip", "wide", "pnot"}, string(head[4:8])):
		m, err = openMP4(src, size)
	default:
		m, err = nil, errForeign
	}
	if errors.Is(err, errForeign) || errors.Is(err, mkv.ErrNotMKV) || errors.Is(err, mp4.ErrNotMP4) {
		if h == noWait && r.f.missing() {
			return nil, ErrNotHere
		}
		m, err = r.ffprobe(ctx, size)
	}
	if err != nil {
		return nil, err
	}
	// A transport stream in packets of 192 bytes, as discs have it, is unknown to Media3.
	m.refused = m.refused || m.info.Container == "mpegts" && head[0] != 0x47 && head[4] == 0x47
	m.info.Bytes = size
	m.info.Seconds = m.info.Duration.Seconds()
	if q := &m.info.Quality; q.Kbps == 0 && m.info.Seconds > 0 {
		q.Kbps = int(float64(size) * 8 / m.info.Seconds / 1000)
	}
	m.info.Quality.Measured = true
	return m, nil
}

var errForeign = errors.New("film: a container only ffmpeg reads")

// describe fills the parts of FilmInfo that come from the tracks.
func (m *media) describe() {
	for _, t := range m.tracks {
		kind := ""
		switch {
		case t.kind == mp4.Video:
			kind = "video"
		case t.kind == mp4.Audio:
			kind = "audio"
		case t.picture:
			kind = "image"
		case t.kind == mp4.Text:
			kind = "text"
		default:
			continue
		}
		m.info.Tracks = append(m.info.Tracks, model.Track{ID: t.id, Kind: kind, Codec: t.codec, Lang: t.lang, Name: t.name, Default: t.def, Forced: t.forced, Channels: t.channels})
	}
	q := &m.info.Quality
	if v := m.first(mp4.Video); v != nil {
		q.Video, q.Width, q.Height = v.codec, v.out.Width, v.out.Height
		q.HDR, q.Interlace = v.video.Color.HDR(), v.video.Interlaced
		q.FPS = cmp.Or(q.FPS, v.video.FPS)
		q.Range, q.DV, q.Depth = dynamics(v), v.out.Light.Profile(), v.video.Depth
		q.HDR = q.HDR || q.DV > 0
	}
	if a := m.first(mp4.Audio); a != nil {
		q.Audio, q.Channels = a.codec, a.channels
	}
}

// keepOne makes t the only picture: cover art and second angles come as further
// tracks, and nothing here can show them.
func (m *media) keepOne(t *track) {
	for _, x := range m.tracks {
		if x.kind == mp4.Video && x != t {
			x.kind = mp4.Other
		}
	}
}

// first returns the default track of a kind, or the first one.
func (m *media) first(k mp4.Kind) *track {
	var first *track
	for _, t := range m.tracks {
		if t.kind != k || t.picture {
			continue
		}
		if t.def {
			return t
		}
		if first == nil {
			first = t
		}
	}
	return first
}

// of lists the tracks of a kind that can be offered.
func (m *media) of(k mp4.Kind) []*track {
	var out []*track
	for _, t := range m.tracks {
		if t.kind == k && !t.picture {
			out = append(out, t)
		}
	}
	return out
}

// clean makes a name from a file fit for a playlist and a menu.
func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == '"' || r == 0x7F || r >= 0x2028 && r <= 0x202E || r >= 0x2066 && r <= 0x2069 {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(s, ""))
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 80 {
		s = strings.TrimSpace(string(r[:80]))
	}
	return s
}
