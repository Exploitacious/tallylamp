package live

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Exploitacious/tallylamp/internal/media/ts"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// segment is one file on a shelf. What describes the file never changes once it
// is listed; the counters are guarded by Reel.mu.
type segment struct {
	home    *shelf
	n       int64 // file name and media sequence number
	disc    int64 // breaks up to and including this segment
	wall    int64 // when its first picture was on air, unix microseconds
	dur     int64 // ticks
	lead    int64 // ticks its pictures reach back before its start
	bytes   int64
	key     ts.Key
	quality *model.Quality // of the source, shared between neighbors
	in      *inside        // of the file, shared too; nil when an earlier version wrote it: every browser plays that

	start int64    // as in cut
	heard [2]int64 // as in cut
	mixed bool     // as in cut
	final bool     // as in cut
	lacks []uint16 // as in cut; an earlier version did not look

	spoken [2]int64 // as in cut; zero too when an earlier run wrote it

	refs int       // open files
	pins int       // recordings and past readers that need it
	gone time.Time // when it was taken off the list

	small map[string]*rendition // conversions, by name
}

// inside is what the file of a segment holds. That is what the source sends, unless the
// picture had to be converted on its way in. What a version before this one wrote says nothing about
// the fields it did not know, and none of them applied: it converted such pictures before they were written, and kept
// one track.
type inside struct {
	Video      string  `json:"v,omitempty"`
	Width      int     `json:"w,omitempty"`
	Height     int     `json:"h,omitempty"`
	FPS        float64 `json:"f,omitempty"` // whole frames, also when they are made of two fields
	Depth      int     `json:"d,omitempty"`
	Chroma     int     `json:"x,omitempty"` // 0 is the usual 4:2:0, else as in ts.VideoInfo
	Transfer   int     `json:"t,omitempty"` // 16 is PQ, 18 HLG
	Interlaced bool    `json:"i,omitempty"`
	Leans      bool    `json:"l,omitempty"` // it looks back past its key pictures (ts.VideoInfo.LooksBack)
	Sound      string  `json:"s,omitempty"` // the main sound, which the next three are about too
	Channels   int     `json:"c,omitempty"`
	Rate       int     `json:"r,omitempty"`
	Object     int     `json:"o,omitempty"` // of AAC that is not the usual AAC-LC
	// Roomy is set once this channel has had more than two channels of sound. Sound that
	// has to be converted is given that many from then on, so that a commercial in stereo
	// changes nothing for a screen.
	Roomy bool `json:"m,omitempty"`

	Beside int     `json:"b,omitempty"` // streams beside the picture and the main sound
	Tracks []track `json:"p,omitempty"` // what the sender names: sound tracks, the main one first, subtitles and captions
}

// track is one thing to listen to or to read along.
type track struct {
	PID      uint16 `json:"i"` // the stream it is in; captions are in that of the picture
	Codec    string `json:"c"`
	Lang     string `json:"l,omitempty"`
	Role     string `json:"r,omitempty"` // as in ts.Stream
	Page     int    `json:"p,omitempty"` // as in ts.Text
	Channels int    `json:"n,omitempty"`
}

// tracksOf lists what the tables name. knows is what the frames of the sound tracks say about themselves.
func tracksOf(p *ts.Program, knows map[uint16]ts.AudioInfo) (out []track) {
	for _, s := range append([]*ts.Stream{p.Audio}, p.More...) {
		if s != nil && s.Sound() {
			out = append(out, track{PID: s.PID, Codec: s.Codec, Lang: s.Lang, Role: s.Role, Channels: knows[s.PID].Channels})
		}
	}
	for _, s := range append([]*ts.Stream{p.Video}, p.More...) {
		if s != nil {
			for _, t := range s.Texts {
				out = append(out, track{PID: s.PID, Codec: t.Codec, Lang: t.Lang, Role: t.Role, Page: t.Page})
			}
		}
	}
	return out
}

// same says that two segments hold the same, also when one of them was read back from the disk.
func (in *inside) same(o *inside) bool {
	return reflect.DeepEqual(in, o)
}

func (in *inside) hdr() bool { return in.Transfer == 16 || in.Transfer == 18 }

