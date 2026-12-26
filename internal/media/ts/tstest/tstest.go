// Package tstest makes transport streams with ffmpeg and reads them back with
// ffprobe, so that tests compare our work with somebody else's.
package tstest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

// Need skips the test in -short mode and fails it when ffmpeg is missing: a gate
// that quietly skips its main check is worse than none.
func Need(t testing.TB) {
	t.Helper()
	if testing.Short() {
		t.Skip("needs ffmpeg")
	}
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Fatalf("%s is needed for this test (use -short to leave it out): %v", bin, err)
		}
	}
}

// Clip describes a generated stream. Zero values give two streams, H.264 at
// 320x180 and 25 fps with a keyframe a second, and stereo AAC.
type Clip struct {
	Seconds float64
	FPS     string  // "25", "30000/1001"
	GOP     int     // frames
	BFrames int     // 0 for none
	Open    bool    // open GOP; x264 then also orders pictures from before it to be dropped
	Offset  float64 // first timestamp, seconds
	Size    string
	Video   []string // replaces the video encoder arguments
	Audio   []string // replaces the audio encoder arguments; empty non-nil for no audio
	Filter  string   // extra video filter
	Mux     []string // extra muxer arguments
	Tones   bool     // sound with six channels, each with a tone of its own (Tones)
}

// Tones are the frequencies of a clip with Tones: front left and right, center, deep effects, left and
// right behind.
var Tones = [6]int{300, 500, 700, 60, 1100, 1300}

// Make renders the clip.
func Make(t testing.TB, c Clip) []byte {
	t.Helper()
	Need(t)
	if c.Seconds == 0 {
		c.Seconds = 10
	}
	if c.FPS == "" {
		c.FPS = "25"
	}
	if c.GOP == 0 {
		c.GOP = 25
	}
	if c.Size == "" {
		c.Size = "320x180"
	}
	dur := fmt.Sprint(c.Seconds)
	args := []string{"-v", "error", "-nostdin",
		"-f", "lavfi", "-i", "testsrc2=s=" + c.Size + ":r=" + c.FPS + ":d=" + dur}
	sound := c.Audio == nil || len(c.Audio) > 0
	switch {
	case sound && c.Tones:
		var each []string
		for _, f := range Tones {
			each = append(each, fmt.Sprintf("0.2*sin(2*PI*%d*t)", f))
		}
		args = append(args, "-f", "lavfi", "-i", "aevalsrc=exprs="+strings.Join(each, "|")+":c=5.1(side):s=48000:d="+dur)
	case sound:
		args = append(args, "-f", "lavfi", "-i", "sine=f=440:r=48000:d="+dur)
	}
	filter := "format=yuv420p"
	if c.Filter != "" {
		filter += "," + c.Filter
	}
	args = append(args, "-map", "0:v", "-vf", filter)
	if c.Video != nil {
		args = append(args, c.Video...)
	} else {
		open := "0"
		if c.Open {
			open = "1"
		}
		args = append(args, "-c:v", "libx264", "-preset", "ultrafast", "-threads", "2",
			"-bf", strconv.Itoa(c.BFrames), "-g", strconv.Itoa(c.GOP), "-keyint_min", strconv.Itoa(c.GOP),
			"-x264-params", "scenecut=0:b-adapt=0:b-pyramid=none:open-gop="+open)
	}
	if sound {
		args = append(args, "-map", "1:a")
		if c.Audio != nil {
			args = append(args, c.Audio...)
		} else {
			args = append(args, "-c:a", "aac", "-ac", "2", "-b:a", "96k")
		}
	}
	if c.Offset != 0 {
		args = append(args, "-output_ts_offset", fmt.Sprint(c.Offset))
	}
	args = append(args, c.Mux...)
	return Run(t, nil, append(args, "-f", "mpegts", "pipe:1")...)
}

// Run runs ffmpeg with in on its standard input and returns its output.
func Run(t testing.TB, in []byte, args ...string) []byte {
	t.Helper()
	cmd := exec.Command("ffmpeg", args...)
	var out, errs bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(in), &out, &errs
	if err := cmd.Run(); err != nil {
		t.Fatalf("ffmpeg %s: %v\n%s", strings.Join(args, " "), err, errs.String())
	}
	return out.Bytes()
}

