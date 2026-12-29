package store

// What somebody saved for later, a program at a time, and emptying a list with a way back.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// SavedProgram is a program somebody keeps on their list: a channel and a start, with what the guide
// said about it, which it forgets.
type SavedProgram struct {
	Profile string `json:"-"`
	Channel string `json:"channel"`
	Start   int64  `json:"start"`
	Stop    int64  `json:"stop"`
	Title   string `json:"title"`
	Sub     string `json:"sub,omitempty"`
	Rating  string `json:"rating,omitempty"`
	Age     int    `json:"age,omitempty"` // from what age it is, when the guide rated it
	Snap    Snap   `json:"snap"`
	Added   int64  `json:"added"`
	Lost    int64  `json:"lost,omitempty"` // since when nothing can play it; 0 while something can
}

// MostSaved is how many programs one person keeps.
const MostSaved = 500

// ErrFull means that there is no room for one more.
var ErrFull = errors.New("store: the list is full")

const savedColumns = "profile, channel, start, stop, title, sub, rating, age, snap, added, lost"

// SaveProgram puts a program on a person's list, or takes in what the guide says about one that is on it.
func (s *Store) SaveProgram(ctx context.Context, p SavedProgram) error {
	p.Channel = s.Resolve(p.Channel)
	snap, err := encodeSnap(p.Snap)
	if err != nil {
		return err
	}
	if p.Added == 0 {
		p.Added = s.now().Unix()
	}
	var n int
	if err := s.row(ctx, "SELECT COUNT(*) FROM saved_programs WHERE profile = ? AND NOT (channel = ? AND start = ?)", []any{p.Profile, p.Channel, p.Start}, &n); err != nil {
		return err
	}
	if n >= MostSaved {
		return ErrFull
	}
	_, err = s.exec(ctx, "INSERT INTO saved_programs ("+savedColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0)
		ON CONFLICT (profile, channel, start) DO UPDATE SET stop = excluded.stop, title = excluded.title, sub = excluded.sub,
			rating = excluded.rating, age = excluded.age, snap = excluded.snap, lost = 0`,
		p.Profile, p.Channel, p.Start, p.Stop, p.Title, p.Sub, p.Rating, p.Age, snap, p.Added)
	return s.touched(p.Profile, err)
}

// RemoveProgram takes one off a person's list.
func (s *Store) RemoveProgram(ctx context.Context, profile, channel string, start int64) error {
	_, err := s.exec(ctx, "DELETE FROM saved_programs WHERE profile = ? AND channel = ? AND start = ?", profile, s.Resolve(channel), start)
	return s.touched(profile, err)
}

func (s *Store) savedPrograms(ctx context.Context, where string, args ...any) ([]SavedProgram, error) {
	var out []SavedProgram
	err := s.query(ctx, func(r *sql.Rows) error {
		var p SavedProgram
		var snap string
		if err := r.Scan(&p.Profile, &p.Channel, &p.Start, &p.Stop, &p.Title, &p.Sub, &p.Rating, &p.Age, &snap, &p.Added, &p.Lost); err != nil {
			return err
		}
		var err error
		p.Snap, err = decodeSnap(snap)
		out = append(out, p)
		return err
	}, "SELECT "+savedColumns+" FROM saved_programs "+where, args...)
	return out, err
}

// SavedPrograms is a person's list, the last saved first.
func (s *Store) SavedPrograms(ctx context.Context, profile string) ([]SavedProgram, error) {
	return s.savedPrograms(ctx, "WHERE profile = ? ORDER BY added DESC, rowid DESC", profile)
}

// AllSavedPrograms is everybody's, for the sweep that takes away what nothing can play.
func (s *Store) AllSavedPrograms(ctx context.Context) ([]SavedProgram, error) {
	return s.savedPrograms(ctx, "ORDER BY profile, start")
}

// LoseProgram notes since when a saved program can't be played; 0 when it can again.
func (s *Store) LoseProgram(ctx context.Context, profile, channel string, start, since int64) error {
	_, err := s.exec(ctx, "UPDATE saved_programs SET lost = ? WHERE profile = ? AND channel = ? AND start = ?", since, profile, channel, start)
	return s.touched(profile, err)
}

// The kinds of a person's list that can be emptied one at a time.
const (
	ListFilms    = "films"
	ListShows    = "shows"
	ListPrograms = "programs"
)

// trashKept is how long what was emptied out of a list can be put back.
const trashKept = 24 * time.Hour

type watchRow struct {
	Key   string `json:"key"`
	Snap  string `json:"snap"`
	Added int64  `json:"added"`
}

// keyRange are the keys of films or of shows.
func keyRange(kind string) (from, to string) {
	if kind == ListFilms {
		return "m:", "m;"
	}
	return "s:", "s;"
}

// EmptyList takes whole kinds off a person's list, or of them only what keys names (a program as
// {channel}@{start}), and keeps what went for a day, so that it can be put back. It returns how many
// went. Where nothing goes, the last way back stays as it is.
func (s *Store) EmptyList(ctx context.Context, profile string, kinds, keys []string) (int, error) {
	// A key may be an older one of the same thing, on either side.
	now := func(key string) string {
		if channel, start, ok := strings.Cut(key, "@"); ok {
			return s.Resolve(channel) + "@" + start
		}
		return s.Resolve(key)
	}
	var named map[string]bool
	if keys != nil {
		named = make(map[string]bool, len(keys))
		for _, k := range keys {
			named[now(k)] = true
		}
	}
	other := func(row any) bool {
		if p, ok := row.(SavedProgram); ok {
			return named != nil && !named[now(p.Channel+"@"+strconv.FormatInt(p.Start, 10))]
		}
		return named != nil && !named[now(row.(watchRow).Key)]
	}
	total := 0
	err := s.tx(ctx, func(tx *sql.Tx) error {
		gone := make([][]any, len(kinds))
		for i, kind := range kinds {
			var rows []any
			var err error
			if kind == ListPrograms {
				rows, err = programRows(ctx, tx, profile)
			} else {
				rows, err = watchRows(ctx, tx, profile, kind)
			}
			if err != nil {
				return fmt.Errorf("store: emptying a list: %w", err)
			}
			gone[i] = slices.DeleteFunc(rows, other)
			total += len(gone[i])
		}
		if total == 0 {
			return nil
		}
		for i, kind := range kinds {
			// What can be put back is this emptying, and nothing of an earlier one.
			if _, err := tx.ExecContext(ctx, "DELETE FROM list_trash WHERE profile = ? AND kind = ?", profile, kind); err != nil {
				return fmt.Errorf("store: emptying a list: %w", err)
			}
			for _, row := range gone[i] {
				body, err := json.Marshal(row)
				if err != nil {
					return fmt.Errorf("store: emptying a list: %w", err)
				}
				if _, err := tx.ExecContext(ctx, "INSERT INTO list_trash (profile, kind, body, at) VALUES (?, ?, ?, ?)", profile, kind, string(body), s.now().Unix()); err != nil {
					return fmt.Errorf("store: emptying a list: %w", err)
				}
				var q string
				var args []any
				if p, ok := row.(SavedProgram); ok {
					q, args = "DELETE FROM saved_programs WHERE profile = ? AND channel = ? AND start = ?", []any{profile, p.Channel, p.Start}
				} else {
					q, args = "DELETE FROM watchlist WHERE profile = ? AND key = ?", []any{profile, row.(watchRow).Key}
				}
				if _, err := tx.ExecContext(ctx, q, args...); err != nil {
					return fmt.Errorf("store: emptying a list: %w", err)
				}
			}
		}
		return nil
	})
	return total, s.touched(profile, err)
}

func watchRows(ctx context.Context, tx *sql.Tx, profile, kind string) ([]any, error) {
	from, to := keyRange(kind)
	rows, err := tx.QueryContext(ctx, "SELECT key, snap, added FROM watchlist WHERE profile = ? AND key >= ? AND key < ?", profile, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []any
	for rows.Next() {
		var w watchRow
		if err := rows.Scan(&w.Key, &w.Snap, &w.Added); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func programRows(ctx context.Context, tx *sql.Tx, profile string) ([]any, error) {
	rows, err := tx.QueryContext(ctx, "SELECT "+savedColumns+" FROM saved_programs WHERE profile = ?", profile)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []any
	for rows.Next() {
		var p SavedProgram
		var snap string
		if err := rows.Scan(&p.Profile, &p.Channel, &p.Start, &p.Stop, &p.Title, &p.Sub, &p.Rating, &p.Age, &snap, &p.Added, &p.Lost); err != nil {
			return nil, err
		}
		if p.Snap, err = decodeSnap(snap); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// RestoreList puts back what was last emptied of these kinds. What has been saved again since is left
// as it is. It returns how many came back.
func (s *Store) RestoreList(ctx context.Context, profile string, kinds []string) (int, error) {
	total := 0
	err := s.tx(ctx, func(tx *sql.Tx) error {
		for _, kind := range kinds {
			bodies, err := trashed(ctx, tx, profile, kind, s.now().Add(-trashKept).Unix())
			if err != nil {
				return fmt.Errorf("store: putting a list back: %w", err)
			}
			for _, body := range bodies {
				var res sql.Result
				if kind == ListPrograms {
					var p SavedProgram
					if err := json.Unmarshal([]byte(body), &p); err != nil {
						return fmt.Errorf("store: putting a list back: %w", err)
					}
					snap, err := encodeSnap(p.Snap)
					if err != nil {
						return err
					}
					res, err = tx.ExecContext(ctx, "INSERT OR IGNORE INTO saved_programs ("+savedColumns+") VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
						profile, p.Channel, p.Start, p.Stop, p.Title, p.Sub, p.Rating, p.Age, snap, p.Added, p.Lost)
					if err != nil {
						return fmt.Errorf("store: putting a list back: %w", err)
					}
				} else {
					var w watchRow
					if err := json.Unmarshal([]byte(body), &w); err != nil {
						return fmt.Errorf("store: putting a list back: %w", err)
					}
					if res, err = tx.ExecContext(ctx, "INSERT OR IGNORE INTO watchlist (profile, key, snap, added) VALUES (?, ?, ?, ?)", profile, w.Key, w.Snap, w.Added); err != nil {
						return fmt.Errorf("store: putting a list back: %w", err)
					}
				}
				n, err := res.RowsAffected()
				if err != nil {
					return fmt.Errorf("store: putting a list back: %w", err)
				}
				total += int(n)
			}
			if _, err := tx.ExecContext(ctx, "DELETE FROM list_trash WHERE profile = ? AND kind = ?", profile, kind); err != nil {
				return fmt.Errorf("store: putting a list back: %w", err)
			}
		}
		return nil
	})
	return total, s.touched(profile, err)
}

func trashed(ctx context.Context, tx *sql.Tx, profile, kind string, since int64) ([]string, error) {
	rows, err := tx.QueryContext(ctx, "SELECT body FROM list_trash WHERE profile = ? AND kind = ? AND at >= ?", profile, kind, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var body string
		if err := rows.Scan(&body); err != nil {
			return nil, err
		}
		out = append(out, body)
	}
	return slices.Clip(out), rows.Err()
}

// ---- what screens wrote down ----

// ScreenLog is one log a screen left with the house.
type ScreenLog struct {
	ID     int64
	Screen string
	Name   string // the screen's, when it left it
	At     int64
	About  string
	Size   int
	Body   string // only of one that is asked for by itself
}

// A screen keeps the last few, for a month.
const (
	LogsPerScreen = 4
	screenLogKept = 30 * 24 * time.Hour
)

// AddScreenLog keeps a log and lets the oldest of that screen go when there are too many.
func (s *Store) AddScreenLog(ctx context.Context, l ScreenLog) (int64, error) {
	var id int64
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, "INSERT INTO screen_logs (screen, name, at, about, body) VALUES (?, ?, ?, ?, ?) RETURNING id",
			l.Screen, l.Name, s.now().Unix(), l.About, l.Body).Scan(&id); err != nil {
			return fmt.Errorf("store: a screen's log: %w", err)
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM screen_logs WHERE screen = ?1 AND id NOT IN (SELECT id FROM screen_logs WHERE screen = ?1 ORDER BY id DESC LIMIT ?2)",
			l.Screen, LogsPerScreen); err != nil {
			return fmt.Errorf("store: a screen's log: %w", err)
		}
		return nil
	})
	return id, err
}

// ScreenLogs lists them, the newest first, without what is in them.
func (s *Store) ScreenLogs(ctx context.Context) ([]ScreenLog, error) {
	var out []ScreenLog
	err := s.query(ctx, func(r *sql.Rows) error {
		var l ScreenLog
		if err := r.Scan(&l.ID, &l.Screen, &l.Name, &l.At, &l.About, &l.Size); err != nil {
			return err
		}
		out = append(out, l)
		return nil
	}, "SELECT id, screen, name, at, about, length(CAST(body AS BLOB)) FROM screen_logs WHERE at >= ? ORDER BY id DESC", s.now().Add(-screenLogKept).Unix())
	return out, err
}

// ScreenLog reads one.
func (s *Store) ScreenLog(ctx context.Context, id int64) (ScreenLog, error) {
	l := ScreenLog{ID: id}
	err := s.row(ctx, "SELECT screen, name, at, about, body FROM screen_logs WHERE id = ? AND at >= ?", []any{id, s.now().Add(-screenLogKept).Unix()},
		&l.Screen, &l.Name, &l.At, &l.About, &l.Body)
	l.Size = len(l.Body)
	return l, err
}

// DeleteScreenLog removes one.
func (s *Store) DeleteScreenLog(ctx context.Context, id int64) error {
	return s.execOne(ctx, "DELETE FROM screen_logs WHERE id = ?", id)
}
