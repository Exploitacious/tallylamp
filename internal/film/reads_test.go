package film

import (
	"bytes"
	"encoding/binary"
	"math/bits"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/media/mp4"
)

// A player that opens a file has a reader of its own for it: Media3, on the TV. What that reader
// does not know it leaves out without a word, so that a picture it does not know is sound over a
// black screen and no error to try again on, and some things stop it before the first picture. Each
// case here was given to Media3 1.11.2 itself to see which.
func TestTheFileGoesOnlyToAReaderThatTakesIt(t *testing.T) {
	const (
		packedSound = "-i {v:25:10} -i {a:10} -map 0 -map 1 -c:v libx264 -preset ultrafast -g 50 -c:a aac"
		two         = "-i {v:25:10} -i {a:10} -i {b:10} -map 0 -map 1 -map 2 -c:v libx264 -preset ultrafast -g 50 -c:a:0 aac -c:a:1 ac3 -metadata:s:a:0 language=eng -metadata:s:a:1 language=ger"
		old         = "-i {v:25:10} -i {a:10} -map 0 -map 1 -c:v mpeg4 -c:a libmp3lame"
	)
	// The picture subtitles are track 3, compressed or not.
	zipped := func(how uint64) func([]element) []element {
		return func(entry []element) []element { return append(entry, encoded(how)) }
	}
	vfw := func(fourcc string) func([]element) []element {
		return func(entry []element) []element {
			info := make([]byte, 40) // BITMAPINFOHEADER
			binary.LittleEndian.PutUint32(info, 40)
			copy(info[16:], fourcc)
			return put(put(entry, 0x86, []byte("V_MS/VFW/FOURCC")), 0x63A2, info)
		}
	}
	named := func(id string) func([]element) []element {
		return func(entry []element) []element {
			return slices.DeleteFunc(put(entry, 0x86, []byte(id)), func(e element) bool { return e.id == 0x63A2 })
		}
	}
	bare := func(entry []element) []element {
		return slices.DeleteFunc(entry, func(e element) bool { return e.id == 0x63A2 })
	}
	box := func(codecs ...string) Ask {
		a := tvBox
		a.Caps.Codecs = codecs
		return a
	}
	usual := box("mpeg2", "vc1", "vp9", "mpeg4")

	for _, c := range []struct {
		name   string
		file   string // a fixture, or the recipe of one
		track  int    // the track of an MKV that is written anew
		change func([]element) []element
		swap   [2]string // bytes written over others of the same length
		ask    Ask
		mode   string
		path   string
		sounds string // the codecs named to a player that gets the file
		texts  string
	}{
		// Matroska: what is packed.
		{name: "nothing packed", file: "packed.mkv", mode: AsFile, path: "as is", sounds: "aac", texts: "pgs"},
		{name: "compressed picture subtitles", file: "packed.mkv", track: 3, change: zipped(0), mode: AsHLS, path: "repackaged"},
		{name: "subtitles without their first bytes, which it puts back", file: "packed.mkv", track: 3, change: zipped(3), mode: AsFile, path: "as is", sounds: "aac", texts: "pgs"},
		{name: "a compressed track that is switched off", file: "packed.mkv", track: 3, change: func(entry []element) []element {
			return put(zipped(0)(entry), 0xB9, []byte{0})
		}, mode: AsHLS, path: "repackaged"},

		// Matroska: names as written.
		{name: "AAC under its old name", file: packedSound, track: 2, change: named("A_AAC/MPEG4/LC"), mode: AsHLS, path: "repackaged"},
		{name: "AC-3 under its old name", file: "-i {v:25:10} -i {a:10} -map 0 -map 1 -c:v libx264 -preset ultrafast -c:a ac3", track: 2, change: named("A_AC3/BSID9"), mode: AsHLS, path: "repackaged"},
		{name: "AAC without its configuration", file: packedSound, track: 2, change: bare, mode: AsHLS, path: "repackaged"},
		{name: "an old name beside a sound they understand", file: two, track: 2, change: named("A_AAC/MPEG4/LC"), ask: Ask{Caps: usual.Caps, Languages: []string{"de"}}, mode: AsFile, path: "as is", sounds: "ac3"},
		{name: "an old name on the sound they understand", file: two, track: 2, change: named("A_AAC/MPEG4/LC"), ask: Ask{Caps: usual.Caps, Languages: []string{"en"}}, mode: AsHLS, path: "repackaged"},
		{name: "WebVTT as ffmpeg names it", file: "-i {v:25:10} -i {a:10} -i {srt} -map 0 -map 1 -map 2 -map 2 -c:v libx264 -preset ultrafast -c:a aac -c:s:0 webvtt -c:s:1 srt", mode: AsFile, path: "as is", sounds: "aac", texts: "srt"},
		{name: "PCM of 16 bits", file: "-i {v:25:10} -i {a:10} -map 0 -map 1 -c:v libx264 -preset ultrafast -c:a pcm_s16le", mode: AsFile, path: "as is", sounds: "pcm"},
		{name: "PCM of 20 bits", file: "-i {v:25:10} -i {a:10} -map 0 -map 1 -c:v libx264 -preset ultrafast -c:a pcm_s16le", track: 2, change: func(entry []element) []element {
			for i, e := range entry {
				if e.id == 0xE1 {
					entry[i].data = join(put(elements(e.data), 0x6264, []byte{20}))
				}
			}
			return entry
		}, mode: AsHLS, path: "sound converted"},

		// Matroska in the wrapping of Windows: the reader knows DIVX, H263 and WVC1 there.
		{name: "Xvid", file: old, track: 1, change: vfw("XVID"), mode: AsHLS, path: "converted"},
		{name: "DivX, for a box with a decoder for it", file: old, track: 1, change: vfw("DIVX"), ask: box("mpeg4", "divx"), mode: AsFile, path: "as is", sounds: "mp3"},
		{name: "DivX, for a box that only decodes MPEG-4", file: old, track: 1, change: vfw("DIVX"), mode: AsHLS, path: "converted"},
		{name: "divx in small letters", file: old, track: 1, change: vfw("divx"), ask: box("mpeg4", "divx"), mode: AsHLS, path: "converted"},
		{name: "H.264 in that wrapping", file: packedSound, track: 1, change: vfw("H264"), mode: AsHLS, path: "converted"},
		{name: "MPEG-2 in that wrapping", file: old, track: 1, change: vfw("MPG2"), mode: AsHLS, path: "converted"},
		{name: "VC-1 without what it starts with", file: old, track: 1, change: vfw("WVC1"), mode: AsHLS, path: "converted"},

		// AVI.
		{name: "an AVI of Xvid", file: "old.avi", mode: AsFile, path: "as is", sounds: "mp3"},
		{name: "an AVI that calls it MP4V", file: "mp4v.avi", mode: AsHLS, path: "converted"},
		{name: "E-AC-3 in an AVI", file: "eac3.avi", mode: AsHLS, path: "converted"},

		// Transport streams.
		{name: "a transport stream", file: "disc.ts", mode: AsFile, path: "as is", sounds: "ac3 mp2"},
		{name: "DTS as discs carry it", file: "dts.ts", mode: AsHLS, path: "converted"},
		{name: "DTS as discs carry it, beside AC-3", file: "dtsac3.ts", mode: AsFile, path: "as is", sounds: "ac3"},
		{name: "TrueHD", file: "truehd.ts", mode: AsHLS, path: "converted"},
		{name: "packets of 192 bytes, as on a disc", file: "disc.m2ts", mode: AsHLS, path: "converted"},

		// MP4, by the four letters of a track's description. Under "mp4v" stands MPEG-2 as well as MPEG-4.
		{name: "MPEG-2 in MP4, for a box without a decoder for it", file: "mpeg2.mp4", ask: box("mpeg4"), mode: AsHLS, path: "converted"},
		{name: "MPEG-2 in MP4, for a box with one", file: "mpeg2.mp4", ask: box("mpeg2"), mode: AsFile, path: "as is", sounds: "aac"},
		{name: "MPEG-4 under letters the reader does not know", file: "-i {v:25:10} -i {a:10} -map 0 -map 1 -c:v mpeg4 -c:a aac", swap: [2]string{"mp4v", "xvid"}, mode: AsHLS, path: "converted"},
		{name: "its only sound under letters it does not know", file: packedSound, swap: [2]string{"mp4a", "MP4A"}, mode: AsHLS, path: "repackaged"},
	} {
		t.Run(c.name, func(t *testing.T) {
			name, ext := c.file, ""
			if strings.HasPrefix(name, "-i ") { // a recipe of this test's own
				ext = "mkv"
				if c.swap[0] != "" {
					ext = "mp4"
				}
				name = recipe(c.file, ext)
			} else {
				ext = strings.TrimPrefix(filepath.Ext(name), ".")
			}
			path := film(t, name)
			if c.change != nil {
				path = retracked(t, path, c.track, c.change)
			}
			if c.swap[0] != "" {
				path = swapped(t, path, c.swap)
			}
			ask := c.ask
			if !ask.Caps.MKV {
				ask = usual
			}
			p := &provider{path: path}
			r, err := newStore(t, Options{Upstream: p}).Open(t.Context(), src, ext, (&line{}).claim)
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close()
			d := r.(*Reader).Decide(ask)
			if d.Mode != c.mode || d.Path != c.path {
				t.Fatalf("%q %q (%s), want %q %q", d.Mode, d.Path, d.Say, c.mode, c.path)
			}
			pb, err := r.(*Reader).Play(d)
			if err != nil {
				t.Fatal(err)
			}
			if d.Mode != AsFile {
				// What is repackaged is made by this server, which can read what the TV's reader could not.
				if !d.Convert {
					if len(pb.Audio()) == 0 {
						t.Error("no sound is offered")
					}
					get(t, pb, "index.m3u8")
					get(t, pb, "v.m3u8")
					get(t, pb, "v-0.m4s")
				}
				return
			}
			var sounds, texts []string
			for _, x := range pb.Audio() {
				sounds = append(sounds, x.Codec)
			}
			for _, x := range pb.Text() {
				texts = append(texts, x.Codec)
			}
			if strings.Join(sounds, " ") != c.sounds || strings.Join(texts, " ") != c.texts {
				t.Errorf("named %v and %v, want %q and %q", sounds, texts, c.sounds, c.texts)
			}
		})
	}
}

