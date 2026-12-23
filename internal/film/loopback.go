package film

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// loopback serves house copies to our own ffmpeg, over HTTP because that is the
// one way ffmpeg can seek in a file that is still arriving. It listens on this
// machine only, and each address carries a random token that dies with the
// process it was made for.
type loopback struct {
	mu     sync.Mutex
	srv    *http.Server
	addr   string
	tokens map[string]*tap
	closed bool
}

// tap is one ffmpeg's view of a film.
type tap struct {
	r *Reader

	mu      sync.Mutex
	waiting int // reads waiting for bytes that have not arrived
	moved   time.Time
}

// open makes an address for r. Call the returned function when done.
func (l *loopback) open(r *Reader) (url string, t *tap, done func(), err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return "", nil, nil, ErrClosed
	}
	if l.srv == nil {
		ln, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			return "", nil, nil, fmt.Errorf("film: opening the loopback: %w", err)
		}
		l.addr = ln.Addr().String()
		l.tokens = map[string]*tap{}
		l.srv = &http.Server{Handler: http.HandlerFunc(l.serve), ReadHeaderTimeout: 10 * time.Second}
		log := r.f.s.log
		go func(s *http.Server) {
			if err := s.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Error("film: the loopback stopped", "err", err)
			}
		}(l.srv)
	}
	token := rand.Text()
	t = &tap{r: r, moved: time.Now()}
	l.tokens[token] = t
	return "http://" + l.addr + "/" + token, t, func() {
		l.mu.Lock()
		delete(l.tokens, token)
		l.mu.Unlock()
	}, nil
}

func (l *loopback) serve(w http.ResponseWriter, q *http.Request) {
	host, _, err := net.SplitHostPort(q.RemoteAddr)
	if ip := net.ParseIP(host); err != nil || ip == nil || !ip.IsLoopback() {
		http.NotFound(w, q)
		return
	}
	l.mu.Lock()
	t := l.tokens[strings.TrimPrefix(q.URL.Path, "/")]
	l.mu.Unlock()
	if t == nil {
		http.NotFound(w, q)
		return
	}
	t.r.f.mu.Lock()
	size := t.r.f.total
	t.r.f.mu.Unlock()
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeContent(w, q, "", time.Time{}, &tapReader{fileReader: fileReader{ctx: q.Context(), r: t.r, size: size, patient: math.MaxInt64}, t: t})
}

func (l *loopback) close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.closed = true
	if l.srv != nil {
		l.srv.Close()
	}
}

// starved says whether ffmpeg is waiting for us rather than we for it, and when
// it last got something.
func (t *tap) starved() (bool, time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.waiting > 0, t.moved
}

// tapReader waits for as long as its ffmpeg lives: the viewer's own requests
// carry the deadline, and ffmpeg would take an early end for the end of the film.
type tapReader struct {
	fileReader
	t *tap
}

func (r *tapReader) Read(p []byte) (int, error) {
	r.t.mu.Lock()
	r.t.waiting++
	r.t.mu.Unlock()
	defer func() {
		r.t.mu.Lock()
		r.t.waiting--
		r.t.moved = time.Now()
		r.t.mu.Unlock()
	}()
	return r.fileReader.Read(p)
}
