package ts_test

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"slices"
	"strconv"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/media/ts"
	"github.com/Exploitacious/tallylamp/internal/media/ts/tstest"
)

// Frames are where ffprobe finds them, whatever comes in front of the first and however the stream is cut
// into pieces.
func TestSoundFrames(t *testing.T) {
	for name, c := range map[string]struct {
		codec    string
		args     []string
		rate     int
		channels int
		samples  int
	}{
		"AC-3":                  {ts.AC3, []string{"-c:a", "ac3", "-b:a", "448k", "-ac", "6", "-f", "ac3"}, 48000, 6, 1536},
		"AC-3 at 44.1 kHz":      {ts.AC3, []string{"-c:a", "ac3", "-b:a", "192k", "-ac", "2", "-ar", "44100", "-f", "ac3"}, 44100, 2, 1536},
		"AC-3 at 32 kHz":        {ts.AC3, []string{"-c:a", "ac3", "-b:a", "96k", "-ac", "1", "-ar", "32000", "-f", "ac3"}, 32000, 1, 1536},
		"E-AC-3":                {ts.EAC3, []string{"-c:a", "eac3", "-b:a", "384k", "-ac", "6", "-f", "eac3"}, 48000, 6, 1536},
		"E-AC-3 in short parts": {ts.EAC3, []string{"-c:a", "eac3", "-b:a", "3000k", "-ac", "6", "-f", "eac3"}, 48000, 6, 1536},
		"AAC":                   {ts.AAC, []string{"-c:a", "aac", "-b:a", "128k", "-ac", "2", "-f", "adts"}, 48000, 2, 1024},
		"AAC in LATM":           {ts.LATM, []string{"-c:a", "aac", "-b:a", "128k", "-ac", "2", "-smc-interval", "1", "-f", "latm"}, 48000, 2, 1024},
		"MP2":                   {ts.MP2, []string{"-c:a", "mp2", "-b:a", "192k", "-ac", "2", "-f", "mp2"}, 48000, 2, 1152},
		"MP2 at 44.1 kHz":       {ts.MP2, []string{"-c:a", "mp2", "-b:a", "224k", "-ac", "2", "-ar", "44100", "-f", "mp2"}, 44100, 2, 1152},
		"MP2 at 22.05 kHz":      {ts.MP2, []string{"-c:a", "mp2", "-b:a", "64k", "-ac", "1", "-ar", "22050", "-f", "mp2"}, 22050, 1, 1152},
		"MP3":                   {ts.MP2, []string{"-c:a", "libmp3lame", "-b:a", "128k", "-ac", "2", "-write_xing", "0", "-id3v2_version", "0", "-f", "mp3"}, 48000, 2, 1152},
	} {
		t.Run(name, func(t *testing.T) {
			raw := tstest.Run(t, nil, append([]string{"-v", "error", "-f", "lavfi", "-i", "sine=f=440:r=48000:d=2"}, append(c.args, "pipe:1")...)...)
			sizes := packetSizes(t, raw)
			var got []int
			var held []byte
			in := append([]byte{0x0b, 0xff, 0x77, 0xff, 0xf1}, raw...) // what is left of a frame before
			for len(in) > 0 || held != nil {
				n := min(700, len(in))
				held, in = append(held, in[:n]...), in[n:]
				for {
					f, rest, ok := ts.NextSound(c.codec, held, len(in) == 0)
					held = append([]byte(nil), rest...)
					if !ok {
						break
					}
					got = append(got, len(f.Data))
					if f.Rate != c.rate || f.Channels != c.channels || f.Samples != c.samples && len(in)+len(rest) > 0 || f.Codec != c.codec {
						t.Fatalf("frame %d: %+v with %d samples", len(got), f.AudioInfo, f.Samples)
					}
				}
				if len(in) == 0 {
					break
				}
			}
			if name == "E-AC-3 in short parts" { // three of 512 samples are one frame of 1536
				sizes = sums(sizes, 3)
			}
			if !slices.Equal(got, sizes) {
				t.Errorf("%d frames %v, ffprobe finds %d %v", len(got), got[:min(5, len(got))], len(sizes), sizes[:5])
			}
		})
	}
}

func sums(list []int, by int) (out []int) {
	for part := range slices.Chunk(list, by) {
		n := 0
		for _, v := range part {
			n += v
		}
		out = append(out, n)
	}
	return out
}

func packetSizes(t *testing.T, b []byte) (out []int) {
	t.Helper()
	cmd := exec.Command("ffprobe", "-v", "error", "-show_entries", "packet=size", "-of", "json", "pipe:0")
	cmd.Stdin = bytes.NewReader(b)
	o, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var r struct{ Packets []struct{ Size string } }
	if err := json.Unmarshal(o, &r); err != nil {
		t.Fatal(err)
	}
	for _, p := range r.Packets {
		n, err := strconv.Atoi(p.Size)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, n)
	}
	return out
}

type collector struct {
	prog  *ts.Program
	units []ts.Unit
	video ts.VideoInfo
	d     *ts.Demuxer
}

func (c *collector) Program(p *ts.Program) { c.prog = p }
func (c *collector) Unit(u *ts.Unit) {
	x := *u
	x.Raw = bytes.Clone(u.Raw)
	c.units = append(c.units, x)
	if u.Kind == ts.Video {
		c.video = c.d.VideoInfo()
	}
}

func demux(b []byte) *collector {
	c := &collector{}
	c.d = ts.NewDemuxer(c)
	c.d.Write(b)
	c.d.Flush()
	return c
}

// What is put into transport packets comes out of them, at any length and across the end of the clock.
func TestPESComesBack(t *testing.T) {
	voice := (&ts.Stream{PID: 0x123}).As(ts.AAC)
	p := &ts.Program{Number: 1, PMT: 0x1000, PCR: 0x123, Audio: voice}
	b := p.Tables(false, true)
	var want [][]byte
	const last = 1<<33 - 1
	for n := 1; n < 1200; n += 7 {
		es := bytes.Repeat([]byte{byte(n)}, n)
		want = append(want, es)
		b = ts.AppendPES(b, 0, last-int64(1200-n), es)
		ts.SetPID(b[len(b)-ts.PacketSize*((len(es)+14+183)/184):], voice.PID)
	}
	cc := map[uint16]uint8{}
	ts.Renumber(b, cc)
	c := demux(b)
	if len(c.units) != len(want) {
		t.Fatalf("%d units of %d", len(c.units), len(want))
	}
	for i, u := range c.units {
		if got := ts.Data(nil, u.Raw); !bytes.Equal(got, want[i]) || u.PTS != last-int64(1200-1-7*i) || u.Lost {
			t.Fatalf("unit %d: %d bytes at %d, want %d", i, len(got), u.PTS, len(want[i]))
		}
	}
}

// A channel in HLG may call itself ordinary in its parameter sets, for old televisions, and say what it is
// in a message in front of the picture.
func TestHLGInAMessage(t *testing.T) {
	for params, want := range map[string]int{"transfer=bt2020-10:atc-sei=18": 18, "transfer=arib-std-b67": 18, "transfer=smpte2084": 16, "transfer=bt2020-10": 14} {
		c := demux(tstest.Make(t, tstest.Clip{Seconds: 1, Video: []string{"-c:v", "libx265", "-preset", "ultrafast", "-pix_fmt", "yuv420p10le",
			"-x265-params", "log-level=error:colorprim=bt2020:colormatrix=bt2020nc:" + params}}))
		if c.video.Transfer != want || c.video.HDR != (want != 14) || c.video.Depth != 10 {
			t.Errorf("%s: %+v", params, c.video)
		}
	}
}
