package film

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/Exploitacious/tallylamp/internal/media/ff"
	"github.com/Exploitacious/tallylamp/internal/media/mkv"
	"github.com/Exploitacious/tallylamp/internal/media/mp4"
)

// Sound a screen cannot play becomes AAC one segment at a time. The frames come
// out of the same bytes as the picture and pass through a short-lived ffmpeg.
// Output frames sit on one grid that starts with the film, and each run decodes
// and encodes a little before its segment and throws that away, so segments made
// apart join without a seam.
const (
	aacRate      = ff.Rate
	aacFrame     = ff.Frame
	warmFrames   = 4                      // encoded before the segment and dropped
	decoderLead  = 60 * time.Millisecond  // decoded before that
	encoderTrail = 120 * time.Millisecond // needed after the end
	soundLimit   = 30 * time.Second
)

// aacOut is how converted sound is written.
func aacOut(t *track, channels int) (mp4.Out, error) {
	asc, err := mp4.ASC(aacRate, channels)
	if err != nil {
		return mp4.Out{}, err
	}
	return mp4.Out{ID: 1, Kind: mp4.Audio, Codec: "aac", Config: asc, Timescale: aacRate, Lang: t.out.Lang, Rate: aacRate, Channels: channels}, nil
}

// aacGrid is the first grid frame that starts at or after a moment.
func aacGrid(at time.Duration) int64 {
	n := ticks(at, aacRate)
	return (n + aacFrame - 1) / aacFrame
}

func aacTime(n int64) time.Duration { return dur(n*aacFrame, aacRate) }

// convert returns the sound of segment k as AAC. whole is false when the lead-in
// was not in the house, in which case the first frame may be a little rough and
// the result is not worth keeping.
func (p *Playback) convert(ctx context.Context, src source, k int, c cut, t voice) (out []frame, whole bool, err error) {
	first, last := aacGrid(c.start), aacGrid(c.end)
	warm := min(int64(warmFrames), first)
	base := aacTime(first - warm)
	_, in, err := p.m.demux.frames(ctx, src, k, want{sound: t.track, lead: c.start - base + decoderLead, trail: encoderTrail})
	if err != nil {
		return nil, false, err
	}
	out = make([]frame, last-first)
	for i := range out {
		out[i] = frame{at: (first + int64(i)) * aacFrame, dur: aacFrame, key: true, data: ff.Silent(t.out)}
	}
	if len(in) == 0 || len(out) == 0 {
		return out, true, nil
	}
	whole = first == 0 || dur(in[0].at, t.track.out.Timescale) <= base+time.Millisecond

	// One second of offset keeps the lead-in's times positive.
	packets := make([]mkv.Packet, 0, len(in))
	for _, f := range in {
		if at := dur(f.at, t.track.out.Timescale) - base + time.Second; at >= 0 {
			packets = append(packets, mkv.Packet{At: at, Data: f.data})
		}
	}
	file := mkv.WriteSound(mkv.Sound{CodecID: t.raw.id, Private: t.raw.private, Rate: t.raw.rate, Channels: t.channels}, packets)
	samples := (warm + int64(len(out)) + 2) * aacFrame
	b, err := pipe(ctx, soundLimit, file, p.r.f.s.opt.FFmpeg,
		"-hide_banner", "-nostdin", "-loglevel", "error", "-threads", "1", "-copyts",
		"-protocol_whitelist", "pipe", "-f", "matroska", "-i", "pipe:0",
		"-map", "0:a:0", "-ac", strconv.Itoa(t.out),
		"-af", fmt.Sprintf("%s,apad,atrim=end_sample=%d", ff.Resample(aacRate, t.channels, t.out, aacRate), samples),
		"-c:a", "aac", "-b:a", strconv.Itoa(ff.Kbps(t.out))+"k", "-f", "adts", "pipe:1")
	if err != nil {
		return nil, false, err
	}
	got, err := ff.Split(b)
	if err != nil {
		return nil, false, fmt.Errorf("film: what the converter sent: %w", err)
	}
	// The encoder puts one frame of its own in front.
	got = got[min(int(warm)+1, len(got)):]
	for i := range min(len(out), len(got)) {
		out[i].data = got[i]
	}
	return out, whole, nil
}

// heard is the bandwidth to declare for a sound track.
func (t voice) heard() int64 {
	switch {
	case t.convert:
		return int64(ff.Kbps(t.out)) * 1000 * 11 / 10
	case t.codec == "eac3" || t.codec == "ac3":
		return 768_000
	}
	return int64(math.Max(float64(t.channels), 2)) * 96_000
}
