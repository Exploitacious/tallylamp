package api

// A grown-up's PIN on a screen: for what the house locked, for the settings, and for the app
// itself. Who has to give one, and for how long it is good, is internal/auth/locks.go.

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/Exploitacious/tallylamp/internal/auth"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
)

func (s *Server) lockRoutes() {
	s.Handle("POST /api/unlock", s.unlock)
	s.Handle("DELETE /api/unlock", s.relock)
	s.Handle("PUT /api/screens/{id}/locks", s.putLocks)
}

var (
	errClosed = fail(http.StatusForbidden, "app_locked", "This device asks for an adult PIN before it opens.")
	// ErrDoor asks for the PIN before something is changed that a child on a shared screen must not
	// change: the settings, where the screen asks for one, and everywhere what would open a lock.
	ErrDoor = fail(http.StatusForbidden, "settings_locked", "Enter an adult PIN on this device to do this.")
)

// known fills in what a PIN has opened on the screen of whoever asks. An app that waits for one has
// nobody on it.
func (s *Server) known(who *Who) {
	now := s.now()
	who.Shut, who.Opened = auth.Shut(who.Screen, who.Adult(), now)
	who.Door = who.Screen.Open.Door == store.UntilStart || who.Screen.Open.Door > now.Unix()
	if who.Closed = who.Screen.Open.Closed; who.Closed {
		who.Profile = nil
	}
}

// Keeps reports whether whoever asks may change what is locked: they need no PIN for it, or have
// just given one.
func (w Who) Keeps() bool { return !w.Shut || w.Door }

// keeper refuses to change something that would open a lock.
func (s *Server) keeper(who Who) error {
	if s.locked() && !who.Keeps() {
		return ErrDoor
	}
	return nil
}

func (s *Server) locked() bool { return s.parts.Locked != nil && s.parts.Locked() }

// shut reports whether something is locked and closed to whoever asks.
func (s *Server) shut(who Who, key string) bool {
	return who.Shut && s.parts.Shut != nil && s.parts.Shut(who.Viewer(), key)
}

// shutSaved is shut for something that was saved with snap. A game is in no list the day after, and a recording may be
// deleted: then the rows it was on tell whether its name is that of something on a locked channel.
func (s *Server) shutSaved(who Who, key string, snap store.Snap) bool {
	if s.shut(who, key) {
		return true
	}
	if !who.Shut || s.parts.Catalog == nil || len(snap.Sources) == 0 || !strings.HasPrefix(key, "e:") && !strings.HasPrefix(key, "r:") {
		return false
	}
	if _, here := s.parts.Catalog.Item(key, who.Sees()); here {
		return false
	}
	return !slices.ContainsFunc(snap.Sources, func(src model.SourceID) bool { return !s.shut(who, string(src)) })
}

// SayLocked stands where the name of something is that is on a locked channel.
const SayLocked = "Locked"

// Veil takes out of a card what a locked channel keeps to itself. The channel is no secret, what is on is.
func Veil(c Card) Card {
	if c.Kind == "channel" {
		c.On, c.Lock = nil, LockShut
		return c
	}
	return Card{Key: c.Key, Kind: c.Kind, Title: SayLocked, Lock: LockShut}
}

func (s *Server) lockState(ctx context.Context, who Who) (*Locks, error) {
	d := who.Screen
	has, err := s.auth.HasPIN(ctx)
	if err != nil {
		return nil, err
	}
	l := &Locks{LockRules: LockRules{Minutes: d.Locks.Minutes, Start: d.Locks.Start, Settings: d.Locks.Settings},
		Asks: auth.Asks(d, who.Adult()), Door: !d.Locks.Settings || who.Door, PIN: has, Any: s.locked(), Closed: who.Closed}
	if l.Asks && !who.Shut {
		l.Open, l.Until = true, max(d.Open.Until, 0)
	}
	if who.Opened != "" {
		l.KeyUntil = d.Open.KeyUntil
	}
	if d.Locks.Settings && who.Door {
		l.DoorUntil = max(d.Open.Door, 0)
	}
	return l, nil
}

