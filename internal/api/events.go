package api

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The event hub behind GET /api/stream. Events go to one screen, to every
// screen of a profile, to adults, or to everyone. A small ring lets a screen
// that reconnects with Last-Event-ID get what it missed; a screen that can't
// keep up is dropped and catches up the same way.

const (
	ringSize   = 256
	queueSize  = 64
	perScreen  = 8 // open tabs of one screen; the oldest goes
	heartbeat  = 20 * time.Second
	writeLimit = 10 * time.Second
)

type audience struct {
	screen, profile string // empty: any
	adults          bool
	except          string // a screen that already knows
}

type frame struct {
	seq  uint64
	name string
	data []byte
	to   audience
}

type subscriber struct {
	screen, profile string
	adult           bool
	order           uint64
	queue           chan frame
	gone            chan struct{}
}

func (s *subscriber) wants(to audience) bool {
	return (to.screen == "" || to.screen == s.screen) &&
		(to.profile == "" || to.profile == s.profile) &&
		(!to.adults || s.adult) &&
		(to.except == "" || to.except != s.screen)
}

// Hub fans events out to signed-in screens. Its publishing methods are safe to
// call from any goroutine and never block.
type Hub struct {
	log  *slog.Logger
	boot string // tells apart sequence numbers of different runs

	mu     sync.Mutex
	seq    uint64
	joined uint64
	ring   []frame
	subs   map[*subscriber]struct{}
	on     map[string]Listener // who each screen was last seen with
	closed bool
}

// nobody is the audience of what was kept for somebody who has left the screen. It stays in
// the ring, or the numbers would have a gap.
var nobody = audience{screen: "-", profile: "-"}

// NewHub returns an empty hub.
func NewHub(log *slog.Logger) *Hub {
	b := make([]byte, 4)
	rand.Read(b) // never fails
	return &Hub{log: log, boot: hex.EncodeToString(b), subs: map[*subscriber]struct{}{}, on: map[string]Listener{}}
}

func (h *Hub) drop(s *subscriber) {
	if _, ok := h.subs[s]; ok {
		delete(h.subs, s)
		close(s.gone)
	}
}

// send delivers to the matching screens and reports whether there was one.
func (h *Hub) send(to audience, name string, data any, keep bool) bool {
	b, err := encode(data)
	if err != nil {
		h.log.Error("encode event", "event", name, "err", err)
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	f := frame{name: name, data: b, to: to}
	if keep {
		h.seq++
		f.seq = h.seq
		if len(h.ring) == ringSize {
			h.ring = append(h.ring[:0], h.ring[1:]...)
		}
		h.ring = append(h.ring, f)
	}
	reached := false
	for s := range h.subs {
		if !s.wants(to) {
			continue
		}
		select {
		case s.queue <- f:
			reached = true
		default:
			h.drop(s) // too slow; it reconnects and replays
		}
	}
	return reached
}

// ToScreen sends an event to one screen.
func (h *Hub) ToScreen(screen, event string, data any) {
	if screen != "" {
		h.send(audience{screen: screen}, event, data, true)
	}
}

// ToProfile sends to every screen a profile is on, except one (may be empty).
func (h *Hub) ToProfile(profile, except, event string, data any) {
	if profile != "" {
		h.send(audience{profile: profile, except: except}, event, data, true)
	}
}

// ToAdults sends to every screen with an adult on it.
func (h *Hub) ToAdults(event string, data any) { h.send(audience{adults: true}, event, data, true) }

// Broadcast sends to every signed-in screen. Don't broadcast what a child
// must not see.
func (h *Hub) Broadcast(event string, data any) { h.send(audience{}, event, data, true) }

// Now sends to a screen only if it is listening, and never later: for remote
// control, where a replayed "pause" would be wrong.
func (h *Hub) Now(screen, event string, data any) bool {
	return screen != "" && h.send(audience{screen: screen}, event, data, false)
}

// Online reports whether a screen is listening.
func (h *Hub) Online(screen string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs {
		if s.screen == screen {
			return true
		}
	}
	return false
}

// Listener is a connected screen.
type Listener struct {
	Screen, Profile string
	Adult           bool
}

// Listening lists the connected screens, once each, for events whose content
// depends on who reads them (the line says "mine" and "can stop").
func (h *Hub) Listening() []Listener {
	h.mu.Lock()
	defer h.mu.Unlock()
	seen := map[string]bool{}
	var out []Listener
	for s := range h.subs {
		if !seen[s.screen] {
			seen[s.screen] = true
			out = append(out, Listener{s.screen, s.profile, s.adult})
		}
	}
	return out
}

// ProfileOnline reports whether any screen of a profile is listening.
func (h *Hub) ProfileOnline(profile string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs {
		if s.profile == profile {
			return true
		}
	}
	return false
}

// turn notes who is on a screen. What was kept for the one before is not replayed to the
// next: it names what they looked at. Callers hold mu.
func (h *Hub) turn(now Listener) {
	if h.on[now.Screen] == now {
		return
	}
	h.on[now.Screen] = now
	for i := range h.ring {
		if h.ring[i].to.screen == now.Screen {
			h.ring[i].to = nobody
		}
	}
}

// SetProfile follows a screen to another profile.
func (h *Hub) SetProfile(screen, profile string, adult bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.turn(Listener{screen, profile, adult})
	for s := range h.subs {
		if s.screen == screen {
			s.profile, s.adult = profile, adult
		}
	}
}

// Drop closes a screen's streams: it signed out or was revoked.
func (h *Hub) Drop(screen string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.on, screen)
	for s := range h.subs {
		if s.screen == screen {
			h.drop(s)
		}
	}
}

