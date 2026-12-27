package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Recording is one kept or scheduled recording. The recorder owns State and
// Note; see api.Recording for the states.
type Recording struct {
	ID       int64
	Profile  string // who asked
	Channel  string
	Event    string
	Title    string
	Code     string // "S4 E66"
	Aired    string // YYYY-MM-DD
	About    string
	Start    int64
	Stop     int64
	PadStart int // minutes
	PadStop  int
	State    string
	Note     string
	Bytes    int64
	File     string // a name inside the keep directory, chosen by us
	Rule     int64  // the series rule that made it, 0 if a person did
	Asked    bool   // a person asked for this very showing of a series
	Held     bool   // stays, whatever its series says
	Must     bool
	GoDays   int   // days it is kept as a single recording: 0 as the house has it, -1 for good
	GoSince  int64 // when that was chosen
	Snap     Snap
	Created  int64
}

const recordingColumns = "profile, channel, event, title, code, aired, about, start, stop, pad_start, pad_stop, state, note, bytes, file, rule, asked, held, must, go_days, go_since, snap"

func (s *Store) recordings(ctx context.Context, where string, args ...any) ([]Recording, error) {
	var out []Recording
	err := s.query(ctx, func(r *sql.Rows) error {
		var v Recording
		var snap string
		if err := r.Scan(&v.ID, &v.Profile, &v.Channel, &v.Event, &v.Title, &v.Code, &v.Aired, &v.About, &v.Start, &v.Stop, &v.PadStart, &v.PadStop,
			&v.State, &v.Note, &v.Bytes, &v.File, &v.Rule, &v.Asked, &v.Held, &v.Must, &v.GoDays, &v.GoSince, &snap, &v.Created); err != nil {
			return err
		}
		var err error
		v.Snap, err = decodeSnap(snap)
		out = append(out, v)
		return err
	}, "SELECT id, "+recordingColumns+", created FROM recordings "+where, args...)
	return out, err
}

// Recordings lists all, by start time.
func (s *Store) Recordings(ctx context.Context) ([]Recording, error) {
	return s.recordings(ctx, "ORDER BY start, id")
}

// Recording reads one.
func (s *Store) Recording(ctx context.Context, id int64) (Recording, error) {
	got, err := s.recordings(ctx, "WHERE id = ?", id)
	if err != nil {
		return Recording{}, err
	}
	if len(got) == 0 {
		return Recording{}, ErrNotFound
	}
	return got[0], nil
}

// SaveRecording inserts (ID 0) or rewrites a recording and returns its id.
func (s *Store) SaveRecording(ctx context.Context, v Recording) (int64, error) {
	snap, err := encodeSnap(v.Snap)
	if err != nil {
		return 0, err
	}
	return s.saveRow(ctx, "recordings", recordingColumns, v.ID, v.Profile, s.Resolve(v.Channel), s.Resolve(v.Event), v.Title, v.Code, v.Aired, v.About,
		v.Start, v.Stop, v.PadStart, v.PadStop, v.State, v.Note, v.Bytes, v.File, v.Rule, v.Asked, v.Held, v.Must, v.GoDays, v.GoSince, snap)
}

// saveRow inserts a row (id 0) or rewrites it, and returns its id. table and columns are ours, never
// somebody's input.
func (s *Store) saveRow(ctx context.Context, table, columns string, id int64, args ...any) (int64, error) {
	if id != 0 {
		return id, s.execOne(ctx, "UPDATE "+table+" SET "+strings.ReplaceAll(columns, ",", " = ?,")+" = ? WHERE id = ?", append(args, id)...)
	}
	// RETURNING keeps the id on the same statement as the insert.
	st, err := s.stmt(ctx, s.w, "INSERT INTO "+table+" ("+columns+", created) VALUES (?"+strings.Repeat(", ?", len(args))+") RETURNING id")
	if err != nil {
		return 0, err
	}
	err = st.QueryRowContext(ctx, append(args, s.now().Unix())...).Scan(&id)
	return id, err
}

// DeleteRecording removes the row; the caller owns the file.
func (s *Store) DeleteRecording(ctx context.Context, id int64) error {
	return s.execOne(ctx, "DELETE FROM recordings WHERE id = ?", id)
}

