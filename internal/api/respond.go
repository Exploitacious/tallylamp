package api

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"io"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Exploitacious/tallylamp/internal/auth"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// Handlers return errors; these helpers turn answers and errors into the wire
// shapes.

// encode writes what a screen is sent, and nothing else does: a list with nothing in it is [] and never
// null, so that no app breaks on counting it (the web player did, on a channel without listings). All else is
// written as encoding/json writes it. wire_test.go walks every type an app is sent.
func encode(v any) ([]byte, error) {
	return jsonv2.Marshal(v, json.DefaultOptionsV1(), jsonv2.FormatNilSliceAsNull(false))
}

// Fail is a refusal with a stable code and a sentence a person can act on.
type Fail struct {
	Status  int
	Code    string
	Message string
	Key     string // ErrorBody.Key
}

func (f *Fail) Error() string { return "api: " + f.Code }

func fail(status int, code, message string) *Fail {
	return &Fail{Status: status, Code: code, Message: message}
}

func badRequest(message string) *Fail {
	return fail(http.StatusBadRequest, "bad_request", message)
}

// NotDeleted refuses a deletion that was pressed on another version of the thing than there is now.
func NotDeleted(name string) *Fail {
	return fail(http.StatusConflict, "changed", name+" was changed meanwhile, so it was not deleted.")
}

const (
	maxBody     = 64 << 10
	bodyWait    = 15 * time.Second
	compressMin = 1024
)

const sayUnread = "The app sent something the server couldn't read. Reload and try again."

// ReadJSON decodes one JSON body, bounded in size and time.
func ReadJSON(w http.ResponseWriter, r *http.Request, v any) error { return readJSON(w, r, v, maxBody) }

// ReadUpload is ReadJSON for a request that carries a small file.
func ReadUpload(w http.ResponseWriter, r *http.Request, v any, limit int64) error {
	return readJSON(w, r, v, limit)
}

// MaxMany is the room for a request about every channel of a large provider.
const MaxMany = 4 << 20

// ReadMany is ReadJSON for a request that may name thousands of things.
func ReadMany(w http.ResponseWriter, r *http.Request, v any) error { return readJSON(w, r, v, MaxMany) }

func readJSON(w http.ResponseWriter, r *http.Request, v any, limit int64) error {
	rc := http.NewResponseController(w)
	if err := rc.SetReadDeadline(time.Now().Add(bodyWait)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return err
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	err := dec.Decode(v)
	if err == nil {
		if _, more := dec.Token(); more != io.EOF {
			err = errors.New("more than one value")
		}
	}
	if derr := rc.SetReadDeadline(time.Time{}); derr != nil && !errors.Is(derr, http.ErrNotSupported) {
		return derr
	}
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &tooBig):
		return fail(http.StatusRequestEntityTooLarge, "too_big", "That request is too large.")
	case err != nil:
		return badRequest(sayUnread)
	}
	return nil
}

// WriteJSON answers with v. GET answers carry an ETag and may be a 304.
func WriteJSON(w http.ResponseWriter, r *http.Request, status int, v any) error {
	b, err := encode(v)
	if err != nil {
		return err
	}
	WriteBody(w, r, status, "application/json; charset=utf-8", b)
	return nil
}

// NoContent answers 204.
func NoContent(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

var gzips = sync.Pool{New: func() any {
	// The house network is faster than a better compression.
	z, err := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed)
	if err != nil {
		panic(err) // the level is a constant
	}
	return z
}}

func accepts(r *http.Request, encoding string) bool {
	for _, part := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		name, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		if strings.EqualFold(name, encoding) {
			q, found := strings.CutPrefix(strings.TrimSpace(params), "q=")
			v, err := strconv.ParseFloat(q, 64)
			return !found || (err == nil && v > 0)
		}
	}
	return false
}

// matches reports whether If-None-Match names this entity, in any encoding.
func matches(header, tag string) bool {
	for _, t := range strings.Split(header, ",") {
		t = strings.Trim(strings.TrimPrefix(strings.TrimSpace(t), "W/"), `"`)
		t, _, _ = strings.Cut(t, "-")
		if t == tag {
			return true
		}
	}
	return false
}

