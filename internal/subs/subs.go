// Package subs reads subtitle files somebody brought: SubRip, WebVTT and Advanced SubStation, in
// whatever encoding they were saved. A file comes from a stranger, so it is bounded in size, in how
// many lines it may hold and how long each may be, and only bold, italic and underline survive as
// markup (internal/media/vtt).
package subs

import (
	"cmp"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Exploitacious/tallylamp/internal/media/vtt"
)

const (
	// MaxFile is the largest file that is read. A film's subtitles are about 100 KB; a styled
	// ASS with songs a few times that.
	MaxFile  = 5 << 20
	maxCues  = 20_000
	maxText  = 1000 // bytes of one cue's words; no screen holds more
	maxLines = 400_000
	maxTime  = 100 * time.Hour
)

var (
	// ErrNone is a file with no subtitles in it, or one of another kind.
	ErrNone = errors.New("subs: no subtitles in the file")
	// ErrBig is a file past the limit.
	ErrBig = errors.New("subs: the file is too large")
)

// File is what a subtitle file held.
type File struct {
	Format   string // "srt", "vtt", "ass"
	Encoding string // as it was read: "utf-8", "windows-1251", ...
	Cues     []vtt.Cue
}

// Parse reads a subtitle file. lang is the language somebody says it is in, two letters or empty;
// it helps to tell old encodings apart.
func Parse(data []byte, lang string) (File, error) {
	if len(data) > MaxFile {
		return File{}, ErrBig
	}
	text, enc := Decode(data, lang)
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	text = strings.TrimPrefix(text, "\ufeff")
	lines := strings.SplitN(text, "\n", maxLines+1)
	if len(lines) > maxLines {
		return File{}, ErrBig
	}
	out := File{Encoding: enc}
	head := strings.TrimSpace(lines[0])
	switch {
	case strings.HasPrefix(head, "WEBVTT"):
		out.Format, out.Cues = "vtt", webvtt(lines)
	case isASS(lines):
		out.Format, out.Cues = "ass", ass(lines)
	default:
		out.Format, out.Cues = "srt", srt(lines)
	}
	if len(out.Cues) == 0 {
		return File{}, ErrNone
	}
	slices.SortStableFunc(out.Cues, func(a, b vtt.Cue) int { return cmp.Compare(a.Start, b.Start) })
	// Styled files draw one line several times over, one layer for each effect.
	out.Cues = slices.CompactFunc(out.Cues, func(a, b vtt.Cue) bool { return a.Start == b.Start && a.End == b.End && a.Text == b.Text })
	return out, nil
}

// add takes one cue that makes sense.
func add(cues []vtt.Cue, start, end time.Duration, text string, top bool) []vtt.Cue {
	if text == "" || end <= start || start < 0 || end > maxTime || len(cues) >= maxCues {
		return cues
	}
	return append(cues, vtt.Cue{Start: start, End: end, Text: text, Top: top})
}

