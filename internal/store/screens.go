package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ErrStale means that somebody else wrote since what the writer holds was read.
var ErrStale = errors.New("store: changed since it was read")

// ScreenConfig is what the app on one screen keeps for it.
type ScreenConfig struct {
	Screen  string
	Name    string // of the screen
	Kind    string
	Rev     int64
	Body    string // a JSON object, as the app wrote it
	Updated int64
	Gone    bool // the screen is not signed in (set by ScreenConfigs)
}

// ScreenConfig reads one screen's settings; ErrNotFound when it never saved any.
func (s *Store) ScreenConfig(ctx context.Context, screen string) (ScreenConfig, error) {
	c := ScreenConfig{Screen: screen}
	err := s.row(ctx, "SELECT name, kind, rev, body, updated FROM screen_config WHERE screen = ?", []any{screen},
		&c.Name, &c.Kind, &c.Rev, &c.Body, &c.Updated)
	return c, err
}

// ScreenConfigs lists whose settings are kept, without the settings, last written first.
func (s *Store) ScreenConfigs(ctx context.Context) ([]ScreenConfig, error) {
	var out []ScreenConfig
	err := s.query(ctx, func(r *sql.Rows) error {
		var c ScreenConfig
		if err := r.Scan(&c.Screen, &c.Name, &c.Kind, &c.Updated, &c.Gone); err != nil {
			return err
		}
		out = append(out, c)
		return nil
	}, `SELECT c.screen, COALESCE(d.name, c.name), COALESCE(d.kind, c.kind), c.updated, d.id IS NULL
		FROM screen_config c LEFT JOIN devices d ON d.id = c.screen ORDER BY c.updated DESC, c.screen`)
	return out, err
}

// SaveScreenConfig writes a screen's settings over the revision the writer read, 0 when there
// were none; ErrStale when that is not the one there is. It returns them as they are now.
func (s *Store) SaveScreenConfig(ctx context.Context, c ScreenConfig, over int64) (ScreenConfig, error) {
	now := s.now()
	// A clock that was set back must not bring a revision back that somebody may still hold.
	c.Rev, c.Updated = max(over+1, now.UnixMilli()), now.Unix()
	var n int64
	var err error
	if over == 0 {
		n, err = s.exec(ctx, `INSERT INTO screen_config (screen, name, kind, rev, body, updated) VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT (screen) DO NOTHING`, c.Screen, c.Name, c.Kind, c.Rev, c.Body, c.Updated)
	} else {
		n, err = s.exec(ctx, "UPDATE screen_config SET name = ?, kind = ?, rev = ?, body = ?, updated = ? WHERE screen = ? AND rev = ?",
			c.Name, c.Kind, c.Rev, c.Body, c.Updated, c.Screen, over)
	}
	switch {
	case err != nil:
		return ScreenConfig{}, fmt.Errorf("store: a screen's settings: %w", err)
	case n == 0:
		return ScreenConfig{}, ErrStale
	}
	return c, nil
}

// RenameScreenConfig keeps the name a screen goes by with its settings, for when it is gone.
func (s *Store) RenameScreenConfig(ctx context.Context, screen, name string) error {
	_, err := s.exec(ctx, "UPDATE screen_config SET name = ? WHERE screen = ?", name, screen)
	return err
}

// DeleteScreenConfig forgets a screen's settings; there may be none.
func (s *Store) DeleteScreenConfig(ctx context.Context, screen string) error {
	_, err := s.exec(ctx, "DELETE FROM screen_config WHERE screen = ?", screen)
	return err
}

// screenKeeps is how many of its recent channels a screen keeps.
const screenKeeps = 20

// SaveScreenChannel notes that a screen watched a channel; it becomes its last one. A screen
// that has signed out keeps nothing.
func (s *Store) SaveScreenChannel(ctx context.Context, screen, key string, at time.Time) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO screen_channels (screen, key, at) SELECT ?1, ?2, ?3 WHERE EXISTS (SELECT 1 FROM devices WHERE id = ?1)
			ON CONFLICT (screen, key) DO UPDATE SET at = excluded.at`, screen, s.Resolve(key), at.UnixMilli()); err != nil {
			return fmt.Errorf("store: a screen's channel: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM screen_channels WHERE screen = ?1 AND key NOT IN
			(SELECT key FROM screen_channels WHERE screen = ?1 ORDER BY at DESC, key LIMIT ?2)`, screen, screenKeeps); err != nil {
			return fmt.Errorf("store: a screen's older channels: %w", err)
		}
		return nil
	})
}

// ScreenChannels are the keys of the channels a screen watched, last first.
func (s *Store) ScreenChannels(ctx context.Context, screen string) ([]string, error) {
	var out []string
	err := s.query(ctx, func(r *sql.Rows) error {
		var key string
		if err := r.Scan(&key); err != nil {
			return err
		}
		out = append(out, key)
		return nil
	}, "SELECT key FROM screen_channels WHERE screen = ? ORDER BY at DESC, key", screen)
	return out, err
}
