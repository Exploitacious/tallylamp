package panel

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"net"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/cmd/fakepanel/catalog"
	"github.com/Exploitacious/tallylamp/cmd/fakepanel/media"
)

// How long a simulated fault or a stuck reader may hold the line.
const (
	stallLimit = 2 * time.Minute
	writeLimit = time.Minute
)

// fileID parses "123.ts" into 123.
func fileID(file string) (int, bool) {
	name, _, _ := strings.Cut(file, ".")
	id, err := strconv.Atoi(name)
	return id, err == nil && id > 0
}

// refuse answers the fault modes that never open the line. It reports whether
// it answered.
func refuse(w http.ResponseWriter, f *Fault) bool {
	if f == nil {
		return false
	}
	switch f.Mode {
	case "refuse":
		busy(w, 0)
	case "404":
		http.Error(w, "no such stream", http.StatusNotFound)
	case "denied":
		http.Error(w, "not allowed", http.StatusUnauthorized)
	case "error":
		http.Error(w, "bad gateway", http.StatusBadGateway)
	default:
		return false
	}
	return true
}

func busy(w http.ResponseWriter, waited time.Duration) {
	writeJSON(w, http.StatusServiceUnavailable, map[string]string{
		"error":  "All active M3U profiles have reached maximum connection limits",
		"waited": fmt.Sprintf("%.0fs", waited.Seconds()),
	})
}

// session is a media request holding the line.
type session struct {
	p    *Panel
	conn *Conn
	ctx  context.Context
	lost bool // a write failed; only the handler's goroutine looks at it
}

// errDone: this side ended the stream, because there was no more of it.
var errDone = errors.New("the stream is over")

// take opens a connection for a media request, or answers why not.
func (p *Panel) take(w http.ResponseWriter, r *http.Request, kind, source, account string, file int) (*session, bool) {
	ctx, cancel := context.WithCancelCause(r.Context())
	addr, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		addr = r.RemoteAddr
	}
	c := &Conn{ID: p.nextID("conn"), Kind: kind, Source: source, File: file, Account: account, Client: r.UserAgent(), Addr: addr, cancel: cancel}
	t := p.times()
	if err := p.line.open(ctx, c, t.Grace, t.BusyWait, p.cfg.ShareLive); err != nil {
		cancel(nil)
		if errors.Is(err, errBusy) {
			busy(w, t.BusyWait)
			p.book.request(r, http.StatusServiceUnavailable, t.BusyWait)
		}
		return nil, false
	}
	s := &session{p: p, conn: c, ctx: ctx}
	// The connection counts until the client has hung up, not until this side has
	// finished with its generator, which can take seconds on a busy machine.
	context.AfterFunc(ctx, s.over)
	return s, true
}

func (s *session) end() {
	if s.lost {
		s.conn.cancel(context.Canceled) // the way a client that is gone ends it
		return
	}
	s.conn.cancel(errDone)
	if errors.Is(context.Cause(s.ctx), errDone) {
		s.p.line.close(s.conn) // before the client has seen the end
	}
}

// over gives the connection back: at once when the stream ended or was cut, and with
// Timing.Release only a while after a client has hung up. For the last fifth of that a
// channel is listed with nobody on it, as it is while Dispatcharr shuts it down.
func (s *session) over() {
	late := s.p.times().Release
	if late <= 0 || !errors.Is(context.Cause(s.ctx), context.Canceled) {
		s.p.line.close(s.conn)
		return
	}
	s.p.line.hungUp(s.conn)
	time.AfterFunc(late*4/5, func() { s.p.line.noticed(s.conn) })
	time.AfterFunc(late, func() { s.p.line.close(s.conn) })
}

// stall sends headers and then nothing, holding the line.
func (s *session) stall(w http.ResponseWriter) {
	w.WriteHeader(http.StatusOK)
	_ = http.NewResponseController(w).Flush() // a client already gone is the next case
	select {
	case <-s.ctx.Done():
	case <-time.After(stallLimit):
	}
}

