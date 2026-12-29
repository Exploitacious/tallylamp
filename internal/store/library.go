package store

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// Snap is the small copy of how something looked when a person chose it, so it
// can be shown while the catalog loads, and the source rows it stood for, so a
// renamed key can be followed (see Reconcile).
type Snap struct {
	Kind   string    `json:"kind,omitempty"` // channel, event, film, show, episode, recording, team
	Title  string    `json:"title,omitempty"`
	Sub    string    `json:"sub,omitempty"`
	Year   int       `json:"year,omitempty"`
	Poster string    `json:"poster,omitempty"` // image id
	Wide   string    `json:"wide,omitempty"`
	Logo   string    `json:"logo,omitempty"`
	Tone   string    `json:"tone,omitempty"`
	Hue    model.Hue `json:"hue,omitempty"`
	Age    int       `json:"age,omitempty"` // from what age it is, when the guide rated it
	// Of: a recording that was asked for as the program the guide had then, not for hours somebody chose.
	Of bool `json:"of,omitempty"`
	// Sources are the engine rows behind the key; for an episode, include the
	// show's "series:" rows.
	Sources []model.SourceID `json:"src,omitempty"`
}

const emptySnap = "{}"

func encodeSnap(s Snap) (string, error) {
	b, err := json.Marshal(s)
	if err != nil {
		return "", fmt.Errorf("store: snapshot of a card: %w", err)
	}
	return string(b), nil
}

func decodeSnap(body string) (Snap, error) {
	var s Snap
	if err := json.Unmarshal([]byte(body), &s); err != nil {
		return s, fmt.Errorf("card snapshot: %w", err)
	}
	return s, nil
}

// under is the key range of everything below key: a show's seasons and episodes.
func under(key string) (lo, hi string) { return key + "/", key + "0" }

// Item is a key a person saved.
type Item struct {
	Key   string
	Snap  Snap
	Added int64
}

func (s *Store) items(ctx context.Context, q string, args ...any) ([]Item, error) {
	var out []Item
	err := s.query(ctx, func(r *sql.Rows) error {
		var it Item
		var snap string
		if err := r.Scan(&it.Key, &snap, &it.Added); err != nil {
			return err
		}
		var err error
		it.Snap, err = decodeSnap(snap)
		out = append(out, it)
		return err
	}, q, args...)
	return out, err
}

// ---- favorites: channels, in the person's order ----

// Favorites lists them in order.
func (s *Store) Favorites(ctx context.Context, profile string) ([]Item, error) {
	return s.items(ctx, "SELECT key, snap, added FROM favorites WHERE profile = ? ORDER BY pos, added, key", profile)
}

// AddFavorite puts a key at the end; adding it again keeps its place.
func (s *Store) AddFavorite(ctx context.Context, profile, key string, snap Snap) error {
	body, err := encodeSnap(snap)
	if err != nil {
		return err
	}
	_, err = s.exec(ctx, `INSERT INTO favorites (profile, key, pos, snap, added)
		VALUES (?1, ?2, (SELECT COALESCE(MAX(pos), 0) + 1 FROM favorites WHERE profile = ?1), ?3, ?4)
		ON CONFLICT (profile, key) DO UPDATE SET snap = CASE WHEN excluded.snap = '{}' THEN snap ELSE excluded.snap END`,
		profile, s.Resolve(key), body, s.now().Unix())
	return s.touched(profile, err)
}

// RemoveFavorite takes it off.
func (s *Store) RemoveFavorite(ctx context.Context, profile, key string) error {
	_, err := s.exec(ctx, "DELETE FROM favorites WHERE profile = ? AND key = ?", profile, s.Resolve(key))
	return s.touched(profile, err)
}

// OrderFavorites puts the listed keys first, in that order. Keys not listed
// keep their relative order after them, and unknown keys are ignored, so a
// stale screen can't drop a favorite.
func (s *Store) OrderFavorites(ctx context.Context, profile string, keys []string) error {
	return s.touched(profile, s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "UPDATE favorites SET pos = pos + 1000000 WHERE profile = ?", profile); err != nil {
			return fmt.Errorf("store: order favorites: %w", err)
		}
		for i, k := range keys {
			if _, err := tx.ExecContext(ctx, "UPDATE favorites SET pos = ? WHERE profile = ? AND key = ?", i, profile, s.Resolve(k)); err != nil {
				return fmt.Errorf("store: order favorites: %w", err)
			}
		}
		_, err := tx.ExecContext(ctx, `UPDATE favorites SET pos = n.rank FROM
			(SELECT key, row_number() OVER (ORDER BY pos, added, key) AS rank FROM favorites WHERE profile = ?1) AS n
			WHERE favorites.profile = ?1 AND favorites.key = n.key`, profile)
		if err != nil {
			return fmt.Errorf("store: order favorites: %w", err)
		}
		return nil
	}))
}

// ---- simple per-profile sets: watchlist, hidden, follows ----

// The table names below are constants, never input.
func (s *Store) put(ctx context.Context, table, profile, key string, snap Snap) error {
	body, err := encodeSnap(snap)
	if err != nil {
		return err
	}
	_, err = s.exec(ctx, "INSERT INTO "+table+` (profile, key, snap, added) VALUES (?, ?, ?, ?)
		ON CONFLICT (profile, key) DO UPDATE SET snap = CASE WHEN excluded.snap = '{}' THEN snap ELSE excluded.snap END`,
		profile, s.Resolve(key), body, s.now().Unix())
	return s.touched(profile, err)
}

func (s *Store) remove(ctx context.Context, table, profile, key string) error {
	_, err := s.exec(ctx, "DELETE FROM "+table+" WHERE profile = ? AND key = ?", profile, s.Resolve(key))
	return s.touched(profile, err)
}

