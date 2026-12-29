package upstream

import (
	"context"
	"errors"
	"io"
	"math"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/neterr"
)

// OpenLive opens a channel as an MPEG transport stream. The reader ends with
// io.EOF when the server ends it cleanly; a silence of Config.Idle is an error.
// Canceling ctx or closing the reader closes the connection.
func (c *Client) OpenLive(ctx context.Context, id model.SourceID) (io.ReadCloser, error) {
	const op = "upstream: live"
	_, num, err := sourceID(id, "live")
	if err != nil {
		return nil, err
	}
	return c.openStream(ctx, op, c.base+"/live/"+c.creds+"/"+num+".ts")
}

// OpenCatchup opens the archive of a channel. The server takes whole minutes
// in its own time zone, so the stream may begin up to 59 s before start.
func (c *Client) OpenCatchup(ctx context.Context, id model.SourceID, start time.Time, dur time.Duration) (io.ReadCloser, error) {
	const op = "upstream: catch-up"
	_, num, err := sourceID(id, "live")
	if err != nil {
		return nil, err
	}
	if start.IsZero() || dur <= 0 {
		return nil, &neterr.Error{Op: op, Why: "an empty time window"}
	}
	zone, err := c.serverZone(ctx)
	if err != nil {
		return nil, err
	}
	from := start.Truncate(time.Minute)
	minutes := int64(math.Ceil((start.Sub(from) + dur).Minutes()))
	// Dispatcharr's XC route, and the panels it imitates:
	// /timeshift/{user}/{pass}/{minutes}/{YYYY-MM-DD:HH-MM}/{id}.ts
	return c.openStream(ctx, op, c.base+"/timeshift/"+c.creds+"/"+strconv.FormatInt(minutes, 10)+"/"+
		from.In(zone).Format("2006-01-02:15-04")+"/"+num+".ts")
}

