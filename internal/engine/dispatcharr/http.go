package dispatcharr

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/Exploitacious/tallylamp/internal/flex"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/neterr"
)

const maxBody = 8 << 20

// call sends one API request and decodes a 2xx answer into out (nil: ignored).
func (e *Engine) call(ctx context.Context, op, method, path string, in, out any) error {
	return e.request(ctx, op, method, path, in, into(op, out))
}

// request sends one API request and hands the body of a 2xx answer to take.
func (e *Engine) request(ctx context.Context, op, method, path string, in any, take func(io.Reader) error) error {
	var payload []byte
	if in != nil {
		var err error
		if payload, err = json.Marshal(in); err != nil {
			return &neterr.Error{Op: op, Why: "unwritable request"}
		}
	}
	ctx, cancel := context.WithTimeout(ctx, e.cfg.Timeout)
	defer cancel()

	for attempt := 0; ; attempt++ {
		header := http.Header{"Accept": {"application/json"}}
		if payload != nil {
			header.Set("Content-Type", "application/json")
		}
		token := ""
		if e.cfg.APIKey != "" {
			header.Set("X-API-Key", e.cfg.APIKey)
		} else {
			var err error
			if token, err = e.token(ctx); err != nil {
				return err
			}
			header.Set("Authorization", "Bearer "+token)
		}
		err := e.send(ctx, op, method, path, header, payload, take)
		// An expired access token is renewed once.
		if ne, ok := err.(*neterr.Error); ok && ne.Status == http.StatusUnauthorized && token != "" && attempt == 0 {
			e.expire(token)
			continue
		}
		return err
	}
}

func (e *Engine) send(ctx context.Context, op, method, path string, header http.Header, payload []byte, take func(io.Reader) error) error {
	req, err := http.NewRequestWithContext(ctx, method, e.base+path, bytes.NewReader(payload))
	if err != nil {
		return &neterr.Error{Op: op, Why: "bad address", Kind: model.ErrUnavailable}
	}
	req.Header = header
	resp, err := e.http.Do(req)
	if err != nil {
		return neterr.New(op, model.ErrUnavailable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		ne := &neterr.Error{Op: op, Status: resp.StatusCode, Why: http.StatusText(resp.StatusCode), Kind: model.ErrUnavailable}
		switch resp.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			ne.Kind = model.ErrDenied
		case http.StatusNotFound:
			ne.Kind = model.ErrGone
		case http.StatusTooManyRequests:
			if secs, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && secs > 0 {
				return &retryLater{ne, time.Duration(min(secs, 3600)) * time.Second}
			}
		}
		return ne
	}
	return take(resp.Body)
}

// into decodes an answer; with nil it is only read, so that the connection can be used again.
func into(op string, out any) func(io.Reader) error {
	return func(r io.Reader) error {
		body, err := io.ReadAll(io.LimitReader(r, maxBody+1))
		switch {
		case err != nil:
			return neterr.New(op, model.ErrUnavailable, err)
		case len(body) > maxBody:
			return &neterr.Error{Op: op, Why: "the answer is too large", Kind: model.ErrUnavailable}
		case out == nil:
			return nil
		}
		if err := json.Unmarshal(body, out, flex.Options); err != nil {
			return &neterr.Error{Op: op, Why: "unreadable answer", Kind: model.ErrUnavailable}
		}
		return nil
	}
}

// retryLater is a 429 that said for how long.
type retryLater struct {
	cause *neterr.Error
	after time.Duration
}

func (r *retryLater) Error() string { return r.cause.Error() }
func (r *retryLater) Unwrap() error { return r.cause }

// loginGap keeps sign-ins under Dispatcharr's three a minute per address.
const loginGap = 25 * time.Second

type tokens struct {
	Access  string `json:"access"`
	Refresh string `json:"refresh"`
}

// token returns an access token, renewing or signing in as needed. Refresh
// tokens do not rotate and end after a day, so signing in again is normal.
func (e *Engine) token(ctx context.Context) (string, error) {
	e.auth.Lock()
	defer e.auth.Unlock()
	if e.auth.access != "" {
		return e.auth.access, nil
	}
	const op = "dispatcharr: sign-in"
	header := http.Header{"Content-Type": {"application/json"}, "Accept": {"application/json"}}
	post := func(path string, in any) (tokens, error) {
		var out tokens
		payload, err := json.Marshal(in)
		if err != nil {
			return out, &neterr.Error{Op: op, Why: "unwritable request"}
		}
		return out, e.send(ctx, op, http.MethodPost, path, header, payload, into(op, &out))
	}
	if e.auth.refresh != "" {
		out, err := post("/api/accounts/token/refresh/", map[string]string{"refresh": e.auth.refresh})
		if err == nil && out.Access != "" {
			e.auth.access = out.Access
			return out.Access, nil
		}
		e.auth.refresh = "" // spent: sign in again below
	}
	now := e.now()
	if now.Before(e.auth.nextLogin) {
		return "", &neterr.Error{Op: op, Why: "waiting before the next attempt", Kind: model.ErrUnavailable}
	}
	e.auth.nextLogin = now.Add(loginGap)
	out, err := post("/api/accounts/token/", map[string]string{"username": e.cfg.Username, "password": e.cfg.Password})
	if later, ok := err.(*retryLater); ok {
		e.auth.nextLogin = now.Add(max(later.after, loginGap))
	}
	if err != nil {
		return "", err
	}
	if out.Access == "" {
		return "", &neterr.Error{Op: op, Why: "no token in the answer", Kind: model.ErrUnavailable}
	}
	e.auth.access, e.auth.refresh = out.Access, out.Refresh
	return out.Access, nil
}

// expire drops an access token the server refused, unless it was replaced.
func (e *Engine) expire(token string) {
	e.auth.Lock()
	defer e.auth.Unlock()
	if e.auth.access == token {
		e.auth.access = ""
	}
}
