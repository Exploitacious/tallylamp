package copies

import (
	"strings"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/model"
)

func TestDecide(t *testing.T) {
	chrome := Screen{MSE: true, HDR: true, MaxHeight: 2160}
	apple := Screen{NativeHLS: true, HEVC: true, HEVC10: true, AC3: true, EAC3: true, HDR: true, MaxHeight: 2160}
	mp4 := File{Container: "mp4", Tag: "avc1", Video: "h264", Depth: 8, Chroma: 1, Height: 1080, Kbps: 2600, Packable: true, CanConvert: true,
		Sound: []FileSound{{"aac", true, true, 2, "", false, false}}}
	with := func(f File, change func(*File)) File { change(&f); return f }
	mkv := with(mp4, func(f *File) { f.Container, f.Tag = "mkv", "" })
	uhd := with(mkv, func(f *File) { f.Video, f.Depth, f.Height, f.Kbps = "hevc", 10, 2160, 6400 })
	for _, c := range []struct {
		name   string
		f      File
		ask    Ask
		mode   string
		path   string
		height int    // of a conversion
		say    string // part of it
	}{
		{"MP4 as it is", mp4, Ask{Caps: chrome}, AsFile, "as is", 0, "as it is"},
		{"MP4 with two sound tracks", with(mp4, func(f *File) { f.Sound = append(f.Sound, f.Sound[0]) }), Ask{Caps: chrome}, AsHLS, "repackaged", 0, "several sound tracks"},
		{"MP4 with subtitles", with(mp4, func(f *File) { f.Texts = 1 }), Ask{Caps: chrome}, AsHLS, "repackaged", 0, "subtitles"},
		{"MP4 tagged hev1 on Apple", with(mp4, func(f *File) { f.Video, f.Tag = "hevc", "hev1" }), Ask{Caps: apple}, AsHLS, "repackaged", 0, "Apple"},
		{"MP4 tagged hvc1 on Apple", with(mp4, func(f *File) { f.Video, f.Tag = "hevc", "hvc1" }), Ask{Caps: apple}, AsFile, "as is", 0, ""},
		{"MP4 with Dolby sound", with(mp4, func(f *File) { f.Sound = []FileSound{{"ac3", true, true, 2, "", false, false}} }), Ask{Caps: chrome}, AsHLS, "sound converted", 0, "Dolby Digital"},
		{"the same on Apple", with(mp4, func(f *File) { f.Sound = []FileSound{{"ac3", true, true, 2, "", false, false}} }), Ask{Caps: apple}, AsFile, "as is", 0, ""},
		{"MKV", mkv, Ask{Caps: chrome}, AsHLS, "repackaged", 0, "MKV"},
		{"MKV with DTS", with(mkv, func(f *File) { f.Sound = []FileSound{{"dts", false, true, 2, "", false, false}} }), Ask{Caps: chrome}, AsHLS, "sound converted", 0, "DTS"},
		{"4K HEVC without HEVC", uhd, Ask{Caps: chrome}, AsHLS, "converted", 1080, "HEVC"},
		{"4K HEVC on Apple", uhd, Ask{Caps: apple}, AsHLS, "repackaged", 0, ""},
		{"HDR without HDR", with(uhd, func(f *File) { f.HDR = true }), Ask{Caps: Screen{NativeHLS: true, HEVC: true, HEVC10: true}}, AsHLS, "converted", 1080, "HDR"},
		{"HDR on a screen that fits it to itself", with(uhd, func(f *File) { f.HDR = true }), Ask{Caps: Screen{NativeHLS: true, HEVC: true, HEVC10: true, MapsHDR: true}}, AsHLS, "repackaged", 0, ""},
		{"Dolby Vision alone", with(uhd, func(f *File) { f.HDR, f.DV = true, 5 }), Ask{Caps: apple}, "", "", 0, "Dolby Vision"},
		{"Dolby Vision over HDR10", with(uhd, func(f *File) { f.HDR, f.DV = true, 8 }), Ask{Caps: apple}, AsHLS, "repackaged", 0, ""},
		{"original wins over HDR", with(uhd, func(f *File) { f.HDR = true }), Ask{Caps: Screen{NativeHLS: true, HEVC: true, HEVC10: true}, Quality: "original"}, AsHLS, "repackaged", 0, ""},
		{"original cannot win over a codec", uhd, Ask{Caps: chrome, Quality: "original"}, AsHLS, "converted", 1080, "HEVC"},
		{"10-bit H.264", with(mkv, func(f *File) { f.Depth = 10 }), Ask{Caps: chrome}, AsHLS, "converted", 1080, "H.264"},
		{"open groups in Chrome", with(mp4, func(f *File) { f.Leans = true }), Ask{Caps: chrome}, AsHLS, "converted", 1080, "jump"},
		{"open groups on Apple", with(mp4, func(f *File) { f.Leans = true }), Ask{Caps: apple}, AsFile, "as is", 0, ""},
		{"interlaced", with(mkv, func(f *File) { f.Interlaced = true }), Ask{Caps: chrome}, AsHLS, "converted", 1080, "interlaced"},
		{"interlaced where it is woven", with(mkv, func(f *File) { f.Interlaced = true }), Ask{Caps: Screen{Interlaced: true, HDR: true}}, AsHLS, "repackaged", 0, ""},
		{"10-bit H.264 where it plays", with(mkv, func(f *File) { f.Depth = 10 }), Ask{Caps: Screen{AVC10: true, HDR: true}}, AsHLS, "repackaged", 0, ""},
		{"4:2:2 plays nowhere", with(mkv, func(f *File) { f.Depth, f.Chroma = 10, 2 }), Ask{Caps: Screen{AVC10: true, HDR: true}}, AsHLS, "converted", 1080, "H.264"},
		{"MPEG-2", with(mkv, func(f *File) { f.Video = "mpeg2" }), Ask{Caps: chrome}, AsHLS, "converted", 1080, "MPEG-2"},
		{"MPEG-2 where it plays", with(mkv, func(f *File) { f.Video = "mpeg2" }), Ask{Caps: Screen{Codecs: []string{"mpeg2"}, HDR: true}}, AsHLS, "repackaged", 0, ""},
		{"a small screen", with(mkv, func(f *File) { f.Height = 2160 }), Ask{Caps: Screen{MSE: true, HDR: true, MaxHeight: 1080}}, AsHLS, "converted", 1080, "1080 lines"},
		{"a small screen that decodes 4K", uhd, Ask{Caps: Screen{MSE: true, HEVC: true, HEVC10: true, MaxHeight: 1080, Tallest: 2160}}, AsHLS, "repackaged", 0, ""},
		{"saving data", with(mkv, func(f *File) { f.Kbps = 6000 }), Ask{Caps: chrome, Save: true}, AsHLS, "converted", 720, "save data"},
		{"saving data on a small file", mkv, Ask{Caps: chrome, Save: true}, AsHLS, "repackaged", 0, ""},
		{"720 asked", mkv, Ask{Caps: chrome, Quality: "720"}, AsHLS, "converted", 720, "720p, as you chose"},
		{"720 asked of a 480 film", with(mkv, func(f *File) { f.Height = 480 }), Ask{Caps: chrome, Quality: "720"}, AsHLS, "repackaged", 0, ""},
		{"away and it fits", mkv, Ask{Caps: chrome, Away: true, AwayKbps: 6000}, AsHLS, "repackaged", 0, ""},
		{"away and too large", mkv, Ask{Caps: chrome, Away: true, AwayKbps: 2000}, AsHLS, "converted", 480, "away"},
		{"large at home", mkv, Ask{Caps: chrome, AwayKbps: 2000}, AsHLS, "repackaged", 0, ""},
		{"the last attempt failed", mp4, Ask{Caps: chrome, Safe: true}, AsHLS, "converted", 1080, "could not play"},
		{"sound only", mkv, Ask{Caps: chrome, Quality: "audio"}, AsHLS, "sound only", 0, ""},
		{"AVI", File{Container: "avi", Video: "mpeg4", Depth: 8, Chroma: 1, Height: 480, CanConvert: true, Sound: []FileSound{{"mp3", false, false, 2, "", false, false}}}, Ask{Caps: chrome}, AsHLS, "converted", 480, "Xvid"},
		{"AVI without ffmpeg", File{Container: "avi", Video: "mpeg4", Depth: 8, Chroma: 1, Height: 480}, Ask{Caps: chrome}, "", "", 0, "ffmpeg"},
		{"no sound at all", with(mp4, func(f *File) { f.Sound = nil }), Ask{Caps: chrome}, AsFile, "as is", 0, ""},
	} {
		d := Decide(c.f, c.ask)
		if d.Mode != c.mode || d.Path != c.path || !strings.Contains(d.Say, c.say) || d.Convert != (c.height > 0) || c.height > 0 && d.Height != c.height {
			t.Errorf("%s: %+v", c.name, d)
		}
		if !strings.HasSuffix(d.Say, ".") || strings.Contains(d.Say, "—") {
			t.Errorf("%s: not a sentence: %q", c.name, d.Say)
		}
		if ask := c.ask; d.Convert && ask.Away && d.Kbps+192 > max(ask.AwayKbps, 492) {
			t.Errorf("%s: %d kbit/s do not fit %d", c.name, d.Kbps, ask.AwayKbps)
		}
	}
}

