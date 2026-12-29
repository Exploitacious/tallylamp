package store

// Undo: what a press wrote over or took away is kept for a short while, row by row, so that it can be given back exactly as
// it was. Marking a whole show watched clears the marks and places of every episode under it; no client could list those
// and write them again. So it names the press by an id and nothing else.

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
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
	kept map[string][]undo // by profile, oldest first; changes to channels apart (ofChannels)
}

type undo struct {
	id    string
	until time.Time
	parts []undoPart // one for each key of the press
}

// area is the rows of one table that a press may write: those of the profile that match where.
type area struct {
	table string   // a constant, never input
	by    []string // the columns that name a row beside profile
	where string
	args  []any
	house bool     // the table is everybody's: it has no profile
	says  []string // the columns that make a row say something else; nil: all of them
}

// same: the row is in neither reading, or in both and says the same.
func (a area) same(x, y rows, name string) bool {
	p, q := x.byName[name], y.byName[name]
	if a.says == nil || p == nil || q == nil {
		return reflect.DeepEqual(p, q)
	}
	return !slices.ContainsFunc(a.says, func(c string) bool {
		i := slices.Index(x.columns, c)
		return !reflect.DeepEqual(p[i], q[i])
	})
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
	if !a.house {
		where, args = "profile = ? AND ("+where+")", append([]any{profile}, args...)
	}
	got, err := tx.QueryContext(ctx, "SELECT * FROM "+a.table+" WHERE "+where, args...)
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
	if err := s.around(ctx, profile, parts, do); err != nil {
		return "", err
	}
	return s.hold(profile, UndoFor, parts), nil
}

// around runs do and reads the areas of the parts before and after it, all in one step.
func (s *Store) around(ctx context.Context, profile string, parts []undoPart, do func(context.Context) error) error {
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
	return s.Together(ctx, func(ctx context.Context) error {
		if err := read(ctx, func(p *undoPart) *[]rows { return &p.before }); err != nil {
			return err
		}
		if err := do(ctx); err != nil {
			return err
		}
		return read(ctx, func(p *undoPart) *[]rows { return &p.after })
	})
}

// hold keeps parts for that long, under a new id.
func (s *Store) hold(under string, long time.Duration, parts []undoPart) string {
	b := make([]byte, 12)
	rand.Read(b) // never fails (crypto/rand since Go 1.24)
	u := undo{id: hex.EncodeToString(b), until: s.now().Add(long), parts: parts}
	s.undos.mu.Lock()
	defer s.undos.mu.Unlock()
	if s.undos.kept == nil {
		s.undos.kept = map[string][]undo{}
	}
	kept := slices.DeleteFunc(s.undos.kept[under], func(o undo) bool { return !s.now().Before(o.until) })
	if len(kept) >= undoMost {
		kept = slices.Delete(kept, 0, len(kept)-undoMost+1)
	}
	s.undos.kept[under] = append(kept, u)
	return u.id
}

// forget drops what is kept for everybody. After a restore every row is another one, and an Undo from before it would mix the two.
func (u *undos) forget() {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.kept = nil
}

// taken finds an undo that is still good, and with take removes it: it is good once.
func (s *Store) taken(under, id string, take bool) (undo, bool) {
	s.undos.mu.Lock()
	defer s.undos.mu.Unlock()
	kept := s.undos.kept[under]
	i := slices.IndexFunc(kept, func(u undo) bool { return u.id == id })
	if i < 0 {
		return undo{}, false
	}
	u := kept[i]
	if take {
		s.undos.kept[under] = slices.Delete(kept, i, i+1)
	}
	return u, s.now().Before(u.until)
}

// Undo gives back what a press of this profile wrote over, and says which tables that touched. A row that has been written
// again since (a place somebody is at by now, another mark) stays as it is.
func (s *Store) Undo(ctx context.Context, profile, id string) ([]string, error) {
	u, ok := s.taken(profile, id, true)
	if !ok {
		return nil, ErrUndoGone
	}
	gave, err := s.apply(ctx, profile, u)
	if err != nil {
		return nil, err
	}
	s.touch(profile)
	return slices.Sorted(maps.Keys(gave)), nil
}

// apply writes back what an undo kept. It answers with the tables it wrote and the keys in each.
func (s *Store) apply(ctx context.Context, profile string, u undo) (map[string][]string, error) {
	gave := map[string][]string{}
	err := s.tx(ctx, func(tx *sql.Tx) error {
		// Which parts still stand is decided before anything is written back: one part may hold the root of another.
		var standing []undoPart
		for _, p := range u.parts {
			a := p.areas[0]
			now, err := readRows(ctx, tx, profile, a, a.where, a.args...)
			if err != nil {
				return err
			}
			if a.same(now, p.after[0], p.root) {
				standing = append(standing, p)
			}
		}
		if len(standing) == 0 {
			return ErrUndoStale
		}
		for _, p := range standing {
			for i, a := range p.areas {
				if err := giveBack(ctx, tx, profile, a, p.before[i], p.after[i], gave); err != nil {
					return err
				}
			}
		}
		return nil
	})
	return gave, err
}

