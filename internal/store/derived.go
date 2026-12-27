package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// ---- aliases ----

func (s *Store) loadAliases(ctx context.Context) error {
	m := map[string]string{}
	err := s.query(ctx, func(r *sql.Rows) error {
		var old, nw string
		if err := r.Scan(&old, &nw); err != nil {
			return err
		}
		m[old] = nw
		return nil
	}, "SELECT old, new FROM aliases")
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.aliases = m
	s.mu.Unlock()
	return nil
}

// Resolve follows a key to its current name. A show's alias covers its seasons
// and episodes.
func (s *Store) Resolve(key string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if nw, ok := s.aliases[key]; ok {
		return nw
	}
	if strings.HasPrefix(key, "s:") {
		if i := strings.IndexByte(key, '/'); i > 0 {
			if nw, ok := s.aliases[key[:i]]; ok {
				return nw + key[i:]
			}
		}
	}
	return key
}

// Every column a key can sit in. newest names the column that decides which of
// two rows survives when both the old and the new key exist; empty keeps the
// row already under the new key.
var keyed = []struct{ table, owner, newest string }{
	{"favorites", "profile", ""},
	{"watchlist", "profile", ""},
	{"taste", "profile", ""},
	{"progress", "profile", "updated"},
	{"seen", "profile", "at"},
	{"hidden", "profile", ""},
	{"follows", "profile", ""},
	{"reminders", "profile", ""},
	{"list_items", "list", ""},
	{"guide_choices", "", ""},
	{"channel_edits", "", ""},
	{"house_group_items", "grp", ""},
	{"subtitles", "", ""},
}

// unsourced also follow a renamed key, but do not know the rows behind it.
var unsourced = []struct{ table, owner, newest string }{
	{"tracks", "profile", "at"},
	{"places", "profile", ""},
	{"picked", "profile", "at"},
	{"screen_channels", "screen", "at"},
	{"scope_items", "profile", ""},
}

var references = []struct{ table, column string }{
	{"history", "key"},
	{"reminders", "channel"},
	{"recordings", "channel"},
	{"recordings", "event"},
	{"series_rules", "channel"},
	{"line_log", "key"},
	{"line_log", "channel"},
	{"line_log", "after"},
	{"channel_edits", "logo"},
}

