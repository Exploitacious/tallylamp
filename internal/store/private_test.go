package store

import (
	"database/sql"
	"errors"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
)

// A database from before screens could be private gets the column, keeps every row, and keeps
// no screen private that nobody asked for.
func TestPrivateScreensComeToAnOlderDatabase(t *testing.T) {
	all := got(migrations())(t)
	path := filepath.Join(t.TempDir(), "old.db")
	db := got(sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)"))(t)
	for _, m := range all[:14] {
		_, err := db.ExecContext(ctx, m.sql)
		ok(t, err)
	}
	for _, q := range []string{
		"PRAGMA user_version = " + strconv.Itoa(14),
		"INSERT INTO profiles (id, name, color, kind, created) VALUES ('sam', 'Sam', 'news', 'adult', 1)",
		"INSERT INTO devices (id, token, name, kind, trust, comes_first, profile, created, last_seen, renewed) VALUES ('tv', x'01', 'TV', 'tv', 'shared', 1, 'sam', 1, 2, 3)",
		"INSERT INTO devices (id, token, name, kind, trust, created, last_seen, renewed) VALUES ('pad', x'02', 'Pad', 'tablet', 'kid', 1, 2, 3)",
		"INSERT INTO screen_locks (screen, minutes, settings) VALUES ('pad', 30, 1)",
		"INSERT INTO screen_config (screen, name, kind, rev, body, updated) VALUES ('tv', 'TV', 'tv', 1, '{}', 1)",
		"INSERT INTO screen_channels (screen, key, at) VALUES ('tv', 'c:us:a', 1)",
	} {
		_, err := db.ExecContext(ctx, q)
		ok(t, err)
	}
	ok(t, db.Close())

	s := got(Open(ctx, path))(t)
	defer s.Close()
	devices := got(s.Devices(ctx))(t)
	var names []string
	for _, d := range devices {
		names = append(names, d.ID)
		must(t, !d.Private, "%s came out private", d.ID)
	}
	slices.Sort(names)
	must(t, slices.Equal(names, []string{"pad", "tv"}), "screens %v", names)
	tv, pad := got(s.Device(ctx, "tv"))(t), got(s.Device(ctx, "pad"))(t)
	must(t, tv.First && tv.Profile == "sam" && pad.Locks.Minutes == 30 && pad.Locks.Settings, "the screens lost something: %+v %+v", tv, pad)
	must(t, slices.Equal(got(s.ScreenChannels(ctx, "tv"))(t), []string{"c:us:a"}), "the last channel is gone")

	// Never a kid's, and gone when a screen becomes one.
	must(t, errors.Is(s.SetDevicePrivate(ctx, "pad", true), ErrNotFound), "a kid's screen was made private")
	ok(t, s.SetDevicePrivate(ctx, "tv", true))
	must(t, got(s.Device(ctx, "tv"))(t).Private, "not private")
	ok(t, s.EditDevice(ctx, "tv", "TV", TrustKid, false))
	must(t, !got(s.Device(ctx, "tv"))(t).Private, "a kid's screen stayed private")
}
