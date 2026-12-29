package copies

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/model"
)

func pic(video string, w, h int, dynamics string, sound ...model.Sound) *model.Facts {
	depth := 8
	if dynamics != model.RangeSDR || h > 1200 && video == "hevc" {
		depth = 10
	}
	return &model.Facts{From: model.FromProvider, Video: video, Width: w, Height: h, Depth: depth, Range: dynamics, Audio: sound, Kbps: h * 3}
}

func snd(codec string, n int, lang string) model.Sound {
	return model.Sound{Codec: codec, Channels: n, Lang: lang}
}

var (
	laptop = Screen{MSE: true, MaxHeight: 1080}                                                                          // no HEVC, no HDR, two loudspeakers
	bigTV  = Screen{MSE: true, HEVC: true, HEVC10: true, AC3: true, EAC3: true, HDR: true, MaxHeight: 2160, Channels: 6} // shows it all
	plain  = Screen{MSE: true, HEVC: true, HEVC10: true, MapsHDR: true, MaxHeight: 1440, Tallest: 2160}                  // decodes it, has no HDR
	owner  = Wish{Languages: []string{"en"}, Picture: "best", Text: "en", Always: true}
	uhdHDR = Copy{Source: "4khdr", Lang: "en", Tags: []string{"4K"}, Ext: "mkv", Rank: 0, Facts: pic("hevc", 3840, 1600, "hdr10", snd("ac3", 6, "en"))}
	uhd    = Copy{Source: "4k", Lang: "en", Tags: []string{"4K"}, Ext: "mkv", Rank: 1, Facts: pic("hevc", 3840, 2160, "sdr", snd("aac", 6, ""))}
	full   = Copy{Source: "hd", Lang: "en", Ext: "mp4", Rank: 2, Facts: pic("h264", 1920, 800, "sdr", snd("aac", 2, ""))}
	small  = Copy{Source: "small", Lang: "en", Ext: "mp4", Rank: 0, Facts: pic("h264", 720, 306, "sdr", snd("aac", 2, "en"))}
	hevc   = Copy{Source: "hevc", Lang: "en", Ext: "mkv", Rank: 1, Facts: pic("hevc", 1920, 804, "sdr", snd("aac", 2, "en"))}
	// A file that was opened: HEVC, which the laptop has to have converted, with subtitles in it.
	captioned = with(hevc, func(c *Copy) {
		c.Source, c.Facts.From, c.Facts.Text = "subs", model.FromFile, []model.Words{{Lang: "en"}}
	})
	german = Copy{Source: "de4k", Lang: "de", Tags: []string{"4K"}, Ext: "mp4", Rank: 3, Facts: pic("h264", 3840, 2160, "sdr", snd("aac", 8, "de"))}
)

func with(c Copy, change func(*Copy)) Copy {
	if c.Facts != nil {
		f := *c.Facts
		f.Audio = append([]model.Sound(nil), f.Audio...)
		c.Facts = &f
	}
	change(&c)
	return c
}