// Packet is one frame as ffprobe sees it, without decoding.
type Packet struct {
	Type  string
	PTS   int64
	DTS   int64
	Hash  string
	Flags string
}

// Packets lists the frames of one kind ("v" or "a") with their raw 33-bit
// times and a hash of their bytes.
func Packets(t testing.TB, ts []byte, kind string) []Packet {
	t.Helper()
	Need(t)
	cmd := exec.Command("ffprobe", "-v", "error", "-correct_ts_overflow", "0", "-f", "mpegts",
		"-select_streams", kind+":0", "-show_packets", "-show_data_hash", "MD5",
		"-show_entries", "packet=codec_type,pts,dts,flags,data_hash", "-of", "json", "pipe:0")
	cmd.Stdin = bytes.NewReader(ts)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("ffprobe: %v", err)
	}
	var r struct {
		Packets []struct {
			Type  string `json:"codec_type"`
			PTS   *int64
			DTS   *int64
			Hash  string `json:"data_hash"`
			Flags string
		}
	}
	if err := json.Unmarshal(out, &r); err != nil {
		t.Fatal(err)
	}
	list := make([]Packet, 0, len(r.Packets))
	for _, p := range r.Packets {
		q := Packet{Type: p.Type, Hash: p.Hash, Flags: p.Flags}
		if p.PTS != nil {
			q.PTS = *p.PTS
		}
		if p.DTS != nil {
			q.DTS = *p.DTS
		}
		list = append(list, q)
	}
	return list
}

// Probe returns the fields of the first stream of one kind.
func Probe(t testing.TB, ts []byte, kind string) map[string]any {
	t.Helper()
	list := probe(t, ts, "-select_streams", kind+":0", "-show_streams")
	if len(list) == 0 {
		t.Fatalf("ffprobe found no %s stream", kind)
	}
	return list[0]
}

func probe(t testing.TB, ts []byte, ask ...string) []map[string]any {
	t.Helper()
	Need(t)
	cmd := exec.Command("ffprobe", append(append([]string{"-v", "error", "-f", "mpegts"}, ask...), "-of", "json", "pipe:0")...)
	cmd.Stdin = bytes.NewReader(ts)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("ffprobe: %v", err)
	}
	var r struct{ Streams []map[string]any }
	if err := json.Unmarshal(out, &r); err != nil {
		t.Fatal(err)
	}
	return r.Streams
}

// Decodes fails the test when a decoder starting at the first byte complains.
func Decodes(t testing.TB, ts []byte, what string) {
	t.Helper()
	Need(t)
	cmd := exec.Command("ffmpeg", "-v", "error", "-xerror", "-f", "mpegts", "-i", "pipe:0", "-f", "null", "-")
	cmd.Stdin = bytes.NewReader(ts)
	out, err := cmd.CombinedOutput()
	if err != nil || len(bytes.TrimSpace(out)) > 0 {
		t.Errorf("%s does not decode cleanly: %v\n%s", what, err, bytes.TrimSpace(out))
	}
}

// Complaints is what a decoder starting at the first byte says about a stream.
func Complaints(t testing.TB, ts []byte) string {
	t.Helper()
	Need(t)
	cmd := exec.Command("ffmpeg", "-v", "error", "-f", "mpegts", "-i", "pipe:0", "-map", "0:v:0", "-f", "null", "-")
	cmd.Stdin = bytes.NewReader(ts)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("ffmpeg: %v\n%s", err, out)
	}
	return string(out)
}

// Decoded counts the pictures a decoder starting at the first byte puts out.
func Decoded(t testing.TB, ts []byte) int {
	t.Helper()
	out := Run(t, ts, "-v", "quiet", "-f", "mpegts", "-i", "pipe:0", "-map", "0:v:0", "-fps_mode", "passthrough", "-f", "framemd5", "pipe:1")
	n := 0
	for line := range strings.Lines(string(out)) {
		if !strings.HasPrefix(line, "#") {
			n++
		}
	}
	return n
}
