package store

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// The number of a row's file goes with the row to its new number.
func TestAKeptFileFollowsItsRow(t *testing.T) {
	s, _ := open(t)
	ctx := context.Background()
	_, _, err := s.KeptFile(ctx, "movie:1")
	must(t, errors.Is(err, ErrNotFound), "none was kept: %v", err)
	ok(t, s.KeepFile(ctx, "movie:1", "EN - Kite Season", 7))
	ok(t, s.KeepFile(ctx, "movie:1", "EN - Kite Season", 8))
	ok(t, s.Renumber(ctx, map[model.SourceID]model.SourceID{"movie:1": "movie:2"}))
	name, stream, err := s.KeptFile(ctx, "movie:2")
	must(t, err == nil && name == "EN - Kite Season" && stream == 8, "%q %d %v", name, stream, err)
	_, _, err = s.KeptFile(ctx, "movie:1")
	must(t, errors.Is(err, ErrNotFound), "still under the old number: %v", err)
}

// A database from before loses the lengths of films, which could be those of other files, and nothing else.
func TestFilmLengthsAreForgottenOnce(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "old.db")
	all, err := migrations()
	ok(t, err)
	db, err := sql.Open("sqlite", "file:"+path)
	ok(t, err)
	for _, m := range all[:18] {
		_, err := db.ExecContext(ctx, m.sql)
		ok(t, err)
	}
	for _, q := range []string{
		"PRAGMA user_version = " + strconv.Itoa(18),
		`INSERT INTO facts (source, body, at) VALUES ('movie:1', '{"from":"file","video":"h264","seconds":6960}', 1),
			('movie:2', '{"from":"provider"}', 1), ('episode:3', '{"from":"file","seconds":2400}', 1)`,
	} {
		_, err := db.ExecContext(ctx, q)
		ok(t, err)
	}
	ok(t, db.Close())

	s, err := Open(ctx, path)
	ok(t, err)
	defer s.Close()
	facts := got(s.Facts(ctx))(t)
	must(t, facts["movie:1"].Seconds == 0 && facts["movie:1"].Video == "h264" && facts["movie:1"].From == model.FromFile, "%+v", facts["movie:1"])
	must(t, facts["movie:2"] != nil && facts["episode:3"].Seconds == 2400, "%+v %+v", facts["movie:2"], facts["episode:3"])
}
