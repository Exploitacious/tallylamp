package live

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strconv"
	"time"

	"github.com/Exploitacious/tallylamp/internal/media/ff"
	"github.com/Exploitacious/tallylamp/internal/media/mkv"
	"github.com/Exploitacious/tallylamp/internal/media/mp4"
	"github.com/Exploitacious/tallylamp/internal/media/ts"
)

// Sound stays on the disk as it came. A screen that plays it gets it untouched. For the others
// a voice is made of the main track: AAC with six channels or with two, one segment at a time and only when somebody
// asks, kept beside the segment and shared by every screen that needs the same. The picture is not
// copied for that; it is put together with the voice as a segment is sent (see parts). A voice in the format of another
// track is what whoever chose that one hears where the station does not send it (track.voice).
//
// Voices are made apart and have to join without a seam. So the frames of all of one kind lie on one grid,
// the stream's own time in steps of a frame, and each is made with a little of the sound before it,
// which is thrown away. An encoder also has to hear what comes next, and at the live edge that has not
// arrived: a voice therefore ends a little before the sound of its segment does, and the next begins
// there. Times are not moved, so nobody can tell.

const (
	aacTicks = ff.Frame * second / ff.Rate // one frame of a voice
	// voiceLag is how many frames earlier than its segment's own sound a voice ends.
	voiceLag = 3
	// warmUp is how many frames are made in front of a voice and thrown away, warmDecoder how much
	// sound in front of those only the decoder gets.
	warmUp      = 4
	warmDecoder = 60 * time.Millisecond
	// streamLead is how many seconds there are for what leads up to a voice in a stream.
	streamLead = 10
)

// voice is what sound is made into.
type voice struct {
	codec          string
	channels, rate int
}

var (
	surround = voice{ts.AAC, 6, ff.Rate}
	stereo   = voice{ts.AAC, 2, ff.Rate}
)

func (v voice) name() string { return fmt.Sprintf("%s-%d-%d", v.codec, v.channels, v.rate) }

// frame is how long one frame lasts, in ticks.
func (v voice) frame() float64 { return float64(codings[v.codec].samples) * second / float64(v.rate) }

// coding is how ffmpeg writes a codec.
type coding struct {
	encoder, format string
	samples         int // in one frame
	// ahead is how much silence the encoder puts in front of what it is given.
	ahead int
}

var codings = map[string]coding{
	ts.AAC:  {"aac", "adts", ff.Frame, ff.Frame},
	ts.LATM: {"aac", "latm", ff.Frame, ff.Frame},
	ts.MP2:  {"mp2", "mp2", 1152, 481},
	ts.AC3:  {"ac3", "ac3", 1536, 256},
	ts.EAC3: {"eac3", "eac3", 1536, 256},
}

// voice is the main sound in the format of another track, for where it stands in for that. A decoder that was set up for the
// one goes on with the other and notices nothing. nil for a format that is not made here.
//
// ponytail: DTS and Opus beside the main sound of a channel are nowhere to be found, so whoever chooses such a track hears
// nothing where it is missing. A line in codings, and how to tell their frames apart (ts.NextSound), would do.
func (t track) voice() *voice {
	v := voice{t.Codec, cmp.Or(t.Channels, 2), cmp.Or(t.Rate, ff.Rate)} // of one that was never heard nobody knows more
	switch t.Codec {
	case ts.AAC, ts.LATM:
		if v.channels > 2 {
			v.channels = 6
		}
	case ts.AC3, ts.EAC3:
		if v.rate < 32000 { // which some decoders know, and no encoder
			v.rate = ff.Rate
		}
	case ts.MP2:
	default:
		return nil
	}
	return &v
}

// kbps is what it takes.
func (v voice) kbps() int {
	if v.codec == ts.MP2 && v.rate < 32000 {
		return min(ff.Kbps(v.channels), 160) // there is no more in that format
	}
	return ff.Kbps(v.channels)
}

