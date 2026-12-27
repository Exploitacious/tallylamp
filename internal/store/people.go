package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

// Profile kinds.
const (
	Adult = "adult"
	Kid   = "kid"
)

// What a kid profile reaches.
const (
	SeesKids   = "kids"   // kids' channels, family and animated titles
	SeesFamily = "family" // everything that is not for adults only
)

// Screen trust levels: who is expected to hold this browser.
const (
	TrustPersonal = "personal"
	TrustShared   = "shared"
	TrustKid      = "kid"
)

// Source is the engine connection, secrets included. It never crosses the API.
type Source struct {
	URL      string `json:"url"`
	Username string `json:"username"`
	Password string `json:"password"`
	AdminURL string `json:"adminUrl,omitempty"`
	AdminKey string `json:"adminKey,omitempty"`
	// The TV app's own login, so that it can end our streams (docs/DISPATCHARR.md).
	TVUsername string `json:"tvUsername,omitempty"`
	TVPassword string `json:"tvPassword,omitempty"`
}

const sourceSetting = "source"

// Source reads the engine connection; false before setup.
func (s *Store) Source(ctx context.Context) (Source, bool, error) {
	var src Source
	ok, err := s.Setting(ctx, sourceSetting, &src)
	return src, ok, err
}

// SetSource replaces the engine connection.
func (s *Store) SetSource(ctx context.Context, src Source) error {
	return s.SetSetting(ctx, sourceSetting, src)
}

// PasswordHash is the household password's hash; false before setup.
func (s *Store) PasswordHash(ctx context.Context) (string, bool, error) {
	var h string
	err := s.row(ctx, "SELECT password FROM household WHERE id = 1", nil, &h)
	if errors.Is(err, ErrNotFound) {
		return "", false, nil
	}
	return h, err == nil, err
}

// SetPasswordHash replaces it. Screens that are signed in stay so.
func (s *Store) SetPasswordHash(ctx context.Context, hash string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "UPDATE household SET password = ? WHERE id = 1", hash); err != nil {
			return fmt.Errorf("store: household password: %w", err)
		}
		return nil
	})
}

// ErrAlreadySetUp is returned by Setup on a household that exists.
var ErrAlreadySetUp = errors.New("store: already set up")

// Setup creates the household, its first adult and the engine connection in one
// step.
func (s *Store) Setup(ctx context.Context, passwordHash string, first Profile, src Source) error {
	body, err := json.Marshal(src)
	if err != nil {
		return fmt.Errorf("store: source: %w", err)
	}
	now := s.now().Unix()
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO household (id, password, created) VALUES (1, ?, ?)", passwordHash, now)
		if err != nil {
			return fmt.Errorf("store: household: %w", err)
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return errors.Join(ErrAlreadySetUp, err)
		}
		if _, err := tx.ExecContext(ctx, insertProfile, first.ID, first.Name, first.Kind, first.Color, first.Sees, first.PINHash, now); err != nil {
			return fmt.Errorf("store: first profile: %w", err)
		}
		if _, err := tx.ExecContext(ctx, putSetting, sourceSetting, string(body)); err != nil {
			return fmt.Errorf("store: source: %w", err)
		}
		return nil
	})
}

// ---- profiles ----

// Profile is one person in the household.
type Profile struct {
	ID      string
	Name    string
	Kind    string // Adult or Kid
	Color   string
	Sees    string // SeesKids or SeesFamily; empty for adults
	PINHash string // empty: no PIN
	Created int64
}

const (
	insertProfile = "INSERT INTO profiles (id, name, kind, color, sees, pin, created) VALUES (?, ?, ?, ?, ?, ?, ?)"
	profileCols   = "SELECT id, name, kind, color, sees, pin, created FROM profiles"
)

func (p *Profile) fields() []any {
	return []any{&p.ID, &p.Name, &p.Kind, &p.Color, &p.Sees, &p.PINHash, &p.Created}
}

// Profiles lists everyone, oldest first.
func (s *Store) Profiles(ctx context.Context) ([]Profile, error) {
	var out []Profile
	err := s.query(ctx, func(r *sql.Rows) error {
		var p Profile
		if err := r.Scan(p.fields()...); err != nil {
			return err
		}
		out = append(out, p)
		return nil
	}, profileCols+" ORDER BY created, rowid")
	return out, err
}

