package copies

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// Screen is what a screen can decode and show. It has the fields of api.Caps, so one
// converts to the other.
type Screen struct {
	NativeHLS bool
	MSE       bool
	HEVC      bool
	HEVC10    bool
	AV1       bool
	AC3       bool
	EAC3      bool
	HDR       bool // it shows HDR
	MaxHeight int  // lines beyond which it shows no more
	MapsHDR   bool // it has no HDR, but fits HDR pictures to itself
	DV        bool // Dolby Vision
	Channels  int  // of sound that come out of it; 0 means two
	Tallest   int  // the most lines it decodes smoothly, which can be more than it shows; 0 means MaxHeight

	// What a player that opens files by itself says it does: an app on a TV, never a browser (direct.go).
	MKV      bool     // it plays a film from the file's own byte ranges: Matroska, MP4, AVI, MPEG-TS
	DTS      bool     // it takes DTS sound, to decode or to hand to a receiver
	TrueHD   bool     // and Dolby TrueHD
	Pictures bool     // it shows subtitles stored as pictures: PGS, VobSub, DVB
	Codecs   []string // it decodes these pictures besides H.264, HEVC and AV1: "mpeg2", "vc1", "vp9", "mpeg4", "divx"

	TS         bool // it takes a channel as the transport stream that came, and picks among its tracks by itself
	Interlaced bool // it makes a smooth picture of interlaced video by itself
	AVC10      bool // H.264 with 10 bits
	MP2        bool // the sound format
}

// Surround says whether more than two channels come out of it. Who takes DTS or TrueHD has them.
func (c Screen) Surround() bool { return c.Channels > 2 || c.DTS || c.TrueHD }

// Ask is what a screen wants.
type Ask struct {
	Caps     Screen
	Quality  string // "auto", "original", "720", "480", "audio"
	Away     bool   // the screen is outside the house
	AwayKbps int    // most a screen outside the house may use; 0 means no limit
	Safe     bool   // the screen failed to decode the last attempt: take no chances
	Stereo   bool   // the person wants no surround sound
	Surround bool   // the person wants it even where the screen counts two loudspeakers
	Save     bool   // the person wants to save data, also at home
	// Languages the person understands, best first. Only a player that opens files goes by them: it
	// gets a file as it is when it takes a sound of theirs in it.
	Languages []string
	// Original: another app on the box opens it, and gets the file, whatever this screen's own player would.
	Original bool
}

// Loud says whether sound with more than two channels keeps them when it has to be converted.
func (a Ask) Loud() bool { return !a.Stereo && (a.Surround || a.Caps.Surround()) }

// SaveKbps is what a film may take for somebody who saves data.
const SaveKbps = 3500

// How a film reaches a screen.
const (
	AsFile = "file" // byte ranges of the file as it is
	AsHLS  = "hls"  // segments, repackaged or converted
)

// Decision is how to play a film on a screen.
type Decision struct {
	Mode string // AsFile, AsHLS, or "" when it cannot be played there
	Path string // "as is", "repackaged", "audio converted", "converted", "audio only"
	Say  string // why, in plain words

	Convert bool // the picture
	Silent  bool // no picture at all
	Height  int  // of the converted picture
	Kbps    int
	SDR     bool // it is made to fit a screen without HDR
	Weave   bool // the source is interlaced
	Stereo  bool // no sound with more channels
	Caps    Screen
}

// File is what the decision is made from.
type File struct {
	Container  string
	Video      string
	Tag        string // of the picture in an MP4 file that a browser can open itself
	Depth      int
	Chroma     int
	HDR        bool
	DV         int // Dolby Vision profile
	Interlaced bool
	Leans      bool // H.264 whose keyframes lean on what comes before them
	Height     int
	Kbps       int
	Packable   bool // the picture can go into segments untouched
	Sound      []FileSound
	Texts      int
	CanConvert bool
	Why        string // why ffmpeg alone can read it
	// What the reader of a player that opens files makes of this one (internal/film/reads.go).
	// Nobody knows either before the file was opened.
	Refused bool // it stops before the first picture
	Unread  bool // it finds no picture in it
}

// FileSound is one sound track of a File.
type FileSound struct {
	Codec     string
	Packable  bool
	Convertee bool // can be converted alone, without touching the picture
	Channels  int
	Lang      string // "" when the file does not say
	Aside     bool   // a commentary, or the picture described for who cannot see it
	Unread    bool   // the reader of a player that opens files finds no such track
}

