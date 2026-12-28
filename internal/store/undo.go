package store

// Undo: what a press wrote over or took away is kept for a short while, row by row, so that it can be given back exactly as
// it was. Marking a whole show watched clears the marks and places of every episode under it; no client could list those
// and write them again. So it names the press by an id and nothing else.

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	// UndoFor is how long a press can be taken back.
	UndoFor = 10 * time.Minute
	// undoMost is kept for one person; the oldest goes.
	undoMost = 20
)

var (
	// ErrUndoGone: there is nothing by that id for this person: used, too old, or the server was restarted since.
	ErrUndoGone = errors.New("store: nothing to take back")
	// ErrUndoStale: what the press wrote has been written again since, so it stays.
	ErrUndoStale = errors.New("store: changed again since")
)

// ponytail: in memory, so a restart forgets what could be taken back and Undo says so. A table would keep it, when an Undo
// ever has to outlast the server.
type undos struct {
	mu   sync.Mutex
	kept map[string][]undo // by profile, oldest first
}

type undo struct {
	id    string
	made  time.Time
	parts []undoPart // one for each key of the press
}

// area is the rows of one table that a press may write: those of the profile that match where.
type area struct {
	table string   // a constant, never input
	by    []string // the columns that name a row beside profile
	where string
	args  []any
}

type undoPart struct {
	areas []area
	// root names the row the press itself wrote, in the first area: when that row is no longer what the press left, somebody
	// has said something else since and the part is left as it is.
	root          string
	before, after []rows // one for each area
}

// rows are the rows of an area, by name.
type rows struct {
	columns []string
	byName  map[string][]any
}

func rowName(parts ...any) string {
	s := make([]string, len(parts))
	for i, p := range parts {
		s[i] = fmt.Sprint(p)
	}
	return strings.Join(s, "\x00")
}

func readRows(ctx context.Context, tx *sql.Tx, profile string, a area, where string, args ...any) (rows, error) {
	out := rows{byName: map[string][]any{}}
	got, err := tx.QueryContext(ctx, "SELECT * FROM "+a.table+" WHERE profile = ? AND ("+where+")", append([]any{profile}, args...)...)
	if err != nil {
		return out, fmt.Errorf("store: undo: %w", err)
	}
	defer got.Close()
	if out.columns, err = got.Columns(); err != nil {
		return out, fmt.Errorf("store: undo: %w", err)
	}
	for got.Next() {
		row := make([]any, len(out.columns))
		into := make([]any, len(row))
		for i := range row {
			into[i] = &row[i]
		}
		if err := got.Scan(into...); err != nil {
			return out, fmt.Errorf("store: undo: %w", err)
		}
		name := make([]any, len(a.by))
		for i, c := range a.by {
			name[i] = row[slices.Index(out.columns, c)]
		}
		out.byName[rowName(name...)] = row
	}
	if err := got.Err(); err != nil {
		return out, fmt.Errorf("store: undo: %w", err)
	}
	return out, nil
}

// undoable runs do, which writes nothing outside the areas of the parts, and keeps what it changed. The id takes it back.
func (s *Store) undoable(ctx context.Context, profile string, parts []undoPart, do func(context.Context) error) (string, error) {
	read := func(ctx context.Context, into func(*undoPart) *[]rows) error {
		return s.tx(ctx, func(tx *sql.Tx) error {
			for i := range parts {
				for _, a := range parts[i].areas {
					r, err := readRows(ctx, tx, profile, a, a.where, a.args...)
					if err != nil {
						return err
					}
					*into(&parts[i]) = append(*into(&parts[i]), r)
				}
			}
			return nil
		})
	}
	// Everything is read before anything is written: the keys of one press may lie inside one another.
	err := s.Together(ctx, func(ctx context.Context) error {
		if err := read(ctx, func(p *undoPart) *[]rows { return &p.before }); err != nil {
			return err
		}
		if err := do(ctx); err != nil {
			return err
		}
		return read(ctx, func(p *undoPart) *[]rows { return &p.after })
	})
	if err != nil {
		return "", err
	}
	b := make([]byte, 12)
	rand.Read(b) // never fails (crypto/rand since Go 1.24)
	u := undo{id: hex.EncodeToString(b), made: s.now(), parts: parts}
	s.undos.mu.Lock()
	defer s.undos.mu.Unlock()
	if s.undos.kept == nil {
		s.undos.kept = map[string][]undo{}
	}
	kept := slices.DeleteFunc(s.undos.kept[profile], func(o undo) bool { return s.now().Sub(o.made) >= UndoFor })
	if len(kept) >= undoMost {
		kept = slices.Delete(kept, 0, len(kept)-undoMost+1)
	}
	s.undos.kept[profile] = append(kept, u)
	return u.id, nil
}

