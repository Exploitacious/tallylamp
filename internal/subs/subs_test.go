package subs

import (
	"errors"
	"strings"
	"testing"
	"time"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/encoding/unicode"
)

const film = "1\r\n00:00:01,000 --> 00:00:02,500\r\n<i>Good evening.</i>\r\n\r\n2\r\n00:00:03,000 --> 00:00:04,000\r\n{\\an8}<font color=\"red\">The sign</font>\r\n\r\n"

func words(t *testing.T, f File) []string {
	t.Helper()
	var out []string
	for _, c := range f.Cues {
		out = append(out, c.Text)
	}
	return out
}

func TestSubRip(t *testing.T) {
	f, err := Parse([]byte(film), "en")
	if err != nil {
		t.Fatal(err)
	}
	if f.Format != "srt" || len(f.Cues) != 2 {
		t.Fatalf("got %s with %d cues", f.Format, len(f.Cues))
	}
	a, b := f.Cues[0], f.Cues[1]
	if a.Start != time.Second || a.End != 2500*time.Millisecond || a.Text != "<i>Good evening.</i>" || a.Top {
		t.Fatalf("first: %+v", a)
	}
	// A color belongs to the person here; a place at the top is kept.
	if b.Text != "The sign" || !b.Top {
		t.Fatalf("second: %+v", b)
	}
}

func TestSubRipWithoutNumbersAndWithEmptyLines(t *testing.T) {
	in := "00:01.5 --> 00:02.000\nOne\n\nand on\n00:00:05,000 --> 00:00:06,000\n42\n"
	f, err := Parse([]byte(in), "")
	if err != nil {
		t.Fatal(err)
	}
	got := words(t, f)
	if len(got) != 2 || got[0] != "One\nand on" || got[1] != "42" {
		t.Fatalf("%q", got)
	}
	if f.Cues[0].Start != 1500*time.Millisecond {
		t.Fatalf("%v", f.Cues[0].Start)
	}
}

func TestWebVTT(t *testing.T) {
	in := "WEBVTT - made up\n\nSTYLE\n::cue { color: red }\n\nNOTE 00:00:00.000 --> 00:00:09.000 is not a cue\n\nintro\n00:00:01.000 --> 00:00:02.000 line:0\n<v Sam>Tom &amp; Jerry</v> <b>run</b>\n\n00:03.000 --> 00:04.000\n<script>alert(1)</script>\n"
	f, err := Parse([]byte(in), "")
	if err != nil {
		t.Fatal(err)
	}
	got := words(t, f)
	if len(got) != 2 || got[0] != "Tom &amp; Jerry <b>run</b>" || got[1] != "alert(1)" || !f.Cues[0].Top || f.Cues[1].Top {
		t.Fatalf("%q %+v", got, f.Cues)
	}
}

func TestAdvancedSubStationAsPlainWords(t *testing.T) {
	in := "[Script Info]\nTitle: x\n[V4+ Styles]\nFormat: Name, Fontname\nStyle: Default,Arial\n[Events]\n" +
		"Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n" +
		"Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,{\\an8\\pos(1,2)}{\\i1}Hello{\\i0}, you\\Nthere\n" +
		"Dialogue: 1,0:00:01.00,0:00:02.00,Default,,0,0,0,,{\\an8\\pos(1,2)}{\\i1}Hello{\\i0}, you\\Nthere\n" +
		"Dialogue: 0,0:00:03.00,0:00:04.00,Default,,0,0,0,,{\\p1}m 0 0 l 100 100{\\p0}\n" +
		"Comment: 0,0:00:05.00,0:00:06.00,Default,,0,0,0,,not shown\n"
	f, err := Parse([]byte(in), "")
	if err != nil {
		t.Fatal(err)
	}
	got := words(t, f)
	if f.Format != "ass" || len(got) != 1 || got[0] != "<i>Hello</i>, you\nthere" {
		t.Fatalf("%s %q", f.Format, got)
	}
}

func TestWhatIsNoSubtitleFile(t *testing.T) {
	for _, in := range []string{"", "just a text file\nwith lines", "\x00\x01\x02", "WEBVTT\n\n", "1\n00:00:02,000 --> 00:00:01,000\nbackwards\n",
		"999:99999999:00,000 --> 999:99999999:01,000\nfar\n"} {
		if _, err := Parse([]byte(in), ""); !errors.Is(err, ErrNone) {
			t.Errorf("%q: %v", in, err)
		}
	}
	if _, err := Parse(make([]byte, MaxFile+1), ""); !errors.Is(err, ErrBig) {
		t.Errorf("too big: %v", err)
	}
	if _, err := Parse([]byte(strings.Repeat("\n", maxLines+2)), ""); !errors.Is(err, ErrBig) {
		t.Errorf("too many lines: %v", err)
	}
}

func TestAHostileFileStaysWithinBounds(t *testing.T) {
	var b strings.Builder
	for i := range maxCues + 50 {
		b.WriteString("00:00:01,000 --> 00:00:02,000\n")
		b.WriteString(strings.Repeat("é", 2000))
		b.WriteString(strings.Repeat("x", i%7) + "\n")
		if b.Len() > MaxFile-5000 {
			break
		}
	}
	// One cue of very many lines holds only its first.
	b.WriteString("00:00:09,000 --> 00:00:10,000\n" + strings.Repeat("a\n", 100))
	f, err := Parse([]byte(b.String()), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Cues) > maxCues {
		t.Fatal("too many cues")
	}
	for _, c := range f.Cues {
		if len(c.Text) > maxText+100 || strings.Count(c.Text, "\n") > 12 {
			t.Fatalf("a cue of %d bytes", len(c.Text))
		}
	}
}