// Profile reads one.
func (s *Store) Profile(ctx context.Context, id string) (Profile, error) {
	var p Profile
	err := s.row(ctx, profileCols+" WHERE id = ?", []any{id}, p.fields()...)
	return p, err
}

// CreateProfile adds a person.
func (s *Store) CreateProfile(ctx context.Context, p Profile) error {
	_, err := s.exec(ctx, insertProfile, p.ID, p.Name, p.Kind, p.Color, p.Sees, p.PINHash, s.now().Unix())
	return err
}

// UpdateProfile writes name, kind, color, reach and PIN. Changing the PIN clears its locks,
// and no screen has had the new one yet.
func (s *Store) UpdateProfile(ctx context.Context, p Profile) error {
	return s.touched(p.ID, s.tx(ctx, func(tx *sql.Tx) error {
		for _, table := range []string{"pin_tries", "pin_strangers"} {
			if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+` WHERE profile = ?1 AND EXISTS
				(SELECT 1 FROM profiles WHERE id = ?1 AND pin <> ?2)`, p.ID, p.PINHash); err != nil {
				return fmt.Errorf("store: wrong PINs: %w", err)
			}
		}
		res, err := tx.ExecContext(ctx, "UPDATE profiles SET name = ?, kind = ?, color = ?, sees = ?, pin = ? WHERE id = ?",
			p.Name, p.Kind, p.Color, p.Sees, p.PINHash, p.ID)
		if err != nil {
			return fmt.Errorf("store: profile: %w", err)
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return errors.Join(ErrNotFound, err)
		}
		return nil
	}))
}

// DeleteProfile removes a person and everything they saved.
func (s *Store) DeleteProfile(ctx context.Context, id string) error {
	return s.touched(id, s.execOne(ctx, "DELETE FROM profiles WHERE id = ?", id))
}

// PINTries is what wrong PINs for one person have led to, on one screen or on all the
// screens where theirs was never right.
type PINTries struct {
	Fails int   // since the last right one or lock
	Locks int   // since the last right one
	Until int64 // locked until then; when that is over, about when the last wrong one was
	Known bool  // it was right on this screen
}

// PINTries lists them for a screen, by profile.
func (s *Store) PINTries(ctx context.Context, screen string) (map[string]PINTries, error) {
	return s.pinTries(ctx, "SELECT profile, fails, locks, until, known FROM pin_tries WHERE screen = ?", screen)
}

// StrangerPINs lists what was typed on all the screens that never had it right, by profile.
// Signing such a screen out does not forget it.
func (s *Store) StrangerPINs(ctx context.Context) (map[string]PINTries, error) {
	return s.pinTries(ctx, "SELECT profile, fails, locks, until, 0 FROM pin_strangers")
}

func (s *Store) pinTries(ctx context.Context, q string, args ...any) (map[string]PINTries, error) {
	out := map[string]PINTries{}
	err := s.query(ctx, func(r *sql.Rows) error {
		var who string
		var t PINTries
		if err := r.Scan(&who, &t.Fails, &t.Locks, &t.Until, &t.Known); err != nil {
			return err
		}
		out[who] = t
		return nil
	}, q, args...)
	return out, err
}

// SetPINTries records them; a zero one forgets them.
func (s *Store) SetPINTries(ctx context.Context, screen, profile string, t PINTries) error {
	if t == (PINTries{}) {
		_, err := s.exec(ctx, "DELETE FROM pin_tries WHERE screen = ? AND profile = ?", screen, profile)
		return err
	}
	_, err := s.exec(ctx, `INSERT INTO pin_tries (screen, profile, fails, locks, until, known) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (screen, profile) DO UPDATE SET fails = excluded.fails, locks = excluded.locks, until = excluded.until, known = excluded.known`,
		screen, profile, t.Fails, t.Locks, t.Until, t.Known)
	return err
}

// SetStrangerPINs records what all the screens that never had it right have led to.
func (s *Store) SetStrangerPINs(ctx context.Context, profile string, t PINTries) error {
	_, err := s.exec(ctx, `INSERT INTO pin_strangers (profile, fails, locks, until) VALUES (?, ?, ?, ?)
		ON CONFLICT (profile) DO UPDATE SET fails = excluded.fails, locks = excluded.locks, until = excluded.until`,
		profile, t.Fails, t.Locks, t.Until)
	return err
}