func TestOrder(t *testing.T) {
	src := func(s model.SourceID) func(*Copy) { return func(c *Copy) { c.Source = s } }
	unknown := func(s model.SourceID, tags ...string) Copy {
		return Copy{Source: s, Lang: "en", Tags: tags, Ext: "mkv", Rank: 5}
	}
	for _, c := range []struct {
		name   string
		copies []Copy
		wish   Wish
		screen Screen
		change func(*Ask)
		chosen model.SourceID
		speed  int64
		want   string
		why    string // part of it
	}{
		{name: "a screen that shows it all takes 4K HDR", copies: []Copy{german, full, uhd, uhdHDR}, wish: owner, screen: bigTV, want: "4khdr 4k hd de4k", why: "HDR"},
		{name: "a laptop takes what plays as it is", copies: []Copy{uhdHDR, uhd, full, german}, wish: owner, screen: laptop, want: "hd 4k 4khdr de4k", why: "without conversion"},
		{name: "but not a picture of 306 lines", copies: []Copy{small, hevc}, wish: owner, screen: laptop, want: "hevc small", why: "sharper"},
		{name: "which a TV never had to choose", copies: []Copy{small, hevc}, wish: owner, screen: bigTV, want: "hevc small", why: "sharper"},
		{name: "in another language it is no help", copies: []Copy{small, with(hevc, func(c *Copy) { c.Lang, c.Facts.Audio[0].Lang = "de", "de" })}, wish: owner, screen: laptop, want: "small hevc", why: "language"},
		{name: "720 lines as they are are sharp enough", copies: []Copy{hevc, with(small, func(c *Copy) { c.Source, c.Facts.Width, c.Facts.Height = "720", 1280, 720 })}, wish: owner, screen: laptop, want: "720 hevc", why: "without conversion"},
		{name: "nor when it would be made as small", copies: []Copy{hevc, small}, wish: owner, screen: laptop, change: func(a *Ask) { a.Quality = "480" }, want: "small hevc", why: "without conversion"},
		{name: "nor for who saves data", copies: []Copy{hevc, small}, wish: Wish{Languages: []string{"en"}, Picture: "save"}, screen: laptop, want: "small hevc", why: "without conversion"},
		{name: "without HDR the plain 4K one", copies: []Copy{uhdHDR, uhd, full}, wish: owner, screen: plain, want: "4k 4khdr hd", why: "without HDR"},
		{name: "German 4K never beats English", copies: []Copy{german, full}, wish: owner, screen: bigTV, want: "hd de4k", why: "language"},
		{name: "unless its sound is English", copies: []Copy{with(german, func(c *Copy) { c.Facts.Audio = []model.Sound{snd("aac", 6, "en")} }), full}, wish: owner, screen: bigTV, want: "de4k hd", why: "sharper"},
		{name: "or its header shows an English track too", copies: []Copy{with(german, func(c *Copy) {
			c.Facts.From, c.Facts.Audio = model.FromFile, []model.Sound{snd("aac", 6, "de"), snd("aac", 6, "en")}
		}), full}, wish: owner, screen: bigTV, want: "de4k hd", why: "sharper"},
		{name: "French sound under an English label is doubtful", copies: []Copy{with(uhd, func(c *Copy) { c.Facts.Audio[0] = snd("ac3", 6, "fr") }), full}, wish: owner, screen: bigTV, want: "hd 4k", why: "language"},
		{name: "and comes after a copy that says nothing, before one that says German", copies: []Copy{german, with(uhd, func(c *Copy) { c.Facts.Audio[0] = snd("ac3", 6, "fr") }), with(full, func(c *Copy) { c.Source, c.Lang = "unmarked", "" })}, wish: owner, screen: bigTV, want: "unmarked 4k de4k", why: "language"},
		{name: "two languages, best first", copies: []Copy{german, full}, wish: Wish{Languages: []string{"de", "en"}, Picture: "best"}, screen: bigTV, want: "de4k hd"},
		{name: "a label counts until it is overruled", copies: []Copy{unknown("plain"), unknown("claims", "4K")}, wish: owner, screen: bigTV, want: "claims plain"},
		{name: "and not any more then", copies: []Copy{with(uhd, func(c *Copy) { c.Facts = pic("h264", 1920, 816, "sdr", snd("aac", 2, "en")) }), with(full, func(c *Copy) { c.Facts.Audio[0].Channels = 6 })}, wish: owner, screen: bigTV, want: "hd 4k", why: "surround"},
		{name: "what is labelled 4K is taken for HEVC", copies: []Copy{unknown("claims", "4K"), unknown("plain")}, wish: owner, screen: laptop, want: "plain claims"},
		{name: "a cinema recording comes last of its language", copies: []Copy{with(uhd, func(c *Copy) { c.Tags = []string{"4K", "CAM"} }), full, german}, wish: owner, screen: bigTV, want: "hd 4k de4k", why: "theater"},
		{name: "surround sound decides between equals", copies: []Copy{with(uhd, func(c *Copy) { c.Source, c.Facts.Audio[0].Channels = "stereo", 2 }), uhd}, wish: owner, screen: bigTV, want: "4k stereo", why: "surround"},
		{name: "unless stereo is wanted", copies: []Copy{with(uhd, func(c *Copy) { c.Source, c.Facts.Audio[0].Channels = "stereo", 2 }), with(uhd, func(c *Copy) { c.Rank = 9 })}, wish: Wish{Languages: []string{"en"}, Picture: "best", Stereo: true}, screen: bigTV, want: "stereo 4k"},
		{name: "wanted subtitles decide after that", copies: []Copy{uhd, with(uhd, func(c *Copy) { c.Source, c.Tags, c.Rank = "subs", []string{"4K", "Multi-sub"}, 7 })}, wish: owner, screen: bigTV, want: "subs 4k", why: "subtitle"},
		{name: "not when the speech is understood and they are for foreign speech", copies: []Copy{uhd, with(uhd, func(c *Copy) { c.Source, c.Tags, c.Rank = "subs", []string{"4K", "Multi-sub"}, 7 })}, wish: Wish{Languages: []string{"en"}, Picture: "best", Text: "en"}, screen: bigTV, want: "4k subs"},
		{name: "their subtitles are worth a conversion, whatever is known of the other copy", copies: []Copy{full, captioned}, wish: owner, screen: laptop, want: "subs hd", why: "preferred subtitles"},
		{name: "also when the other one is known to have none", copies: []Copy{with(full, func(c *Copy) { c.Facts.From = model.FromFile }), captioned}, wish: owner, screen: laptop, want: "subs hd", why: "preferred subtitles"},
		{name: "but not when only its label promises them", copies: []Copy{full, with(captioned, func(c *Copy) { c.Tags, c.Facts.From, c.Facts.Text = []string{"Multi-sub"}, model.FromProvider, nil })}, wish: owner, screen: laptop, want: "hd subs", why: "without conversion"},
		{name: "nor when they are only for foreign speech", copies: []Copy{full, captioned}, wish: Wish{Languages: []string{"en"}, Picture: "best", Text: "en"}, screen: laptop, want: "hd subs", why: "without conversion"},
		{name: "nor on a copy that this screen cannot play", copies: []Copy{with(captioned, func(c *Copy) { c.Facts.DV, c.Facts.Range = 5, "dv" }), full}, wish: owner, screen: laptop, want: "hd subs"},
		{name: "then what is here already", copies: []Copy{uhd, with(uhd, func(c *Copy) { c.Source, c.InHouse, c.Rank = "here", true, 7 })}, wish: owner, screen: bigTV, want: "here 4k", why: "saved on the server"},
		{name: "then what the provider can keep up with", copies: []Copy{with(uhd, func(c *Copy) { c.Source, c.Facts.Kbps = "huge", 40_000 }), uhd}, wish: owner, screen: bigTV, speed: 3_000_000, want: "4k huge", why: "fast enough"},
		{name: "Full HD is enough", copies: []Copy{uhdHDR, uhd, full}, wish: Wish{Languages: []string{"en"}, Picture: "1080"}, screen: bigTV, want: "hd 4khdr 4k", why: "1080p"},
		{name: "saving data", copies: []Copy{uhd, full, with(full, func(c *Copy) { c.Source, c.Facts.Width, c.Facts.Height, c.Facts.Kbps = "small", 1280, 720, 1500 })}, wish: Wish{Languages: []string{"en"}, Picture: "save"}, screen: bigTV, want: "small hd 4k", why: "saves data"},
		{name: "away from home what fits the line out of the house", copies: []Copy{uhdHDR, full}, wish: owner, screen: bigTV, change: func(a *Ask) { a.Away, a.AwayKbps = true, 3000 }, want: "hd 4khdr", why: "without conversion"},
		{name: "what failed a moment ago goes last of its language", copies: []Copy{with(uhdHDR, func(c *Copy) { c.Failed = true }), full, german}, wish: owner, screen: bigTV, want: "hd 4khdr de4k"},
		{name: "a person's own choice beats all", copies: []Copy{uhdHDR, full, german}, wish: owner, screen: bigTV, chosen: "de4k", want: "de4k 4khdr hd", why: "selected"},
		{name: "Dolby Vision alone is no use without it", copies: []Copy{with(uhdHDR, func(c *Copy) { c.Facts.DV, c.Facts.Range = 5, "dv" }), full}, wish: owner, screen: bigTV, want: "hd 4khdr"},
		{name: "one copy", copies: []Copy{full}, wish: owner, screen: laptop, want: "hd", why: "Only"},
		{name: "none", wish: owner, screen: laptop},
		{name: "the curator's order when nothing is known", copies: []Copy{with(unknown("b"), func(c *Copy) { c.Rank = 2 }), with(unknown("a"), func(c *Copy) { c.Rank = 1 }), with(unknown("c"), src("c"))}, wish: owner, screen: bigTV, want: "a b c"},
	} {
		ask := Ask{Caps: c.screen}
		if c.change != nil {
			c.change(&ask)
		}
		var got []string
		list := Order(c.copies, c.wish, ask, c.chosen, c.speed)
		for _, x := range list {
			got = append(got, string(x.Source))
		}
		if s := strings.Join(got, " "); s != c.want {
			t.Errorf("%s: %s, want %s", c.name, s, c.want)
		} else if len(list) > 0 && (!strings.Contains(list[0].Why, c.why) || !strings.HasSuffix(list[0].Why, ".")) {
			t.Errorf("%s: because %q", c.name, list[0].Why)
		}
	}
	list := Order([]Copy{uhdHDR, full}, owner, Ask{Caps: laptop}, "", 0)
	if name, other := Better(list); name != "4K HDR" || other != "4khdr" {
		t.Errorf("the better one is %q %q", name, other)
	}
	if s := Here(list[1].Facts, list[1].Way); s != "Converted to 1080p without HDR" {
		t.Errorf("here: %q", s)
	}
}

