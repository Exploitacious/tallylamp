package auth

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/Exploitacious/tallylamp/internal/store"
)

// What the house locked asks for a grown-up's PIN:
//   - on every shared and every kid's screen, whoever is on it: nobody knows who sits there;
//   - for a kid anywhere. Only a grown-up on a screen of their own is let in without one;
//   - any grown-up's PIN will do, and wrong ones are counted as when somebody switches to them;
//   - it opens what it was typed for, the channels, the settings or the app, for as long as the screen
//     says. With "always ask" that is the one channel, long enough to begin it: what plays goes on,
//     and once the screen plays something else it asks again.
//   - whoever takes the screen after them has to ask again.
const (
	oneChannelFor = 2 * time.Minute
	doorFor       = 10 * time.Minute // the settings, where a PIN is good for one channel only
)

// What a PIN is typed for.
const (
	OpenChannels = "channels"
	OpenSettings = "settings"
	OpenApp      = "app"
)

// ErrNoPIN refuses a lock that nobody could open.
var ErrNoPIN = refuse(http.StatusConflict, "no_pin", "Set a PIN for an adult profile first, in Settings under Profiles.")

// Asks reports whether what the house locked needs a PIN on a screen, as things are.
func Asks(d store.Device, adult bool) bool { return d.Trust != store.TrustPersonal || !adult }

func running(until int64, now time.Time) bool { return until == store.UntilStart || until > now.Unix() }

// Shut reports whether it is closed there now, and which one channel is open all the same.
func Shut(d store.Device, adult bool, now time.Time) (shut bool, opened string) {
	if !Asks(d, adult) || running(d.Open.Until, now) {
		return false, ""
	}
	if running(d.Open.KeyUntil, now) {
		return true, d.Open.Key
	}
	return true, ""
}

// Door reports whether the settings are open on a screen: it does not ask, or it had a PIN.
func Door(d store.Device, now time.Time) bool { return !d.Locks.Settings || running(d.Open.Door, now) }

func withPIN(profiles []store.Profile) []store.Profile {
	return slices.DeleteFunc(slices.Clone(profiles), func(p store.Profile) bool { return p.Kind != store.Adult || p.PINHash == "" })
}

// HasPIN reports whether some grown-up has a PIN.
func (s *Service) HasPIN(ctx context.Context) (bool, error) {
	profiles, err := s.st.Profiles(ctx)
	return len(withPIN(profiles)) > 0, err
}

// Unlock opens something on a screen with a grown-up's PIN. key is what somebody pressed, for a
// screen that asks every time.
func (s *Service) Unlock(ctx context.Context, screen, what, key, pin string) (store.Device, error) {
	s.people.Lock()
	defer s.people.Unlock()
	d, err := s.st.Device(ctx, screen)
	if err != nil {
		return d, err
	}
	profiles, err := s.st.Profiles(ctx)
	if err != nil {
		return d, err
	}
	owners := withPIN(profiles)
	if len(owners) == 0 {
		return d, ErrNoPIN
	}
	// The wrong ones are counted for the first of them, whoever is on the screen: a count for each
	// person who can be picked there would be as many tries more.
	if err := s.checkPIN(ctx, d.ID, owners[0], owners, pin); err != nil {
		return d, err
	}
	now := s.now()
	until := int64(store.UntilStart)
	if d.Locks.Minutes >= 0 {
		until = now.Add(time.Duration(d.Locks.Minutes) * time.Minute).Unix()
	}
	switch o := &d.Open; {
	case what == OpenApp:
		o.Closed = false
	case what == OpenSettings && d.Locks.Minutes == 0:
		o.Door = now.Add(doorFor).Unix()
	case what == OpenSettings:
		o.Door = until
	case d.Locks.Minutes == 0:
		o.Key, o.KeyUntil = key, now.Add(oneChannelFor).Unix()
	default:
		o.Until = until
	}
	return d, s.st.SetOpened(ctx, d.ID, d.Open)
}

// Left closes the one thing a PIN had opened on a screen that asks every time, now that the screen has gone on to something
// else: whoever comes back to it is asked again. It says whether there was anything to close.
func (s *Service) Left(ctx context.Context, screen, key string) (bool, error) {
	s.people.Lock()
	defer s.people.Unlock()
	d, err := s.st.Device(ctx, screen)
	if err != nil || key == "" || d.Open.Key != key {
		return false, err
	}
	d.Open.Key, d.Open.KeyUntil = "", 0
	return true, s.st.SetOpened(ctx, d.ID, d.Open)
}

// Relock closes what a PIN has opened on a screen: the settings alone, or everything.
func (s *Service) Relock(ctx context.Context, d store.Device, what string) (store.Device, error) {
	if what == OpenSettings {
		d.Open.Door = 0
	} else {
		d.Open = store.Opened{Closed: d.Open.Closed}
	}
	return d, s.st.SetOpened(ctx, d.ID, d.Open)
}

// Started is called when the app begins on a screen: what was open until then is closed, and the app
// itself is where the screen says so.
func (s *Service) Started(ctx context.Context, d store.Device) (store.Device, error) {
	o := d.Open
	if o.Until == store.UntilStart {
		o.Until = 0
	}
	if o.Door == store.UntilStart {
		o.Door = 0
	}
	if o.Closed = d.Locks.Start; o == d.Open {
		return d, nil
	}
	d.Open = o
	return d, s.st.SetOpened(ctx, d.ID, o)
}

// SetLocks keeps how a screen asks. Whoever turns the lock on locally is already in the
// settings. A change from another screen grants nobody on this one that time.
func (s *Service) SetLocks(ctx context.Context, screen, by string, l store.Locks) (store.Device, error) {
	if !slices.Contains([]int{store.UntilStart, 0, 10, 30, 60, 120}, l.Minutes) {
		return store.Device{}, refuse(http.StatusBadRequest, "bad_minutes", "Choose one channel, 10 minutes, 30 minutes, 1 hour, 2 hours or until the app restarts.")
	}
	s.people.Lock()
	defer s.people.Unlock()
	d, err := s.st.Device(ctx, screen)
	if err != nil {
		return d, err
	}
	if l.Start || l.Settings {
		if has, err := s.HasPIN(ctx); err != nil {
			return d, err
		} else if !has {
			return d, ErrNoPIN
		}
	}
	if err := s.st.SetLocks(ctx, screen, l); err != nil {
		return d, err
	}
	door := d.Open.Door
	if l.Settings && !d.Locks.Settings {
		door = 0
		if screen == by {
			door = s.now().Add(doorFor).Unix()
		}
	}
	d.Locks, d.Open = l, store.Opened{Door: door, Closed: d.Open.Closed && l.Start}
	return d, s.st.SetOpened(ctx, screen, d.Open)
}
