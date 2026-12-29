package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// SaveFacts keeps what a copy holds.
func (s *Store) SaveFacts(ctx context.Context, src model.SourceID, f *model.Facts) error {
	b, err := json.Marshal(f)
	if err != nil {
		return fmt.Errorf("store: facts: %w", err)
	}
	_, err = s.exec(ctx, `INSERT INTO facts (source, body, at) VALUES (?, ?, ?)
		ON CONFLICT (source) DO UPDATE SET body = excluded.body, at = excluded.at`, string(src), string(b), s.now().Unix())
	return err
}

// Facts reads everything known about copies. The catalog holds it in memory.
func (s *Store) Facts(ctx context.Context) (map[model.SourceID]*model.Facts, error) {
	out := map[model.SourceID]*model.Facts{}
	err := s.query(ctx, func(r *sql.Rows) error {
		var src, body string
		if err := r.Scan(&src, &body); err != nil {
			return err
		}
		f := &model.Facts{}
		if err := json.Unmarshal([]byte(body), f); err != nil {
			return err
		}
		out[model.SourceID(src)] = f
		return nil
	}, "SELECT source, body FROM facts")
	return out, err
}

// KeptFile is the provider's number of the file a row means and the name the row was listed under then;
// ErrNotFound when none was ever kept.
func (s *Store) KeptFile(ctx context.Context, src model.SourceID) (name string, stream int, err error) {
	err = s.row(ctx, "SELECT name, stream FROM files WHERE source = ?", []any{string(src)}, &name, &stream)
	return name, stream, err
}

// KeepFile remembers it.
func (s *Store) KeepFile(ctx context.Context, src model.SourceID, name string, stream int) error {
	_, err := s.exec(ctx, `INSERT INTO files (source, name, stream) VALUES (?, ?, ?)
		ON CONFLICT (source) DO UPDATE SET name = excluded.name, stream = excluded.stream`, string(src), name, stream)
	return err
}

// Picked is the copy somebody chose for a film or a show; "" when they never did.
func (s *Store) Picked(ctx context.Context, profile, key string) (model.SourceID, error) {
	var src string
	err := s.row(ctx, "SELECT source FROM picked WHERE profile = ? AND key = ?", []any{profile, s.Resolve(key)}, &src)
	if errors.Is(err, ErrNotFound) {
		err = nil
	}
	return model.SourceID(src), err
}

// SavePicked remembers a choice; an empty source goes back to ours.
func (s *Store) SavePicked(ctx context.Context, profile, key string, src model.SourceID) error {
	if src == "" {
		_, err := s.exec(ctx, "DELETE FROM picked WHERE profile = ? AND key = ?", profile, s.Resolve(key))
		return err
	}
	_, err := s.exec(ctx, `INSERT INTO picked (profile, key, source, at) VALUES (?, ?, ?, ?)
		ON CONFLICT (profile, key) DO UPDATE SET source = excluded.source, at = excluded.at`, profile, s.Resolve(key), string(src), s.now().Unix())
	return err
}
