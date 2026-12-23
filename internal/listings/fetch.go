package listings

import (
	"bufio"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/neterr"
	"github.com/Exploitacious/tallylamp/internal/netguard"
)

// Limits. The largest public guide is 55 MB packed and 550 MB unpacked.
const (
	maxPacked   = 300 << 20
	maxUnpacked = 3 << 30
	fetchLimit  = 20 * time.Minute // for all of it
	fetchIdle   = time.Minute      // for the next bytes
)

// Problems with words of their own. Everything else is a network error without an address.
var (
	errTooLarge = fmt.Errorf("listings: larger than any guide: %w", model.ErrTooLarge)
	errNoFile   = errors.New("listings: no file at that address")
	errRefused  = errors.New("listings: the server refused")
	errPacking  = errors.New("listings: packed in a way that cannot be read")
	errTyped    = errors.New("listings: not a web address")
	errUnknown  = errors.New("listings: no server by that name")
)

// answer is what a guide's server said.
type answer struct {
	same           bool // nothing new since the last time
	etag, modified string
}

// parseAddress reads an address somebody typed.
func parseAddress(s string) (*url.URL, error) {
	s = strings.TrimSpace(s)
	if len(s) > 2000 {
		return nil, errTyped
	}
	u, err := url.Parse(s)
	// The parse error quotes its input, which may hold a password: it is dropped.
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Hostname() == "" || u.Fragment != "" {
		return nil, errTyped
	}
	return u, nil
}

// inside reports whether an address leads into the house's own network. It is asked once,
// when an adult types it, and kept with the guide (netguard.Home).
func inside(ctx context.Context, u *url.URL) (bool, error) {
	in, err := netguard.Inside(ctx, u.Hostname())
	if err != nil {
		return false, errUnknown
	}
	return in, nil
}

// fetch brings a guide to path when its server has another one than before. The file is
// written beside it first, so a half one never takes the place of a whole one, and packed
// when it did not come packed.
func fetch(ctx context.Context, u *url.URL, home bool, agent, etag, modified, path string) (answer, error) {
	const op = "listings: fetching a guide"
	ctx, cancel := context.WithTimeout(ctx, fetchLimit)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return answer{}, errTyped
	}
	if u.User != nil { // the transport would send it anyway; a redirect must not carry it on
		pass, _ := u.User.Password()
		req.SetBasicAuth(u.User.Username(), pass)
		req.URL.User = nil
	}
	req.Header.Set("User-Agent", agent)
	req.Header.Set("Accept", "application/xml, application/gzip, */*;q=0.5")
	req.Header.Set("Accept-Encoding", "gzip")
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	if modified != "" {
		req.Header.Set("If-Modified-Since", modified)
	}
	client := netguard.New(netguard.Typed(u, nil).Trust(home))
	t := client.Transport.(*http.Transport)
	t.DisableCompression, t.DisableKeepAlives, t.ResponseHeaderTimeout = true, true, fetchIdle
	resp, err := client.Do(req)
	switch {
	case errors.Is(err, netguard.ErrPrivate):
		return answer{}, netguard.ErrPrivate
	case errors.Is(err, netguard.ErrRedirect):
		return answer{}, netguard.ErrRedirect
	case err != nil:
		return answer{}, neterr.New(op, nil, err)
	}
	defer resp.Body.Close()
	out := answer{etag: header(resp, "ETag"), modified: header(resp, "Last-Modified")}
	switch {
	case resp.StatusCode == http.StatusNotModified:
		return answer{same: true, etag: etag, modified: modified}, nil
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return answer{}, errNoFile
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return answer{}, errRefused
	case resp.StatusCode != http.StatusOK:
		return answer{}, &neterr.Error{Op: op, Status: resp.StatusCode}
	case resp.ContentLength > maxPacked:
		return answer{}, errTooLarge
	}
	if err := keep(&patient{ctx: ctx, cancel: cancel, r: resp.Body}, path); err != nil {
		if errors.Is(err, errTooLarge) || errors.Is(err, errPacking) || errors.Is(err, os.ErrPermission) {
			return answer{}, err
		}
		var disk *os.PathError
		if errors.As(err, &disk) {
			return answer{}, fmt.Errorf("listings: writing a guide: %w", disk.Err) // the path is nobody's business
		}
		return answer{}, neterr.New(op, nil, err)
	}
	return out, nil
}

// header is a validator worth keeping: a short one.
func header(resp *http.Response, name string) string {
	if v := resp.Header.Get(name); len(v) <= 300 {
		return v
	}
	return ""
}

// patient ends a download whose next bytes do not come.
type patient struct {
	ctx    context.Context
	cancel context.CancelFunc
	r      io.Reader
}

func (p *patient) Read(b []byte) (int, error) {
	t := time.AfterFunc(fetchIdle, p.cancel)
	n, err := p.r.Read(b)
	if !t.Stop() && err != nil {
		err = context.DeadlineExceeded // the clock ended it, not whoever asked for it
	}
	return n, err
}

// keep writes a download to path, packed.
func keep(r io.Reader, path string) (err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "guide-*.tmp") // 0600
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = f.Close()           // it failed already
			_ = os.Remove(f.Name()) // and nobody needs the piece
		}
	}()
	br := bufio.NewReaderSize(&capped{r: r, left: maxPacked, err: errTooLarge}, 64<<10)
	magic, err := br.Peek(6)
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	switch {
	case packed(magic):
		_, err = io.Copy(f, br)
	case strings.HasPrefix(string(magic), "PK"), strings.HasPrefix(string(magic), "\xfd7zXZ"), strings.HasPrefix(string(magic), "BZh"), strings.HasPrefix(string(magic), "7z"):
		return errPacking
	default:
		zw, _ := gzip.NewWriterLevel(f, gzip.BestSpeed) // the level is a valid one
		if _, err = io.Copy(zw, br); err == nil {
			err = zw.Close()
		}
	}
	if err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func packed(b []byte) bool { return len(b) > 2 && b[0] == 0x1f && b[1] == 0x8b }

// capped ends with err after too many bytes: a small file can unpack to an endless one.
type capped struct {
	r    io.Reader
	left int64
	err  error
}

func (c *capped) Read(p []byte) (int, error) {
	if c.left <= 0 {
		return 0, c.err
	}
	if int64(len(p)) > c.left {
		p = p[:c.left]
	}
	n, err := c.r.Read(p)
	c.left -= int64(n)
	return n, err
}

// unpacked is a guide on the disk, being read.
type unpacked struct {
	io.Reader
	f *os.File
}

func (u unpacked) Close() error { return u.f.Close() }

// open reads a kept guide back. Some servers pack what is packed already; twice is the
// most anybody has been seen to do.
func open(path string) (io.ReadCloser, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	var r io.Reader = bufio.NewReaderSize(f, 256<<10)
	for range 2 {
		br := bufio.NewReaderSize(r, 64<<10)
		magic, err := br.Peek(3)
		if err != nil || !packed(magic) {
			r = br // too short to be a guide; the parser says so
			break
		}
		zr, err := gzip.NewReader(br)
		if err != nil {
			return nil, errors.Join(errPacking, f.Close())
		}
		r = zr
	}
	return unpacked{&capped{r: r, left: maxUnpacked, err: errTooLarge}, f}, nil
}
