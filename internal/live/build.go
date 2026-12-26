package live

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/Exploitacious/tallylamp/internal/media/mp4"
	"github.com/Exploitacious/tallylamp/internal/media/ts"
)

// parts is what a segment is put together from when it does not go out as it lies on the disk: the
// picture from its own file or from a rendition, the sound from its own file or from a voice. Nothing
// here is slow, so nothing of it is kept.
type parts struct {
	s       *segment
	picture string // the file with the picture; "" for none
	sung    *sung  // nil: the main sound of the segment itself
	all     bool   // the other tracks come along
	only    uint16 // of the sound tracks this one alone, 0 for all of them
	anew    bool   // and it takes over here from the main one, which was heard until the segment began
}

// picked is the sound track that comes first, or alone.
func (p parts) picked(own *ts.Program) *ts.Stream {
	if i := slices.IndexFunc(own.More, func(s *ts.Stream) bool { return s.PID == p.only && s.Sound() }); i >= 0 {
		return own.More[i]
	}
	return own.Audio
}

// takes says whether a unit of the segment's own file goes out as it is.
func (p parts) takes(own *ts.Program, u *ts.Unit) bool {
	switch u.Kind {
	case ts.Audio:
		return p.sung == nil && p.picked(own) == own.Audio
	case ts.Extra:
		if p.all && p.anew && u.Track.Sound() && u.PTS != ts.NoTime && u.PTS+p.s.lifted(u.PTS) < p.s.start {
			return false // it came too late for the segment before this one, and there the other was heard
		}
		return p.all && (p.only == 0 || !u.Track.Sound() || u.Track == p.picked(own))
	}
	return true
}

// note keeps the counters of tracks that may go out untouched next time. A converted voice
// has its own counters throughout, even across silence where the original has no packets.
func (p parts) note(cc ts.Continuity, u *ts.Unit) {
	if u.Kind == ts.Clock || u.Kind == ts.Audio && p.sung != nil && !p.sung.alone {
		return
	}
	cc.Note(u)
}

// made says that the picture is a rendition.
func (p parts) made() bool { return p.picture != "" && p.picture != p.s.path() }

// pesFrames is how many frames of a voice travel in one packet, a tenth of a second.
const pesFrames = 5

// chunk is a piece of anything but the picture, in transport packets, with its time in the stream's own time, which
// does not wrap.
type chunk struct {
	at  int64
	raw []byte
}

// chunks wraps a voice for a transport stream.
func (v *sung) chunks(pid uint16) []chunk {
	const wrap = 1 << 33
	var out []chunk
	for i := 0; i < len(v.frames); i += pesFrames {
		var es []byte
		for _, f := range v.frames[i:min(i+pesFrames, len(v.frames))] {
			es = append(append(es, v.head(len(f))...), f...)
		}
		out = append(out, chunk{v.due(i), ts.AppendPES(nil, pid, v.due(i)&(wrap-1), es)})
	}
	return out
}

// stream puts the parts into a transport stream like the one they came from, with its PIDs.
func (p parts) stream() ([]byte, error) {
	cc := ts.Continuity{}
	var own *ts.Program
	var beside []chunk // what is not in the file of the picture
	var b []byte
	var err error
	if p.made() || p.picture == "" {
		if own, beside, err = p.beside(cc); err != nil {
			return nil, err
		}
	}
	switch {
	case p.picture != "":
		if b, err = p.withPicture(own, beside, cc); err != nil {
			return nil, err
		}
	case own != nil:
		prog := p.program(own)
		b = soundOnly(p.sing(prog, beside), prog.Audio)
	}
	if len(b) < 2*ts.PacketSize {
		return nil, errors.New("live: a segment without anything in it")
	}
	return cc.Join(b, 0, ts.Packet(b[ts.PacketSize:]).PID()), nil
}

// program is what the tables of the parts say, made from those of the segment.
func (p parts) program(own *ts.Program) *ts.Program {
	q := *own
	switch {
	case !p.all:
		q.More = nil
	case p.only != 0:
		q.Audio, q.More = p.picked(own), slices.DeleteFunc(slices.Clone(own.More), (*ts.Stream).Sound)
	}
	prog := &q
	if p.made() && prog.Video != nil {
		prog = prog.WithVideo(prog.Video.As(ts.H264))
	}
	if p.sung != nil {
		voice := prog.Audio
		if voice == nil {
			voice = &ts.Stream{PID: prog.PCR + 1}
		}
		prog = prog.WithSound(voice.As(ts.AAC))
	}
	return prog
}

