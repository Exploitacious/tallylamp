// Package mp4 reads the index of MP4 files and writes the fragmented MP4 that
// HLS players take. It does no I/O of its own beyond the reader it is given and
// treats every number in a file as untrusted.
package mp4

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"time"
)

// Limits on what a file may claim. Real films stay far below them: four hours at 60
// pictures a second are 864,000 samples, and as much sound 675,000 for each language.
const (
	maxMoov   = 96 << 20
	maxTracks = 64
	// MaxSamples is the most one track may have. Expanded, that is 128 MB.
	MaxSamples = 4_000_000
	// maxAlike is the most when all of them are the same size: then a file can claim
	// any number without a byte to show for it. Eight hours of AC-3 are 900,000.
	maxAlike = 1_000_000
)

// File is the index of an MP4 file.
type File struct {
	Duration   time.Duration
	Tracks     []*Track
	Fragmented bool // the samples are described along the file, not in one index
	MoovAtEnd  bool
}

// Track is one track and its sample tables.
type Track struct {
	ID        uint32
	Kind      Kind
	Codec     string // "h264", "hevc", "av1", "aac", "mp3", "ac3", "eac3", "dts", "opus", "flac", "mpeg4", "mpeg2", "mpeg1", "tx3g", or the raw four letters
	Tag       string // the sample entry's own name: "hvc1", "hev1", "avc3"
	Config    []byte // see Out.Config
	Encrypted bool
	Timescale uint32
	Duration  int64 // in Timescale units
	Lang      string
	Name      string
	Enabled   bool

	Width, Height  int
	SarNum, SarDen int
	Color          Color
	Light          Light
	Rate, Channels int

	// Shift is what presentation times are moved by: edit lists skip encoder
	// delay and open with silence.
	Shift int64

	stts, ctts, stsc, stsz, stco, stss []byte
	co64, hasSync                      bool
}

var (
	// ErrNotMP4 means the bytes are something else.
	ErrNotMP4 = errors.New("mp4: not an MP4 file")
	errBad    = errors.New("mp4: damaged index")
)

// Parse finds and reads the index of an MP4 file of the given size.
func Parse(r io.ReaderAt, size int64) (*File, error) {
	var off int64
	seenData := false
	for i := 0; off+8 <= size && i < 10000; i++ {
		var h [16]byte
		if _, err := r.ReadAt(h[:8], off); err != nil {
			return nil, err
		}
		n := int64(binary.BigEndian.Uint32(h[:]))
		typ := string(h[4:8])
		head := int64(8)
		switch n {
		case 0:
			n = size - off
		case 1:
			if _, err := r.ReadAt(h[8:], off+8); err != nil {
				return nil, err
			}
			n = int64(binary.BigEndian.Uint64(h[8:]))
			head = 16
		}
		if i == 0 && typ != "ftyp" && typ != "moov" && typ != "mdat" && typ != "free" && typ != "skip" && typ != "wide" && typ != "pnot" {
			return nil, ErrNotMP4
		}
		if n < head || n > size-off {
			return nil, errBad
		}
		switch typ {
		case "mdat":
			seenData = true
		case "moov":
			if n > maxMoov {
				return nil, fmt.Errorf("mp4: an index of %d bytes is too large", n)
			}
			b := make([]byte, n-head)
			if _, err := r.ReadAt(b, off+head); err != nil {
				return nil, err
			}
			f, err := parseMoov(b)
			if err != nil {
				return nil, err
			}
			f.MoovAtEnd = seenData
			return f, nil
		}
		off += n
	}
	return nil, errBad
}

// children calls fn for each box in b.
func children(b []byte, fn func(typ string, body []byte) error) error {
	for len(b) >= 8 {
		n := int64(binary.BigEndian.Uint32(b))
		head := int64(8)
		switch n {
		case 0:
			n = int64(len(b))
		case 1:
			if len(b) < 16 {
				return errBad
			}
			n = int64(binary.BigEndian.Uint64(b[8:]))
			head = 16
		}
		if n < head || n > int64(len(b)) {
			return errBad
		}
		if err := fn(string(b[4:8]), b[head:n]); err != nil {
			return err
		}
		b = b[n:]
	}
	return nil
}

