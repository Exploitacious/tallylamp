package film

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/media/mkv"
	"github.com/Exploitacious/tallylamp/internal/media/mp4"
	"github.com/Exploitacious/tallylamp/internal/media/vtt"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// How far the packager reads past what it was asked for before it concludes that
// something is not there.
const (
	probeSpan  = 3 * time.Second
	probeBytes = 16 << 20
	tailSpan   = 10 * time.Second
	tailBytes  = 48 << 20
	videoScale = 90000 // divides milliseconds and the usual frame rates
)

// matroska takes frames out of a Matroska file.
type matroska struct {
	h      *mkv.Header
	index  *index
	size   int64
	origin time.Duration // block time of the film's zero
	pic    *mkv.Track
	sounds bool // the file has sound to keep time by
	of     map[int]*mkv.Track
	zero   map[*mkv.Track]int64 // sound: tick of the track's first frame, the anchor of its frame grid
}

// openMKV reads the header, and the index too unless early is set: then the film
// starts from the frames at its head while the index, which sits at the far end
// of most files, follows. lasting outlives the call; lurk does too, and takes only
// what comes by itself.
func openMKV(src, lasting, lurk source, size int64, early bool) (*media, error) {
	h, err := mkv.ReadHeader(src)
	if err != nil {
		return nil, err
	}
	d := &matroska{h: h, index: newIndex(), size: size, of: map[int]*mkv.Track{}, zero: map[*mkv.Track]int64{}}
	m := &media{demux: d, index: d.index, info: model.FilmInfo{Container: "mkv"}, refused: h.Packed}
	var pic *track
	for _, t := range h.Tracks {
		p := mkvTrack(t)
		m.tracks = append(m.tracks, p)
		m.refused = m.refused || mkvStops(t)
		if t.Unreadable {
			continue
		}
		d.of[p.id] = t
		d.sounds = d.sounds || t.Kind == mkv.Audio
		if t.Kind == mkv.Video && (d.pic == nil || strings.Contains(d.pic.CodecID, "JPEG")) {
			d.pic = t
			pic = p
		}
	}
	m.keepOne(pic)
	if d.pic == nil {
		m.demux, m.index = nil, nil
		m.why = "there is no picture this server can take out of the file"
	} else if err := d.firstFrames(src, m); err != nil {
		return nil, err
	}
	m.origin = d.origin
	m.info.Duration = h.Duration - d.origin
	for _, c := range h.Chapters {
		m.info.Chapters = append(m.info.Chapters, model.Chapter{Start: max(c.Start-d.origin, 0).Seconds(), Name: clean(c.Name)})
	}
	if d.pic != nil {
		if f := d.pic.FrameDur; f > 0 {
			m.info.Quality.FPS = math.Round(1000/f.Seconds()) / 1000
		}
		if early && h.CuesAt() > 0 && h.Duration > 2*earlyStart {
			d.index.expect()
			go d.startEarly(lasting, lurk)
		} else if err := d.readIndex(src, lurk, m); err != nil {
			return nil, err
		}
	}
	m.info.Duration = max(m.info.Duration, 0)
	m.describe()
	return m, nil
}

// readIndex makes the list of cuts from the file's own index, or starts building
// one when there is none.
func (d *matroska) readIndex(src, lurk source, m *media) error {
	if err := d.h.ReadCues(src); err != nil {
		return fmt.Errorf("film: reading the index: %w", err)
	}
	points := d.cuePoints()
	if !d.enough(points) {
		go func() { d.follow(lurk, 0) }()
		return nil
	}
	if d.h.Duration == 0 {
		end, err := d.lastTime(src, points[len(points)-1].pos)
		if err != nil {
			return err
		}
		m.info.Duration = end
	}
	cuts := group(points, max(m.info.Duration, points[len(points)-1].at+time.Millisecond), 0, 0)
	cuts[0].start, cuts[0].pos = 0, d.h.FirstCluster
	d.index.measure(peak(cuts, d.size), false)
	d.index.add(cuts...)
	d.index.finish(nil)
	return nil
}

// earlyStart is how much film is cut from the head before the index is fetched:
// enough to play through the trip to the end of the file and back.
const earlyStart = 8 * time.Second