// sing puts the voice in its place among the other tracks.
func (p parts) sing(prog *ts.Program, beside []chunk) []chunk {
	if p.sung == nil {
		return beside
	}
	beside = append(p.sung.chunks(prog.Audio.PID), beside...)
	slices.SortStableFunc(beside, func(a, b chunk) int { return cmp.Compare(a.at, b.at) })
	return beside
}

// beside reads what a segment has beside its picture, as far as it is wanted.
func (p parts) beside(cc ts.Continuity) (prog *ts.Program, out []chunk, err error) {
	lift, last := int64(ts.NoTime), int64(0)
	err = units(p.s.path(), func(q *ts.Program, u *ts.Unit) {
		p.note(cc, u)
		prog = q
		if lift == ts.NoTime && u.PTS != ts.NoTime {
			lift = p.s.lifted(u.PTS)
		}
		if u.Kind != ts.Video && u.Kind != ts.Clock && p.takes(q, u) {
			if u.PTS != ts.NoTime {
				last = u.PTS + lift
			}
			out = append(out, chunk{last, bytes.Clone(u.Raw)}) // one without a time stays where it is
		}
	})
	return prog, out, err
}

// withPicture deals out what is beside the picture among the pictures. own are the tables of the segment, nil
// when the pictures come from its own file, which has them.
func (p parts) withPicture(own *ts.Program, beside []chunk, cc ts.Continuity) ([]byte, error) {
	var b []byte
	var prog *ts.Program
	lift := int64(ts.NoTime) // from the times in this file to the stream's own
	next := func(upTo int64) {
		for len(beside) > 0 && (upTo == ts.NoTime || beside[0].at <= upTo) {
			b, beside = append(b, beside[0].raw...), beside[1:]
		}
	}
	err := units(p.picture, func(q *ts.Program, u *ts.Unit) {
		if b == nil {
			prog = p.program(cmp.Or(own, q))
			beside = p.sing(prog, beside)
		}
		if p.made() {
			ts.SetPID(u.Raw, prog.Video.PID) // there is nothing else in it
		} else {
			p.note(cc, u)
		}
		if b == nil {
			b = append(make([]byte, 0, 4<<20), prog.Whole()...)
			if u.Kind == ts.Video && !ts.Packet(u.Raw).RandomAccess() {
				b = append(b, ts.Marker(prog.Video.PID, clockOf(u), false)...)
			}
		}
		switch {
		case !p.takes(q, u):
			if u.PCR != ts.NoTime { // the clock of the program travels with a track that is left out
				b = append(b, ts.Marker(prog.PCR, u.PCR, false)...)
			}
			return
		case u.Kind == ts.Video && u.DTS != ts.NoTime:
			if lift == ts.NoTime {
				lift = p.s.lifted(u.DTS)
			}
			next(u.DTS + lift)
		}
		b = append(b, u.Raw...)
	})
	if err != nil {
		return nil, err
	}
	next(ts.NoTime)
	return b, nil
}

// clockOf is a time for the program clock from a unit that brings none.
func clockOf(u *ts.Unit) int64 {
	if u.PCR != ts.NoTime || u.DTS == ts.NoTime {
		return u.PCR
	}
	const wrap = 1 << 33 * 300
	return ((u.DTS-second/5)*300%wrap + wrap) % wrap
}

// soundOnly gives sound a clock of its own, a little ahead of what is heard, as a sender would: the
// program's went with the pictures.
func soundOnly(sound []chunk, voice *ts.Stream) []byte {
	if voice == nil {
		return nil
	}
	b := append([]byte(nil), (&ts.Program{Number: 1, PMT: 0x1000, PCR: voice.PID, Audio: voice}).Tables(false, true)...)
	clock := int64(ts.NoTime)
	for _, c := range sound {
		if clock == ts.NoTime || c.at-clock > second/2 {
			clock = c.at
			b = append(b, ts.Marker(voice.PID, clockOf(&ts.Unit{PCR: ts.NoTime, DTS: c.at}), false)...)
		}
		b = append(b, c.raw...)
	}
	return b
}

// ---- fragments of MP4 ----

// opening is the initialization segment of a stretch and what went into it.
type opening struct {
	data  []byte
	sets  [][]byte // the parameter sets it carries, which the pictures need not repeat
	video mp4.VideoConfig
	sound string // codec, as a playlist says it
}

