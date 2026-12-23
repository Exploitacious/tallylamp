package panel

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

// logbook is Dispatcharr's own log as its admin API gives it out, with the one kind of line
// that nothing else there tells: a request that was turned away.
type logbook struct {
	mu   sync.Mutex
	text strings.Builder
}

const logInode = 4711

func (l *logbook) request(r *http.Request, status int, took time.Duration) {
	path := r.URL.Path
	if part := strings.Split(path, "/"); len(part) > 4 && (part[1] == "live" || part[1] == "movie" || part[1] == "series" || part[1] == "timeshift") {
		part[2], part[3] = "[username]", "[password]"
		path = strings.Join(part, "/")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	fmt.Fprintf(&l.text, "%s,000 INFO uwsgi.requests Worker ID: 1 %s %d %s %dms\n",
		time.Now().Add(-took).UTC().Format("2006-01-02 15:04:05"), r.Method, status, path, took.Milliseconds())
}

func (p *Panel) serveLog(w http.ResponseWriter, r *http.Request) {
	p.book.mu.Lock()
	text := p.book.text.String()
	p.book.mu.Unlock()
	var inode, from int
	if _, err := fmt.Sscanf(r.URL.Query().Get("cursor"), "%d-%d", &inode, &from); err != nil || inode != logInode || from > len(text) {
		from = 0
	}
	writeJSON(w, http.StatusOK, obj{
		"content": text[from:], "cursor": fmt.Sprintf("%d-%d", logInode, len(text)), "reset": from == 0, "truncated": false,
	})
	p.book.request(r, http.StatusOK, 0)
}
