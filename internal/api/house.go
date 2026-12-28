package api

// Screens, remote control, the house log, curator corrections and reminders
// coming due.

import (
	"context"
	"errors"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/push"
	"github.com/Exploitacious/tallylamp/internal/store"
	"github.com/Exploitacious/tallylamp/internal/text"
)

func (s *Server) houseRoutes() {
	s.Handle("GET /api/screens", s.getScreens)
	s.Handle("PUT /api/screens/{id}", s.editScreen)
	s.Handle("DELETE /api/screens/{id}", s.revokeScreen)
	s.Handle("POST /api/screens/{id}/command", s.command)
	s.Handle("POST /api/titles/regroup", s.regroup("movie", "series"))
	s.Handle("POST /api/channels/regroup", s.regroup("live"))
	s.Handle("PUT /api/channels/{key}/first", s.setFirst)
	s.Handle("DELETE /api/channels/{key}/first", s.setFirst)
}

// ---- screens ----

func (s *Server) screens(ctx context.Context, who Who) ([]Screen, error) {
	devices, err := s.st.Devices(ctx)
	if err != nil {
		return nil, err
	}
	out := []Screen{}
	for _, d := range devices {
		v := Screen{ID: d.ID, Name: d.Name, Kind: d.Kind, Trust: d.Trust, First: d.First, LastSeen: d.LastSeen,
			Online: s.hub.Online(d.ID), This: d.ID == who.Screen.ID, Private: d.Private && d.ID == who.Screen.ID && who.Adult()}
		if s.parts.Playing != nil {
			v.Playing = s.parts.Playing.Playing(d.ID)
		}
		// A child doesn't learn what a grown-up's screen is playing unless they
		// could open it themselves.
		if v.Playing != nil && !who.Adult() {
			ok := false
			if s.parts.Catalog != nil {
				_, ok = s.parts.Catalog.Item(v.Playing.Key, who.Sees())
			}
			if !ok {
				v.Playing = nil
			}
		}
		if v.Playing != nil && s.shut(who, v.Playing.Key) && d.ID != who.Screen.ID {
			c := Veil(*v.Playing)
			v.Playing = &c
		}
		out = append(out, v)
	}
	// The card of what a screen plays was made for whoever is on that screen. Its place stays theirs; the marks
	// are those of whoever asks.
	var cards []*Card
	var places []*Progress
	for i := range out {
		if out[i].Playing != nil {
			c := *out[i].Playing
			out[i].Playing = &c
			cards, places = append(cards, &c), append(places, c.Progress)
		}
	}
	if err := s.markCards(ctx, who, cards); err != nil {
		return nil, err
	}
	for i, c := range cards {
		c.Progress = places[i]
	}
	return out, nil
}

func (s *Server) writeScreens(w http.ResponseWriter, r *http.Request, who Who) error {
	list, err := s.screens(r.Context(), who)
	if err != nil {
		return err
	}
	return WriteJSON(w, r, http.StatusOK, list)
}

func (s *Server) getScreens(w http.ResponseWriter, r *http.Request, who Who) error {
	return s.writeScreens(w, r, who)
}

func (s *Server) editScreen(w http.ResponseWriter, r *http.Request, who Who) error {
	var in ScreenEdit
	if err := ReadJSON(w, r, &in); err != nil {
		return err
	}
	if in.Trust != "" { // on a screen of their own nobody is asked for a PIN
		if err := s.keeper(who); err != nil {
			return err
		}
	}
	d, err := s.auth.EditScreen(r.Context(), r.PathValue("id"), in.Name, in.Trust, in.First)
	if err != nil {
		return err
	}
	if err := s.st.RenameScreenConfig(r.Context(), d.ID, d.Name); err != nil {
		return err
	}
	if d.Profile == "" {
		s.hub.SetProfile(d.ID, "", false)
		s.hub.ToScreen(d.ID, "changed", Changed{What: "locks"}) // nobody is on it now: it has to ask who is
	}
	s.hub.Broadcast("changed", Changed{What: "screens"})
	return s.writeScreens(w, r, who)
}

func (s *Server) revokeScreen(w http.ResponseWriter, r *http.Request, who Who) error {
	id := r.PathValue("id")
	if _, err := s.st.Device(r.Context(), id); err != nil {
		return err
	}
	if err := s.auth.SignOut(r.Context(), id); err != nil {
		return err
	}
	s.gone(id)
	if id == who.Screen.ID {
		s.setCookie(w, who.Client, "")
	}
	s.hub.Broadcast("changed", Changed{What: "screens"})
	return s.writeScreens(w, r, who)
}

var commands = []string{"play", "pause", "toggle", "seek", "stop", "volume", "key"}

