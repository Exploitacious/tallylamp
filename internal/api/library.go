package api

// A person's own things: favorites, watchlist, watched marks, places, teams,
// reminders, lists, hidden channels and history.

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Exploitacious/tallylamp/internal/store"
)

func (s *Server) libraryRoutes() {
	s.Handle("PUT /api/favorites", s.orderFavorites)
	s.Handle("PUT /api/favorites/{key...}", s.save("favorites", s.st.AddFavorite, "c:"))
	s.Handle("DELETE /api/favorites/{key...}", s.unsave("favorites", s.st.RemoveFavorite))
	s.Handle("PUT /api/watchlist/{key...}", s.save("watchlist", s.st.AddWatch, "m:", "s:"))
	s.Handle("DELETE /api/watchlist/{key...}", s.unsave("watchlist", s.st.RemoveWatch))
	s.Handle("PUT /api/hidden", s.hideMany)
	s.Handle("PUT /api/hidden/{key...}", s.save("hidden", s.st.Hide, hideable...))
	s.Handle("DELETE /api/hidden/{key...}", s.unsave("hidden", s.st.Unhide))
	s.Handle("PUT /api/taste/{key...}", s.judge)
	s.Handle("DELETE /api/taste/{key...}", s.unsave("taste", s.st.Unjudge))
	s.Handle("DELETE /api/taste", s.forgetVerdicts)
	s.Handle("PUT /api/follows/{key...}", s.follow)
	s.Handle("DELETE /api/follows/{key...}", s.unsave("follows", s.st.Unfollow))
	s.Handle("PUT /api/seen", s.markMany)
	s.Handle("PUT /api/seen/{key...}", s.markSeen(true))
	s.Handle("DELETE /api/seen/{key...}", s.markSeen(false))
	s.Handle("DELETE /api/progress/{key...}", s.unsave("progress", s.st.RemoveProgress))
	s.Handle("GET /api/reminders", s.getReminders)
	s.Handle("PUT /api/reminders/{key...}", s.putReminder)
	s.Handle("DELETE /api/reminders/{key...}", s.unsave("reminders", s.st.DeleteReminder))
	s.Handle("GET /api/lists", s.getLists)
	s.Handle("POST /api/lists", s.saveList)
	s.Handle("PUT /api/lists/{id}", s.saveList)
	s.Handle("DELETE /api/lists/{id}", s.deleteList)
	s.Handle("GET /api/history", s.history)
	s.Handle("DELETE /api/history", s.clearHistory)
	s.Handle("DELETE /api/history/{id}", s.deleteHistory)
}

// hideable is what somebody can take out of their lists: a channel, a provider's group, a list that is there
// by itself, and a genre or collection of movies or shows.
var hideable = []string{"c:", "group:", "scope:", "films:", "shows:"}

const (
	maxKeys  = 2000
	maxHides = 20_000 // "hide all" of a large list
	maxMarks = 1000   // fits in maxBody
)

// checkKey refuses anything that could not be a key of one of the given kinds.
func checkKey(key string, kinds ...string) error {
	if key == "" || len(key) > 300 || !utf8.ValidString(key) || strings.ContainsFunc(key, unicode.IsControl) {
		return badRequest("That isn't a key.")
	}
	if len(kinds) > 0 && !slices.ContainsFunc(kinds, func(k string) bool { return strings.HasPrefix(key, k) && len(key) > len(k) }) {
		return badRequest("That can't be saved here.")
	}
	return nil
}

var errNotYours = fail(http.StatusNotFound, "not_found", "That isn't here.")

// snapshot looks a key up for this viewer and returns what to keep of it. A
// child can only save what the catalog shows them; an adult can save a key the
// catalog doesn't know yet (it may still be loading).
func (s *Server) snapshot(who Who, key string) (store.Snap, error) {
	if s.parts.Catalog == nil || strings.HasPrefix(key, "group:") {
		return store.Snap{Title: strings.TrimPrefix(key, "group:")}, nil
	}
	if kind, _, _ := strings.Cut(key, ":"); kind == "scope" || kind == "films" || kind == "shows" {
		return store.Snap{}, nil // a word of ours: its name is where it is shown
	}
	item, ok := s.parts.Catalog.Item(s.st.Resolve(key), who.Sees())
	if !ok {
		if !who.Adult() {
			return store.Snap{}, errNotYours
		}
		return store.Snap{}, nil
	}
	return SnapOf(item), nil
}