func (s *Store) set(ctx context.Context, table, profile string) ([]Item, error) {
	return s.items(ctx, "SELECT key, snap, added FROM "+table+" WHERE profile = ? ORDER BY added DESC, rowid DESC", profile)
}

// Watchlist lists saved films and shows, newest first.
func (s *Store) Watchlist(ctx context.Context, profile string) ([]Item, error) {
	return s.set(ctx, "watchlist", profile)
}

// AddWatch saves to the watchlist.
func (s *Store) AddWatch(ctx context.Context, profile, key string, snap Snap) error {
	return s.put(ctx, "watchlist", profile, key, snap)
}

// RemoveWatch takes it off the watchlist.
func (s *Store) RemoveWatch(ctx context.Context, profile, key string) error {
	return s.remove(ctx, "watchlist", profile, key)
}

// Hidden lists what a profile hid: channel keys, "group:<name>", and shows set
// aside (see SetAside).
func (s *Store) Hidden(ctx context.Context, profile string) ([]Item, error) {
	return s.set(ctx, "hidden", profile)
}

// Hide hides a channel or a provider group.
func (s *Store) Hide(ctx context.Context, profile, key string, snap Snap) error {
	return s.put(ctx, "hidden", profile, key, snap)
}

// Unhide brings it back.
func (s *Store) Unhide(ctx context.Context, profile, key string) error {
	return s.remove(ctx, "hidden", profile, key)
}

// Verdict is what somebody said about a film or a show: "more" like it, or "less".
type Verdict struct {
	Item
	Less bool
}

// Verdicts lists what somebody said about films and shows, newest first.
func (s *Store) Verdicts(ctx context.Context, profile string) ([]Verdict, error) {
	var out []Verdict
	for _, less := range []bool{false, true} {
		items, err := s.items(ctx, "SELECT key, snap, added FROM taste WHERE profile = ? AND verdict = ? ORDER BY added DESC, rowid DESC", profile, verdict(less))
		if err != nil {
			return nil, err
		}
		for _, it := range items {
			out = append(out, Verdict{Item: it, Less: less})
		}
	}
	slices.SortStableFunc(out, func(a, b Verdict) int { return cmp.Compare(b.Added, a.Added) })
	return out, nil
}

func verdict(less bool) string {
	if less {
		return "less"
	}
	return "more"
}

// Judge keeps a verdict. The last one counts.
func (s *Store) Judge(ctx context.Context, profile, key string, less bool, snap Snap) error {
	body, err := encodeSnap(snap)
	if err != nil {
		return err
	}
	_, err = s.exec(ctx, `INSERT INTO taste (profile, key, verdict, snap, added) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (profile, key) DO UPDATE SET verdict = excluded.verdict, added = excluded.added,
			snap = CASE WHEN excluded.snap = '{}' THEN snap ELSE excluded.snap END`,
		profile, s.Resolve(key), verdict(less), body, s.now().Unix())
	return s.touched(profile, err)
}

// Unjudge takes a verdict back.
func (s *Store) Unjudge(ctx context.Context, profile, key string) error {
	return s.remove(ctx, "taste", profile, key)
}

// ForgetVerdicts takes all of them back.
func (s *Store) ForgetVerdicts(ctx context.Context, profile string) error {
	_, err := s.exec(ctx, "DELETE FROM taste WHERE profile = ?", profile)
	return s.touched(profile, err)
}

// Follows lists followed teams.
func (s *Store) Follows(ctx context.Context, profile string) ([]Item, error) {
	return s.set(ctx, "follows", profile)
}

// Follow follows a team.
func (s *Store) Follow(ctx context.Context, profile, key string, snap Snap) error {
	return s.put(ctx, "follows", profile, key, snap)
}

// Unfollow stops following.
func (s *Store) Unfollow(ctx context.Context, profile, key string) error {
	return s.remove(ctx, "follows", profile, key)
}

// ---- the sound and subtitles somebody picked ----

// Tracks reads what a profile picked last for a key: languages, empty when it never did.
func (s *Store) Tracks(ctx context.Context, profile, key string) (audio, text string, err error) {
	err = s.row(ctx, "SELECT audio, text FROM tracks WHERE profile = ? AND key = ?", []any{profile, s.Resolve(key)}, &audio, &text)
	if errors.Is(err, ErrNotFound) {
		err = nil
	}
	return audio, text, err
}

// SaveTracks remembers a choice. An empty one of the two keeps what was there.
func (s *Store) SaveTracks(ctx context.Context, profile, key, audio, text string) error {
	_, err := s.exec(ctx, `INSERT INTO tracks (profile, key, audio, text, at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (profile, key) DO UPDATE SET at = excluded.at,
			audio = CASE WHEN excluded.audio = '' THEN audio ELSE excluded.audio END,
			text = CASE WHEN excluded.text = '' THEN text ELSE excluded.text END`, profile, s.Resolve(key), audio, text, s.now().Unix())
	return err
}

// ---- progress: a person's place ----

const (
	// PlaceFloor is where a position starts to count as a place by itself. A write
	// below it replaces a real place only when somebody chose to be there, so
	// opening something from its start by accident loses nothing.
	PlaceFloor = 30.0
	// LongWay is how far apart two places are when moving from one to the other is
	// worth a way back.
	LongWay = 60.0

	spotsKept = 5                // per person and title
	spotFor   = 10 * time.Minute // watched at the new place: then the old one is no longer offered
)