// A browser is offered the old names as before: what it gets is made by this server, which knows
// them.
func TestOldNamesStillPlayInABrowser(t *testing.T) {
	path := retracked(t, film(t, recipe("-i {v:25:10} -i {a:10} -map 0 -map 1 -c:v libx264 -preset ultrafast -g 50 -c:a aac", "mkv")), 2,
		func(entry []element) []element {
			return slices.DeleteFunc(put(entry, 0x86, []byte("A_AAC/MPEG4/LC")), func(e element) bool { return e.id == 0x63A2 })
		})
	r, err := newStore(t, Options{Upstream: &provider{path: path}}).Open(t.Context(), src, "mkv", (&line{}).claim)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	p := play(t, r.(*Reader), Ask{Caps: Caps{MSE: true, MaxHeight: 1080}})
	if a := p.Audio(); p.Mode() != AsHLS || len(a) != 1 || a[0].Codec != "aac" {
		t.Fatalf("%s: %+v", p.Path(), a)
	}
	if init := get(t, p, "v.mp4"); !bytes.Contains(init, []byte("mp4a")) || len(p.m.of(mp4.Audio)) != 1 {
		t.Error("the sound is not in the picture's segments")
	}
}

// ---- files as other programs write them ----

// recipe names a fixture by how it is made, so that a test can have one of its own.
func recipe(how, ext string) string {
	made.Lock()
	defer made.Unlock()
	for name, have := range films {
		if have == how && strings.HasSuffix(name, "."+ext) {
			return name
		}
	}
	name := "own-" + string(rune('a'+len(films)%26)) + string(rune('a'+len(films)/26)) + "." + ext
	films[name] = how
	return name
}