// AddAliases records that old keys are now known by new ones, and rewrites
// everything saved under the old keys.
func (s *Store) AddAliases(ctx context.Context, renames map[string]string) error {
	if len(renames) == 0 {
		return nil
	}
	now := s.now().Unix()
	err := s.tx(ctx, func(tx *sql.Tx) error {
		for _, old := range slices.Sorted(maps.Keys(renames)) { // of several that become one the same one wins every time
			nw := renames[old]
			// Follow a chain inside this batch; a loop means nothing moved.
			for hops := 0; hops < len(renames); hops++ {
				next, ok := renames[nw]
				if !ok {
					break
				}
				nw = next
			}
			if old == "" || nw == "" || old == nw || renames[nw] != "" {
				continue
			}
			for _, q := range []struct {
				sql  string
				args []any
			}{
				{"DELETE FROM aliases WHERE old = ?", []any{nw}}, // the new name is current again
				{"UPDATE aliases SET new = ?, at = ? WHERE new = ?", []any{nw, now, old}},
				{"INSERT INTO aliases (old, new, at) VALUES (?, ?, ?) ON CONFLICT (old) DO UPDATE SET new = excluded.new, at = excluded.at", []any{old, nw, now}},
			} {
				if _, err := tx.ExecContext(ctx, q.sql, q.args...); err != nil {
					return fmt.Errorf("store: alias: %w", err)
				}
			}
			if err := rewrite(ctx, tx, old, nw); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.touchAll()
	return s.loadAliases(ctx)
}

func rewrite(ctx context.Context, tx *sql.Tx, old, nw string) error {
	lo, hi := under(old)
	nlo, nhi := under(nw)
	// ?1 old, ?2 new; the key itself and everything below it.
	match := func(col string) string {
		return fmt.Sprintf("(%[1]s = ?1 OR (%[1]s >= ?3 AND %[1]s < ?4))", col)
	}
	moved := func(col string) string { return fmt.Sprintf("?2 || substr(%s, length(?1) + 1)", col) }
	if err := joinEdits(ctx, tx, old, nw); err != nil {
		return err
	}
	for _, t := range slices.Concat(keyed, unsourced) {
		if t.newest != "" {
			q := fmt.Sprintf(`DELETE FROM %[1]s AS n WHERE (n.key = ?2 OR (n.key >= ?5 AND n.key < ?6))
				AND EXISTS (SELECT 1 FROM %[1]s AS o WHERE o.%[2]s = n.%[2]s AND o.key = ?1 || substr(n.key, length(?2) + 1) AND o.%[3]s > n.%[3]s)`,
				t.table, t.owner, t.newest)
			if _, err := tx.ExecContext(ctx, q, old, nw, lo, hi, nlo, nhi); err != nil {
				return fmt.Errorf("store: alias %s: %w", t.table, err)
			}
		}
		up := fmt.Sprintf("UPDATE OR IGNORE %s SET key = %s WHERE %s", t.table, moved("key"), match("key"))
		if _, err := tx.ExecContext(ctx, up, old, nw, lo, hi); err != nil {
			return fmt.Errorf("store: alias %s: %w", t.table, err)
		}
		del := fmt.Sprintf("DELETE FROM %s WHERE %s", t.table, match("key"))
		if _, err := tx.ExecContext(ctx, del, old, nil, lo, hi); err != nil {
			return fmt.Errorf("store: alias %s: %w", t.table, err)
		}
	}
	// Two channels that become one may both have been saved at the same hour: then it is one.
	for _, q := range []string{"UPDATE OR IGNORE saved_programs SET channel = ?2 WHERE channel = ?1", "DELETE FROM saved_programs WHERE channel = ?1 AND ?2 <> ''"} {
		if _, err := tx.ExecContext(ctx, q, old, nw); err != nil {
			return fmt.Errorf("store: alias saved_programs: %w", err)
		}
	}
	for _, t := range references {
		up := fmt.Sprintf("UPDATE %s SET %s = %s WHERE %s", t.table, t.column, moved(t.column), match(t.column))
		if _, err := tx.ExecContext(ctx, up, old, nw, lo, hi); err != nil {
			return fmt.Errorf("store: alias %s: %w", t.table, err)
		}
	}
	return nil
}

// KeyIndex is what Reconcile needs from a freshly built catalog.
type KeyIndex interface {
	Has(key string) bool
	KeyOf(src model.SourceID) (string, bool)
}

// Reconcile follows saved keys across a catalog rebuild. Call it only with a
// complete catalog. A saved key that vanished and whose sources now all sit
// under one new key is aliased to it; one whose sources split is put on the
// "needs a look" list, but for a lock and a place in a group of the house, which every part gets (shareEdits).
// It returns how many keys moved, or gave something to their parts.
func (s *Store) Reconcile(ctx context.Context, idx KeyIndex) (int, error) {
	type saved struct {
		title   string
		sources map[model.SourceID]bool
	}
	decided := map[string]*saved{}
	add := func(key, snapBody string) error {
		if len(key) < 2 || key[1] != ':' || !strings.ContainsRune("cms", rune(key[0])) {
			return nil // events are dated, teams and groups are names
		}
		sn, err := decodeSnap(snapBody)
		if err != nil {
			return err
		}
		// A reminder's key is channel@start. The channel is what moves; renaming the whole key to its
		// channel would make two reminders on one channel one.
		key, _, _ = strings.Cut(key, "@")
		root, episode := key, false
		if i := strings.IndexByte(key, '/'); i > 0 && key[0] == 's' {
			root, episode = key[:i], true
		}
		d := decided[root]
		if d == nil {
			d = &saved{sources: map[model.SourceID]bool{}}
			decided[root] = d
		}
		if !episode {
			d.title = sn.Title
		}
		for _, src := range sn.Sources {
			// An episode vouches for its show only through the series rows.
			if !episode || strings.HasPrefix(string(src), "series:") {
				d.sources[src] = true
			}
		}
		return nil
	}
	var queries []string
	for _, t := range keyed {
		queries = append(queries, "SELECT key, snap FROM "+t.table)
	}
	queries = append(queries, "SELECT key, snap FROM history", "SELECT channel, snap FROM recordings", "SELECT channel, snap FROM saved_programs")
	for _, q := range queries {
		err := s.query(ctx, func(r *sql.Rows) error {
			var key, snap string
			if err := r.Scan(&key, &snap); err != nil {
				return err
			}
			return add(key, snap)
		}, q)
		if err != nil {
			return 0, err
		}
	}

	// A key that exists again must stop redirecting.
	s.mu.RLock()
	var back []string
	for old := range s.aliases {
		if idx.Has(old) {
			back = append(back, old)
		}
	}
	s.mu.RUnlock()
	for _, old := range back {
		if _, err := s.exec(ctx, "DELETE FROM aliases WHERE old = ?", old); err != nil {
			return 0, err
		}
	}
	if len(back) > 0 {
		if err := s.loadAliases(ctx); err != nil {
			return 0, err
		}
	}

	renames, splits := map[string]string{}, map[string]map[string][]model.SourceID{}
	for key, d := range decided {
		here := idx.Has(key)
		if here {
			if _, err := s.exec(ctx, "DELETE FROM attention WHERE key = ?", key); err != nil {
				return 0, err
			}
			if !strings.HasPrefix(key, "c:") || len(d.sources) < 2 {
				continue
			}
		}
		targets := map[string][]model.SourceID{}
		for _, src := range slices.Sorted(maps.Keys(d.sources)) {
			if k, ok := idx.KeyOf(src); ok {
				targets[k] = append(targets[k], src)
			}
		}
		switch {
		case here:
			// A variant can leave a channel while another still has the original key.
			if len(targets) > 1 && len(targets[key]) > 0 {
				splits[key] = targets
			}
		case len(targets) == 1:
			for k := range targets {
				renames[key] = k
			}
		case len(targets) > 1:
			_, err := s.exec(ctx, "INSERT INTO attention (key, title, at) VALUES (?, ?, ?) ON CONFLICT (key) DO NOTHING",
				key, d.title, s.now().Unix())
			if err != nil {
				return 0, err
			}
			splits[key] = targets
		}
	}
	moved := len(renames)
	if len(splits) > 0 {
		if err := s.tx(ctx, func(tx *sql.Tx) error {
			for key, parts := range splits {
				more, err := s.shareEdits(ctx, tx, key, parts)
				if err != nil {
					return err
				}
				if more {
					moved++
				}
			}
			return nil
		}); err != nil {
			return 0, err
		}
	}
	return moved, s.AddAliases(ctx, renames)
}

// NeedsLook lists saved keys a rebuild could not follow.
func (s *Store) NeedsLook(ctx context.Context) ([]Item, error) {
	var out []Item
	err := s.query(ctx, func(r *sql.Rows) error {
		var it Item
		if err := r.Scan(&it.Key, &it.Snap.Title, &it.Added); err != nil {
			return err
		}
		out = append(out, it)
		return nil
	}, "SELECT key, title, at FROM attention ORDER BY at DESC, key")
	return out, err
}

// ---- curator corrections ----

// Regroup is an adult's correction: take a source out of its group ("apart")
// or put it under Key ("join").
type Regroup struct {
	Source model.SourceID
	Verb   string
	Key    string
}

// SetRegroup stores the latest correction for a source.
func (s *Store) SetRegroup(ctx context.Context, r Regroup) error {
	_, err := s.exec(ctx, `INSERT INTO regroups (source, verb, key, at) VALUES (?, ?, ?, ?)
		ON CONFLICT (source) DO UPDATE SET verb = excluded.verb, key = excluded.key, at = excluded.at`,
		string(r.Source), r.Verb, s.Resolve(r.Key), s.now().Unix())
	return err
}

// Regroups lists the corrections, oldest first, for the curator.
func (s *Store) Regroups(ctx context.Context) ([]Regroup, error) {
	var out []Regroup
	err := s.query(ctx, func(r *sql.Rows) error {
		var v Regroup
		var src string
		if err := r.Scan(&src, &v.Verb, &v.Key); err != nil {
			return err
		}
		v.Source = model.SourceID(src)
		out = append(out, v)
		return nil
	}, "SELECT source, verb, key FROM regroups ORDER BY at, source")
	return out, err
}

// ---- derived caches ----

// PutTitle caches a title's on-demand details. The encoding is the caller's.
func (s *Store) PutTitle(ctx context.Context, key string, body []byte) error {
	_, err := s.exec(ctx, `INSERT INTO titles (key, body, fetched) VALUES (?, ?, ?)
		ON CONFLICT (key) DO UPDATE SET body = excluded.body, fetched = excluded.fetched`,
		s.Resolve(key), body, s.now().Unix())
	return err
}

// Title reads cached details and when they were fetched.
func (s *Store) Title(ctx context.Context, key string) ([]byte, time.Time, error) {
	var body []byte
	var at int64
	err := s.row(ctx, "SELECT body, fetched FROM titles WHERE key = ?", []any{s.Resolve(key)}, &body, &at)
	return body, time.Unix(at, 0), err
}

// Titles reads all cached details.
func (s *Store) Titles(ctx context.Context, fn func(key string, body []byte) error) error {
	return s.query(ctx, func(r *sql.Rows) error {
		var key string
		var body []byte
		if err := r.Scan(&key, &body); err != nil {
			return err
		}
		return fn(key, body)
	}, "SELECT key, body FROM titles")
}

// TitlesKnown says for which titles there are details, and since when.
func (s *Store) TitlesKnown(ctx context.Context) (map[string]time.Time, error) {
	out := map[string]time.Time{}
	err := s.query(ctx, func(r *sql.Rows) error {
		var key string
		var at int64
		if err := r.Scan(&key, &at); err != nil {
			return err
		}
		out[key] = time.Unix(at, 0)
		return nil
	}, "SELECT key, fetched FROM titles")
	return out, err
}

// SavePart keeps one part of the last catalog, so a restart is instant. The
// encoding is the caller's.
func (s *Store) SavePart(ctx context.Context, part string, body []byte) error {
	_, err := s.exec(ctx, `INSERT INTO snapshot (part, body, saved) VALUES (?, ?, ?)
		ON CONFLICT (part) DO UPDATE SET body = excluded.body, saved = excluded.saved`, part, body, s.now().Unix())
	return err
}

// LoadPart reads it back; ErrNotFound when it was never saved.
func (s *Store) LoadPart(ctx context.Context, part string) (body []byte, saved time.Time, err error) {
	var at int64
	err = s.row(ctx, "SELECT body, saved FROM snapshot WHERE part = ?", []any{part}, &body, &at)
	return body, time.Unix(at, 0), err
}

// ---- the house log ----

// logKept is how long changes of hands are remembered.
const logKept = 30 * 24 * time.Hour

// LineEntry is one change of hands on the line.
type LineEntry struct {
	ID    int64
	At    int64
	Until int64
	Who   string
	Where string
	What  string
	Why   string
	Key   string // of what was watched, when known
	Adult bool   // never shown to a kid

	Channel string // it was on: a game is in no list the day after
	After   string // the channel, or what else, that Why says came on after it
}

// LogLine adds an entry, drops old ones and returns the new id.
func (s *Store) LogLine(ctx context.Context, e LineEntry) (int64, error) {
	if e.At == 0 {
		e.At = s.now().Unix()
	}
	if _, err := s.exec(ctx, "DELETE FROM line_log WHERE at < ?", s.now().Add(-logKept).Unix()); err != nil {
		return 0, err
	}
	st, err := s.stmt(ctx, s.w, `INSERT INTO line_log (at, until, who, place, what, why, key, adult, channel, after)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`)
	if err != nil {
		return 0, err
	}
	var id int64
	err = st.QueryRowContext(ctx, e.At, e.Until, e.Who, e.Where, e.What, e.Why, s.Resolve(e.Key), e.Adult, s.Resolve(e.Channel), s.Resolve(e.After)).Scan(&id)
	return id, err
}

// EndLine closes an entry. An empty why keeps the one it had; after is the key of what why names, if it does.
func (s *Store) EndLine(ctx context.Context, id, until int64, why, after string) error {
	return s.execOne(ctx, "UPDATE line_log SET until = ?1, why = CASE WHEN ?2 = '' THEN why ELSE ?2 END, after = ?3 WHERE id = ?4", until, why, s.Resolve(after), id)
}

// JoinLine says who else watched during an entry.
func (s *Store) JoinLine(ctx context.Context, id int64, who, where string) error {
	return s.execOne(ctx, "UPDATE line_log SET who = ?, place = ? WHERE id = ?", who, where, id)
}

// ClearLog forgets every entry that is over.
func (s *Store) ClearLog(ctx context.Context) error {
	_, err := s.exec(ctx, "DELETE FROM line_log WHERE until > 0")
	return err
}

// LineLog lists entries, newest first, from before an entry on when its id is given.
func (s *Store) LineLog(ctx context.Context, before int64, limit int) ([]LineEntry, error) {
	var out []LineEntry
	err := s.query(ctx, func(r *sql.Rows) error {
		var e LineEntry
		if err := r.Scan(&e.ID, &e.At, &e.Until, &e.Who, &e.Where, &e.What, &e.Why, &e.Key, &e.Adult, &e.Channel, &e.After); err != nil {
			return err
		}
		out = append(out, e)
		return nil
	}, "SELECT id, at, until, who, place, what, why, key, adult, channel, after FROM line_log WHERE at >= ?1 AND (?2 = 0 OR id < ?2) ORDER BY id DESC LIMIT ?3",
		s.now().Add(-logKept).Unix(), before, limit)
	return out, err
}

// ---- the variant an adult chose ----

const firstVariants = "first_variants"

// FirstVariants maps a channel to the source an adult chose to try first.
func (s *Store) FirstVariants(ctx context.Context) (map[string]model.SourceID, error) {
	out := map[string]model.SourceID{}
	_, err := s.Setting(ctx, firstVariants, &out)
	return out, err
}

// SetFirstVariant keeps the choice for a channel; an empty source forgets it.
func (s *Store) SetFirstVariant(ctx context.Context, channel string, src model.SourceID) error {
	channel = s.Resolve(channel)
	return s.tx(ctx, func(tx *sql.Tx) error {
		all := map[string]model.SourceID{}
		var body string
		switch err := tx.QueryRowContext(ctx, "SELECT value FROM settings WHERE name = ?", firstVariants).Scan(&body); {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return fmt.Errorf("store: first variants: %w", err)
		default:
			if err := json.Unmarshal([]byte(body), &all); err != nil {
				return fmt.Errorf("store: first variants: %w", err)
			}
		}
		if src == "" {
			delete(all, channel)
		} else {
			all[channel] = src
		}
		b, err := json.Marshal(all)
		if err != nil {
			return fmt.Errorf("store: first variants: %w", err)
		}
		_, err = tx.ExecContext(ctx, putSetting, firstVariants, string(b))
		return err
	})
}
