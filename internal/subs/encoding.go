package subs

import (
	"bytes"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
)

// A subtitle file says nothing about its encoding. A byte order mark does, and so does being valid
// UTF-8. Everything else is one of the old code pages, and which one is told from the letters: every
// candidate is read, and the one that gives the words of a language wins. The language somebody says
// the file is in decides between pages that read the same bytes as different letters.

// script is one way non-Latin text was stored: the letters people write most, to tell a right
// reading from a wrong one.
type script struct {
	name   string
	enc    encoding.Encoding
	langs  []string
	in     []*unicode.RangeTable
	common string
}

var scripts = []script{
	{"windows-1251", charmap.Windows1251, []string{"ru", "uk", "bg", "sr", "mk", "be", "kk"}, []*unicode.RangeTable{unicode.Cyrillic}, "оеаинтсрвл"},
	{"koi8-r", charmap.KOI8R, []string{"ru"}, []*unicode.RangeTable{unicode.Cyrillic}, "оеаинтсрвл"},
	{"windows-1253", charmap.Windows1253, []string{"el"}, []*unicode.RangeTable{unicode.Greek}, "αοιετνσρκυ"},
	{"windows-1255", charmap.Windows1255, []string{"he"}, []*unicode.RangeTable{unicode.Hebrew}, "יוהלאבמרתש"},
	{"windows-1256", charmap.Windows1256, []string{"ar", "fa", "ur"}, []*unicode.RangeTable{unicode.Arabic}, "اليمونتبره"},
	{"windows-874", charmap.Windows874, []string{"th"}, []*unicode.RangeTable{unicode.Thai}, "านรอเกัยมส"},
	{"shift_jis", japanese.ShiftJIS, []string{"ja"}, []*unicode.RangeTable{unicode.Hiragana, unicode.Katakana, unicode.Han}, "のにはたてをるしいと"},
	{"euc-jp", japanese.EUCJP, []string{"ja"}, []*unicode.RangeTable{unicode.Hiragana, unicode.Katakana, unicode.Han}, "のにはたてをるしいと"},
	{"euc-kr", korean.EUCKR, []string{"ko"}, []*unicode.RangeTable{unicode.Hangul}, "이다는하고에지가서을"},
	{"gb18030", simplifiedchinese.GB18030, []string{"zh"}, []*unicode.RangeTable{unicode.Han}, "的一是在不了有我你他这个么"},
	{"big5", traditionalchinese.Big5, []string{"zh"}, []*unicode.RangeTable{unicode.Han}, "的一是在不了有我你他這個麼"},
}

// latin are the pages of languages written in Latin letters that are not Western European.
var latin = map[string]encoding.Encoding{
	"pl": charmap.Windows1250, "cs": charmap.Windows1250, "sk": charmap.Windows1250, "hu": charmap.Windows1250, "ro": charmap.Windows1250,
	"hr": charmap.Windows1250, "sl": charmap.Windows1250, "bs": charmap.Windows1250, "sq": charmap.Windows1250,
	"tr": charmap.Windows1254, "az": charmap.Windows1254,
	"lt": charmap.Windows1257, "lv": charmap.Windows1257, "et": charmap.Windows1257,
	"vi": charmap.Windows1258,
}

// Decode reads a subtitle file's bytes as text. lang is what somebody says it is in, two letters or
// empty. The second result names the encoding that was taken.
func Decode(b []byte, lang string) (string, string) {
	switch {
	case bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF}):
		return strings.ToValidUTF8(string(b[3:]), "�"), "utf-8"
	case bytes.HasPrefix(b, []byte{0xFF, 0xFE}):
		return wide(b[2:], false), "utf-16le"
	case bytes.HasPrefix(b, []byte{0xFE, 0xFF}):
		return wide(b[2:], true), "utf-16be"
	}
	// UTF-16 without its mark: half of plain text is zeros.
	if n := bytes.Count(b, []byte{0}); n > len(b)/5 {
		big := 0
		for i := 0; i+1 < len(b); i += 2 {
			if b[i] == 0 {
				big++
			}
		}
		if big > n/2 {
			return wide(b, true), "utf-16be"
		}
		return wide(b, false), "utf-16le"
	}
	if utf8.Valid(b) {
		return string(b), "utf-8"
	}
	if mostlyUTF8(b) {
		return strings.ToValidUTF8(string(b), "�"), "utf-8"
	}
	sample := b
	if len(sample) > 64<<10 {
		sample = sample[:64<<10]
	}
	var want []script
	cjk := lang == "ja" || lang == "ko" || lang == "zh"
	for _, s := range scripts {
		if cjk && contains(s.langs, lang) {
			want = append(want, s)
		}
	}
	// Words made of nothing but high bytes are another alphabet. In a Latin one they stand among
	// plain letters. Japanese and Chinese have no words between spaces, and the second byte of
	// a letter may be a plain one, but most of their bytes are high.
	_, ours := latin[lang] // a language of Latin letters that has many of its own: "Zażółć gęślą"
	if want == nil && (highWords(sample) > 0.5 || !ours && highShare(sample) > 0.35 || cjk) {
		want = scripts
	}
	if want != nil {
		var best script
		top := 0.0
		for _, s := range want {
			score := s.score(sample)
			if contains(s.langs, lang) {
				score *= 1.3
			}
			if score > top {
				best, top = s, score
			}
		}
		if top > 0.08 {
			return read(best.enc, b), best.name
		}
	}
	enc, ok := latin[lang]
	if !ok {
		enc = guessLatin(sample)
	}
	return read(enc, b), encName(enc)
}

