package ts

import (
	"slices"
	"testing"
)

func TestPictureSubtitlesAreNamed(t *testing.T) {
	d := []byte{0x52, 1, 7, // some other descriptor
		0x59, 24, 'e', 'n', 'g', 0x10, 0, 1, 0, 1, 'D', 'E', 'U', 0x20, 0, 2, 0, 2, 'e', 'n', 'g', 0x20, 0, 3, 0, 3,
		0x59, 9, 0, 0, 0, 0x10, 0, 4, 0, 4, 9, // no language, and a byte too many
		0x59, 200, 'f', 'r', 'a'} // cut off
	want := []Text{{Codec: DVBSub, Lang: "eng"}, {Codec: DVBSub, Lang: "deu", Role: ForHearing}, {Codec: DVBSub, Lang: "eng", Role: ForHearing}, {Codec: DVBSub}}
	if got := texts(d); !slices.Equal(got, want) {
		t.Errorf("%+v", got)
	}
}

// Of a stereo track and a Dolby one in 5.1 the second is taken by somebody who can make stereo from it, but
// not one for people who see badly, and not one in another language.
func TestTheSoundThatIsTaken(t *testing.T) {
	es := func(kind byte, pid uint16, desc ...byte) []byte {
		return append([]byte{kind, 0xe0 | byte(pid>>8), byte(pid), 0xf0, byte(len(desc))}, desc...)
	}
	eng, spa := []byte{0x0a, 4, 'e', 'n', 'g', 0}, []byte{0x0a, 4, 's', 'p', 'a', 0}
	aac := es(0x0f, 0x101, eng...)
	dvb := func(kind byte) []byte { return append([]byte{0x6a, 2, 0x80, kind}, eng...) }
	atsc := func(what byte, lang []byte) []byte { return append([]byte{0x81, 3, 8, 0x3c, what}, lang...) }
	for name, c := range map[string]struct {
		second   []byte
		surround bool
		want     uint16
	}{
		"5.1":                        {es(0x06, 0x102, dvb(0x44)...), true, 0x102},
		"5.1 without ffmpeg":         {es(0x06, 0x102, dvb(0x44)...), false, 0x101},
		"Dolby in stereo":            {es(0x06, 0x102, dvb(0x42)...), true, 0x101},
		"for people who see badly":   {es(0x06, 0x102, dvb(0x54)...), true, 0x101},
		"5.1 of an American station": {es(0x81, 0x102, atsc(7<<1, eng)...), true, 0x102},
		"at most 5.1":                {es(0x81, 0x102, atsc(13<<1, eng)...), true, 0x102},
		"in stereo":                  {es(0x81, 0x102, atsc(2<<1, eng)...), true, 0x101},
		"in another language":        {es(0x81, 0x102, atsc(7<<1, spa)...), true, 0x101},
		"5.1 for people who see badly, said another way": {es(0x06, 0x102, append(dvb(0x44), 0x7f, 2, 6, 0x04)...), true, 0x101},
		"nothing said about it":                          {es(0x81, 0x102, eng...), true, 0x101},
	} {
		body := append([]byte{0, 1, 0xc1, 0, 0, 0xe1, 0, 0xf0, 0}, append(append(es(0x1b, 0x100), aac...), c.second...)...)
		sec := append([]byte{2, 0xb0, byte(len(body) + 4)}, append(body, 0, 0, 0, 0)...)
		if p := parsePMT(sec, 0x1000, c.surround); p.Audio == nil || p.Audio.PID != c.want {
			t.Errorf("%s: took %+v", name, p.Audio)
		}
	}
}

// Dolby sound in the language of the station is not given up for AAC in another one, as long as it can be converted.
func TestTheLanguageThatIsTaken(t *testing.T) {
	eng, spa := &Stream{PID: 1, Codec: AC3, Lang: "eng"}, &Stream{PID: 2, Codec: AAC, Lang: "spa"}
	if spa.better(eng, true) || !spa.better(eng, false) {
		t.Error("with ffmpeg the first language stays, without it what a browser plays is taken")
	}
	if also := (&Stream{PID: 3, Codec: AAC, Lang: "eng"}); !also.better(eng, true) {
		t.Error("in the same language AAC is taken")
	}
}