// dolby is sound that some browsers play as it is.
func (in *inside) dolby() bool { return in.Sound == ts.AC3 || in.Sound == ts.EAC3 }

// tapped is sound that a voice can be made of while it comes in (tap.go).
func (in *inside) tapped() bool { return in.dolby() || in.Sound == ts.MP2 }

// common is sound that every screen plays.
func (in *inside) common() bool { return in.Sound == ts.AAC && in.Object == 0 && in.Channels > 0 }

// plain is a picture that every browser shows, and can begin with at every key picture.
func (in *inside) plain() bool {
	return in.Video == "" || in.Video == ts.H264 && in.Depth <= 8 && in.Chroma == 0 && !in.Interlaced && !in.Leans
}

// everybodys is plain for a picture that comes in.
func everybodys(v ts.VideoInfo) bool {
	return v.Codec == "" || v.Codec == ts.H264 && v.Depth <= 8 && v.Chroma == 1 && !v.Interlaced && !v.LooksBack
}

// insideOf describes a finished segment that comes after another.
func insideOf(k *cut, before *inside) *inside {
	v, a := k.video, k.sound
	in := inside{Video: v.Codec, Width: v.Width, Height: v.Height, FPS: v.FPS, Depth: v.Depth, Transfer: v.Transfer, Interlaced: v.Interlaced, Leans: v.LooksBack,
		Sound: a.Codec, Channels: a.Channels, Rate: a.Rate, Beside: k.beside, Tracks: k.list}
	if v.Chroma != 1 {
		in.Chroma = v.Chroma
	}
	if a.Codec == ts.AAC && a.Object != 2 {
		in.Object = a.Object
	}
	if in.Sound == "" && before != nil && k.heard[1] == 0 { // a moment without sound says nothing about it
		in.Sound, in.Channels, in.Rate, in.Object = before.Sound, before.Channels, before.Rate, before.Object
	}
	in.Roomy = in.Sound != "" && !in.common() && (in.Channels > 2 || before != nil && before.Roomy)
	if before != nil && in.same(before) {
		return before
	}
	return &in
}

// apart says whether a decoder that was set up for one has to be set up again for the other,
// though the pictures go on without a break: only where another number of channels gets to it.
func apart(a, b *inside) bool {
	switch {
	case a == b || a == nil || b == nil || a.Sound != b.Sound:
		return false
	case a.Sound == ts.AAC:
		return a.Channels != b.Channels
	}
	return a.Roomy != b.Roomy
}

func ticks(t int64) time.Duration { return time.Duration(t) * time.Second / ts.Rate }

func (s *segment) from() time.Time { return time.UnixMicro(s.wall) }
func (s *segment) to() time.Time   { return s.from().Add(ticks(s.dur)) }

// size is what the segment takes with everything made from it.
func (s *segment) size() int64 {
	n := s.bytes
	for _, q := range s.small {
		n += q.bytes
	}
	return n
}

func (s *segment) file() string { return strconv.FormatInt(s.n, 10) + ".ts" }
func (s *segment) path() string { return filepath.Join(s.home.dir, s.file()) }

// shelf is what the disk holds of one channel: a directory of numbered segments
// and an index that is only ever appended to.
//
// The index makes a restart cheap and safe. A segment is listed after its file is
// complete, so a crash can at worst leave a file nobody knows and half a line;
// both are thrown away on loading.
//
// A channel has one shelf for what comes in live, and one more for each stretch that
// was brought in from the provider's archive: that arrives out of turn, and numbers
// on a shelf go up with time.
type shelf struct {
	dir     string
	name    string
	channel string
	past    int64 // unix time at which a stretch from the archive begins, 0 for live

	// writing is held by whoever appends, so that two ingests that meet on one
	// channel (one finishing, one starting) take turns.
	writing sync.Mutex
	index   *os.File
	lines   int
	listed  *model.Quality // the last quality written to the index
	noted   *inside        // and the last contents

	// Guarded by Reel.mu.
	segs    []*segment // by number; may have holes where others were evicted
	retired []*segment // no longer listed, deleted soon
	next    int64
	disc    int64
	on      []*Reader // everybody who watches something of it, live or later
	writers int
	live    *taps     // of the ingest that writes here, or did last
	used    time.Time // last read or written; the archive goes by it, live by its own time
}

