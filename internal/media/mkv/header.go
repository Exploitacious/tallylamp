package mkv

import (
	"bytes"
	"compress/zlib"
	"errors"
	"io"
	"slices"
	"time"
)

// Limits on what a header may claim. Real files stay far below them.
const (
	maxHeader = 64 << 20 // Cues, Tracks, Chapters and the rest together
	maxCues   = 1_000_000
	maxTracks = 128
	maxPlain  = 8 << 20 // one frame after decompression
)

// Header is everything before the frames, plus the cue index once read.
type Header struct {
	Duration     time.Duration // zero when the file does not say
	Tracks       []*Track
	Cues         []Cue // sorted by time; empty until ReadCues when they sit at the end
	Chapters     []Chapter
	FirstCluster int64

	// Packed says that some track, one that is switched off included, is stored in a way other
	// than as it is or with the first bytes of its frames left off: compressed, or encrypted.
	// Strict readers, Media3's among them, refuse the whole file for it.
	Packed bool

	scale    int64 // nanoseconds per timestamp unit
	segment  int64 // where segment payload starts; cue and seek positions count from here
	end      int64 // where the segment ends, or sizeUnknown
	cuesAt   int64 // zero when unknown
	cuesRead bool
	read     int64 // bytes of header elements so far
}

// Kind of a track.
type Kind int

const (
	Other Kind = iota
	Video
	Audio
	Text
)

// Track is one track entry.
type Track struct {
	Number   uint64
	Kind     Kind
	CodecID  string
	Private  []byte
	Lang     string // BCP 47 when given, else ISO 639-2; "" when unknown
	Name     string
	Default  bool
	Forced   bool
	FrameDur time.Duration // zero when the file does not say
	Delay    time.Duration // codec delay, already taken off block times

	// What the track is for, when the file says: for the hard of hearing, for who cannot see the
	// picture, or talk about the film.
	HearingImpaired, VisualImpaired, Commentary bool

	Width, Height    int // coded
	ShowW, ShowH     int // display size or ratio, zero when the file does not say
	Interlaced       bool
	Primaries        int
	Transfer, Matrix int
	FullRange        bool
	MaxCLL, MaxFALL  int        // light level of the brightest dot and picture
	Mastering        [8]float64 // green, blue, red and white, x and y
	LightMost        float64    // of the screen it was made on
	LightLeast       float64
	Dolby            []byte // Dolby Vision's configuration

	Rate     float64
	Channels int
	Depth    int

	Unreadable bool // encrypted, or compressed in a way nothing uses

	strip   []byte // header stripping: bytes to put back in front of each frame
	deflate bool
	packed  bool // see Header.Packed
}

// Cue is one entry of the index.
type Cue struct {
	Time    time.Duration
	Track   uint64
	Cluster int64 // absolute position of the cluster
}

// Chapter is one named point.
type Chapter struct {
	Start, End time.Duration // End is zero when not given
	Name       string
}