// ---- devices (screens and their sessions) ----

// Device is one signed-in browser.
type Device struct {
	ID       string
	Name     string
	Kind     string // desktop, phone, tablet, tv
	Trust    string
	First    bool   // it always comes first on the line; never a kid's
	Private  bool   // what is watched on it is written nowhere; never a kid's
	Profile  string // empty until somebody is picked
	Created  int64
	LastSeen int64
	Renewed  int64 // when the cookie was last re-issued
	Locks    Locks // how it asks for a grown-up's PIN
	Open     Opened
}

const deviceCols = `SELECT id, name, kind, trust, comes_first, private, COALESCE(profile, ''), created, last_seen, renewed,
	COALESCE(l.minutes, 0), COALESCE(l.at_start, 0), COALESCE(l.settings, 0), open_until, open_key, open_key_until, door_until, closed
	FROM devices LEFT JOIN screen_locks l ON l.screen = id`

func (d *Device) fields() []any {
	return []any{&d.ID, &d.Name, &d.Kind, &d.Trust, &d.First, &d.Private, &d.Profile, &d.Created, &d.LastSeen, &d.Renewed,
		&d.Locks.Minutes, &d.Locks.Start, &d.Locks.Settings, &d.Open.Until, &d.Open.Key, &d.Open.KeyUntil, &d.Open.Door, &d.Open.Closed}
}

// CreateDevice stores a new session. tokenHash is all that is kept of the token.
func (s *Store) CreateDevice(ctx context.Context, d Device, tokenHash []byte) error {
	_, err := s.exec(ctx, `INSERT INTO devices (id, token, name, kind, trust, comes_first, profile, created, last_seen, renewed)
		VALUES (?, ?, ?, ?, ?, ?, NULLIF(?, ''), ?, ?, ?)`,
		d.ID, tokenHash, d.Name, d.Kind, d.Trust, d.First, d.Profile, d.Created, d.LastSeen, d.Renewed)
	return err
}

// DeviceByToken finds the session with this token hash.
func (s *Store) DeviceByToken(ctx context.Context, tokenHash []byte) (Device, error) {
	var d Device
	err := s.row(ctx, deviceCols+" WHERE token = ?", []any{tokenHash}, d.fields()...)
	return d, err
}

// Device reads one screen.
func (s *Store) Device(ctx context.Context, id string) (Device, error) {
	var d Device
	err := s.row(ctx, deviceCols+" WHERE id = ?", []any{id}, d.fields()...)
	return d, err
}

// Devices lists screens, most recently used first.
func (s *Store) Devices(ctx context.Context) ([]Device, error) {
	var out []Device
	err := s.query(ctx, func(r *sql.Rows) error {
		var d Device
		if err := r.Scan(d.fields()...); err != nil {
			return err
		}
		out = append(out, d)
		return nil
	}, deviceCols+" ORDER BY last_seen DESC, id")
	return out, err
}

// TouchDevice records use of a session.
func (s *Store) TouchDevice(ctx context.Context, id string, lastSeen, renewed int64) error {
	_, err := s.exec(ctx, "UPDATE devices SET last_seen = ?, renewed = ? WHERE id = ?", lastSeen, renewed, id)
	return err
}

// EditDevice renames a screen, and sets its trust and whether it comes first.
func (s *Store) EditDevice(ctx context.Context, id, name, trust string, first bool) error {
	// A screen that becomes a kid's is private no more.
	return s.execOne(ctx, "UPDATE devices SET name = ?1, trust = ?2, comes_first = ?3, private = private AND ?2 <> 'kid' WHERE id = ?4", name, trust, first, id)
}

// SetDevicePrivate turns watching privately on or off for a screen. ErrNotFound also for a
// kid's screen, which never has it.
func (s *Store) SetDevicePrivate(ctx context.Context, id string, on bool) error {
	return s.execOne(ctx, "UPDATE devices SET private = ?1 WHERE id = ?2 AND (?1 = 0 OR trust <> 'kid')", on, id)
}

