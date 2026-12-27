package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// The settings with the house's keys and logins at the two services it can use. Both are secrets:
// no export has them, and an import leaves them as they are (export.go).
const (
	SubtitleServiceSetting = "opensubtitles"
	TraktSetting           = "trakt"
)

// SubtitleService is the house's account at OpenSubtitles. Of it only the user name crosses the API, to the
// grown-ups' settings page.
type SubtitleService struct {
	Key      string `json:"key,omitempty"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
	Auto     bool   `json:"auto,omitempty"` // fetch in somebody's language when a film has none
}

// TraktApp is the app the house registered at Trakt. Its secret never crosses the API; its client ID goes
// to the grown-ups' settings page.
type TraktApp struct {
	ClientID     string `json:"clientId,omitempty"`
	ClientSecret string `json:"clientSecret,omitempty"`
}

// ---- subtitles the house keeps ----

// Subtitle is one the house keeps beside a film or an episode.
type Subtitle struct {
	ID      int64
	Key     string
	Lang    string
	Name    string
	Cues    int
	Shift   time.Duration // shown this much later
	Hearing bool
	Machine bool
	Origin  string // "": a file somebody gave; "opensubtitles"
	Ref     string // its number there
	Added   int64
}

const (
	subtitlesPerTitle = 30
	// subtitlesRoom is how much all of them may take, packed: about a thousand films' worth, and an
	// export with all of them can still be imported.
	subtitlesRoom = 30 << 20
)

// ErrSubtitlesFull means that no further subtitle is kept: the title or the house has enough.
var ErrSubtitlesFull = errors.New("store: no room for more subtitles")

const subtitleCols = "SELECT id, key, lang, name, cues, shift, hearing, machine, origin, ref, added FROM subtitles"

func scanSubtitle(r *sql.Rows) (Subtitle, error) {
	var s Subtitle
	var ms int64
	err := r.Scan(&s.ID, &s.Key, &s.Lang, &s.Name, &s.Cues, &ms, &s.Hearing, &s.Machine, &s.Origin, &s.Ref, &s.Added)
	s.Shift = time.Duration(ms) * time.Millisecond
	return s, err
}

func (s *Store) subtitles(ctx context.Context, where string, args ...any) ([]Subtitle, error) {
	var out []Subtitle
	err := s.query(ctx, func(r *sql.Rows) error {
		one, err := scanSubtitle(r)
		out = append(out, one)
		return err
	}, subtitleCols+" "+where, args...)
	return out, err
}

// Subtitles are those kept for a title, the first given first.
func (s *Store) Subtitles(ctx context.Context, key string) ([]Subtitle, error) {
	return s.subtitles(ctx, "WHERE key = ? ORDER BY id", s.Resolve(key))
}

// Subtitle is one of them by its number; ErrNotFound when it is not there.
func (s *Store) Subtitle(ctx context.Context, id int64) (Subtitle, error) {
	list, err := s.subtitles(ctx, "WHERE id = ?", id)
	if err == nil && len(list) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return Subtitle{}, err
	}
	list[0].Key = s.Resolve(list[0].Key)
	return list[0], nil
}

// SubtitleBody is the packed cues of one.
func (s *Store) SubtitleBody(ctx context.Context, id int64) ([]byte, error) {
	var body []byte
	err := s.row(ctx, "SELECT body FROM subtitles WHERE id = ?", []any{id}, &body)
	return body, err
}

// AddSubtitle keeps one and returns its number. One with the same number at the same service is
// replaced by nothing: the number of the one that is there comes back.
func (s *Store) AddSubtitle(ctx context.Context, v Subtitle, body []byte, snap Snap) (int64, error) {
	key := s.Resolve(v.Key)
	sn, err := encodeSnap(snap)
	if err != nil {
		return 0, err
	}
	var id int64
	err = s.tx(ctx, func(tx *sql.Tx) error {
		if v.Ref != "" {
			err := tx.QueryRowContext(ctx, "SELECT id FROM subtitles WHERE key = ? AND origin = ? AND ref = ?", key, v.Origin, v.Ref).Scan(&id)
			if err == nil || !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		}
		var here, room int64
		if err := tx.QueryRowContext(ctx, "SELECT (SELECT COUNT(*) FROM subtitles WHERE key = ?), (SELECT COALESCE(SUM(LENGTH(body)), 0) FROM subtitles)", key).
			Scan(&here, &room); err != nil {
			return err
		}
		if here >= subtitlesPerTitle || room+int64(len(body)) > subtitlesRoom {
			return ErrSubtitlesFull
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO subtitles (key, lang, name, body, cues, shift, hearing, machine, origin, ref, snap, added)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			key, v.Lang, v.Name, body, v.Cues, v.Shift.Milliseconds(), v.Hearing, v.Machine, v.Origin, v.Ref, sn, s.now().Unix())
		if err != nil {
			return err
		}
		id, err = res.LastInsertId()
		return err
	})
	if err != nil && !errors.Is(err, ErrSubtitlesFull) {
		err = fmt.Errorf("store: keep a subtitle: %w", err)
	}
	return id, err
}

// SaveSubtitle changes what somebody may change about one: its name, language and timing.
func (s *Store) SaveSubtitle(ctx context.Context, v Subtitle) error {
	return s.execOne(ctx, "UPDATE subtitles SET name = ?, lang = ?, shift = ? WHERE id = ?", v.Name, v.Lang, v.Shift.Milliseconds(), v.ID)
}

// DeleteSubtitle takes one away.
func (s *Store) DeleteSubtitle(ctx context.Context, id int64) error {
	return s.execOne(ctx, "DELETE FROM subtitles WHERE id = ?", id)
}

// ---- Trakt ----

// TraktAccount is one person's connection to Trakt. Its tokens never cross the API.
type TraktAccount struct {
	Profile   string
	Access    string
	Refresh   string
	Expires   time.Time
	Name      string
	Playing   bool
	Watchlist bool
	Synced    time.Time
	Marks     string // what Trakt said had last changed when it was last read
	Problem   string
}

const traktCols = "SELECT profile, access, refresh, expires, name, playing, watchlist, synced, marks, problem FROM trakt_accounts"

func (s *Store) traktAccounts(ctx context.Context, where string, args ...any) ([]TraktAccount, error) {
	var out []TraktAccount
	err := s.query(ctx, func(r *sql.Rows) error {
		var a TraktAccount
		var expires, synced int64
		err := r.Scan(&a.Profile, &a.Access, &a.Refresh, &expires, &a.Name, &a.Playing, &a.Watchlist, &synced, &a.Marks, &a.Problem)
		a.Expires, a.Synced = time.Unix(expires, 0), time.Unix(synced, 0)
		if synced == 0 {
			a.Synced = time.Time{}
		}
		out = append(out, a)
		return err
	}, traktCols+" "+where, args...)
	return out, err
}

// TraktAccounts are everybody's.
func (s *Store) TraktAccounts(ctx context.Context) ([]TraktAccount, error) {
	return s.traktAccounts(ctx, "ORDER BY profile")
}

// TraktAccount is one person's; false when they are not connected.
func (s *Store) TraktAccount(ctx context.Context, profile string) (TraktAccount, bool, error) {
	list, err := s.traktAccounts(ctx, "WHERE profile = ?", profile)
	if err != nil || len(list) == 0 {
		return TraktAccount{}, false, err
	}
	return list[0], true, nil
}

func unix(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}

// SaveTraktAccount keeps all of one, and makes it when there is none.
func (s *Store) SaveTraktAccount(ctx context.Context, a TraktAccount) error {
	_, err := s.exec(ctx, `INSERT INTO trakt_accounts (profile, access, refresh, expires, name, playing, watchlist, synced, marks, problem)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (profile) DO UPDATE SET access = excluded.access, refresh = excluded.refresh,
		expires = excluded.expires, name = excluded.name, playing = excluded.playing, watchlist = excluded.watchlist,
		synced = excluded.synced, marks = excluded.marks, problem = excluded.problem`,
		a.Profile, a.Access, a.Refresh, unix(a.Expires), a.Name, a.Playing, a.Watchlist, unix(a.Synced), a.Marks, a.Problem)
	return err
}

// UpdateTraktAccount changes one that is there, in one step: fn gets it and what it leaves is kept.
// It reports false when the account is gone, so that nothing brings back one that was disconnected
// while a request was under way.
func (s *Store) UpdateTraktAccount(ctx context.Context, profile string, fn func(*TraktAccount)) (bool, error) {
	found := false
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var a TraktAccount
		var expires, synced int64
		err := tx.QueryRowContext(ctx, traktCols+" WHERE profile = ?", profile).
			Scan(&a.Profile, &a.Access, &a.Refresh, &expires, &a.Name, &a.Playing, &a.Watchlist, &synced, &a.Marks, &a.Problem)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		found = true
		a.Expires, a.Synced = time.Unix(expires, 0), time.Unix(synced, 0)
		if synced == 0 {
			a.Synced = time.Time{}
		}
		fn(&a)
		_, err = tx.ExecContext(ctx, `UPDATE trakt_accounts SET access = ?, refresh = ?, expires = ?, name = ?, playing = ?, watchlist = ?,
			synced = ?, marks = ?, problem = ? WHERE profile = ?`,
			a.Access, a.Refresh, unix(a.Expires), a.Name, a.Playing, a.Watchlist, unix(a.Synced), a.Marks, a.Problem, profile)
		return err
	})
	if err != nil {
		return false, fmt.Errorf("store: a Trakt account: %w", err)
	}
	return found, nil
}

// DropTrakt forgets one person's connection with what waited for it. Nothing here is touched besides.
func (s *Store) DropTrakt(ctx context.Context, profile string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		for _, table := range []string{"trakt_accounts", "trakt_queue", "trakt_taken"} {
			if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE profile = ?", profile); err != nil {
				return fmt.Errorf("store: forgetting a Trakt account: %w", err)
			}
		}
		return nil
	})
}

// TraktItem is something watched here that Trakt is still to be told.
type TraktItem struct {
	ID      int64
	Profile string
	Key     string // a film or an episode
	At      time.Time
	Refused int // how often Trakt has said it does not know it
}

const (
	// traktSame is how close two endings of one title are taken to be one watching: two screens that
	// showed it, or a jump back over its end.
	traktSame = 6 * time.Hour
	traktMost = 5000 // waiting for one person; the oldest go
)

// QueueTrakt notes that a connected person watched something. It does nothing for one who is not
// connected, and for a title that already waits from about then.
func (s *Store) QueueTrakt(ctx context.Context, profile, key string, at time.Time) (queued bool, err error) {
	key = s.Resolve(key)
	err = s.tx(ctx, func(tx *sql.Tx) error {
		var connected, waits int
		if err := tx.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM trakt_accounts WHERE profile = ?1),
			(SELECT COUNT(*) FROM trakt_queue WHERE profile = ?1 AND key = ?2 AND at > ?3)`, profile, key, at.Add(-traktSame).Unix()).
			Scan(&connected, &waits); err != nil {
			return err
		}
		if connected == 0 || waits > 0 {
			return nil
		}
		queued = true
		if _, err := tx.ExecContext(ctx, "INSERT INTO trakt_queue (profile, key, at) VALUES (?, ?, ?)", profile, key, at.Unix()); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "DELETE FROM trakt_queue WHERE profile = ?1 AND id NOT IN (SELECT id FROM trakt_queue WHERE profile = ?1 ORDER BY id DESC LIMIT ?2)",
			profile, traktMost)
		return err
	})
	if err != nil {
		return false, fmt.Errorf("store: queue for Trakt: %w", err)
	}
	return queued, nil
}