// split takes apart what an encoder wrote. Frames of AAC lose their heads, which fragments of MP4 do without.
func (v voice) split(b []byte) (out [][]byte, err error) {
	if v.codec == ts.AAC {
		return ff.Split(b)
	}
	for {
		f, rest, ok := ts.NextSound(v.codec, b, true)
		if !ok {
			if len(rest) > 0 {
				return nil, errors.New("live: the sound ends early")
			}
			return out, nil
		}
		out, b = append(out, f.Data), rest
	}
}

// note is one frame of the sound that came in. Of sound that we do not take apart into frames (LATM and the
// like) it is what one unit of the stream holds, in the packets it came in.
type note struct {
	at, dur int64
	nth     int64 // the number of the packet it begins in, where they have one
	ts.SoundFrame
	track *ts.Program // set when Data is packets: the tables that belong to them
	says  bool        // and that they say what they are, which in LATM only some do
}

// listener takes the frames out of units of sound.
type listener struct {
	codec string
	left  []byte // the beginning of a frame that goes on in the next unit
	next  int64  // when that is due
	es    []byte

	nth, was int64 // the numbers of this unit and the one before
}

func (l *listener) hear(u *ts.Unit, fn func(note)) {
	before := len(l.left)
	l.es = ts.Data(append(l.es[:0], l.left...), u.Raw)
	l.take(l.es, before, u.PTS, false, fn)
	l.was = l.nth
}

// end hands out the last frame.
func (l *listener) end(fn func(note)) { l.take(l.left, len(l.left), ts.NoTime, true, fn) }

// take reads frames. The first that begins behind the first before bytes is due at pts.
func (l *listener) take(es []byte, before int, pts int64, end bool, fn func(note)) {
	all, at := len(es), l.next
	for {
		f, rest, ok := ts.NextSound(l.codec, es, end)
		begins := all - len(rest)
		if ok {
			begins -= len(f.Data)
		}
		if begins >= before && pts != ts.NoTime {
			at, pts = pts, ts.NoTime
		}
		if !ok {
			l.left, l.next = append(l.left[:0:0], rest...), at
			return
		}
		n := note{at: at, dur: int64(f.Samples) * second / int64(f.Rate), nth: l.nth, SoundFrame: f}
		if begins < before {
			n.nth = l.was
		}
		n.Data = append([]byte(nil), f.Data...)
		if at != ts.NoTime {
			fn(n)
			at += n.dur
		}
		es = rest
	}
}

// sameSound says whether one decoder can go on from one frame to the other.
func (n note) sameSound(o note) bool { return n.AudioInfo == o.AudioInfo }

// matroska is how a decoder learns what it gets.
func (n note) matroska() (mkv.Sound, error) {
	s := mkv.Sound{Rate: float64(n.Rate), Channels: n.Channels}
	switch n.Codec {
	case ts.AC3:
		s.CodecID = "A_AC3"
	case ts.EAC3:
		s.CodecID = "A_EAC3"
	case ts.MP2:
		s.CodecID = "A_MPEG/L" + strconv.Itoa(4-int(n.Data[1]>>1&3))
	case ts.AAC:
		asc, err := mp4.ASC(n.Rate, n.Channels)
		if err != nil {
			return s, err
		}
		s.CodecID, s.Private = "A_AAC", asc
	default:
		return s, fmt.Errorf("live: sound in %q is not converted here", n.Codec)
	}
	return s, nil
}

// body is the frame as Matroska wants it.
func (n note) body() []byte {
	if n.Codec == ts.AAC {
		if _, b, _, _, err := ff.Next(n.Data); err == nil && b != nil {
			return b
		}
	}
	return n.Data
}