// startEarly cuts the first segments from the frames themselves, then gets the
// index and lists the rest. What was listed first stays as it is.
func (d *matroska) startEarly(src, lurk source) {
	open, n, more := d.follow(src, earlyStart)
	if !more {
		return
	}
	if err := d.h.ReadCues(src); err != nil {
		d.index.finish(fmt.Errorf("film: reading the index: %w", err))
		return
	}
	points := d.cuePoints()
	if !d.enough(points) {
		d.followFrom(lurk, open, n, 0)
		return
	}
	rest := []point{open}
	for _, p := range points {
		if p.at > open.at {
			rest = append(rest, p)
		}
	}
	cuts := group(rest, max(d.h.Duration-d.origin, rest[len(rest)-1].at+time.Millisecond), 0, n)
	d.index.measure(peak(cuts, d.size), false)
	d.index.add(cuts...)
	d.index.finish(nil)
}

// peak is the bit rate of the busiest cut.
func peak(cuts []cut, size int64) int64 {
	var top float64
	for i, c := range cuts {
		next := size
		if i+1 < len(cuts) {
			next = cuts[i+1].pos
		}
		if d := (c.end - c.start).Seconds(); d > 0.5 {
			top = max(top, float64(next-c.pos)*8/d)
		}
	}
	return int64(top)
}

var mkvCodecs = map[string]string{
	"V_MPEG4/ISO/AVC": "h264", "V_MPEGH/ISO/HEVC": "hevc", "V_AV1": "av1", "V_VP8": "vp8", "V_VP9": "vp9",
	"V_MPEG1": "mpeg1", "V_MPEG2": "mpeg2", "V_THEORA": "theora",
	"V_MPEG4/ISO/SP": "mpeg4", "V_MPEG4/ISO/ASP": "mpeg4", "V_MPEG4/ISO/AP": "mpeg4", "V_MPEG4/MS/V3": "msmpeg4",
	"A_AC3": "ac3", "A_EAC3": "eac3", "A_TRUEHD": "truehd", "A_MPEG/L3": "mp3", "A_MPEG/L2": "mp2", "A_MPEG/L1": "mp1",
	"A_OPUS": "opus", "A_VORBIS": "vorbis", "A_FLAC": "flac",
	"S_TEXT/UTF8": "srt", "S_TEXT/ASCII": "srt", "S_TEXT/ASS": "ass", "S_TEXT/SSA": "ass", "S_ASS": "ass", "S_SSA": "ass",
	"S_TEXT/WEBVTT": "webvtt", "D_WEBVTT/SUBTITLES": "webvtt", "D_WEBVTT/CAPTIONS": "webvtt",
	"S_HDMV/PGS": "pgs", "S_VOBSUB": "vobsub", "S_DVBSUB": "dvbsub", "S_HDMV/TEXTST": "textst",
}

func mkvCodec(t *mkv.Track) string {
	if c, ok := mkvCodecs[t.CodecID]; ok {
		return c
	}
	switch {
	case strings.HasPrefix(t.CodecID, "A_AAC"):
		return "aac"
	case strings.HasPrefix(t.CodecID, "A_AC3"):
		return "ac3"
	case strings.HasPrefix(t.CodecID, "A_DTS"):
		return "dts"
	case strings.HasPrefix(t.CodecID, "A_PCM"):
		return "pcm"
	case t.CodecID == "V_MS/VFW/FOURCC" && len(t.Private) >= 20:
		return strings.ToLower(clean(string(t.Private[16:20])))
	}
	return strings.ToLower(clean(t.CodecID))
}

