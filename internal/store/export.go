package store

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// exported is what people decided, parents before children. The household
// password, sessions, keys, engine credentials and derived caches stay out.
var exported = []string{
	"profiles", "prefs", "favorites", "watchlist", "taste", "progress", "seen", "history",
	"lists", "list_items", "hidden", "follows", "reminders", "series_rules", "recordings",
	"aliases", "regroups", "device_names", "settings", "tracks", "places", "picked", "guides", "guide_choices", "screen_config",
	"channel_edits", "group_edits", "house_groups", "house_group_items", "pictures", "scope_sorts", "scope_items", "screen_locks", "saved_programs",
	"subtitles",
}

// PushKeySetting is the setting with the key that signs this house's push messages.
const PushKeySetting = "push-key"

// GroupsSetting is the setting with how the house orders and names its groups.
const GroupsSetting = "groups"

// secretSettings are the settings that hold a secret: the engine's login, the push key, and the
// house's keys and logins at the services it uses (services.go).
var secretSettings = []string{sourceSetting, PushKeySetting, SubtitleServiceSetting, TraktSetting}

// late are tables that came after the first export files. A file that says nothing about one
// leaves what is there: an old file must not take the screens' settings away, or the names and
// locks the house gave its channels.
var late = map[string]bool{"screen_config": true, "channel_edits": true, "group_edits": true, "house_groups": true, "house_group_items": true,
	"pictures": true, "scope_sorts": true, "scope_items": true, "screen_locks": true, "saved_programs": true, "subtitles": true}

// lateSettings are settings that came after the first export files. They are left alone in the same way.
var lateSettings = []string{GroupsSetting}

// unsaid are the late settings that a file says nothing about.
func (in export) unsaid() []string {
	return slices.DeleteFunc(slices.Clone(lateSettings), func(name string) bool {
		return slices.ContainsFunc(in.Tables["settings"], func(row map[string]any) bool { return row["name"] == name })
	})
}

// here are the tables no file has, because they hold what this server gave a browser, a screen or a
// program: where to send notifications, the keys of other programs, and the wrong PINs. Their rows go
// with their person, who is made anew, so an import puts them back for everybody the file still has.
// true: only while their PIN is the one that was counted, as when it is changed (UpdateProfile).
var here = map[string]bool{"push": false, "tokens": false, "pin_tries": true, "pin_strangers": true}

// kept names the rows of a table that an export leaves out and an import leaves alone:
// secrets, and guides at an address somebody typed, which may hold a password.
var kept = map[string]string{
	"settings": "name IN ('" + strings.Join(secretSettings, "', '") + "')",
	"guides":   "preset = ''",
}

func whereExported(table string) string {
	if k := kept[table]; k != "" {
		return " WHERE NOT (" + k + ")"
	}
	return ""
}

const (
	exportFormat = 1
	exportsKept  = 14
)

// ErrNotExport is returned by Import for a file it can't use. Nothing was changed.
var ErrNotExport = errors.New("store: not a usable export")

// ErrImportPIN means that the restored household would have locks but no way to open them.
var ErrImportPIN = errors.New("store: no adult PIN for the locks after import")

type export struct {
	Format int                         `json:"format"`
	At     int64                       `json:"at"`
	Tables map[string][]map[string]any `json:"tables"`
}