func (s *Server) command(w http.ResponseWriter, r *http.Request, who Who) error {
	var c Command
	if err := ReadJSON(w, r, &c); err != nil {
		return err
	}
	switch {
	case !slices.Contains(commands, c.Do):
		return badRequest("A device can't do that.")
	case c.Do == "play" && (c.Target == nil || checkKey(c.Target.Key) != nil):
		return badRequest("Choose what to play.")
	case (c.Do == "seek" || c.Do == "volume") && c.Value == nil:
		return badRequest("Choose how far to skip.")
	case c.Do == "key" && (c.Key == "" || len(c.Key) > 24):
		return badRequest("Choose a button.")
	}
	d, err := s.st.Device(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	// A child drives their own screen and other children's, nothing else.
	if !who.Adult() {
		if d.ID != who.Screen.ID {
			// The TV stands for the room even when it was left on a child's profile.
			// A command there could stop it or take the line on its behalf.
			if d.First {
				return errNeedAdult
			}
			p, err := s.st.Profile(r.Context(), d.Profile)
			if err != nil && !errors.Is(err, store.ErrNotFound) {
				return err
			}
			if p.Kind != store.Kid {
				return errNeedAdult
			}
		}
		if c.Do == "play" {
			if _, err := s.snapshot(who, c.Target.Key); err != nil {
				return err
			}
		}
	}
	c.From = who.Screen.Name
	if !s.hub.Now(d.ID, "command", c) {
		return fail(http.StatusConflict, "screen_offline", d.Name+" isn't open right now.")
	}
	NoContent(w)
	return nil
}

// ---- curator corrections ----

var sourceID = regexp.MustCompile(`^(live|movie|series|episode):[0-9]{1,12}$`)

func (s *Server) regroup(kinds ...string) Handler {
	return func(w http.ResponseWriter, r *http.Request, who Who) error {
		var in Regroup
		if err := ReadJSON(w, r, &in); err != nil {
			return err
		}
		kind, _, _ := strings.Cut(string(in.Source), ":")
		if kind == "live" { // a row that is taken out of a locked channel is one of its own
			if err := s.keeper(who); err != nil {
				return err
			}
		}
		switch {
		case !sourceID.MatchString(string(in.Source)) || !slices.Contains(kinds, kind):
			return badRequest("That row can't be moved.")
		case in.Verb != "apart" && in.Verb != "join":
			return badRequest("Choose apart or join.")
		case in.Verb == "join" && checkKey(in.Key, "c:", "m:", "s:") != nil:
			return badRequest("Choose what to join it with.")
		}
		if in.Verb == "apart" {
			in.Key = ""
		}
		if err := s.st.SetRegroup(r.Context(), store.Regroup{Source: model.SourceID(in.Source), Verb: in.Verb, Key: in.Key}); err != nil {
			return err
		}
		if s.parts.Regrouped != nil {
			s.parts.Regrouped()
		}
		NoContent(w)
		return nil
	}
}

// setFirst keeps which variant of a channel is tried before the others; DELETE
// goes back to choosing by picture.
func (s *Server) setFirst(w http.ResponseWriter, r *http.Request, who Who) error {
	key := r.PathValue("key")
	if err := checkKey(key, "c:"); err != nil {
		return err
	}
	var in FirstVariant
	if r.Method == http.MethodPut {
		if err := ReadJSON(w, r, &in); err != nil {
			return err
		}
		if kind, _, _ := strings.Cut(string(in.Source), ":"); kind != "live" || !sourceID.MatchString(string(in.Source)) {
			return badRequest("That isn't a feed of a channel.")
		}
		if s.parts.Catalog != nil {
			if item, ok := s.parts.Catalog.Item(s.st.Resolve(key), who.Sees()); ok && !slices.Contains(item.Sources, in.Source) {
				return badRequest("That feed belongs to another channel.")
			}
		}
	}
	if err := s.st.SetFirstVariant(r.Context(), key, in.Source); err != nil {
		return err
	}
	NoContent(w)
	return nil
}

// ---- reminders ----

const (
	remindEvery = 15 * time.Second
	remindLate  = 10 * time.Minute
)

// Run does the server's timed work until ctx ends.
func (s *Server) Run(ctx context.Context) {
	tick := time.NewTicker(remindEvery)
	defer tick.Stop()
	for {
		if err := s.remind(ctx); err != nil && ctx.Err() == nil {
			s.log.Error("reminders", "err", err)
		}
		if err := s.warnExpiry(ctx); err != nil && ctx.Err() == nil {
			s.log.Error("the subscription's end", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// remind tells a person's screens about what is about to start. With none of
// their screens open it keeps trying until the program is well under way.
func (s *Server) remind(ctx context.Context) error {
	now := s.now()
	due, err := s.st.DueReminders(ctx, now)
	if err != nil {
		return err
	}
	for _, r := range due {
		start := time.Unix(r.Start, 0)
		if s.parts.Shut != nil && s.parts.Shut(ShutViewer, r.Channel) {
			r.Title = "A program on a locked channel" // it is said on every screen they are on
		}
		if now.Sub(start) <= remindLate {
			outside := 0
			if s.parts.Push != nil {
				body := "Starting now"
				if mins := int(math.Ceil(start.Sub(now).Minutes())); mins > 0 {
					body = "Starts in " + text.Length(mins)
				}
				outside = s.parts.Push.ToProfile(ctx, r.Profile, push.Note{Title: r.Title, Body: body, Path: "watch/" + s.st.Resolve(r.Channel),
					Tag: "remind " + r.Key, Until: start.Add(remindLate)})
			}
			if !s.hub.ProfileOnline(r.Profile) && outside == 0 {
				continue
			}
			say := r.Title + " is starting"
			if mins := int(math.Ceil(start.Sub(now).Minutes())); mins > 0 {
				say = r.Title + " starts in " + text.Length(mins)
			}
			s.hub.ToProfile(r.Profile, "", "notice", Notice{Say: say, Kind: "info",
				Action: &Action{ID: "watch", Label: "Watch", Target: &Target{Key: s.st.Resolve(r.Channel)}}})
		}
		if err := s.st.MarkReminderFired(ctx, r.Profile, r.Key); err != nil {
			return err
		}
	}
	return nil
}
