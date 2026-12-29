package api

// My list beyond films and shows: a program saved for later, emptying the list a kind at a time with a
// way back, and a history that can leave out what nothing can play any more.

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// ProgramView is what the catalog knows about programs that somebody saved or watched.
type ProgramView interface {
	// ToSave is the program of a channel that starts then, as it is kept on a list. It refuses what this
	// viewer may not hear of, and what is over and can't be played.
	ToSave(ctx context.Context, who model.Viewer, channel string, start int64) (store.SavedProgram, error)
	// Replays says of entries of somebody's history whether what they were of can still be played, in the
	// order given.
	Replays(ctx context.Context, who model.Viewer, rows []store.Watched) ([]Replay, error)
	// Mark puts this person's marks on cards that were made for nobody in particular, or for somebody else, and
	// their places on those that have none.
	Mark(ctx context.Context, who model.Viewer, cards []*Card) error
}

// markCards puts on cards what whoever asks said of them.
func (s *Server) markCards(ctx context.Context, who Who, cards []*Card) error {
	if s.parts.Programs == nil {
		return nil
	}
	return s.parts.Programs.Mark(ctx, who.Viewer(), cards)
}

// Replay is what can still be had of something that was watched.
type Replay struct {
	Playable bool
	Then     string  // the program a channel showed then
	Target   *Target // what plays it again, when that is not the thing itself
	// Card is the thing as it is now, where what was kept of it can't say: a recording.
	Card *Card
}

func (s *Server) myListRoutes() {
	s.Handle("DELETE /api/watchlist", s.emptyList)
	s.Handle("POST /api/watchlist/restore", s.restoreList)
	s.Handle("POST /api/watchlist/remove", s.removeNamed)
}

// programKey takes "c:us:abc@1767000000" apart. A channel's key alone, or a film's, is none.
func programKey(key string) (channel string, start int64, ok bool) {
	channel, at, found := strings.Cut(key, "@")
	if !found || !strings.HasPrefix(channel, "c:") {
		return "", 0, false
	}
	start, err := strconv.ParseInt(at, 10, 64)
	return channel, start, err == nil && start > 0 && checkKey(channel, "c:") == nil
}

// putListed saves a film, a show or a program.
func (s *Server) putListed(w http.ResponseWriter, r *http.Request, who Who) error {
	channel, start, ok := programKey(r.PathValue("key"))
	if !ok {
		return s.save("watchlist", s.st.AddWatch, "m:", "s:")(w, r, who)
	}
	if s.parts.Programs == nil {
		return errNotYours
	}
	p, err := s.parts.Programs.ToSave(r.Context(), who.Viewer(), channel, start)
	if err != nil {
		return err
	}
	press := ""
	if undoWanted(r) {
		press, err = s.st.SaveProgramUndoable(r.Context(), p)
	} else {
		err = s.st.SaveProgram(r.Context(), p)
	}
	if errors.Is(err, store.ErrFull) {
		return fail(http.StatusConflict, "list_full", "Your Watchlist is full. Remove some programs first.")
	} else if err != nil {
		return err
	}
	if undoWanted(r) {
		return s.doneUndoable(w, r, who, "watchlist", r.PathValue("key"), press)
	}
	return s.done(w, who, "watchlist", r.PathValue("key"))
}

func (s *Server) removeListed(w http.ResponseWriter, r *http.Request, who Who) error {
	channel, start, ok := programKey(r.PathValue("key"))
	if !ok {
		return s.unsave("watchlist", s.st.RemoveWatch)(w, r, who)
	}
	if undoWanted(r) {
		id, err := s.st.RemoveProgramUndoable(r.Context(), who.Profile.ID, channel, start)
		if err != nil {
			return err
		}
		return s.doneUndoable(w, r, who, "watchlist", r.PathValue("key"), id)
	}
	if err := s.st.RemoveProgram(r.Context(), who.Profile.ID, channel, start); err != nil {
		return err
	}
	return s.done(w, who, "watchlist", r.PathValue("key"))
}

// listKinds reads ?kind=.
func listKinds(r *http.Request) ([]string, error) {
	switch kind := r.URL.Query().Get("kind"); kind {
	case store.ListFilms, store.ListShows, store.ListPrograms:
		return []string{kind}, nil
	case "all":
		return []string{store.ListFilms, store.ListShows, store.ListPrograms}, nil
	}
	return nil, badRequest("Choose what to remove: movies, shows, programs or all.")
}

