package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// SaveQuality records what playing a source really showed.
func (s *Store) SaveQuality(ctx context.Context, src model.SourceID, q model.Quality) error {
	q.Measured = true
	b, err := json.Marshal(q)
	if err != nil {
		return fmt.Errorf("store: quality: %w", err)
	}
	_, err = s.exec(ctx, `INSERT INTO quality (source, body, measured) VALUES (?, ?, ?)
		ON CONFLICT (source) DO UPDATE SET body = excluded.body, measured = excluded.measured`,
		string(src), string(b), s.now().Unix())
	return err
}

// Qualities reads every measurement. The catalog holds them in memory.
func (s *Store) Qualities(ctx context.Context) (map[model.SourceID]model.Quality, error) {
	out := map[model.SourceID]model.Quality{}
	err := s.query(ctx, func(r *sql.Rows) error {
		var src, body string
		if err := r.Scan(&src, &body); err != nil {
			return err
		}
		var q model.Quality
		if err := json.Unmarshal([]byte(body), &q); err != nil {
			return err
		}
		out[model.SourceID(src)] = q
		return nil
	}, "SELECT source, body FROM quality")
	return out, err
}

// Outcome is how tuning a source has gone.
type Outcome struct {
	Tries     int
	Failures  int
	Streak    int // failures in a row
	PictureMS int // smoothed time to first picture
	LastOK    int64
	LastFail  int64
}

// SaveOutcome records one attempt. pictureMS matters only when ok.
func (s *Store) SaveOutcome(ctx context.Context, src model.SourceID, ok bool, pictureMS int) error {
	now := s.now().Unix()
	if ok {
		_, err := s.exec(ctx, `INSERT INTO outcomes (source, tries, picture_ms, last_ok) VALUES (?1, 1, ?2, ?3)
			ON CONFLICT (source) DO UPDATE SET tries = tries + 1, streak = 0, last_ok = ?3,
				picture_ms = CASE WHEN ?2 <= 0 THEN picture_ms WHEN picture_ms = 0 THEN ?2 ELSE (picture_ms * 3 + ?2) / 4 END`,
			string(src), max(pictureMS, 0), now)
		return err
	}
	_, err := s.exec(ctx, `INSERT INTO outcomes (source, tries, failures, streak, last_fail) VALUES (?1, 1, 1, 1, ?2)
		ON CONFLICT (source) DO UPDATE SET tries = tries + 1, failures = failures + 1, streak = streak + 1, last_fail = ?2`,
		string(src), now)
	return err
}

// Outcome reads one source's record; the zero value when never tried.
func (s *Store) Outcome(ctx context.Context, src model.SourceID) (Outcome, error) {
	var o Outcome
	err := s.row(ctx, "SELECT tries, failures, streak, picture_ms, last_ok, last_fail FROM outcomes WHERE source = ?",
		[]any{string(src)}, &o.Tries, &o.Failures, &o.Streak, &o.PictureMS, &o.LastOK, &o.LastFail)
	if errors.Is(err, ErrNotFound) {
		return Outcome{}, nil
	}
	return o, err
}