// Progress is a place in a film, episode or recording.
type Progress struct {
	Key      string
	Source   model.SourceID
	Pos, Dur float64 // seconds; Dur 0 = unknown
	Finished bool
	Updated  time.Time
	Screen   string    // id of the screen it belongs to
	Place    string    // its name, for "on Kitchen iPad"
	Acted    time.Time // when somebody last did something about it there on purpose; zero: not known
	Snap     Snap

	// For SaveProgress only.
	Fresh bool  // the first since Acted: what it replaces may be worth a way back
	Meant bool  // they chose to be there: PlaceFloor does not apply
	Left  *Spot // where this screen was before Acted, when that is a long way off
}

// Holds reports whether it is a place to go on from.
func (p Progress) Holds() bool { return !p.Finished && p.Pos >= holdsFrom }

// holdsFrom is the first second that counts. What nobody chose is kept out as it is written (SaveProgress).
const holdsFrom = 1

// Spot is where somebody was before.
type Spot struct {
	Pos, Dur float64
	Place    string // the screen's name
	At       time.Time
}

// Saved says what SaveProgress did.
type Saved struct {
	Saved    bool
	Finished bool // the item just counted as watched
	Later    bool // not saved: somebody has done something about it since, elsewhere
}

// millis is a stored time; zero stays zero.
func millis(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

// hasSpots: a place on a channel is a moment in time, and there is no way back to those.
func hasSpots(key string) bool { return !strings.HasPrefix(key, "c:") && !strings.HasPrefix(key, "e:") }

// SaveProgress records a place. It is one statement in the common case, meant
// to be called every few seconds by every screen. It ignores:
//   - a write older than what is stored;
//   - a write from a screen where the last thing done on purpose is older than what
//     the stored place came from: that screen only woke up, came back or was closed;
//   - a position under PlaceFloor that nobody chose, when a real, unfinished place
//     exists.
//
// What was watched to its end counts as acted on at that moment.
func (s *Store) SaveProgress(ctx context.Context, profile string, p Progress) (Saved, error) {
	p.Key = s.Resolve(p.Key)
	if math.IsNaN(p.Pos) || math.IsNaN(p.Dur) || math.IsInf(p.Pos, 0) || math.IsInf(p.Dur, 0) || p.Pos < 0 || p.Dur < 0 {
		return Saved{}, fmt.Errorf("store: progress: position %v of %v is not a time", p.Pos, p.Dur)
	}
	if p.Dur > 0 && p.Pos > p.Dur {
		p.Pos = p.Dur
	}
	if p.Updated.IsZero() {
		p.Updated = s.now()
	}
	snap, err := encodeSnap(p.Snap)
	if err != nil {
		return Saved{}, err
	}
	const upsert = `INSERT INTO progress (profile, key, source, pos, dur, finished, updated, screen, place, snap, acted)
		VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10, CASE WHEN ?6 THEN max(?11, ?7) ELSE ?11 END)
		ON CONFLICT (profile, key) DO UPDATE SET
			source = excluded.source, pos = excluded.pos,
			dur = CASE WHEN excluded.dur > 0 THEN excluded.dur ELSE dur END,
			finished = excluded.finished, updated = excluded.updated,
			screen = excluded.screen, place = excluded.place, acted = excluded.acted,
			snap = CASE WHEN excluded.snap = '{}' THEN snap ELSE excluded.snap END
		WHERE excluded.updated >= progress.updated AND ?11 >= progress.acted
			AND (?12 OR NOT (excluded.pos < ?13 AND progress.pos >= ?13 AND progress.finished = 0))`
	args := []any{profile, p.Key, string(p.Source), p.Pos, p.Dur, p.Finished, p.Updated.UnixMilli(), p.Screen, p.Place, snap, millis(p.Acted), p.Meant, PlaceFloor}
	moving := (p.Fresh || p.Left != nil) && hasSpots(p.Key)
	other, err := s.otherVersion(ctx, profile, p) // apart.go
	if err != nil {
		return Saved{}, err
	}
	var n int64
	if p.Finished || moving || other {
		err = s.tx(ctx, func(tx *sql.Tx) error {
			if moving {
				if err := s.leave(ctx, tx, profile, p); err != nil {
					return err
				}
			}
			var was *Spot // the place in another version, which this write replaces
			if other {
				var err error
				if was, err = holding(ctx, tx, profile, p.Key); err != nil {
					return err
				}
			}
			res, err := tx.ExecContext(ctx, upsert, args...)
			if err != nil {
				return fmt.Errorf("store: progress: %w", err)
			}
			if n, err = res.RowsAffected(); err != nil || n == 0 {
				return err
			}
			if other {
				if err := setApart(ctx, tx, profile, p.Key, was, p.Dur); err != nil {
					return err
				}
			}
			if !p.Finished {
				return nil
			}
			if _, err := tx.ExecContext(ctx, putSeen, profile, p.Key, true, p.Updated.Unix(), snap); err != nil {
				return fmt.Errorf("store: mark watched: %w", err)
			}
			return nil
		})
	} else {
		n, err = s.exec(ctx, upsert, args...)
	}
	if err != nil {
		return Saved{}, err
	}
	if n == 0 {
		var acted int64
		err := s.row(ctx, "SELECT acted FROM progress WHERE profile = ? AND key = ?", []any{profile, p.Key}, &acted)
		if errors.Is(err, ErrNotFound) {
			err = nil
		}
		return Saved{Later: acted > millis(p.Acted)}, err
	}
	if p.Finished {
		s.touch(profile)
	}
	return Saved{Saved: true, Finished: p.Finished}, nil
}

// Measure gives everybody's place in a recording that is over its real length: the position stays, and what seen says is
// past the end by then counts as watched. The answer is whose places changed.
func (s *Store) Measure(ctx context.Context, key string, dur float64, seen func(pos float64) bool) ([]string, error) {
	type place struct {
		profile, snap string
		pos           float64
		finished      bool
		updated       int64
	}
	var all []place
	err := s.query(ctx, func(r *sql.Rows) error {
		var x place
		err := r.Scan(&x.profile, &x.pos, &x.finished, &x.snap, &x.updated)
		all = append(all, x)
		return err
	}, "SELECT profile, pos, finished, snap, updated FROM progress WHERE key = ? AND pos > 0 AND abs(dur - ?) >= 1", key, dur)
	if err != nil || len(all) == 0 {
		return nil, err
	}
	var moved []string
	err = s.tx(ctx, func(tx *sql.Tx) error {
		for _, x := range all {
			done := x.finished || seen(x.pos)
			// Not where somebody has watched on since it was read: that write knows the length, or is measured next time.
			res, err := tx.ExecContext(ctx, "UPDATE progress SET dur = ?, pos = min(pos, ?), finished = ? WHERE profile = ? AND key = ? AND updated = ?",
				dur, dur, done, x.profile, key, x.updated)
			if err != nil {
				return fmt.Errorf("store: the length of a place: %w", err)
			}
			if n, err := res.RowsAffected(); err != nil || n == 0 {
				continue
			}
			moved = append(moved, x.profile)
			if done && !x.finished {
				if _, err := tx.ExecContext(ctx, putSeen, x.profile, key, true, x.updated/1000, x.snap); err != nil {
					return fmt.Errorf("store: mark watched: %w", err)
				}
			}
		}
		// Where somebody was before is offered again only as far as there is something.
		if _, err := tx.ExecContext(ctx, "UPDATE places SET dur = ?, pos = min(pos, ?) WHERE key = ?", dur, dur, key); err != nil {
			return fmt.Errorf("store: the length of a place: %w", err)
		}
		return nil
	})
	for _, profile := range moved {
		s.touch(profile)
	}
	return moved, err
}

// leave notes the places a write takes somebody away from: where this screen was
// before the act, and where another screen had left them. A write that is about to
// be refused takes nobody anywhere.
func (s *Store) leave(ctx context.Context, tx *sql.Tx, profile string, p Progress) error {
	var pos, dur float64
	var finished bool
	var updated, acted int64
	var screen, place string
	err := tx.QueryRowContext(ctx, "SELECT pos, dur, finished, updated, acted, screen, place FROM progress WHERE profile = ? AND key = ?", profile, p.Key).
		Scan(&pos, &dur, &finished, &updated, &acted, &screen, &place)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("store: where they were: %w", err)
	}
	if err == nil {
		if updated > p.Updated.UnixMilli() || acted > millis(p.Acted) {
			return nil
		}
		if !finished && screen != p.Screen && pos >= PlaceFloor && math.Abs(pos-p.Pos) >= LongWay {
			if err := putSpot(ctx, tx, profile, p.Key, Spot{Pos: pos, Dur: dur, Place: place, At: time.UnixMilli(updated)}, p.Updated); err != nil {
				return err
			}
		}
	}
	if p.Left != nil {
		return putSpot(ctx, tx, profile, p.Key, *p.Left, p.Updated)
	}
	return nil
}