// writer paces a response, counts what it sends and gives up on a reader that
// stopped reading.
type writer struct {
	http.ResponseWriter
	s     *session
	rate  int64
	start time.Time
	sent  int64
	drop  int64 // abort after this many bytes; 0 = never
	flush bool
}

func (w *writer) Write(p []byte) (int, error) {
	const step = 32 << 10
	total := 0
	rc := http.NewResponseController(w.ResponseWriter)
	for len(p) > 0 {
		if err := w.s.ctx.Err(); err != nil {
			return total, context.Cause(w.s.ctx)
		}
		n := min(len(p), step)
		if w.rate > 0 {
			if w.start.IsZero() {
				w.start = time.Now()
			}
			due := w.start.Add(time.Duration(float64(w.sent) / float64(w.rate) * float64(time.Second)))
			if wait := time.Until(due); wait > 0 {
				select {
				case <-w.s.ctx.Done():
					return total, context.Cause(w.s.ctx)
				case <-time.After(wait):
				}
			}
		}
		if w.drop > 0 && w.sent+int64(n) > w.drop {
			panic(http.ErrAbortHandler) // the provider hangs up mid-answer
		}
		if err := rc.SetWriteDeadline(time.Now().Add(writeLimit)); err != nil && !errors.Is(err, http.ErrNotSupported) {
			return total, err
		}
		n, err := w.ResponseWriter.Write(p[:n])
		total += n
		w.sent += int64(n)
		w.s.p.line.add(w.s.conn, n)
		if err != nil {
			w.s.lost = true
			return total, err
		}
		if w.flush {
			if err := rc.Flush(); err != nil {
				w.s.lost = true
				return total, err
			}
		}
		p = p[n:]
	}
	return total, nil
}

// rate picks the tighter of two limits; 0 is no limit.
func rate(a, b int64) int64 {
	if a == 0 || (b != 0 && b < a) {
		return b
	}
	return a
}

// sleep waits until a moment, or reports false if the request ended first.
func (s *session) sleep(until time.Time) bool {
	select {
	case <-s.ctx.Done():
		return false
	case <-time.After(time.Until(until)):
		return true
	}
}

// liveSpec is what a channel's picture looks like.
func (p *Panel) liveSpec(ch *catalog.Channel) media.LiveSpec {
	v := ch.Video
	name := ch.Brand.Name
	group := ch.Cat.Name[strings.LastIndex(ch.Cat.Name, "| ")+1:]
	detail := strings.TrimSpace(group)
	if ch.Slot != nil {
		row := p.name(ch)
		name = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(ch.Slot.Prefix), ":"))
		if _, rest, ok := strings.Cut(row, " : "); ok && strings.TrimSpace(rest) != "" {
			detail = rest
		}
	}
	if r := []rune(detail); len(r) > 70 {
		detail = string(r[:70])
	}
	return media.LiveSpec{
		StreamID: ch.ID, Name: name, Detail: detail, W: v.W, H: v.H, FPS: v.FPS, GOP: v.GOP,
		Codec: v.Codec, Audio: v.Audio, Interlaced: v.Interlaced, BFrames: v.BFrames, Kbps: v.Kbps, HLG: v.HLG, Breaks: v.Breaks, Langs: v.Langs, Said: v.Said,
	}
}