func (s *Server) emptyList(w http.ResponseWriter, r *http.Request, who Who) error {
	kinds, err := listKinds(r)
	if err != nil {
		return err
	}
	n, err := s.st.EmptyList(r.Context(), who.Profile.ID, kinds)
	if err != nil {
		return err
	}
	s.changed(who, "watchlist", "")
	return WriteJSON(w, r, http.StatusOK, WatchlistEmptied{Count: n})
}

func (s *Server) restoreList(w http.ResponseWriter, r *http.Request, who Who) error {
	kinds, err := listKinds(r)
	if err != nil {
		return err
	}
	n, err := s.st.RestoreList(r.Context(), who.Profile.ID, kinds)
	if err != nil {
		return err
	}
	s.changed(who, "watchlist", "")
	return WriteJSON(w, r, http.StatusOK, WatchlistEmptied{Count: n})
}

// removeNamed takes what was counted or ticked off the list, and nothing else.
func (s *Server) removeNamed(w http.ResponseWriter, r *http.Request, who Who) error {
	var in WatchlistRemove
	if err := ReadMany(w, r, &in); err != nil {
		return err
	}
	if len(in.Titles)+len(in.Programs)+len(in.Reminders) > maxHides {
		return badRequest("Choose up to 20,000 items.")
	}
	for _, key := range slices.Concat(in.Titles, in.Reminders) {
		if err := checkKey(key); err != nil {
			return err
		}
	}
	programs := make([]store.SavedProgram, len(in.Programs))
	for i, key := range in.Programs {
		channel, start, ok := programKey(key)
		if !ok {
			return badRequest("That key isn't valid.")
		}
		programs[i] = store.SavedProgram{Channel: channel, Start: start}
	}
	went, id, err := s.st.TakeOff(r.Context(), who.Profile.ID, in.Titles, programs, in.Reminders)
	if err != nil {
		return err
	}
	if went[0]+went[1] > 0 {
		s.changed(who, "watchlist", "")
	}
	if went[2] > 0 {
		s.changed(who, "reminders", "")
	}
	return WriteJSON(w, r, http.StatusOK, WatchlistRemoved{Titles: went[0], Programs: went[1], Reminders: went[2], Undo: id})
}

// ---- history ----

// playableOnly is whether what can't be played is left out: the request says, else the person.
func (s *Server) playableOnly(r *http.Request, profile string) (bool, error) {
	switch r.URL.Query().Get("playable") {
	case "1":
		return true, nil
	case "0":
		return false, nil
	case "":
		p, err := s.prefs(r.Context(), profile)
		return p.HistoryPlayable, err
	}
	return false, badRequest("Playable must be 1 or 0.")
}

// historyFrom reads a page of somebody's history from before a moment. Entries are left out for a child,
// and, when asked, for having nothing to play; the page is filled all the same. It does not split entries
// of one second, so that paging by At loses none.
func (s *Server) historyFrom(ctx context.Context, who Who, before int64, only bool) (History, error) {
	out := History{Items: []HistoryItem{}}
	for {
		rows, more, err := s.st.History(ctx, who.Profile.ID, before, historyPage)
		if err != nil {
			return out, err
		}
		kept := rows[:0:0]
		for _, row := range rows {
			if s.allowed(who, row.Key) {
				kept = append(kept, row)
			}
		}
		replays := make([]Replay, len(kept))
		for i := range replays {
			replays[i].Playable = true // nobody to say otherwise
		}
		if s.parts.Programs != nil && len(kept) > 0 {
			if replays, err = s.parts.Programs.Replays(ctx, who.Viewer(), kept); err != nil {
				return out, err
			}
		}
		for i, row := range kept {
			if only && !replays[i].Playable {
				continue
			}
			if n := len(out.Items); n >= historyPage && out.Items[n-1].At != row.At {
				out.More = true
				return out, nil
			}
			card := s.card(who, row.Key, row.Snap)
			if now := replays[i].Card; now != nil {
				card = *now
			} else if card.Title == "" && strings.HasPrefix(row.Key, "r:") {
				card = Card{Key: row.Key, Kind: "recording", Title: "Deleted recording"}
			}
			if card.Play == nil {
				card.Play = &Target{Key: row.Key}
			}
			out.Items = append(out.Items, HistoryItem{ID: row.ID, At: row.At, Secs: row.Secs, Card: card, Where: row.Place,
				Then: replays[i].Then, Replay: replays[i].Target})
		}
		switch {
		case !more:
			return out, nil
		case !only: // one page as it is, so that a child's answer costs no more than another's
			out.More = true
			return out, nil
		}
		before = rows[len(rows)-1].At
	}
}
