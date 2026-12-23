package upstream

import (
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"slices"
	"strconv"
	"strings"

	"github.com/Exploitacious/tallylamp/internal/flex"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// probe is what the provider's own look at a file found: ffprobe's words about its first
// picture and its first sound, as they come. Providers pass on covers as pictures, numbers
// as strings, and leave out what they like.
type probe struct {
	Video flex.Object[probeStream] `json:"video"`
	Audio flex.Object[probeStream] `json:"audio"`
}

type probeStream struct {
	Kind     flex.String `json:"codec_type"`
	Codec    flex.String `json:"codec_name"`
	Tag      flex.String `json:"codec_tag_string"`
	Width    flex.Int    `json:"width"`
	Height   flex.Int    `json:"height"`
	Pixels   flex.String `json:"pix_fmt"`
	Bits     flex.Int    `json:"bits_per_raw_sample"`
	Transfer flex.String `json:"color_transfer"`
	Field    flex.String `json:"field_order"`
	Rate     flex.String `json:"avg_frame_rate"`
	RateAlt  flex.String `json:"r_frame_rate"`
	Channels flex.Int    `json:"channels"`
	Layout   flex.String `json:"channel_layout"`
	Duration flex.Float  `json:"duration"`
	BitRate  flex.Float  `json:"bit_rate"`

	Disposition flex.Object[struct {
		Cover flex.Int `json:"attached_pic"`
	}] `json:"disposition"`
	Tags flex.Object[struct {
		Language flex.String `json:"language"`
		Length   flex.String `json:"DURATION"`
		LengthEN flex.String `json:"DURATION-eng"`
		Type     flex.String `json:"MIMETYPE"`
	}] `json:"tags"`
	Side jsontext.Value `json:"side_data_list"`
}

// covers are picture formats no film comes in.
var covers = []string{"mjpeg", "png", "bmp", "gif", "webp", "tiff", "jpeg2000", "jpegls"}

var probeCodecs = map[string]string{
	"h265": "hevc", "avc1": "h264", "mpeg2video": "mpeg2", "mpeg1video": "mpeg1", "dca": "dts", "mp3float": "mp3", "ac-3": "ac3", "ec-3": "eac3", "e-ac-3": "eac3",
	"mlp": "truehd", "pcm_s16le": "pcm", "pcm_s24le": "pcm",
}

func probeCodec(s flex.String) string {
	c := strings.ToLower(clean(s, 24))
	if strings.ContainsFunc(c, func(r rune) bool { return (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '_' && r != '-' }) {
		return ""
	}
	return cmp.Or(probeCodecs[c], c)
}

// facts reads the probe. kbps and secs are what the answer says about the file as a whole. It
// is nil when nothing in it can be believed.
func (p *probe) facts(kbps, secs int) *model.Facts {
	f := model.Facts{From: model.FromProvider, Kbps: kbps, Seconds: secs}
	if v := &p.Video.V; p.Video.OK && v.film() {
		f.Video, f.Width, f.Height = probeCodec(v.Codec), int(v.Width), int(v.Height)
		f.Depth, f.Range = v.depth(), v.dynamics()
		f.DV = v.dolby()
		if f.DV == 5 {
			f.Range = model.RangeDV
		}
		field := strings.ToLower(clean(v.Field, 16))
		f.Interlace = field == "tt" || field == "bb" || field == "tb" || field == "bt"
		f.FPS = cmp.Or(rate(v.Rate), rate(v.RateAlt))
		f.Seconds = cmp.Or(f.Seconds, v.length())
	}
	if a := &p.Audio.V; p.Audio.OK && probeCodec(a.Codec) != "" && !slices.Contains([]string{"video", "subtitle", "data"}, string(a.Kind)) {
		f.Audio = []model.Sound{{Codec: probeCodec(a.Codec), Channels: a.channels(), Lang: text.Lang(clean(a.Tags.V.Language, 16))}}
		f.Seconds = cmp.Or(f.Seconds, a.length())
	}
	if f.Video == "" && len(f.Audio) == 0 {
		return nil
	}
	if f.Kbps == 0 {
		f.Kbps = kbpsOf(float64(p.Video.V.BitRate) + float64(p.Audio.V.BitRate))
	}
	return &f
}

func kbpsOf(bits float64) int {
	if bits < 50_000 || bits > 400_000_000 {
		return 0
	}
	return int(bits / 1000)
}

// film says whether the stream is a moving picture of a believable size, not a cover.
func (s *probeStream) film() bool {
	return s.Disposition.V.Cover != 1 && !slices.Contains(covers, probeCodec(s.Codec)) && probeCodec(s.Codec) != "" && !strings.HasPrefix(string(s.Tags.V.Type), "image/") &&
		(s.Kind == "" || s.Kind == "video") && s.Width >= 64 && s.Height >= 64 && s.Width <= 16384 && s.Height <= 16384
}

func (s *probeStream) depth() int {
	p := string(s.Pixels)
	switch {
	case strings.Contains(p, "p12"), strings.Contains(p, "p012"):
		return 12
	case strings.Contains(p, "p10"), strings.Contains(p, "p010"):
		return 10
	case p != "":
		return 8
	case s.Bits >= 8 && s.Bits <= 16:
		return int(s.Bits)
	}
	return 0
}

// dynamics is the brightness the picture was made for. ffprobe leaves the transfer out when the
// file does not say, and then a player takes it for an ordinary one.
func (s *probeStream) dynamics() string {
	switch strings.ToLower(clean(s.Transfer, 32)) {
	case "smpte2084", "smpte-st-2084", "pq":
		return model.RangeHDR10
	case "arib-std-b67", "hlg":
		return model.RangeHLG
	}
	return model.RangeSDR
}

// dolby is the Dolby Vision profile, 0 when it is none.
func (s *probeStream) dolby() int {
	var list []struct {
		Kind    flex.String `json:"side_data_type"`
		Profile flex.Int    `json:"dv_profile"`
	}
	if len(s.Side) > 0 && json.Unmarshal(s.Side, &list, flex.Options) == nil {
		for _, x := range list {
			if strings.HasPrefix(string(x.Kind), "DOVI") && x.Profile > 0 && x.Profile < 20 {
				return int(x.Profile)
			}
		}
	}
	if t := string(s.Tag); t == "dvh1" || t == "dvhe" { // only pictures that need Dolby Vision are tagged so
		return 5
	}
	return 0
}

func (s *probeStream) channels() int {
	if s.Channels > 0 && s.Channels <= 32 {
		return int(s.Channels)
	}
	layout, _, _ := strings.Cut(string(s.Layout), "(")
	return map[string]int{"mono": 1, "stereo": 2, "2.1": 3, "3.0": 3, "4.0": 4, "quad": 4, "5.0": 5, "5.1": 6, "6.1": 7, "7.1": 8}[layout]
}

func (s *probeStream) length() int {
	if s.Duration > 1 && s.Duration < 200_000 {
		return int(s.Duration)
	}
	for _, t := range []flex.String{s.Tags.V.Length, s.Tags.V.LengthEN} { // "01:46:16.376000000"
		clock, _, _ := strings.Cut(clean(t, 32), ".")
		if n := runtime(0, flex.String(clock)); n > 1 {
			return n
		}
	}
	return 0
}

// rate reads "24000/1001".
func rate(s flex.String) float64 {
	a, b, ok := strings.Cut(clean(s, 24), "/")
	x, err := strconv.ParseFloat(a, 64)
	y := 1.0
	if ok && err == nil {
		y, err = strconv.ParseFloat(b, 64)
	}
	if err != nil || y == 0 || x/y < 5 || x/y > 240 {
		return 0
	}
	return float64(int(x/y*1000+0.5)) / 1000
}