// openStream opens media that has no ranges.
func (c *Client) openStream(ctx context.Context, op, target string) (io.ReadCloser, error) {
	resp, s, err := c.get(ctx, c.media, op, target, nil, deadlines{first: c.cfg.FirstByte, idle: c.cfg.Idle})
	if err != nil {
		return nil, err
	}
	if err := checkMedia(op, resp, http.StatusOK); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

func checkMedia(op string, resp *http.Response, want ...int) error {
	ok := false
	for _, w := range want {
		ok = ok || resp.StatusCode == w
	}
	if !ok {
		return statusError(op, resp.StatusCode, true)
	}
	switch mediaType(resp) {
	case "text/html", "application/json", "text/xml", "application/xml":
		return &neterr.Error{Op: op, Status: resp.StatusCode, Why: "the answer is a page, not media", Kind: model.ErrUnavailable}
	}
	return nil
}

func mediaType(resp *http.Response) string {
	t, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil {
		return ""
	}
	return t
}

// session is where a film URL led. Dispatcharr redirects the first request to
// a URL that names a session, and later ranges must reuse it: a new session
// would ask for a second provider connection.
type session struct {
	url  string
	used time.Time
}

const (
	sessionTTL = time.Hour
	sessionMax = 128
)

// OpenFilm opens a film or episode from an offset to the end.
//
// The caller must write at Range.Start, not at from: Start is where Body really
// begins, and it is 0 when the server ignored the range. Body ends with an
// error if the server stops short of what it promised.
func (c *Client) OpenFilm(ctx context.Context, id model.SourceID, ext string, from int64) (*model.Range, error) {
	return c.OpenFile(ctx, id, ext, from, 0)
}

// OpenFile is OpenFilm for one of several files an engine holds under a number: stream is the
// provider's number of it, which Dispatcharr takes as stream_id, and 0 names none.
func (c *Client) OpenFile(ctx context.Context, id model.SourceID, ext string, from int64, stream int) (*model.Range, error) {
	const op = "upstream: film"
	kind, num, err := sourceID(id, "movie", "episode")
	if err != nil {
		return nil, err
	}
	ext, ok := cleanExt(ext)
	if !ok {
		return nil, &neterr.Error{Op: op, Why: "not a file extension"}
	}
	if from < 0 {
		return nil, &neterr.Error{Op: op, Why: "a negative offset"}
	}
	dir := "movie"
	if kind == "episode" {
		dir = "series"
	}
	first := c.base + "/" + dir + "/" + c.creds + "/" + num + "." + ext
	if stream > 0 {
		first += "?stream_id=" + strconv.Itoa(stream)
	}

	if at, ok := c.session(first); ok {
		r, _, err := c.openRange(ctx, op, at, from)
		if err == nil {
			c.remember(first, at)
			return r, nil
		}
		c.forget(first)
		// Only an answer that says the session is over earns a second request.
		var e *neterr.Error
		if !errors.As(err, &e) || (e.Status != 401 && e.Status != 403 && e.Status != 404 && e.Status != 410) {
			return nil, err
		}
	}
	r, final, err := c.openRange(ctx, op, first, from)
	if err != nil {
		return nil, err
	}
	if final != first {
		c.remember(first, final)
	}
	return r, nil
}

func (c *Client) openRange(ctx context.Context, op, target string, from int64) (*model.Range, string, error) {
	header := http.Header{"Range": {"bytes=" + strconv.FormatInt(from, 10) + "-"}}
	resp, s, err := c.get(ctx, c.media, op, target, header, deadlines{first: c.cfg.FirstByte, idle: c.cfg.Idle})
	if err != nil {
		return nil, "", err
	}
	r, err := filmRange(op, resp, s, from)
	if err != nil {
		s.Close()
		return nil, "", err
	}
	return r, resp.Request.URL.String(), nil
}

// filmRange checks the answer against what was asked.
func filmRange(op string, resp *http.Response, s *stream, from int64) (*model.Range, error) {
	if err := checkMedia(op, resp, http.StatusOK, http.StatusPartialContent); err != nil {
		return nil, err
	}
	r := &model.Range{Body: s, Start: from, Total: -1, Type: mediaType(resp)}
	if resp.StatusCode == http.StatusOK {
		// The range was ignored: this is the whole file, from the beginning.
		r.Start, r.Total = 0, resp.ContentLength
		return r, nil
	}
	start, end, total, ok := parseContentRange(resp.Header.Get("Content-Range"))
	bad := func(why string) (*model.Range, error) {
		return nil, &neterr.Error{Op: op, Status: resp.StatusCode, Why: why, Kind: model.ErrUnavailable}
	}
	switch {
	case !ok:
		return bad("a part without a readable range")
	case start != from:
		return bad("a different part than was asked for")
	case resp.ContentLength >= 0 && resp.ContentLength != end-start+1:
		return bad("a range and a length that disagree")
	}
	// A server may hand out less than "to the end"; Body then ends at end and
	// the caller asks again from there.
	s.left = end - start + 1
	r.Total = total
	return r, nil
}

// parseContentRange reads "bytes 0-99/200" and "bytes 0-99/*" (total -1).
func parseContentRange(v string) (start, end, total int64, ok bool) {
	v, ok = strings.CutPrefix(v, "bytes ")
	if !ok {
		return 0, 0, 0, false
	}
	span, size, ok := strings.Cut(v, "/")
	a, b, ok2 := strings.Cut(span, "-")
	if !ok || !ok2 {
		return 0, 0, 0, false
	}
	start, err1 := strconv.ParseInt(a, 10, 64)
	end, err2 := strconv.ParseInt(b, 10, 64)
	total = -1
	var err3 error
	if size != "*" {
		total, err3 = strconv.ParseInt(size, 10, 64)
	}
	if err1 != nil || err2 != nil || err3 != nil || start < 0 || end < start || (total >= 0 && end >= total) {
		return 0, 0, 0, false
	}
	return start, end, total, true
}

// cleanExt allows only a short alphanumeric extension into a URL; "" is mp4.
func cleanExt(ext string) (string, bool) {
	ext = strings.ToLower(ext)
	if ext == "" {
		return "mp4", true
	}
	if len(ext) > 8 {
		return "", false
	}
	for _, r := range ext {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			return "", false
		}
	}
	return ext, true
}

func (c *Client) session(first string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, ok := c.sessions[first]
	if !ok || time.Since(s.used) > sessionTTL {
		return "", false
	}
	return s.url, true
}

func (c *Client) remember(first, final string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.sessions) >= sessionMax {
		oldest, when := "", time.Now()
		for k, s := range c.sessions {
			if s.used.Before(when) {
				oldest, when = k, s.used
			}
		}
		delete(c.sessions, oldest)
	}
	c.sessions[first] = session{url: final, used: time.Now()}
}

func (c *Client) forget(first string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.sessions, first)
}
