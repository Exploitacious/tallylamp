package play

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
)

const (
	playlistWait = 12 * time.Second // one request for a playlist, after the first picture
	segmentWait  = 15 * time.Second
)

// segmentName is all a browser may ask for by name. It cannot leave a directory.
var segmentName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*\.(ts|m4s|mp4|aac|vtt)$`)

var mediaTypes = map[string]string{
	".m3u8": "application/vnd.apple.mpegurl",
	".ts":   "video/mp2t",
	".m4s":  "video/iso.segment",
	".mp4":  "video/mp4",
	".aac":  "audio/aac",
	".vtt":  "text/vtt; charset=utf-8",
	".mkv":  "video/x-matroska",
	".avi":  "video/x-msvideo",
}

func (p *Player) mediaURL(s *session, name string) string {
	return p.o.Base + "m/" + s.token + "/" + strings.TrimPrefix(name, "/")
}

// ServeHTTP answers GET /m/{token}/... with the base path already taken off. The
// token is the permission: it belongs to one session and dies with it. Asking for
// media is a sign of life, because a screen that went away does not.
func (p *Player) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		mediaError(w, http.StatusMethodNotAllowed, "method", "Only reading works here.")
		return
	}
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer") // the address is the permission
	token, name, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/m/"), "/")
	p.mu.Lock()
	s := p.tokens[token]
	p.mu.Unlock()
	if s == nil {
		mediaError(w, http.StatusGone, "ended", "This stream has ended.")
		return
	}
	p.heardOf(s, false)
	if s.external && r.Method == http.MethodGet {
		// Another app may read a whole film over one request, and sends nothing else.
		w = &fetching{w, s.ctx, func() { p.heardOf(s, true) }}
	}
	// The first request usually arrives before the first picture and waits for it
	// here, whichever source it ends up coming from. tune bounds that.
	select {
	case <-s.opened:
	case <-r.Context().Done():
		return
	}
	p.mu.Lock()
	reader, film, trouble := s.reader, s.film, s.trouble
	p.mu.Unlock()
	switch {
	case trouble != nil:
		mediaError(w, http.StatusServiceUnavailable, "no_picture", trouble.Title)
	case film != nil && p.serveHouseText(w, r, s, name):
	case film != nil:
		r2 := r.Clone(r.Context())
		r2.URL.Path, r2.URL.RawPath = "/"+name, ""
		h.Set("Cache-Control", "private, no-store")
		film.ServeHTTP(w, r2)
	case reader != nil && name == "index.m3u8":
		if screen, ok := reader.(model.LiveScreen); ok {
			if b := screen.Main(); b != nil {
				api.WriteBody(w, r, http.StatusOK, mediaTypes[".m3u8"], b)
				return
			}
		}
		p.servePlaylist(w, r, s, reader)
	case reader != nil && name == "live.m3u8":
		p.servePlaylist(w, r, s, reader)
	case reader != nil && segmentName.MatchString(name):
		p.serveSegment(w, r, s, reader, name)
	case reader != nil:
		mediaError(w, http.StatusNotFound, "not_found", "There is nothing here.")
	default:
		mediaError(w, http.StatusGone, "ended", "This stream has ended.")
	}
}

func (p *Player) servePlaylist(w http.ResponseWriter, r *http.Request, s *session, from model.LiveReader) {
	ctx, cancel := context.WithTimeout(r.Context(), playlistWait)
	defer cancel()
	var b bytes.Buffer // so that an error can still be one
	var err error
	if screen, ok := from.(model.LiveScreen); ok {
		msn := int64(-1)
		if v := r.URL.Query().Get("_HLS_msn"); v != "" {
			if n, perr := strconv.ParseInt(v, 10, 64); perr == nil && n >= 0 {
				msn = n
			}
		}
		skip := r.URL.Query().Get("_HLS_skip")
		sound, serr := strconv.ParseUint(r.URL.Query().Get("sound"), 10, 13) // a PID
		if serr != nil {
			sound = 0 // the parameter is not there, or says nothing: all of them
		}
		err = screen.PlaylistWith(ctx, &b, int(sound), msn, skip == "YES" || skip == "v2")
	} else {
		err = from.Playlist(ctx, &b)
	}
	if err != nil {
		if r.Context().Err() == nil && !p.goneMeanwhile(w, s) {
			p.log.Debug("play: playlist", "error", err)
			unavailable(w, "no_picture", err)
		}
		return
	}
	api.WriteBody(w, r, http.StatusOK, mediaTypes[".m3u8"], b.Bytes()) // compressed: a long window is large
}

// goneMeanwhile answers a request whose session ended while it waited, which is no fault of anything.
func (p *Player) goneMeanwhile(w http.ResponseWriter, s *session) bool {
	p.mu.Lock()
	ended := s.ended
	p.mu.Unlock()
	if ended {
		mediaError(w, http.StatusGone, "ended", "This stream has ended.")
	}
	return ended
}

func (p *Player) serveSegment(w http.ResponseWriter, r *http.Request, s *session, from model.LiveReader, name string) {
	ctx, cancel := context.WithTimeout(r.Context(), segmentWait)
	defer cancel()
	f, err := from.Segment(ctx, name)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		// It has fallen off the end of the reel, or never existed.
		mediaError(w, http.StatusNotFound, "part_gone", errNotHere.Message)
		return
	case err != nil:
		if r.Context().Err() == nil && !p.goneMeanwhile(w, s) {
			p.log.Debug("play: segment", "error", err)
			unavailable(w, "not_ready", err)
		}
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", mediaTypes[path.Ext(name)])
	w.Header().Set("Cache-Control", "private, max-age=86400, immutable") // a name is used once
	http.ServeContent(w, r, "", time.Time{}, f)
}

// ServeFile answers a Film's "/file" with range support. The container is as in
// model.FilmInfo.
func ServeFile(w http.ResponseWriter, r *http.Request, container string, f io.ReadSeeker) {
	t := mediaTypes["."+strings.ToLower(container)]
	if t == "" {
		t = "application/octet-stream"
	}
	w.Header().Set("Content-Type", t)
	http.ServeContent(w, r, "", time.Time{}, f)
}

// unavailable says that something is not to be had now, and why when that is this server's doing.
func unavailable(w http.ResponseWriter, code string, err error) {
	if errors.Is(err, ErrBehind) {
		w.Header().Set("Retry-After", "1")
		mediaError(w, ErrBehind.Status, ErrBehind.Code, ErrBehind.Message)
		return
	}
	mediaError(w, http.StatusServiceUnavailable, code, sayDown)
}

func mediaError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	// The status already says it; a reader that hung up needs no more.
	_ = json.NewEncoder(w).Encode(api.Error{Error: api.ErrorBody{Code: code, Message: message}})
}
