package guide

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strconv"
	"unicode/utf8"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// A tokenizer for the little of XML that XMLTV uses. encoding/xml allocates
// for every name, attribute and text run, which on a 39 MB guide is most of
// the time budget; this one hands out slices of its own buffer.

type tokenKind uint8

const (
	tokEOF tokenKind = iota
	tokText
	tokCDATA
	tokStart
	tokEnd
)

// token slices are valid until the next call to next.
type token struct {
	kind  tokenKind
	name  []byte
	attrs []byte // raw attribute list of a start tag
	data  []byte // text or CDATA, entities not yet decoded
	empty bool   // <name/>
}

type scanner struct {
	r        io.Reader
	buf      []byte
	pos, end int
	read     int64 // bytes taken from r, for error positions
	err      error // first error from r, io.EOF included
	latin1   bool  // the prolog declared a one byte encoding
}

const (
	bufStart = 64 << 10
	maxToken = 1 << 20
)

var errTooLarge = fmt.Errorf("an element is too large: %w", model.ErrTooLarge)

func newScanner(r io.Reader) *scanner {
	return &scanner{r: r, buf: make([]byte, bufStart)}
}

// fill makes room and reads once more. It returns false when nothing more can
// come, with s.err saying why.
func (s *scanner) fill() bool {
	if s.err != nil {
		return false
	}
	if s.pos > 0 {
		s.end = copy(s.buf, s.buf[s.pos:s.end])
		s.pos = 0
	}
	if s.end == len(s.buf) {
		if len(s.buf) >= maxToken {
			s.err = errTooLarge
			return false
		}
		s.buf = append(s.buf, make([]byte, len(s.buf))...)
	}
	for range 100 {
		n, err := s.r.Read(s.buf[s.end:])
		s.end += n
		s.read += int64(n)
		if err != nil {
			s.err = err
		}
		if n > 0 || err != nil {
			return n > 0
		}
	}
	s.err = io.ErrNoProgress
	return false
}

// need makes at least n bytes available from pos.
func (s *scanner) need(n int) bool {
	for s.end-s.pos < n {
		if !s.fill() {
			return false
		}
	}
	return true
}

// until returns the offset from pos of delim, looking from offset from.
func (s *scanner) until(delim string, from int) (int, bool) {
	for {
		if i := bytes.Index(s.buf[s.pos+from:s.end], []byte(delim)); i >= 0 {
			return from + i, true
		}
		// Keep the tail: delim may straddle two reads.
		from = max(from, s.end-s.pos-len(delim)+1)
		if !s.fill() {
			return 0, false
		}
	}
}

// skipPast drops everything up to and including delim without keeping any of it.
func (s *scanner) skipPast(delim string) error {
	for {
		if i := bytes.Index(s.buf[s.pos:s.end], []byte(delim)); i >= 0 {
			s.pos += i + len(delim)
			return nil
		}
		s.pos = max(s.pos, s.end-len(delim)+1) // delim may straddle two reads
		if !s.fill() {
			return s.broken()
		}
	}
}

// broken is the error for markup that the input ended inside.
func (s *scanner) broken() error {
	if s.err == nil || errors.Is(s.err, io.EOF) {
		return io.ErrUnexpectedEOF
	}
	return s.err
}

func (s *scanner) next(t *token) error {
	for {
		*t = token{}
		if !s.need(1) {
			if errors.Is(s.err, io.EOF) {
				return nil // kind is tokEOF
			}
			return s.err
		}
		if s.buf[s.pos] != '<' {
			return s.text(t)
		}
		if !s.need(2) {
			return s.broken()
		}
		switch s.buf[s.pos+1] {
		case '!':
			switch {
			case s.need(4) && string(s.buf[s.pos:s.pos+4]) == "<!--":
				i, ok := s.until("-->", 4)
				if !ok {
					return s.broken()
				}
				s.pos += i + 3
			case s.need(9) && string(s.buf[s.pos:s.pos+9]) == "<![CDATA[":
				i, ok := s.until("]]>", 9)
				if !ok {
					return s.broken()
				}
				t.kind, t.data = tokCDATA, s.buf[s.pos+9:s.pos+i]
				s.pos += i + 3
				return nil
			default: // DOCTYPE and friends
				if err := s.declaration(); err != nil {
					return err
				}
			}
		case '?':
			i, ok := s.until("?>", 2)
			if !ok {
				return s.broken()
			}
			s.prolog(s.buf[s.pos+2 : s.pos+i])
			s.pos += i + 2
		case '/':
			i, ok := s.until(">", 2)
			if !ok {
				return s.broken()
			}
			t.kind, t.name = tokEnd, bytes.TrimSpace(s.buf[s.pos+2:s.pos+i])
			s.pos += i + 1
			return nil
		default:
			return s.start(t)
		}
	}
}