// cut keeps the words of one cue within bounds, whole letters and whole lines of markup.
func cut(s string) string {
	if len(s) <= maxText {
		return s
	}
	n := maxText
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// ---- SubRip ----

func srt(lines []string) []vtt.Cue {
	var at []int
	var times [][2]time.Duration
	for i, l := range lines {
		if from, to, _, ok := timing(l); ok {
			at, times = append(at, i), append(times, [2]time.Duration{from, to})
			if len(at) >= maxCues {
				break
			}
		}
	}
	var out []vtt.Cue
	for k, i := range at {
		end := len(lines)
		if k+1 < len(at) {
			end = at[k+1]
		}
		words := lines[i+1 : end]
		words = trimBlank(words)
		// The number of the next cue stands before its time.
		if k+1 < len(at) && len(words) > 0 && number(words[len(words)-1]) {
			words = trimBlank(words[:len(words)-1])
		}
		text, top := vtt.SRT([]byte(cut(strings.Join(bounded(words), "\n"))))
		out = add(out, times[k][0], times[k][1], text, top)
	}
	return out
}

// bounded keeps the first lines of a cue: a file without times after its first one would
// otherwise put all of itself into that one.
func bounded(lines []string) []string { return lines[:min(len(lines), 12)] }

func trimBlank(l []string) []string {
	for len(l) > 0 && strings.TrimSpace(l[len(l)-1]) == "" {
		l = l[:len(l)-1]
	}
	return l
}

func number(s string) bool {
	s = strings.TrimSpace(s)
	_, err := strconv.ParseUint(s, 10, 32)
	return err == nil
}

// timing reads "00:01:02,345 --> 00:01:04,000", with whatever stands behind the second time.
func timing(line string) (from, to time.Duration, rest string, ok bool) {
	if len(line) > 200 {
		return 0, 0, "", false
	}
	a, b, found := strings.Cut(line, "-->")
	if !found {
		return 0, 0, "", false
	}
	b = strings.TrimSpace(b)
	if i := strings.IndexAny(b, " \t"); i >= 0 {
		b, rest = b[:i], b[i+1:]
	}
	from, ok1 := clock(strings.TrimSpace(a))
	to, ok2 := clock(b)
	return from, to, rest, ok1 && ok2
}

// clock reads [h:]m:s with a fraction after a comma or a point.
func clock(s string) (time.Duration, bool) {
	parts := strings.Split(s, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, false
	}
	secs := parts[len(parts)-1]
	frac := ""
	if i := strings.IndexAny(secs, ".,"); i >= 0 {
		secs, frac = secs[:i], secs[i+1:]
	}
	var d time.Duration
	for _, p := range append(parts[:len(parts)-1:len(parts)-1], secs) {
		n, err := strconv.ParseUint(p, 10, 16)
		if err != nil {
			return 0, false
		}
		d = d*60 + time.Duration(n)*time.Second
	}
	if frac != "" {
		if len(frac) > 9 {
			return 0, false
		}
		n, err := strconv.ParseUint(frac, 10, 32)
		if err != nil {
			return 0, false
		}
		scale := time.Second
		for range frac {
			scale /= 10
		}
		d += time.Duration(n) * scale
	}
	return d, true
}

// ---- WebVTT ----

func webvtt(lines []string) []vtt.Cue {
	var out []vtt.Cue
	for i := 0; i < len(lines); {
		// One block: up to the next empty line.
		j := i
		for j < len(lines) && strings.TrimSpace(lines[j]) != "" {
			j++
		}
		block := lines[i:j]
		i = j + 1
		if len(block) == 0 || strings.HasPrefix(block[0], "NOTE") || strings.HasPrefix(block[0], "STYLE") || strings.HasPrefix(block[0], "REGION") {
			continue
		}
		for k := 0; k < min(len(block), 3); k++ {
			from, to, settings, ok := timing(block[k])
			if !ok {
				continue
			}
			out = add(out, from, to, vtt.WebVTT([]byte(cut(strings.Join(bounded(block[k+1:]), "\n")))), high(settings))
			break
		}
	}
	return out
}

// high reads a cue's setting "line:": the upper part of the picture.
func high(settings string) bool {
	for _, s := range strings.Fields(settings) {
		v, ok := strings.CutPrefix(s, "line:")
		if !ok {
			continue
		}
		v, _, _ = strings.Cut(v, ",")
		p, percent := strings.CutSuffix(v, "%")
		n, err := strconv.ParseFloat(p, 64)
		return err == nil && n >= 0 && (percent && n < 45 || !percent && n < 8)
	}
	return false
}

// ---- Advanced SubStation ----

func isASS(lines []string) bool {
	for _, l := range lines[:min(len(lines), 2000)] {
		if l = strings.TrimSpace(l); strings.EqualFold(l, "[Script Info]") || strings.EqualFold(l, "[Events]") || strings.HasPrefix(l, "Dialogue:") {
			return true
		}
	}
	return false
}

// ass reads the events of an Advanced SubStation file as plain words: the styles stay behind.
func ass(lines []string) []vtt.Cue {
	// The usual order, unless the file says another one.
	start, end, text, fields := 1, 2, 9, 10
	var out []vtt.Cue
	events := false
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "[") {
			events = strings.EqualFold(l, "[Events]")
			continue
		}
		if f, ok := strings.CutPrefix(l, "Format:"); ok && events && len(f) < 500 {
			names := strings.Split(f, ",")
			s, e, t := -1, -1, -1
			for i, n := range names {
				switch strings.ToLower(strings.TrimSpace(n)) {
				case "start":
					s = i
				case "end":
					e = i
				case "text":
					t = i
				}
			}
			if s >= 0 && e >= 0 && t == len(names)-1 {
				start, end, text, fields = s, e, t, len(names)
			}
			continue
		}
		d, ok := strings.CutPrefix(l, "Dialogue:")
		if !ok {
			continue
		}
		p := strings.SplitN(d, ",", fields)
		if len(p) != fields {
			continue
		}
		from, ok1 := clock(strings.TrimSpace(p[start]))
		to, ok2 := clock(strings.TrimSpace(p[end]))
		if !ok1 || !ok2 {
			continue
		}
		// As a block in a Matroska file has it, which is what vtt.ASS reads.
		words, top := vtt.ASS([]byte("0,0,,,0,0,0,," + cut(p[text])))
		out = add(out, from, to, words, top)
		if len(out) >= maxCues {
			break
		}
	}
	return out
}

// Write is the WebVTT of some cues, shown later by shift (or sooner, when it is negative).
func Write(cues []vtt.Cue, shift time.Duration) []byte {
	if shift == 0 {
		return vtt.Document(cues)
	}
	moved := make([]vtt.Cue, 0, len(cues))
	for _, c := range cues {
		c.Start, c.End = max(c.Start+shift, 0), c.End+shift
		if c.End > 0 {
			moved = append(moved, c)
		}
	}
	return vtt.Document(moved)
}