// element is one element of a Matroska file.
type element struct {
	id   uint32
	data []byte
}

func first(b []byte) (element, []byte) {
	n := bits.LeadingZeros8(b[0]) + 1
	var id uint32
	for _, c := range b[:n] {
		id = id<<8 | uint32(c)
	}
	b = b[n:]
	m := bits.LeadingZeros8(b[0]) + 1
	size := uint64(b[0]) & (0xFF >> m)
	for _, c := range b[1:m] {
		size = size<<8 | uint64(c)
	}
	b = b[m:]
	return element{id, b[:size:size]}, b[size:]
}

func elements(b []byte) (out []element) {
	for len(b) > 0 {
		var e element
		e, b = first(b)
		out = append(out, e)
	}
	return out
}

// join writes elements out, their sizes in the fewest bytes that hold them.
func join(es []element) (out []byte) {
	for _, e := range es {
		for shift := 24; shift >= 0; shift -= 8 {
			if e.id>>shift != 0 {
				out = append(out, byte(e.id>>shift))
			}
		}
		n := 1
		for uint64(len(e.data)) >= 1<<(7*n)-1 {
			n++
		}
		out = append(out, binary.BigEndian.AppendUint64(nil, uint64(len(e.data))|1<<(7*n))[8-n:]...)
		out = append(out, e.data...)
	}
	return out
}