// voiceArgs converts what matroska describes, with so many channels, or a transport stream. The first
// sample that comes out is the one due a second into the input, or streamLead of a stream. samples ends it there;
// 0 lets it run.
func voiceArgs(v voice, from, samples int, stream bool) []string {
	first := int64(v.rate)
	if stream {
		first *= streamLead
	}
	c := codings[v.codec]
	filter := ff.Resample(v.rate, from, v.channels, first)
	if samples > 0 {
		filter += fmt.Sprintf(",apad,atrim=end_sample=%d", samples)
	}
	format, look := "matroska", "20000"
	if stream {
		format, look = "mpegts", "1000000" // it is all there already, and has to be recognized
	}
	args := append(head(), "-threads", "1", "-copyts", "-probesize", look, "-analyzeduration", "0")
	if !stream {
		// A transport stream can take the whole segment to probe. With nobuffer those packets are lost.
		args = append(args, "-fflags", "+nobuffer")
	}
	args = append(args, "-f", format, "-i", "pipe:0", "-map", "0:a:0", "-ac", strconv.Itoa(v.channels), "-af", filter,
		"-c:a", c.encoder, "-b:a", strconv.Itoa(v.kbps())+"k", "-flush_packets", "1")
	if v.codec == ts.LATM {
		args = append(args, "-smc-interval", "1") // each frame says how to read it, so a decoder can begin with any
	}
	return append(args, "-f", c.format, "pipe:1")
}

// speak makes n frames of a voice out of notes, the first due at from. What the notes hold before that
// warms up the decoder and the encoder. Where the number of channels changes, or some sound is missing,
// each side is made on its own: a decoder cannot be led across, and what cannot be heard anyway is the
// fiftieth of a second in which one fades into the other.
func (r *Reel) speak(ctx context.Context, notes []note, v voice, from float64, n int) ([][]byte, error) {
	out := make([][]byte, n)
	c := codings[v.codec]
	// The sound begins so much before the first frame that with the encoder's own silence it is whole frames.
	fill := float64(c.samples-c.ahead) * second / float64(v.rate)
	due := func(i int) float64 { return from + float64(i)*v.frame() }
	first := func(at int64) int { // the first frame due at or after a moment
		return min(max(int(math.Ceil((float64(at)-from)/v.frame()-1e-6)), 0), n)
	}
	for i := range notes {
		if i > 0 && notes[i].track != nil && !notes[i].says { // it is what the one before it was
			notes[i].AudioInfo = notes[i-1].AudioInfo
		}
	}
	for len(notes) > 0 {
		k := 1
		for k < len(notes) && notes[k].sameSound(notes[0]) && notes[k].at-notes[k-1].at-notes[k-1].dur < second {
			k++
		}
		run := notes[:k]
		notes = notes[k:]
		i, end := first(run[0].at), first(run[k-1].at+run[k-1].dur)
		if len(notes) == 0 {
			end = n
		} else {
			end = min(end, first(notes[0].at))
		}
		if i >= end || run[0].track != nil && run[0].track.Audio.Codec == ts.LATM && run[0].Rate == 0 {
			continue // the last is the beginning of a channel, before anything has said how to read it
		}
		in, err := wrapped(run, due(i-warmUp)-fill)
		if err != nil {
			return nil, err
		}
		b, err := r.runOnce(ctx, voiceArgs(v, run[0].Channels, (warmUp+end-i+2)*c.samples, run[0].track != nil), in)
		if err != nil {
			return nil, err
		}
		got, err := v.split(b)
		if err != nil {
			return nil, fmt.Errorf("live: what the converter sent: %w", err)
		}
		copy(out[i:end], got[min(warmUp+1, len(got)):]) // the first is that silence
	}
	for i := range out {
		if v.codec != ts.AAC {
			break // it stands in for a track, for a player that takes a hole in the sound as it is
		}
		if out[i] == nil {
			out[i] = ff.Silent(v.channels)
		}
		if out[i] == nil {
			return nil, errors.New("live: there is no silence with so many channels")
		}
	}
	return out, nil
}

