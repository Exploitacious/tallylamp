package live

import (
	"cmp"
	"errors"
	"runtime"
	"slices"
	"time"

	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/media/ts"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// CannotShow is a channel that comes in, and that this screen cannot be given. Say is a sentence for it.
type CannotShow struct{ Say string }

func (e *CannotShow) Error() string { return "live: " + e.Say }

// way is how one screen gets what one kind of file holds.
type way struct {
	rung  *rung  // the picture is made anew
	voice *voice // the sound is
	mp4   bool   // it travels in fragments of MP4: some players take HEVC and E-AC-3 from nothing else
	all   bool   // every track comes along; the others are given the main sound
	only  track  // of the sound tracks this one alone; none for all there are. A voice then takes its place
}

// plain says that the picture and the main sound are sent as they lie on the disk.
func (w way) plain() bool { return w.rung == nil && w.voice == nil && !w.mp4 }

// file says that a segment goes out as the file it is.
func (w way) file(s *segment) bool {
	return w.plain() && (w.all && w.only.PID == 0 || s.in == nil || s.in.Beside == 0)
}

// decide picks the lightest way that works, by the same rules as for films (package copies). Whether it
// comes in fragments is decided for the first segment a screen gets, and holds for all that follow.
func (r *Reel) decide(a copies.Ask, in *inside, kbps int, first, fragments bool) (way, error) {
	var w way
	switch {
	case a.Quality == "720" || a.Quality == "480" || a.Quality == "audio":
		w.rung = rungs[a.Quality]
	case a.Quality != "original" && a.Away && a.AwayKbps > 0 && (kbps == 0 || kbps > a.AwayKbps):
		w.rung = rungs["720"]
		if a.AwayKbps < 3000 {
			w.rung = rungs["480"]
		}
	case a.Quality != "original" && a.Save && (kbps == 0 || kbps > copies.SaveKbps):
		w.rung = rungs["720"]
	}
	can := r.cfg.FFmpeg != ""
	if w.rung != nil && w.rung.height > 0 && !can {
		w.rung = nil // what comes is better than nothing
	}
	if in == nil {
		return w, nil
	}
	shows := func(a copies.Ask) bool { // the picture as it is
		switch {
		case in.Video == "":
			return true
		case a.Safe && can, in.Interlaced && !a.Caps.Interlaced, in.Leans && !a.Caps.TS && can:
			return false // also when it is wanted as it comes: it would not be a picture anybody can watch
		case in.plain():
			return true
		}
		f := copies.File{Container: "ts", Video: in.Video, Depth: cmp.Or(in.Depth, 8), Chroma: cmp.Or(in.Chroma, 1), HDR: in.hdr(), Interlaced: in.Interlaced,
			Height: in.Height, Kbps: kbps, Packable: true, CanConvert: true}
		return !copies.Decide(f, a).Convert && (in.Video != ts.HEVC || first || fragments || a.Caps.TS || !a.Caps.NativeHLS)
	}
	if w.rung == nil && !shows(a) {
		w.rung = anew(a)
		if !can {
			return w, errors.Join(ErrNoConverter, &CannotShow{Say: "This channel is " + describe(in) + ", which this device can't play, and the server can't convert it without ffmpeg."})
		}
	}
	if w.rung != nil && w.rung.height > 0 {
		if _, ok := r.steps(w.rung, in); !ok {
			whole := a
			whole.Quality, whole.Away, whole.Save = "auto", false, false
			switch {
			case !shows(whole):
				return w, tooSlow(in)
			case a.Away && a.AwayKbps > 0 && kbps > a.AwayKbps:
				return w, &CannotShow{Say: "This channel is " + describe(in) + ", which is too much for your connection away from home, and the server is too slow to scale it down."}
			}
			w.rung = nil // they asked for less than there is; all of it is better than nothing
		}
	}
	whole := w.rung == nil || w.rung.whole() // as large as it can be; whoever wants it small wants nothing that takes room beside it
	switch {
	case in.Sound == "":
	case in.common():
		// It plays everywhere, and still something of this channel failed here. A screen cannot tell whether that was the
		// picture or the sound: one that has another number of channels at every commercial, say. In stereo it is the
		// same all along.
		if a.Safe && can {
			w.voice = &stereo
		}
	default:
		hears := in.Sound != ts.AAC && a.Caps.Hears(in.Sound) || a.Caps.TS && in.Sound != ts.MP2 && !in.dolby()
		// hls.js reads E-AC-3 from fragments only, and those need a picture.
		fits := in.Sound != ts.EAC3 || a.Caps.NativeHLS || a.Caps.TS || whole && in.Video != "" && (first || fragments)
		mute := in.Sound == ts.DTS && !a.Caps.DTS // who takes the stream takes what there is no word for, and for DTS there is one
		if a.Safe || !hears || !fits || mute {
			w.voice = &stereo
			if in.Roomy && a.Loud() {
				w.voice = &surround
			}
			if !can {
				return w, errors.Join(ErrNoConverter, &CannotShow{Say: "This device can't play this channel's " + copies.SoundFormat(in.Sound) + " audio, and the server can't convert it without ffmpeg."})
			}
		}
	}
	switch {
	case a.Caps.TS:
		w.all = whole
	case !first:
		w.mp4 = fragments
	default:
		w.mp4 = w.rung == nil && in.Video == ts.HEVC || whole && in.Sound == ts.EAC3 && w.voice == nil && !a.Caps.NativeHLS
	}
	if w.mp4 && !first && !whole { // the beginning it was told is about the picture as it comes
		if w.rung = nil; !shows(copies.Ask{Caps: a.Caps, Safe: a.Safe}) {
			w.rung = anew(a) // the channel turned into something else under way
		}
	}
	return w, nil
}

// anew is the conversion that keeps the size of a picture. For whoever saves data, or asked for a smaller one, it takes
// no more than what came, as with a film (package copies). Nobody else is held to that: H.264 needs more than HEVC or
// AV1 to look the same.
func anew(a copies.Ask) *rung {
	if a.Save || a.Quality == "720" || a.Quality == "480" {
		return rungs["capped"]
	}
	return full
}

// describe is what a picture is, in words.
func describe(in *inside) string {
	return copies.PictureName(&model.Facts{Width: in.Width, Height: in.Height, Range: rangeOf(in.Transfer)}) + " " + copies.VideoName(in.Video)
}

func rangeOf(transfer int) string {
	switch transfer {
	case 16:
		return model.RangeHDR10
	case 18:
		return model.RangeHLG
	}
	return model.RangeSDR
}

// ---- how much this machine can do ----

// step is a size a picture is made in. When the machine is too slow for one, the next is taken: a
// smaller picture that runs beats a large one that stops.
type step struct {
	height int
	halve  bool // 50 and 60 pictures a second become 25 and 30
}

var ladder = []step{{1080, false}, {720, false}, {720, true}}

// strain is how a kind of picture has been going.
type strain struct {
	at    int       // the step in use
	best  int       // the first one that has not been too slow
	slow  int       // conversions in a row that took longer than they play
	quick int       // and in a row that took less than a quarter of it
	over  time.Time // it was too slow even at the last step; tried again after this
	hurry bool      // it takes long enough to be made in a hurry
}

type load struct{ tall, hdr, fast, fields, gpu bool }

// kindOf is what a conversion costs by.
func (r *Reel) kindOf(in *inside) load {
	return load{tall: in.Height > 1200, hdr: in.hdr(), fast: in.FPS == 0 || in.FPS > 31 || in.Interlaced, fields: in.Interlaced, gpu: r.gpu() != ""}
}

// firstStep is a careful guess from the number of cores, because whoever has just changed the channel waits
// for it; how fast it goes says soon whether more is possible (took). Fitting HDR to an ordinary screen is
// the dear part, a twentieth of a second of work for each picture in Full HD, and it is done by the
// processor even when there is a graphics card. At the end of the ladder: not at all.
func firstStep(k load, cores int) int {
	at := func(limits ...int) int {
		i := slices.IndexFunc(limits, func(n int) bool { return n > 0 && cores >= n })
		if i < 0 {
			return len(ladder)
		}
		return i
	}
	switch {
	case k.gpu && k.hdr && k.fast: // measured on 8 cores: 2160p60 takes longer than it plays at 1080, and half of that at 720
		return at(16, 6, 2)
	case k.gpu && k.hdr:
		return at(4, 2, 1)
	case k.gpu:
		return 0
	case k.hdr && k.tall:
		return at(0, 32, 6)
	case k.hdr && k.fast:
		return at(0, 12, 3)
	case k.hdr:
		return at(12, 4, 2)
	case k.tall:
		return at(12, 6, 4)
	}
	return at(4, 2, 1)
}

// steps is the size to make a picture of this kind in. ok is false when the machine is too slow for it. What
// every screen shows is only ever made smaller by choice, and then in the size that was chosen.
func (r *Reel) steps(g *rung, in *inside) (s step, ok bool) {
	s = step{g.height, g.halve}
	if in == nil || in.plain() && !g.whole() {
		return s, true
	}
	r.strained.Lock()
	defer r.strained.Unlock()
	k := r.kindOf(in)
	st := r.strains[k]
	if st == nil {
		st = &strain{at: firstStep(k, runtime.GOMAXPROCS(0))}
		r.strains[k] = st
	}
	if !st.over.IsZero() && r.cfg.now().After(st.over) {
		*st = strain{at: len(ladder) - 1, best: len(ladder) - 1}
	}
	if st.at >= len(ladder) {
		return s, false
	}
	l := ladder[st.at]
	return step{min(g.height, l.height), g.halve || l.halve}, true
}

// took learns from a conversion how fast this machine is.
func (r *Reel) took(in *inside, media, spent time.Duration, beside int) {
	if in == nil || media < 1800*time.Millisecond {
		return // the first pieces are short, and starting takes most of their time
	}
	r.strained.Lock()
	defer r.strained.Unlock()
	st := r.strains[r.kindOf(in)]
	if st == nil || st.at >= len(ladder) {
		return
	}
	spent /= time.Duration(max(beside, 1)) // two at a time bring twice as much
	switch {
	case spent > media:
		st.slow, st.quick = st.slow+1, 0
	case spent < media/4:
		st.slow, st.quick = 0, st.quick+1
	default:
		st.slow, st.quick = 0, 0
	}
	if spent > media*3/5 {
		st.hurry = true
	} else if spent < media/3 {
		st.hurry = false
	}
	switch {
	case st.slow == 2:
		st.at++
		st.best, st.slow = st.at, 0
		r.log.Warn("converting is slower than the stream; the picture is made smaller", "step", st.at, "of", len(ladder)-1)
		if st.at >= len(ladder) {
			st.over = r.cfg.now().Add(tooSlowFor)
		}
	case st.quick == 3 && st.at > st.best:
		st.at--
		st.quick = 0
	}
}

// hurries says whether pictures of this kind are made in a hurry, so that they need not be made smaller.
func (r *Reel) hurries(in *inside) bool {
	if in == nil {
		return false
	}
	r.strained.Lock()
	defer r.strained.Unlock()
	st := r.strains[r.kindOf(in)]
	return st != nil && st.hurry
}

// tooSlowFor is how long a kind of picture is left alone that this machine could not keep up with.
const tooSlowFor = 10 * time.Minute

// giveUp notes that somebody waited in vain for the first moments of such a picture. again says that the smallest
// size has not been tried yet and may still do. HEVC is left alone at once: mostly the same channel is there in
// another format too, and that is the quicker way to a picture.
func (r *Reel) giveUp(in *inside) (again bool) {
	r.strained.Lock()
	defer r.strained.Unlock()
	st := r.strains[r.kindOf(in)]
	switch {
	case st == nil:
	case in.Video != ts.HEVC && st.at < len(ladder)-1:
		st.at, st.hurry, again = len(ladder)-1, true, true
	default:
		st.at, st.over = len(ladder), r.cfg.now().Add(tooSlowFor)
	}
	return again
}

func tooSlow(in *inside) error {
	return &CannotShow{Say: "This channel is " + describe(in) + ", which this device can't play, and the server is too slow to convert it."}
}

// ---- what a screen is told ----

// Gets is what one screen is sent of a channel.
type Gets = copies.Gets

// gets says what comes out of a way.
func (w way) gets(s step, in *inside) Gets {
	var g Gets
	if w.rung != nil {
		g.Silent = w.rung.height == 0
		if g.Convert = !g.Silent; g.Convert && in != nil {
			g.Height, g.SDR = min(s.height, in.Height), in.hdr()
		}
	}
	if w.voice != nil {
		g.Channels = w.voice.channels
	}
	return g
}
