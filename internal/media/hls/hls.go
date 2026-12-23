// Package hls writes HLS media playlists (RFC 8216 and its second edition).
//
// It knows the format and nothing about where segments come from. Three rules it
// holds so that callers do not have to:
//
//   - A discontinuity is marked exactly where the number changes between two
//     neighbors, and EXT-X-DISCONTINUITY-SEQUENCE is the number of the first
//     segment listed. Segments therefore carry their number for life, and a
//     window can slide without anyone counting.
//   - Wall clock times are written only where a player could not work them out:
//     on the first segment, after a discontinuity, and where they drift from the
//     sum of the durations.
//   - A delta update only ever leaves out segments older than the boundary the
//     same playlist announces.
package hls

import (
	"math"
	"strconv"
	"time"
)

// ContentType is the media type of a playlist, SegmentType that of a transport
// stream segment.
const (
	ContentType = "application/vnd.apple.mpegurl"
	SegmentType = "video/mp2t"
)

// Kind says how a playlist will change.
type Kind uint8

const (
	Live  Kind = iota // segments come at the end and go at the front
	Event             // segments come at the end and none go
	VOD               // nothing changes
)

// Segment is one entry.
type Segment struct {
	Name     string // relative URL, already safe to print
	Duration time.Duration
	Wall     time.Time // when the first picture was on air; zero when unknown
	Disc     int64     // how many discontinuities came before this segment, itself included
	Map      string    // relative URL of the initialization it needs, already safe to print; empty for none
}

// Playlist describes what to write.
type Playlist struct {
	Kind        Kind
	Seq         int64 // media sequence number of the first segment
	Target      int   // target duration in seconds; no segment may round to more
	Count       int
	At          func(i int) Segment // the i-th segment; called in order, not for skipped ones
	Start       float64             // where to begin: negative counts from the end, 0 leaves it to the player
	FromStart   bool                // begin at the first segment, which Start cannot say
	Independent bool                // every segment decodes alone
	Ended       bool                // no segment will follow
	Block       bool                // the server holds a request for a segment that is not there yet
	Delta       bool                // the player asked for a delta update
}

// SkipBoundary is how far from the end a delta update starts leaving segments
// out: six target durations, the least the standard allows.
func (p *Playlist) SkipBoundary() float64 { return float64(6 * p.Target) }

// AppendTo writes the playlist to the end of b.
func (p *Playlist) AppendTo(b []byte) []byte {
	skip := 0
	if p.Delta && p.Kind != VOD && !p.Ended {
		skip = p.skipped()
	}
	b = append(b, "#EXTM3U\n#EXT-X-VERSION:"...)
	if skip > 0 {
		b = append(b, "9\n"...)
	} else {
		b = append(b, "6\n"...)
	}
	b = append(b, "#EXT-X-TARGETDURATION:"...)
	b = strconv.AppendInt(b, int64(p.Target), 10)
	switch p.Kind {
	case Event:
		b = append(b, "\n#EXT-X-PLAYLIST-TYPE:EVENT"...)
	case VOD:
		b = append(b, "\n#EXT-X-PLAYLIST-TYPE:VOD"...)
	}
	if p.Kind != VOD && !p.Ended {
		b = append(b, "\n#EXT-X-SERVER-CONTROL:CAN-SKIP-UNTIL="...)
		b = strconv.AppendFloat(b, p.SkipBoundary(), 'f', 1, 64)
		if p.Block {
			b = append(b, ",CAN-BLOCK-RELOAD=YES"...)
		}
	}
	if p.Independent {
		b = append(b, "\n#EXT-X-INDEPENDENT-SEGMENTS"...)
	}
	if p.Start != 0 || p.FromStart {
		b = append(b, "\n#EXT-X-START:TIME-OFFSET="...)
		b = strconv.AppendFloat(b, p.Start, 'f', 3, 64)
		b = append(b, ",PRECISE=YES"...)
	}
	b = append(b, "\n#EXT-X-MEDIA-SEQUENCE:"...)
	b = strconv.AppendInt(b, p.Seq, 10)
	if p.Count > 0 {
		b = append(b, "\n#EXT-X-DISCONTINUITY-SEQUENCE:"...)
		b = strconv.AppendInt(b, p.At(0).Disc, 10)
	}
	b = append(b, '\n')
	if skip > 0 {
		b = append(b, "#EXT-X-SKIP:SKIPPED-SEGMENTS="...)
		b = strconv.AppendInt(b, int64(skip), 10)
		b = append(b, '\n')
	}

	var wall time.Time // where the clock should be if nothing drifted
	set := ""
	for i := skip; i < p.Count; i++ {
		s := p.At(i)
		if i > 0 && p.At(i-1).Disc != s.Disc {
			b = append(b, "#EXT-X-DISCONTINUITY\n"...)
			wall = time.Time{}
		}
		if s.Map != set {
			b = append(b, "#EXT-X-MAP:URI=\""...)
			b = append(b, s.Map...)
			b = append(b, "\"\n"...)
			set = s.Map
		}
		if !s.Wall.IsZero() && (wall.IsZero() || s.Wall.Sub(wall).Abs() > 10*time.Millisecond) {
			b = append(b, "#EXT-X-PROGRAM-DATE-TIME:"...)
			b = s.Wall.UTC().AppendFormat(b, "2006-01-02T15:04:05.000Z")
			b = append(b, '\n')
			wall = s.Wall
		}
		if !wall.IsZero() {
			wall = wall.Add(s.Duration)
		}
		b = append(b, "#EXTINF:"...)
		b = strconv.AppendFloat(b, s.Duration.Seconds(), 'f', 5, 64)
		b = append(b, ",\n"...)
		b = append(b, s.Name...)
		b = append(b, '\n')
	}
	if p.Ended || p.Kind == VOD {
		b = append(b, "#EXT-X-ENDLIST\n"...)
	}
	return b
}

// skipped counts the segments that lie wholly before the skip boundary.
func (p *Playlist) skipped() int {
	keep := 0.0
	for i := p.Count - 1; i >= 0; i-- {
		keep += p.At(i).Duration.Seconds()
		if keep >= p.SkipBoundary() {
			return i
		}
	}
	return 0
}

// Target is the smallest target duration that is true for a segment this long.
func Target(d time.Duration) int { return max(1, int(math.Round(d.Seconds()))) }
