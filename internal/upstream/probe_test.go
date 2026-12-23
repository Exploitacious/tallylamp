package upstream

import (
	"encoding/json/v2"
	"fmt"
	"maps"
	"os"
	"slices"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/flex"
	"github.com/Exploitacious/tallylamp/internal/model"
)

func readProbe(t *testing.T, body string) *model.Facts {
	t.Helper()
	var r filmInfoRow
	if err := json.Unmarshal([]byte(body), &r, flex.Options); err != nil {
		t.Fatalf("%s: %v", body, err)
	}
	return r.facts(kbps(float64(r.Bitrate)), runtime(r.DurationSecs, r.Duration))
}

// The answers have the shapes a real provider sends: ffprobe's words, with what it got wrong.
func TestProbe(t *testing.T) {
	const cover = `{"index":4,"codec_name":"mjpeg","codec_type":"video","width":640,"height":360,"pix_fmt":"yuvj420p","tags":{"FILENAME":"harbor-cover.jpg","MIMETYPE":"image/jpeg"}}`
	for name, c := range map[string]struct{ body, want string }{
		"4K HDR10 with surround": {`{"bitrate":6626,"video":{"index":0,"codec_name":"hevc","codec_type":"video","width":3840,"height":1600,"pix_fmt":"yuv420p10le","color_transfer":"smpte2084","color_space":"bt2020nc","avg_frame_rate":"24000/1001","field_order":"progressive","codec_tag_string":"[0][0][0][0]","disposition":{"attached_pic":0},"side_data_list":[{"side_data_type":"Content light level metadata","max_content":1009}],"tags":{"DURATION":"01:46:16.376000000"}},"audio":{"index":1,"codec_name":"ac3","codec_type":"audio","channels":6,"channel_layout":"5.1(side)","tags":{"language":"eng"}}}`,
			"hevc 3840x1600 10 hdr10 dv0 23.976 i:false [{ac3 6 en}] 6626 6376"},
		"numbers as strings": {`{"bitrate":"2639","duration_secs":"6376","video":{"codec_name":"h264","width":"1920","height":"800","pix_fmt":"yuv420p","avg_frame_rate":"24/1"},"audio":{"codec_name":"aac","channels":"2","tags":{"language":"und"}}}`,
			"h264 1920x800 8 sdr dv0 24 i:false [{aac 2 }] 2639 6376"},
		"a cover taken for the picture": {`{"bitrate":7046,"video":` + cover + `,"audio":{"codec_name":"ac3","channels":6,"tags":{"language":"eng"}}}`,
			" 0x0 0  dv0 0 i:false [{ac3 6 en}] 7046 0"},
		"an attached picture that says so": {`{"video":{"codec_name":"h264","width":600,"height":900,"disposition":{"attached_pic":1}},"audio":{"codec_name":"dts","channel_layout":"5.1(side)","channels":null}}`,
			" 0x0 0  dv0 0 i:false [{dts 6 }] 0 0"},
		"Dolby Vision with HDR10 under it": {`{"video":{"codec_name":"hevc","width":3840,"height":2160,"pix_fmt":"yuv420p10le","color_transfer":"smpte2084","side_data_list":[{"side_data_type":"DOVI configuration record","dv_profile":8,"dv_level":6}]}}`,
			"hevc 3840x2160 10 hdr10 dv8 0 i:false [] 0 0"},
		"Dolby Vision alone": {`{"video":{"codec_name":"hevc","width":3840,"height":2160,"pix_fmt":"yuv420p10le","codec_tag_string":"dvh1"}}`,
			"hevc 3840x2160 10 dv dv5 0 i:false [] 0 0"},
		"HLG, interlaced": {`{"video":{"codec_name":"h265","width":1920,"height":1080,"bits_per_raw_sample":"10","color_transfer":"arib-std-b67","field_order":"tt","r_frame_rate":"25/1","avg_frame_rate":"0/0"}}`,
			"hevc 1920x1080 10 hlg dv0 25 i:true [] 0 0"},
		"no bitrate of the whole": {`{"bitrate":0,"video":{"codec_name":"h264","width":1280,"height":720,"bit_rate":"1500000"},"audio":{"codec_name":"eac3","channels":6,"bit_rate":"384000","tags":{"language":"ger"}}}`,
			"h264 1280x720 0 sdr dv0 0 i:false [{eac3 6 de}] 1884 0"},
		"nothing":        {`{"video":[],"audio":[]}`, "none"},
		"null":           {`{"video":null}`, "none"},
		"text":           {`{"video":"h264 1080p","audio":"aac"}`, "none"},
		"silly numbers":  {`{"video":{"codec_name":"h264","width":-3,"height":99999999},"audio":{"codec_name":"<b>x</b>"}}`, "none"},
		"odd side data":  {`{"video":{"codec_name":"hevc","width":3840,"height":2160,"side_data_list":{"a":1}}}`, "hevc 3840x2160 0 sdr dv0 0 i:false [] 0 0"},
		"an empty block": {`{"plot":"A lighthouse."}`, "none"},
	} {
		f, got := readProbe(t, c.body), "none"
		if f != nil {
			got = fmt.Sprintf("%s %dx%d %d %s dv%d %v i:%v %v %d %d", f.Video, f.Width, f.Height, f.Depth, f.Range, f.DV, f.FPS, f.Interlace, f.Audio, f.Kbps, f.Seconds)
			if f.From != model.FromProvider {
				t.Errorf("%s: it does not say where it is from", name)
			}
		}
		if got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", name, got, c.want)
		}
	}
}

// TestRealProbes counts what the parser makes of answers saved from a real provider:
// TALLYLAMP_PROBES=file, a list of [name, answer].
func TestRealProbes(t *testing.T) {
	path := os.Getenv("TALLYLAMP_PROBES")
	if path == "" {
		t.Skip("TALLYLAMP_PROBES is not set")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var list [][2]string
	if err := json.Unmarshal(b, &list); err != nil {
		t.Fatal(err)
	}
	n := map[string]int{}
	for _, x := range list {
		var in struct {
			Info flex.Object[filmInfoRow] `json:"info"`
		}
		if err := json.Unmarshal([]byte(x[1]), &in, flex.Options); err != nil {
			t.Fatal(err)
		}
		f := in.Info.V.facts(kbps(float64(in.Info.V.Bitrate)), 0)
		if f == nil {
			n["nothing"]++
			continue
		}
		n["video "+f.Video]++
		n["range "+f.Range]++
		n[fmt.Sprintf("sound %v", f.Audio)]++
		if f.Width >= 3200 {
			n["really 4K"]++
		}
		if f.Seconds > 0 {
			n["length known"]++
		}
	}
	for _, k := range slices.Sorted(maps.Keys(n)) {
		t.Logf("%3d %s", n[k], k)
	}
}
