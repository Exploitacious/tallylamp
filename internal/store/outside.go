package store

import (
	"context"
	"database/sql"
)

// This file is what the house keeps for the world outside its own app: where to send
// notifications, and the keys of other programs.

// Push is a screen that wants to be told things while Tallylamp is closed on it.
type Push struct {
	Screen, Profile     string
	Endpoint, Key, Auth string
}

// SavePush keeps a screen's address; a screen has one.
func (s *Store) SavePush(ctx context.Context, p Push) error {
	_, err := s.exec(ctx, `INSERT INTO push (screen, profile, endpoint, key, auth, at) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (screen) DO UPDATE SET profile = excluded.profile, endpoint = excluded.endpoint, key = excluded.key, auth = excluded.auth, at = excluded.at`,
		p.Screen, p.Profile, p.Endpoint, p.Key, p.Auth, s.now().Unix())
	return err
}

// Push reads one screen's; ErrNotFound when it has none.
func (s *Store) Push(ctx context.Context, screen string) (Push, error) {
	p := Push{Screen: screen}
	err := s.row(ctx, "SELECT profile, endpoint, key, auth FROM push WHERE screen = ?", []any{screen}, &p.Profile, &p.Endpoint, &p.Key, &p.Auth)
	return p, err
}

// Pushes are a person's.
func (s *Store) Pushes(ctx context.Context, profile string) ([]Push, error) {
	var out []Push
	err := s.query(ctx, func(r *sql.Rows) error {
		p := Push{Profile: profile}
		if err := r.Scan(&p.Screen, &p.Endpoint, &p.Key, &p.Auth); err != nil {
			return err
		}
		out = append(out, p)
		return nil
	}, "SELECT screen, endpoint, key, auth FROM push WHERE profile = ? ORDER BY screen", profile)
	return out, err
}

// DeletePush forgets a screen's. Without one it does nothing.
func (s *Store) DeletePush(ctx context.Context, screen string) error {
	_, err := s.exec(ctx, "DELETE FROM push WHERE screen = ?", screen)
	return err
}

// Token is the key of another program, without the key.
type Token struct {
	ID, Name, Scope string // scope: "read" or "control"
	Profile         string // whose it is: what it plays counts as theirs
	Created         int64
	LastUsed        int64 // 0: never
}

// AddToken keeps a new one by the hash of its secret.
func (s *Store) AddToken(ctx context.Context, t Token, hash []byte) error {
	_, err := s.exec(ctx, "INSERT INTO tokens (id, name, hash, scope, profile, created) VALUES (?, ?, ?, ?, ?, ?)",
		t.ID, t.Name, hash, t.Scope, t.Profile, t.Created)
	return err
}

const tokenCols = "SELECT id, name, scope, profile, created, last_used FROM tokens"

func (t *Token) fields() []any {
	return []any{&t.ID, &t.Name, &t.Scope, &t.Profile, &t.Created, &t.LastUsed}
}

// TokenByHash finds the one a secret belongs to; ErrNotFound when there is none.
func (s *Store) TokenByHash(ctx context.Context, hash []byte) (Token, error) {
	var t Token
	err := s.row(ctx, tokenCols+" WHERE hash = ?", []any{hash}, t.fields()...)
	return t, err
}

// Tokens lists them, newest first.
func (s *Store) Tokens(ctx context.Context) ([]Token, error) {
	var out []Token
	err := s.query(ctx, func(r *sql.Rows) error {
		var t Token
		if err := r.Scan(t.fields()...); err != nil {
			return err
		}
		out = append(out, t)
		return nil
	}, tokenCols+" ORDER BY created DESC, id")
	return out, err
}

// TokenUsed notes the last time one was used.
func (s *Store) TokenUsed(ctx context.Context, id string) error {
	_, err := s.exec(ctx, "UPDATE tokens SET last_used = ? WHERE id = ?", s.now().Unix(), id)
	return err
}

// DeleteToken ends one at once.
func (s *Store) DeleteToken(ctx context.Context, id string) error {
	return s.execOne(ctx, "DELETE FROM tokens WHERE id = ?", id)
}