// wrapped is a run of notes as ffmpeg is given it, moved so that what is due at base is due where voiceArgs says. What
// comes long before that is left out, unless a decoder needs it to know what it gets.
func wrapped(run []note, base float64) ([]byte, error) {
	first := slices.IndexFunc(run, func(f note) bool { return float64(f.at+f.dur) > base-warmDecoder.Seconds()*second })
	first = max(first, 0)
	if run[0].track != nil {
		for i := first; i >= 0 && base-float64(run[i].at) < (streamLead-1)*second; i-- {
			if run[i].says {
				first = i
				break
			}
		}
		b := run[0].track.Tables(false, true)
		for _, f := range run[first:] {
			b = append(b, f.Data...)
		}
		ts.Shift(b, streamLead*second-int64(base))
		return b, nil
	}
	run = run[first:]
	s, err := run[0].matroska()
	if err != nil {
		return nil, err
	}
	var in []mkv.Packet
	for _, f := range run {
		if at := time.Duration((float64(f.at)-base)/second*float64(time.Second)) + time.Second; at >= time.Second-warmDecoder {
			in = append(in, mkv.Packet{At: at, Data: f.body()})
		}
	}
	return mkv.WriteSound(s, in), nil
}

// up is a / b rounded up.
func up(a, b int64) int64 {
	if a >= 0 {
		return (a + b - 1) / b
	}
	return a / b
}

// frames says which frames of the grid make the voice of a segment. before is the segment before it, if
// that is there. A stretch without any sound is given silence, or a player would wait for it.
func (s *segment) frames(before *segment, v voice) (from, to int64) {
	lag := int64(voiceLag * v.frame())
	due := func(at int64) int64 { return int64(math.Ceil(float64(at)/v.frame() - 1e-6)) } // the first frame that is not before that
	begins, ends := s.heard[0], s.heard[1]
	if ends == 0 {
		begins, ends = s.start, s.start+s.dur+lag
	}
	from = due(begins)
	if b := before; b != nil && b.n == s.n-1 && b.disc == s.disc && b.heard[1] != 0 && abs(b.heard[1]-begins) < second/10 {
		from = due(b.heard[1] - lag)
	}
	if s.final {
		return from, max(due(ends), from)
	}
	return from, max(due(ends-lag), from)
}

// lifted is what to add to the times in a file to get the stream's own time, which does not wrap.
func (s *segment) lifted(at int64) int64 {
	const wrap = 1 << 33
	return int64(math.Round(float64(s.start-at)/wrap)) * wrap
}

// notesOf reads the main sound of a segment, or the end of it.
func notesOf(s *segment, tail int64) ([]note, error) {
	var l *listener
	var out []note
	lift := int64(ts.NoTime)
	keep := func(n note) {
		if n.at += lift; tail == 0 || n.track != nil || n.at+n.dur > s.heard[1]-tail {
			out = append(out, n)
		}
	}
	whole := s.in != nil && !s.in.tapped() && !s.in.common() // units are kept as they are
	var last note
	err := units(s.path(), func(p *ts.Program, u *ts.Unit) {
		if lift == ts.NoTime && u.PTS != ts.NoTime {
			lift = s.lifted(u.PTS)
		}
		if u.Kind != ts.Audio || lift == ts.NoTime {
			return
		}
		if whole {
			if u.PTS == ts.NoTime {
				return
			}
			n := note{at: u.PTS, track: p, says: u.Sound.Rate > 0, SoundFrame: ts.SoundFrame{AudioInfo: u.Sound, Data: bytes.Clone(u.Raw)}}
			if last.track != nil {
				last.dur = n.at - last.at
				keep(last)
			}
			last = n
			return
		}
		if l == nil {
			l = &listener{codec: p.Audio.Codec, next: ts.NoTime}
		}
		l.hear(u, keep)
	})
	if l != nil {
		l.end(keep)
	}
	if last.track != nil {
		last.dur = max(s.heard[1]-lift-last.at, 1)
		keep(last)
	}
	return out, err
}

