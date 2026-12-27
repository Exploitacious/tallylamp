-- Programs somebody saved for later: a channel and a start, with what the guide said then, because it
-- forgets. lost is since when nothing in the house or the archive could play it; 0 while something can.
CREATE TABLE saved_programs (
  profile TEXT NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
  channel TEXT NOT NULL,
  start   INTEGER NOT NULL,
  stop    INTEGER NOT NULL,
  title   TEXT NOT NULL,
  sub     TEXT NOT NULL DEFAULT '',
  rating  TEXT NOT NULL DEFAULT '',
  age     INTEGER NOT NULL DEFAULT 0,
  snap    TEXT NOT NULL,
  added   INTEGER NOT NULL,
  lost    INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (profile, channel, start)
) STRICT;

-- What was last emptied out of somebody's list, for a day, so that it can be put back.
CREATE TABLE list_trash (
  profile TEXT NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
  kind    TEXT NOT NULL,                       -- 'films', 'shows' or 'programs'
  body    TEXT NOT NULL,                       -- JSON of the row
  at      INTEGER NOT NULL
) STRICT;

-- A rule by the clock records an hour of the chosen nights, whatever the guide has there. 0 for the others, which go by a show.
ALTER TABLE series_rules ADD COLUMN span INTEGER NOT NULL DEFAULT 0;       -- seconds

-- How many days a single recording is kept: 0 as the house has it, -1 for good. go_since is when that was chosen.
ALTER TABLE recordings ADD COLUMN go_days INTEGER NOT NULL DEFAULT 0;
ALTER TABLE recordings ADD COLUMN go_since INTEGER NOT NULL DEFAULT 0;

-- What a screen's app wrote down about itself and left with the house, for a grown-up to read. Never
-- sent anywhere and in no export; a screen has a few, and they go after a month.
CREATE TABLE screen_logs (
  id     INTEGER PRIMARY KEY AUTOINCREMENT,
  screen TEXT NOT NULL,
  name   TEXT NOT NULL,
  at     INTEGER NOT NULL,
  about  TEXT NOT NULL DEFAULT '',
  body   TEXT NOT NULL
) STRICT;
CREATE INDEX screen_logs_screen ON screen_logs (screen, id);