// TraktQueue is what is due for one person, the oldest first, limit at most. What Trakt did not know is
// not due before its time.
func (s *Store) TraktQueue(ctx context.Context, profile string, due time.Time, limit int) ([]TraktItem, error) {
	var out []TraktItem
	err := s.query(ctx, func(r *sql.Rows) error {
		var it TraktItem
		var at int64
		err := r.Scan(&it.ID, &it.Profile, &it.Key, &at, &it.Refused)
		it.At, it.Key = time.Unix(at, 0), s.Resolve(it.Key)
		out = append(out, it)
		return err
	}, "SELECT id, profile, key, at, refused FROM trakt_queue WHERE profile = ? AND again <= ? ORDER BY id LIMIT ?", profile, due.Unix(), limit)
	return out, err
}

// TraktWaiting counts what waits for one person and is still to be told.
func (s *Store) TraktWaiting(ctx context.Context, profile string) (int, error) {
	var n int
	err := s.row(ctx, "SELECT COUNT(*) FROM trakt_queue WHERE profile = ? AND refused = 0", []any{profile}, &n)
	return n, err
}

// TraktUnknown counts the films and episodes of one person that Trakt has said it does not know.
func (s *Store) TraktUnknown(ctx context.Context, profile string) (int, error) {
	var n int
	err := s.row(ctx, "SELECT COUNT(DISTINCT key) FROM trakt_queue WHERE profile = ? AND refused > 0", []any{profile}, &n)
	return n, err
}