func mkvTrack(t *mkv.Track) *track {
	p := &track{id: int(min(t.Number, math.MaxInt32)), codec: mkvCodec(t), lang: text.Lang(t.Lang), name: clean(t.Name), def: t.Default, forced: t.Forced, channels: t.Channels}
	p.num, p.sdh, p.aside = p.id, t.HearingImpaired, t.Commentary || t.VisualImpaired || commentary(p.name)
	p.unread = !mkvTakes(t)
	p.out = mp4.Out{ID: 1, Codec: p.codec, Lang: t.Lang}
	switch t.Kind {
	case mkv.Video:
		p.kind, p.out.Kind = mp4.Video, mp4.Video
		p.out.Timescale = videoScale
		p.out.Width, p.out.Height = t.Width, t.Height
		p.setVideo(t.Private)
		if t.ShowW > 0 && t.ShowH > 0 && p.out.Width > 0 && p.out.Height > 0 {
			p.out.SarNum, p.out.SarDen = ratio(t.ShowW*p.out.Height, t.ShowH*p.out.Width)
		}
		if t.Transfer > 0 || t.Primaries > 0 {
			p.video.Color = mp4.Color{Primaries: t.Primaries, Transfer: t.Transfer, Matrix: t.Matrix, Full: t.FullRange}
			p.out.Color = p.video.Color
		}
		p.video.Interlaced = p.video.Interlaced || t.Interlaced
		p.out.Light = mp4.Light{Mastering: mp4.MasteringOf(t.Mastering, t.LightMost, t.LightLeast), Level: mp4.LevelOf(t.MaxCLL, t.MaxFALL), Dolby: t.Dolby}
	case mkv.Audio:
		p.kind, p.out.Kind = mp4.Audio, mp4.Audio
		p.out.Rate, p.out.Channels = int(t.Rate), t.Channels
		p.out.Timescale = uint32(max(t.Rate, 1))
		p.raw = raw{t.CodecID, t.Private, t.Rate}
		if p.codec == "aac" {
			p.setAAC(t.Private)
		}
	case mkv.Text:
		p.kind = mp4.Text
		switch p.codec {
		case "srt", "ass", "webvtt":
		default:
			p.picture = true
		}
	}
	return p
}

// commentary: many files only say it in the track's name.
func commentary(name string) bool { return strings.Contains(strings.ToLower(name), "commentary") }

// setVideo reads the decoder configuration. A codec it cannot read stays
// unpackable, which sends the film to ffmpeg.
func (t *track) setVideo(conf []byte) {
	var c mp4.VideoConfig
	var err error
	switch t.codec {
	case "h264":
		c, err = mp4.ParseAVCC(conf)
	case "hevc":
		c, err = mp4.ParseHVCC(conf)
	case "av1":
		c, err = mp4.ParseAV1C(conf)
	default:
		return
	}
	if err != nil {
		return
	}
	t.video, t.str, t.out.Color = c, c.String, c.Color
	if c.Width > 0 {
		t.out.Width, t.out.Height = c.Width, c.Height
	}
	if c.SarNum > 0 {
		t.out.SarNum, t.out.SarDen = c.SarNum, c.SarDen
	}
	if c.Complete {
		t.out.Config = conf
	}
}

// lightless says that the picture is HDR and the file does not say how it was made; its
// first keyframe may.
func (t *track) lightless() bool {
	return t.codec == "hevc" && t.packable() && t.video.Color.Transfer == 16 && (len(t.out.Light.Mastering) == 0 || len(t.out.Light.Level) == 0)
}

func (t *track) setAAC(asc []byte) {
	c, err := mp4.ParseASC(asc)
	if err != nil {
		if asc, err = mp4.ASC(t.out.Rate, t.out.Channels); err != nil {
			return
		}
		if c, err = mp4.ParseASC(asc); err != nil {
			return
		}
	}
	t.frame = int64(c.Frame)
	t.out.Rate, t.out.Timescale = c.Rate, uint32(c.Rate)
	if c.Channels > 0 {
		t.channels, t.out.Channels = c.Channels, c.Channels
	}
	// Only what browsers decode: plain AAC and its two high-efficiency forms,
	// with a channel layout the configuration names.
	if (c.Object == 2 || c.Object == 5 || c.Object == 29) && c.Channels > 0 {
		t.str = fmt.Sprintf("mp4a.40.%d", c.Object)
		t.out.Config = asc
	}
}

func ratio(a, b int) (int, int) {
	x, y := a, b
	for y != 0 {
		x, y = y, x%y
	}
	if x == 0 {
		return 0, 0
	}
	a, b = a/x, b/x
	if d := float64(a) / float64(b); d > 0.995 && d < 1.005 { // rounding in the file, not a shape
		return 1, 1
	}
	return a, b
}