// line is one line of the index.
type line struct {
	T string `json:"t"` // "channel", "quality", "inside" or "segment"

	Channel string `json:"channel,omitempty"`
	Past    int64  `json:"past,omitempty"`
	Next    int64  `json:"next,omitempty"`

	Quality *model.Quality `json:"quality,omitempty"`
	Inside  *inside        `json:"inside,omitempty"`

	N     int64    `json:"n,omitempty"`
	Disc  int64    `json:"d,omitempty"`
	Wall  int64    `json:"w,omitempty"`
	Dur   int64    `json:"l,omitempty"`
	Lead  int64    `json:"r,omitempty"`
	Bytes int64    `json:"b,omitempty"`
	Key   ts.Key   `json:"k,omitempty"`
	Start int64    `json:"s,omitempty"`
	Heard [2]int64 `json:"a,omitzero"`
	Mixed bool     `json:"m,omitempty"`
	Final bool     `json:"e,omitempty"`
	Lacks []uint16 `json:"x,omitempty"`
}

const indexName = "index"

// errNoChannel means an index was read and is worthless.
var errNoChannel = errors.New("live: a reel index does not name its channel")

// ours matches the names shelfName makes.
var ours = regexp.MustCompile(`^[a-z0-9_-]{1,48}\.[0-9a-f]{12}$`)

// shelfName turns a channel key into a directory name. Keys come from provider
// text, so nothing of them is trusted: what is readable is kept for people, and a
// hash makes it unique.
func shelfName(channel string) string {
	safe := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-':
			return r
		case r >= 'A' && r <= 'Z':
			return r + 'a' - 'A'
		}
		return '_'
	}, channel)
	if len(safe) > 48 {
		safe = safe[:48]
	}
	sum := sha256.Sum256([]byte(channel))
	return safe + "." + hex.EncodeToString(sum[:6])
}

// shelfKey names a shelf among all of them.
func shelfKey(channel string, past int64) string {
	if past == 0 {
		return channel
	}
	return channel + "\n" + strconv.FormatInt(past, 10) // no channel key has a line break
}

func (sh *shelf) key() string { return shelfKey(sh.channel, sh.past) }

func newShelf(root, channel string, past int64) *shelf {
	name := shelfName(shelfKey(channel, past))
	return &shelf{dir: filepath.Join(root, name), name: name, channel: channel, past: past}
}