// reading passes on what a demuxer finds in a file.
type reading struct {
	fn   func(*ts.Program, *ts.Unit)
	prog *ts.Program
}

func (r *reading) Program(p *ts.Program) { r.prog = p }
func (r *reading) Unit(u *ts.Unit)       { r.fn(r.prog, u) }

// units reads one of our files.
func units(path string, fn func(*ts.Program, *ts.Unit)) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("live: reading a segment: %w", err)
	}
	d := ts.NewDemuxer(&reading{fn: fn})
	d.Ours = true
	d.Write(b) // never fails
	d.Flush()
	return nil
}

// sung is a finished voice of one segment.
type sung struct {
	voice
	from   float64 // when the first frame is due, in the stream's own time
	frames [][]byte
	alone  bool // it stands between segments whose sound goes out as it came
}

func (v *sung) due(i int) int64 { return int64(math.Round(v.from + float64(i)*v.frame())) }

var aacRates = map[int]byte{96000: 0, 88200: 1, 64000: 2, 48000: 3, 44100: 4, 32000: 5, 24000: 6, 22050: 7, 16000: 8, 12000: 9, 11025: 10, 8000: 11}

// head is what ADTS puts in front of a frame, nothing for the codecs whose frames are kept whole.
func (v voice) head(size int) []byte {
	if v.codec != ts.AAC {
		return nil
	}
	size += 7
	ch := byte(v.channels)
	if ch == 8 {
		ch = 7
	}
	return []byte{0xff, 0xf1, 1<<6 | aacRates[v.rate]<<2 | ch>>2, ch<<6 | byte(size>>11), byte(size >> 3), byte(size<<5) | 0x1f, 0xfc}
}

// makeVoice is the sound of a segment for screens that cannot play what came.
func (r *Reel) makeVoice(ctx context.Context, q *rendition, before, s *segment, v voice, tap *tap) (*sung, error) {
	from, to := s.frames(before, v)
	out := &sung{voice: v, from: float64(from) * v.frame()}
	follows := before != nil && before.disc == s.disc && before.n == s.n-1
	if lo, hi := s.spoken[0], s.spoken[1]; tap != nil && lo != 0 {
		if follows && before.spoken[0] != 0 { // it begins with the end of that one's sound
			lo = before.spoken[0]
		}
		if out.frames = tap.take(from, to, lo, hi); out.frames != nil {
			return out, nil
		}
	}
	var notes []note
	var err error
	if follows {
		if notes, err = notesOf(before, int64((voiceLag+warmUp+1)*v.frame()+warmDecoder.Seconds()*second)); err != nil {
			return nil, err
		}
	}
	own, err := notesOf(s, 0)
	if err != nil {
		return nil, err
	}
	leave, err := r.place(ctx, &r.voices, q)
	if err != nil {
		return nil, err
	}
	defer leave()
	out.frames, err = r.speak(ctx, append(notes, own...), v, out.from, int(to-from))
	return out, err
}

// mendVoice makes the sound of a segment anew that has other channels further in, all of it with
// those of its beginning. A browser is told once how many there are, and gives up when it finds others.
func (r *Reel) mendVoice(ctx context.Context, q *rendition, s *segment) (*sung, error) {
	v := voice{ts.AAC, s.in.Channels, s.in.Rate}
	notes, err := notesOf(s, 0)
	if err != nil {
		return nil, err
	}
	leave, err := r.place(ctx, &r.voices, q)
	if err != nil {
		return nil, err
	}
	defer leave()
	out := &sung{voice: v, from: float64(s.heard[0]), alone: true}
	out.frames, err = r.speak(ctx, notes, v, out.from, int(math.Round(float64(s.heard[1]-s.heard[0])/v.frame())))
	return out, err
}