// TraktRefused notes that Trakt did not know these, which are not due again before then.
func (s *Store) TraktRefused(ctx context.Context, ids []int64, again time.Time) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		for _, id := range ids {
			if _, err := tx.ExecContext(ctx, "UPDATE trakt_queue SET refused = refused + 1, again = ? WHERE id = ?", again.Unix(), id); err != nil {
				return fmt.Errorf("store: not known to Trakt: %w", err)
			}
		}
		return nil
	})
}

// TraktDone takes what was told, or can never be, off the queue.
func (s *Store) TraktDone(ctx context.Context, ids []int64) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		for _, id := range ids {
			if _, err := tx.ExecContext(ctx, "DELETE FROM trakt_queue WHERE id = ?", id); err != nil {
				return fmt.Errorf("store: told to Trakt: %w", err)
			}
		}
		return nil
	})
}

// TraktTick is one film or episode somebody watched elsewhere.
type TraktTick struct {
	Key  string
	Item string // its name there, by which it is applied once
	At   time.Time
	Snap Snap
}

// TickFromTrakt marks as watched what somebody watched elsewhere, without overwriting anything here:
// not a mark somebody set or took off since, not a place they are in the middle of, and each thing
// only once however often Trakt names it. It returns how many it marked.
func (s *Store) TickFromTrakt(ctx context.Context, profile string, ticks []TraktTick) (int, error) {
	n := 0
	err := s.Together(ctx, func(ctx context.Context) error {
		// Take the writer first. MarkSeen clears progress, including a place a screen
		// could otherwise save between these reads and the import.
		marks, err := s.SeenMarks(ctx, profile)
		if err != nil {
			return err
		}
		placed := map[string]bool{}
		err = s.query(ctx, func(r *sql.Rows) error {
			var key string
			err := r.Scan(&key)
			placed[key] = true
			return err
		}, "SELECT key FROM progress WHERE profile = ? AND (finished = 1 OR pos >= 1)", profile)
		if err != nil {
			return err
		}
		for _, t := range ticks {
			key := s.Resolve(t.Key)
			first, err := s.takeFromTrakt(ctx, profile, t.Item, t.At)
			if err != nil {
				return err
			}
			mark, marked := nearest(marks, key)
			// A show or season mark doesn't cover episodes that arrived later (Marks.Seen).
			if !first || placed[key] || marks[key].Seen || marked && mark.At >= t.At.Unix() {
				continue
			}
			if err := s.MarkSeen(ctx, profile, key, true, t.Snap); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	return n, err
}

// nearest is the mark that speaks for a key: its own, else that of its season or show.
func nearest(marks Marks, key string) (Mark, bool) {
	for {
		if m, ok := marks[key]; ok {
			return m, true
		}
		i := strings.LastIndexByte(key, '/')
		if i < 0 {
			return Mark{}, false
		}
		key = key[:i]
	}
}

// WatchFromTrakt puts a title of their watchlist there on their watchlist here, once: taken off
// here, it stays off. It reports whether it was added.
func (s *Store) WatchFromTrakt(ctx context.Context, profile, item, key string, snap Snap) (bool, error) {
	added := false
	err := s.Together(ctx, func(ctx context.Context) error {
		first, err := s.takeFromTrakt(ctx, profile, item, time.Time{})
		if err != nil || !first {
			return err
		}
		added = true
		return s.AddWatch(ctx, profile, key, snap)
	})
	return added, err
}

// takeFromTrakt notes that something was brought in, and says whether this is the first time, or the
// first since it happened there anew.
func (s *Store) takeFromTrakt(ctx context.Context, profile, item string, at time.Time) (bool, error) {
	n, err := s.exec(ctx, `INSERT INTO trakt_taken (profile, item, at) VALUES (?, ?, ?)
		ON CONFLICT (profile, item) DO UPDATE SET at = excluded.at WHERE excluded.at > trakt_taken.at`, profile, item, unix(at))
	return n > 0, err
}