// SeriesRule records a show on a channel again and again; keep.Rule says what the
// fields mean.
type SeriesRule struct {
	ID       int64
	Profile  string
	Channel  string
	Title    string
	NewOnly  bool
	Nights   int // a bit for each day of the week, Sunday first
	Hour     int // minutes after midnight, -1 for any
	Names    []string
	Either   bool
	PadStart int
	PadStop  int
	Keep     int // newest to keep, 0 = all
	KeepDays int // days after it was watched, -1 = no matter
	Must     bool
	Span     int64           // seconds; not 0: by the clock, whatever the guide says
	Length   int64           // seconds
	Showings json.RawMessage // the recorder's own notes
	Snap     Snap
	Created  int64
}

const ruleColumns = "profile, channel, title, new_only, nights, hour, names, either, pad_start, pad_stop, keep, keep_days, must, span, length, showings, snap"

// SeriesRules lists them.
func (s *Store) SeriesRules(ctx context.Context) ([]SeriesRule, error) {
	var out []SeriesRule
	err := s.query(ctx, func(r *sql.Rows) error {
		var v SeriesRule
		var snap, names, showings string
		if err := r.Scan(&v.ID, &v.Profile, &v.Channel, &v.Title, &v.NewOnly, &v.Nights, &v.Hour, &names, &v.Either, &v.PadStart, &v.PadStop,
			&v.Keep, &v.KeepDays, &v.Must, &v.Span, &v.Length, &showings, &snap, &v.Created); err != nil {
			return err
		}
		v.Showings = json.RawMessage(showings)
		if err := json.Unmarshal([]byte(names), &v.Names); err != nil {
			return fmt.Errorf("store: the names of series %d: %w", v.ID, err)
		}
		var err error
		v.Snap, err = decodeSnap(snap)
		out = append(out, v)
		return err
	}, "SELECT id, "+ruleColumns+", created FROM series_rules ORDER BY id")
	return out, err
}

// SaveSeriesRule inserts (ID 0) or rewrites a rule and returns its id.
func (s *Store) SaveSeriesRule(ctx context.Context, v SeriesRule) (int64, error) {
	snap, err := encodeSnap(v.Snap)
	if err != nil {
		return 0, err
	}
	names := []byte("[]")
	if len(v.Names) > 0 {
		if names, err = json.Marshal(v.Names); err != nil {
			return 0, fmt.Errorf("store: the names of a series: %w", err)
		}
	}
	if len(v.Showings) == 0 {
		v.Showings = json.RawMessage("[]")
	}
	return s.saveRow(ctx, "series_rules", ruleColumns, v.ID, v.Profile, s.Resolve(v.Channel), v.Title, v.NewOnly, v.Nights, v.Hour, string(names), v.Either,
		v.PadStart, v.PadStop, v.Keep, v.KeepDays, v.Must, v.Span, v.Length, string(v.Showings), snap)
}

// DeleteSeriesRule removes one.
func (s *Store) DeleteSeriesRule(ctx context.Context, id int64) error {
	return s.execOne(ctx, "DELETE FROM series_rules WHERE id = ?", id)
}

// Viewing is how far one person has come with one recording.
type Viewing struct {
	Profile   string
	Recording int64
	Seen      bool
	Begun     bool // in the middle of it
	At        time.Time
}

// Viewings lists everybody's places and marks on recordings.
func (s *Store) Viewings(ctx context.Context) ([]Viewing, error) {
	var out []Viewing
	add := func(r *sql.Rows, begun bool, unit func(int64) time.Time) error {
		var v Viewing
		var key string
		var yes bool
		var at int64
		if err := r.Scan(&v.Profile, &key, &yes, &at); err != nil {
			return err
		}
		id, err := strconv.ParseInt(strings.TrimPrefix(key, "r:"), 10, 64)
		if err != nil {
			return nil //nolint:nilerr // not a recording's key: nothing about recordings
		}
		v.Recording, v.At = id, unit(at)
		if begun {
			v.Begun = !yes
		} else {
			v.Seen = yes
		}
		if v.Begun || v.Seen {
			out = append(out, v)
		}
		return nil
	}
	err := s.query(ctx, func(r *sql.Rows) error { return add(r, true, time.UnixMilli) },
		"SELECT profile, key, finished, updated FROM progress WHERE key >= 'r:' AND key < 'r;' AND pos >= ?", PlaceFloor)
	if err != nil {
		return nil, fmt.Errorf("store: who is watching which recording: %w", err)
	}
	err = s.query(ctx, func(r *sql.Rows) error { return add(r, false, func(t int64) time.Time { return time.Unix(t, 0) }) },
		"SELECT profile, key, seen, at FROM seen WHERE key >= 'r:' AND key < 'r;'")
	if err != nil {
		return nil, fmt.Errorf("store: who has seen which recording: %w", err)
	}
	return out, nil
}
