// Package flex decodes the loose JSON of Xtream servers and Dispatcharr:
// numbers as strings, strings as numbers, false for an empty object, null
// anywhere. A field of the wrong type reads as empty; it never fails a row.
package flex

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Options is what every decoder of this loose JSON needs: duplicate names and
// broken UTF-8 are things providers really send.
var Options = json.JoinOptions(
	jsontext.AllowDuplicateNames(true),
	jsontext.AllowInvalidUTF8(true),
)

// scalar reads one value and returns its text when it is a string or a number.
// Objects, arrays, booleans and null are consumed and read as absent.
func scalar(d *jsontext.Decoder) (text string, kind jsontext.Kind, err error) {
	switch kind = d.PeekKind(); kind {
	case '"', '0', 't', 'f':
		tok, err := d.ReadToken()
		if err != nil {
			return "", kind, err
		}
		return tok.String(), kind, nil
	default:
		return "", kind, d.SkipValue()
	}
}

// String accepts a string or a number.
type String string

// UnmarshalJSONFrom implements json.UnmarshalerFrom.
func (s *String) UnmarshalJSONFrom(d *jsontext.Decoder) error {
	text, kind, err := scalar(d)
	if kind != '"' && kind != '0' {
		text = ""
	}
	*s = String(text)
	return err
}

// Float accepts a number or a numeric string. Everything else is 0.
type Float float64

// UnmarshalJSONFrom implements json.UnmarshalerFrom.
func (f *Float) UnmarshalJSONFrom(d *jsontext.Decoder) error {
	text, kind, err := scalar(d)
	*f = 0
	if kind == '"' || kind == '0' {
		if v, perr := strconv.ParseFloat(strings.TrimSpace(text), 64); perr == nil && !math.IsNaN(v) && !math.IsInf(v, 0) {
			*f = Float(v)
		}
	}
	return err
}

// Int accepts a number or a numeric string; fractions are dropped.
type Int int64

// UnmarshalJSONFrom implements json.UnmarshalerFrom.
func (i *Int) UnmarshalJSONFrom(d *jsontext.Decoder) error {
	text, kind, err := scalar(d)
	*i = 0
	if kind == '"' || kind == '0' {
		*i = Int(ParseInt(text))
	}
	return err
}

// ParseInt reads an integer from provider text, 0 when there is none.
func ParseInt(s string) int64 {
	s = strings.TrimSpace(s)
	if v, err := strconv.ParseInt(s, 10, 64); err == nil {
		return v
	}
	if v, err := strconv.ParseFloat(s, 64); err == nil && v > -(1<<53) && v < 1<<53 {
		return int64(v)
	}
	return 0
}

// Bool accepts true, 1, "1", "true" and "yes".
type Bool bool

// UnmarshalJSONFrom implements json.UnmarshalerFrom.
func (b *Bool) UnmarshalJSONFrom(d *jsontext.Decoder) error {
	text, _, err := scalar(d)
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "1", "true", "yes":
		*b = true
	default:
		*b = false
	}
	return err
}

// List accepts an array of strings or numbers, or a single one. Empty and
// non-scalar elements are left out.
type List []string

// UnmarshalJSONFrom implements json.UnmarshalerFrom.
func (l *List) UnmarshalJSONFrom(d *jsontext.Decoder) error {
	*l = nil
	add := func() error {
		var s String
		if err := s.UnmarshalJSONFrom(d); err != nil {
			return err
		}
		if s != "" && len(*l) < maxList {
			*l = append(*l, string(s))
		}
		return nil
	}
	if d.PeekKind() != '[' {
		return add()
	}
	if _, err := d.ReadToken(); err != nil {
		return err
	}
	for k := d.PeekKind(); k != ']' && k != 0; k = d.PeekKind() {
		if err := add(); err != nil {
			return err
		}
	}
	_, err := d.ReadToken()
	return err
}

const maxList = 64

// Object decodes into v when the value is an object and leaves v alone for
// anything else, which is how PHP servers write "nothing": false, [] or "".
type Object[T any] struct {
	V  T
	OK bool
}

// UnmarshalJSONFrom implements json.UnmarshalerFrom.
func (o *Object[T]) UnmarshalJSONFrom(d *jsontext.Decoder) error {
	if d.PeekKind() != '{' {
		return d.SkipValue()
	}
	o.OK = true
	return json.UnmarshalDecode(d, &o.V)
}

// MaxName is how long a name of a provider's is kept, in bytes.
const MaxName = 300

// Clean trims a provider string, drops control characters and cuts it at max
// bytes without splitting a rune. What is left does not hold on to what was cut.
func Clean(s String, max int) string {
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

// mayHoldControl says whether a control character can be in s: one of the lower
// ones, or the first byte of the C1 block. It spares most strings a second pass.
func mayHoldControl(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c < 0x20 || c == 0x7f || c == 0xc2 {
			return true
		}
	}
	return false
}