func (s *scanner) text(t *token) error {
	from := 0
	for {
		if i := bytes.IndexByte(s.buf[s.pos+from:s.end], '<'); i >= 0 {
			t.kind, t.data = tokText, s.buf[s.pos:s.pos+from+i]
			s.pos += from + i
			return nil
		}
		from = s.end - s.pos
		if !s.fill() {
			if !errors.Is(s.err, io.EOF) {
				return s.err
			}
			t.kind, t.data = tokText, s.buf[s.pos:s.end]
			s.pos = s.end
			return nil
		}
	}
}

// start reads a start tag; a '>' inside a quoted attribute does not end it.
func (s *scanner) start(t *token) error {
	var quote byte
	i := 1
	for ; ; i++ {
		if s.pos+i >= s.end && !s.fill() {
			return s.broken()
		}
		c := s.buf[s.pos+i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
			continue
		case c == '"' || c == '\'':
			quote = c
			continue
		case c != '>':
			continue
		}
		break
	}
	tag := s.buf[s.pos+1 : s.pos+i]
	s.pos += i + 1
	if n := len(tag); n > 0 && tag[n-1] == '/' {
		t.empty, tag = true, tag[:n-1]
	}
	cut := bytes.IndexAny(tag, " \t\r\n")
	if cut < 0 {
		cut = len(tag)
	}
	t.kind, t.name, t.attrs = tokStart, tag[:cut], tag[cut:]
	return nil
}

// declaration skips <!DOCTYPE ...>, internal subset included.
func (s *scanner) declaration() error {
	depth := 0
	for i := 2; ; i++ {
		if s.pos+i >= s.end && !s.fill() {
			return s.broken()
		}
		switch s.buf[s.pos+i] {
		case '[':
			depth++
		case ']':
			depth--
		case '>':
			if depth <= 0 {
				s.pos += i + 1
				return nil
			}
		}
	}
}

func (s *scanner) prolog(p []byte) {
	if !bytes.HasPrefix(p, []byte("xml")) {
		return
	}
	enc := bytes.ToLower(attr(p[3:], "encoding"))
	s.latin1 = bytes.HasPrefix(enc, []byte("iso-8859")) || bytes.HasPrefix(enc, []byte("windows-125"))
}

// attr returns the raw value of an attribute, nil when absent.
func attr(list []byte, name string) []byte {
	for {
		list = bytes.TrimLeft(list, " \t\r\n")
		eq := bytes.IndexByte(list, '=')
		if eq < 0 {
			return nil
		}
		key := bytes.TrimSpace(list[:eq])
		rest := bytes.TrimLeft(list[eq+1:], " \t\r\n")
		if len(rest) == 0 || (rest[0] != '"' && rest[0] != '\'') {
			return nil
		}
		close := bytes.IndexByte(rest[1:], rest[0])
		if close < 0 {
			return nil
		}
		if string(key) == name {
			return rest[1 : 1+close]
		}
		list = rest[close+2:]
	}
}

// appendText appends src with its entities decoded and as valid UTF-8.
func (s *scanner) appendText(dst, src []byte, cdata bool) []byte {
	for len(src) > 0 {
		amp := -1
		if !cdata {
			amp = bytes.IndexByte(src, '&')
		}
		if amp < 0 {
			return s.appendRaw(dst, src)
		}
		dst = s.appendRaw(dst, src[:amp])
		src = src[amp:]
		semi := bytes.IndexByte(src[:min(len(src), 12)], ';')
		if semi < 0 {
			dst, src = append(dst, '&'), src[1:]
			continue
		}
		if r, ok := entity(src[1:semi]); ok {
			dst, src = utf8.AppendRune(dst, r), src[semi+1:]
		} else {
			dst, src = append(dst, '&'), src[1:]
		}
	}
	return dst
}

func (s *scanner) appendRaw(dst, src []byte) []byte {
	switch {
	case s.latin1:
		for _, b := range src {
			dst = utf8.AppendRune(dst, rune(b))
		}
		return dst
	case utf8.Valid(src):
		return append(dst, src...)
	default:
		return append(dst, bytes.ToValidUTF8(src, []byte("\uFFFD"))...)
	}
}

func entity(name []byte) (rune, bool) {
	switch string(name) {
	case "amp":
		return '&', true
	case "lt":
		return '<', true
	case "gt":
		return '>', true
	case "quot":
		return '"', true
	case "apos":
		return '\'', true
	}
	if len(name) < 2 || name[0] != '#' {
		return 0, false
	}
	digits, base := name[1:], 10
	if digits[0] == 'x' || digits[0] == 'X' {
		digits, base = digits[1:], 16
	}
	n, err := strconv.ParseUint(string(digits), base, 32)
	if err != nil || n == 0 || !utf8.ValidRune(rune(n)) {
		return 0, false
	}
	return rune(n), true
}
