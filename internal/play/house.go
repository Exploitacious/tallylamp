package play

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// This file is what the house adds to a film or an episode, and what it hears about it: the subtitles it
// keeps beside the title, offered with every session of it, and word of what was watched, for whoever keeps
// count elsewhere. Both are optional parts of Deps.

// HouseIDs is where the track numbers of the house's own subtitles begin: above anything a file or a
// playlist numbers its tracks with.
const HouseIDs = 1_000_000

// Subtitles are those the house keeps beside its films and episodes.
type Subtitles interface {
	// Kept are those of a title; their IDs are the house's own, without HouseIDs.
	Kept(ctx context.Context, key string) ([]HouseText, error)
	// Text is one of them as WebVTT; ErrNotFound when it is not of this title.
	Text(ctx context.Context, key string, id int64) ([]byte, error)
	// Began says that somebody's film or episode is open, with the speech and the subtitles it came
	// with. It may look for more; it must not block.
	Began(who model.Viewer, key, speech string, text []api.TextTrack, caps api.Caps)
}

// HouseText is one of the house's subtitles, as a player names it.
type HouseText struct {
	ID      int64
	Lang    string
	Name    string
	Hearing bool
}

// Watcher hears what was watched.
type Watcher interface {
	// Watched says that somebody finished a film or an episode, by the rule that ticks it.
	Watched(ctx context.Context, who model.Viewer, key string)
	// Playing says that one plays, is paused or has stopped, percent of the way in. It must not block.
	Playing(who model.Viewer, key, state string, percent float64)
}

// houseTracks adds the house's subtitles to a session of a film or an episode.
func (p *Player) houseTracks(ctx context.Context, s *session, it *item, out *api.Session, caps api.Caps) {
	if p.d.Subtitles == nil {
		return
	}
	speech := ""
	for _, a := range out.Audio {
		if speech == "" || a.Default {
			speech = a.Lang
		}
	}
	p.mu.Lock()
	private := s.private
	p.mu.Unlock()
	if !private { // looking by itself would name the title to an outside service and leave a file behind that says it was on
		p.d.Subtitles.Began(s.who, it.key, speech, out.Text, caps)
	}
	list, err := p.d.Subtitles.Kept(ctx, it.key)
	if err != nil {
		p.log.Error("play: reading the house's subtitles", "error", err) // it plays with its own
		return
	}
	for _, h := range list {
		t := model.Track{ID: HouseIDs + int(h.ID), Kind: "text", Codec: "webvtt", Lang: h.Lang, Name: h.Name}
		if h.Hearing {
			t.Role = "hearing"
		}
		out.Text = append(out.Text, api.TextTrack{Track: t, URL: p.mediaURL(s, "text/house-"+strconv.FormatInt(h.ID, 10)+".vtt"), House: h.ID})
	}
}

// serveHouseText answers /m/{token}/text/house-{id}.vtt, and reports whether name was one. The token
// is good for the title it was made for and no other.
func (p *Player) serveHouseText(w http.ResponseWriter, r *http.Request, s *session, name string) bool {
	rest, ok := strings.CutPrefix(name, "text/house-")
	if !ok {
		return false
	}
	id, err := strconv.ParseInt(strings.TrimSuffix(rest, ".vtt"), 10, 64)
	p.mu.Lock()
	key := s.item.key
	p.mu.Unlock()
	var body []byte
	if err == nil && p.d.Subtitles != nil {
		body, err = p.d.Subtitles.Text(r.Context(), key, id)
	}
	if err != nil || body == nil {
		mediaError(w, http.StatusNotFound, "not_found", "Those subtitles are no longer available.")
		return true
	}
	w.Header().Set("Content-Type", mediaTypes[".vtt"])
	w.Header().Set("Cache-Control", "no-store") // its timing may be changed
	_, _ = w.Write(body)                        // the only failure is the screen going away
	return true
}

// titled says whether what a session plays is a film or an episode, which alone anybody counts.
func titled(it *item) bool { return it.way == wayFilm }

// tellWatched says to whoever keeps count that a session's title is finished, once for each time it is.
func (p *Player) tellWatched(ctx context.Context, s *session, it *item, done bool) {
	if p.d.Watcher == nil || !titled(it) {
		return
	}
	p.mu.Lock()
	first := done && !s.counted && !s.private
	s.counted = done
	p.mu.Unlock()
	if first {
		p.d.Watcher.Watched(ctx, s.who, it.key)
	}
}

// telling says what a title does now, when that changed. It needs no lock.
func (p *Player) telling(s *session, it *item, state string) {
	if p.d.Watcher == nil || !titled(it) {
		return
	}
	p.mu.Lock()
	// Nothing of a private session is said, also of how it ends (private.go says the last word when one becomes private).
	changed := !s.private && state != s.noticed && !(state == "stopped" && s.noticed == "")
	if changed {
		s.noticed = state
	}
	percent := 0.0
	if s.run.dur > 0 {
		percent = s.run.pos / s.run.dur * 100
	}
	done := s.run.done
	p.mu.Unlock()
	// One that was watched to its end is told as that, not as stopped on the way.
	if changed && !(state == "stopped" && done) {
		p.d.Watcher.Playing(s.who, it.key, state, percent)
	}
}