// putSpot keeps one, instead of any that is about the same, and drops the oldest.
func putSpot(ctx context.Context, tx *sql.Tx, profile, key string, at Spot, moved time.Time) error {
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{"DELETE FROM places WHERE profile = ? AND key = ? AND moved > 0 AND abs(pos - ?) < ?", []any{profile, key, at.Pos, LongWay}},
		{"INSERT OR REPLACE INTO places (profile, key, pos, dur, place, at, moved) VALUES (?, ?, ?, ?, ?, ?, ?)",
			[]any{profile, key, at.Pos, at.Dur, at.Place, at.At.UnixMilli(), moved.UnixMilli()}},
		{"DELETE FROM places WHERE profile = ?1 AND key = ?2 AND moved > 0 AND at NOT IN (SELECT at FROM places WHERE profile = ?1 AND key = ?2 ORDER BY moved DESC, at DESC LIMIT ?3)",
			[]any{profile, key, spotsKept}},
	} {
		if _, err := tx.ExecContext(ctx, q.sql, q.args...); err != nil {
			return fmt.Errorf("store: where they were: %w", err)
		}
	}
	return nil
}

// Leave notes where a screen was that could not save its place, because somebody had
// done something about it elsewhere.
func (s *Store) Leave(ctx context.Context, profile, key string, at Spot) error {
	key = s.Resolve(key)
	if !hasSpots(key) || at.Pos < PlaceFloor {
		return nil
	}
	return s.tx(ctx, func(tx *sql.Tx) error { return putSpot(ctx, tx, profile, key, at, at.At) })
}

// Before is where somebody was in a title before their place was moved a long way,
// until they have watched for a while where it is now.
func (s *Store) Before(ctx context.Context, profile, key string) (Spot, error) {
	var at Spot
	var ms int64
	err := s.row(ctx, `SELECT o.pos, o.dur, o.place, o.at FROM places AS o JOIN progress AS p USING (profile, key)
		WHERE o.profile = ? AND o.key = ? AND p.updated - o.moved <= ? AND (p.finished = 1 OR abs(p.pos - o.pos) >= ?)
		ORDER BY o.moved DESC, o.at DESC LIMIT 1`,
		[]any{profile, s.Resolve(key), spotFor.Milliseconds(), LongWay}, &at.Pos, &at.Dur, &at.Place, &ms)
	at.At = time.UnixMilli(ms)
	return at, err
}

func (s *Store) progress(ctx context.Context, where string, args ...any) ([]Progress, error) {
	return s.progressFrom(ctx, "progress", where, args...)
}

