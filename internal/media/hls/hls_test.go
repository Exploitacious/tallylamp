package hls

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

var noon = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

func list(segs []Segment) (int, func(int) Segment) {
	return len(segs), func(i int) Segment { return segs[i] }
}

func TestLivePlaylist(t *testing.T) {
	segs := []Segment{
		{"7.ts", 4 * time.Second, noon, 2, ""},
		{"8.ts", 4004 * time.Millisecond, noon.Add(4 * time.Second), 2, ""},
		{"9.ts", 1001 * time.Millisecond, noon.Add(time.Hour), 3, ""},
		{"10.ts", time.Second, noon.Add(time.Hour + 1001*time.Millisecond), 3, ""},
		{"11.ts", time.Second, noon.Add(time.Hour + 1900*time.Millisecond), 3, ""},
	}
	p := Playlist{Seq: 7, Target: 6, Start: -3, Block: true, Independent: true}
	p.Count, p.At = list(segs)
	want := `#EXTM3U
#EXT-X-VERSION:6
#EXT-X-TARGETDURATION:6
#EXT-X-SERVER-CONTROL:CAN-SKIP-UNTIL=36.0,CAN-BLOCK-RELOAD=YES
#EXT-X-INDEPENDENT-SEGMENTS
#EXT-X-START:TIME-OFFSET=-3.000,PRECISE=YES
#EXT-X-MEDIA-SEQUENCE:7
#EXT-X-DISCONTINUITY-SEQUENCE:2
#EXT-X-PROGRAM-DATE-TIME:2026-12-23T12:00:00.000Z
#EXTINF:4.00000,
7.ts
#EXTINF:4.00400,
8.ts
#EXT-X-DISCONTINUITY
#EXT-X-PROGRAM-DATE-TIME:2026-12-23T13:00:00.000Z
#EXTINF:1.00100,
9.ts
#EXTINF:1.00000,
10.ts
#EXT-X-PROGRAM-DATE-TIME:2026-12-23T13:00:01.900Z
#EXTINF:1.00000,
11.ts
`
	if got := string(p.AppendTo(nil)); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestDeltaLeavesOutOnlyWhatIsOld(t *testing.T) {
	var segs []Segment
	for i := range 100 {
		segs = append(segs, Segment{fmt.Sprintf("%d.ts", i), 4 * time.Second, noon.Add(time.Duration(i) * 4 * time.Second), int64(i / 95), ""})
	}
	p := Playlist{Target: 6, Delta: true}
	p.Count, p.At = list(segs)
	got := string(p.AppendTo(nil))
	// The boundary is 36 s from the end, which is nine segments.
	for _, want := range []string{"#EXT-X-SKIP:SKIPPED-SEGMENTS=91\n", "#EXT-X-VERSION:9\n", "\n91.ts\n", "#EXT-X-DISCONTINUITY\n", "#EXT-X-DISCONTINUITY-SEQUENCE:0\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "\n90.ts\n") {
		t.Error("a skipped segment is listed")
	}
	p.Ended = true
	if got := string(p.AppendTo(nil)); strings.Contains(got, "SKIP") || !strings.HasSuffix(got, "#EXT-X-ENDLIST\n") {
		t.Error("a finished playlist must be complete")
	}
	p.Ended, p.Count = false, 9
	if got := string(p.AppendTo(nil)); strings.Contains(got, "SKIPPED") {
		t.Error("a short playlist has nothing to skip")
	}
}

func TestTargetIsNeverTooSmall(t *testing.T) {
	for d, want := range map[time.Duration]int{
		200 * time.Millisecond: 1, 4 * time.Second: 4, 4499 * time.Millisecond: 4, 4500 * time.Millisecond: 5,
	} {
		if got := Target(d); got != want {
			t.Errorf("Target(%v) = %d, want %d", d, got, want)
		}
	}
}

func BenchmarkTwoHours(b *testing.B) {
	seg := func(i int) Segment {
		return Segment{"12345.ts", 4 * time.Second, noon.Add(time.Duration(i) * 4 * time.Second), 0, ""}
	}
	for _, delta := range []bool{false, true} {
		b.Run(fmt.Sprintf("delta=%v", delta), func(b *testing.B) {
			p := Playlist{Target: 6, Count: 1800, At: seg, Delta: delta}
			var buf []byte
			for b.Loop() {
				buf = p.AppendTo(buf[:0])
			}
			b.ReportMetric(float64(len(buf)), "bytes")
		})
	}
}