func isSet(codec string, nal []byte) (kind byte, set, idle bool) {
	if codec == ts.HEVC {
		kind = nal[0] >> 1 & 63
		return kind, kind >= 32 && kind <= 34, kind == 35
	}
	kind = nal[0] & 31
	return kind, kind == 7 || kind == 8, kind == 9
}

// trimmed is a unit without the zeros that may trail it.
func trimmed(nal []byte) []byte { return bytes.TrimRight(nal, "\x00") }

// openingOf makes it from a segment that begins with a key picture, or from what was made of that one's picture,
// and the one that says what sound there is, which is mostly the same; nil for none.
func openingOf(s *segment, path string, voiced *segment, v *voice) (*opening, error) {
	o := &opening{}
	in := *s.in
	if path != s.path() {
		in = inside{Video: ts.H264}
	}
	sets := map[byte][]byte{}
	var key []byte
	if err := units(path, func(p *ts.Program, u *ts.Unit) {
		if u.Kind == ts.Video && key == nil && u.Key != ts.NotKey && u.Params {
			es := ts.Data(nil, u.Raw)
			ts.EachNAL(es, func(nal []byte) {
				nal = trimmed(nal)
				if len(nal) < 3 {
					return
				}
				if kind, set, _ := isSet(in.Video, nal); set && sets[kind] == nil {
					sets[kind] = nal
				}
				key = sized(key, nal)
			})
		}
	}); err != nil {
		return nil, err
	}
	var conf []byte
	var err error
	if in.Video == ts.HEVC {
		o.sets = [][]byte{sets[32], sets[33], sets[34]}
		if conf, err = mp4.HVCC(sets[32], sets[33], sets[34]); err == nil {
			o.video, err = mp4.ParseHVCC(conf)
		}
	} else {
		o.sets = [][]byte{sets[7], sets[8]}
		if conf, err = mp4.AVCC(sets[7], sets[8]); err == nil {
			o.video, err = mp4.ParseAVCC(conf)
		}
	}
	if err != nil {
		return nil, fmt.Errorf("live: describing the picture of a channel: %w", err)
	}
	if in.hdr() { // which a message in front of the picture may have said, and not its parameter sets
		o.video.Color.Transfer = in.Transfer
		o.video.Color.Primaries, o.video.Color.Matrix = cmp.Or(o.video.Color.Primaries, 9), cmp.Or(o.video.Color.Matrix, 9)
	}
	picture := mp4.Out{ID: 1, Kind: mp4.Video, Codec: in.Video, Config: conf, Timescale: second, Width: o.video.Width, Height: o.video.Height,
		SarNum: o.video.SarNum, SarDen: o.video.SarDen, Color: o.video.Color}
	if in.Video == ts.HEVC {
		picture.Light = mp4.HEVCLight(conf, key)
	}
	tracks := []mp4.Out{picture}
	if voiced != nil && voiced.in.Sound != "" {
		sound, err := soundTrack(voiced, v)
		if err != nil {
			return nil, err
		}
		tracks, o.sound = append(tracks, sound), map[string]string{ts.AAC: "mp4a.40.2", ts.AC3: "ac-3", ts.EAC3: "ec-3"}[sound.Codec]
	}
	if o.data, err = mp4.Init(tracks...); err != nil {
		return nil, fmt.Errorf("live: beginning a channel: %w", err)
	}
	return o, nil
}

func soundTrack(s *segment, v *voice) (mp4.Out, error) {
	in := s.in
	out := mp4.Out{ID: 2, Kind: mp4.Audio, Codec: in.Sound, Timescale: uint32(in.Rate), Rate: in.Rate, Channels: in.Channels}
	var err error
	switch {
	case v != nil:
		out.Codec, out.Timescale, out.Rate, out.Channels = ts.AAC, uint32(v.rate), v.rate, v.channels
		out.Config, err = mp4.ASC(v.rate, v.channels)
	case in.Sound == ts.AAC:
		out.Config, err = mp4.ASC(in.Rate, in.Channels)
	default:
		var notes []note
		if notes, err = notesOf(s, 0); err == nil && len(notes) == 0 {
			err = errors.New("live: there is no sound yet")
		}
		if err == nil {
			out.Codec, out.Config, _, err = mp4.AC3Config(notes[0].Data)
		}
	}
	return out, err
}

func sized(b, nal []byte) []byte {
	n := len(nal)
	return append(append(b, byte(n>>24), byte(n>>16), byte(n>>8), byte(n)), nal...)
}