func (s *Server) writeLocks(w http.ResponseWriter, r *http.Request, who Who) error {
	l, err := s.lockState(r.Context(), who)
	if err != nil {
		return err
	}
	return WriteJSON(w, r, http.StatusOK, l)
}

// again looks at a screen anew after something about it has changed.
func (s *Server) again(ctx context.Context, who *Who, d store.Device) error {
	who.Screen = d
	if err := s.pick(ctx, who); err != nil {
		return err
	}
	profile := ""
	if who.Profile != nil {
		profile = who.Profile.ID
	}
	s.hub.SetProfile(d.ID, profile, who.Adult())
	return nil
}

func (s *Server) unlock(w http.ResponseWriter, r *http.Request, who Who) error {
	var in Unlock
	if err := ReadJSON(w, r, &in); err != nil {
		return err
	}
	if in.What == "" {
		in.What = auth.OpenChannels
	}
	switch {
	case !slices.Contains([]string{auth.OpenChannels, auth.OpenSettings, auth.OpenApp}, in.What):
		return badRequest("Choose what to unlock: channels, settings or the app.")
	case who.Closed && in.What != auth.OpenApp:
		return errClosed
	case in.Key != "":
		if err := checkKey(in.Key, "c:", "e:", "r:"); err != nil {
			return err
		}
	case in.What == auth.OpenChannels && who.Screen.Locks.Minutes == 0:
		return badRequest("This device asks every time. Choose what to open.")
	}
	d, err := s.auth.Unlock(r.Context(), who.Screen.ID, in.What, s.st.Resolve(in.Key), in.PIN)
	if err != nil {
		return err
	}
	if err := s.again(r.Context(), &who, d); err != nil {
		return err
	}
	return s.writeLocks(w, r, who)
}

func (s *Server) relock(w http.ResponseWriter, r *http.Request, who Who) error {
	what := r.URL.Query().Get("what")
	if what != "" && what != auth.OpenSettings {
		return badRequest("The settings alone can be closed, or everything.")
	}
	d, err := s.auth.Relock(r.Context(), who.Screen, what)
	if err != nil {
		return err
	}
	if err := s.again(r.Context(), &who, d); err != nil {
		return err
	}
	return s.writeLocks(w, r, who)
}

func (s *Server) putLocks(w http.ResponseWriter, r *http.Request, who Who) error {
	if err := s.keeper(who); err != nil {
		return err
	}
	d, err := s.st.Device(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	in := LockRules{Minutes: d.Locks.Minutes, Start: d.Locks.Start, Settings: d.Locks.Settings} // what is left out stays
	if err := ReadJSON(w, r, &in); err != nil {
		return err
	}
	if d, err = s.auth.SetLocks(r.Context(), d.ID, who.Screen.ID, store.Locks{Minutes: in.Minutes, Start: in.Start, Settings: in.Settings}); err != nil {
		return err
	}
	if d.ID == who.Screen.ID {
		who.Screen = d
		s.known(&who)
	} else {
		s.hub.ToScreen(d.ID, "changed", Changed{What: "locks"})
	}
	return WriteJSON(w, r, http.StatusOK, LockRules{Minutes: in.Minutes, Start: in.Start, Settings: in.Settings})
}

// started is told by an app that has just begun: GET /api/boot?start=1.
func (s *Server) started(ctx context.Context, who *Who) error {
	if !who.SignedIn() {
		return nil
	}
	d, err := s.auth.Started(ctx, who.Screen)
	if err != nil || d.Open == who.Screen.Open {
		return err
	}
	if d.Open.Closed && s.parts.ScreenGone != nil {
		s.parts.ScreenGone(who.Screen.ID) // it tuned before it heard of the PIN. Nothing plays behind that, and no line is held for it
	}
	return s.again(ctx, who, d)
}

// ShutViewer is somebody no PIN has let in, for asking what is locked at all.
var ShutViewer = model.Viewer{Shut: true}