// Close ends every stream so the server can shut down.
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for s := range h.subs {
		h.drop(s)
	}
}

// subscribe joins a screen. lastID is its Last-Event-ID; replay is what it
// missed, gap says some of that is no longer held, and mark is the id of the
// newest event at the moment it joined.
func (h *Hub) subscribe(screen, profile string, adult bool, lastID string) (sub *subscriber, replay []frame, gap bool, mark string, ok bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil, nil, false, "", false
	}
	open, oldest := 0, (*subscriber)(nil)
	for s := range h.subs {
		if s.screen == screen {
			open++
			if oldest == nil || s.order < oldest.order {
				oldest = s
			}
		}
	}
	if open >= perScreen {
		h.drop(oldest)
	}
	h.joined++
	sub = &subscriber{screen: screen, profile: profile, adult: adult, order: h.joined,
		queue: make(chan frame, queueSize), gone: make(chan struct{})}
	h.subs[sub] = struct{}{}
	if _, seen := h.on[screen]; seen {
		h.turn(Listener{screen, profile, adult}) // it can come before the word that somebody else was picked
	} else {
		h.on[screen] = Listener{screen, profile, adult}
	}
	mark = h.boot + "-" + strconv.FormatUint(h.seq, 10)
	if lastID == "" {
		return sub, nil, false, mark, true
	}
	boot, num, _ := strings.Cut(lastID, "-")
	last, err := strconv.ParseUint(num, 10, 64)
	if boot != h.boot || err != nil || last > h.seq || (len(h.ring) > 0 && last+1 < h.ring[0].seq) {
		return sub, nil, true, mark, true
	}
	for _, f := range h.ring {
		if f.seq > last && sub.wants(f.to) {
			replay = append(replay, f)
		}
	}
	return sub, replay, false, mark, true
}

func (h *Hub) leave(s *subscriber) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.drop(s)
}

// Message is one event sent to a screen as it connects, to bring it up to date.
type Message struct {
	Event string
	Data  any
}

func (s *Server) stream(w http.ResponseWriter, r *http.Request, who Who) error {
	profile := ""
	if who.Profile != nil {
		profile = who.Profile.ID
	}
	last := r.Header.Get("Last-Event-ID")
	if r.Method == http.MethodHead {
		w.Header().Set("Content-Type", "text/event-stream")
		return nil
	}
	sub, replay, gap, mark, ok := s.hub.subscribe(who.Screen.ID, profile, who.Adult(), last)
	if !ok {
		return fail(http.StatusServiceUnavailable, "restarting", "Tallylamp is restarting. It will be back in a moment.")
	}
	defer s.hub.leave(sub)

	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no") // nginx: don't hold events back
	rc := http.NewResponseController(w)
	// The end of the answer is written after this function, and what was written last can be longer ago than writeLimit:
	// without a new deadline the stream would break off instead of ending. A connection that is gone needs none.
	defer func() { _ = rc.SetWriteDeadline(time.Now().Add(writeLimit)) }()
	write := func(b []byte) bool {
		if err := rc.SetWriteDeadline(time.Now().Add(writeLimit)); err != nil && !errors.Is(err, http.ErrNotSupported) {
			return false
		}
		if _, err := w.Write(b); err != nil {
			return false
		}
		return rc.Flush() == nil
	}
	event := func(f frame) bool {
		id := ""
		if f.seq != 0 {
			id = fmt.Sprintf("id: %s-%d\n", s.hub.boot, f.seq)
		}
		return write(fmt.Appendf(nil, "%sevent: %s\ndata: %s\n\n", id, f.name, f.data))
	}

	if !write([]byte("retry: 2000\n\n")) {
		return nil
	}
	first := []Message{{"hello", Hello{Build: s.web.build, Now: s.now().Unix()}}}
	if s.parts.Line != nil {
		if l := s.parts.Line.Line(who.Viewer()); l != nil {
			first = append(first, Message{"line", l})
		}
	}
	if s.parts.Catalog != nil {
		first = append(first, Message{"catalog", s.parts.Catalog.Status()})
	}
	if s.parts.OnStream != nil {
		first = append(first, s.parts.OnStream(who)...)
	}
	if gap {
		first = append(first, Message{"changed", Changed{What: "all"}})
	}
	for _, m := range first {
		b, err := encode(m.Data)
		if err != nil {
			s.log.Error("encode event", "event", m.Event, "err", err)
			continue
		}
		if !event(frame{name: m.Event, data: b}) {
			return nil
		}
	}
	// Give a screen that holds no usable id one now, or what it misses before
	// its first numbered event would be lost without a word. A block with only
	// an id sets it without raising an event.
	if (last == "" || gap) && !write([]byte("id: "+mark+"\n\n")) {
		return nil
	}
	for _, f := range replay {
		if !event(f) {
			return nil
		}
	}

	beat := time.NewTicker(heartbeat)
	defer beat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return nil
		case <-sub.gone:
			return nil
		case f := <-sub.queue:
			if !event(f) {
				return nil
			}
		case <-beat.C:
			if !write([]byte("event: ping\ndata: {}\n\n")) {
				return nil
			}
		}
	}
}