// fragment puts the segment into one fragment. Times are the stream's own, which do not wrap.
func (p parts) fragment(o *opening) ([]byte, error) {
	s := p.s
	type picture struct {
		at, shown int64
		key       bool
		data      []byte
	}
	var pictures []picture
	codec := s.in.Video
	if p.made() {
		codec = ts.H264
	}
	var notes []note
	l := &listener{codec: s.in.Sound, next: ts.NoTime}
	lift := int64(ts.NoTime)
	keep := func(n note) {
		n.at += lift
		notes = append(notes, n)
	}
	err := units(p.picture, func(prog *ts.Program, u *ts.Unit) {
		if lift == ts.NoTime && u.DTS != ts.NoTime {
			lift = s.lifted(u.DTS)
		}
		switch {
		case lift == ts.NoTime:
		case u.Kind == ts.Audio && p.sung == nil:
			l.hear(u, keep)
		case u.Kind == ts.Video && u.DTS != ts.NoTime:
			pic := picture{at: u.DTS + lift, shown: u.PTS + lift, key: u.Key != ts.NotKey, data: make([]byte, 0, len(u.Raw))}
			ts.EachNAL(ts.Data(nil, u.Raw), func(nal []byte) {
				if nal = trimmed(nal); len(nal) < 3 {
					return
				}
				_, set, idle := isSet(codec, nal)
				if idle {
					return
				}
				for _, have := range o.sets {
					if set && bytes.Equal(have, nal) {
						return
					}
				}
				pic.data = sized(pic.data, nal)
			})
			pictures = append(pictures, pic)
		}
	})
	if err != nil {
		return nil, err
	}
	switch {
	case p.sung != nil || s.in.Sound == "":
	case p.made(): // the sound is in the other file
		if notes, err = notesOf(s, 0); err != nil {
			return nil, err
		}
	default:
		l.end(keep)
	}
	var runs []mp4.Run
	if n := len(pictures); n > 0 {
		run := mp4.Run{Track: 1, Kind: mp4.Video, Base: max(pictures[0].at, 0), Samples: make([]mp4.Sample, n)}
		at, step := run.Base, int64(second/25)
		for i, x := range pictures {
			if i+1 < n {
				step = max(pictures[i+1].at-at, 1)
			} else if n > 1 {
				step = max((pictures[n-1].at-pictures[0].at)/int64(n-1), 1) // of the last one only its neighbors know
			}
			run.Samples[i] = mp4.Sample{Dur: uint32(step), Offset: int32(x.shown - at), Key: x.key, Data: x.data}
			at += step
		}
		runs = append(runs, run)
	}
	if run := p.soundRun(notes); len(run.Samples) > 0 {
		runs = append(runs, run)
	}
	if len(runs) == 0 {
		return nil, errors.New("live: a segment without anything in it")
	}
	var b bytes.Buffer
	b.Grow(int(mp4.FragmentSize(runs...)))
	if err := mp4.WriteFragment(&b, uint32(s.n+1), runs...); err != nil {
		return nil, fmt.Errorf("live: writing a fragment: %w", err)
	}
	return b.Bytes(), nil
}

func (p parts) soundRun(notes []note) mp4.Run {
	run := mp4.Run{Track: 2, Kind: mp4.Audio}
	if v := p.sung; v != nil {
		scale := func(t float64) int64 { return int64(t*float64(v.rate)/second + 0.5) }
		run.Base = scale(v.from)
		for _, f := range v.frames {
			run.Samples = append(run.Samples, mp4.Sample{Dur: 1024, Data: f})
		}
		return run
	}
	if len(notes) == 0 {
		return run
	}
	scale := func(t int64) int64 { return (t*int64(notes[0].Rate) + second/2) / second }
	run.Base = max(scale(notes[0].at), 0)
	at := run.Base
	for i, n := range notes {
		long := int64(n.Samples)
		if i+1 < len(notes) {
			if next := scale(notes[i+1].at); next-at > long+long/2 || next-at < long/2 { // some sound is missing, or came twice
				long = max(next-at, 1)
			}
		}
		at += long
		run.Samples = append(run.Samples, mp4.Sample{Dur: uint32(long), Data: n.body()})
	}
	return run
}

// served is a segment made for one request.
type served struct {
	*bytes.Reader
}

func (served) Close() error { return nil }

var _ io.ReadSeekCloser = served{}