// SnapOf is what to keep of an item with something a person saved.
func SnapOf(item Item) store.Snap {
	c := item.Card
	return store.Snap{Kind: c.Kind, Title: c.Title, Sub: c.Sub, Year: c.Year, Poster: c.Poster, Wide: c.Wide,
		Logo: c.Logo, Tone: c.Tone, Hue: c.Hue, Sources: item.Sources}
}

// allowed reports whether this viewer may still be shown a saved key: a
// profile can turn into a child's after things were saved on it.
func (s *Server) allowed(who Who, key string) bool {
	if who.Adult() || s.parts.Catalog == nil {
		return true
	}
	_, ok := s.parts.Catalog.Item(key, who.Sees())
	return ok
}

// card shows a saved key: the catalog's card, else the snapshot.
func (s *Server) card(who Who, key string, snap store.Snap) Card {
	if s.shutSaved(who, key, snap) {
		c := Card{Key: key, Kind: snap.Kind, Title: snap.Title, Logo: snap.Logo, Hue: snap.Hue}
		if s.parts.Catalog != nil {
			if item, ok := s.parts.Catalog.Item(key, who.Sees()); ok {
				c = item.Card
			}
		}
		return Veil(c)
	}
	if s.parts.Catalog != nil {
		if item, ok := s.parts.Catalog.Item(key, who.Sees()); ok {
			return item.Card
		}
	}
	return Card{Key: key, Kind: snap.Kind, Title: snap.Title, Sub: snap.Sub, Year: snap.Year, Poster: snap.Poster,
		Wide: snap.Wide, Logo: snap.Logo, Tone: snap.Tone, Hue: snap.Hue}
}

func (s *Server) done(w http.ResponseWriter, who Who, what, key string) error {
	s.changed(who, what, key)
	NoContent(w)
	return nil
}

type (
	saver   func(ctx context.Context, profile, key string, snap store.Snap) error
	unsaver func(ctx context.Context, profile, key string) error
)

func (s *Server) save(what string, put saver, kinds ...string) Handler {
	return func(w http.ResponseWriter, r *http.Request, who Who) error {
		key := r.PathValue("key")
		if err := checkKey(key, kinds...); err != nil {
			return err
		}
		snap, err := s.snapshot(who, key)
		if err != nil {
			return err
		}
		if err := put(r.Context(), who.Profile.ID, key, snap); err != nil {
			return err
		}
		return s.done(w, who, what, key)
	}
}

func (s *Server) unsave(what string, remove unsaver) Handler {
	return func(w http.ResponseWriter, r *http.Request, who Who) error {
		key := r.PathValue("key")
		if err := checkKey(key); err != nil {
			return err
		}
		if err := remove(r.Context(), who.Profile.ID, key); err != nil {
			return err
		}
		return s.done(w, who, what, key)
	}
}

// hideMany hides or brings back many things at once.
func (s *Server) hideMany(w http.ResponseWriter, r *http.Request, who Who) error {
	var in HideRequest
	if err := readJSON(w, r, &in, maxHides*80); err != nil {
		return err
	}
	if len(in.Keys) == 0 || len(in.Keys) > maxHides {
		return badRequest("Say which ones, 20,000 at most.")
	}
	items := make([]store.Item, len(in.Keys))
	for i, key := range in.Keys {
		if err := checkKey(key, hideable...); err != nil {
			return err
		}
		snap, err := s.snapshot(who, key)
		if err != nil {
			return err
		}
		items[i] = store.Item{Key: key, Snap: snap}
	}
	if err := s.st.HideMany(r.Context(), who.Profile.ID, items, in.Hidden); err != nil {
		return err
	}
	return s.done(w, who, "hidden", "")
}

// judge takes in what somebody says about a film or a show.
func (s *Server) judge(w http.ResponseWriter, r *http.Request, who Who) error {
	key := r.PathValue("key")
	if err := checkKey(key, "m:", "s:"); err != nil {
		return err
	}
	if strings.Contains(key, "/") {
		return badRequest("Say it about the show, not about an episode.")
	}
	var in TasteChoice
	if err := ReadJSON(w, r, &in); err != nil {
		return err
	}
	if in.Verdict != "more" && in.Verdict != "less" {
		return badRequest("The verdict is more or less.")
	}
	snap, err := s.snapshot(who, key)
	if err != nil {
		return err
	}
	if err := s.st.Judge(r.Context(), who.Profile.ID, key, in.Verdict == "less", snap); err != nil {
		return err
	}
	return s.done(w, who, "taste", key)
}

func (s *Server) forgetVerdicts(w http.ResponseWriter, r *http.Request, who Who) error {
	if err := s.st.ForgetVerdicts(r.Context(), who.Profile.ID); err != nil {
		return err
	}
	return s.done(w, who, "taste", "")
}

