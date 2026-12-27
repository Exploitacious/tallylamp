package store

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A database as the build before these services made it keeps every row, and gets the new tables.
func TestAnOlderDatabaseKeepsEveryRow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	all, err := migrations()
	ok(t, err)
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	ok(t, err)
	db.SetMaxOpenConns(1)
	const older = 14
	for _, m := range all[:older] {
		_, err := db.Exec(m.sql)
		ok(t, err)
	}
	_, err = db.Exec(fmt.Sprintf("PRAGMA user_version = %d", older))
	ok(t, err)
	// A row in every table there was, made from its columns, parents first.
	var tables []string
	rows, err := db.Query("SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY rowid")
	ok(t, err)
	for rows.Next() {
		var n string
		ok(t, rows.Scan(&n))
		tables = append(tables, n)
	}
	ok(t, rows.Close())
	_, err = db.Exec("PRAGMA foreign_keys = 0")
	ok(t, err)
	filled := 0
	for _, table := range tables {
		cols, err := db.Query("SELECT name, type FROM pragma_table_info(?)", table)
		ok(t, err)
		var names, values []string
		for cols.Next() {
			var name, kind string
			ok(t, cols.Scan(&name, &kind))
			names = append(names, name)
			switch {
			case name == "id" && table == "household":
				values = append(values, "1")
			case name == "kind" && table == "profiles":
				values = append(values, "'adult'")
			case name == "sees":
				values = append(values, "''")
			case name == "trust":
				values = append(values, "'shared'")
			case strings.Contains(kind, "INT") || strings.Contains(kind, "REAL"):
				values = append(values, "1")
			case strings.Contains(kind, "BLOB"):
				values = append(values, "x'00'")
			default:
				values = append(values, "'{}'")
			}
		}
		ok(t, cols.Close())
		if _, err := db.Exec("INSERT OR IGNORE INTO " + table + " (" + strings.Join(names, ", ") + ") VALUES (" + strings.Join(values, ", ") + ")"); err == nil {
			filled++
		} else {
			t.Logf("%s: %v", table, err)
		}
	}
	must(t, filled == len(tables), "filled %d of %d tables", filled, len(tables))
	count := func(q interface {
		QueryRow(string, ...any) *sql.Row
	}) string {
		var b strings.Builder
		for _, table := range tables {
			var n int
			ok(t, q.QueryRow("SELECT COUNT(*) FROM "+table).Scan(&n))
			fmt.Fprintf(&b, "%s=%d ", table, n)
		}
		return b.String()
	}
	before := count(db)
	ok(t, db.Close())

	s, err := Open(ctx, path)
	ok(t, err)
	defer s.Close()
	if after := count(s.w); after != before {
		t.Fatalf("rows changed:\n%s\n%s", before, after)
	}
	for _, table := range []string{"subtitles", "trakt_accounts", "trakt_queue", "trakt_taken"} {
		var n int
		ok(t, s.w.QueryRow("SELECT COUNT(*) FROM "+table).Scan(&n))
	}
}

func TestSubtitlesAreBoundedAndFetchedOnce(t *testing.T) {
	s, _ := open(t)
	v := Subtitle{Key: "m:x-2000", Lang: "en", Name: "a", Cues: 1, Origin: "opensubtitles", Ref: "7"}
	first, err := s.AddSubtitle(ctx, v, []byte("x"), Snap{})
	ok(t, err)
	again, err := s.AddSubtitle(ctx, v, []byte("x"), Snap{})
	ok(t, err)
	must(t, again == first, "the same file twice: %d %d", first, again)
	v.Ref, v.Origin = "", ""
	for range subtitlesPerTitle - 1 {
		_, err = s.AddSubtitle(ctx, v, []byte("x"), Snap{})
		ok(t, err)
	}
	_, err = s.AddSubtitle(ctx, v, []byte("x"), Snap{})
	must(t, err == ErrSubtitlesFull, "past the number for a title: %v", err)
	v.Key = "m:y-2000"
	_, err = s.AddSubtitle(ctx, v, make([]byte, subtitlesRoom), Snap{})
	must(t, err == ErrSubtitlesFull, "past the room: %v", err)
}

func TestTraktCanTickAnEpisodeNewerThanTheShowMark(t *testing.T) {
	s, c := open(t)
	const show = "s:harbor-2026"
	const episode = show + "/1/5"
	ok(t, s.MarkSeen(ctx, "sam", show, true, Snap{}))
	added := c.advance(24 * time.Hour)
	ticks := []TraktTick{{Key: episode, Item: "e:1:1:5", At: c.advance(time.Hour)}}
	_, err := s.TickFromTrakt(ctx, "sam", ticks)
	ok(t, err)
	marks := got(s.SeenMarks(ctx, "sam"))(t)
	must(t, marks.Seen(episode, added), "the new episode is still unwatched")
	must(t, !marks.Seen(show+"/1/6", added), "the other new episode was marked too")
}

func TestTraktTickHonorsAPlaceBeingSaved(t *testing.T) {
	s, c := open(t)
	const key = "m:harbor-2026"
	ticks := []TraktTick{{Key: key, Item: "m:1", At: c.now().Add(-time.Hour)}}
	done := make(chan error, 1)
	ok(t, s.Together(ctx, func(saving context.Context) error {
		if _, err := s.SaveProgress(saving, "sam", Progress{Key: key, Pos: 120, Dur: 3600}); err != nil {
			return err
		}
		// Hold the screen's uncommitted write until the import queues behind it.
		waiting := s.w.Stats().WaitCount
		go func() {
			_, err := s.TickFromTrakt(ctx, "sam", ticks)
			done <- err
		}()
		for until := time.Now().Add(5 * time.Second); s.w.Stats().WaitCount == waiting; {
			if time.Now().After(until) {
				return fmt.Errorf("the import never reached the writer")
			}
			time.Sleep(time.Millisecond)
		}
		return nil
	}))
	ok(t, <-done)
	p := got(s.Progress(ctx, "sam", key))(t)
	must(t, p.Pos == 120, "Trakt changed the place to %v", p.Pos)
	must(t, !got(s.SeenMarks(ctx, "sam"))(t)[key].Seen, "Trakt marked a film in progress as watched")
}

func TestTraktQueueTakesOneWatchingOnce(t *testing.T) {
	s, _ := open(t)
	at := time.Unix(1_700_000_000, 0)
	queued, err := s.QueueTrakt(ctx, "nobody", "m:x-2000", at)
	ok(t, err)
	must(t, !queued, "queued for somebody who is not connected")
	ok(t, s.SaveTraktAccount(ctx, TraktAccount{Profile: "p", Access: "a", Refresh: "r", Expires: at}))
	for _, c := range []struct {
		later time.Duration
		want  bool
	}{{0, true}, {time.Minute, false}, {7 * time.Hour, true}} {
		queued, err = s.QueueTrakt(ctx, "p", "m:x-2000", at.Add(c.later))
		ok(t, err)
		must(t, queued == c.want, "%v later: %v", c.later, queued)
	}
	n, err := s.TraktWaiting(ctx, "p")
	ok(t, err)
	must(t, n == 2, "%d waiting", n)
	// A change to an account that was disconnected brings nothing back.
	ok(t, s.DropTrakt(ctx, "p"))
	found, err := s.UpdateTraktAccount(ctx, "p", func(a *TraktAccount) { a.Access = "new" })
	ok(t, err)
	_, there, err := s.TraktAccount(ctx, "p")
	ok(t, err)
	must(t, !found && !there, "a disconnected account came back")
}