func etag(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:12])
}

// WriteSync answers with a copy of the guide and names it by what it says. Somebody who has
// that one already (since, or If-None-Match) gets a 304 instead.
func WriteSync(w http.ResponseWriter, r *http.Request, since string, g *GuideSync) error {
	// The tag is left out of what it is made from: the field here hides the one of GuideSync.
	b, err := encode(struct {
		*GuideSync
		Tag string `json:"tag,omitempty"`
	}{GuideSync: g})
	if err != nil {
		return err
	}
	tag := etag(b)
	if since == tag {
		h := w.Header()
		h.Set("ETag", `"`+tag+`"`)
		h.Set("Cache-Control", "private, no-cache")
		h.Add("Vary", "Accept-Encoding")
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	// b is an object with fields, so this puts the tag in front of them.
	b = append([]byte(`{"tag":"`+tag+`",`), b[1:]...)
	writeBody(w, r, http.StatusOK, "application/json; charset=utf-8", b, tag)
	return nil
}

// WriteBody answers with bytes: compressed when it pays, with an ETag on reads.
func WriteBody(w http.ResponseWriter, r *http.Request, status int, contentType string, body []byte) {
	writeBody(w, r, status, contentType, body, "")
}

// writeBody is WriteBody for an answer that may be named already; "" names it by its bytes.
func writeBody(w http.ResponseWriter, r *http.Request, status int, contentType string, body []byte, tag string) {
	h := w.Header()
	h.Set("Content-Type", contentType)
	h.Add("Vary", "Accept-Encoding")
	compress := len(body) >= compressMin && accepts(r, "gzip")
	if status == http.StatusOK && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
		tag := cmp.Or(tag, etag(body))
		if compress {
			h.Set("ETag", `"`+tag+`-gz"`)
		} else {
			h.Set("ETag", `"`+tag+`"`)
		}
		h.Set("Cache-Control", "private, no-cache")
		if matches(r.Header.Get("If-None-Match"), tag) {
			h.Del("Content-Type")
			w.WriteHeader(http.StatusNotModified)
			return
		}
	} else {
		h.Set("Cache-Control", "no-store")
	}
	if compress {
		var buf bytes.Buffer
		z := gzips.Get().(*gzip.Writer)
		z.Reset(&buf)
		_, werr := z.Write(body)
		cerr := z.Close()
		gzips.Put(z)
		if werr == nil && cerr == nil { // a bytes.Buffer doesn't fail; if it did, send it plain
			h.Set("Content-Encoding", "gzip")
			body = buf.Bytes()
		} else {
			h.Del("ETag")
		}
	}
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body) // the only failure is the browser going away
	}
}

// writeError maps an error to its status and sentence. Anything unexpected is
// logged and answered with a plain 500: internal detail never reaches a browser.
func writeError(w http.ResponseWriter, r *http.Request, log *slog.Logger, route string, err error) {
	var f *Fail
	var a *auth.Error
	switch {
	case errors.As(err, &f):
	case errors.As(err, &a):
		f = fail(a.Status, a.Code, a.Message)
		if a.RetryAfter > 0 {
			w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(a.RetryAfter.Seconds()))))
		}
	case errors.Is(err, store.ErrNotFound):
		f = fail(http.StatusNotFound, "not_found", "This is no longer available.")
	case errors.Is(err, context.Canceled) && r.Context().Err() != nil:
		return // nobody is listening
	case errors.Is(err, context.DeadlineExceeded):
		log.Warn("request timed out", "route", route)
		f = fail(http.StatusServiceUnavailable, "timeout", "The server took too long to answer. Try again.")
	default:
		log.Error("request failed", "route", route, "request", w.Header().Get("X-Request-Id"), "err", err)
		f = fail(http.StatusInternalServerError, "internal", "Something went wrong on the server. Try again.")
	}
	b, merr := encode(Error{Error: ErrorBody{Code: f.Code, Message: f.Message, Key: f.Key}})
	if merr != nil {
		log.Error("encode error answer", "err", merr)
		b = []byte(`{"error":{"code":"internal","message":"Something went wrong on the server."}}`)
	}
	WriteBody(w, r, f.Status, "application/json; charset=utf-8", b)
}
