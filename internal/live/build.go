package live

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"

	"github.com/Exploitacious/tallylamp/internal/media/mp4"
	"github.com/Exploitacious/tallylamp/internal/media/ts"
)

// parts is what a segment is put together from when it does not go out as it lies on the disk: the
// picture from its own file or from a rendition, the sound from its own file or from a voice. Nothing
// here is slow, so nothing of it is kept.
type parts struct {
	s       *segment
	picture string // the file with the picture; "" for none
	sung    *sung  // nil: the sound of the segment itself
}

// pesFrames is how many frames of a voice travel in one packet, a tenth of a second.
const pesFrames = 5

// chunk is a piece of sound in transport packets.
type chunk struct {
	at  int64
	raw []byte
}

// chunks wraps a voice for a transport stream. Whoever sends them gives them their PID.
func (v *sung) chunks() []chunk {
	const wrap = 1 << 33
	var out []chunk
	for i := 0; i < len(v.frames); i += pesFrames {
		var es []byte
		for _, f := range v.frames[i:min(i+pesFrames, len(v.frames))] {
			es = append(append(es, v.head(len(f))...), f...)
		}
		out = append(out, chunk{v.due(i), ts.AppendPES(nil, 0, v.due(i)&(wrap-1), es)})
	}
	return out
}

// stream puts the parts into a transport stream like the one they came from.
func (p parts) stream() ([]byte, error) {
	var sound []chunk
	var voice *ts.Stream // how the tables announce the sound
	if p.sung != nil {
		sound, voice = p.sung.chunks(), (&ts.Stream{PID: 0x101}).As(ts.AAC)
	} else if err := units(p.s.path(), func(prog *ts.Program, u *ts.Unit) {
		if u.Kind == ts.Audio {
			voice = prog.Audio
			sound = append(sound, chunk{u.PTS, bytes.Clone(u.Raw)})
		}
	}); err != nil {
		return nil, err
	}
	b := p.soundOnly(sound, voice)
	if p.picture != "" {
		var err error
		if b, err = p.withPicture(sound, voice); err != nil {
			return nil, err
		}
	}
	if len(b) == 0 {
		return nil, errors.New("live: a segment without anything in it")
	}
	ts.Renumber(b, map[uint16]uint8{})
	return b, nil
}

// withPicture deals the sound out among the pictures.
func (p parts) withPicture(sound []chunk, voice *ts.Stream) ([]byte, error) {
	var b []byte
	lift := int64(ts.NoTime) // from the times in this file to those of the sound
	next := func(upTo int64) {
		for len(sound) > 0 && (upTo == ts.NoTime || sound[0].at == ts.NoTime || sound[0].at <= upTo) {
			ts.SetPID(sound[0].raw, voice.PID)
			b, sound = append(b, sound[0].raw...), sound[1:]
		}
	}
	err := units(p.picture, func(prog *ts.Program, u *ts.Unit) {
		if b == nil {
			switch {
			case voice == nil:
			case p.picture == p.s.path() && prog.Audio != nil:
				voice = prog.Audio.As(voice.Codec)
			default: // tables of another program: keep out of the way of its PIDs
				moved := *voice
				moved.PID = prog.Video.PID + 1
				voice = &moved
			}
			b = append(make([]byte, 0, 4<<20), prog.WithSound(voice).Tables(true, voice != nil)...)
			if u.Kind == ts.Video && !ts.Packet(u.Raw).RandomAccess() {
				b = append(b, ts.Marker(prog.Video.PID, clockOf(u), false)...)
			}
		}
		switch u.Kind {
		case ts.Audio:
			if u.PCR != ts.NoTime { // the clock of the program travels with sound that is left out
				b = append(b, ts.Marker(prog.PCR, u.PCR, false)...)
			}
			return
		case ts.Video:
			if u.DTS == ts.NoTime {
				break
			}
			if lift == ts.NoTime {
				lift = 0
				if p.sung != nil {
					lift = p.s.lifted(u.DTS)
				}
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
func (p parts) soundOnly(sound []chunk, voice *ts.Stream) []byte {
	if voice == nil || p.picture != "" {
		return nil
	}
	b := append([]byte(nil), (&ts.Program{Number: 1, PMT: 0x1000, PCR: voice.PID, Audio: voice}).Tables(false, true)...)
	clock := int64(ts.NoTime)
	for _, c := range sound {
		if c.at != ts.NoTime && (clock == ts.NoTime || c.at-clock > second/2) {
			clock = c.at
			b = append(b, ts.Marker(voice.PID, clockOf(&ts.Unit{PCR: ts.NoTime, DTS: c.at}), false)...)
		}
		ts.SetPID(c.raw, voice.PID)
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

// openingOf makes it from a segment that begins with a key picture, and the one that says what sound
// there is, which is mostly the same; nil for none.
func openingOf(s, voiced *segment, v *voice) (*opening, error) {
	o := &opening{}
	in := s.in
	sets := map[byte][]byte{}
	var key []byte
	if err := units(s.path(), func(p *ts.Program, u *ts.Unit) {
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
	var notes []note
	l := &listener{codec: s.in.Sound, next: ts.NoTime}
	lift := int64(ts.NoTime)
	keep := func(n note) {
		n.at += lift
		notes = append(notes, n)
	}
	err := units(s.path(), func(prog *ts.Program, u *ts.Unit) {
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
				_, set, idle := isSet(s.in.Video, nal)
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
	if p.sung == nil && s.in.Sound != "" {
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