func TestWords(t *testing.T) {
	name := func(c string) string { return map[string]string{"en": "English", "de": "German", "fr": "French"}[c] }
	file := with(uhdHDR, func(c *Copy) {
		c.Facts.From, c.Facts.Bytes, c.Facts.Seconds = model.FromFile, 5_840_000_000, 6376
		c.Facts.Text = []model.Words{{Lang: "de"}, {Lang: "en"}, {Lang: "en", Forced: true}, {Lang: "fr", Pictures: true}}
	})
	for _, c := range []struct {
		f    *model.Facts
		tags []string
		want string
	}{
		{file.Facts, file.Tags, "4K HDR, 5.1, English subtitles | 4K HDR10, 3840 by 1600, HEVC | 5.1 Dolby Digital in English | English, German; others are image subtitles | 5.8 GB, 1 hour 46 minutes, 4.8 Mbps"},
		{pic("h264", 1920, 816, "sdr", snd("aac", 2, "en")), []string{"4K", "Multi-sub"}, "1080p, stereo, multiple subtitles listed | Labeled 4K, actually 1080p, 1920 by 816, H.264 | Stereo AAC in English | Multiple subtitle languages listed | 2.4 Mbps"},
		{nil, []string{"4K"}, "Labeled 4K | Labeled 4K, not checked yet | Audio details unavailable until playback | Subtitle details unavailable until playback | "},
		{nil, nil, " | Not checked yet | Audio details unavailable until playback | Subtitle details unavailable until playback | "},
	} {
		got := strings.Join([]string{Line(c.f, c.tags, owner, name), PictureWords(c.f, c.tags), SoundWords(c.f, c.tags, name), TextWords(c.f, c.tags, owner, name), SizeWords(c.f)}, " | ")
		if got != c.want {
			t.Errorf(" got %s\nwant %s", got, c.want)
		}
	}
}

