package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/copies"
)

// A film's place is where somebody was in the version they watched last. Versions of one film may be of
// very different lengths (a longer cut, or another movie that is listed under its name), and a moment in
// one means nothing in the other. So a place that a write from another length replaces is kept apart,
// among the former places, until a version of its length plays again. moved = 0 marks one: a former
// place was moved away from at some moment, and is offered and dropped by that.

// KeptApart are the places of a film that are kept for versions of other lengths than the one that holds
// its place.
func (s *Store) KeptApart(ctx context.Context, profile, key string) ([]Spot, error) {
	var out []Spot
	err := s.query(ctx, func(r *sql.Rows) error {
		var at Spot
		var ms int64
		if err := r.Scan(&at.Pos, &at.Dur, &at.Place, &ms); err != nil {
			return err
		}
		at.At = time.UnixMilli(ms)
		out = append(out, at)
		return nil
	}, "SELECT pos, dur, place, at FROM places WHERE profile = ? AND key = ? AND moved = 0", profile, s.Resolve(key))
	return out, err
}

// otherVersion says whether a write comes from a version of another length than the one that the film's
// place is kept in.
func (s *Store) otherVersion(ctx context.Context, profile string, p Progress) (bool, error) {
	if !strings.HasPrefix(p.Key, "m:") || p.Dur <= 0 {
		return false, nil
	}
	var dur float64
	err := s.row(ctx, "SELECT dur FROM progress WHERE profile = ? AND key = ?", []any{profile, p.Key}, &dur)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("store: the length of a place: %w", err)
	}
	return copies.OtherLength(dur, p.Dur), nil
}

// holding reads the place a film has, when it is one to go on from: nil otherwise.
func holding(ctx context.Context, tx *sql.Tx, profile, key string) (*Spot, error) {
	var at Spot
	var ms int64
	err := tx.QueryRowContext(ctx, "SELECT pos, dur, place, updated FROM progress WHERE profile = ? AND key = ? AND finished = 0 AND pos >= ?", profile, key, PlaceFloor).
		Scan(&at.Pos, &at.Dur, &at.Place, &ms)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("store: the place in another version: %w", err)
	}
	at.At = time.UnixMilli(ms)
	return &at, nil
}

// setApart keeps the place that a write has just replaced, was, which is nil when there was none to go on
// from. One is kept of each length, and none of the length that holds the place now, which is newer.
func setApart(ctx context.Context, tx *sql.Tx, profile, key string, was *Spot, now float64) error {
	rows, err := tx.QueryContext(ctx, "SELECT at, dur FROM places WHERE profile = ? AND key = ? AND moved = 0", profile, key)
	if err != nil {
		return fmt.Errorf("store: places of other versions: %w", err)
	}
	defer rows.Close()
	var old []int64
	for rows.Next() {
		var at int64
		var dur float64
		if err := rows.Scan(&at, &dur); err != nil {
			return fmt.Errorf("store: places of other versions: %w", err)
		}
		if !copies.OtherLength(dur, now) || was != nil && !copies.OtherLength(dur, was.Dur) {
			old = append(old, at)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("store: places of other versions: %w", err)
	}
	for _, at := range old {
		if _, err := tx.ExecContext(ctx, "DELETE FROM places WHERE profile = ? AND key = ? AND at = ?", profile, key, at); err != nil {
			return fmt.Errorf("store: places of other versions: %w", err)
		}
	}
	if was == nil {
		return nil
	}
	if _, err := tx.ExecContext(ctx, "INSERT OR REPLACE INTO places (profile, key, pos, dur, place, at, moved) VALUES (?, ?, ?, ?, ?, ?, 0)",
		profile, key, was.Pos, was.Dur, was.Place, was.At.UnixMilli()); err != nil {
		return fmt.Errorf("store: keep the place in another version: %w", err)
	}
	return nil
}