func encName(e encoding.Encoding) string {
	if m, ok := e.(*charmap.Charmap); ok {
		return strings.ToLower(strings.ReplaceAll(m.String(), " ", "-"))
	}
	return "latin"
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// mostlyUTF8 tells a UTF-8 file with a few damaged bytes from a code page, whose high bytes
// almost never make valid sequences.
func mostlyUTF8(b []byte) bool {
	good, bad := 0, 0
	for i := 0; i < len(b) && good+bad < 2000; {
		if b[i] < 0x80 {
			i++
			continue
		}
		r, n := utf8.DecodeRune(b[i:])
		if r == utf8.RuneError && n == 1 {
			bad++
		} else {
			good++
		}
		i += n
	}
	return good > 20 && bad*20 < good
}

// highWords is the share of the words with high bytes that have no plain letter in them.
func highWords(b []byte) float64 {
	all, high, plain := 0, false, false
	only := 0
	end := func() {
		if high {
			all++
			if !plain {
				only++
			}
		}
		high, plain = false, false
	}
	for _, c := range b {
		switch {
		case c >= 0x80:
			high = true
		case c|0x20 >= 'a' && c|0x20 <= 'z':
			plain = true
		default:
			end()
		}
	}
	end()
	if all == 0 {
		return 0
	}
	return float64(only) / float64(all)
}

// highShare is the share of high bytes among the bytes that could be letters.
func highShare(b []byte) float64 {
	high, plain := 0, 0
	for _, c := range b {
		switch {
		case c >= 0x80:
			high++
		case c|0x20 >= 'a' && c|0x20 <= 'z':
			plain++
		}
	}
	if high == 0 {
		return 0
	}
	return float64(high) / float64(high+plain)
}

// score is how much a reading looks like text in this script: the share of its high letters that
// are the ones people write most, held down by whatever is no letter of it at all.
func (s script) score(b []byte) float64 {
	text := read(s.enc, b)
	all, in, common := 0, 0, 0
	for _, r := range text {
		if r < 0x80 || unicode.IsSpace(r) {
			continue
		}
		all++
		if unicode.IsOneOf(s.in, r) {
			in++
			if strings.ContainsRune(s.common, r) {
				common++
			}
		}
	}
	if all == 0 || in == 0 {
		return 0
	}
	share := float64(in) / float64(all)
	return float64(common) / float64(in) * share * share * share
}

// guessLatin tells Polish and Turkish from Western European without being told: their letters sit
// where Western pages have signs that do not stand inside words.
func guessLatin(b []byte) encoding.Encoding {
	polish, turkish := 0, 0
	letter := func(c byte) bool { return c|0x20 >= 'a' && c|0x20 <= 'z' }
	for i := 1; i+1 < len(b); i++ {
		if b[i] < 0x80 || !letter(b[i-1]) && !letter(b[i+1]) {
			continue
		}
		switch b[i] {
		case 0xB9, 0xB3, 0x9C, 0x9F, 0xBF: // ą ł ś ź ż
			polish++
		case 0xFD, 0xFE, 0xF0: // ı ş ğ, which in Western text are Icelandic
			turkish++
		}
	}
	switch {
	case polish > 3:
		return charmap.Windows1250
	case turkish > 3:
		return charmap.Windows1254
	}
	return charmap.Windows1252
}

func read(e encoding.Encoding, b []byte) string {
	out, err := e.NewDecoder().Bytes(b)
	if err != nil { // the decoders replace what they can't read; this is only the last resort
		return strings.ToValidUTF8(string(b), "�")
	}
	return string(out)
}

func wide(b []byte, big bool) string {
	units := make([]uint16, len(b)/2)
	for i := range units {
		hi, lo := b[2*i+1], b[2*i]
		if big {
			hi, lo = lo, hi
		}
		units[i] = uint16(hi)<<8 | uint16(lo)
	}
	return string(utf16.Decode(units))
}