// firstFrames looks at the start of the clusters for what the header leaves out:
// where time starts, sound configurations and HEVC parameter sets.
func (d *matroska) firstFrames(src source, m *media) error {
	missing := map[*mkv.Track]*track{}
	for _, t := range m.tracks {
		if x := d.of[t.id]; x != nil && (x == d.pic || x.Kind == mkv.Audio) {
			missing[x] = t
		}
	}
	first := time.Duration(math.MaxInt64)
	pic := first
	began := time.Duration(0)
	scan := d.h.Scan(src, d.h.FirstCluster)
	for len(missing) > 0 {
		b, err := scan.Next(func(b *mkv.Block) mkv.Want {
			if first != math.MaxInt64 && b.Time-began > probeSpan || scan.Pos()-d.h.FirstCluster > probeBytes {
				return mkv.Stop
			}
			t := missing[b.Track]
			if t == nil || b.Track == d.pic && !b.Key {
				return mkv.Skip
			}
			if t.packable() && t.codec != "h264" && !t.lightless() { // everything about it is known
				return mkv.Bare
			}
			return mkv.Take
		})
		if err == io.EOF || errors.Is(err, mkv.ErrStop) || errors.Is(err, io.ErrUnexpectedEOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("film: reading the first frames: %w", err)
		}
		t := missing[b.Track]
		delete(missing, b.Track)
		if first == math.MaxInt64 {
			began = b.Time
		}
		first = min(first, b.Time)
		if b.Track == d.pic {
			pic = b.Time
			if t.codec == "h264" && len(b.Frames) > 0 {
				m.leans.Store(saysOpen(b.Frames[0]))
			}
			if t.codec == "hevc" && !t.packable() && len(b.Frames) > 0 {
				if conf, err := mp4.CompleteHVCC(d.pic.Private, b.Frames[0]); err == nil {
					t.setVideo(conf)
				}
			}
			if t.lightless() && len(b.Frames) > 0 {
				t.out.Light = t.out.Light.Fill(mp4.HEVCLight(t.out.Config, b.Frames[0]))
			}
			continue
		}
		if (t.codec == "ac3" || t.codec == "eac3") && len(b.Frames) > 0 {
			if _, conf, n, err := mp4.AC3Config(b.Frames[0]); err == nil {
				t.out.Config, t.frame = conf, int64(n)
				t.str = map[string]string{"ac3": "ac-3", "eac3": "ec-3"}[t.codec]
			}
		} else if t.frame == 0 && len(b.Frames) > 0 {
			t.frame = frameLength(t.codec, b.Frames[0], b.Track.Private, t.out.Rate)
		}
		d.zero[b.Track] = int64(b.Time) // made a tick below, once time has a start
	}
	switch {
	case pic < 0:
		d.origin = pic
	case first != math.MaxInt64 && first >= time.Second: // cut out of something longer
		d.origin = first
	}
	for x, at := range d.zero {
		for _, t := range m.tracks {
			if d.of[t.id] == x {
				d.zero[x] = ticks(time.Duration(at)-d.origin, t.out.Timescale)
			}
		}
	}
	return nil
}

// saysOpen looks for the note x264 leaves in a film's first picture about how it
// was made. Other encoders say nothing; what their keyframes are like shows when
// the first segments are made.
func saysOpen(picture []byte) bool {
	note := picture[:min(len(picture), 4096)]
	return bytes.Contains(note, []byte("x264 - core")) && bytes.Contains(note, []byte(" open_gop=1"))
}

// cuePoints returns the keyframes the file's index lists.
func (d *matroska) cuePoints() []point {
	var out []point
	for _, c := range d.h.Cues {
		if c.Track != d.pic.Number || c.Cluster < d.h.FirstCluster || c.Cluster >= d.size {
			continue
		}
		p := point{at: c.Time - d.pic.Delay - d.origin, pos: c.Cluster}
		if n := len(out); n > 0 && (p.at <= out[n-1].at || p.pos < out[n-1].pos) {
			continue
		}
		out = append(out, p)
	}
	return out
}

// enough says whether an index is dense enough to seek by.
func (d *matroska) enough(points []point) bool {
	if len(points) == 0 {
		return false
	}
	span := d.h.Duration - d.origin
	return span <= coarseGap || span/time.Duration(len(points)) <= coarseGap
}

