package film

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/Exploitacious/tallylamp/internal/media/mp4"
	"github.com/Exploitacious/tallylamp/internal/media/vtt"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// isom takes frames out of an MP4 file. Its sample tables are expanded only when
// the film is packaged, since most MP4 films play as they are, and those of a sound
// or of subtitles only when somebody asks for them.
type isom struct {
	of     map[int]*mp4.Track
	pic    *mp4.Track
	size   int64
	claims int           // samples of all tracks, as the file has it
	origin time.Duration // normally zero; negative when pictures start before it
	index  *index

	once sync.Once
	err  error

	mu      sync.Mutex
	samples map[*mp4.Track][]mp4.SampleRef // the expanded tables
	held    int                            // samples in them
}

// Limits on the samples of all tracks of a file together. A film of four hours at 60
// pictures a second with eight languages has 6,300,000, of which a person who listens to
// one needs 1,500,000.
const (
	maxClaims = 12_000_000       // ffmpeg, which is given the same file, expands every table
	maxHeld   = mp4.MaxSamples   // at hand at once: 128 MB
	maxLength = 1000 * time.Hour // of a film, as in internal/media/mkv
)

var errLong = errors.New("film: the file says it is longer than any film")

func openMP4(src source, size int64) (*media, error) {
	x, err := mp4.Parse(src, size)
	if err != nil {
		return nil, err
	}
	if x.Duration > maxLength {
		return nil, errLong
	}
	d := &isom{of: map[int]*mp4.Track{}, size: size, index: newIndex(), samples: map[*mp4.Track][]mp4.SampleRef{}}
	m := &media{demux: d, index: d.index, info: model.FilmInfo{Container: "mp4", Duration: x.Duration}}
	var pic *track
	for i, t := range x.Tracks {
		d.claims += t.Count()
		if t.Kind == mp4.Other || t.Timescale == 0 {
			continue
		}
		p := mp4Track(t)
		p.id = i + 1
		p.num = cmp.Or(int(t.ID), p.id)
		m.tracks = append(m.tracks, p)
		if t.Encrypted {
			m.demux, m.index, m.why, m.tag = nil, nil, "the file is encrypted", ""
			break
		}
		d.of[p.id] = t
		if t.Kind == mp4.Video && d.pic == nil {
			d.pic, pic = t, p
			m.tag = t.Tag
			if t.Codec == "h264" {
				leans, err := t.Leans()
				if err != nil {
					return nil, err
				}
				m.leans.Store(leans)
			}
			if n := t.Count(); n > 1 && t.Duration > 0 {
				m.info.Quality.FPS = math.Round(float64(n)*float64(t.Timescale)/float64(t.Duration)*1000) / 1000
			}
		}
	}
	m.keepOne(pic)
	switch {
	case m.demux == nil:
	case x.Fragmented:
		m.demux, m.index, m.why = nil, nil, "the file has no index of its frames"
	case d.pic == nil:
		m.demux, m.index, m.why = nil, nil, "there is no picture this server can take out of the file"
	default:
		// A file tagged hev1 may keep its parameter sets among the pictures.
		// A bright picture may say only there how it was made.
		if v := pic; v.codec == "hevc" && (!v.packable() || v.lightless()) {
			if err := d.expand(); err != nil {
				return nil, err
			}
			s, err := d.refs(d.pic)
			if err != nil {
				return nil, err
			}
			if len(s) > 0 {
				fs, err := d.take(src, d.pic, s[:1])
				if err != nil {
					return nil, fmt.Errorf("film: reading the first picture: %w", err)
				}
				b := fs[0].data
				if conf, err := mp4.CompleteHVCC(d.pic.Config, b); err == nil {
					v.setVideo(conf)
				}
				v.out.Light = v.out.Light.Fill(mp4.HEVCLight(v.out.Config, b))
			}
		}
	}
	m.describe()
	return m, nil
}