func TestHowAChannelReachesAScreen(t *testing.T) {
	channel := func(height int, shine string, channels int) *model.Facts {
		return &model.Facts{Width: height * 16 / 9, Height: height, Range: shine, Audio: []model.Sound{{Codec: "ac3", Channels: channels}}}
	}
	uhd, plain := channel(2160, model.RangeHLG, 6), channel(1080, model.RangeSDR, 6)
	for _, c := range []struct {
		f    *model.Facts
		g    Gets
		s    Screen
		want string
	}{
		{plain, Gets{}, Screen{}, ""},
		{uhd, Gets{}, Screen{HDR: true}, ""},
		{uhd, Gets{}, Screen{MapsHDR: true}, "This screen shows it without HDR"},
		{plain, Gets{Channels: 2}, Screen{}, "Stereo, made from 5.1"},
		{plain, Gets{Channels: 6}, Screen{}, "5.1, converted for this screen"},
		{channel(1080, "", 2), Gets{Channels: 6}, Screen{}, "The sound is converted for this screen"},
		{uhd, Gets{Convert: true, SDR: true, Height: 1080, Channels: 2}, Screen{}, "This screen gets 1080p without HDR. Sound: stereo, made from 5.1"},
		{uhd, Gets{Convert: true, SDR: true, Height: 720}, Screen{}, "This screen gets 720p without HDR"},
		{plain, Gets{Convert: true, Height: 720}, Screen{}, "This screen gets 720p"},
		{plain, Gets{Convert: true, Height: 1080, Channels: 2}, Screen{}, "The picture is converted for this screen. Sound: stereo, made from 5.1"},
		{plain, Gets{Silent: true}, Screen{}, "Sound only"},
		{plain, Gets{Silent: true, Channels: 2}, Screen{}, "Sound only, stereo, made from 5.1"},
	} {
		if got := ChannelHere(c.f, c.g, c.s); got != c.want {
			t.Errorf("%+v: %q, want %q", c.g, got, c.want)
		}
	}
}

// Surround sound is for loudspeakers, or for somebody who says that there are some.
func TestLoud(t *testing.T) {
	for _, c := range []struct {
		ask  Ask
		want bool
	}{
		{Ask{Caps: Screen{Channels: 6}}, true},
		{Ask{Caps: Screen{Channels: 2}}, false},
		{Wish{Surround: true}.On(Ask{Caps: Screen{Channels: 2}}), true},
		{Wish{Stereo: true}.On(Ask{Caps: Screen{Channels: 8}}), false},
	} {
		if got := c.ask.Loud(); got != c.want || Decide(File{Container: "mkv", Video: "h264", Depth: 8, Chroma: 1, Packable: true}, c.ask).Stereo == c.want {
			t.Errorf("%+v: %v", c.ask, got)
		}
	}
}