// lastTime finds where the film ends by reading its last stretch.
func (d *matroska) lastTime(src source, from int64) (time.Duration, error) {
	scan := d.h.Scan(src, from)
	var end time.Duration
	for {
		b, err := scan.Next(func(*mkv.Block) mkv.Want { return mkv.Bare })
		if err == io.EOF || errors.Is(err, io.ErrUnexpectedEOF) {
			return end, nil
		}
		if err != nil {
			return 0, fmt.Errorf("film: finding the end: %w", err)
		}
		end = max(end, b.Time-d.origin+max(b.Dur, b.Track.FrameDur))
	}
}

// follow builds the index from the frames, as their bytes arrive. With enough set
// it stops once that much film is cut and enough of what follows is here to
// finish the last segment; it returns the keyframe the next cut starts at, how
// many cuts there are, and whether more should follow.
func (d *matroska) follow(src source, enough time.Duration) (open point, n int, more bool) {
	return d.followFrom(src, point{at: -1, pos: d.h.FirstCluster}, 0, enough)
}

func (d *matroska) followFrom(src source, open point, n int, enough time.Duration) (point, int, bool) {
	scan := d.h.Scan(src, open.pos)
	var end time.Duration
	for {
		b, err := scan.Next(func(*mkv.Block) mkv.Want { return mkv.Bare })
		if err != nil {
			if err == io.EOF || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, mkv.ErrDamaged) {
				err = nil // as far as anyone can go
				if open.at >= 0 {
					d.index.add(cut{start: open.at, end: max(end, open.at+time.Millisecond), pos: open.pos})
				}
			}
			d.index.finish(err)
			return open, n, false
		}
		at := b.Time - d.origin
		end = max(end, at+max(b.Dur, b.Track.FrameDur))
		if enough > 0 && open.at >= enough && b.Track != d.pic && at >= open.at {
			return open, n, true
		}
		if b.Track != d.pic || !b.Key || at <= open.at {
			continue
		}
		if open.at < 0 {
			open.at = 0
			continue
		}
		if !long(n, at-open.at) {
			continue
		}
		d.index.add(cut{start: open.at, end: at, pos: open.pos})
		n++
		open = point{at: at, pos: b.Cluster}
		if enough > 0 && open.at >= enough && !d.sounds {
			return open, n, true
		}
	}
}

// segment returns cut k and whether it is the last one of the film.
func (d *matroska) segment(k int) (c cut, last bool, err error) {
	cuts, done, _ := d.index.list()
	if k < 0 || k >= len(cuts) {
		return cut{}, false, errNoSegment
	}
	return cuts[k], done && k == len(cuts)-1, nil
}

var errNoSegment = errors.New("film: no such segment")

func (d *matroska) ready() error { return nil }

func (d *matroska) frames(ctx context.Context, src source, k int, want want) (video, sound []frame, err error) {
	c, last, err := d.segment(k)
	if err != nil {
		return nil, nil, err
	}
	var snd *mkv.Track
	if want.sound != nil {
		if snd = d.of[want.sound.id]; snd == nil {
			return nil, nil, errNoSegment
		}
	}
	var blocks []*mkv.Block // sound
	inside, pictureDone, soundDone := false, !want.video, snd == nil
	from, to := c.start-want.lead, c.end+want.trail
	var pastPos int64
	var beyond time.Duration
	var room weight
	scan := d.h.Scan(src, c.pos)
	for !pictureDone || !soundDone {
		b, err := scan.Next(func(b *mkv.Block) mkv.Want {
			at := b.Time - d.origin
			beyond = max(beyond, at)
			if b.Track == d.pic && want.video && !pictureDone {
				if !inside {
					inside = at == c.start || b.Key && (at >= c.start || k == 0)
				} else if !last && at >= c.end && (b.Key || at == c.end) {
					pictureDone = true
					pastPos = b.Pos
				}
				if inside && !pictureDone {
					return mkv.Take
				}
			}
			if b.Track == snd && !soundDone {
				switch {
				case !last && at >= to:
					soundDone = true
				case at >= from || k == 0:
					return mkv.Take
				}
			}
			if pictureDone && (soundDone || !last && beyond > to+tailSpan || pastPos > 0 && b.Pos-pastPos > tailBytes) {
				return mkv.Stop
			}
			return mkv.Skip
		})
		if err == io.EOF || errors.Is(err, mkv.ErrStop) || (errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, mkv.ErrDamaged)) && last {
			break
		}
		if err != nil {
			return nil, nil, err
		}
		if err := room.block(b); err != nil {
			return nil, nil, err
		}
		if b.Track == snd {
			blocks = append(blocks, b)
			// Sound that certainly reaches the end needs no look at what follows.
			if !last && b.Time-d.origin+d.span(b, want.sound)-timeJitter >= to {
				soundDone = true
			}
			continue
		}
		for _, f := range b.Frames {
			video = append(video, frame{at: ticks(b.Time-d.origin, videoScale), key: b.Key, data: f})
		}
	}
	if want.video && len(video) == 0 {
		return nil, nil, fmt.Errorf("film: no picture where the index says segment %d is", k)
	}
	if snd != nil {
		if k > 0 {
			early, err := d.before(ctx, src, k, snd, want, blocks)
			if err != nil {
				return nil, nil, err
			}
			blocks = append(early, blocks...)
		}
		sound = d.steady(blocks, snd, want.sound)
		if want.lead == 0 && want.trail == 0 {
			sound = fromZero(sound)
		}
	}
	return video, sound, nil
}