func mp4Track(t *mp4.Track) *track {
	p := &track{kind: t.Kind, codec: t.Codec, lang: text.Lang(t.Lang), name: clean(t.Name), def: t.Enabled, channels: t.Channels}
	p.role, p.unread = roleOf(p.name, false, false, false), !mp4Takes(t)
	p.out = mp4.Out{ID: 1, Kind: t.Kind, Codec: t.Codec, Timescale: t.Timescale, Lang: t.Lang, Width: t.Width, Height: t.Height, Rate: t.Rate, Channels: t.Channels}
	switch t.Kind {
	case mp4.Video:
		p.setVideo(t.Config)
		p.out.Light = t.Light
		if t.SarNum > 0 && t.SarDen > 0 {
			p.out.SarNum, p.out.SarDen = t.SarNum, t.SarDen
		}
		if t.Color.Transfer > 0 && t.Color.Transfer != 2 {
			p.video.Color, p.out.Color = t.Color, t.Color
		}
	case mp4.Audio:
		switch t.Codec {
		case "aac":
			scale := p.out.Timescale
			p.setAAC(t.Config)
			// Keep the file's own clock: its times are exact.
			if p.out.Timescale != scale {
				p.frame = p.frame * int64(scale) / int64(p.out.Timescale)
				p.out.Timescale = scale
			}
		case "ac3", "eac3":
			p.out.Config = t.Config
			p.str = map[string]string{"ac3": "ac-3", "eac3": "ec-3"}[t.Codec]
		}
		if id := map[string]string{"aac": "A_AAC", "ac3": "A_AC3", "eac3": "A_EAC3", "dts": "A_DTS", "mp3": "A_MPEG/L3"}[t.Codec]; id != "" {
			p.raw = raw{id: id, rate: float64(t.Rate)}
			if t.Codec == "aac" {
				p.raw.private = t.Config
			}
		}
	case mp4.Text:
		if t.Codec != "tx3g" {
			p.picture = true // stpp, wvtt and picture tracks: nothing in films uses them
		}
	}
	return p
}

func (d *isom) ready() error { return d.expand() }

// expand builds the list of cuts, once. What the other tracks claim is checked, not made.
func (d *isom) expand() error {
	d.once.Do(func() {
		if d.claims > maxClaims {
			d.err = fmt.Errorf("film: %d samples are more than any film has", d.claims)
		}
		for _, t := range d.of {
			d.err = cmp.Or(d.err, t.Check())
		}
		if d.err == nil {
			d.err = d.cutUp()
		}
		d.index.finish(d.err)
	})
	return d.err
}

// refs returns the samples of a track, expanding its tables when they are not at hand.
// When too many are, all but those of the picture make room.
func (d *isom) refs(t *mp4.Track) ([]mp4.SampleRef, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if s, ok := d.samples[t]; ok {
		return s, nil
	}
	for x, s := range d.samples {
		if x != d.pic && d.held+t.Count() > maxHeld {
			delete(d.samples, x)
			d.held -= len(s)
		}
	}
	if d.held+t.Count() > maxHeld {
		return nil, errors.New("film: a longer film than fits in memory")
	}
	s, err := t.Samples()
	if err != nil {
		return nil, err
	}
	d.samples[t] = s
	d.held += len(s)
	return s, nil
}

func (d *isom) cutUp() error {
	s, err := d.refs(d.pic)
	if err != nil {
		return err
	}
	if len(s) == 0 {
		return errors.New("film: no pictures in the file")
	}
	scale := d.pic.Timescale
	if at := dur(s[0].PTS, scale); at < 0 || at >= time.Second {
		d.origin = at
	}
	n := 0
	for _, f := range s {
		if f.Key {
			n++
		}
	}
	keys := make([]point, 0, n)
	closed := true
	high := int64(math.MinInt64)
	end := int64(math.MinInt64)
	var key int64
	for i, f := range s {
		if f.Key {
			keys = append(keys, point{at: dur(f.PTS, scale) - d.origin, sample: i, pos: f.Offset})
			key = f.PTS
			if f.PTS < high { // shown before something ahead of it: not a clean start
				closed = false
			}
		} else if f.PTS < key {
			closed = false
		}
		high = max(high, f.PTS)
		end = max(end, f.PTS+int64(f.Dur))
	}
	if end/int64(scale) > int64(maxLength/time.Second) {
		return errLong
	}
	if len(keys) == 0 || keys[0].sample != 0 {
		return errors.New("film: the first picture is not a keyframe")
	}
	for i := 1; i < len(keys); i++ {
		if keys[i].at <= keys[i-1].at {
			return errors.New("film: keyframes out of order")
		}
	}
	cuts := group(keys, dur(end, scale)-d.origin, len(s), 0)
	cuts[0].start = 0 // playlist time and film time are the same thing
	var top float64
	for _, c := range cuts {
		var n int64
		for _, f := range s[c.first:c.last] {
			n += int64(f.Size)
		}
		if sec := (c.end - c.start).Seconds(); sec > 0.5 {
			top = max(top, float64(n)*8/sec)
		}
	}
	d.index.measure(int64(top), closed)
	d.index.add(cuts...)
	return nil
}

func (d *isom) segment(k int) (cut, error) {
	if err := d.expand(); err != nil {
		return cut{}, err
	}
	cuts, _, _ := d.index.list()
	if k < 0 || k >= len(cuts) {
		return cut{}, errNoSegment
	}
	return cuts[k], nil
}

