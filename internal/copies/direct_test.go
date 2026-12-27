package copies

import (
	"slices"
	"strings"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// shield is a TV box that opens files by itself and hands every kind of surround sound to a receiver.
var shield = Screen{MKV: true, HEVC: true, HEVC10: true, AC3: true, EAC3: true, DTS: true, TrueHD: true, Pictures: true, HDR: true,
	MaxHeight: 2160, Channels: 8, Codecs: []string{"mpeg2", "vc1", "vp9", "mpeg4"}}

// takesAll is one that says all there is to say: it takes channels as they come as well.
var takesAll = func() Screen {
	s := shield
	s.TS, s.Interlaced, s.AVC10, s.MP2 = true, true, true, true
	return s
}()

// A channel in MPEG-2 goes out in its segments, whatever its sound: that it can be had from a file as well does not
// send it to the converter. A film's MPEG-2 has no way but the file.
func TestOneWordForMPEG2(t *testing.T) {
	channel := File{Container: "ts", Video: "mpeg2", Depth: 8, Chroma: 1, Height: 576, Packable: true, CanConvert: true, Sound: []FileSound{{Codec: "dts", Convertee: true, Channels: 6}}}
	film := channel
	film.Packable = false
	quiet, both := Screen{TS: true, AC3: true, HDR: true, Codecs: []string{"mpeg2"}}, Screen{TS: true, MKV: true, AC3: true, HDR: true, Codecs: []string{"mpeg2"}}
	for _, c := range []struct {
		name string
		f    File
		s    Screen
		want bool // the picture is converted
	}{
		{"a channel", channel, quiet, false},
		{"a channel for a player that opens files too", channel, both, false},
		{"a channel on a screen without it", channel, Screen{TS: true, MKV: true, HDR: true}, true},
		{"a film whose sound it cannot play", film, both, true},
	} {
		if d := Decide(c.f, Ask{Caps: c.s}); d.Convert != c.want || c.want && !strings.Contains(d.Say, "MPEG-2") {
			t.Errorf("%s: %+v", c.name, d)
		}
	}
}

// TestAFileForAPlayerThatOpensIt: such a player gets the file as it is, unless there is something a
// conversion or a repackaging has to do to it. A browser that sends none of the words is not touched.
func TestAFileForAPlayerThatOpensIt(t *testing.T) {
	without := func(change func(*Screen)) Screen {
		s := shield
		s.Codecs = slices.Clone(s.Codecs)
		change(&s)
		return s
	}
	noDTS := without(func(s *Screen) { s.DTS, s.TrueHD = false, false })
	mkv := File{Container: "mkv", Video: "h264", Depth: 8, Chroma: 1, Height: 1080, Kbps: 8000, Packable: true, CanConvert: true,
		Sound: []FileSound{{Codec: "dts", Convertee: true, Channels: 6, Lang: "en"}}}
	with := func(f File, change func(*File)) File {
		f.Sound = slices.Clone(f.Sound)
		change(&f)
		return f
	}
	sound := func(s ...FileSound) File { return with(mkv, func(f *File) { f.Sound = s }) }
	uhd := with(mkv, func(f *File) { f.Video, f.Depth, f.Height, f.HDR = "hevc", 10, 2160, true })
	dv := func(profile int) File { return with(uhd, func(f *File) { f.DV = profile }) }
	ac3 := FileSound{Codec: "ac3", Packable: true, Convertee: true, Channels: 6, Lang: "en"}
	dts := mkv.Sound[0]
	german := FileSound{Codec: "ac3", Packable: true, Convertee: true, Channels: 6, Lang: "de"}
	old := func(container, video, codec string) File {
		return File{Container: container, Video: video, Depth: 8, Chroma: 1, Height: 576, Kbps: 2000, CanConvert: true, Why: "the file is old",
			Sound: []FileSound{{Codec: codec, Channels: 2}}}
	}
	for _, c := range []struct {
		name string
		f    File
		ask  Ask
		mode string
		path string
		say  string // part of it
	}{
		{"MKV with DTS", mkv, Ask{Caps: shield}, AsFile, "as is", "without conversion"},
		{"TrueHD", sound(FileSound{Codec: "truehd", Convertee: true, Channels: 8}), Ask{Caps: shield}, AsFile, "as is", ""},
		{"DTS for a screen without it", mkv, Ask{Caps: noDTS}, AsHLS, "audio converted", "can't play DTS"},
		{"a track it takes beside one it doesn't", sound(dts, ac3), Ask{Caps: noDTS}, AsFile, "as is", ""},
		{"an MP4 with two tracks and subtitles", with(sound(ac3, german), func(f *File) { f.Container, f.Tag, f.Texts = "mp4", "avc1", 3 }), Ask{Caps: shield}, AsFile, "as is", ""},
		{"an AVI of old", old("avi", "mpeg4", "mp3"), Ask{Caps: shield}, AsFile, "as is", ""},
		{"MPEG-2 in a transport stream, as ffprobe names it", old("mpegts", "mpeg2video", "ac3"), Ask{Caps: shield}, AsFile, "as is", ""},
		{"a transport stream by the provider's word", old("ts", "h264", "aac"), Ask{Caps: shield}, AsFile, "as is", ""},
		{"VC-1", old("mkv", "vc1", "dts"), Ask{Caps: shield}, AsFile, "as is", ""},
		{"VP9", old("webm", "vp9", "opus"), Ask{Caps: shield}, AsFile, "as is", ""},
		{"DivX 3, which nobody asked for", old("avi", "msmpeg4v3", "mp3"), Ask{Caps: shield}, AsHLS, "converted", "This device can't play"},
		{"MPEG-4 a screen does not decode", old("avi", "mpeg4", "mp3"), Ask{Caps: without(func(s *Screen) { s.Codecs = nil })}, AsHLS, "converted", "This device can't play"},
		{"VC-1 whose sound it cannot take", old("mkv", "vc1", "dts"), Ask{Caps: noDTS}, AsHLS, "converted", "audio it can't play"},
		{"VC-1 and a chosen size", old("mkv", "vc1", "dts"), Ask{Caps: shield, Quality: "480"}, AsHLS, "converted", "480p"},
		{"MP2, which no screen says it decodes", sound(FileSound{Codec: "mp2", Convertee: true, Channels: 2}), Ask{Caps: shield}, AsHLS, "audio converted", "MP2"},
		{"10-bit H.264", with(mkv, func(f *File) { f.Depth = 10 }), Ask{Caps: shield}, AsHLS, "converted", "H.264"},
		{"4K HEVC with HDR", uhd, Ask{Caps: shield}, AsFile, "as is", ""},

		// What such a screen says of a channel's picture and sound holds for a file's too.
		{"interlaced", with(mkv, func(f *File) { f.Interlaced = true }), Ask{Caps: shield}, AsHLS, "converted", "interlaced"},
		{"interlaced on a TV that weaves it", with(mkv, func(f *File) { f.Interlaced = true }), Ask{Caps: takesAll}, AsFile, "as is", ""},
		{"10-bit H.264 on a TV that decodes it", with(mkv, func(f *File) { f.Depth = 10 }), Ask{Caps: takesAll}, AsFile, "as is", ""},
		{"but not 12 bits", with(mkv, func(f *File) { f.Depth = 12 }), Ask{Caps: takesAll}, AsHLS, "converted", "H.264"},
		{"MP2 on a TV with a decoder for it", sound(FileSound{Codec: "mp2", Convertee: true, Channels: 2}), Ask{Caps: takesAll}, AsFile, "as is", ""},
		{"an interlaced disc in a transport stream", with(old("mpegts", "mpeg2video", "mp2"), func(f *File) { f.Interlaced = true }), Ask{Caps: takesAll}, AsFile, "as is", ""},
		{"MPEG-2 for studios", with(old("mkv", "mpeg2", "ac3"), func(f *File) { f.Chroma = 2 }), Ask{Caps: takesAll}, AsHLS, "converted", "This device can't play MPEG-2"},

		// Which sound somebody wants to hear decides, not any sound that happens to play.
		{"their language only in DTS", sound(dts, german), Ask{Caps: noDTS, Languages: []string{"en"}}, AsHLS, "audio converted", "can't play DTS"},
		{"their first language plays", sound(dts, german), Ask{Caps: noDTS, Languages: []string{"de", "en"}}, AsFile, "as is", ""},
		{"a language the file does not have", sound(dts, german), Ask{Caps: noDTS, Languages: []string{"fr"}}, AsFile, "as is", ""},
		{"only the commentary would play", sound(dts, FileSound{Codec: "ac3", Packable: true, Channels: 2, Lang: "en", Aside: true}), Ask{Caps: noDTS}, AsHLS, "audio converted", "DTS"},
		{"nothing but a commentary", sound(FileSound{Codec: "aac", Packable: true, Channels: 2, Aside: true}), Ask{Caps: shield}, AsFile, "as is", ""},

		// What the player's own reader does not get out of the file (internal/film/reads.go), whatever the box decodes.
		{"a file it refuses", with(mkv, func(f *File) { f.Refused = true }), Ask{Caps: shield}, AsHLS, "audio converted", "DTS audio can't be kept"},
		{"one that repackaging mends", with(sound(ac3), func(f *File) { f.Refused = true }), Ask{Caps: shield}, AsHLS, "repackaged", "can't open the original file, so it is repackaged"},
		{"a picture it does not find", with(sound(ac3), func(f *File) { f.Unread = true }), Ask{Caps: shield}, AsHLS, "repackaged", "can't read the video"},
		{"one that cannot be repackaged either", with(old("mpegts", "h264", "ac3"), func(f *File) { f.Unread = true }), Ask{Caps: shield}, AsHLS, "converted", "so it is converted"},
		{"an MP4 it does not find the picture in", with(sound(ac3), func(f *File) { f.Container, f.Tag, f.Unread = "mp4", "avc1", true }), Ask{Caps: shield}, AsHLS, "repackaged", "can't read the video"},
		{"an MP4 whose one sound it does not find", with(sound(ac3), func(f *File) { f.Container, f.Tag, f.Sound[0].Unread = "mp4", "avc1", true }), Ask{Caps: shield}, AsHLS, "repackaged", "can't read the audio"},
		{"an unindexed MP4 of which that is so", with(sound(ac3), func(f *File) { f.Container, f.Tag, f.Packable, f.Sound[0].Unread = "mp4", "avc1", false, true }), Ask{Caps: shield}, AsHLS, "converted", "so it is converted"},
		{"a sound it does not find beside one it does", with(sound(ac3, german), func(f *File) { f.Sound[0].Unread = true }), Ask{Caps: shield, Languages: []string{"de"}}, AsFile, "as is", ""},
		{"their language only where it does not look", with(sound(ac3, german), func(f *File) { f.Sound[0].Unread = true }), Ask{Caps: shield, Languages: []string{"en"}}, AsHLS, "repackaged", "can't read the audio"},
		{"DivX in the wrapping of Windows", old("mkv", "divx", "mp3"), Ask{Caps: shield}, AsHLS, "converted", "This device can't play DivX"},
		{"with a decoder of that name", old("mkv", "divx", "mp3"), Ask{Caps: without(func(s *Screen) { s.Codecs = append(s.Codecs, "divx") })}, AsFile, "as is", ""},
		{"VP9 as the MP4 reader names it", old("mp4", "vp09", "aac"), Ask{Caps: shield}, AsFile, "as is", ""},

		// Dolby Vision.
		{"profile 5 without it", dv(5), Ask{Caps: shield}, "", "", "Dolby Vision"},
		{"profile 5 with it", dv(5), Ask{Caps: without(func(s *Screen) { s.DV = true })}, AsFile, "as is", ""},
		{"profile 7 with it", dv(7), Ask{Caps: without(func(s *Screen) { s.DV = true })}, AsFile, "as is", ""},
		{"profile 8 without it", dv(8), Ask{Caps: shield}, AsFile, "as is", ""},
		{"profile 7 without it", with(dv(7), func(f *File) { f.Sound = []FileSound{ac3} }), Ask{Caps: shield}, AsHLS, "repackaged", "support Dolby Vision"},
		{"profile 7 whose DTS segments cannot carry", dv(7), Ask{Caps: shield}, AsHLS, "audio converted", "DTS audio can't be kept"},
		{"profile 7 in an MP4 a browser would take as it is", with(dv(7), func(f *File) {
			f.Container, f.Tag, f.Sound = "mp4", "hvc1", []FileSound{{Codec: "aac", Packable: true, Channels: 2}}
		}), Ask{Caps: shield}, AsHLS, "repackaged", "support Dolby Vision"},

		// What was chosen, and the way there, still win.
		{"HDR on a screen without", uhd, Ask{Caps: without(func(s *Screen) { s.HDR = false })}, AsHLS, "converted", "support HDR"},
		{"unless it is to be as it is", uhd, Ask{Caps: without(func(s *Screen) { s.HDR = false }), Quality: "original"}, AsFile, "as is", ""},
		{"720 asked", mkv, Ask{Caps: shield, Quality: "720"}, AsHLS, "converted", "720p"},
		{"away and too large", mkv, Ask{Caps: shield, Away: true, AwayKbps: 3000}, AsHLS, "converted", "away"},
		{"away and it fits", mkv, Ask{Caps: shield, Away: true, AwayKbps: 20_000}, AsFile, "as is", ""},
		{"saving data", mkv, Ask{Caps: shield, Save: true}, AsHLS, "converted", "save data"},
		{"a picture larger than it decodes", uhd, Ask{Caps: without(func(s *Screen) { s.MaxHeight = 1080 })}, AsHLS, "converted", "up to 1080p"},
		{"one it decodes and makes smaller itself", uhd, Ask{Caps: without(func(s *Screen) { s.MaxHeight, s.Tallest = 1080, 2160 })}, AsFile, "as is", ""},
		{"after a failure", mkv, Ask{Caps: shield, Safe: true}, AsHLS, "converted", "couldn't play"},
		{"audio only", mkv, Ask{Caps: shield, Quality: "audio"}, AsHLS, "audio only", ""},
	} {
		d := Decide(c.f, c.ask)
		if d.Mode != c.mode || d.Path != c.path || !strings.Contains(d.Say, c.say) {
			t.Errorf("%s: %q %q %q, want %q %q ...%q", c.name, d.Mode, d.Path, d.Say, c.mode, c.path, c.say)
		}
	}

	// A browser makes nothing of the file itself, so what a TV's reader lacks changes nothing for it.
	browser := Screen{MSE: true, MaxHeight: 2160}
	odd := with(sound(ac3), func(f *File) { f.Refused, f.Unread, f.Sound[0].Unread = true, true, true })
	if got, want := Decide(odd, Ask{Caps: browser}), Decide(sound(ac3), Ask{Caps: browser}); got.Say != want.Say || got.Path != want.Path {
		t.Errorf("a browser: %q %q, want %q %q", got.Path, got.Say, want.Path, want.Say)
	}

	// Converted sound keeps its channels for a screen that takes DTS or TrueHD, however many it counts.
	for _, s := range []Screen{{DTS: true}, {TrueHD: true}} {
		if d := Decide(mkv, Ask{Caps: s}); d.Stereo {
			t.Errorf("%+v: made stereo", s)
		}
	}
}

// The copy that plays, and what a title page says of it, count what such a screen gets as it is:
// DTS as surround, and subtitles stored as pictures as subtitles.
func TestOrderForAPlayerThatOpensFiles(t *testing.T) {
	film := func(src model.SourceID, rank int, text []model.Words, sound ...model.Sound) Copy {
		return Copy{Source: src, Lang: "en", Ext: "mkv", Rank: rank, Facts: &model.Facts{From: model.FromFile, Video: "h264", Width: 1920, Height: 1080,
			Depth: 8, Range: model.RangeSDR, Audio: sound, Text: text, Kbps: 8000}}
	}
	first := func(s Screen, w Wish, cs ...Copy) Choice { return Order(cs, w, Ask{Caps: s}, "", 0)[0] }
	browser := Screen{MSE: true, AC3: true, MaxHeight: 2160, Channels: 6}
	en := Wish{Languages: []string{"en"}}

	dts := film("dts", 0, nil, snd("dts", 6, "en"))
	dolby := film("dolby", 1, nil, snd("ac3", 6, "en"))
	if c := first(shield, en, dts, dolby); c.Source != "dts" || c.Way.Mode != AsFile || Here(c.Facts, c.Way) != "Plays without conversion" {
		t.Errorf("a screen that takes DTS: %s %+v", c.Source, c.Way)
	}
	if c := first(browser, en, dts, dolby); c.Source != "dolby" {
		t.Errorf("a browser still takes what needs no converting: %s", c.Source)
	}
	stereo := film("stereo", 0, nil, snd("aac", 2, "en"))
	thd := film("truehd", 1, nil, snd("truehd", 8, "en"))
	if c := first(shield, en, stereo, thd); c.Source != "truehd" || c.Why != "Includes surround audio." {
		t.Errorf("TrueHD is surround: %s %q", c.Source, c.Why)
	}

	// Subtitles only as pictures, beside a copy whose label merely promises several.
	always := Wish{Languages: []string{"en"}, Text: "en", Always: true}
	pictures := film("pictures", 1, []model.Words{{Lang: "en", Pictures: true}}, snd("aac", 2, "en"))
	labelled := Copy{Source: "labelled", Lang: "en", Ext: "mkv", Tags: []string{TagSubs}, Rank: 0,
		Facts: &model.Facts{From: model.FromProvider, Video: "h264", Width: 1920, Height: 1080, Depth: 8, Range: model.RangeSDR, Audio: []model.Sound{snd("aac", 2, "en")}}}
	c := first(shield, always, labelled, pictures)
	if c.Source != "pictures" || c.Why != "Includes your preferred subtitles." {
		t.Errorf("a screen that shows pictures: %s %q", c.Source, c.Why)
	}
	name := func(string) string { return "English" }
	if line := Line(AsSeen(c.Facts, c.Way), nil, always, name); !strings.HasSuffix(line, "English subtitles") {
		t.Errorf("its line says %q", line)
	}
	if words := TextWords(AsSeen(c.Facts, c.Way), nil, always, name); words != "English" {
		t.Errorf("its subtitles read %q", words)
	}
	if !c.Facts.Text[0].Pictures {
		t.Error("what the file holds was changed")
	}
	if c := first(browser, always, labelled, pictures); c.Source != "labelled" {
		t.Errorf("a browser cannot show them: %s", c.Source)
	}
}