// Export writes what people decided as JSON.
func (s *Store) Export(ctx context.Context, w io.Writer) error {
	out := export{Format: exportFormat, At: s.now().Unix(), Tables: map[string][]map[string]any{}}
	tx, err := s.r.BeginTx(ctx, &sql.TxOptions{ReadOnly: true}) // one consistent view
	if err != nil {
		return fmt.Errorf("store: export: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // nothing was written
	for _, table := range exported {
		rows, err := tx.QueryContext(ctx, "SELECT * FROM "+table+whereExported(table))
		if err != nil {
			return fmt.Errorf("store: export %s: %w", table, err)
		}
		list, err := scanMaps(rows)
		if err != nil {
			return fmt.Errorf("store: export %s: %w", table, err)
		}
		out.Tables[table] = list
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", " ")
	if err := enc.Encode(out); err != nil {
		return fmt.Errorf("store: export: %w", err)
	}
	return nil
}

func scanMaps(rows *sql.Rows) ([]map[string]any, error) {
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		m := make(map[string]any, len(cols))
		for i, c := range cols {
			m[c] = vals[i]
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// Import replaces people and their choices with an export. It is all or
// nothing, and refuses a file without an adult in it.
func (s *Store) Import(ctx context.Context, r io.Reader) error {
	var in export
	dec := json.NewDecoder(r)
	dec.UseNumber()
	if err := dec.Decode(&in); err != nil {
		return fmt.Errorf("%w: %w", ErrNotExport, err)
	}
	if in.Format != exportFormat {
		return fmt.Errorf("%w: format %d is not one this build reads", ErrNotExport, in.Format)
	}
	if !slices.ContainsFunc(in.Tables["profiles"], func(p map[string]any) bool { return p["kind"] == Adult }) {
		return fmt.Errorf("%w: it has no adult profile, so nothing was changed", ErrNotExport)
	}
	err := s.tx(ctx, func(tx *sql.Tx) error {
		theirs, err := leftTo(ctx, tx, in)
		if err != nil {
			return err
		}
		held, err := heldHere(ctx, tx)
		if err != nil {
			return err
		}
		// Children first; profiles take what hangs off them.
		for _, table := range slices.Backward(exported) {
			if _, said := in.Tables[table]; !said && late[table] {
				continue
			}
			q, args := "DELETE FROM "+table+whereExported(table), []any(nil)
			if table == "settings" {
				for _, name := range in.unsaid() {
					q, args = q+" AND name <> ?", append(args, name)
				}
			}
			if _, err := tx.ExecContext(ctx, q, args...); err != nil {
				return fmt.Errorf("store: import %s: %w", table, err)
			}
		}
		for _, table := range exported {
			if err := importTable(ctx, tx, table, append(in.Tables[table], theirs[table]...)); err != nil {
				return fmt.Errorf("store: import %s: %w", table, err)
			}
		}
		if err := putBack(ctx, tx, held); err != nil {
			return err
		}
		// An older file replaces the profiles but leaves the house's locks. Check the
		// combination before committing, while the original profiles can still be kept.
		var stranded bool
		if err := tx.QueryRowContext(ctx, "SELECT ("+asksPIN+") AND NOT EXISTS (SELECT 1 FROM profiles WHERE kind = ? AND pin <> '')", Adult).Scan(&stranded); err != nil {
			return fmt.Errorf("store: checking locks after import: %w", err)
		}
		if stranded {
			return ErrImportPIN
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.undos.forget()
	s.touchAll()
	return s.loadAliases(ctx)
}

// leftTo is what a file that says nothing about a late table leaves to the people in it. The rows go with
// their person, who is made anew, so they have to be put back.
func leftTo(ctx context.Context, tx *sql.Tx, in export) (map[string][]map[string]any, error) {
	out := map[string][]map[string]any{}
	for table := range late {
		if _, said := in.Tables[table]; said {
			continue
		}
		rows, err := tx.QueryContext(ctx, "SELECT * FROM "+table)
		if err != nil {
			return nil, fmt.Errorf("store: import %s: %w", table, err)
		}
		list, err := scanMaps(rows)
		if err != nil {
			return nil, fmt.Errorf("store: import %s: %w", table, err)
		}
		for _, row := range list {
			if who, ok := row["profile"]; ok && slices.ContainsFunc(in.Tables["profiles"], func(p map[string]any) bool { return p["id"] == who }) {
				out[table] = append(out[table], row)
			}
		}
	}
	return out, nil
}

// heldHere reads what is in the tables of here, each row with its person's PIN as it is now.
func heldHere(ctx context.Context, tx *sql.Tx) (map[string][]map[string]any, error) {
	out := map[string][]map[string]any{}
	for table := range here {
		rows, err := tx.QueryContext(ctx, "SELECT t.*, p.pin AS had_pin FROM "+table+" t JOIN profiles p ON p.id = t.profile")
		if err != nil {
			return nil, fmt.Errorf("store: import %s: %w", table, err)
		}
		if out[table], err = scanMaps(rows); err != nil {
			return nil, fmt.Errorf("store: import %s: %w", table, err)
		}
	}
	return out, nil
}

// putBack writes those rows again, for the people who are there after the file. The screens were never taken away.
func putBack(ctx context.Context, tx *sql.Tx, held map[string][]map[string]any) error {
	rows, err := tx.QueryContext(ctx, "SELECT id, pin FROM profiles")
	if err != nil {
		return fmt.Errorf("store: import: who is there: %w", err)
	}
	people, err := scanMaps(rows)
	if err != nil {
		return fmt.Errorf("store: import: who is there: %w", err)
	}
	pins := map[any]any{}
	for _, p := range people {
		pins[p["id"]] = p["pin"]
	}
	for table, list := range held {
		list = slices.DeleteFunc(list, func(row map[string]any) bool {
			pin, there := pins[row["profile"]]
			return !there || here[table] && pin != row["had_pin"]
		})
		if err := importTable(ctx, tx, table, list); err != nil {
			return fmt.Errorf("store: import %s: %w", table, err)
		}
	}
	return nil
}

func importTable(ctx context.Context, tx *sql.Tx, table string, list []map[string]any) error {
	// Column names from the file go into SQL only if the table really has them.
	rows, err := tx.QueryContext(ctx, "SELECT * FROM "+table+" LIMIT 0")
	if err != nil {
		return err
	}
	cols, err := rows.Columns()
	bytes := map[string]bool{} // JSON has no bytes: they are in the file as base64
	if types, terr := rows.ColumnTypes(); terr != nil {
		err = errors.Join(err, terr)
	} else {
		for _, c := range types {
			bytes[c.Name()] = c.DatabaseTypeName() == "BLOB"
		}
	}
	if cerr := rows.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	for _, row := range list {
		name, _ := row["name"].(string)
		if table == "settings" && slices.Contains(secretSettings, name) || table == "guides" && (row["preset"] == nil || row["preset"] == "") {
			continue
		}
		var names []string
		var args []any
		for _, c := range cols {
			v, ok := row[c]
			if !ok {
				continue
			}
			if n, isNum := v.(json.Number); isNum {
				if i, err := n.Int64(); err == nil {
					v = i
				} else if f, err := n.Float64(); err == nil {
					v = f
				}
			}
			if s, isText := v.(string); isText && bytes[c] {
				if v, err = base64.StdEncoding.DecodeString(s); err != nil {
					return fmt.Errorf("%s: %w", c, err)
				}
			}
			names = append(names, c)
			args = append(args, v)
		}
		if len(names) == 0 {
			return errors.New("a row with no known columns")
		}
		q := "INSERT INTO " + table + " (" + strings.Join(names, ", ") + ") VALUES (?" + strings.Repeat(", ?", len(names)-1) + ")"
		if _, err := tx.ExecContext(ctx, q, args...); err != nil {
			return err
		}
	}
	return nil
}

// ExportDay writes today's export into dir unless it is there already, keeps
// the newest two weeks, and returns the path.
func (s *Store) ExportDay(ctx context.Context, dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("store: export directory: %w", err)
	}
	path := filepath.Join(dir, "tallylamp-"+s.now().Format("2006-01-02")+".json")
	if _, err := os.Stat(path); err == nil {
		return path, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("store: export: %w", err)
	}
	tmp, err := os.CreateTemp(dir, "export-*.tmp") // 0600
	if err != nil {
		return "", fmt.Errorf("store: export: %w", err)
	}
	defer os.Remove(tmp.Name()) // gone already after the rename
	err = s.Export(ctx, tmp)
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		return "", fmt.Errorf("store: export: %w", err)
	}
	old, err := filepath.Glob(filepath.Join(dir, "tallylamp-????-??-??.json"))
	if err != nil {
		return path, fmt.Errorf("store: old exports: %w", err)
	}
	slices.Sort(old)
	for _, p := range old[:max(0, len(old)-exportsKept)] {
		if err := os.Remove(p); err != nil {
			return path, fmt.Errorf("store: old exports: %w", err)
		}
	}
	return path, nil
}

// Maintain runs until ctx ends: a daily export into dir and the trimming of
// what has aged out.
func (s *Store) Maintain(ctx context.Context, dir string, log *slog.Logger) {
	tick := time.NewTicker(time.Hour)
	defer tick.Stop()
	for {
		// A household that isn't set up has nothing to keep, and an empty export
		// must not push real ones out.
		if _, ok, err := s.PasswordHash(ctx); err != nil {
			log.Error("maintenance: read household", "err", err)
		} else if ok {
			if _, err := s.ExportDay(ctx, dir); err != nil {
				log.Error("nightly export failed", "err", err)
			}
		}
		if err := s.Trim(ctx); err != nil {
			log.Error("maintenance: trim", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// Trim drops history older than a year, title details and former places older than
// 30 days, reminders a day past, and sessions unused for a year.
func (s *Store) Trim(ctx context.Context) error {
	now := s.now()
	for _, t := range []struct {
		q      string
		before time.Time
	}{
		{"DELETE FROM history WHERE at < ?", now.AddDate(-1, 0, 0)},
		{"DELETE FROM titles WHERE fetched < ?", now.AddDate(0, 0, -180)}, // what a film is about does not change
		{"DELETE FROM reminders WHERE start < ?", now.AddDate(0, 0, -1)},
		{"DELETE FROM list_trash WHERE at < ?", now.Add(-trashKept)},
		{"DELETE FROM screen_logs WHERE at < ?", now.Add(-screenLogKept)},
		{"DELETE FROM devices WHERE last_seen < ?", now.AddDate(-1, 0, 0)},
	} {
		if _, err := s.exec(ctx, t.q, t.before.Unix()); err != nil {
			return err
		}
	}
	month := now.AddDate(0, 0, -30).UnixMilli()
	for _, q := range []string{
		"DELETE FROM places WHERE moved > 0 AND moved < ?",                    // not the places of other versions (apart.go)
		"DELETE FROM progress WHERE pos = 0 AND finished = 0 AND updated < ?", // places that were taken away
	} {
		if _, err := s.exec(ctx, q, month); err != nil {
			return err
		}
	}
	return nil
}