// forget drops what is kept for everybody. After a restore every row is another one, and an Undo from before it would mix the two.
func (u *undos) forget() {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.kept = nil
}

// taken removes an undo from what is kept: it is good once.
func (s *Store) taken(profile, id string) (undo, bool) {
	s.undos.mu.Lock()
	defer s.undos.mu.Unlock()
	kept := s.undos.kept[profile]
	i := slices.IndexFunc(kept, func(u undo) bool { return u.id == id })
	if i < 0 {
		return undo{}, false
	}
	u := kept[i]
	s.undos.kept[profile] = slices.Delete(kept, i, i+1)
	return u, s.now().Sub(u.made) < UndoFor
}

// Undo gives back what a press of this profile wrote over, and says which tables that touched. A row that has been written
// again since (a place somebody is at by now, another mark) stays as it is.
func (s *Store) Undo(ctx context.Context, profile, id string) ([]string, error) {
	u, ok := s.taken(profile, id)
	if !ok {
		return nil, ErrUndoGone
	}
	touched := map[string]bool{}
	err := s.tx(ctx, func(tx *sql.Tx) error {
		// Which parts still stand is decided before anything is written back: one part may hold the root of another.
		var standing []undoPart
		for _, p := range u.parts {
			a := p.areas[0]
			now, err := readRows(ctx, tx, profile, a, a.where, a.args...)
			if err != nil {
				return err
			}
			if reflect.DeepEqual(now.byName[p.root], p.after[0].byName[p.root]) {
				standing = append(standing, p)
			}
		}
		if len(standing) == 0 {
			return ErrUndoStale
		}
		for _, p := range standing {
			for i, a := range p.areas {
				if err := giveBack(ctx, tx, profile, a, p.before[i], p.after[i], touched); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.touch(profile)
	out := make([]string, 0, len(touched))
	for t := range touched {
		out = append(out, t)
	}
	slices.Sort(out)
	return out, nil
}

// giveBack writes the rows of one area as they were before, each only while it is still as the press left it.
func giveBack(ctx context.Context, tx *sql.Tx, profile string, a area, before, after rows, touched map[string]bool) error {
	names := map[string][]any{}
	for _, r := range []rows{after, before} {
		for name, row := range r.byName {
			names[name] = row
		}
	}
	columns := before.columns
	for name, row := range names {
		if reflect.DeepEqual(before.byName[name], after.byName[name]) {
			continue // the press left it alone
		}
		where, args := make([]string, len(a.by)), make([]any, len(a.by))
		for i, c := range a.by {
			where[i], args[i] = c+" = ?", row[slices.Index(columns, c)]
		}
		now, err := readRows(ctx, tx, profile, a, strings.Join(where, " AND "), args...)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(now.byName[name], after.byName[name]) {
			continue
		}
		if was := before.byName[name]; was != nil {
			_, err = tx.ExecContext(ctx, "INSERT OR REPLACE INTO "+a.table+" ("+strings.Join(columns, ", ")+") VALUES (?"+strings.Repeat(", ?", len(columns)-1)+")", was...)
		} else {
			_, err = tx.ExecContext(ctx, "DELETE FROM "+a.table+" WHERE profile = ? AND "+strings.Join(where, " AND "), append([]any{profile}, args...)...)
		}
		if err != nil {
			return fmt.Errorf("store: undo: %w", err)
		}
		touched[a.table] = true
	}
	return nil
}

// added is undoable for a press that puts something there. The id is "" when it was there already, so that there is
// nothing of this press to take back and no Undo can take away what an earlier one put there. A column names what of it
// a press can change: then saying something else about it is a press of its own.
func (s *Store) added(ctx context.Context, profile string, parts []undoPart, column string, do func(context.Context) error) (string, error) {
	id, err := s.undoable(ctx, profile, parts, do)
	if err != nil {
		return "", err
	}
	p := &parts[0]
	was, is := p.before[0].byName[p.root], p.after[0].byName[p.root]
	if at := slices.Index(p.before[0].columns, column); was != nil && (at < 0 || was[at] == is[at]) {
		s.taken(profile, id)
		return "", nil
	}
	return id, nil
}

// PutUndoable runs do, which puts key into a set of the profile's: "favorites", "watchlist", "hidden", "reminders" or
// "taste". The id takes that back; it is "" when the press changed nothing.
func (s *Store) PutUndoable(ctx context.Context, profile, set, key string, do func(context.Context) error) (string, error) {
	column := ""
	switch set {
	case "favorites", "watchlist", "hidden", "reminders":
	case "taste":
		column = "verdict"
	default:
		return "", fmt.Errorf("store: undo: nothing is put into %q", set)
	}
	return s.added(ctx, profile, one(set, []string{"key"}, "key = ?", s.Resolve(key)), column, do)
}

// SaveProgramUndoable is SaveProgram with a way back; the id is "" when the program was on the list.
func (s *Store) SaveProgramUndoable(ctx context.Context, p SavedProgram) (string, error) {
	parts := one("saved_programs", []string{"channel", "start"}, "channel = ? AND start = ?", s.Resolve(p.Channel), p.Start)
	return s.added(ctx, p.Profile, parts, "", func(ctx context.Context) error { return s.SaveProgram(ctx, p) })
}

// ---- what can be taken back ----

// MarkSeenUndoable is MarkSeen for several keys in one step, all of them or none, with a way back to the marks and places of
// everything under them. snaps go with the keys.
func (s *Store) MarkSeenUndoable(ctx context.Context, profile string, keys []string, seen bool, snaps []Snap) (string, error) {
	parts := make([]undoPart, len(keys))
	for i, key := range keys {
		key = s.Resolve(key)
		lo, hi := under(key)
		at := func(table string, by ...string) area {
			return area{table: table, by: by, where: "key = ? OR (key >= ? AND key < ?)", args: []any{key, lo, hi}}
		}
		parts[i] = undoPart{root: rowName(key), areas: []area{at("seen", "key"), at("progress", "key"), at("places", "key", "at")}}
	}
	return s.undoable(ctx, profile, parts, func(ctx context.Context) error {
		for i, key := range keys {
			if err := s.MarkSeen(ctx, profile, key, seen, snaps[i]); err != nil {
				return err
			}
		}
		return nil
	})
}

// one is a press that writes one row.
func one(table string, by []string, where string, args ...any) []undoPart {
	return []undoPart{{root: rowName(args...), areas: []area{{table: table, by: by, where: where, args: args}}}}
}

// Removal is what a profile can take off one of its sets.
type Removal string

// The sets something can be taken off with a way back.
const (
	OffFavorites Removal = "favorites"
	OffWatchlist Removal = "watchlist"
	OffTaste     Removal = "taste"
	OffFollows   Removal = "follows"
)

// RemoveUndoable takes a key off a set, and gives it back with the place and the date it had.
func (s *Store) RemoveUndoable(ctx context.Context, profile string, from Removal, key string) (string, error) {
	key = s.Resolve(key)
	remove := map[Removal]func(context.Context, string, string) error{
		OffFavorites: s.RemoveFavorite, OffWatchlist: s.RemoveWatch, OffTaste: s.Unjudge, OffFollows: s.Unfollow,
	}[from]
	if remove == nil {
		return "", fmt.Errorf("store: undo: nothing is taken off %q", from)
	}
	return s.undoable(ctx, profile, one(string(from), []string{"key"}, "key = ?", key), func(ctx context.Context) error {
		return remove(ctx, profile, key)
	})
}

// RemoveProgramUndoable is RemoveProgram with a way back, also for a program that could not be saved anew.
func (s *Store) RemoveProgramUndoable(ctx context.Context, profile, channel string, start int64) (string, error) {
	channel = s.Resolve(channel)
	return s.undoable(ctx, profile, one("saved_programs", []string{"channel", "start"}, "channel = ? AND start = ?", channel, start), func(ctx context.Context) error {
		return s.RemoveProgram(ctx, profile, channel, start)
	})
}