// Hears says whether a sound can go to the screen untouched.
func (c Screen) Hears(codec string) bool {
	switch codec {
	case "aac":
		return true
	case "ac3":
		return c.AC3
	case "eac3":
		return c.EAC3
	case "dts":
		return c.DTS
	case "truehd":
		return c.TrueHD
	case "mp2":
		return c.MP2
	}
	return false
}

// sayAsIs is for a file that the screen's player takes as it is.
const sayAsIs = "Plays without conversion."

// Decide picks the lightest way that works: the file as it is, the same picture
// repackaged, or a conversion.
func Decide(f File, ask Ask) Decision {
	if ask.Original {
		ask.Caps.MKV = true // it finds the tracks in the file by itself
		return Decision{Mode: AsFile, Path: "as is", Say: "The original file, for the other app.", Caps: ask.Caps}
	}
	if ask.Safe {
		ask.Caps.AC3, ask.Caps.EAC3, ask.Caps.DTS, ask.Caps.TrueHD, ask.Caps.MP2 = false, false, false, false, false
	}
	d := Decision{Mode: AsHLS, Caps: ask.Caps, Stereo: !ask.Loud()}
	wish := cmp.Or(ask.Quality, "auto")
	if wish == "audio" {
		d.Silent = true
		d.Path, d.Say = "audio only", "Audio only, as you chose."
		for _, s := range f.Sound {
			if s.Convertee || s.Packable && ask.Caps.Hears(s.Codec) {
				return d
			}
		}
		return Decision{Say: "This version has no audio that can play on its own."}
	}
	if opened(f, ask, wish) {
		return Decision{Mode: AsFile, Path: "as is", Say: sayAsIs, Caps: ask.Caps}
	}

	if why := d.picture(f, ask, wish); why != "" {
		if !f.CanConvert {
			return Decision{Say: why + " Converting it needs ffmpeg, which isn't installed on the server."}
		}
		if f.DV == 5 && !ask.Caps.DV { // nothing here knows how to turn those colors into ordinary ones
			return Decision{Say: why + " Choose another version."}
		}
		d.Convert, d.SDR, d.Weave = true, f.HDR, f.Interlaced
		d.Path, d.Say = "converted", why
		return d
	}
	heard := 0
	for _, s := range f.Sound {
		if s.Packable && ask.Caps.Hears(s.Codec) || s.Convertee && f.CanConvert {
			heard++
		}
	}
	if len(f.Sound) > 0 && heard == 0 {
		if !f.CanConvert {
			return Decision{Say: fmt.Sprintf("This device can't play %s audio, and the server can't convert it without ffmpeg.", loud(f.Sound[0].Codec))}
		}
		d.size(f, ask, wish)
		d.Convert, d.SDR, d.Weave = true, f.HDR, f.Interlaced
		d.Path, d.Say = "converted", fmt.Sprintf("This device can't play %s audio.", loud(f.Sound[0].Codec))
		return d
	}
	if !f.Packable { // an MP4 without an index of its frames
		return Decision{Mode: AsFile, Path: "as is", Say: sayAsIs, Caps: ask.Caps}
	}
	one := len(f.Sound) == 0 || len(f.Sound) == 1 && (f.Sound[0].Codec == "mp3" || f.Sound[0].Packable && ask.Caps.Hears(f.Sound[0].Codec))
	if f.Container == "mp4" {
		switch {
		case f.Tag == "hev1" && ask.Caps.NativeHLS:
			d.Say = "Apple devices need a different label on this file's HEVC video, so it is repackaged. Video and audio are unchanged."
		case len(f.Sound) > 1:
			d.Say = "The file has several audio tracks, so it is repackaged to let you choose one. The video is unchanged."
		case f.Texts > 0:
			d.Say = "The file has built-in subtitles, so it is repackaged to show them. The video is unchanged."
		case one && !(ask.Caps.opens(f.Container) && (lacksDV(f, ask.Caps) || lost(f, ask) != "")):
			return Decision{Mode: AsFile, Path: "as is", Say: sayAsIs, Caps: ask.Caps}
		}
	} else {
		d.Say = fmt.Sprintf("Browsers can't open %s files, so it is repackaged. Video and audio are unchanged.", loud(f.Container))
	}
	d.Path = "repackaged"
	if len(f.Sound) > 0 && !(f.Sound[0].Packable && ask.Caps.Hears(f.Sound[0].Codec)) {
		d.Path = "audio converted"
		d.Say = fmt.Sprintf("This device can't play %s audio, so the audio is converted. The video is unchanged.", loud(f.Sound[0].Codec))
	}
	if ask.Caps.opens(f.Container) {
		d.repackaging(f, ask)
	}
	return d
}

