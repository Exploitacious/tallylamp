package film

import (
	"cmp"
	"errors"
	"slices"

	"github.com/Exploitacious/tallylamp/internal/media/mkv"
	"github.com/Exploitacious/tallylamp/internal/media/mp4"
)

// Limits on what one segment may take. It is made in memory, and a file with a single
// keyframe, or one whose index names the same bytes a thousand times, would have the
// whole film in it. A minute at 35 Mbit/s fits.
const (
	maxFrame   = 32 << 20
	maxSegment = 256 << 20
	maxFrames  = 100_000
)

var errHeavy = errors.New("film: a segment is larger than any player could take")

// weight adds up the frames of a segment.
type weight struct{ bytes, frames int64 }

func (w *weight) add(frame int64) error {
	w.bytes += frame
	w.frames++
	if frame > maxFrame || w.bytes > maxSegment || w.frames > maxFrames {
		return errHeavy
	}
	return nil
}

func (w *weight) block(b *mkv.Block) error {
	for _, f := range b.Frames {
		if err := w.add(int64(len(f))); err != nil {
			return err
		}
	}
	return nil
}

// pictures lays frames in decode order out from start to end, in ticks.
//
// The file gives presentation times only. Sorted, they are the decode times:
// frames leave a decoder in the order they are shown, one at a time. When the
// segment opens with frames that lean on the one before it (an open group of
// pictures), the times are spread evenly instead, so that every segment still
// begins exactly at its keyframe and ends exactly where the next begins.
func pictures(id uint32, fs []frame, start, end int64) mp4.Run {
	run := mp4.Run{Track: id, Kind: mp4.Video, Base: start, Samples: make([]mp4.Sample, len(fs))}
	n := int64(len(fs))
	shown := make([]int64, n)
	for i, f := range fs {
		shown[i] = f.at
	}
	slices.Sort(shown)
	end = max(end, start+n)
	decode := func(i int64) int64 {
		if i == n {
			return end
		}
		return shown[i]
	}
	if shown[0] < start || shown[n-1] >= end || !distinct(shown) {
		decode = func(i int64) int64 { return start + (end-start)*i/n }
	} else {
		run.Base = shown[0]
	}
	for i, f := range fs {
		at := decode(int64(i))
		run.Samples[i] = mp4.Sample{Dur: uint32(decode(int64(i)+1) - at), Offset: int32(f.at - at), Key: f.key, Data: f.data}
	}
	return run
}

func distinct(sorted []int64) bool {
	for i := 1; i < len(sorted); i++ {
		if sorted[i] == sorted[i-1] {
			return false
		}
	}
	return true
}

// sounds lays frames of sound out one after the other.
func sounds(id uint32, fs []frame, at int64) mp4.Run {
	run := mp4.Run{Track: id, Kind: mp4.Audio, Base: at, Samples: make([]mp4.Sample, len(fs))}
	if len(fs) > 0 {
		run.Base = fs[0].at
	}
	for i, f := range fs {
		d := f.dur
		if i+1 < len(fs) {
			d = fs[i+1].at - f.at
		}
		run.Samples[i] = mp4.Sample{Dur: uint32(max(d, 0)), Data: f.data}
	}
	return run
}

// lastPicture is where the last frame of the film ends: a frame's length after
// it is shown.
func lastPicture(fs []frame, t *track) int64 {
	var top, second int64
	for _, f := range fs {
		if f.at > top {
			top, second = f.at, top
		} else {
			second = max(second, f.at)
		}
	}
	last := cmp.Or(fs[len(fs)-1].dur, top-second)
	if t.video.FPS > 0 {
		last = cmp.Or(last, int64(float64(t.out.Timescale)/t.video.FPS))
	}
	return top + max(last, 1)
}
