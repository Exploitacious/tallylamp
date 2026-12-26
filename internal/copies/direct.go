package copies

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// A player that opens files by itself (an app on a TV: Caps.MKV) gets a film's file over byte
// ranges, with every sound and subtitle track in it and nothing done to it on the way. It gets it
// when its reader finds the picture and a sound somebody would listen to in the file, it decodes
// them, and nothing else asks for a conversion: a chosen quality, the connection from outside, a
// screen without HDR.

// opens says whether this screen plays such a file from the file itself. A container is named as
// its header's reader names it, or, before anybody opened the file, by the provider's ending.
func (c Screen) opens(container string) bool {
	switch container {
	case "mkv", "matroska", "webm", "mp4", "mov", "m4v", "avi", "mpegts", "ts":
		return c.MKV
	}
	return false
}

// family is a format by the one name a screen asks for it by, whichever reader named it. "divx"
// is not MPEG-4 here: it is what a Matroska file in the wrapping of Windows calls its picture, and
// Media3 wants a decoder of that name for it.
func family(codec string) string {
	switch codec {
	case "mpeg2video":
		return "mpeg2"
	case "wvc1":
		return "vc1"
	case "vp09": // MP4
		return "vp9"
	case "mlpa":
		return "truehd"
	}
	if strings.HasPrefix(codec, "pcm_") {
		return "pcm"
	}
	return codec
}

// Shows says whether a player that takes files or streams as they are decodes this picture. "mpeg2" is one word
// for both, in a film's file and in a channel.
func (c Screen) Shows(f File) bool {
	switch v := family(f.Video); v {
	case "h264":
		return (f.Depth <= 8 || c.AVC10 && f.Depth == 10) && f.Chroma == 1
	case "mpeg2":
		return slices.Contains(c.Codecs, v) && f.Chroma == 1
	case "hevc":
		return c.HEVC && (f.Depth <= 8 || c.HEVC10 && f.Depth <= 10) && f.Chroma == 1
	case "av1":
		return c.AV1
	default:
		return slices.Contains(c.Codecs, v)
	}
}

// decodes says whether such a player makes something of a sound in a file. Every Android TV box
// decodes the plain formats by itself; Dolby, DTS and MP2, for which not every box has a decoder, go
// by what the screen says.
func (c Screen) decodes(codec string) bool {
	switch codec = family(codec); codec {
	case "mp3", "flac", "opus", "vorbis", "pcm":
		return true
	}
	return c.Hears(codec)
}

// lacksDV: Dolby Vision that this screen can't be given in the file as it is. Profile 5 has no
// picture underneath that others understand. Profile 7 has one, HDR10, but Android players do not
// fall back to it by themselves, so its Dolby Vision marks have to come off on the way.
func lacksDV(f File, c Screen) bool { return !c.DV && (f.DV == 5 || f.DV == 7) }

// lost says what the player's own reader does not get out of a file, whatever it decodes: the file,
// its picture, or every sound somebody would listen to. Empty when nothing.
func lost(f File, ask Ask) string {
	switch {
	case f.Refused:
		return "This screen's player can't open this file as it is"
	case f.Unread:
		return "This screen's player can't read the picture in this file as it is"
	case len(f.Sound) > 0 && !slices.ContainsFunc(wanted(f.Sound, ask.Languages), func(s FileSound) bool { return !s.Unread }):
		return "This screen's player can't read the sound in this file as it is"
	}
	return ""
}

// wanted are the sounds somebody would listen to: those in the first of their languages that the
// file has, else any. Commentaries and descriptions count only when there is nothing else.
func wanted(sounds []FileSound, langs []string) []FileSound {
	main := slices.DeleteFunc(slices.Clone(sounds), func(s FileSound) bool { return s.Aside })
	if len(main) == 0 {
		main = sounds
	}
	for _, l := range langs {
		var in []FileSound
		for _, s := range main {
			if strings.EqualFold(s.Lang, l) {
				in = append(in, s)
			}
		}
		if len(in) > 0 {
			return in
		}
	}
	return main
}

// opened says whether the screen gets the file as it is because it can open it itself.
func opened(f File, ask Ask, wish string) bool {
	c := ask.Caps
	if !c.opens(f.Container) || !c.Shows(f) || lacksDV(f, c) || lost(f, ask) != "" {
		return false
	}
	if len(f.Sound) > 0 && !slices.ContainsFunc(wanted(f.Sound, ask.Languages), func(s FileSound) bool { return !s.Unread && c.decodes(s.Codec) }) {
		return false
	}
	var d Decision
	d.size(f, ask, wish)
	return d.limits(f, ask, wish) == ""
}

// repackaging says for a player that opens files why it does not get this one as it is, and what
// becomes of the sound. Segments carry AAC, Dolby Digital and Dolby Digital Plus, and nothing else.
func (d *Decision) repackaging(f File, ask Ask) {
	c := ask.Caps
	why := ""
	if lacksDV(f, c) {
		why = "This screen has no Dolby Vision, so the film is repackaged without it. "
	} else if l := lost(f, ask); l != "" {
		why = l + ", so it is repackaged. "
	}
	d.Path, d.Say = "repackaged", why+"Picture and sound are untouched."
	if len(f.Sound) == 0 {
		d.Say = why + "The picture is untouched."
		return
	}
	sounds := wanted(f.Sound, ask.Languages)
	if slices.ContainsFunc(sounds, func(s FileSound) bool { return s.Packable && c.Hears(s.Codec) }) {
		return
	}
	d.Path = "sound converted"
	if i := slices.IndexFunc(sounds, func(s FileSound) bool { return c.decodes(s.Codec) }); i >= 0 {
		why += fmt.Sprintf("%s sound can't travel in the repackaged film, so it is converted.", loud(family(sounds[i].Codec)))
	} else {
		why += fmt.Sprintf("This screen can't play %s sound, so the sound is converted.", loud(family(sounds[0].Codec)))
	}
	d.Say = why + " The picture is untouched."
}

// AsSeen is what a copy holds as far as it matters on the screen it reaches this way: to a player
// that gets the file and shows subtitles stored as pictures, those are subtitles like any other.
func AsSeen(f *model.Facts, d Decision) *model.Facts {
	if f == nil || d.Mode != AsFile || !d.Caps.Pictures {
		return f
	}
	out := *f
	out.Text = slices.Clone(f.Text)
	for i := range out.Text {
		out.Text[i].Pictures = false
	}
	return &out
}