// span is how long a block of sound lasts.
func (d *matroska) span(b *mkv.Block, t *track) time.Duration {
	if b.Dur > 0 {
		return b.Dur
	}
	return time.Duration(len(b.Frames)) * d.frameDur(b.Track, t)
}

func (d *matroska) frameDur(x *mkv.Track, t *track) time.Duration {
	if t.frame > 0 {
		return dur(t.frame, t.out.Timescale)
	}
	return x.FrameDur
}

// before returns the sound that belongs to segment k but sits in the file ahead
// of its first picture. The sound of the segment itself must be complete, so it
// waits for those bytes; a mere lead-in is taken only if it is here.
func (d *matroska) before(ctx context.Context, src source, k int, snd *mkv.Track, want want, have []*mkv.Block) ([]*mkv.Block, error) {
	c, _, err := d.segment(k)
	if err != nil {
		return nil, err
	}
	prev, _, err := d.segment(k - 1)
	if err != nil {
		return nil, err
	}
	reach := c.end
	if len(have) > 0 {
		reach = have[0].Time - d.origin
	}
	block := d.frameDur(snd, want.sound)
	if len(have) > 0 {
		block = d.span(have[0], want.sound)
	}
	from := c.start - want.lead
	switch {
	case reach-c.start >= block+timeJitter:
	case want.lead > 0 && reach-from >= block+timeJitter:
		src = src.still()
	default:
		return nil, nil
	}
	var out []*mkv.Block
	var room weight
	scan := d.h.Scan(src, prev.pos)
	for {
		b, err := scan.Next(func(b *mkv.Block) mkv.Want {
			if b.Pos >= c.pos {
				return mkv.Stop
			}
			if at := b.Time - d.origin; b.Track == snd && at >= from && at < reach {
				return mkv.Take
			}
			return mkv.Skip
		})
		if err == io.EOF || errors.Is(err, mkv.ErrStop) || errors.Is(err, ErrNotHere) {
			return out, nil
		}
		if err == nil {
			err = room.block(b)
		}
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
}

// steady turns blocks of sound into frames on the track's own frame grid. File
// times are rounded to a millisecond; the grid takes the rounding out, so that
// segments made apart meet exactly.
func (d *matroska) steady(blocks []*mkv.Block, x *mkv.Track, t *track) []frame {
	scale := t.out.Timescale
	step := t.frame
	if step == 0 {
		step = ticks(x.FrameDur, scale)
	}
	var out []frame
	next := int64(math.MinInt64)
	jitter := ticks(timeJitter, scale)
	for _, b := range blocks {
		at := ticks(b.Time-d.origin, scale)
		if step == 0 {
			if n := int64(len(b.Frames)); n > 0 {
				step = ticks(b.Dur, scale) / n
			}
		}
		for i, f := range b.Frames {
			want := at + int64(i)*step
			switch { // the grid wins over a rounded time, a real jump over the grid
			case next == math.MinInt64:
				if zero, ok := d.zero[x]; ok && step > 0 {
					if g := zero + roundDiv(want-zero, step)*step; abs(g-want) <= jitter {
						want = g
					}
				}
			case abs(want-next) <= max(step/4, jitter) || want < next:
				want = next
			}
			if n := len(out); n > 0 && want > out[n-1].at {
				out[n-1].dur = want - out[n-1].at // a hole in the sound stretches the frame before it
			}
			out = append(out, frame{at: want, dur: step, key: true, data: f})
			next = want + step
		}
	}
	return out
}

// fromZero drops what would be heard before the film starts: the samples an
// encoder puts in front of the first real one.
func fromZero(fs []frame) []frame {
	for len(fs) > 0 && fs[0].at+fs[0].dur <= 0 {
		fs = fs[1:]
	}
	if len(fs) > 0 && fs[0].at < 0 {
		fs[0].dur += fs[0].at
		fs[0].at = 0
	}
	return fs
}

func roundDiv(a, b int64) int64 {
	if a < 0 {
		return -((-a + b/2) / b)
	}
	return (a + b/2) / b
}

func abs(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func (d *matroska) text(ctx context.Context, src source, k int, t *track) ([]vtt.Cue, error) {
	c, last, err := d.segment(k)
	if err != nil {
		return nil, err
	}
	x := d.of[t.id]
	if x == nil {
		return nil, errNoSegment
	}
	var out []vtt.Cue
	var room weight
	collect := func(src source, from, until int64) error {
		past := int64(0)
		scan := d.h.Scan(src, from)
		for {
			b, err := scan.Next(func(b *mkv.Block) mkv.Want {
				if until > 0 && b.Pos >= until {
					return mkv.Stop
				}
				at := b.Time - d.origin
				if b.Track == x {
					if at < c.end || last {
						return mkv.Take
					}
					return mkv.Skip
				}
				// Text sits beside the sound and picture of its moment: once
				// both have passed the end, no more will come.
				switch {
				case last || at < c.end:
				case b.Track == d.pic && past == 0:
					past = b.Pos
				case past > 0 && (b.Track.Kind == mkv.Audio || !d.sounds || b.Pos-past > tailBytes):
					return mkv.Stop
				}
				return mkv.Skip
			})
			if err == io.EOF || errors.Is(err, mkv.ErrStop) || (errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, mkv.ErrDamaged)) && last {
				return nil
			}
			if err == nil {
				err = room.block(b)
			}
			if err != nil {
				return err
			}
			if q, ok := cueOf(t.codec, b); ok {
				q.Start, q.End = q.Start-d.origin, q.End-d.origin
				if q.End > c.start && (q.Start < c.end || last) {
					out = append(out, q)
				}
			}
		}
	}
	// A line that began in the segment before is still on screen. It is shown
	// when those bytes are here; a seek does not wait for them.
	if k > 0 {
		prev, _, err := d.segment(k - 1)
		if err != nil {
			return nil, err
		}
		if err := collect(src.still(), prev.pos, c.pos); err != nil && !errors.Is(err, ErrNotHere) {
			return nil, err
		}
	}
	if err := collect(src, c.pos, 0); err != nil {
		return nil, err
	}
	return tidy(out), nil
}

// tidy drops repeats and empty lines. Styled subtitles draw one line several
// times to give it an outline.
func tidy(cues []vtt.Cue) []vtt.Cue {
	type key struct {
		start time.Duration
		text  string
	}
	seen := map[key]bool{}
	out := cues[:0]
	for _, c := range cues {
		if k := (key{c.Start, c.Text}); c.Text != "" && !seen[k] {
			seen[k] = true
			out = append(out, c)
		}
	}
	return out
}

const defaultCue = 3 * time.Second // for a line that does not say when it ends

func cueOf(codec string, b *mkv.Block) (vtt.Cue, bool) {
	if len(b.Frames) == 0 {
		return vtt.Cue{}, false
	}
	c := vtt.Cue{Start: b.Time, End: b.Time + b.Dur}
	if b.Dur <= 0 {
		c.End = b.Time + defaultCue
	}
	data := b.Frames[0]
	switch codec {
	case "srt":
		c.Text, c.Top = vtt.SRT(data)
	case "ass":
		c.Text, c.Top = vtt.ASS(data)
	case "webvtt":
		if strings.HasPrefix(b.Track.CodecID, "D_WEBVTT") { // the old form carries the id and settings in front
			for range 2 {
				_, data, _ = bytes.Cut(data, []byte("\n"))
			}
		}
		c.Text = vtt.WebVTT(data)
	}
	return c, c.Text != ""
}