// picture says why the picture has to be converted, or nothing.
func (d *Decision) picture(f File, ask Ask, wish string) string {
	d.size(f, ask, wish)
	c := ask.Caps
	fileOnly := "" // the screen decodes it, but only out of the file, which it is not getting
	switch f.Video {
	case "h264":
		if f.Depth > 8 && !(c.AVC10 && f.Depth == 10) || f.Chroma != 1 {
			return "Browsers can't play this version's type of H.264, so the video is converted."
		}
	case "hevc":
		if !c.HEVC || f.Depth > 8 && !c.HEVC10 {
			return "This device can't play HEVC video, so it is converted."
		}
		if f.Depth > 10 || f.Chroma != 1 {
			return "Browsers can't play this version's type of HEVC, so the video is converted."
		}
	case "av1":
		if !c.AV1 {
			return "This device can't play AV1 video, so it is converted."
		}
	default:
		switch {
		case f.Packable && c.Shows(f): // a channel: its segments are the stream as it came
		case !c.opens(f.Container):
			return fmt.Sprintf("Browsers can't play %s video, so it is converted.", loud(f.Video))
		case !c.Shows(f):
			return fmt.Sprintf("This device can't play %s video, so it is converted.", loud(f.Video))
		default:
			// Unless a limit below says why it does not get the file, it is the sound.
			fileOnly = fmt.Sprintf("This device plays %s video only from the original file, whose audio it can't play, so the video is converted.", loud(f.Video))
		}
	}
	if f.DV == 5 && !c.DV {
		return "This version's colors work only on Dolby Vision screens."
	}
	if why := lost(f, ask); why != "" && !f.Packable && c.opens(f.Container) { // nor can it be repackaged
		return why + ", so it is converted."
	}
	if !f.Packable && f.Tag == "" && fileOnly == "" {
		return fmt.Sprintf("This version has to be converted to play: %s.", cmp.Or(f.Why, "its index is unusual"))
	}
	return cmp.Or(d.limits(f, ask, wish), fileOnly)
}

// limits says why a picture the screen decodes is converted all the same: what the screen shows,
// what was chosen, and the connection. Called after size.
func (d *Decision) limits(f File, ask Ask, wish string) string {
	c := ask.Caps
	if ask.Safe {
		return "This device couldn't play the original video, so it is converted."
	}
	if wish == "original" {
		return ""
	}
	if f.Leans && c.MSE && f.CanConvert {
		return "Browsers fail when you skip around in this version, so the video is converted."
	}
	if f.HDR && !c.HDR && !c.MapsHDR {
		return "Your screen doesn't support HDR, so the colors are converted."
	}
	if f.Interlaced && !c.Interlaced {
		return "The video is interlaced, so it is converted for smooth motion."
	}
	if most := max(c.MaxHeight, c.Tallest); most > 0 && f.Height > most+most/16 {
		return fmt.Sprintf("Your screen shows up to %dp, so the video is scaled down.", most)
	}
	switch wish {
	case "720", "480":
		if d.Height < f.Height || ask.Away && over(f, ask) {
			return fmt.Sprintf("Converted to %dp, as you chose.", d.Height)
		}
	default:
		if ask.Away && over(f, ask) {
			return "You're away from home, so the video is scaled down to fit the connection."
		}
		if ask.Save && f.Kbps > SaveKbps {
			return "The video is scaled down to save data, as you prefer."
		}
	}
	return ""
}

func over(f File, ask Ask) bool { return ask.AwayKbps > 0 && f.Kbps > ask.AwayKbps }