func (p *Panel) live(w http.ResponseWriter, r *http.Request) {
	arrived := time.Now()
	account, ok := p.account(r.PathValue("user"), r.PathValue("pass"))
	if !ok {
		http.Error(w, "not allowed", http.StatusUnauthorized)
		return
	}
	id, ok := fileID(r.PathValue("file"))
	ch := p.cat.Channel(id)
	if !ok || ch == nil {
		http.Error(w, "no such stream", http.StatusNotFound)
		return
	}
	source := fmt.Sprintf("live:%d", id)
	fault := p.fault(source)
	if refuse(w, fault) {
		return
	}
	w.Header().Set("Content-Type", "video/mp2t")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodHead {
		return
	}
	s, ok := p.take(w, r, KindLive, source, account, 0)
	if !ok {
		return
	}
	defer s.end()

	t := p.times()
	out := &writer{ResponseWriter: w, s: s, rate: t.Cap, flush: true}
	ctx := s.ctx
	switch mode := fault.mode(); mode {
	case "stall":
		s.stall(w)
		return
	case "slow":
		out.rate = rate(t.Cap, fault.rate(40_000))
	case "drop":
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, fault.after(3*time.Second))
		defer cancel()
	}

	// The picture's clock starts a burst before the first byte goes out.
	firstByte := arrived.Add(t.FirstByte)
	spec := p.liveSpec(ch)
	spec.Radio, spec.Twin = fault.mode() == "radio", fault.mode() == "twin"
	gen, err := p.gen.Live(ctx, spec, media.KindLive, firstByte.Add(-t.Burst), 0)
	if err != nil {
		p.log.Error("generate live stream", "source", source, "err", err)
		http.Error(w, "generator failed", http.StatusInternalServerError)
		return
	}
	defer closeQuietly(gen)
	if !s.sleep(firstByte) {
		return
	}
	var to io.Writer = out
	if fault.mode() == "freeze" {
		to = &frozen{to: out, from: time.Now().Add(fault.after(10 * time.Second))}
	}
	err = media.PacedTS(ctx, to, gen, media.Pace{Burst: t.Burst, Trickle: t.Trickle, Radio: spec.Radio})
	if fault.mode() == "drop" && s.ctx.Err() == nil {
		panic(http.ErrAbortHandler)
	}
	if err != nil && ctx.Err() == nil {
		p.log.Warn("live stream ended", "source", source, "err", err)
	}
}

// frozen passes a stream on whose picture stops at a moment while the sound goes on: a sender with a broken
// encoder. Packets of the picture are replaced by empty ones, so the rest of the stream stays as it is.
type frozen struct {
	to   io.Writer
	from time.Time
	pid  int // of the picture, 0 before its first frame was seen
}

func (f *frozen) Write(b []byte) (int, error) {
	if time.Now().Before(f.from) && f.pid != 0 {
		return f.to.Write(b)
	}
	const packet = 188
	out := slices.Clone(b)
	for at := 0; at+packet <= len(out); at += packet {
		p := out[at : at+packet]
		pid := int(p[1]&0x1F)<<8 | int(p[2])
		if _, starts := media.PicturePTS(p); starts && f.pid == 0 {
			f.pid = pid
		}
		if pid == f.pid && f.pid != 0 && !time.Now().Before(f.from) {
			p[1], p[2], p[3] = 0x1F, 0xFF, 0x10
		}
	}
	return f.to.Write(out)
}

// closeQuietly closes a generator, whose process exit after a kill says nothing.
func closeQuietly(c interface{ Close() error }) { _ = c.Close() }

// ---- films and episodes ----

// reelFor maps a row to one of the film files, keeping the row's container.
func (p *Panel) reelFor(ext string, hevc, subs bool, key string) media.Reel {
	var fit, any []media.Reel
	for _, r := range p.reels {
		if r.Ext != ext || r.For != "" {
			continue
		}
		any = append(any, r)
		if (r.Video == "hevc") == hevc && (!subs || len(r.Subs) > 0) {
			fit = append(fit, r)
		}
	}
	if len(fit) == 0 {
		fit = any
	}
	if len(fit) == 0 {
		fit = p.reels
	}
	h := fnv.New32a()
	h.Write([]byte(key))
	return fit[int(h.Sum32())%len(fit)]
}

// MovieReel is the file a film row plays.
func (p *Panel) MovieReel(m *catalog.Movie) media.Reel {
	for _, r := range p.reels {
		if m.Reel != "" && r.For == m.Reel {
			return r
		}
	}
	return p.reelFor(m.Ext, m.UHD, m.Subs, m.Film.Art+"/"+m.Ext)
}

