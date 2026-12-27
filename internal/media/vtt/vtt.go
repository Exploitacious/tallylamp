// Package vtt turns the text subtitles found in films into WebVTT. Subtitle text
// comes from strangers: only bold, italic and underline survive as markup,
// everything else is escaped.
package vtt

import (
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"
)

// Cue is one line of dialogue on screen.
type Cue struct {
	Start, End time.Duration
	Text       string // WebVTT cue text, already escaped
	Top        bool   // shown at the top of the picture
}

// Write writes cues as one WebVTT segment. The cue times are title times; the
// map ties them to a media timeline that starts at zero.
func Write(w io.Writer, cues []Cue) error {
	var b strings.Builder
	b.WriteString("WEBVTT\nX-TIMESTAMP-MAP=MPEGTS:0,LOCAL:00:00:00.000\n")
	for _, c := range cues {
		b.WriteByte('\n')
		stamp(&b, c.Start)
		b.WriteString(" --> ")
		stamp(&b, c.End)
		if c.Top {
			b.WriteString(" line:5%")
		}
		b.WriteByte('\n')
		b.WriteString(c.Text)
		b.WriteByte('\n')
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// Document is the cues as a WebVTT file of its own, for a player that loads it beside the
// picture: without the map to a stream's timeline.
func Document(cues []Cue) []byte {
	var b strings.Builder
	b.WriteString("WEBVTT\n")
	for _, c := range cues {
		b.WriteByte('\n')
		stamp(&b, c.Start)
		b.WriteString(" --> ")
		stamp(&b, c.End)
		if c.Top {
			b.WriteString(" line:5%")
		}
		b.WriteByte('\n')
		b.WriteString(c.Text)
		b.WriteByte('\n')
	}
	return []byte(b.String())
}

func stamp(b *strings.Builder, d time.Duration) {
	ms := max(d, 0).Milliseconds()
	fmt.Fprintf(b, "%02d:%02d:%02d.%03d", ms/3600000, ms/60000%60, ms/1000%60, ms%1000)
}

// SRT reads the text of one SubRip cue.
func SRT(b []byte) (text string, top bool) {
	s := decode(b)
	s, top = placement(s)
	return markup(s), top
}

// WebVTT reads the text of one WebVTT cue.
func WebVTT(b []byte) string { return markup(unescape(decode(b))) }

var entities = strings.NewReplacer("&lt;", "<", "&gt;", ">", "&amp;", "&", "&nbsp;", "\u00a0", "&lrm;", "\u200e", "&rlm;", "\u200f")

// unescape undoes WebVTT escapes of plain characters. An escaped angle bracket
// that would then read as a tag is kept apart with a word joiner.
func unescape(s string) string {
	return entities.Replace(strings.ReplaceAll(s, "&lt;", "&lt;\u2060"))
}

// ASS reads the text of one Matroska ASS or SSA block: the fields of a Dialogue
// line without its times. Styling, positions and drawings are dropped.
func ASS(b []byte) (text string, top bool) {
	s := decode(b)
	for range 8 { // ReadOrder, Layer, Style, Name, MarginL, MarginR, MarginV, Effect
		_, rest, ok := strings.Cut(s, ",")
		if !ok {
			return "", false
		}
		s = rest
	}
	s, top = placement(s)
	var out strings.Builder
	drawing := false
	var open []byte
	set := func(tag byte, on bool) {
		has := strings.IndexByte(string(open), tag) >= 0
		if on == has {
			return
		}
		if on {
			open = append(open, tag)
			out.WriteString("<" + string(tag) + ">")
			return
		}
		out.WriteString("</" + string(tag) + ">")
		open = []byte(strings.ReplaceAll(string(open), string(tag), ""))
	}
	for len(s) > 0 {
		if s[0] == '{' {
			end := strings.IndexByte(s, '}')
			if end > 0 {
				for _, t := range strings.Split(s[1:end], `\`) {
					switch {
					case t == "i1", t == "b1", t == "u1":
						set(t[0], true)
					case t == "i0", t == "b0", t == "u0":
						set(t[0], false)
					case len(t) > 1 && t[0] == 'p' && t[1] >= '0' && t[1] <= '9':
						drawing = strings.Trim(t[1:], "0") != ""
					}
				}
				s = s[end+1:]
				continue
			}
		}
		if s[0] == '\\' && len(s) > 1 {
			switch s[1] {
			case 'N':
				out.WriteByte('\n')
				s = s[2:]
				continue
			case 'n':
				out.WriteByte(' ')
				s = s[2:]
				continue
			case 'h':
				out.WriteString("\u00a0")
				s = s[2:]
				continue
			}
		}
		_, n := utf8.DecodeRuneInString(s)
		if !drawing {
			if s[0] == '<' { // not markup in this format
				out.WriteString("<\u2060")
			} else {
				out.WriteString(s[:n])
			}
		}
		s = s[n:]
	}
	return markup(out.String()), top
}

// TX3G reads one MP4 timed text sample: a length, the text, then style boxes.
func TX3G(b []byte) string {
	if len(b) < 2 {
		return ""
	}
	n := int(b[0])<<8 | int(b[1])
	b = b[2:min(2+n, len(b))]
	if len(b) >= 2 && (b[0] == 0xFE && b[1] == 0xFF || b[0] == 0xFF && b[1] == 0xFE) {
		return markup(strings.ReplaceAll(utf16(b), "<", "<\u2060"))
	}
	return markup(strings.ReplaceAll(decode(b), "<", "<\u2060"))
}

func utf16(b []byte) string {
	big := b[0] == 0xFE
	var out strings.Builder
	for b = b[2:]; len(b) >= 2; b = b[2:] {
		r := rune(b[1])<<8 | rune(b[0])
		if big {
			r = rune(b[0])<<8 | rune(b[1])
		}
		if r >= 0xD800 && r < 0xE000 {
			r = utf8.RuneError
		}
		out.WriteRune(r)
	}
	return out.String()
}

// decode returns the text as UTF-8. Subtitles that are not UTF-8 are nearly
// always Western European, whose letters Latin-1 has.
func decode(b []byte) string {
	s := string(b)
	if !utf8.ValidString(s) {
		r := make([]rune, len(b))
		for i, c := range b {
			r[i] = rune(c)
		}
		s = string(r)
	}
	s = strings.TrimPrefix(s, "\ufeff")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.Map(func(r rune) rune {
		if r < 0x20 && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, s)
}

// placement takes the ASS position tag that SubRip files borrowed: {\an8} and
// its neighbors sit at the top.
func placement(s string) (string, bool) {
	top := false
	for _, t := range [...]string{`{\an7}`, `{\an8}`, `{\an9}`} {
		top = top || strings.Contains(s, t)
	}
	if !strings.Contains(s, `{\`) {
		return s, false
	}
	return s, top
}

// markup keeps <b>, <i> and <u>, properly nested, drops other tags and ASS
// overrides, and escapes the rest.
func markup(s string) string {
	var out strings.Builder
	var open []byte
	for len(s) > 0 {
		switch s[0] {
		case '{':
			if end := strings.IndexByte(s, '}'); end > 0 && strings.HasPrefix(s, `{\`) {
				s = s[end+1:]
				continue
			}
		case '<':
			end := strings.IndexByte(s, '>')
			if end < 0 || !tagLike(s[1:end]) {
				break
			}
			name := strings.ToLower(strings.TrimSpace(s[1:end]))
			s = s[end+1:]
			switch name {
			case "b", "i", "u":
				if strings.IndexByte(string(open), name[0]) < 0 {
					open = append(open, name[0])
					out.WriteString("<" + name + ">")
				}
			case "/b", "/i", "/u":
				at := strings.IndexByte(string(open), name[1])
				if at < 0 {
					continue
				}
				for i := len(open) - 1; i >= at; i-- {
					out.WriteString("</" + string(open[i]) + ">")
				}
				again := append([]byte{}, open[at+1:]...)
				open = open[:at]
				for _, t := range again {
					open = append(open, t)
					out.WriteString("<" + string(t) + ">")
				}
			}
			continue
		}
		_, n := utf8.DecodeRuneInString(s)
		switch s[0] {
		case '<':
			out.WriteString("&lt;")
		case '>':
			out.WriteString("&gt;")
		case '&':
			out.WriteString("&amp;")
		default:
			out.WriteString(s[:n])
		}
		s = s[n:]
	}
	for i := len(open) - 1; i >= 0; i-- {
		out.WriteString("</" + string(open[i]) + ">")
	}
	return lines(out.String())
}

// tagLike tells "<font color=x>" and "</i>" from "<3" and "a < b".
func tagLike(s string) bool {
	s = strings.TrimPrefix(s, "/")
	if s == "" || strings.ContainsAny(s, "<\n") {
		return false
	}
	c := s[0] | 0x20
	return c >= 'a' && c <= 'z'
}

// lines drops blank lines: one would end the cue.
func lines(s string) string {
	parts := strings.Split(s, "\n")
	kept := parts[:0]
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, "\n")
}