func (s *Store) progressFrom(ctx context.Context, from, where string, args ...any) ([]Progress, error) {
	var out []Progress
	err := s.query(ctx, func(r *sql.Rows) error {
		var p Progress
		var src, snap string
		var updated, acted int64
		if err := r.Scan(&p.Key, &src, &p.Pos, &p.Dur, &p.Finished, &updated, &p.Screen, &p.Place, &snap, &acted); err != nil {
			return err
		}
		p.Source, p.Updated = model.SourceID(src), time.UnixMilli(updated)
		if acted > 0 {
			p.Acted = time.UnixMilli(acted)
		}
		var err error
		p.Snap, err = decodeSnap(snap)
		out = append(out, p)
		return err
	}, "SELECT key, source, pos, dur, finished, updated, screen, place, snap, acted FROM "+from+" "+where, args...)
	return out, err
}

// A row without a place says that somebody took it away, and when: what a screen
// that was left open knows is older than that. Only SaveProgress reads those.
const someplace = " AND (pos > 0 OR finished = 1) "

// Progress reads one place.
func (s *Store) Progress(ctx context.Context, profile, key string) (Progress, error) {
	got, err := s.progress(ctx, "WHERE profile = ? AND key = ?"+someplace, profile, s.Resolve(key))
	if err != nil {
		return Progress{}, err
	}
	if len(got) == 0 {
		return Progress{}, ErrNotFound
	}
	return got[0], nil
}

// ProgressOf reads the places of many keys at once, for cards on a page. The
// map is keyed by the keys as asked.
func (s *Store) ProgressOf(ctx context.Context, profile string, keys []string) (map[string]Progress, error) {
	now := make(map[string][]string, len(keys))
	var want []string
	for _, k := range keys {
		r := s.Resolve(k)
		if now[r] == nil {
			want = append(want, r)
		}
		now[r] = append(now[r], k)
	}
	b, err := json.Marshal(want)
	if err != nil {
		return nil, fmt.Errorf("store: progress: %w", err)
	}
	got, err := s.progress(ctx, "WHERE profile = ? AND key IN (SELECT value FROM json_each(?))"+someplace, profile, string(b))
	out := make(map[string]Progress, len(got))
	for _, p := range got {
		for _, asked := range now[p.Key] {
			out[asked] = p
		}
	}
	return out, err
}

// ProgressUnder reads every episode place of a show, newest first.
func (s *Store) ProgressUnder(ctx context.Context, profile, show string) ([]Progress, error) {
	lo, hi := under(s.Resolve(show))
	return s.progress(ctx, "WHERE profile = ? AND key >= ? AND key < ?"+someplace+"ORDER BY updated DESC", profile, lo, hi)
}

// Continue lists unfinished places, newest first.
func (s *Store) Continue(ctx context.Context, profile string, limit int) ([]Progress, error) {
	return s.progress(ctx, "WHERE profile = ? AND finished = 0 AND pos >= 1 ORDER BY updated DESC LIMIT ?", profile, limit)
}

// Recent lists places, finished ones too, newest first: what somebody is in the
// middle of, and which shows have a next episode waiting.
func (s *Store) Recent(ctx context.Context, profile string, limit int) ([]Progress, error) {
	const newest = "(SELECT * FROM progress WHERE profile = ?1 AND finished = %d" + someplace + "ORDER BY updated DESC LIMIT ?2)"
	return s.progressFrom(ctx, "(SELECT * FROM "+fmt.Sprintf(newest, 0)+" UNION ALL SELECT * FROM "+fmt.Sprintf(newest, 1)+")",
		"ORDER BY updated DESC LIMIT ?2", profile, limit)
}

// SetAside is the prefix under which Hidden lists a show whose next episode is not
// to be offered, from the moment in Added until somebody watches it again.
const SetAside = "next:"

// RemoveProgress forgets a place, or every place under a show. A show then leaves
// "Continue watching" altogether: its next episode is not offered either, until
// more of it is watched.
func (s *Store) RemoveProgress(ctx context.Context, profile, key string) error {
	key = s.Resolve(key)
	lo, hi := under(key)
	return s.touched(profile, s.tx(ctx, func(tx *sql.Tx) error {
		if err := s.clear(ctx, tx, profile, key); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM places WHERE profile = ? AND (key = ? OR (key >= ? AND key < ?))", profile, key, lo, hi); err != nil {
			return fmt.Errorf("store: remove a place: %w", err)
		}
		if !strings.HasPrefix(key, "s:") {
			return nil
		}
		show, _, _ := strings.Cut(key, "/")
		_, err := tx.ExecContext(ctx, `INSERT INTO hidden (profile, key, snap, added) VALUES (?, ?, ?, ?)
			ON CONFLICT (profile, key) DO UPDATE SET added = excluded.added`, profile, SetAside+show, emptySnap, s.now().Unix())
		if err != nil {
			return fmt.Errorf("store: set a show aside: %w", err)
		}
		return nil
	}))
}

// ---- watched marks ----

const putSeen = `INSERT INTO seen (profile, key, seen, at, snap) VALUES (?, ?, ?, ?, ?)
	ON CONFLICT (profile, key) DO UPDATE SET seen = excluded.seen, at = excluded.at,
		snap = CASE WHEN excluded.snap = '{}' THEN snap ELSE excluded.snap END`