// EpisodeReel is the file an episode plays. Neighboring episodes differ, so a
// test can tell which one is on screen.
func (p *Panel) EpisodeReel(s *catalog.Series, e catalog.Episode) media.Reel {
	var fit []media.Reel
	for _, r := range p.reels {
		if r.Ext == e.Ext && r.Video != "hevc" && r.For == "" {
			fit = append(fit, r)
		}
	}
	if len(fit) == 0 {
		fit = p.reels
	}
	h := fnv.New32a()
	h.Write([]byte(s.Show.Art))
	return fit[(int(h.Sum32()%uint32(len(fit)))+e.Season*7+e.Number)%len(fit)]
}

func (p *Panel) movie(w http.ResponseWriter, r *http.Request) {
	account, ok := p.account(r.PathValue("user"), r.PathValue("pass"))
	if !ok {
		http.Error(w, "not allowed", http.StatusUnauthorized)
		return
	}
	id, ok := fileID(r.PathValue("file"))
	m := p.film(id)
	if !ok || m == nil {
		http.Error(w, "no such stream", http.StatusNotFound)
		return
	}
	file := named(p.files(m.ID), r)
	p.file(w, r, KindMovie, fmt.Sprintf("movie:%d", id), account, file, p.MovieReel(p.cat.Movie(file)))
}

func (p *Panel) episode(w http.ResponseWriter, r *http.Request) {
	account, ok := p.account(r.PathValue("user"), r.PathValue("pass"))
	if !ok {
		http.Error(w, "not allowed", http.StatusUnauthorized)
		return
	}
	id, ok := fileID(r.PathValue("file"))
	var series *catalog.Series
	var ep *catalog.Episode
	if at, listed := p.real("episode", id); ok && listed {
		series, ep = p.cat.SeriesOfEpisode(at)
	}
	if ep == nil {
		http.Error(w, "no such stream", http.StatusNotFound)
		return
	}
	p.file(w, r, KindSeries, fmt.Sprintf("episode:%d", id), account, 0, p.EpisodeReel(series, *ep))
}

var mimeByExt = map[string]string{"mp4": "video/mp4", "mkv": "video/x-matroska", "avi": "video/x-msvideo"}

func (p *Panel) file(w http.ResponseWriter, r *http.Request, kind, source, account string, file int, reel media.Reel) {
	arrived := time.Now()
	fault := p.fault(source)
	if refuse(w, fault) {
		return
	}
	// Making the file is the panel's own cost, so it happens off the line.
	path, err := p.gen.Path(context.WithoutCancel(r.Context()), reel)
	if err != nil {
		p.log.Error("generate reel", "reel", reel.ID, "err", err)
		http.Error(w, "generator failed", http.StatusInternalServerError)
		return
	}
	f, err := os.Open(path)
	if err != nil {
		p.log.Error("open reel", "reel", reel.ID, "err", err)
		http.Error(w, "generator failed", http.StatusInternalServerError)
		return
	}
	defer closeQuietly(f)
	info, err := f.Stat()
	if err != nil {
		p.log.Error("stat reel", "reel", reel.ID, "err", err)
		http.Error(w, "generator failed", http.StatusInternalServerError)
		return
	}
	h := w.Header()
	h.Set("Content-Type", mimeByExt[reel.Ext])
	h.Set("ETag", fmt.Sprintf(`"%d-%d"`, reel.ID, info.Size()))
	if r.Method == http.MethodHead {
		h.Set("Accept-Ranges", "bytes")
		h.Set("Content-Length", strconv.FormatInt(info.Size(), 10))
		return
	}
	s, ok := p.take(w, r, kind, source, account, file)
	if !ok {
		return
	}
	defer s.end()

	t := p.times()
	out := &writer{ResponseWriter: w, s: s, rate: rate(t.MovieRate, t.Cap)}
	switch fault.mode() {
	case "stall":
		s.stall(w)
		return
	case "slow":
		out.rate = rate(out.rate, fault.rate(40_000))
	case "drop":
		out.drop = fault.bytes(256 << 10)
	}
	if !s.sleep(arrived.Add(t.MovieFirstByte)) {
		return
	}
	http.ServeContent(out, r, "", info.ModTime(), f)
}

