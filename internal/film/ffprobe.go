package film

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/media/mp4"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// safeInput is what every ffmpeg reading a house copy is told: this one
// protocol, and only containers that hold media themselves. Playlists and other
// formats that name further files are not on the list.
func safeInput() []string {
	return []string{
		"-protocol_whitelist", "http,tcp",
		"-format_whitelist", "matroska,webm,mov,mp4,m4a,3gp,3g2,mj2,avi,asf,flv,mpegts,mpeg,mpegvideo,ogg,rm,ivf",
	}
}

const probeLimit = 60 * time.Second

// ffprobe describes a container that only ffmpeg reads.
func (r *Reader) ffprobe(ctx context.Context, size int64) (*media, error) {
	url, _, done, err := r.f.s.loop.open(r)
	if err != nil {
		return nil, err
	}
	defer done()
	ctx, cancel := context.WithTimeout(ctx, probeLimit)
	defer cancel()
	args := append([]string{"-v", "error", "-of", "json", "-show_format", "-show_streams"}, safeInput()...)
	p, err := spawn(ctx, nil, url, r.f.s.opt.FFprobe, append(args, url)...)
	if err != nil {
		return nil, err
	}
	b, rerr := io.ReadAll(io.LimitReader(p.stdout, 4<<20))
	if err := p.wait(); err != nil {
		if ctx.Err() != nil {
			return nil, &WaitError{For: "bytes", Err: ctx.Err()}
		}
		return nil, errors.Join(ErrNotMedia, err)
	}
	if rerr != nil {
		return nil, fmt.Errorf("film: reading what ffprobe says: %w", rerr)
	}
	m, err := fromProbe(b)
	if err != nil {
		return nil, err
	}
	m.info.Bytes = size
	return m, nil
}

// ErrNotMedia means the provider sent something that is not a film.
var ErrNotMedia = errors.New("film: the provider's file is not a film")

func fromProbe(b []byte) (*media, error) {
	var x struct {
		Format struct {
			Name     string `json:"format_name"`
			Duration string `json:"duration"`
			Start    string `json:"start_time"`
		} `json:"format"`
		Streams []struct {
			Index    int    `json:"index"`
			ID       string `json:"id"` // what the container calls it, where it has numbers of its own
			Type     string `json:"codec_type"`
			Codec    string `json:"codec_name"`
			Tag      string `json:"codec_tag_string"`
			Number   string `json:"codec_tag"`
			Width    int    `json:"width"`
			Height   int    `json:"height"`
			SAR      string `json:"sample_aspect_ratio"`
			PixFmt   string `json:"pix_fmt"`
			Transfer string `json:"color_transfer"`
			Field    string `json:"field_order"`
			Rate     string `json:"avg_frame_rate"`
			Channels int    `json:"channels"`
			Samples  string `json:"sample_rate"`
			Disp     struct {
				Default int `json:"default"`
				Forced  int `json:"forced"`
				Pic     int `json:"attached_pic"`
				Hearing int `json:"hearing_impaired"`
				Visual  int `json:"visual_impaired"`
				Comment int `json:"comment"`
			} `json:"disposition"`
			Tags struct {
				Language string `json:"language"`
				Title    string `json:"title"`
			} `json:"tags"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(b, &x); err != nil {
		return nil, fmt.Errorf("film: reading what ffprobe says: %w", err)
	}
	name, _, _ := strings.Cut(x.Format.Name, ",")
	m := &media{info: model.FilmInfo{Container: name}, why: fmt.Sprintf("the file is %s", strings.ToUpper(name))}
	if d, err := strconv.ParseFloat(x.Format.Duration, 64); err == nil && d > 0 && d < 1e6 {
		m.info.Duration = time.Duration(d * float64(time.Second))
	}
	if d, err := strconv.ParseFloat(x.Format.Start, 64); err == nil && d > -1e6 && d < 1e6 {
		m.origin = time.Duration(d * float64(time.Second))
	}
	picture := false
	for _, s := range x.Streams {
		if s.Disp.Pic == 1 {
			continue
		}
		t := &track{id: s.Index + 1, codec: s.Codec, lang: text.Lang(s.Tags.Language), name: clean(s.Tags.Title), def: s.Disp.Default == 1, forced: s.Disp.Forced == 1, channels: s.Channels}
		t.num, t.sdh, t.aside = s.Index, s.Disp.Hearing == 1, s.Disp.Comment == 1 || s.Disp.Visual == 1 || commentary(t.name)
		if n, err := strconv.ParseInt(s.ID, 0, 32); err == nil { // "0x100" in a transport stream: its PID
			t.num = int(n)
		}
		t.unread = !probedTakes(name, s.Type, s.Codec, s.Tag, s.Number)
		switch s.Type {
		case "video":
			picture = true
			t.kind, t.out.Kind = mp4.Video, mp4.Video
			t.out.Width, t.out.Height = s.Width, s.Height
			if a, b, ok := fraction(s.SAR, ":"); ok {
				t.out.SarNum, t.out.SarDen = a, b
			}
			t.video.Depth = 8
			if strings.Contains(s.PixFmt, "10") {
				t.video.Depth = 10
			}
			t.video.Color.Transfer = map[string]int{"smpte2084": 16, "arib-std-b67": 18}[s.Transfer]
			t.video.Interlaced = s.Field != "" && s.Field != "progressive" && s.Field != "unknown"
			if a, b, ok := fraction(s.Rate, "/"); ok {
				t.video.FPS = float64(a) / float64(b)
			}
		case "audio":
			t.kind, t.out.Kind = mp4.Audio, mp4.Audio
		case "subtitle":
			t.kind, t.picture = mp4.Text, true // listed, but only packaged films can show them
		default:
			continue
		}
		m.tracks = append(m.tracks, t)
	}
	if !picture || m.info.Duration <= 0 {
		return nil, ErrNotMedia
	}
	m.describe()
	return m, nil
}

func fraction(s, sep string) (a, b int, ok bool) {
	x, y, _ := strings.Cut(s, sep)
	a, err1 := strconv.Atoi(x)
	b, err2 := strconv.Atoi(y)
	return a, b, cmp.Or(err1, err2) == nil && a > 0 && b > 0
}