// ReadHeader reads up to the first cluster. Cues at the end of the file are not
// read; see ReadCues.
func ReadHeader(src Source) (*Header, error) {
	c := &cursor{src: src}
	id, size, err := c.element()
	if err != nil {
		if errors.Is(err, errBad) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, ErrNotMKV
		}
		return nil, err
	}
	if id != idEBML || size < 0 || size > 4096 {
		return nil, ErrNotMKV
	}
	b, err := c.take(size)
	if err != nil {
		return nil, err
	}
	doc := ""
	if err := each(b, func(id uint32, b []byte) error {
		if id == idDocType {
			doc = textOf(b)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if doc != "matroska" && doc != "webm" {
		return nil, ErrNotMKV
	}
	for {
		if id, size, err = c.element(); err != nil {
			return nil, truncated(err)
		}
		if id == idSegment {
			break
		}
		if size < 0 {
			return nil, errBad
		}
		c.pos += size
	}
	h := &Header{scale: 1_000_000, segment: c.pos, end: sizeUnknown}
	if size != sizeUnknown {
		h.end = c.pos + size
	}
	for {
		start := c.pos
		id, size, err := c.element()
		if err != nil {
			return nil, truncated(err)
		}
		if id == idCluster {
			h.FirstCluster = start
			break
		}
		if size < 0 {
			return nil, errBad
		}
		switch id {
		case idSeekHead, idInfo, idTracks, idCues, idChapters:
			if err := h.top(c, id, size); err != nil {
				return nil, err
			}
		default:
			c.pos += size
		}
	}
	if len(h.Tracks) == 0 {
		return nil, errBad
	}
	return h, nil
}

func (h *Header) top(c *cursor, id uint32, size int64) error {
	if size > maxHeader-h.read {
		return tooLarge("a header", h.read+size)
	}
	h.read += size
	b, err := c.take(size)
	if err != nil {
		return truncated(err)
	}
	switch id {
	case idSeekHead:
		return each(b, h.seek)
	case idInfo:
		return h.info(b)
	case idTracks:
		return each(b, h.track)
	case idCues:
		return h.cues(b)
	case idChapters:
		// Chapters are a nicety: a damaged list is no reason to refuse a film.
		if err := h.chapters(b); err != nil {
			h.Chapters = nil
		}
	}
	return nil
}

func (h *Header) seek(id uint32, b []byte) error {
	if id != idSeek {
		return nil
	}
	var what, at uint64
	err := each(b, func(id uint32, b []byte) error {
		switch id {
		case idSeekID:
			what = uintOf(b)
		case idSeekPos:
			at = uintOf(b)
		}
		return nil
	})
	if err != nil || at > 1<<62 {
		return err
	}
	if what == idCues {
		h.cuesAt = h.segment + int64(at)
	}
	return nil
}

func (h *Header) info(b []byte) error {
	var dur float64
	err := each(b, func(id uint32, b []byte) error {
		switch id {
		case idScale:
			if v := uintOf(b); v > 0 && v <= 1e9 {
				h.scale = int64(v)
			}
		case idDuration:
			dur = floatOf(b)
		}
		return nil
	})
	if d := dur * float64(h.scale); d > 0 && d < float64(1000*time.Hour) {
		h.Duration = time.Duration(d)
	}
	return err
}

func (h *Header) track(id uint32, b []byte) error {
	if id != idTrackEntry {
		return nil
	}
	if len(h.Tracks) >= maxTracks {
		return errBad
	}
	t := &Track{Default: true, Lang: "eng"}
	bcp := ""
	enabled := true
	err := each(b, func(id uint32, b []byte) error {
		switch id {
		case 0xD7:
			t.Number = uintOf(b)
		case 0x83:
			switch uintOf(b) {
			case 1:
				t.Kind = Video
			case 2:
				t.Kind = Audio
			case 17:
				t.Kind = Text
			}
		case 0xB9:
			enabled = uintOf(b) != 0
		case 0x88:
			t.Default = uintOf(b) != 0
		case 0x55AA:
			t.Forced = uintOf(b) != 0
		case 0x55AB:
			t.HearingImpaired = uintOf(b) != 0
		case 0x55AC:
			t.VisualImpaired = uintOf(b) != 0
		case 0x55AF:
			t.Commentary = uintOf(b) != 0
		case 0x86:
			t.CodecID = textOf(b)
		case 0x63A2:
			t.Private = slices.Clone(b)
		case 0x22B59C:
			t.Lang = textOf(b)
		case 0x22B59D:
			bcp = textOf(b)
		case 0x536E:
			t.Name = textOf(b)
		case 0x23E383:
			if v := uintOf(b); v < uint64(time.Hour) {
				t.FrameDur = time.Duration(v)
			}
		case 0x56AA:
			if v := uintOf(b); v < uint64(time.Minute) {
				t.Delay = time.Duration(v)
			}
		case 0x41E4: // what the picture's side data is
			var kind uint64
			var conf []byte
			err := each(b, func(id uint32, b []byte) error {
				switch id {
				case 0x41E7:
					kind = uintOf(b)
				case 0x41ED:
					conf = slices.Clone(b)
				}
				return nil
			})
			if (kind == 0x64766343 || kind == 0x64767643) && len(conf) >= 5 { // "dvcC", "dvvC"
				t.Dolby = append(conf, make([]byte, 24)...)[:24]
			}
			return err
		case 0xE0:
			return t.video(b)
		case 0xE1:
			t.Rate, t.Channels = 8000, 1
			return t.audio(b)
		case 0x6D80:
			return t.encodings(b)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if bcp != "" {
		t.Lang = bcp
	}
	if t.Lang == "und" {
		t.Lang = ""
	}
	h.Packed = h.Packed || t.packed
	if enabled && t.Number != 0 {
		h.Tracks = append(h.Tracks, t)
	}
	return nil
}

func (t *Track) video(b []byte) error {
	var unit uint64
	err := each(b, func(id uint32, b []byte) error {
		v := int(min(uintOf(b), 1<<20))
		switch id {
		case 0xB0:
			t.Width = v
		case 0xBA:
			t.Height = v
		case 0x54B0:
			t.ShowW = v
		case 0x54BA:
			t.ShowH = v
		case 0x54B2:
			unit = uintOf(b)
		case 0x9A:
			t.Interlaced = v == 1
		case 0x55B0:
			return each(b, func(id uint32, b []byte) error {
				v, wide := int(min(uintOf(b), 255)), int(min(uintOf(b), 65535))
				switch id {
				case 0x55B1:
					t.Matrix = v
				case 0x55B9:
					t.FullRange = v == 2
				case 0x55BA:
					t.Transfer = v
				case 0x55BB:
					t.Primaries = v
				case 0x55BC:
					t.MaxCLL = wide
				case 0x55BD:
					t.MaxFALL = wide
				case 0x55D0:
					return each(b, func(id uint32, b []byte) error {
						// The file has red first.
						if i := int(id) - 0x55D1; i >= 0 && i < 8 {
							t.Mastering[[...]int{4, 5, 0, 1, 2, 3, 6, 7}[i]] = floatOf(b)
						}
						switch id {
						case 0x55D9:
							t.LightMost = floatOf(b)
						case 0x55DA:
							t.LightLeast = floatOf(b)
						}
						return nil
					})
				}
				return nil
			})
		}
		return nil
	})
	if unit == 4 { // "unknown": the numbers mean nothing
		t.ShowW, t.ShowH = 0, 0
	}
	return err
}

func (t *Track) audio(b []byte) error {
	return each(b, func(id uint32, b []byte) error {
		switch id {
		case 0xB5:
			t.Rate = floatOf(b)
		case 0x9F:
			t.Channels = int(min(uintOf(b), 255))
		case 0x6264:
			t.Depth = int(min(uintOf(b), 255))
		}
		return nil
	})
}

func (t *Track) encodings(b []byte) error {
	n := 0
	return each(b, func(id uint32, b []byte) error {
		if id != 0x6240 {
			return nil
		}
		if n++; n > 1 { // stacked encodings: nothing writes them
			t.Unreadable, t.packed = true, true
			return nil
		}
		scope, kind := uint64(1), uint64(0)
		var algo, order uint64
		var settings []byte
		err := each(b, func(id uint32, b []byte) error {
			switch id {
			case 0x5031:
				order = uintOf(b)
			case 0x5032:
				scope = uintOf(b)
			case 0x5033:
				kind = uintOf(b)
			case 0x5034:
				return each(b, func(id uint32, b []byte) error {
					switch id {
					case 0x4254:
						algo = uintOf(b)
					case 0x4255:
						settings = slices.Clone(b)
					}
					return nil
				})
			}
			return nil
		})
		if err != nil {
			return err
		}
		t.packed = order != 0 || scope != 1 || kind != 0 || algo != 3
		switch {
		case kind != 0 || scope&^1 != 0:
			t.Unreadable = true
		case scope == 0:
		case algo == 3:
			t.strip = settings
		case algo == 0:
			t.deflate = true
		default:
			t.Unreadable = true
		}
		return nil
	})
}

// plain undoes the track's compression.
func (t *Track) plain(b []byte) ([]byte, error) {
	switch {
	case len(t.strip) > 0:
		return append(slices.Clip(slices.Clone(t.strip)), b...), nil
	case t.deflate:
		r, err := zlib.NewReader(bytes.NewReader(b))
		if err != nil {
			return nil, errBad
		}
		out, err := io.ReadAll(io.LimitReader(r, maxPlain))
		if err != nil {
			return nil, errBad
		}
		return out, nil
	}
	return b, nil
}

// HasCues says whether an index exists: already read, or at a known place.
func (h *Header) HasCues() bool { return len(h.Cues) > 0 || h.cuesAt > 0 && !h.cuesRead }

// CuesAt is where the unread index starts, or zero.
func (h *Header) CuesAt() int64 {
	if h.cuesRead {
		return 0
	}
	return h.cuesAt
}

// ReadCues reads an index that sits after the clusters. It does nothing when the
// index is already there.
func (h *Header) ReadCues(src Source) error {
	if h.cuesRead || h.cuesAt == 0 {
		return nil
	}
	c := &cursor{src: src, pos: h.cuesAt}
	id, size, err := c.element()
	if err != nil {
		return truncated(err)
	}
	if id != idCues || size < 0 {
		h.cuesRead = true // the pointer is wrong; the file is still playable without an index
		return nil
	}
	return h.top(c, id, size)
}

func (h *Header) cues(b []byte) error {
	h.cuesRead = true
	err := each(b, func(id uint32, b []byte) error {
		if id != idCuePoint {
			return nil
		}
		var t uint64
		first := len(h.Cues)
		err := each(b, func(id uint32, b []byte) error {
			switch id {
			case idCueTime:
				t = uintOf(b)
			case idCuePos:
				var q Cue
				err := each(b, func(id uint32, b []byte) error {
					switch v := uintOf(b); id {
					case idCueTrack:
						q.Track = v
					case idCueCluster:
						q.Cluster = h.segment + int64(min(v, 1<<62))
					}
					return nil
				})
				if len(h.Cues) < maxCues {
					h.Cues = append(h.Cues, q)
				}
				return err
			}
			return nil
		})
		for i := first; i < len(h.Cues); i++ {
			h.Cues[i].Time = h.nanos(int64(min(t, 1<<50)))
		}
		return err
	})
	slices.SortStableFunc(h.Cues, func(a, b Cue) int {
		switch {
		case a.Time < b.Time:
			return -1
		case a.Time > b.Time:
			return 1
		}
		return 0
	})
	return err
}

func (h *Header) nanos(units int64) time.Duration {
	if limit := int64(1000*time.Hour) / h.scale; units > limit {
		units = limit
	}
	return time.Duration(units * h.scale)
}

func (h *Header) chapters(b []byte) error {
	return each(b, func(id uint32, b []byte) error {
		if id != 0x45B9 || len(h.Chapters) > 0 { // the first edition is the default one
			return nil
		}
		return each(b, func(id uint32, b []byte) error {
			if id != 0xB6 || len(h.Chapters) >= 500 {
				return nil
			}
			var ch Chapter
			hidden := false
			err := each(b, func(id uint32, b []byte) error {
				switch id {
				case 0x91:
					ch.Start = time.Duration(min(uintOf(b), uint64(1000*time.Hour)))
				case 0x92:
					ch.End = time.Duration(min(uintOf(b), uint64(1000*time.Hour)))
				case 0x98:
					hidden = uintOf(b) != 0
				case 0x80:
					return each(b, func(id uint32, b []byte) error {
						if id == 0x85 && ch.Name == "" {
							ch.Name = textOf(b)
						}
						return nil
					})
				}
				return nil
			})
			if !hidden {
				h.Chapters = append(h.Chapters, ch)
			}
			return err
		})
	})
}