// ---- catch-up ----

func (p *Panel) timeshift(w http.ResponseWriter, r *http.Request) {
	account, ok := p.account(r.PathValue("user"), r.PathValue("pass"))
	if !ok {
		http.Error(w, "not allowed", http.StatusUnauthorized)
		return
	}
	p.archive(w, r, account, r.PathValue("file"), r.PathValue("start"), r.PathValue("minutes"))
}

func (p *Panel) timeshiftQuery(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	account, ok := p.account(q.Get("username"), q.Get("password"))
	if !ok {
		http.Error(w, "not allowed", http.StatusUnauthorized)
		return
	}
	p.archive(w, r, account, q.Get("stream"), q.Get("start"), q.Get("duration"))
}

// parseStart reads the UTC start forms catch-up clients send.
func parseStart(s string) (time.Time, error) {
	for _, layout := range []string{"2006-01-02:15-04", "2006-01-02:15-04-05", "2006-01-02:15:04:05", "2006-01-02_15-04"} {
		if t, err := time.ParseInLocation(layout, s, time.UTC); err == nil {
			return t, nil
		}
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		return time.Unix(n, 0).UTC(), nil
	}
	return time.Time{}, errors.New("unreadable start time")
}

func (p *Panel) archive(w http.ResponseWriter, r *http.Request, account, file, start, minutes string) {
	arrived := time.Now()
	id, ok := fileID(file)
	ch := p.cat.Channel(id)
	at, err := parseStart(start)
	mins, merr := strconv.Atoi(minutes)
	if !ok || ch == nil || err != nil || merr != nil || mins <= 0 || mins > 480 {
		http.Error(w, "bad catch-up request", http.StatusBadRequest)
		return
	}
	if ch.ArchiveDays == 0 || at.Before(time.Now().AddDate(0, 0, -ch.ArchiveDays)) || at.After(time.Now()) {
		http.Error(w, "not in the archive", http.StatusNotFound)
		return
	}
	source := fmt.Sprintf("live:%d", id)
	fault := p.fault(source)
	if refuse(w, fault) {
		return
	}
	w.Header().Set("Content-Type", "video/mp2t")
	if r.Method == http.MethodHead {
		return
	}
	s, ok := p.take(w, r, KindTimeshift, source, account, 0)
	if !ok {
		return
	}
	defer s.end()

	t := p.times()
	out := &writer{ResponseWriter: w, s: s, rate: rate(t.MovieRate, t.Cap), flush: true}
	switch fault.mode() {
	case "stall":
		s.stall(w)
		return
	case "slow":
		out.rate = rate(out.rate, fault.rate(40_000))
	case "drop":
		out.drop = fault.bytes(256 << 10)
	}
	length := min(time.Duration(mins)*time.Minute, time.Since(at))
	gen, err := p.gen.Live(s.ctx, p.liveSpec(ch), media.KindArchive, at, length)
	if err != nil {
		p.log.Error("generate catch-up", "source", source, "err", err)
		http.Error(w, "generator failed", http.StatusInternalServerError)
		return
	}
	defer closeQuietly(gen)
	if !s.sleep(arrived.Add(t.FirstByte)) {
		return
	}
	// An archive is a file: it arrives as fast as the line allows.
	if err := media.PacedTS(s.ctx, out, gen, media.Pace{Burst: 24 * time.Hour}); err != nil && s.ctx.Err() == nil {
		p.log.Warn("catch-up ended", "source", source, "err", err)
	}
}