// size picks the size and bit rate a conversion would have.
func (d *Decision) size(f File, ask Ask, wish string) {
	h := 1080
	switch wish {
	case "720":
		h = 720
	case "480":
		h = 480
	case "auto":
		if ask.Save {
			h = 720
		}
	}
	if m := ask.Caps.MaxHeight; m >= 240 {
		h = min(h, m)
	}
	if ask.Away && ask.AwayKbps > 0 {
		switch k := ask.AwayKbps; {
		case k < 1200:
			h = min(h, 360)
		case k < 2500:
			h = min(h, 480)
		case k < 4500:
			h = min(h, 720)
		}
	}
	if f.Height > 0 {
		h = min(h, f.Height)
	}
	d.Height = h &^ 1
	switch {
	case h > 720:
		d.Kbps = 8000
	case h > 480:
		d.Kbps = 4500
	case h > 360:
		d.Kbps = 2000
	default:
		d.Kbps = 1000
	}
	if ask.Away && ask.AwayKbps > 0 {
		d.Kbps = max(min(d.Kbps, ask.AwayKbps-192), 300) // the sound takes its share
	}
	// Whoever saves data, or asks for a smaller picture, is never sent more than the file itself takes, sound included; a
	// file of hardly any rate keeps half of it for the picture. A conversion nobody asked for keeps its cap: H.264 needs
	// more than HEVC or AV1 to look the same.
	if f.Kbps > 0 && (ask.Save || wish == "720" || wish == "480") {
		d.Kbps = min(d.Kbps, max(f.Kbps-192, f.Kbps/2))
	}
}

var names = map[string]string{
	"ac3": "Dolby Digital", "eac3": "Dolby Digital Plus", "aac_latm": "AAC", "truehd": "Dolby TrueHD", "dts": "DTS", "mp2": "MP2", "mp3": "MP3",
	"mpeg4": "MPEG-4 (Xvid)", "xvid": "MPEG-4 (Xvid)", "dx50": "MPEG-4 (DivX 5)", "divx": "DivX", "msmpeg4": "MPEG-4 (DivX 3)", "msmpeg4v3": "MPEG-4 (DivX 3)", "mpeg2": "MPEG-2", "mpeg2video": "MPEG-2", "mpg2": "MPEG-2",
	"mpeg1": "MPEG-1", "mpeg1video": "MPEG-1", "vc1": "VC-1", "wmv3": "WMV", "vp9": "VP9", "vp8": "VP8", "opus": "Opus", "flac": "FLAC", "vorbis": "Vorbis", "pcm": "PCM",
}

// SoundFormat is a sound format as people write it.
func SoundFormat(codec string) string { return loud(codec) }

// Loud is a format's name as people write it.
func loud(s string) string {
	if n, ok := names[s]; ok {
		return n
	}
	return strings.ToUpper(s)
}

// Gets is what a screen is sent of a channel; what is not set is as it came.
type Gets struct {
	Silent   bool // no picture, as the person chose
	Convert  bool // the picture is made anew
	Height   int  // and is this high
	SDR      bool // it was HDR, and is made to fit a screen without
	Channels int  // of sound that was made anew, 0 for none
}

// remade says what a converted picture is, where that differs from what it was.
func remade(f *model.Facts, height int, sdr bool) string {
	to := ClassOf(0, height)
	switch {
	case sdr:
		return "Converted to " + to.String() + " without HDR"
	case f != nil && f.Height > 0 && ClassOf(f.Width, f.Height) == to:
		return "Video converted for this device"
	}
	return "Converted to " + to.String()
}

// ChannelHere says in words how a channel reaches a screen: "Converted to 1080p without HDR. Audio:
// stereo, made from 5.1". Empty when nothing is changed.
func ChannelHere(f *model.Facts, g Gets, s Screen) string {
	picture, sound := "", ""
	switch {
	case g.Convert:
		picture = remade(f, g.Height, g.SDR)
	case !g.Silent && f.HDR() && !s.HDR:
		picture = "Plays without HDR"
	}
	if has := f.Channels(); g.Channels > 0 {
		switch {
		case has > g.Channels:
			sound = SoundName(g.Channels) + ", made from " + SoundName(has)
		case has > 2:
			sound = SoundName(has) + ", converted for this device"
		case picture == "" && !g.Silent: // also a commercial in stereo in the middle of a program in 5.1
			sound = "audio converted for this device"
		default:
			sound = SoundName(has) + ", converted"
		}
	}
	switch {
	case g.Silent && sound == "":
		return "Audio only"
	case g.Silent:
		return "Audio only, " + sound
	case picture == "":
		return capital(sound)
	case sound == "":
		return picture
	}
	return picture + ". Audio: " + sound
}