func (s *Server) orderFavorites(w http.ResponseWriter, r *http.Request, who Who) error {
	var in KeyOrder
	if err := ReadJSON(w, r, &in); err != nil {
		return err
	}
	if len(in.Keys) > maxKeys {
		return badRequest("That is too many favorites.")
	}
	if err := s.st.OrderFavorites(r.Context(), who.Profile.ID, in.Keys); err != nil {
		return err
	}
	return s.done(w, who, "favorites", "")
}

// markMany marks a list of keys. They are saved one by one: when one fails the
// ones before it stand, and marking again changes nothing.
func (s *Server) markMany(w http.ResponseWriter, r *http.Request, who Who) error {
	var in SeenRequest
	if err := ReadJSON(w, r, &in); err != nil {
		return err
	}
	if len(in.Keys) == 0 || len(in.Keys) > maxMarks {
		return badRequest("Say which ones, 1,000 at most.")
	}
	for _, key := range in.Keys {
		if err := s.mark(r.Context(), who, key, in.Seen); err != nil {
			return err
		}
	}
	return s.done(w, who, "seen", "")
}

func (s *Server) markSeen(seen bool) Handler {
	return func(w http.ResponseWriter, r *http.Request, who Who) error {
		key := r.PathValue("key")
		if err := s.mark(r.Context(), who, key, seen); err != nil {
			return err
		}
		return s.done(w, who, "seen", key)
	}
}

func (s *Server) mark(ctx context.Context, who Who, key string, seen bool) error {
	if err := checkKey(key, "m:", "s:", "r:"); err != nil {
		return err
	}
	// A season or episode is looked up by its show.
	about := key
	if i := strings.IndexByte(key, '/'); i > 0 && strings.HasPrefix(key, "s:") {
		about = key[:i]
	}
	snap, err := s.snapshot(who, about)
	if err != nil {
		return err
	}
	return s.st.MarkSeen(ctx, who.Profile.ID, key, seen, snap)
}

// teamName makes a readable name from "t:nhl:new-york-rangers".
func teamName(key string) string {
	words := strings.Split(key[strings.LastIndexByte(key, ':')+1:], "-")
	for i, word := range words {
		if r, n := utf8.DecodeRuneInString(word); n > 0 {
			words[i] = string(unicode.ToUpper(r)) + word[n:]
		}
	}
	return strings.Join(words, " ")
}

func (s *Server) follow(w http.ResponseWriter, r *http.Request, who Who) error {
	key := r.PathValue("key")
	if err := checkKey(key, "t:"); err != nil {
		return err
	}
	// A team is a name, not a catalog row: it can be followed off season.
	snap := store.Snap{Kind: "team", Title: teamName(key)}
	if s.parts.Catalog != nil {
		if item, ok := s.parts.Catalog.Item(key, who.Sees()); ok {
			snap.Title = item.Card.Title
		}
	}
	if err := s.st.Follow(r.Context(), who.Profile.ID, key, snap); err != nil {
		return err
	}
	return s.done(w, who, "follows", key)
}

// getReminders lists what is still ahead: what has begun needs no mark any more.
func (s *Server) getReminders(w http.ResponseWriter, r *http.Request, who Who) error {
	all, err := s.st.Reminders(r.Context(), who.Profile.ID)
	if err != nil {
		return err
	}
	now := s.now().Unix()
	out := []Reminder{}
	for _, m := range all {
		if s.shut(who, m.Channel) {
			m.Title = SayLocked
		}
		if m.Start > now && s.allowed(who, m.Channel) {
			out = append(out, Reminder{Key: m.Key, Channel: m.Channel, Start: m.Start, Title: m.Title, Before: m.Lead})
		}
	}
	return WriteJSON(w, r, http.StatusOK, out)
}

func (s *Server) putReminder(w http.ResponseWriter, r *http.Request, who Who) error {
	key := r.PathValue("key")
	if err := checkKey(key); err != nil {
		return err
	}
	var in ReminderRequest
	if err := ReadJSON(w, r, &in); err != nil {
		return err
	}
	if err := checkKey(in.Channel, "c:", "e:"); err != nil {
		return err
	}
	now := s.now()
	in.Title = strings.TrimSpace(in.Title)
	switch {
	case in.Title == "" || len(in.Title) > 300:
		return badRequest("A reminder needs a title.")
	case in.Start < now.Add(-time.Hour).Unix() || in.Start > now.AddDate(0, 0, 60).Unix():
		return badRequest("A reminder is for something in the next two months.")
	case in.Before < 0 || in.Before > 720:
		return badRequest("Warning time runs from 0 to 720 minutes.")
	}
	snap, err := s.snapshot(who, in.Channel)
	if err != nil {
		return err
	}
	err = s.st.SetReminder(r.Context(), store.Reminder{Profile: who.Profile.ID, Key: key, Channel: in.Channel,
		Title: in.Title, Start: in.Start, Lead: in.Before, Snap: snap})
	if err != nil {
		return err
	}
	return s.done(w, who, "reminders", key)
}

