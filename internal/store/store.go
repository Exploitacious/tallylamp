// Package store is the SQLite side of Tallylamp: what people decided, what
// playback observed, and copies of derived data so a restart is instant.
//
// One connection writes; a small pool reads. Every method that takes a key
// resolves it through the aliases, so a caller holding an old key still lands on
// the right row.
package store

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	_ "modernc.org/sqlite" // the driver
)

// ErrNotFound means the row asked for is not there.
var ErrNotFound = errors.New("store: not found")

//go:embed migrations/*.sql
var migrationFiles embed.FS

// Store is the database.
type Store struct {
	w, r *sql.DB

	mu      sync.RWMutex
	stmts   map[stmtKey]*sql.Stmt
	aliases map[string]string

	revMu sync.Mutex
	epoch uint64
	revs  map[string]uint64

	// writes rises after every write, so that what was read can be kept until the next one.
	writes atomic.Uint64
	places placesKept
	undos  undos

	now func() time.Time
}

type stmtKey struct {
	db *sql.DB
	q  string
}

// Open opens or creates the database file and brings its schema up to date.
func Open(ctx context.Context, path string) (*Store, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("store: path: %w", err)
	}
	// Create the file ourselves so it is private from its first byte; it holds
	// the engine credentials.
	f, err := os.OpenFile(abs, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("store: create database: %w", err)
	}
	if err := f.Close(); err != nil {
		return nil, fmt.Errorf("store: create database: %w", err)
	}

	base := "file:" + (&url.URL{Path: filepath.ToSlash(abs)}).EscapedPath() +
		"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)"
	w, err := sql.Open("sqlite", base+"&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_txlock=immediate")
	if err != nil {
		return nil, fmt.Errorf("store: open: %w", err)
	}
	w.SetMaxOpenConns(1)
	s := &Store{w: w, stmts: map[stmtKey]*sql.Stmt{}, aliases: map[string]string{}, now: time.Now}
	if err := s.migrate(ctx); err != nil {
		w.Close()
		return nil, err
	}
	r, err := sql.Open("sqlite", base+"&_pragma=query_only(1)")
	if err != nil {
		w.Close()
		return nil, fmt.Errorf("store: open reader: %w", err)
	}
	r.SetMaxOpenConns(4)
	s.r = r
	if err := s.loadAliases(ctx); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the database.
func (s *Store) Close() error {
	s.mu.Lock()
	for _, st := range s.stmts {
		st.Close()
	}
	s.stmts = map[stmtKey]*sql.Stmt{}
	s.mu.Unlock()
	var errs []error
	if s.r != nil {
		errs = append(errs, s.r.Close())
	}
	errs = append(errs, s.w.Close())
	return errors.Join(errs...)
}

type migration struct {
	version int
	sql     string
}

func migrations() ([]migration, error) {
	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	var out []migration
	for i, n := range names {
		num, _, _ := strings.Cut(filepath.Base(n), "_")
		v, err := strconv.Atoi(num)
		if err != nil || v != i+1 {
			return nil, fmt.Errorf("store: migration %s is out of sequence", n)
		}
		b, err := migrationFiles.ReadFile(n)
		if err != nil {
			return nil, err
		}
		out = append(out, migration{v, string(b)})
	}
	return out, nil
}

func (s *Store) migrate(ctx context.Context) error {
	all, err := migrations()
	if err != nil {
		return err
	}
	var have int
	if err := s.w.QueryRowContext(ctx, "PRAGMA user_version").Scan(&have); err != nil {
		return fmt.Errorf("store: read schema version: %w", err)
	}
	if have > len(all) {
		return fmt.Errorf("store: this database was made by a newer Tallylamp (schema %d, this build knows %d). Update the app.", have, len(all))
	}
	for _, m := range all[have:] {
		err := s.tx(ctx, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, m.sql); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, "PRAGMA user_version = "+strconv.Itoa(m.version))
			return err
		})
		if err != nil {
			return fmt.Errorf("store: migration %d: %w", m.version, err)
		}
	}
	return nil
}

// together is the key a context has the step under that its writes belong to.
type together struct{}

