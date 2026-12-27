package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"strconv"
	"testing"
)

// A database from before My list took programs keeps every row, and its recordings and series go on as they
// were: kept until somebody deletes them, and by a show.
func TestSavedListsComeToAnOlderDatabase(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "old.db")
	all, err := migrations()
	ok(t, err)
	db, err := sql.Open("sqlite", "file:"+path)
	ok(t, err)
	for _, m := range all[:14] {
		_, err := db.ExecContext(ctx, m.sql)
		ok(t, err)
	}
	for _, q := range []string{
		"PRAGMA user_version = " + strconv.Itoa(14),
		"INSERT INTO profiles (id, name, kind, color, created) VALUES ('sam', 'Sam', 'adult', 'news', 1)",
		"INSERT INTO watchlist (profile, key, snap, added) VALUES ('sam', 'm:a-1999', '{}', 2), ('sam', 's:b-2001', '{}', 3)",
		"INSERT INTO recordings (profile, channel, title, start, stop, state, snap, created) VALUES ('sam', 'c:us:abc', 'News', 10, 20, 'done', '{}', 4)",
		"INSERT INTO series_rules (profile, channel, title, snap, created) VALUES ('sam', 'c:us:abc', 'News', '{}', 5)",
	} {
		_, err := db.ExecContext(ctx, q)
		ok(t, err)
	}
	ok(t, db.Close())

	s, err := Open(ctx, path)
	ok(t, err)
	defer s.Close()
	must(t, len(got(s.Watchlist(ctx, "sam"))(t)) == 2, "the watchlist")
	recs := got(s.Recordings(ctx))(t)
	must(t, len(recs) == 1 && recs[0].Title == "News" && recs[0].GoDays == 0 && recs[0].GoSince == 0, "%+v", recs)
	rules := got(s.SeriesRules(ctx))(t)
	must(t, len(rules) == 1 && rules[0].Span == 0 && rules[0].Title == "News", "%+v", rules)
	must(t, len(got(s.SavedPrograms(ctx, "sam"))(t)) == 0, "a list of programs that nobody made")
}

// Saved programs follow a channel that is renamed, also when two of them become one.
func TestSavedProgramsFollowTheirChannel(t *testing.T) {
	s, _ := open(t)
	ctx := context.Background()
	for _, p := range []SavedProgram{{Channel: "c:us:old", Start: 100}, {Channel: "c:us:old", Start: 200}, {Channel: "c:us:new", Start: 100}} {
		p.Profile, p.Title = "sam", "News"
		ok(t, s.SaveProgram(ctx, p))
	}
	ok(t, s.AddAliases(ctx, map[string]string{"c:us:old": "c:us:new"}))
	all := got(s.SavedPrograms(ctx, "sam"))(t)
	must(t, len(all) == 2 && all[0].Channel == "c:us:new" && all[1].Channel == "c:us:new", "%+v", all)
}