// loadShelf reads a directory back. Segments whose file is missing or has the
// wrong size are left out, and files the index does not know are deleted when
// tidy is set.
func loadShelf(dir string, tidy bool) (*shelf, error) {
	b, err := os.ReadFile(filepath.Join(dir, indexName))
	if err != nil {
		return nil, fmt.Errorf("reading a reel index: %w", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("listing a reel directory: %w", err)
	}
	sizes := make(map[string]int64, len(entries))
	for _, e := range entries {
		i, err := e.Info()
		if err != nil {
			return nil, fmt.Errorf("listing a reel directory: %w", err)
		}
		if i.Mode().IsRegular() {
			sizes[e.Name()] = i.Size()
		}
	}
	sh := &shelf{dir: dir, name: filepath.Base(dir)}
	if i, err := os.Stat(filepath.Join(dir, indexName)); err == nil {
		sh.used = i.ModTime() // only how soon it is thrown away depends on it
	}
	var q *model.Quality
	var in *inside
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		var l line
		if json.Unmarshal(sc.Bytes(), &l) != nil {
			continue // half a line from a crash
		}
		switch l.T {
		case "channel":
			sh.channel, sh.past, sh.next, sh.disc = l.Channel, l.Past, l.Next, l.Disc
		case "quality":
			q = l.Quality
		case "inside":
			in = l.Inside
		case "segment":
			s := &segment{home: sh, n: l.N, disc: l.Disc, wall: l.Wall, dur: l.Dur, lead: l.Lead, bytes: l.Bytes, key: l.Key, quality: q,
				in: in, start: l.Start, heard: l.Heard, mixed: l.Mixed, final: l.Final, lacks: l.Lacks}
			sh.next, sh.disc = max(sh.next, s.n+1), max(sh.disc, s.disc)
			if size, ok := sizes[s.file()]; !ok || size != s.bytes || s.dur <= 0 {
				continue
			}
			if n := len(sh.segs); n > 0 && sh.segs[n-1].n >= s.n {
				continue
			}
			delete(sizes, s.file())
			sh.segs = append(sh.segs, s)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("reading a reel index: %w", err)
	}
	if sh.channel == "" {
		return nil, errNoChannel
	}
	if tidy {
		delete(sizes, indexName)
		for name := range sizes {
			if err := os.Remove(filepath.Join(dir, name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return nil, fmt.Errorf("removing a leftover from the reel: %w", err)
			}
		}
	}
	return sh, nil
}

// rewrite replaces the index with one that lists exactly segs. The caller holds
// writing, or nobody else knows the shelf yet.
func (sh *shelf) rewrite(segs []*segment, next, disc int64) error {
	if err := os.MkdirAll(sh.dir, 0o755); err != nil {
		return fmt.Errorf("making a reel directory: %w", err)
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	put := func(l line) error { return enc.Encode(l) }
	err := put(line{T: "channel", Channel: sh.channel, Past: sh.past, Next: next, Disc: disc})
	var q *model.Quality
	var in *inside
	n := 1
	for _, s := range segs {
		if s.in != nil && (in == nil || !in.same(s.in)) {
			in = s.in
			err = errors.Join(err, put(line{T: "inside", Inside: in}))
			n++
		}
		if s.quality != nil && (q == nil || *q != *s.quality) {
			q = s.quality
			err = errors.Join(err, put(line{T: "quality", Quality: q}))
			n++
		}
		err = errors.Join(err, put(s.line()))
		n++
	}
	if err != nil {
		return fmt.Errorf("writing a reel index: %w", err)
	}
	path := filepath.Join(sh.dir, indexName)
	if err := os.WriteFile(path+".new", b.Bytes(), 0o644); err != nil {
		return fmt.Errorf("writing a reel index: %w", err)
	}
	if err := os.Rename(path+".new", path); err != nil {
		return fmt.Errorf("replacing a reel index: %w", err)
	}
	sh.shut()
	sh.lines, sh.listed, sh.noted = n, q, in
	return nil
}

func (s *segment) line() line {
	return line{T: "segment", N: s.n, Disc: s.disc, Wall: s.wall, Dur: s.dur, Lead: s.lead, Bytes: s.bytes, Key: s.key,
		Start: s.start, Heard: s.heard, Mixed: s.mixed, Final: s.final, Lacks: s.lacks}
}

// note appends a segment to the index. The caller holds writing.
func (sh *shelf) note(s *segment) error {
	if sh.index == nil {
		f, err := os.OpenFile(filepath.Join(sh.dir, indexName), os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			return fmt.Errorf("opening a reel index: %w", err)
		}
		sh.index = f
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	if s.quality != nil && (sh.listed == nil || *sh.listed != *s.quality) {
		if err := enc.Encode(line{T: "quality", Quality: s.quality}); err != nil {
			return fmt.Errorf("writing a reel index: %w", err)
		}
		sh.lines++
	}
	if s.in != nil && (sh.noted == nil || !sh.noted.same(s.in)) {
		if err := enc.Encode(line{T: "inside", Inside: s.in}); err != nil {
			return fmt.Errorf("writing a reel index: %w", err)
		}
		sh.lines++
	}
	if err := enc.Encode(s.line()); err != nil {
		return fmt.Errorf("writing a reel index: %w", err)
	}
	if _, err := sh.index.Write(b.Bytes()); err != nil {
		return fmt.Errorf("writing a reel index: %w", err)
	}
	sh.listed, sh.noted = s.quality, s.in
	sh.lines++
	return nil
}

// shut closes the index until the next append. The caller holds writing.
func (sh *shelf) shut() {
	if sh.index != nil {
		sh.index.Close() // every line was written with its own call; nothing is buffered
		sh.index = nil
	}
}

// mainSound is the PID of the main sound, 0 when there is none, or when an earlier version wrote the segment.
func (s *segment) mainSound() uint16 {
	if s.in == nil || len(s.in.Tracks) == 0 || !s.in.Tracks[0].sound() {
		return 0
	}
	return s.in.Tracks[0].PID
}

func (t track) sound() bool {
	switch t.Codec {
	case ts.DVBSub, ts.Teletext, ts.CEA608, ts.CEA708:
		return false
	}
	return true
}

// ---- guarded by Reel.mu from here on ----

// plays says whether a segment is played with a sound track that somebody chose, and not with the main one in its place: the
// table names it and it is there all along. A decoder begins anew where that changes, for which it needs a key
// picture. So before the next one a track does not begin again. One that ends does when the picture can be made
// with one from there on (Reader.way), else it is silent until then, which is not long in the other formats.
func (sh *shelf) plays(s *segment, pid uint16) bool {
	if s.in == nil || !slices.ContainsFunc(s.in.Tracks, func(t track) bool { return t.PID == pid && t.sound() }) {
		return false
	}
	there := !slices.Contains(s.lacks, pid)
	before := sh.find(s.n - 1)
	if s.key != ts.NotKey || before == nil || before.disc != s.disc {
		return there
	}
	return sh.plays(before, pid) && (there || s.in.Video != ts.H264)
}

// ends says whether a sound track that somebody chose has ended since the last key picture before a segment.
func (sh *shelf) ends(s *segment, pid uint16) bool {
	for s.key == ts.NotKey && !sh.plays(s, pid) {
		before := sh.find(s.n - 1)
		if before == nil || before.disc != s.disc {
			return false
		}
		if s = before; sh.plays(s, pid) {
			return true
		}
	}
	return false
}

// find returns a listed or just retired segment.
func (sh *shelf) find(n int64) *segment {
	if i, ok := slices.BinarySearchFunc(sh.segs, n, func(s *segment, n int64) int { return int(s.n - n) }); ok {
		return sh.segs[i]
	}
	for _, s := range sh.retired {
		if s.n == n {
			return s
		}
	}
	return nil
}

// tail returns the unbroken run of numbers that ends at or before last and starts no
// earlier than since. HLS numbers segments by counting, so a window cannot have
// a hole in it.
func (sh *shelf) tail(last int64, since time.Time) []*segment {
	end := len(sh.segs)
	for end > 0 && sh.segs[end-1].n > last {
		end--
	}
	start := end
	for start > 0 && (start == end || sh.segs[start-1].n == sh.segs[start].n-1) && sh.segs[start-1].to().After(since) {
		start--
	}
	for start < end && sh.segs[start].key == ts.NotKey {
		start++ // the beginning of its group is gone
	}
	return sh.segs[start:end:end]
}

// group returns the segments before s that a decoder needs to show all of s: none
// for most, the one before when pictures look back into it, and in each case back to
// a key picture, because the group before may have been cut up.
func (sh *shelf) group(s *segment) []*segment {
	if s.key == ts.ClosedKey && s.lead <= 0 {
		return nil
	}
	return sh.upTo(s)
}

// upTo returns what comes right before s, back to a key picture.
func (sh *shelf) upTo(s *segment) []*segment {
	var out []*segment
	for {
		b := sh.find(s.n - 1)
		if b == nil || b.disc != s.disc {
			break
		}
		out = append(out, b)
		if b.key != ts.NotKey {
			break
		}
		s = b
	}
	slices.Reverse(out)
	return out
}

// remove takes a segment off the list without disturbing slices handed out before.
func (sh *shelf) remove(i int) *segment {
	s := sh.segs[i]
	if i == 0 {
		sh.segs = sh.segs[1:]
	} else {
		sh.segs = append(sh.segs[:i:i], sh.segs[i+1:]...)
	}
	return s
}

// stretches lists what is there as continuous time, newest first.
func stretches(segs []*segment) []model.Stretch {
	var out []model.Stretch
	for _, s := range segs {
		if n := len(out); n > 0 && s.from().Sub(out[n-1].To) < 2*time.Second {
			out[n-1].To = s.to()
			continue
		}
		out = append(out, model.Stretch{From: s.from(), To: s.to()})
	}
	slices.Reverse(out)
	return out
}
