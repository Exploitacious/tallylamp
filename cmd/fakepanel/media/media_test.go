package media

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// frame scales a beacon row up the way ffmpeg overlays it.
func frame(kind Kind, id int, value uint32) image.Image {
	var r [beaconCells]byte
	row(r[:], kind, id, value)
	img := image.NewGray(image.Rect(0, 0, 640, 360))
	for y := 360 - 360/beaconRows; y < 360; y++ {
		for x := range 640 {
			img.Pix[y*img.Stride+x] = r[x*beaconCells/640]
		}
	}
	return img
}

func TestBeaconRoundTrip(t *testing.T) {
	for _, want := range []Beacon{
		{KindLive, 1001, Stamp(1798007000.4)},
		{KindFile, 7, 734},
		{KindArchive, 4095, 1<<28 - 1},
		{KindFile, 1, 0},
	} {
		got, ok := Decode(frame(want.Kind, want.ID, want.Value))
		if !ok || got != want {
			t.Errorf("decoded %+v (%v), want %+v", got, ok, want)
		}
	}
	damaged := frame(KindFile, 1, 5).(*image.Gray)
	for y := 345; y < 360; y++ {
		for x := 240; x < 254; x++ {
			damaged.Pix[y*damaged.Stride+x] ^= 0xff
		}
	}
	if _, ok := Decode(damaged); ok {
		t.Error("a flipped cell must fail parity")
	}
	if _, ok := Decode(image.NewGray(image.Rect(0, 0, 640, 360))); ok {
		t.Error("a black frame carries no beacon")
	}
}

// tsFrame is a packet that starts a video frame at a timestamp.
func tsFrame(pts int64) []byte {
	p := make([]byte, tsPacket)
	copy(p, []byte{0x47, 0x41, 0x00, 0x10, 0, 0, 1, 0xE0, 0, 0, 0x80, 0x80, 5,
		byte(0x21 | pts>>29&0x0E), byte(pts >> 22), byte(1 | pts>>14&0xFE), byte(pts >> 7), byte(1 | pts<<1)})
	return p
}

type stamped struct {
	at []time.Duration
	t0 time.Time
}

func (s *stamped) Write(p []byte) (int, error) {
	for range len(p) / tsPacket {
		s.at = append(s.at, time.Since(s.t0))
	}
	return len(p), nil
}

func TestPacedTS(t *testing.T) {
	// Frames at 0, 0.2, 0.4 and 0.6 s, starting just under the 33-bit wrap.
	first := int64(1<<33 - 18000)
	var in bytes.Buffer
	for i := range 4 {
		in.Write(tsFrame((first + int64(i)*18000) & (1<<33 - 1)))
	}
	if got, ok := PicturePTS(tsFrame(first)); !ok || got != first {
		t.Fatalf("pts %d %v, want %d", got, ok, first)
	}
	out := &stamped{t0: time.Now()}
	if err := PacedTS(context.Background(), out, &in, Pace{Burst: 200 * time.Millisecond}); err != nil {
		t.Fatal(err)
	}
	if len(out.at) != 4 {
		t.Fatalf("%d packets out", len(out.at))
	}
	if out.at[1] > 100*time.Millisecond || out.at[3] < 350*time.Millisecond {
		t.Errorf("burst then pace: packets left at %v", out.at)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	endless := io.MultiReader(bytes.NewReader(tsFrame(0)), bytes.NewReader(tsFrame(900000)))
	if err := PacedTS(ctx, io.Discard, endless, Pace{}); err == nil {
		t.Error("a cancelled stream must end")
	}
}

// A generated frame says what it is, so the browser tests can trust it.
func TestLiveFrameCarriesItsBeacon(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not installed")
	}
	if testing.Short() {
		t.Skip("encodes video")
	}
	g, err := New("", t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	for name, spec := range map[string]LiveSpec{
		"h264":       {StreamID: 1001, Name: "Meridian News", W: 640, H: 360, FPS: 30, GOP: 1, Codec: "h264", Audio: "aac", BFrames: 2, Kbps: 900},
		"interlaced": {StreamID: 1002, Name: "Harbor Racing", W: 720, H: 576, FPS: 25, GOP: 1, Codec: "h264", Audio: "ac3", Interlaced: true, BFrames: 2, Kbps: 1500},
		"mpeg2":      {StreamID: 1003, Name: "Copper Gate", W: 720, H: 576, FPS: 25, GOP: 0.5, Codec: "mpeg2", Audio: "mp2", Interlaced: true, BFrames: 2, Kbps: 4000, Langs: []string{"eng", "spa"}},
	} {
		t.Run(name, func(t *testing.T) {
			from := time.Date(2026, 12, 23, 1, 2, 3, 0, time.UTC)
			r, err := g.Live(ctx, spec, KindArchive, from, 2*time.Second)
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close()
			dir := t.TempDir()
			ts := filepath.Join(dir, "a.ts")
			data, err := io.ReadAll(r)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(ts, data, 0o644); err != nil {
				t.Fatal(err)
			}
			shot := filepath.Join(dir, "a.png")
			if out, err := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-i", ts, "-frames:v", "1", shot).CombinedOutput(); err != nil {
				t.Fatalf("decode: %v: %s", err, out)
			}
			f, err := os.Open(shot)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			img, err := png.Decode(f)
			if err != nil {
				t.Fatal(err)
			}
			b, ok := Decode(img)
			if !ok || b.Kind != KindArchive || b.ID != spec.StreamID || b.Value != Stamp(float64(from.Unix())) {
				t.Fatalf("beacon %+v %v, want %d at %d", b, ok, spec.StreamID, Stamp(float64(from.Unix())))
			}
		})
	}
}

// Slower than it plays for eight seconds, then all that is late, then as it plays.
func TestTrickles(t *testing.T) {
	for _, c := range []struct{ after, due time.Duration }{
		{-time.Second, -time.Second}, {1100 * time.Millisecond, 2 * time.Second}, {4400 * time.Millisecond, 8 * time.Second},
		{8400 * time.Millisecond, 10 * time.Second}, {20 * time.Second, 20 * time.Second},
	} {
		if got := due(c.after, 8*time.Second); got != c.due {
			t.Errorf("%v goes out after %v, want %v", c.after, got, c.due)
		}
		if got := due(c.after, 0); got != c.after {
			t.Errorf("without it %v goes out after %v", c.after, got)
		}
	}
}
