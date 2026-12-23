package dispatcharr

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/flex"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/neterr"
)

// Dispatcharr keeps no record of a request it turned away: not in its stats, and not among its
// events. Its own log has one, which admins read under System, Logs, and it can be asked for
// what was written since the last time:
//
//	2026-12-23 18:28:24,000 INFO uwsgi.requests Worker ID: 1 GET 503 /live/[username]/[password]/3.ts 2774ms
//
// Logins are masked there, unless somebody turned that off, so who asked is not known, only
// what for. Nothing of a line but that number is kept or logged here. The log is read only
// while a line is held that was taken from another app (model.Doorman).

const (
	logPath  = "/api/core/logs/dispatcharr.log/"
	requests = " uwsgi.requests "
	// freshLog is how old a place in the log may be for what follows it to be news.
	freshLog = 30 * time.Second
	// noLogFor is how long an engine without such a log is not asked again.
	noLogFor = time.Hour
	maxNews  = 8 << 20
)

type logbook struct {
	cursor string
	at     time.Time
	none   time.Time // there was no log to read then
}

var _ model.Doorman = (*Engine)(nil)

// TurnedAway implements model.Doorman.
func (e *Engine) TurnedAway(ctx context.Context) (asked []model.SourceID, told bool, err error) {
	const op = "dispatcharr: who was turned away"
	e.book.Lock()
	defer e.book.Unlock()
	b := &e.book.logbook
	now := e.now()
	if now.Sub(b.none) < noLogFor {
		return nil, false, nil
	}
	path, begins := logPath, b.cursor == "" || now.Sub(b.at) > freshLog
	if !begins {
		path += "?cursor=" + b.cursor
	}
	b.cursor, b.at = "", now
	if begins {
		// All of the log, for its last line: where the news will start.
		err = e.read(ctx, op, path, func(r io.Reader) error {
			b.cursor, err = lastCursor(r)
			return err
		})
	} else {
		var in struct {
			Content   flex.String `json:"content"`
			Cursor    flex.String `json:"cursor"`
			Truncated flex.Bool   `json:"truncated"`
		}
		err = e.read(ctx, op, path, func(r io.Reader) error {
			return json.UnmarshalRead(io.LimitReader(r, maxNews), &in, flex.Options)
		})
		if err == nil && !in.Truncated {
			b.cursor = okCursor(string(in.Cursor))
			asked, told = turnedAway(string(in.Content), e.own)
		}
	}
	if errors.Is(err, model.ErrGone) || errors.Is(err, model.ErrDenied) {
		b.none = now // an older Dispatcharr, or a key that may not read it
		return nil, false, nil
	}
	return asked, told, err
}

// read is one GET whose answer goes to take as it comes in.
func (e *Engine) read(ctx context.Context, op, path string, take func(io.Reader) error) error {
	return e.request(ctx, op, http.MethodGet, path, nil, func(r io.Reader) error {
		if err := take(r); err != nil {
			return &neterr.Error{Op: op, Why: "unreadable answer", Kind: model.ErrUnavailable}
		}
		return nil
	})
}

var cursorAt = regexp.MustCompile(`"cursor":\s*"([0-9]+-[0-9]+)"`)

func okCursor(c string) string {
	inode, at, ok := strings.Cut(c, "-")
	_, err1 := strconv.ParseUint(inode, 10, 64)
	_, err2 := strconv.ParseUint(at, 10, 64)
	if !ok || err1 != nil || err2 != nil {
		return ""
	}
	return c
}

// lastCursor reads an answer to its end and finds the place that is named after the log's
// text. A quote inside the text is escaped, so it is not taken for one of these.
func lastCursor(r io.Reader) (string, error) {
	const keep = 512
	var tail []byte
	buf := make([]byte, 64<<10)
	for {
		n, err := r.Read(buf)
		tail = append(tail, buf[:n]...)
		if over := len(tail) - keep; over > 0 {
			tail = append(tail[:0], tail[over:]...)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
	}
	all := cursorAt.FindAllSubmatch(tail, -1)
	if len(all) == 0 {
		return "", errors.New("no place in the log")
	}
	return string(all[len(all)-1][1]), nil
}

// turnedAway finds the requests for media that were refused because every connection was in
// use. told is false when no request at all was written down, not even our own last look at
// the log: then its silence means nothing.
func turnedAway(log string, own map[string]bool) (asked []model.SourceID, told bool) {
	for line := range strings.Lines(log) {
		_, rest, ok := strings.Cut(line, requests)
		if !ok {
			continue
		}
		told = true
		f := strings.Fields(rest)
		// Worker ID: 1 GET 503 /live/user/pass/3.ts 2774ms
		if len(f) < 7 || f[3] != http.MethodGet || (f[4] != "503" && f[4] != "429") {
			continue
		}
		path, _, _ := strings.Cut(strings.TrimPrefix(f[5], "/"), "?")
		part := strings.Split(path, "/")
		kind := "live"
		switch {
		case len(part) == 4 && part[0] == "live", len(part) == 6 && part[0] == "timeshift":
			part = part[1:]
		case len(part) == 4 && part[0] == "movie":
			kind, part = "movie", part[1:]
		case len(part) == 4 && part[0] == "series":
			kind, part = "episode", part[1:]
		case len(part) != 3: // the short form of a channel: /user/pass/3
			continue
		}
		id, _, _ := strings.Cut(part[len(part)-1], ".")
		if n, err := strconv.ParseUint(id, 10, 32); err != nil || n == 0 || own[part[0]] {
			continue
		}
		asked = append(asked, model.SourceID(kind+":"+id))
	}
	return asked, told
}