func (d *isom) frames(_ context.Context, src source, k int, want want) (video, sound []frame, err error) {
	c, err := d.segment(k)
	if err != nil {
		return nil, nil, err
	}
	if want.video {
		pic, err := d.refs(d.pic)
		if err != nil {
			return nil, nil, err
		}
		if video, err = d.take(src, d.pic, pic[c.first:c.last]); err != nil {
			return nil, nil, err
		}
	}
	if want.sound != nil {
		t := d.of[want.sound.id]
		if t == nil {
			return nil, nil, errNoSegment
		}
		s, err := d.refs(t)
		if err != nil {
			return nil, nil, err
		}
		first, last := d.between(t, s, c.start, c.end+want.trail, k == 0, c.last == d.pic.Count())
		if sound, err = d.take(src, t, s[first:last]); err != nil {
			return nil, nil, err
		}
		if want.lead > 0 {
			from, _ := d.between(t, s, c.start-want.lead, c.end, k == 0, false)
			early, err := d.take(src.still(), t, s[from:first])
			if err != nil && !errors.Is(err, ErrNotHere) {
				return nil, nil, err
			}
			sound = append(early, sound...)
		}
		if want.lead == 0 && want.trail == 0 {
			sound = fromZero(sound)
		}
	}
	return video, sound, nil
}

// between returns the samples of a track shown from from up to to. The first
// segment takes everything before it as well, the last everything after.
func (d *isom) between(t *mp4.Track, s []mp4.SampleRef, from, to time.Duration, head, tail bool) (first, last int) {
	at := func(i int) time.Duration { return dur(s[i].PTS, t.Timescale) - d.origin }
	last = len(s)
	if !head {
		first = sort.Search(len(s), func(i int) bool { return at(i) >= from })
	}
	if !tail {
		last = sort.Search(len(s), func(i int) bool { return at(i) >= to })
	}
	return first, max(first, last)
}

const (
	joinGap = 128 << 10 // read through holes up to this size
	maxRead = 8 << 20
)

// take reads samples of a track. They lie in chunks between those of the others, so
// neighbors are read together.
func (d *isom) take(src source, t *mp4.Track, refs []mp4.SampleRef) ([]frame, error) {
	var room weight
	for _, r := range refs {
		if r.Offset < 0 || r.Offset > d.size-int64(r.Size) {
			return nil, errors.New("film: the index points past the end of the file")
		}
		if err := room.add(int64(r.Size)); err != nil {
			return nil, err
		}
	}
	out := make([]frame, len(refs))
	shift := ticks(d.origin, t.Timescale)
	order := make([]int, len(refs))
	for i, r := range refs {
		out[i] = frame{at: r.PTS - shift, dur: int64(r.Dur), key: r.Key}
		order[i] = i
	}
	slices.SortFunc(order, func(a, b int) int { return cmp.Compare(refs[a].Offset, refs[b].Offset) })
	for len(order) > 0 {
		start := refs[order[0]].Offset
		end := start
		n := 0
		for n < len(order) {
			r := refs[order[n]]
			if n > 0 && (r.Offset > end+joinGap || r.Offset+int64(r.Size)-start > maxRead) {
				break
			}
			end = max(end, r.Offset+int64(r.Size))
			n++
		}
		b := make([]byte, end-start)
		if _, err := src.ReadAt(b, start); err != nil {
			return nil, err
		}
		for _, i := range order[:n] {
			at := refs[i].Offset - start
			out[i].data = b[at : at+int64(refs[i].Size)]
		}
		order = order[n:]
	}
	return out, nil
}

func (d *isom) text(_ context.Context, src source, k int, t *track) ([]vtt.Cue, error) {
	c, err := d.segment(k)
	if err != nil {
		return nil, err
	}
	x := d.of[t.id]
	if x == nil {
		return nil, errNoSegment
	}
	s, err := d.refs(x)
	if err != nil {
		return nil, err
	}
	first, last := d.between(x, s, c.start, c.end, k == 0, false)
	if first > 0 && dur(s[first-1].PTS+int64(s[first-1].Dur), x.Timescale)-d.origin > c.start {
		first-- // still on screen
	}
	frames, err := d.take(src, x, s[first:last])
	if err != nil {
		return nil, err
	}
	var out []vtt.Cue
	for _, f := range frames {
		at := dur(f.at, x.Timescale)
		out = append(out, vtt.Cue{Start: at, End: at + dur(f.dur, x.Timescale), Text: vtt.TX3G(f.data)})
	}
	return tidy(out), nil
}
