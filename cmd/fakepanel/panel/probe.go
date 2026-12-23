package panel

import (
	"fmt"
	"strconv"

	"github.com/Exploitacious/tallylamp/cmd/fakepanel/media"
)

// probed is what a provider's own look at a file says: ffprobe's words about its first picture
// and its first sound, with the mistakes real ones make. row picks the mistake, so that the same
// row always makes the same one.
func probed(r media.Reel, row int) (video, audio any) {
	depth, transfer, space := "yuv420p", "bt709", "bt709"
	if r.Video == "hevc" {
		depth = "yuv420p10le"
	}
	v := obj{
		"index": 0, "codec_name": r.Video, "codec_type": "video", "width": r.W, "height": r.H, "coded_width": r.W, "coded_height": r.H,
		"field_order": "progressive", "avg_frame_rate": fmt.Sprintf("%d/1", r.FPS), "r_frame_rate": fmt.Sprintf("%d/1", r.FPS),
		"codec_tag_string": "[0][0][0][0]", "level": 41, "refs": 1, "disposition": obj{"default": 1, "attached_pic": 0},
		"tags": obj{"language": "und", "handler_name": "VideoHandler"},
	}
	if r.HDR {
		transfer, space = "smpte2084", "bt2020nc"
		v["color_primaries"] = "bt2020"
		v["side_data_list"] = []obj{{"side_data_type": "Content light level metadata", "max_content": 1000, "max_average": 100}}
	}
	v["pix_fmt"], v["color_transfer"], v["color_space"] = depth, transfer, space
	lang := "eng"
	if len(r.Dubs) > 0 {
		lang = r.Dubs[0]
	}
	layout := map[int]string{1: "mono", 2: "stereo", 6: "5.1", 8: "7.1"}[r.Channels]
	if r.Audio == "ac3" && r.Channels == 6 {
		layout = "5.1(side)"
	}
	a := obj{
		"index": 1, "codec_name": r.Audio, "codec_type": "audio", "channels": r.Channels, "channel_layout": layout, "sample_rate": "48000",
		"tags": obj{"language": lang, "handler_name": "SoundHandler"},
	}
	switch {
	case row%23 == 0: // a poster inside the file, taken for the film
		return obj{"index": 4, "codec_name": "mjpeg", "codec_type": "video", "width": 600, "height": 900, "pix_fmt": "yuvj420p",
			"tags": obj{"FILENAME": "cover.jpg", "MIMETYPE": "image/jpeg"}}, a
	case row%29 == 0: // nobody looked
		return []any{}, []any{}
	case row%31 == 0: // numbers as text, and not all of them
		v["width"], v["height"] = strconv.Itoa(r.W), strconv.Itoa(r.H)
		a["channels"] = strconv.Itoa(r.Channels)
		delete(v, "color_transfer")
		delete(a, "tags")
	}
	return v, a
}