// What a file's header says stays, whatever the provider says later.
func TestMerge(t *testing.T) {
	word := *pic("hevc", 3840, 2160, "sdr", snd("aac", 6, "en"))
	file := model.Facts{From: model.FromFile, Video: "h264", Width: 1920, Height: 1080, Range: "sdr"}
	if got := Merge(&word, file); got.Video != "h264" || got.Kbps != word.Kbps {
		t.Errorf("the header lost to the provider: %+v", got)
	}
	if got := Merge(&file, word); got.Video != "h264" {
		t.Errorf("a later word of the provider won: %+v", got)
	}
	// A record may say how long the file runs and nothing else: that is added, and takes nothing away.
	length := model.Facts{From: model.FromProvider, Seconds: 4800}
	for _, old := range []model.Facts{{From: model.FromProvider}, word} {
		if got := Merge(&old, length); got.Seconds != 4800 || got.Video != old.Video {
			t.Errorf("the length was not taken: %+v", got)
		}
	}
	if got := Merge(&file, length); got.Seconds != 4800 || got.Video != file.Video {
		t.Errorf("a length the header did not say was not taken: %+v", got)
	}
	file.Seconds = 5000
	if got := Merge(&file, length); got.Seconds != 5000 {
		t.Errorf("the record won over the header: %+v", got)
	}
}

// TestRealOrder counts what the order makes of facts saved from a real provider, for three
// screens: TALLYLAMP_FACTS=file, a list of copies' facts.
func TestRealOrder(t *testing.T) {
	path := os.Getenv("TALLYLAMP_FACTS")
	if path == "" {
		t.Skip("TALLYLAMP_FACTS is not set")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var all []*model.Facts
	if err := json.Unmarshal(b, &all); err != nil {
		t.Fatal(err)
	}
	for name, s := range map[string]Screen{"laptop": laptop, "TV": bigTV, "without HDR": plain} {
		n := map[string]int{}
		for _, f := range all {
			c := Copy{Source: "4k", Lang: "en", Tags: []string{"4K"}, Ext: "mkv", Facts: f}
			list := Order([]Copy{c, full}, owner, Ask{Caps: s}, "", 3_000_000)
			n[fmt.Sprintf("%s first; the 4K one: %s", list[0].Source, Here(f, Foresee(c, owner, Ask{Caps: s})))]++
		}
		for k, v := range n {
			t.Logf("%s: %3d %s", name, v, k)
		}
	}
}
