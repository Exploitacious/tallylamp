package upstream

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/neterr"
	"github.com/Exploitacious/tallylamp/internal/netguard"
)

var (
	errFirstByte = errors.New("no answer in time")
	errIdle      = errors.New("the stream went quiet")
	errSlow      = errors.New("the answer took too long")
)

// stream is a response body with its deadlines: one timer for the first byte,
// one for each later Read. Time the caller spends between reads is not counted,
// so a slow consumer is not an error. Close may be called during a Read.
type stream struct {
	op     string
	parent context.Context
	ctx    context.Context
	cancel context.CancelCauseFunc

	firstByte *time.Timer
	quiet     *time.Timer // runs only while a Read is waiting
	total     *time.Timer // may be nil
	idle      time.Duration

	rc    io.ReadCloser
	conn  atomic.Pointer[net.Conn] // media only: closed by hand so Close is immediate
	left  int64                    // bytes still promised, -1 when unknown
	got   bool
	err   error // sticky
	close sync.Once
}

type deadlines struct{ first, idle, total time.Duration }

// get sends one GET and returns the response with its body wrapped. Any status
// is returned; the caller judges it and must Close the stream.
func (c *Client) get(ctx context.Context, hc *http.Client, op, target string, header http.Header, d deadlines) (*http.Response, *stream, error) {
	s := &stream{op: op, parent: ctx, idle: d.idle, left: -1}
	rctx, cancel := context.WithCancelCause(ctx)
	s.ctx, s.cancel = rctx, cancel
	if hc == c.media {
		rctx = httptrace.WithClientTrace(rctx, &httptrace.ClientTrace{
			GotConn: func(i httptrace.GotConnInfo) { s.conn.Store(&i.Conn) },
		})
	}
	req, err := http.NewRequestWithContext(rctx, http.MethodGet, target, nil)
	if err != nil {
		cancel(nil)
		return nil, nil, &neterr.Error{Op: op, Why: "bad address", Kind: model.ErrUnavailable}
	}
	for k, v := range header {
		req.Header[k] = v
	}
	req.Header.Set("User-Agent", c.cfg.UserAgent)

	s.quiet = time.AfterFunc(time.Hour, func() { cancel(errIdle) })
	s.quiet.Stop()
	s.firstByte = time.AfterFunc(d.first, func() { cancel(errFirstByte) })
	if d.total > 0 {
		s.total = time.AfterFunc(d.total, func() { cancel(errSlow) })
	}
	resp, err := hc.Do(req)
	if err != nil {
		err = s.fail(err)
		s.Close()
		return nil, nil, err
	}
	s.rc = resp.Body
	if resp.ContentLength >= 0 {
		s.left = resp.ContentLength
	}
	return resp, s, nil
}

// fail names why a request or read stopped, without the address.
func (s *stream) fail(err error) error {
	if perr := s.parent.Err(); perr != nil {
		return ctxError(s.op, perr)
	}
	cause := context.Cause(s.ctx)
	for _, known := range []error{errFirstByte, errIdle, errSlow} {
		if errors.Is(cause, known) {
			return &neterr.Error{Op: s.op, Why: known.Error(), Kind: model.ErrUnavailable}
		}
	}
	if errors.Is(err, netguard.ErrPrivate) || errors.Is(err, errRedirectHome) {
		return &neterr.Error{Op: s.op, Why: "it leads into the house, where nobody said it would", Kind: model.ErrUnavailable, Cause: netguard.ErrPrivate}
	}
	for _, known := range []error{errRedirectLoop, errRedirectScheme} {
		if errors.Is(err, known) {
			return &neterr.Error{Op: s.op, Why: known.Error(), Kind: model.ErrUnavailable}
		}
	}
	return neterr.New(s.op, model.ErrUnavailable, err)
}

func ctxError(op string, err error) error {
	return neterr.New(op, model.ErrUnavailable, err)
}

// Read implements io.Reader. A clean end is io.EOF; a body that ends before
// its promised length, before any byte, or with a silence is an error.
func (s *stream) Read(p []byte) (int, error) {
	if s.err != nil {
		return 0, s.err
	}
	if len(p) == 0 {
		return 0, nil
	}
	if s.left == 0 {
		s.err = io.EOF
		if !s.got {
			s.err = &neterr.Error{Op: s.op, Why: "ended before any data", Kind: model.ErrUnavailable}
		}
		return 0, s.err
	}
	if s.left > 0 && int64(len(p)) > s.left {
		p = p[:s.left]
	}
	if s.got {
		s.quiet.Reset(s.idle)
	}
	n, err := s.rc.Read(p)
	s.quiet.Stop()
	if n > 0 {
		s.firstByte.Stop()
		s.got = true
		if s.left > 0 {
			s.left -= int64(n)
		}
	}
	switch {
	case err == nil:
		return n, nil
	case errors.Is(err, io.EOF) && context.Cause(s.ctx) == nil:
		switch {
		case s.left > 0:
			s.err = neterr.New(s.op, model.ErrUnavailable, io.ErrUnexpectedEOF)
		case !s.got:
			s.err = &neterr.Error{Op: s.op, Why: "ended before any data", Kind: model.ErrUnavailable}
		default:
			s.err = io.EOF
		}
	default:
		s.err = s.fail(err)
	}
	return n, s.err
}

// Close stops the request. For media the connection is closed before Close
// returns, so the next open cannot overlap it.
func (s *stream) Close() error {
	s.close.Do(func() {
		s.firstByte.Stop()
		s.quiet.Stop()
		if s.total != nil {
			s.total.Stop()
		}
		s.cancel(nil)
		// Errors from here on say only that the thing is being torn down.
		if conn := s.conn.Load(); conn != nil {
			_ = (*conn).Close()
		}
		if s.rc != nil {
			_ = s.rc.Close()
		}
	})
	return nil
}

// statusError maps a refusal. For media, 503 and 429 mean the line is taken;
// for everything else they mean the server is not answering.
func statusError(op string, status int, media bool) error {
	e := &neterr.Error{Op: op, Status: status, Why: http.StatusText(status)}
	switch {
	case media && (status == http.StatusServiceUnavailable || status == http.StatusTooManyRequests):
		e.Kind = model.ErrLineBusy
	case status == http.StatusNotFound || status == http.StatusGone:
		e.Kind = model.ErrGone
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		e.Kind = model.ErrDenied
	case status >= 500 || status == http.StatusTooManyRequests || status == http.StatusRequestTimeout:
		e.Kind = model.ErrUnavailable
	}
	return e
}
