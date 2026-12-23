package vtt

import (
	"strings"
	"testing"
	"time"
)

func TestText(t *testing.T) {
	srt := func(s string) string { x, _ := SRT([]byte(s)); return x }
	ass := func(s string) string { x, _ := ASS([]byte("3,0,Default,,0,0,0,," + s)); return x }
	for _, c := range []struct{ name, got, want string }{
		{"plain", srt("Hello"), "Hello"},
		{"lines", srt("One\r\n\r\nTwo\r\n"), "One\nTwo"},
		{"italic", srt("<i>Ship's log</i>"), "<i>Ship's log</i>"},
		{"upper case", srt("<I>Loud</I>"), "<i>Loud</i>"},
		{"unclosed", srt("<i>Never ends"), "<i>Never ends</i>"},
		{"crossed", srt("<b>a<i>b</b>c</i>"), "<b>a<i>b</i></b><i>c</i>"},
		{"font", srt(`<font color="#ff0">Gold</font>`), "Gold"},
		{"script", srt(`<script>x()</script><img src=x onerror=y>`), "x()"},
		{"a heart", srt("I <3 you & me > all"), "I &lt;3 you &amp; me &gt; all"},
		{"an arrow", srt("00:01 --> 00:02"), "00:01 --&gt; 00:02"},
		{"Latin-1", srt("Ma\xF1ana"), "Mañana"},
		{"byte order mark", srt("\xEF\xBB\xBFHi"), "Hi"},
		{"override", srt(`{\an2}Low`), "Low"},
		{"a brace", srt("{laughs}"), "{laughs}"},
		{"styled", ass(`{\i1\fs20}Dream{\i0}, she said\NYes`), "<i>Dream</i>, she said\nYes"},
		{"commas", ass("a, b, c"), "a, b, c"},
		{"hard space", ass(`a\hb\nc`), "a\u00a0b c"},
		{"drawing", ass(`{\p1}m 0 0 l 5 5{\p0}`), ""},
		{"angle", ass("a <b> c"), "a &lt;\u2060b&gt; c"},
		{"short", func() string { x, _ := ASS([]byte("1,2")); return x }(), ""},
		{"WebVTT", WebVTT([]byte("<v Ann>&lt;Hi&gt; &amp; <i>bye</i>")), "&lt;\u2060Hi&gt; &amp; <i>bye</i>"},
		{"MP4 text", TX3G([]byte("\x00\x05Hello\x00\x00\x00\x0Cstyl")), "Hello"},
		{"MP4 text, UTF-16", TX3G([]byte{0, 6, 0xFE, 0xFF, 0, 'O', 0, 'K'}), "OK"},
		{"MP4 text, short", TX3G([]byte{0, 200, 'a'}), "a"},
	} {
		if c.got != c.want {
			t.Errorf("%s: %q, want %q", c.name, c.got, c.want)
		}
	}
	if _, top := SRT([]byte(`{\an8}Sign`)); !top {
		t.Error("a line for the top of the picture went to the bottom")
	}
}

func TestWrite(t *testing.T) {
	var b strings.Builder
	err := Write(&b, []Cue{{Start: 3723004 * time.Millisecond, End: 101 * time.Hour, Text: "x", Top: true}})
	want := "WEBVTT\nX-TIMESTAMP-MAP=MPEGTS:0,LOCAL:00:00:00.000\n\n01:02:03.004 --> 101:00:00.000 line:5%\nx\n"
	if err != nil || b.String() != want {
		t.Errorf("%q %v", b.String(), err)
	}
}
