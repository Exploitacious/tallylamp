-- People and what they decided, what playback observed, and derived caches.
-- Forward-only: never edit this file once released; add the next number.
-- Times are unix seconds except progress.updated (milliseconds, so two screens
-- can be ordered).

CREATE TABLE settings (
  name  TEXT PRIMARY KEY,
  value TEXT NOT NULL
) STRICT;

CREATE TABLE household (
  id       INTEGER PRIMARY KEY CHECK (id = 1),
  password TEXT NOT NULL,
  created  INTEGER NOT NULL
) STRICT;

CREATE TABLE profiles (
  id           TEXT PRIMARY KEY,
  name         TEXT NOT NULL,
  kind         TEXT NOT NULL CHECK (kind IN ('adult', 'kid')),
  color        TEXT NOT NULL,
  sees         TEXT NOT NULL DEFAULT '' CHECK (sees IN ('', 'kids', 'family')), -- a kid's reach
  pin          TEXT NOT NULL DEFAULT '',
  pin_fails    INTEGER NOT NULL DEFAULT 0,
  pin_locks    INTEGER NOT NULL DEFAULT 0,
  locked_until INTEGER NOT NULL DEFAULT 0,
  created      INTEGER NOT NULL
) STRICT;

-- One row per signed-in browser: the screen and its session.
CREATE TABLE devices (
  id        TEXT PRIMARY KEY,
  token     BLOB NOT NULL UNIQUE,
  name      TEXT NOT NULL,
  kind      TEXT NOT NULL,
  trust     TEXT NOT NULL CHECK (trust IN ('personal', 'shared', 'kid')),
  profile   TEXT REFERENCES profiles (id) ON DELETE SET NULL,
  created   INTEGER NOT NULL,
  last_seen INTEGER NOT NULL,
  renewed   INTEGER NOT NULL
) STRICT;

CREATE TABLE prefs (
  profile TEXT PRIMARY KEY REFERENCES profiles (id) ON DELETE CASCADE,
  body    TEXT NOT NULL
) STRICT;

CREATE TABLE favorites (
  profile TEXT NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
  key     TEXT NOT NULL,
  pos     INTEGER NOT NULL,
  snap    TEXT NOT NULL,
  added   INTEGER NOT NULL,
  PRIMARY KEY (profile, key)
) STRICT;

CREATE TABLE watchlist (
  profile TEXT NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
  key     TEXT NOT NULL,
  snap    TEXT NOT NULL,
  added   INTEGER NOT NULL,
  PRIMARY KEY (profile, key)
) STRICT;

CREATE TABLE progress (
  profile  TEXT NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
  key      TEXT NOT NULL,
  source   TEXT NOT NULL DEFAULT '',
  pos      REAL NOT NULL,
  dur      REAL NOT NULL,
  finished INTEGER NOT NULL DEFAULT 0,
  updated  INTEGER NOT NULL,
  screen   TEXT NOT NULL DEFAULT '',
  place    TEXT NOT NULL DEFAULT '',
  snap     TEXT NOT NULL,
  PRIMARY KEY (profile, key)
) STRICT;
CREATE INDEX progress_recent ON progress (profile, finished, updated DESC);

-- A mark on an episode, a season ("<show>/<n>"), a show or a film. seen = 0
-- is an explicit "not watched" that overrides a wider mark.
CREATE TABLE seen (
  profile TEXT NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
  key     TEXT NOT NULL,
  seen    INTEGER NOT NULL,
  at      INTEGER NOT NULL,
  snap    TEXT NOT NULL,
  PRIMARY KEY (profile, key)
) STRICT;

CREATE TABLE history (
  id      INTEGER PRIMARY KEY AUTOINCREMENT,
  profile TEXT NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
  key     TEXT NOT NULL,
  at      INTEGER NOT NULL,
  secs    REAL NOT NULL,
  screen  TEXT NOT NULL DEFAULT '',
  place   TEXT NOT NULL DEFAULT '',
  snap    TEXT NOT NULL
) STRICT;
CREATE INDEX history_recent ON history (profile, at DESC, id DESC);

CREATE TABLE lists (
  id      INTEGER PRIMARY KEY AUTOINCREMENT,
  profile TEXT NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
  name    TEXT NOT NULL,
  created INTEGER NOT NULL
) STRICT;

CREATE TABLE list_items (
  list INTEGER NOT NULL REFERENCES lists (id) ON DELETE CASCADE,
  key  TEXT NOT NULL,
  pos  INTEGER NOT NULL,
  snap TEXT NOT NULL,
  PRIMARY KEY (list, key)
) STRICT;

CREATE TABLE hidden (
  profile TEXT NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
  key     TEXT NOT NULL,
  snap    TEXT NOT NULL,
  added   INTEGER NOT NULL,
  PRIMARY KEY (profile, key)
) STRICT;

