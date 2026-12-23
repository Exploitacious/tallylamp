// Package neterr describes failed requests without saying where they went.
// Addresses and credentials travel inside Go's network errors (a *url.Error
// carries the whole URL, an Xtream URL carries the password), so those errors
// are never wrapped or printed: they are reduced to a few fixed words here.
package neterr

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"strconv"
	"strings"
	"syscall"
)

// Error is a failed request. Every field is safe to log and to show.
type Error struct {
	Op     string // what was being done: "upstream: live list"
	Status int    // HTTP status, 0 when there was none
	Why    string // fixed words, never text from the other side
	Kind   error  // the sentinel errors.Is should match, may be nil
	Cause  error  // only context.Canceled, context.DeadlineExceeded, io.ErrUnexpectedEOF or netguard.ErrPrivate
}

func (e *Error) Error() string {
	var b strings.Builder
	b.WriteString(e.Op)
	if e.Status != 0 {
		b.WriteString(": http ")
		b.WriteString(strconv.Itoa(e.Status))
	}
	if e.Why != "" {
		b.WriteString(": ")
		b.WriteString(e.Why)
	}
	return b.String()
}

// Unwrap lets errors.Is match the sentinel and the safe cause.
func (e *Error) Unwrap() []error {
	out := make([]error, 0, 2)
	if e.Kind != nil {
		out = append(out, e.Kind)
	}
	if e.Cause != nil {
		out = append(out, e.Cause)
	}
	return out
}

// New turns a transport or read error into an Error of the given kind. A
// canceled or expired context stays matchable with errors.Is.
func New(op string, kind, err error) *Error {
	e := &Error{Op: op, Kind: kind, Why: Reason(err)}
	switch {
	case errors.Is(err, context.Canceled):
		e.Kind, e.Cause = nil, context.Canceled
	case errors.Is(err, context.DeadlineExceeded):
		e.Cause = context.DeadlineExceeded
	case errors.Is(err, io.ErrUnexpectedEOF):
		e.Cause = io.ErrUnexpectedEOF
	}
	return e
}

// Reason reduces an error to fixed words. It never returns err.Error().
func Reason(err error) string {
	var (
		dns    *net.DNSError
		cert   *tls.CertificateVerificationError
		host   x509.HostnameError
		record tls.RecordHeaderError
		netErr net.Error
	)
	switch {
	case err == nil:
		return ""
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "timed out"
	case errors.As(err, &dns):
		return "name lookup failed"
	case errors.As(err, &cert), errors.As(err, &host):
		return "certificate not trusted"
	case errors.As(err, &record):
		return "not a TLS server"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "connection refused"
	case errors.Is(err, syscall.ECONNRESET), errors.Is(err, syscall.EPIPE):
		return "connection reset"
	case errors.Is(err, syscall.ENETUNREACH), errors.Is(err, syscall.EHOSTUNREACH):
		return "unreachable"
	case errors.Is(err, io.ErrUnexpectedEOF):
		return "cut short"
	case errors.Is(err, io.EOF):
		return "closed without an answer"
	case errors.Is(err, net.ErrClosed):
		return "connection closed"
	case errors.As(err, &netErr) && netErr.Timeout():
		return "timed out"
	default:
		return "network error"
	}
}