// put sets the element of an entry that has this ID, or adds it.
func put(es []element, id uint32, data []byte) []element {
	for i := range es {
		if es[i].id == id {
			es[i].data = data
			return es
		}
	}
	return append(es, element{id, data})
}

// encoded is a track's word that its frames are not stored as they are: 0 compressed with zlib,
// as mkvmerge does by itself for picture subtitles, 3 with their first bytes left off.
func encoded(how uint64) element {
	compression := []element{{0x4254, []byte{byte(how)}}}
	if how == 3 {
		compression = append(compression, element{0x4255, []byte{0x17}})
	}
	return element{0x6D80, join([]element{{0x6240, join([]element{{0x5034, join(compression)}})}})}
}

// retracked writes a file of ffmpeg's once more with one entry of its track list changed: ffmpeg
// compresses no track and writes no old names. The room for it comes out of the tags behind the
// list, so that nothing else in the file moves. The frames stay as they are.
func retracked(t testing.TB, path string, number int, change func([]element) []element) string {
	t.Helper()
	whole, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	_, rest := first(whole)   // the EBML header
	segment, _ := first(rest) // shares its bytes with whole
	at := segment.data
	for {
		e, after := first(at)
		if e.id == 0x1654AE6B {
			break
		}
		at = after
	}
	tracks, after := first(at)
	tags, behind := first(after)
	if tags.id != 0x1254C367 {
		t.Fatalf("%x follows the track list", tags.id)
	}
	var entries []element
	for _, e := range elements(tracks.data) {
		if e.id == 0xBF { // its checksum, which would no longer be true
			continue
		}
		entry := elements(e.data)
		for _, x := range entry {
			if x.id == 0xD7 && len(x.data) == 1 && int(x.data[0]) == number {
				e.data = join(change(entry))
				break
			}
		}
		entries = append(entries, e)
	}
	list := join([]element{{tracks.id, join(entries)}})
	// The list and the tags as they lie in the file, where ffmpeg may use longer size fields than
	// join does, less a void of its ID and eight bytes of size.
	left := len(at) - len(behind) - len(list) - 9
	if left < 0 {
		t.Fatalf("no room for the change: %d bytes short", -left)
	}
	gap := append([]byte{0xEC}, binary.BigEndian.AppendUint64(nil, uint64(left)|1<<56)...)
	copy(at, slices.Concat(list, gap, make([]byte, left)))
	out := filepath.Join(t.TempDir(), filepath.Base(path))
	if err := os.WriteFile(out, whole, 0o600); err != nil {
		t.Fatal(err)
	}
	return out
}

func swapped(t testing.TB, path string, swap [2]string) string {
	t.Helper()
	whole, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(whole, []byte(swap[0])) || len(swap[0]) != len(swap[1]) {
		t.Fatalf("no %q to write over", swap[0])
	}
	out := filepath.Join(t.TempDir(), filepath.Base(path))
	if err := os.WriteFile(out, bytes.Replace(whole, []byte(swap[0]), []byte(swap[1]), 1), 0o600); err != nil {
		t.Fatal(err)
	}
	return out
}