CREATE TABLE follows (
  profile TEXT NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
  key     TEXT NOT NULL,
  snap    TEXT NOT NULL,
  added   INTEGER NOT NULL,
  PRIMARY KEY (profile, key)
) STRICT;

CREATE TABLE reminders (
  profile TEXT NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
  key     TEXT NOT NULL,
  channel TEXT NOT NULL,
  title   TEXT NOT NULL,
  start   INTEGER NOT NULL,
  lead    INTEGER NOT NULL,
  fired   INTEGER NOT NULL DEFAULT 0,
  snap    TEXT NOT NULL,
  PRIMARY KEY (profile, key)
) STRICT;
CREATE INDEX reminders_due ON reminders (fired, start);

CREATE TABLE series_rules (
  id        INTEGER PRIMARY KEY AUTOINCREMENT,
  profile   TEXT NOT NULL DEFAULT '',
  channel   TEXT NOT NULL,
  title     TEXT NOT NULL,
  new_only  INTEGER NOT NULL DEFAULT 0,
  pad_start INTEGER NOT NULL DEFAULT 0,
  pad_stop  INTEGER NOT NULL DEFAULT 0,
  keep      INTEGER NOT NULL DEFAULT 0,
  snap      TEXT NOT NULL,
  created   INTEGER NOT NULL
) STRICT;

CREATE TABLE recordings (
  id        INTEGER PRIMARY KEY AUTOINCREMENT,
  profile   TEXT NOT NULL DEFAULT '',
  channel   TEXT NOT NULL,
  event     TEXT NOT NULL DEFAULT '',
  title     TEXT NOT NULL,
  start     INTEGER NOT NULL,
  stop      INTEGER NOT NULL,
  pad_start INTEGER NOT NULL DEFAULT 0,
  pad_stop  INTEGER NOT NULL DEFAULT 0,
  state     TEXT NOT NULL,
  note      TEXT NOT NULL DEFAULT '',
  bytes     INTEGER NOT NULL DEFAULT 0,
  file      TEXT NOT NULL DEFAULT '',
  rule      INTEGER NOT NULL DEFAULT 0,
  must      INTEGER NOT NULL DEFAULT 0,
  snap      TEXT NOT NULL,
  created   INTEGER NOT NULL
) STRICT;
CREATE INDEX recordings_start ON recordings (start);

-- What playing a source really showed. Quality badges come only from here.
CREATE TABLE quality (
  source    TEXT PRIMARY KEY,
  body      TEXT NOT NULL,
  measured  INTEGER NOT NULL
) STRICT;

CREATE TABLE outcomes (
  source     TEXT PRIMARY KEY,
  tries      INTEGER NOT NULL DEFAULT 0,
  failures   INTEGER NOT NULL DEFAULT 0,
  streak     INTEGER NOT NULL DEFAULT 0,
  picture_ms INTEGER NOT NULL DEFAULT 0,
  last_ok    INTEGER NOT NULL DEFAULT 0,
  last_fail  INTEGER NOT NULL DEFAULT 0
) STRICT;

CREATE TABLE aliases (
  old TEXT PRIMARY KEY,
  new TEXT NOT NULL,
  at  INTEGER NOT NULL
) STRICT;

-- Decided keys a sync could not follow (their sources split): an adult looks.
CREATE TABLE attention (
  key   TEXT PRIMARY KEY,
  title TEXT NOT NULL,
  at    INTEGER NOT NULL
) STRICT;

-- An adult's correction to the curator: "apart" or "join".
CREATE TABLE regroups (
  source TEXT PRIMARY KEY,
  verb   TEXT NOT NULL,
  key    TEXT NOT NULL DEFAULT '',
  at     INTEGER NOT NULL
) STRICT;

CREATE TABLE titles (
  key     TEXT PRIMARY KEY,
  body    BLOB NOT NULL,
  fetched INTEGER NOT NULL
) STRICT;

-- Copies of the last catalog, in parts that change at different speeds.
CREATE TABLE snapshot (
  part  TEXT PRIMARY KEY,
  body  BLOB NOT NULL,
  saved INTEGER NOT NULL
) STRICT;

CREATE TABLE line_log (
  id     INTEGER PRIMARY KEY AUTOINCREMENT,
  at     INTEGER NOT NULL,
  until  INTEGER NOT NULL DEFAULT 0,
  who    TEXT NOT NULL,
  place  TEXT NOT NULL,
  what   TEXT NOT NULL,
  why    TEXT NOT NULL DEFAULT '',
  key    TEXT NOT NULL DEFAULT '',
  adult  INTEGER NOT NULL DEFAULT 0
) STRICT;

-- Household names for other apps' devices, by address. The address never
-- leaves the server except on the adults' settings page.
CREATE TABLE device_names (
  addr TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  seen INTEGER NOT NULL DEFAULT 0
) STRICT;