func parseMoov(b []byte) (*File, error) {
	f := &File{}
	var scale uint32
	var mdur int64
	err := children(b, func(typ string, b []byte) error {
		switch typ {
		case "mvhd":
			var err error
			scale, mdur, _, err = header(b)
			return err
		case "mvex":
			f.Fragmented = true
		case "trak":
			if len(f.Tracks) >= maxTracks {
				return errBad
			}
			t := &Track{}
			if err := t.parse(b, scale); err != nil {
				return err
			}
			f.Tracks = append(f.Tracks, t)
		case "cmov":
			return errors.New("mp4: a compressed index is not supported")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if scale > 0 && mdur > 0 {
		f.Duration = time.Duration(Rescale(mdur, int64(time.Second), int64(scale)))
	}
	for _, t := range f.Tracks {
		if f.Duration == 0 && t.Timescale > 0 {
			f.Duration = max(f.Duration, time.Duration(Rescale(t.Duration, int64(time.Second), int64(t.Timescale))))
		}
	}
	return f, nil
}

// header reads the timescale, duration and language of an mvhd or mdhd.
func header(b []byte) (scale uint32, dur int64, lang uint16, err error) {
	if len(b) < 24 {
		return 0, 0, 0, errBad
	}
	rest := 20
	if b[0] == 1 {
		if len(b) < 36 {
			return 0, 0, 0, errBad
		}
		scale = binary.BigEndian.Uint32(b[20:])
		dur = int64(binary.BigEndian.Uint64(b[24:]))
		rest = 32
	} else {
		scale = binary.BigEndian.Uint32(b[12:])
		dur = int64(binary.BigEndian.Uint32(b[16:]))
		if dur == 1<<32-1 {
			dur = 0
		}
	}
	if dur < 0 {
		dur = 0
	}
	if len(b) >= rest+2 {
		lang = binary.BigEndian.Uint16(b[rest:])
	}
	return scale, dur, lang, nil
}

func (t *Track) parse(b []byte, movieScale uint32) error {
	var edits []byte
	err := children(b, func(typ string, b []byte) error {
		switch typ {
		case "tkhd":
			if len(b) < 24 {
				return errBad
			}
			t.Enabled = b[3]&1 != 0
			at := 12
			if b[0] == 1 {
				at = 20
			}
			t.ID = binary.BigEndian.Uint32(b[at:])
		case "edts":
			return children(b, func(typ string, b []byte) error {
				if typ == "elst" {
					edits = b
				}
				return nil
			})
		case "mdia":
			return children(b, t.mdia)
		}
		return nil
	})
	if err != nil {
		return err
	}
	return t.edit(edits, movieScale)
}

// edit applies the common shapes of an edit list: an optional empty edit, then
// one that starts at a media time.
func (t *Track) edit(b []byte, movieScale uint32) error {
	if len(b) < 8 || movieScale == 0 {
		return nil
	}
	n := int(binary.BigEndian.Uint32(b[4:]))
	size := 12
	if b[0] == 1 {
		size = 20
	}
	if n > (len(b)-8)/size {
		return errBad
	}
	var empty int64
	for i := range n {
		e := b[8+i*size:]
		var dur, at int64
		if b[0] == 1 {
			dur, at = int64(binary.BigEndian.Uint64(e)), int64(binary.BigEndian.Uint64(e[8:]))
		} else {
			dur, at = int64(binary.BigEndian.Uint32(e)), int64(int32(binary.BigEndian.Uint32(e[4:])))
		}
		if at == -1 {
			empty += dur
			continue
		}
		t.Shift = Rescale(empty, int64(t.Timescale), int64(movieScale)) - at
		return nil
	}
	return nil
}

func (t *Track) mdia(typ string, b []byte) error {
	switch typ {
	case "mdhd":
		scale, dur, lang, err := header(b)
		if err != nil {
			return err
		}
		t.Timescale, t.Duration = scale, dur
		if lang > 0x400 && lang < 0x8000 {
			l := []byte{byte(lang>>10&31) + 0x60, byte(lang>>5&31) + 0x60, byte(lang&31) + 0x60}
			if s := string(l); s != "und" {
				t.Lang = s
			}
		}
	case "hdlr":
		if len(b) < 12 {
			return errBad
		}
		switch string(b[8:12]) {
		case "vide":
			t.Kind = Video
		case "soun":
			t.Kind = Audio
		case "sbtl", "text", "subt":
			t.Kind = Text
		}
		if len(b) > 24 {
			name := bytes.Trim(b[24:], "\x00")
			if len(name) > 0 && int(name[0]) == len(name)-1 { // QuickTime counts the letters first
				name = name[1:]
			}
			switch s := string(name); s {
			case "VideoHandler", "SoundHandler", "SubtitleHandler", "Core Media Audio", "Core Media Video", "GPAC ISO Audio Handler", "GPAC ISO Video Handler":
			default:
				t.Name = s
			}
		}
	case "minf":
		return children(b, func(typ string, b []byte) error {
			if typ == "stbl" {
				return children(b, t.stbl)
			}
			return nil
		})
	}
	return nil
}

func (t *Track) stbl(typ string, b []byte) error {
	switch typ {
	case "stsd":
		if len(b) < 16 {
			return errBad
		}
		first := true
		return children(b[8:], func(typ string, b []byte) error {
			if !first { // later descriptions are for switching mid-file, which films do not do
				return nil
			}
			first = false
			return t.entry(typ, b)
		})
	case "stts":
		t.stts = b
	case "ctts":
		t.ctts = b
	case "stsc":
		t.stsc = b
	case "stsz":
		t.stsz = b
	case "stco":
		t.stco = b
	case "co64":
		t.stco, t.co64 = b, true
	case "stss":
		t.stss, t.hasSync = b, true
	}
	return nil
}

func (t *Track) entry(typ string, b []byte) error {
	t.Tag = typ
	t.Codec = typ
	if typ == "encv" || typ == "enca" {
		t.Encrypted = true
	}
	switch t.Kind {
	case Video:
		if len(b) < 78 {
			return errBad
		}
		t.Width, t.Height = int(binary.BigEndian.Uint16(b[24:])), int(binary.BigEndian.Uint16(b[26:]))
		if typ == "mp4v" {
			t.Codec = "mpeg4"
		}
		return ignoreTail(children(b[78:], func(typ string, b []byte) error {
			switch typ {
			case "avcC":
				t.Codec, t.Config = "h264", b
			case "hvcC":
				t.Codec, t.Config = "hevc", b
			case "av1C":
				t.Codec, t.Config = "av1", b
			case "esds": // "mp4v" holds MPEG-2 and MPEG-1 pictures too, and only this says so
				if len(b) >= 4 {
					switch oti, _ := esDescriptor(b[4:]); {
					case oti >= 0x60 && oti <= 0x65:
						t.Codec = "mpeg2"
					case oti == 0x6A:
						t.Codec = "mpeg1"
					}
				}
			case "pasp":
				if len(b) >= 8 {
					t.SarNum, t.SarDen = int(binary.BigEndian.Uint32(b)), int(binary.BigEndian.Uint32(b[4:]))
				}
			case "mdcv":
				if len(b) == 24 {
					t.Light.Mastering = b
				}
			case "clli":
				if len(b) == 4 {
					t.Light.Level = b
				}
			case "dvcC", "dvvC":
				if len(b) == 24 {
					t.Light.Dolby = b
				}
			case "colr":
				if len(b) >= 10 && (string(b[:4]) == "nclx" || string(b[:4]) == "nclc") {
					t.Color = Color{
						Primaries: int(binary.BigEndian.Uint16(b[4:])),
						Transfer:  int(binary.BigEndian.Uint16(b[6:])),
						Matrix:    int(binary.BigEndian.Uint16(b[8:])),
						Full:      len(b) > 10 && b[10]&0x80 != 0,
					}
				}
			}
			return nil
		}))
	case Audio:
		if len(b) < 28 {
			return errBad
		}
		t.Channels = int(binary.BigEndian.Uint16(b[16:]))
		t.Rate = int(binary.BigEndian.Uint32(b[24:]) >> 16)
		switch typ {
		case "ac-3":
			t.Codec = "ac3"
		case "ec-3":
			t.Codec = "eac3"
		case "dtsc", "dtsh", "dtsl", "dtse", "dtsx":
			t.Codec = "dts"
		case "Opus":
			t.Codec = "opus"
		case "fLaC":
			t.Codec = "flac"
		case ".mp3":
			t.Codec = "mp3"
		}
		extra := 28
		switch binary.BigEndian.Uint16(b[8:]) { // QuickTime's longer descriptions
		case 1:
			extra += 16
		case 2:
			extra += 36
		}
		if len(b) < extra {
			return errBad
		}
		return ignoreTail(children(b[extra:], t.soundConfig))
	case Text:
		if typ == "text" {
			t.Codec = "tx3g" // QuickTime text has the same sample layout
		}
	}
	return nil
}

// ignoreTail forgives junk after the last box of a sample description, which
// some writers leave.
func ignoreTail(err error) error {
	if errors.Is(err, errBad) {
		return nil
	}
	return err
}

func (t *Track) soundConfig(typ string, b []byte) error {
	switch typ {
	case "wave":
		return ignoreTail(children(b, t.soundConfig))
	case "dac3", "dec3":
		t.Config = b
	case "esds":
		if len(b) < 4 {
			return nil
		}
		oti, conf := esDescriptor(b[4:])
		switch oti {
		case 0x40, 0x66, 0x67, 0x68:
			t.Codec, t.Config = "aac", conf
		case 0x69, 0x6B:
			t.Codec = "mp3"
		case 0xA5:
			t.Codec = "ac3"
		case 0xA6:
			t.Codec = "eac3"
		case 0xA9:
			t.Codec = "dts"
		}
	}
	return nil
}

// esDescriptor digs the object type and decoder configuration out of an ES descriptor.
func esDescriptor(b []byte) (oti byte, conf []byte) {
	next := func(b []byte) (tag byte, body, rest []byte) {
		if len(b) < 2 {
			return 0, nil, nil
		}
		tag = b[0]
		n, i := 0, 1
		for i < len(b) && i < 5 {
			c := b[i]
			i++
			n = n<<7 | int(c&0x7F)
			if c&0x80 == 0 {
				break
			}
		}
		n = min(n, len(b)-i)
		return tag, b[i : i+n], b[i+n:]
	}
	tag, body, _ := next(b)
	if tag != 3 || len(body) < 3 {
		return 0, nil
	}
	skip := 3
	flags := body[2]
	if flags&0x80 != 0 {
		skip += 2
	}
	if flags&0x40 != 0 && len(body) > skip {
		skip += 1 + int(body[skip])
	}
	if flags&0x20 != 0 {
		skip += 2
	}
	if len(body) < skip {
		return 0, nil
	}
	tag, body, _ = next(body[skip:])
	if tag != 4 || len(body) < 13 {
		return 0, nil
	}
	oti = body[0]
	if tag, body, _ = next(body[13:]); tag == 5 {
		conf = body
	}
	return oti, conf
}

// SampleRef says where a sample is and when it is shown. Times are in the
// track's timescale; PTS already has the edit list applied.
type SampleRef struct {
	Offset int64
	PTS    int64
	Size   uint32
	Dur    uint32
	Key    bool
}

// table is a counted list of fixed-size records after a version and flags.
func table(b []byte, record int) (rows []byte, n int, err error) {
	if len(b) == 0 {
		return nil, 0, nil
	}
	if len(b) < 8 {
		return nil, 0, errBad
	}
	n = int(binary.BigEndian.Uint32(b[4:]))
	if n > (len(b)-8)/record {
		return nil, 0, errBad
	}
	return b[8 : 8+n*record], n, nil
}

// Check says whether the sample tables hold together and stay within the limits. It
// makes nothing of them, so what a file merely claims costs nothing.
func (t *Track) Check() error {
	if len(t.stsz) < 12 {
		return errBad
	}
	n, alike := int64(t.Count()), binary.BigEndian.Uint32(t.stsz[4:]) != 0
	switch {
	case n > MaxSamples, alike && n > maxAlike:
		return fmt.Errorf("mp4: a track of %d samples is too long", n)
	case !alike && n > int64(len(t.stsz)-12)/4:
		return errBad
	}
	rows, runs, err := table(t.stts, 8)
	if err != nil {
		return err
	}
	timed := int64(0)
	for ; runs > 0 && timed < n; runs, rows = runs-1, rows[8:] {
		timed += int64(binary.BigEndian.Uint32(rows))
	}
	_, chunks, err := table(t.stco, t.width())
	if err != nil {
		return err
	}
	if rows, runs, err = table(t.stsc, 12); err != nil {
		return err
	}
	placed := int64(0)
	for ; runs > 0 && placed < n; runs, rows = runs-1, rows[12:] {
		first, per := int64(binary.BigEndian.Uint32(rows)), int64(binary.BigEndian.Uint32(rows[4:]))
		next := int64(chunks) + 1
		if runs > 1 {
			next = int64(binary.BigEndian.Uint32(rows[12:]))
		}
		if first < 1 || next > int64(chunks)+1 {
			return errBad
		}
		placed += max(next-first, 0) * per
	}
	if timed < n || placed < n {
		return errBad
	}
	return nil
}

// width is how many bytes the file spends on where a chunk is.
func (t *Track) width() int {
	if t.co64 {
		return 8
	}
	return 4
}

// Samples expands the sample tables. It allocates 32 bytes a sample.
func (t *Track) Samples() ([]SampleRef, error) {
	if err := t.Check(); err != nil {
		return nil, err
	}
	fixed, n := binary.BigEndian.Uint32(t.stsz[4:]), t.Count()
	out := make([]SampleRef, n)
	for i := range out {
		out[i].Size = fixed
		if fixed == 0 {
			out[i].Size = binary.BigEndian.Uint32(t.stsz[12+4*i:])
		}
		out[i].Key = !t.hasSync
	}
	if err := t.place(out); err != nil {
		return nil, err
	}

	rows, runs, err := table(t.stts, 8)
	if err != nil {
		return nil, err
	}
	i, dts := 0, int64(0)
	for ; runs > 0 && i < n; runs, rows = runs-1, rows[8:] {
		count, delta := binary.BigEndian.Uint32(rows), binary.BigEndian.Uint32(rows[4:])
		for ; count > 0 && i < n; count-- {
			out[i].PTS = dts + t.Shift
			out[i].Dur = delta
			dts += int64(delta)
			i++
		}
	}
	if i < n {
		return nil, errBad
	}
	rows, runs, err = table(t.ctts, 8)
	if err != nil {
		return nil, err
	}
	for i = 0; runs > 0 && i < n; runs, rows = runs-1, rows[8:] {
		count, delta := binary.BigEndian.Uint32(rows), int32(binary.BigEndian.Uint32(rows[4:]))
		for ; count > 0 && i < n; count-- {
			out[i].PTS += int64(delta)
			i++
		}
	}
	rows, runs, err = table(t.stss, 4)
	if err != nil {
		return nil, err
	}
	for ; runs > 0; runs, rows = runs-1, rows[4:] {
		if s := int(binary.BigEndian.Uint32(rows)); s >= 1 && s <= n {
			out[s-1].Key = true
		}
	}
	return out, nil
}

// Leans says whether some keyframe is followed by pictures that are shown before
// it: an open group of pictures, whose first pictures need the group before.
// It reads the tables without expanding them.
func (t *Track) Leans() (bool, error) {
	times, ntimes, err := table(t.stts, 8)
	if err != nil {
		return false, err
	}
	shifts, nshifts, err := table(t.ctts, 8)
	if err != nil {
		return false, err
	}
	keys, nkeys, err := table(t.stss, 4)
	if err != nil || nshifts == 0 || nkeys == 0 {
		return false, err
	}
	var dts, key int64
	var delta int64
	var shift int32
	var run, held uint32
	next := int64(binary.BigEndian.Uint32(keys))
	for i := int64(1); i <= int64(min(t.Count(), MaxSamples)); i++ {
		for run == 0 {
			if ntimes == 0 {
				return false, nil
			}
			run, delta = binary.BigEndian.Uint32(times), int64(binary.BigEndian.Uint32(times[4:]))
			times, ntimes = times[8:], ntimes-1
		}
		for held == 0 {
			if nshifts == 0 {
				return false, nil
			}
			held, shift = binary.BigEndian.Uint32(shifts), int32(binary.BigEndian.Uint32(shifts[4:]))
			shifts, nshifts = shifts[8:], nshifts-1
		}
		pts := dts + int64(shift)
		if i == next {
			key = pts
			if keys, nkeys = keys[4:], nkeys-1; nkeys > 0 {
				next = int64(binary.BigEndian.Uint32(keys))
			}
		} else if pts < key {
			return true, nil
		}
		dts += delta
		run--
		held--
	}
	return false, nil
}

// place fills in the offsets from the chunk tables.
func (t *Track) place(out []SampleRef) error {
	chunks, nchunk, err := table(t.stco, t.width())
	if err != nil {
		return err
	}
	rows, runs, err := table(t.stsc, 12)
	if err != nil {
		return err
	}
	i := 0
	for r := range runs {
		first := int(binary.BigEndian.Uint32(rows[12*r:]))
		per := int(binary.BigEndian.Uint32(rows[12*r+4:]))
		last := nchunk
		if r+1 < runs {
			last = int(binary.BigEndian.Uint32(rows[12*(r+1):])) - 1
		}
		if first < 1 || last > nchunk || per < 1 || per > len(out) {
			return errBad
		}
		for c := first - 1; c < last && i < len(out); c++ {
			var at int64
			if t.co64 {
				at = int64(binary.BigEndian.Uint64(chunks[8*c:]))
			} else {
				at = int64(binary.BigEndian.Uint32(chunks[4*c:]))
			}
			if at < 0 {
				return errBad
			}
			for range per {
				if i == len(out) {
					break
				}
				out[i].Offset = at
				at += int64(out[i].Size)
				i++
			}
		}
	}
	if i < len(out) {
		return errBad
	}
	return nil
}

// Count is how many samples the track has, without expanding the tables.
func (t *Track) Count() int {
	if len(t.stsz) < 12 {
		return 0
	}
	return int(binary.BigEndian.Uint32(t.stsz[8:]))
}

// Rescale converts v from one timescale to another without overflowing, rounding to nearest.
func Rescale(v, to, from int64) int64 {
	if from <= 0 || from == to {
		return v
	}
	neg := v < 0
	if neg {
		v = -v
	}
	whole, rest := v/from, v%from
	out := whole*to + int64((uint64(rest)*uint64(to)+uint64(from)/2)/uint64(from))
	if neg {
		return -out
	}
	return out
}
