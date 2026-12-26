package film

import (
	"cmp"

	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/media/mp4"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// How a film reaches a screen is decided in package copies, by the same function that
// tells a title's page what to promise.
type (
	Caps     = copies.Screen
	Ask      = copies.Ask
	Decision = copies.Decision
)

// Modes of a Decision.
const (
	AsFile = copies.AsFile
	AsHLS  = copies.AsHLS
)

// Decide picks the lightest way to play this film on a screen.
func (r *Reader) Decide(ask Ask) Decision { return copies.Decide(r.m.facts(r.f.s.CanConvert()), ask) }

func (m *media) facts(canConvert bool) copies.File {
	f := copies.File{Container: m.info.Container, Kbps: m.info.Quality.Kbps, CanConvert: canConvert, Why: m.why, Texts: len(m.of(mp4.Text)), Leans: m.leans.Load(), Refused: m.refused}
	if v := m.first(mp4.Video); v != nil {
		f.Video, f.Depth, f.Chroma = v.codec, cmp.Or(v.video.Depth, 8), cmp.Or(v.video.Chroma, 1)
		f.HDR, f.Interlaced, f.Height = v.video.Color.HDR(), v.video.Interlaced, v.out.Height
		f.DV = v.out.Light.Profile()
		f.HDR = f.HDR || f.DV > 0
		f.Packable = m.demux != nil && v.packable()
		f.Tag, f.Unread = m.tag, v.unread
	}
	for _, a := range m.of(mp4.Audio) {
		f.Sound = append(f.Sound, copies.FileSound{Codec: a.codec, Packable: a.packable(), Convertee: m.demux != nil && a.raw.id != "", Channels: a.channels, Lang: a.lang, Aside: a.aside(), Unread: a.unread})
	}
	return f
}

// dynamics is the range of a picture by its transfer function.
func dynamics(v *track) string {
	switch {
	case v.out.Light.Profile() == 5:
		return model.RangeDV
	case v.video.Color.Transfer == 16:
		return model.RangeHDR10
	case v.video.Color.Transfer == 18:
		return model.RangeHLG
	}
	return model.RangeSDR
}