// ---- lists ----

func listScope(l store.List) Scope {
	keys := make([]string, len(l.Items))
	for i, it := range l.Items {
		keys[i] = it.Key
	}
	return Scope{ID: "list:" + strconv.FormatInt(l.ID, 10), Name: l.Name, Kind: "personal", Count: len(l.Items), Keys: keys}
}

// listID takes "4" or the scope id "list:4".
func listID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimPrefix(r.PathValue("id"), "list:"), 10, 64)
	if err != nil || id <= 0 {
		return 0, errNotYours
	}
	return id, nil
}

func (s *Server) getLists(w http.ResponseWriter, r *http.Request, who Who) error {
	lists, err := s.st.Lists(r.Context(), who.Profile.ID)
	if err != nil {
		return err
	}
	out := []Scope{}
	for _, l := range lists {
		out = append(out, listScope(l))
	}
	return WriteJSON(w, r, http.StatusOK, out)
}

func (s *Server) saveList(w http.ResponseWriter, r *http.Request, who Who) error {
	var id int64
	if r.Method == http.MethodPut {
		var err error
		if id, err = listID(r); err != nil {
			return err
		}
	}
	var in ListRequest
	if err := ReadJSON(w, r, &in); err != nil {
		return err
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 60 || strings.ContainsFunc(in.Name, unicode.IsControl) {
		return badRequest("Give the list a name of up to 60 characters.")
	}
	if len(in.Keys) > maxKeys {
		return badRequest("That is too many channels for one list.")
	}
	var items []store.Item
	seen := map[string]bool{}
	for _, key := range in.Keys {
		if err := checkKey(key, "c:"); err != nil {
			return err
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		snap, err := s.snapshot(who, key)
		if err != nil {
			return err
		}
		items = append(items, store.Item{Key: key, Snap: snap})
	}
	id, err := s.st.SaveList(r.Context(), who.Profile.ID, id, in.Name, items)
	if err != nil {
		return err
	}
	s.changed(who, "lists", "list:"+strconv.FormatInt(id, 10))
	return WriteJSON(w, r, http.StatusOK, listScope(store.List{ID: id, Name: in.Name, Items: items}))
}

func (s *Server) deleteList(w http.ResponseWriter, r *http.Request, who Who) error {
	id, err := listID(r)
	if err != nil {
		return err
	}
	if err := s.st.DeleteList(r.Context(), who.Profile.ID, id); err != nil {
		return err
	}
	return s.done(w, who, "lists", "list:"+strconv.FormatInt(id, 10))
}

// ---- history ----

const historyPage = 60

func (s *Server) history(w http.ResponseWriter, r *http.Request, who Who) error {
	var before int64
	if q := r.URL.Query().Get("before"); q != "" {
		var err error
		if before, err = strconv.ParseInt(q, 10, 64); err != nil || before < 0 {
			return badRequest("before is a time in seconds.")
		}
	}
	rows, more, err := s.st.History(r.Context(), who.Profile.ID, before, historyPage)
	if err != nil {
		return err
	}
	out := History{Items: []HistoryItem{}, More: more}
	for _, row := range rows {
		if !s.allowed(who, row.Key) {
			continue
		}
		card := s.card(who, row.Key, row.Snap)
		if card.Play == nil {
			card.Play = &Target{Key: row.Key}
		}
		out.Items = append(out.Items, HistoryItem{ID: row.ID, At: row.At, Secs: row.Secs, Card: card, Where: row.Place})
	}
	return WriteJSON(w, r, http.StatusOK, out)
}

func (s *Server) clearHistory(w http.ResponseWriter, r *http.Request, who Who) error {
	if err := s.st.ClearHistory(r.Context(), who.Profile.ID); err != nil {
		return err
	}
	return s.done(w, who, "history", "")
}

func (s *Server) deleteHistory(w http.ResponseWriter, r *http.Request, who Who) error {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return errNotYours
	}
	if err := s.st.DeleteHistory(r.Context(), who.Profile.ID, id); err != nil {
		return err
	}
	return s.done(w, who, "history", "")
}