func TestShiftedDocument(t *testing.T) {
	f, err := Parse([]byte(film), "")
	if err != nil {
		t.Fatal(err)
	}
	got := string(Write(f.Cues, -2*time.Second))
	want := "WEBVTT\n\n00:00:00.000 --> 00:00:00.500\n<i>Good evening.</i>\n\n00:00:01.000 --> 00:00:02.000 line:5%\nThe sign\n"
	if got != want {
		t.Fatalf("%q", got)
	}
	if got := string(Write(f.Cues, -10*time.Second)); got != "WEBVTT\n" {
		t.Fatalf("what ended before the film is gone: %q", got)
	}
}

// Files as they were saved before everything was UTF-8, in the pages people used.
func TestOldEncodingsAreFound(t *testing.T) {
	for _, c := range []struct {
		lang, text string
		enc        encoding.Encoding
		name       string
	}{
		{"", "Привет, как дела? Я не знаю, что это такое. Она сказала, что вернётся вечером.", charmap.Windows1251, "windows-1251"},
		{"en", "Привет, как дела? Я не знаю, что это такое. Она сказала, что вернётся вечером.", charmap.Windows1251, "windows-1251"},
		{"ru", "Мы не можем ждать так долго. Позвони мне, когда приедешь домой.", charmap.KOI8R, "koi8-r"},
		{"", "Καλησπέρα σας. Δεν ξέρω τι είναι αυτό, αλλά θα το μάθουμε σύντομα.", charmap.Windows1253, "windows-1253"},
		{"", "שלום לכולם. אני לא יודע מה זה, אבל נגלה בקרוב מאוד.", charmap.Windows1255, "windows-1255"},
		{"ar", "مرحبا بكم. لا أعرف ما هذا، ولكننا سنعرف قريبا في المنزل.", charmap.Windows1256, "windows-1256"},
		{"ja", "こんばんは。それは何ですか。私は知りませんが、すぐに分かるでしょう。", japanese.ShiftJIS, "shift_jis"},
		{"", "こんばんは。それは何ですか。私は知りませんが、すぐに分かるでしょう。", japanese.ShiftJIS, "shift_jis"},
		{"ko", "안녕하세요. 이것이 무엇인지는 모르지만 곧 알게 될 것입니다.", korean.EUCKR, "euc-kr"},
		{"zh", "你们好。我不知道这是什么，但是我们很快就会知道的。他在家里。", simplifiedchinese.GB18030, "gb18030"},
		{"zh", "你們好。我不知道這是什麼，但是我們很快就會知道的。他在家裡。", traditionalchinese.Big5, "big5"},
		{"en", "Voilà une soirée très agréable. Où est-ce qu'on va après ça ?", charmap.Windows1252, "windows-1252"},
		{"", "Schön, daß du da bist. Wir müssen über die Straße gehen.", charmap.Windows1252, "windows-1252"},
		{"pl", "Zażółć gęślą jaźń. Dziękuję, że przyszedłeś.", charmap.Windows1250, "windows-1250"},
		{"", "Zażółć gęślą jaźń. Właśnie się dowiedziałem, że łódź już płynie.", charmap.Windows1250, "windows-1250"},
		{"cs", "Příliš žluťoučký kůň úpěl ďábelské ódy.", charmap.Windows1250, "windows-1250"},
		{"tr", "Iğdır'da şimdi yağmur yağıyor, dışarı çıkmayın.", charmap.Windows1254, "windows-1254"},
		{"en", "Plain words only.", unicode.UTF16(unicode.LittleEndian, unicode.UseBOM), "utf-16le"},
		{"en", "Plain words only.", unicode.UTF16(unicode.BigEndian, unicode.IgnoreBOM), "utf-16be"},
		{"", "Привет, мир.", unicode.UTF8BOM, "utf-8"},
	} {
		raw, err := c.enc.NewEncoder().Bytes([]byte("1\n00:00:01,000 --> 00:00:02,000\n" + c.text + "\n"))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		f, err := Parse(raw, c.lang)
		if err != nil {
			t.Errorf("%s (%q): %v", c.name, c.lang, err)
			continue
		}
		if f.Cues[0].Text != c.text {
			t.Errorf("%s, told %q: read as %s: %q", c.name, c.lang, f.Encoding, f.Cues[0].Text)
		}
	}
}

func FuzzParse(f *testing.F) {
	f.Add([]byte(film), "en")
	f.Add([]byte("WEBVTT\n\n00:01.000 --> 00:02.000\nx"), "")
	f.Add([]byte("[Events]\nDialogue: 0,0:00:01.00,0:00:02.00,D,,0,0,0,,{\\i1}x"), "ru")
	f.Add([]byte{0xff, 0xfe, 0x41, 0x00}, "zh")
	f.Fuzz(func(t *testing.T, data []byte, lang string) {
		got, err := Parse(data, lang)
		if err != nil {
			return
		}
		for _, c := range got.Cues {
			// Nothing but the three tags the house writes may stand as markup.
			s := c.Text
			for _, tag := range []string{"<i>", "</i>", "<b>", "</b>", "<u>", "</u>"} {
				s = strings.ReplaceAll(s, tag, "")
			}
			if strings.Contains(s, "<") && !strings.Contains(s, "<⁠") || strings.Contains(c.Text, "\n\n") || c.End <= c.Start {
				t.Fatalf("%q from %q", c.Text, data)
			}
		}
		Write(got.Cues, -time.Second)
	})
}