// MarkSeen marks a film, episode, season ("<show>/<n>") or show as watched or
// not. It replaces any narrower marks below the key; marking watched also
// clears the places there. So does taking the mark off a whole show or season: that is
// how it is started over, and an episode that was begun would be offered again.
func (s *Store) MarkSeen(ctx context.Context, profile, key string, seen bool, snap Snap) error {
	key = s.Resolve(key)
	body, err := encodeSnap(snap)
	if err != nil {
		return err
	}
	lo, hi := under(key)
	return s.touched(profile, s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "DELETE FROM seen WHERE profile = ? AND key >= ? AND key < ?", profile, lo, hi); err != nil {
			return fmt.Errorf("store: mark watched: %w", err)
		}
		if _, err := tx.ExecContext(ctx, putSeen, profile, key, seen, s.now().Unix(), body); err != nil {
			return fmt.Errorf("store: mark watched: %w", err)
		}
		if whole := strings.HasPrefix(key, "s:") && strings.Count(key, "/") < 2; !seen && !whole {
			return nil
		}
		// A film that was marked starts over in every version of it (apart.go).
		if _, err := tx.ExecContext(ctx, "DELETE FROM places WHERE profile = ? AND key = ? AND moved = 0", profile, key); err != nil {
			return fmt.Errorf("store: mark watched: %w", err)
		}
		// Marked by accident, and the mark taken off again: the place is one press away.
		if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO places (profile, key, pos, dur, place, at, moved)
			SELECT profile, key, pos, dur, place, updated, ?5 FROM progress
			WHERE profile = ?1 AND (key = ?2 OR (key >= ?3 AND key < ?4)) AND finished = 0 AND pos >= ?6 AND substr(key, 1, 2) NOT IN ('c:', 'e:')`,
			profile, key, lo, hi, s.now().UnixMilli(), PlaceFloor); err != nil {
			return fmt.Errorf("store: mark watched: %w", err)
		}
		return s.clear(ctx, tx, profile, key)
	}))
}

// clear takes the places at and under a key away and notes when that was, so that a
// screen that was left open cannot bring them back.
func (s *Store) clear(ctx context.Context, tx *sql.Tx, profile, key string) error {
	lo, hi := under(key)
	now := s.now().UnixMilli()
	_, err := tx.ExecContext(ctx, "UPDATE progress SET pos = 0, finished = 0, updated = ?, acted = ?, screen = '' WHERE profile = ? AND (key = ? OR (key >= ? AND key < ?))",
		now, now, profile, key, lo, hi)
	if err != nil {
		return fmt.Errorf("store: take a place away: %w", err)
	}
	return nil
}

// Mark is one stored watched or not-watched mark.
type Mark struct {
	Seen bool
	At   int64
}

// Marks is a profile's watched marks. Ask it with keys already resolved
// (Store.Resolve), which catalog keys always are.
type Marks map[string]Mark

// Seen reports whether key counts as watched. The narrowest mark wins. A mark
// on a season or show covers only episodes that had arrived by then (added),
// so new episodes show as new.
func (m Marks) Seen(key string, added time.Time) bool {
	if mark, ok := m[key]; ok {
		return mark.Seen
	}
	for strings.HasPrefix(key, "s:") {
		i := strings.LastIndexByte(key, '/')
		if i < 0 {
			break
		}
		key = key[:i]
		if mark, ok := m[key]; ok {
			return mark.Seen && (added.IsZero() || added.Unix() <= mark.At)
		}
	}
	return false
}

// SeenMarks reads a profile's marks.
func (s *Store) SeenMarks(ctx context.Context, profile string) (Marks, error) {
	out := Marks{}
	err := s.query(ctx, func(r *sql.Rows) error {
		var key string
		var m Mark
		if err := r.Scan(&key, &m.Seen, &m.At); err != nil {
			return err
		}
		out[key] = m
		return nil
	}, "SELECT key, seen, at FROM seen WHERE profile = ?", profile)
	return out, err
}

// ---- history ----

// sitting is how long a pause may last and still be the same history entry.
const sitting = 10 * time.Minute

// Watched is one history entry.
type Watched struct {
	ID     int64
	Key    string
	At     int64 // last moment watched
	Secs   float64
	Screen string
	Place  string
	Snap   Snap
}

// AddWatched adds watched time, joining it to the same sitting on the same
// screen.
func (s *Store) AddWatched(ctx context.Context, profile string, w Watched) error {
	if !(w.Secs > 0) { // also refuses NaN
		return nil
	}
	w.Secs = min(w.Secs, 3600)
	w.Key = s.Resolve(w.Key)
	if w.At == 0 {
		w.At = s.now().Unix()
	}
	snap, err := encodeSnap(w.Snap)
	if err != nil {
		return err
	}
	n, err := s.exec(ctx, `UPDATE history SET secs = secs + ?1, at = max(at, ?2), place = ?3,
			snap = CASE WHEN ?4 = '{}' THEN snap ELSE ?4 END
		WHERE id = (SELECT id FROM history WHERE profile = ?5 AND key = ?6 AND screen = ?7 AND at >= ?8 ORDER BY at DESC, id DESC LIMIT 1)`,
		w.Secs, w.At, w.Place, snap, profile, w.Key, w.Screen, w.At-int64(sitting/time.Second))
	if err != nil || n > 0 {
		return err
	}
	_, err = s.exec(ctx, "INSERT INTO history (profile, key, at, secs, screen, place, snap) VALUES (?, ?, ?, ?, ?, ?, ?)",
		profile, w.Key, w.At, w.Secs, w.Screen, w.Place, snap)
	return err
}

func (s *Store) watched(ctx context.Context, where string, args ...any) ([]Watched, error) {
	var out []Watched
	err := s.query(ctx, func(r *sql.Rows) error {
		var w Watched
		var snap string
		if err := r.Scan(&w.ID, &w.Key, &w.At, &w.Secs, &w.Screen, &w.Place, &snap); err != nil {
			return err
		}
		var err error
		w.Snap, err = decodeSnap(snap)
		out = append(out, w)
		return err
	}, "SELECT id, key, at, secs, screen, place, snap FROM history "+where, args...)
	return out, err
}

// History pages backwards: entries watched before the given moment (0 = now),
// newest first. Sittings shorter than PlaceFloor are left out. A page never
// splits entries that share a second, so paging by At loses none.
func (s *Store) History(ctx context.Context, profile string, before int64, limit int) ([]Watched, bool, error) {
	const spare = 50
	all, err := s.watched(ctx, "WHERE profile = ?1 AND secs >= ?4 AND (?2 = 0 OR at < ?2) ORDER BY at DESC, id DESC LIMIT ?3",
		profile, before, limit+spare, PlaceFloor)
	if err != nil || len(all) <= limit {
		return all, false, err
	}
	n := limit
	for n < len(all) && all[n].At == all[limit-1].At {
		n++
	}
	return all[:n], n < len(all), nil
}

// ChannelSeconds is how long somebody watched each channel since a moment, by its key, in the
// year history is kept.
func (s *Store) ChannelSeconds(ctx context.Context, profile string, since int64) (map[string]float64, error) {
	out := map[string]float64{}
	err := s.query(ctx, func(r *sql.Rows) error {
		var key string
		var secs float64
		if err := r.Scan(&key, &secs); err != nil {
			return err
		}
		out[key] += secs
		return nil
	}, "SELECT key, SUM(secs) FROM history WHERE profile = ? AND key >= 'c:' AND key < 'c;' AND at > ? GROUP BY key", profile, since)
	return out, err
}

// LastWatched is the newest entry of a kind, such as "channel".
func (s *Store) LastWatched(ctx context.Context, profile, kind string) (Watched, error) {
	got, err := s.watched(ctx, "WHERE profile = ? AND json_extract(snap, '$.kind') = ? ORDER BY at DESC, id DESC LIMIT 1", profile, kind)
	if err != nil {
		return Watched{}, err
	}
	if len(got) == 0 {
		return Watched{}, ErrNotFound
	}
	return got[0], nil
}

// DeleteHistory removes one entry.
func (s *Store) DeleteHistory(ctx context.Context, profile string, id int64) error {
	return s.touched(profile, s.execOne(ctx, "DELETE FROM history WHERE profile = ? AND id = ?", profile, id))
}

// ClearHistory removes all of a profile's entries.
func (s *Store) ClearHistory(ctx context.Context, profile string) error {
	_, err := s.exec(ctx, "DELETE FROM history WHERE profile = ?", profile)
	return s.touched(profile, err)
}

// ---- lists ----

// List is a named channel list.
type List struct {
	ID    int64
	Name  string
	Items []Item
}

// Lists returns a profile's lists, oldest first.
func (s *Store) Lists(ctx context.Context, profile string) ([]List, error) {
	return s.lists(ctx, `SELECT l.id, l.name, i.key, i.snap FROM lists l LEFT JOIN list_items i ON i.list = l.id
		WHERE l.profile = ? ORDER BY l.id, i.pos, i.key`, profile)
}

func (s *Store) lists(ctx context.Context, q string, args ...any) ([]List, error) {
	var out []List
	at := map[int64]int{}
	err := s.query(ctx, func(r *sql.Rows) error {
		var l List
		var key, snap sql.NullString
		if err := r.Scan(&l.ID, &l.Name, &key, &snap); err != nil {
			return err
		}
		i, ok := at[l.ID]
		if !ok {
			i = len(out)
			at[l.ID] = i
			out = append(out, l)
		}
		if !key.Valid {
			return nil
		}
		sn, err := decodeSnap(snap.String)
		out[i].Items = append(out[i].Items, Item{Key: key.String, Snap: sn})
		return err
	}, q, args...)
	return out, err
}

// SaveList creates a list (id 0) or replaces one the profile owns, and returns
// its id. Item order is kept.
func (s *Store) SaveList(ctx context.Context, profile string, id int64, name string, items []Item) (int64, error) {
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if id == 0 {
			res, err := tx.ExecContext(ctx, "INSERT INTO lists (profile, name, created) VALUES (?, ?, ?)", profile, name, s.now().Unix())
			if err != nil {
				return fmt.Errorf("store: list: %w", err)
			}
			if id, err = res.LastInsertId(); err != nil {
				return fmt.Errorf("store: list: %w", err)
			}
			return s.fillList(ctx, tx, id, items)
		}
		return noting(ctx, tx, profile, id, func() error {
			res, err := tx.ExecContext(ctx, "UPDATE lists SET name = ? WHERE id = ? AND profile = ?", name, id, profile)
			if err != nil {
				return fmt.Errorf("store: list: %w", err)
			}
			if n, err := res.RowsAffected(); err != nil || n == 0 {
				return errors.Join(ErrNotFound, err)
			}
			if _, err := tx.ExecContext(ctx, "DELETE FROM list_items WHERE list = ?", id); err != nil {
				return fmt.Errorf("store: list: %w", err)
			}
			return s.fillList(ctx, tx, id, items)
		})
	})
	return id, s.touched(profile, err)
}

func (s *Store) fillList(ctx context.Context, tx *sql.Tx, id int64, items []Item) error {
	for i, it := range items {
		snap, err := encodeSnap(it.Snap)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO list_items (list, key, pos, snap) VALUES (?, ?, ?, ?)", id, s.Resolve(it.Key), i, snap); err != nil {
			return fmt.Errorf("store: list: %w", err)
		}
	}
	return nil
}

// noting makes one change of a person's list in its transaction and remembers what it made of it, for a deletion that
// follows (model.Wrote).
func noting(ctx context.Context, tx *sql.Tx, profile string, id int64, change func() error) error {
	stamp := func() (string, error) {
		l, err := listNow(ctx, tx, ownList, id, profile)
		return l.Stamp(false), err
	}
	was, err := stamp()
	if err != nil {
		return err
	}
	if err := change(); err != nil {
		return err
	}
	now, err := stamp()
	if err == nil {
		model.Wrote(ctx, "list/"+strconv.FormatInt(id, 10), was, now)
	}
	return err
}

// ownList reads a list of a profile for listNow.
const ownList = "SELECT l.name, i.key FROM lists l LEFT JOIN list_items i ON i.list = l.id WHERE l.id = ? AND l.profile = ? ORDER BY i.pos, i.key"

// Stamp is what a person can change of the list: its name, its channels and their order, and a group's lock.
func (l List) Stamp(locked bool) string {
	keys := make([]string, len(l.Items))
	for i, it := range l.Items {
		keys[i] = it.Key
	}
	return model.Stamp(l.Name, strings.Join(keys, "\n"), locked)
}

// DeleteList removes a list the profile owns. With a stamp (List.Stamp) it is compared in the same transaction: one that
// differs keeps the list and answers ErrStale, with the name it has by now.
func (s *Store) DeleteList(ctx context.Context, profile string, id int64, stamp string) (name string, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		if stamp != "" {
			l, err := listNow(ctx, tx, ownList, id, profile)
			if err != nil {
				return err
			}
			if name = l.Name; model.Changed(ctx, "list/"+strconv.FormatInt(id, 10), stamp, l.Stamp(false)) {
				return ErrStale
			}
		}
		res, err := tx.ExecContext(ctx, "DELETE FROM lists WHERE id = ? AND profile = ?", id, profile)
		if err != nil {
			return fmt.Errorf("store: a list: %w", err)
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return errors.Join(ErrNotFound, err)
		}
		return nil
	})
	return name, s.touched(profile, err)
}

// listNow reads one list's name and keys inside a transaction. q selects them, a row for each channel, the key NULL for none.
func listNow(ctx context.Context, tx *sql.Tx, q string, args ...any) (List, error) {
	var l List
	rows, err := tx.QueryContext(ctx, q, args...)
	if err != nil {
		return l, fmt.Errorf("store: a list: %w", err)
	}
	defer rows.Close()
	found := false
	for rows.Next() {
		var key sql.NullString
		if err := rows.Scan(&l.Name, &key); err != nil {
			return l, fmt.Errorf("store: a list: %w", err)
		}
		if found = true; key.Valid {
			l.Items = append(l.Items, Item{Key: key.String})
		}
	}
	if err := rows.Err(); err != nil {
		return l, fmt.Errorf("store: a list: %w", err)
	}
	if !found {
		return l, ErrNotFound
	}
	return l, nil
}

// ---- reminders ----

// Reminder asks to be told before something starts.
type Reminder struct {
	Profile string
	Key     string
	Channel string
	Title   string
	Start   int64
	Lead    int // minutes before
	Fired   bool
	Snap    Snap
	IfNone  bool // only where there is none for this key by now: the one that is there stays
}

// SetReminder adds or moves a reminder; it fires again.
func (s *Store) SetReminder(ctx context.Context, r Reminder) error {
	snap, err := encodeSnap(r.Snap)
	if err != nil {
		return err
	}
	over := `UPDATE SET channel = excluded.channel, title = excluded.title, start = excluded.start, lead = excluded.lead,
		fired = 0, snap = excluded.snap`
	if r.IfNone {
		over = "NOTHING"
	}
	_, err = s.exec(ctx, "INSERT INTO reminders (profile, key, channel, title, start, lead, fired, snap) VALUES (?, ?, ?, ?, ?, ?, 0, ?) ON CONFLICT (profile, key) DO "+over,
		r.Profile, s.Resolve(r.Key), s.Resolve(r.Channel), r.Title, r.Start, r.Lead, snap)
	return s.touched(r.Profile, err)
}

// DeleteReminder removes one.
func (s *Store) DeleteReminder(ctx context.Context, profile, key string) error {
	return s.remove(ctx, "reminders", profile, key)
}

func (s *Store) reminders(ctx context.Context, where string, args ...any) ([]Reminder, error) {
	var out []Reminder
	err := s.query(ctx, func(r *sql.Rows) error {
		var m Reminder
		var snap string
		if err := r.Scan(&m.Profile, &m.Key, &m.Channel, &m.Title, &m.Start, &m.Lead, &m.Fired, &snap); err != nil {
			return err
		}
		var err error
		m.Snap, err = decodeSnap(snap)
		out = append(out, m)
		return err
	}, "SELECT profile, key, channel, title, start, lead, fired, snap FROM reminders "+where, args...)
	return out, err
}

// Reminders lists a profile's, soonest first.
func (s *Store) Reminders(ctx context.Context, profile string) ([]Reminder, error) {
	return s.reminders(ctx, "WHERE profile = ? ORDER BY start, key", profile)
}

// DueReminders lists everyone's unfired reminders whose moment has come.
func (s *Store) DueReminders(ctx context.Context, now time.Time) ([]Reminder, error) {
	return s.reminders(ctx, "WHERE fired = 0 AND start - lead * 60 <= ? ORDER BY start", now.Unix())
}

// MarkReminderFired keeps it from firing twice.
func (s *Store) MarkReminderFired(ctx context.Context, profile, key string) error {
	_, err := s.exec(ctx, "UPDATE reminders SET fired = 1 WHERE profile = ? AND key = ?", profile, key)
	return s.touched(profile, err)
}