// Together makes one step of several writes: what fn does with the context it is given is kept when it returns nil,
// and nothing of it otherwise. What it reads is still as it was before. It is for what goes through tx and exec; a
// write that has a statement of its own would wait for the step it is in.
func (s *Store) Together(ctx context.Context, fn func(context.Context) error) error {
	if err := s.tx(ctx, func(tx *sql.Tx) error { return fn(context.WithValue(ctx, together{}, tx)) }); err != nil {
		return err
	}
	if _, inside := ctx.Value(together{}).(*sql.Tx); !inside {
		s.touchAll() // whoever has read since one of the writes, and before all of it was there, read what was before
	}
	return nil
}

func (s *Store) tx(ctx context.Context, fn func(*sql.Tx) error) error {
	if tx, ok := ctx.Value(together{}).(*sql.Tx); ok {
		return fn(tx)
	}
	tx, err := s.w.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin: %w", err)
	}
	if err := fn(tx); err != nil {
		if rb := tx.Rollback(); rb != nil && !errors.Is(rb, sql.ErrTxDone) {
			return errors.Join(err, rb)
		}
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit: %w", err)
	}
	s.writes.Add(1)
	return nil
}

// stmt returns the prepared statement for q on db, preparing it once.
func (s *Store) stmt(ctx context.Context, db *sql.DB, q string) (*sql.Stmt, error) {
	k := stmtKey{db, q}
	s.mu.RLock()
	st := s.stmts[k]
	s.mu.RUnlock()
	if st != nil {
		return st, nil
	}
	st, err := db.PrepareContext(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("store: prepare: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if have := s.stmts[k]; have != nil {
		st.Close()
		return have, nil
	}
	s.stmts[k] = st
	return st, nil
}

// exec runs a write and returns how many rows it changed.
func (s *Store) exec(ctx context.Context, q string, args ...any) (int64, error) {
	if tx, ok := ctx.Value(together{}).(*sql.Tx); ok {
		res, err := tx.ExecContext(ctx, q, args...)
		if err != nil {
			return 0, fmt.Errorf("store: write: %w", err)
		}
		return res.RowsAffected()
	}
	st, err := s.stmt(ctx, s.w, q)
	if err != nil {
		return 0, err
	}
	res, err := st.ExecContext(ctx, args...)
	if err != nil {
		return 0, fmt.Errorf("store: write: %w", err)
	}
	s.writes.Add(1)
	return res.RowsAffected()
}

// execOne is exec for a write that must hit a row.
func (s *Store) execOne(ctx context.Context, q string, args ...any) error {
	n, err := s.exec(ctx, q, args...)
	if err == nil && n == 0 {
		err = ErrNotFound
	}
	return err
}

// query runs a read and calls fn for each row.
func (s *Store) query(ctx context.Context, fn func(*sql.Rows) error, q string, args ...any) error {
	st, err := s.stmt(ctx, s.r, q)
	if err != nil {
		return err
	}
	rows, err := st.QueryContext(ctx, args...)
	if err != nil {
		return fmt.Errorf("store: read: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		if err := fn(rows); err != nil {
			return fmt.Errorf("store: scan: %w", err)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("store: read: %w", err)
	}
	return nil
}

// row reads exactly one row into dest, or returns ErrNotFound.
func (s *Store) row(ctx context.Context, q string, args []any, dest ...any) error {
	st, err := s.stmt(ctx, s.r, q)
	if err != nil {
		return err
	}
	err = st.QueryRowContext(ctx, args...).Scan(dest...)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return ErrNotFound
	case err != nil:
		return fmt.Errorf("store: read: %w", err)
	}
	return nil
}

// ---- settings ----

// Setting reads a named value into v and reports whether it was there.
func (s *Store) Setting(ctx context.Context, name string, v any) (bool, error) {
	var body string
	err := s.row(ctx, "SELECT value FROM settings WHERE name = ?", []any{name}, &body)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal([]byte(body), v); err != nil {
		return false, fmt.Errorf("store: setting %s: %w", name, err)
	}
	return true, nil
}

const putSetting = "INSERT INTO settings (name, value) VALUES (?, ?) ON CONFLICT (name) DO UPDATE SET value = excluded.value"

// SetSetting stores v under name.
func (s *Store) SetSetting(ctx context.Context, name string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("store: setting %s: %w", name, err)
	}
	_, err = s.exec(ctx, putSetting, name, string(b))
	return err
}
