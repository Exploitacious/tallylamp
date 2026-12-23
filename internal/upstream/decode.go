package upstream

import (
	"bufio"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Exploitacious/tallylamp/internal/flex"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/neterr"
)

// call makes one list or title request and returns the body, which the caller
// closes. Compression is handled by the transport.
func (c *Client) call(ctx context.Context, op, script string, params url.Values) (*stream, error) {
	resp, s, err := c.get(ctx, c.api, op, c.apiURL(script, params), nil,
		deadlines{first: c.cfg.ListFirstByte, idle: c.cfg.ListIdle, total: c.cfg.ListTotal})
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		s.Close()
		return nil, statusError(op, resp.StatusCode, false)
	}
	return s, nil
}

// Limits on a list and on a guide, unpacked: a few kilobytes can unpack to gigabytes. The
// largest lists seen would be 1.5 GB if they were ten times what they are, the largest
// guide is 550 MB, and the longest row is 11 KB.
const (
	maxBody       = 3 << 30
	maxRow        = 1 << 20
	maxCategories = 100_000
)

// capped is a body that ends in an error when all of it, or one row, is larger than any
// provider's. The decoder holds on to a row until it is whole.
type capped struct {
	r        io.Reader
	op       string
	all, row int64 // bytes that may still come
}

func (c *capped) Read(p []byte) (int, error) {
	left := min(c.all, c.row)
	if left <= 0 {
		return 0, tooLarge(c.op)
	}
	n, err := c.r.Read(p[:min(int64(len(p)), left)])
	c.all -= int64(n)
	c.row -= int64(n)
	return n, err
}

func tooLarge(op string) error {
	return &neterr.Error{Op: op, Why: "larger than any provider's", Kind: model.ErrTooLarge}
}

// reader wraps a body for the decoder, dropping a byte order mark.
func reader(r io.Reader) *bufio.Reader {
	br := bufio.NewReaderSize(r, 64<<10)
	if b, err := br.Peek(3); err == nil && string(b) == "\xef\xbb\xbf" {
		_, _ = br.Discard(3) // cannot fail after the Peek
	}
	return br
}

// decodeError reports a broken answer without quoting any of it.
func decodeError(op string, d *jsontext.Decoder, err error) error {
	var e *neterr.Error
	switch {
	case errors.As(err, &e):
		return e // the body already said why, in safe words
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return neterr.New(op, model.ErrUnavailable, io.ErrUnexpectedEOF)
	}
	return &neterr.Error{Op: op, Why: "bad JSON at byte " + strconv.FormatInt(d.InputOffset(), 10), Kind: model.ErrUnavailable}
}

type refusal struct {
	Auth *flex.Bool `json:"auth"`
}

// streamRows decodes a list one row at a time. Servers send an array, an object
// keyed by position, or false, null or {} for nothing. An empty body is a
// failure: nothing was said, which is not the same as an empty list.
//
// row's own errors are returned as they are.
func streamRows[T any](ctx context.Context, body io.Reader, op string, row func(*T) error) error {
	limit := &capped{r: body, op: op, all: maxBody, row: maxRow}
	d := jsontext.NewDecoder(reader(limit), flex.Options)
	decode := func() error {
		limit.row = maxRow
		if d.PeekKind() != '{' {
			if err := d.SkipValue(); err != nil {
				return decodeError(op, d, err)
			}
			return nil
		}
		var v T
		if err := json.UnmarshalDecode(d, &v); err != nil {
			return decodeError(op, d, err)
		}
		if err := alive(ctx, op); err != nil {
			return err
		}
		return row(&v)
	}
	open := d.PeekKind()
	switch open {
	case '[', '{':
	case 'n', 'f':
		if err := d.SkipValue(); err != nil {
			return decodeError(op, d, err)
		}
		return nil
	case 0:
		_, err := d.ReadToken()
		return decodeError(op, d, err)
	default:
		return &neterr.Error{Op: op, Why: "the answer is not a list", Kind: model.ErrUnavailable}
	}
	if _, err := d.ReadToken(); err != nil {
		return decodeError(op, d, err)
	}
	for k := d.PeekKind(); k != ']' && k != '}' && k != 0; k = d.PeekKind() {
		if open == '{' {
			name, err := d.ReadToken()
			if err != nil {
				return decodeError(op, d, err)
			}
			switch name.String() {
			case "user_info":
				var r flex.Object[refusal]
				if err := json.UnmarshalDecode(d, &r); err != nil {
					return decodeError(op, d, err)
				}
				if r.V.Auth != nil && !bool(*r.V.Auth) {
					return &neterr.Error{Op: op, Why: "sign-in refused", Kind: model.ErrDenied}
				}
				return &neterr.Error{Op: op, Why: "an account answer instead of a list", Kind: model.ErrUnavailable}
			case "error", "message":
				return &neterr.Error{Op: op, Why: "an error answer instead of a list", Kind: model.ErrUnavailable}
			}
		}
		if err := decode(); err != nil {
			return err
		}
	}
	// The closing bracket proves the list was not cut off.
	if _, err := d.ReadToken(); err != nil {
		return decodeError(op, d, err)
	}
	return nil
}

// decodeObject reads a whole answer that must be an object. Anything else, "[]"
// most often, is how a server says it has no such title.
func decodeObject(body io.Reader, op string, out any) error {
	d := jsontext.NewDecoder(reader(io.LimitReader(body, maxObject)), flex.Options)
	switch d.PeekKind() {
	case '{':
	case 0:
		_, err := d.ReadToken()
		return decodeError(op, d, err)
	default:
		return &neterr.Error{Op: op, Why: "no such title", Kind: model.ErrGone}
	}
	if err := json.UnmarshalDecode(d, out); err != nil {
		return decodeError(op, d, err)
	}
	return nil
}

const maxObject = 32 << 20

// Field limits. Provider text is shown as text; these keep one bad row from
// taking the memory of a thousand good ones.
const (
	maxName = 300
	maxURL  = 2048
	maxLine = 1000
	maxPlot = 4000
)

// clean trims a provider string, drops control characters and cuts it at max
// bytes without splitting a rune. What is left does not hold on to what was cut.
func clean(s flex.String, max int) string {
	out := strings.TrimSpace(string(s))
	if mayHoldControl(out) {
		out = strings.TrimSpace(strings.Map(func(r rune) rune {
			switch {
			case r == '\n' || r == '\t' || r == '\r':
				return ' '
			case unicode.IsControl(r):
				return -1
			}
			return r
		}, out))
	}
	if len(out) > max {
		cut := max
		for cut > 0 && !utf8.RuneStart(out[cut]) {
			cut--
		}
		out = out[:cut]
	}
	if len(out) < len(s) {
		out = strings.Clone(out)
	}
	return out
}

// mayHoldControl is the quick look that spares almost every string the slow
// pass: C0 and DEL are one byte, C1 begins with 0xc2.
func mayHoldControl(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c < 0x20 || c == 0x7f || c == 0xc2 {
			return true
		}
	}
	return false
}

// first returns the first non-empty value after cleaning.
func first(max int, values ...flex.String) string {
	for _, v := range values {
		if s := clean(v, max); s != "" {
			return s
		}
	}
	return ""
}
