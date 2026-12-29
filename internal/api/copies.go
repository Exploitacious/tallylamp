package api

import (
	"slices"
	"strings"

	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// Wish is what somebody prefers about pictures, sound, languages and subtitles.
func (p *Prefs) Wish() copies.Wish {
	w := copies.Wish{Languages: p.Languages, Picture: p.Picture, Stereo: p.Sound == "stereo", Surround: p.Sound == "always"}
	switch p.Subtitles {
	case "", "off":
	case "auto":
		if len(p.Languages) > 0 {
			w.Text = p.Languages[0]
		}
	default:
		w.Text, w.Always = p.Subtitles, p.SubtitlesWhen != "foreign"
	}
	return w
}

// CopyOf is a copy as pages and the player show it, in words. The first of an order says why
// it is the first.
func CopyOf(c *copies.Choice, w copies.Wish) CopyLine {
	name := text.LangName
	f := c.Facts
	labelled := ""
	if l := c.Labelled(); l != "" {
		labelled = "Labeled " + name(l)
	}
	seen := copies.AsSeen(f, c.Way) // for the words about subtitles: what this screen shows of them
	theater := slices.Contains(c.Tags, copies.TagCAM)
	out := CopyLine{Source: c.Source, Label: labelOf(c, labelled), Labelled: labelled, InHouse: c.InHouse, Lang: c.Lang, Facts: f, Why: c.Why,
		Line: copies.Line(seen, c.Tags, w, name), Picture: copies.PictureWords(f, c.Tags), Sound: copies.SoundWords(f, c.Tags, name), Words: copies.TextWords(seen, c.Tags, w, name),
		Size: copies.SizeWords(f), Way: "as-is", Slow: c.Slow, Theater: theater}
	if f != nil {
		out.Spec = copies.PictureName(f)
	}
	switch {
	case c.Way.Mode == "":
		out.Way = "no"
	case c.Way.Convert:
		out.Way = "changed"
	}
	if f != nil && f.Video != "" || c.Way.Mode == "" { // before that it would be a guess
		out.Here = copies.Here(f, c.Way)
	}
	// The sentence about its length stands where both apps show a few words beside every version; the period
	// is the list's to set.
	if say := c.Run.Says(); say != "" {
		here := out.Here
		if out.Odd, out.Here = true, strings.TrimSuffix(say, "."); here != "" && here != copies.Here(nil, copies.Decision{Mode: "file"}) { // that all is well would read oddly after it
			out.Here += ". " + here
		}
	}
	return out
}

// labelOf names a copy by what is spoken in it and by what its name promises besides.
func labelOf(c *copies.Choice, labelled string) string {
	parts := []string{"Unknown language"}
	if c.Lang != "" {
		parts[0] = text.LangName(c.Lang)
	}
	if labelled != "" {
		parts = append(parts, strings.ToLower(labelled[:1])+labelled[1:])
	}
	for _, t := range c.Tags {
		if t == copies.TagCAM {
			t = "recorded in a movie theater"
		}
		parts = append(parts, t)
	}
	return strings.Join(parts, ", ")
}

// AskOf is what a screen wants, for a decision about copies.
func AskOf(c Caps, quality string, away bool, awayKbps int, safe bool) copies.Ask {
	return copies.Ask{Caps: copies.Screen(c), Quality: quality, Away: away, AwayKbps: awayKbps, Safe: safe}
}

// ReadCaps reads what a screen can do from the short form in an address, such as
// "mse.hevc.hevc10.hdr.ch6.h2160.t2160". A player that takes files and channels as they are adds its own words,
// "mkv.ts.dts.truehd.mp2.pictures.interlaced.avc10" and each further picture format it decodes: "mpeg2", "vc1", "vp9",
// "mpeg4", "divx" (a decoder of that name, which is not the same as one for MPEG-4).
func ReadCaps(s string) Caps {
	var c Caps
	for w := range splitWords(s) {
		n := 0
		for _, r := range w[1:] {
			if r >= '0' && r <= '9' && n < 100_000 {
				n = n*10 + int(r-'0')
			}
		}
		switch w {
		case "hls":
			c.NativeHLS = true
		case "mse":
			c.MSE = true
		case "hevc":
			c.HEVC = true
		case "hevc10":
			c.HEVC10 = true
		case "av1":
			c.AV1 = true
		case "ac3":
			c.AC3 = true
		case "eac3":
			c.EAC3 = true
		case "hdr":
			c.HDR = true
		case "maps":
			c.MapsHDR = true
		case "dv":
			c.DV = true
		case "mkv":
			c.MKV = true
		case "dts":
			c.DTS = true
		case "truehd":
			c.TrueHD = true
		case "pictures":
			c.Pictures = true
		case "mpeg2", "vc1", "vp9", "mpeg4", "divx":
			c.Codecs = append(c.Codecs, w)
		case "ts":
			c.TS = true
		case "interlaced":
			c.Interlaced = true
		case "avc10":
			c.AVC10 = true
		case "mp2":
			c.MP2 = true
		default:
			switch w[0] {
			case 'c':
				c.Channels = min(n, 32)
			case 'h':
				c.MaxHeight = min(n, 8640)
			case 't':
				c.Tallest = min(n, 8640)
			}
		}
	}
	return c
}

func splitWords(s string) func(func(string) bool) {
	return func(yield func(string) bool) {
		for len(s) > 0 && len(s) < 200 {
			i := 0
			for i < len(s) && s[i] != '.' {
				i++
			}
			if i > 0 && !yield(s[:i]) {
				return
			}
			s = s[min(i+1, len(s)):]
		}
	}
}