// giveBack writes the rows of one area as they were before, each only while it is still as the press left it.
func giveBack(ctx context.Context, tx *sql.Tx, profile string, a area, before, after rows, gave map[string][]string) error {
	names := map[string][]any{}
	for _, r := range []rows{after, before} {
		for name, row := range r.byName {
			names[name] = row
		}
	}
	columns := before.columns
	for name, row := range names {
		if a.same(before, after, name) {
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
		if !a.same(now, after, name) {
			continue
		}
		if was := before.byName[name]; was != nil {
			_, err = tx.ExecContext(ctx, "INSERT OR REPLACE INTO "+a.table+" ("+strings.Join(columns, ", ")+") VALUES (?"+strings.Repeat(", ?", len(columns)-1)+")", was...)
		} else {
			if !a.house {
				where, args = append(where, "profile = ?"), append(args, profile)
			}
			_, err = tx.ExecContext(ctx, "DELETE FROM "+a.table+" WHERE "+strings.Join(where, " AND "), args...)
		}
		if err != nil {
			return fmt.Errorf("store: undo: %w", err)
		}
		key := ""
		if i := slices.Index(columns, "key"); i >= 0 {
			key = fmt.Sprint(row[i])
		}
		gave[a.table] = append(gave[a.table], key)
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
		s.taken(profile, id, true)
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

// TakeOff takes exactly what is named off a person's Watchlist page, in one step: films and shows, saved programs (their
// Channel and Start) and reminders. It says how many of each went, and one id gives all of them back.
func (s *Store) TakeOff(ctx context.Context, profile string, titles []string, programs []SavedProgram, reminders []string) (went [3]int, id string, err error) {
	var named [3][]undoPart
	for _, key := range titles {
		named[0] = append(named[0], one("watchlist", []string{"key"}, "key = ?", s.Resolve(key))...)
	}
	for _, p := range programs {
		named[1] = append(named[1], one("saved_programs", []string{"channel", "start"}, "channel = ? AND start = ?", s.Resolve(p.Channel), p.Start)...)
	}
	for _, key := range reminders {
		named[2] = append(named[2], one("reminders", []string{"key"}, "key = ?", s.Resolve(key))...)
	}
	err = s.Together(ctx, func(ctx context.Context) error {
		// Only what is there is taken, once however often it was named, and counted.
		var there []undoPart
		seen := map[string]bool{}
		if err := s.tx(ctx, func(tx *sql.Tx) error {
			for kind, parts := range named {
				for _, p := range parts {
					a := p.areas[0]
					r, err := readRows(ctx, tx, profile, a, a.where, a.args...)
					if err != nil {
						return err
					}
					if name := rowName(a.table, p.root); len(r.byName) > 0 && !seen[name] {
						seen[name], there = true, append(there, p)
						went[kind]++
					}
				}
			}
			return nil
		}); err != nil || len(there) == 0 {
			return err
		}
		id, err = s.undoable(ctx, profile, there, func(ctx context.Context) error {
			for _, p := range there {
				a := p.areas[0]
				if _, err := s.exec(ctx, "DELETE FROM "+a.table+" WHERE profile = ? AND "+a.where, append([]any{profile}, a.args...)...); err != nil {
					return err
				}
			}
			return nil
		})
		return err
	})
	return went, id, err
}

// ---- changes to channels ----

// ofChannels is under which changes to channels are kept. They are the house's, so only the route that asks for what
// changing them asks for gives them back, and never the one for a person's own presses.
func ofChannels(profile string) string { return "channels " + profile }

// UndoableChannels runs do, which changes channels, and keeps for a day what it changed of them, row by row: what the
// house says of them, where their listings come from, the pictures they lose, and their places in this person's
// favorites and hidden channels, and in the household's groups and the person's lists that are named. The id is "" when
// nothing changed.
func (s *Store) UndoableChannels(ctx context.Context, profile string, groups, lists []int64, do func(context.Context) error) (string, error) {
	areas := []area{
		{table: "channel_edits", by: []string{"key"}, where: "1", house: true, says: []string{"name", "number", "logo", "shift", "locked"}},
		{table: "guide_choices", by: []string{"key"}, where: "1", house: true, says: []string{"guide", "channel"}},
		{table: "pictures", by: []string{"id"}, where: "1", house: true, says: []string{}},
		{table: "favorites", by: []string{"key"}, where: "1", says: []string{"added"}},
		{table: "hidden", by: []string{"key"}, where: "1", says: []string{"added"}},
	}
	for _, id := range groups {
		areas = append(areas, area{table: "house_group_items", by: []string{"grp", "key"}, where: "grp = ?", args: []any{id}, house: true, says: []string{}})
	}
	for _, id := range lists {
		areas = append(areas, area{table: "list_items", by: []string{"list", "key"}, where: "list = ?", args: []any{id}, house: true, says: []string{}})
	}
	parts := []undoPart{{areas: areas}}
	if err := s.around(ctx, profile, parts, do); err != nil {
		return "", err
	}
	// The tables were read whole: what is kept is only the rows that say something else now.
	changed := false
	for i, a := range areas {
		before, after := parts[0].before[i], parts[0].after[i]
		was, is := rows{before.columns, map[string][]any{}}, rows{after.columns, map[string][]any{}}
		for _, r := range []rows{before, after} {
			for name := range r.byName {
				if a.same(before, after, name) {
					continue
				}
				if row := before.byName[name]; row != nil {
					was.byName[name] = row
				}
				if row := after.byName[name]; row != nil && a.table != "pictures" { // one nobody has goes by itself
					is.byName[name] = row
				}
			}
		}
		parts[0].before[i], parts[0].after[i] = was, is
		changed = changed || len(was.byName)+len(is.byName) > 0
	}
	if !changed {
		return "", nil
	}
	return s.hold(ofChannels(profile), trashKept, parts), nil
}

// UndoChannels gives back to each channel what one change of this profile wrote over, where that is still as the change
// left it, and says which channels and tables that was. may is asked first, whether a lock is in it and which groups of
// the household: what it refuses is kept, to be asked for again, with the PIN.
func (s *Store) UndoChannels(ctx context.Context, profile, id string, may func(locks bool, groups []int64) error) (channels, tables []string, err error) {
	u, ok := s.taken(ofChannels(profile), id, false)
	if !ok {
		return nil, nil, ErrUndoGone
	}
	if err := may(u.channelLocks()); err != nil {
		return nil, nil, err
	}
	if _, ok := s.taken(ofChannels(profile), id, true); !ok {
		return nil, nil, ErrUndoGone
	}
	err = s.Together(ctx, func(ctx context.Context) error {
		if err := s.stillThere(ctx, u.parts[0]); err != nil {
			return err
		}
		gave, err := s.apply(ctx, profile, u)
		if err != nil {
			return err
		}
		for table, keys := range gave {
			if table != "pictures" {
				channels, tables = append(channels, keys...), append(tables, table)
			}
		}
		if len(channels) == 0 {
			return ErrUndoStale
		}
		slices.Sort(channels)
		channels = slices.Compact(channels)
		back, err := json.Marshal(gave["channel_edits"])
		if err != nil {
			return fmt.Errorf("store: undo: %w", err)
		}
		// A number that another channel was given since stays with that one.
		if _, err := s.exec(ctx, `UPDATE channel_edits SET number = 0 WHERE number > 0 AND key IN (SELECT value FROM json_each(?1))
			AND number IN (SELECT number FROM channel_edits WHERE key NOT IN (SELECT value FROM json_each(?1)))`, string(back)); err != nil {
			return err
		}
		return s.tx(ctx, func(tx *sql.Tx) error { return tidyChannels(ctx, tx) })
	})
	if err != nil {
		return nil, nil, err
	}
	return channels, tables, nil
}

// channelLocks says whether a change to channels set or lifted a lock, and in which groups of the house it moved them.
func (u undo) channelLocks() (locks bool, groups []int64) {
	for i, a := range u.parts[0].areas {
		was, is := u.parts[0].before[i], u.parts[0].after[i]
		switch a.table {
		case "channel_edits":
			on := func(r rows, name string) bool {
				row := r.byName[name]
				return row != nil && fmt.Sprint(row[slices.Index(r.columns, "locked")]) != "0"
			}
			for _, r := range []rows{was, is} {
				for name := range r.byName {
					locks = locks || on(was, name) != on(is, name)
				}
			}
		case "house_group_items":
			if len(was.byName)+len(is.byName) > 0 {
				groups = append(groups, a.args[0].(int64))
			}
		}
	}
	return locks, groups
}

// stillThere forgets what an undo kept of a group or a list that has been deleted since: there is nothing to put it in.
func (s *Store) stillThere(ctx context.Context, p undoPart) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		for i, a := range p.areas {
			of := map[string]string{"house_group_items": "house_groups", "list_items": "lists"}[a.table]
			if of == "" {
				continue
			}
			var n int
			if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+of+" WHERE id = ?", a.args...).Scan(&n); err != nil {
				return fmt.Errorf("store: undo: %w", err)
			}
			if n == 0 {
				p.before[i], p.after[i] = rows{}, rows{}
			}
		}
		return nil
	})
}
