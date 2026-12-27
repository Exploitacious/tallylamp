// Package polite is how the house talks to a service on the internet that it has an account at:
// through netguard, with a time limit and a size limit on every request, one honest name, and patience
// when the service says to slow down. Errors name no address: a query may hold what somebody watches.
package polite

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/Exploitacious/tallylamp/internal/netguard"
)

var (
	// ErrAway is a service that could not be reached, or did not answer in time.
	ErrAway = errors.New("polite: the service can't be reached")
	// ErrBig is an answer past its limit.
	ErrBig = errors.New("polite: the answer is too large")
)

const (
	timeLimit = 15 * time.Second
	sizeLimit = 2 << 20
	tries     = 3
)

// Client talks to one service.
type Client struct {
	http  *http.Client
	agent string
	// MostWait is the longest it waits for a service that says "later" before it hands that answer
	// to its caller.
	MostWait time.Duration
}

// New makes a client named agent. stand is the address of a stand-in for the service, which tests
// run on the house's own network; empty for the real service, which is only reached on the public
// internet.
func New(agent, stand string) (*Client, error) {
	var home *netguard.Home
	if stand != "" {
		u, err := url.Parse(stand)
		if err != nil || u.Host == "" {
			return nil, errors.New("polite: the stand-in's address is no address")
		}
		home = netguard.Typed(u, nil).Trust(true)
	}
	hc := netguard.New(home)
	follow := hc.CheckRedirect
	// The headers hold the house's keys: they follow a redirect only within the same host.
	hc.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if req.URL.Host != via[0].URL.Host || req.URL.Scheme != via[0].URL.Scheme {
			return netguard.ErrRedirect
		}
		return follow(req, via)
	}
	return &Client{http: hc, agent: agent, MostWait: 10 * time.Second}, nil
}

// Request is one call.
type Request struct {
	Method string
	URL    string
	Header http.Header
	Body   []byte
	Limit  int64 // of the answer; 0: 2 MB
}

// Response is what came back.
type Response struct {
	Status int
	Header http.Header
	Body   []byte
}

// Do makes the request. An answer "too many requests" is waited out, when the service says how long
// and that is short, and asked again: it was not acted on. A GET that meets a server in trouble is
// asked once more; nothing that changes something is sent twice.
func (c *Client) Do(ctx context.Context, r Request) (*Response, error) {
	for try := 1; ; try++ {
		res, err := c.once(ctx, r)
		if err != nil {
			return nil, err
		}
		var wait time.Duration
		switch {
		case res.Status == http.StatusTooManyRequests:
			wait = After(res.Header)
		case r.Method == http.MethodGet && try == 1 && (res.Status == 502 || res.Status == 503 || res.Status == 504):
			wait = time.Second
		default:
			return res, nil
		}
		if try >= tries || wait > c.MostWait {
			return res, nil
		}
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return nil, ctx.Err()
		case <-t.C:
		}
	}
}

// After is how long an answer asks to wait: Retry-After, else the reset of a rate limit, else a second.
func After(h http.Header) time.Duration {
	for _, name := range []string{"Retry-After", "Ratelimit-Reset"} {
		if n, err := strconv.Atoi(h.Get(name)); err == nil && n >= 0 {
			return time.Duration(min(n, 86_400)) * time.Second
		}
	}
	return time.Second
}

func (c *Client) once(ctx context.Context, r Request) (*Response, error) {
	ctx, cancel := context.WithTimeout(ctx, timeLimit)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, r.Method, r.URL, bytes.NewReader(r.Body))
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrAway, bare(err))
	}
	for k, v := range r.Header {
		req.Header[k] = v
	}
	req.Header.Set("User-Agent", c.agent)
	res, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrAway, bare(err))
	}
	defer res.Body.Close()
	limit := r.Limit
	if limit == 0 {
		limit = sizeLimit
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrAway, bare(err))
	}
	if int64(len(body)) > limit {
		return nil, ErrBig
	}
	return &Response{Status: res.StatusCode, Header: res.Header, Body: body}, nil
}

// bare is an error without the address it was about.
func bare(err error) error {
	var u *url.Error
	if errors.As(err, &u) {
		return u.Err
	}
	return err
}