// SetDeviceProfile picks who is using a screen.
func (s *Store) SetDeviceProfile(ctx context.Context, id, profile string) error {
	return s.execOne(ctx, "UPDATE devices SET profile = NULLIF(?, '') WHERE id = ?", profile, id)
}

// DeleteDevice ends a session.
func (s *Store) DeleteDevice(ctx context.Context, id string) error {
	return s.execOne(ctx, "DELETE FROM devices WHERE id = ?", id)
}

// DeleteOthers ends every session but one, and says which. The keys of other programs go too,
// and it says how many: one may have been made on a screen that is to be out.
func (s *Store) DeleteOthers(ctx context.Context, keep string) (gone []string, keys int, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, "DELETE FROM tokens")
		if err != nil {
			return fmt.Errorf("store: keys: %w", err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return fmt.Errorf("store: keys: %w", err)
		}
		keys = int(n)
		rows, err := tx.QueryContext(ctx, "DELETE FROM devices WHERE id <> ? RETURNING id", keep)
		if err != nil {
			return fmt.Errorf("store: sessions: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				return fmt.Errorf("store: sessions: %w", err)
			}
			gone = append(gone, id)
		}
		return rows.Err()
	})
	return gone, keys, err
}

// DeleteIdleDevices ends sessions not used since before.
func (s *Store) DeleteIdleDevices(ctx context.Context, before int64) error {
	_, err := s.exec(ctx, "DELETE FROM devices WHERE last_seen < ?", before)
	return err
}

// ---- prefs ----

// Prefs reads a profile's stored preferences into v; false when never saved.
func (s *Store) Prefs(ctx context.Context, profile string, v any) (bool, error) {
	var body string
	err := s.row(ctx, "SELECT body FROM prefs WHERE profile = ?", []any{profile}, &body)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal([]byte(body), v); err != nil {
		return false, fmt.Errorf("store: prefs: %w", err)
	}
	return true, nil
}

// SetPrefs saves a profile's preferences.
func (s *Store) SetPrefs(ctx context.Context, profile string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("store: prefs: %w", err)
	}
	_, err = s.exec(ctx, "INSERT INTO prefs (profile, body) VALUES (?, ?) ON CONFLICT (profile) DO UPDATE SET body = excluded.body", profile, string(b))
	return s.touched(profile, err)
}

// ---- other apps' device names ----

// DeviceName is a household's name for another app's device.
type DeviceName struct {
	Addr string
	Name string
	Seen int64
	// Asked: the grown-ups were asked what it is, and did not want to say.
	Asked bool
}

// DeviceNames lists them.
func (s *Store) DeviceNames(ctx context.Context) ([]DeviceName, error) {
	var out []DeviceName
	err := s.query(ctx, func(r *sql.Rows) error {
		var d DeviceName
		if err := r.Scan(&d.Addr, &d.Name, &d.Seen, &d.Asked); err != nil {
			return err
		}
		out = append(out, d)
		return nil
	}, "SELECT addr, name, seen, asked FROM device_names ORDER BY addr")
	return out, err
}

// SeeDevice notes that another app was seen at an address, so that an adult can give
// it a name.
func (s *Store) SeeDevice(ctx context.Context, addr string, seen int64) error {
	_, err := s.exec(ctx, `INSERT INTO device_names (addr, name, seen) VALUES (?, '', ?)
		ON CONFLICT (addr) DO UPDATE SET seen = max(seen, excluded.seen)`, addr, seen)
	return err
}

// LeaveDevice notes that nobody wants to say what a device is.
func (s *Store) LeaveDevice(ctx context.Context, addr string) error {
	_, err := s.exec(ctx, `INSERT INTO device_names (addr, name, asked) VALUES (?, '', 1) ON CONFLICT (addr) DO UPDATE SET asked = 1`, addr)
	return err
}

// SetDeviceName names an address; an empty name forgets it.
func (s *Store) SetDeviceName(ctx context.Context, addr, name string, seen int64) error {
	if name == "" {
		_, err := s.exec(ctx, "DELETE FROM device_names WHERE addr = ?", addr)
		return err
	}
	_, err := s.exec(ctx, `INSERT INTO device_names (addr, name, seen) VALUES (?, ?, ?)
		ON CONFLICT (addr) DO UPDATE SET name = excluded.name, seen = max(seen, excluded.seen)`, addr, name, seen)
	return err
}
