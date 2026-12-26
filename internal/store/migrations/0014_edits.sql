-- What people decided about channels and groups lies over what the lists say and never in its
-- place: a row here is what is different, and without it everything is as the lists have it. A
-- channel is known by its key, so one that is away for a week finds its row again.

-- For the whole house.
CREATE TABLE channel_edits (
  key    TEXT PRIMARY KEY,
  name   TEXT NOT NULL DEFAULT '',             -- '': the lists' own, and so with the others
  number INTEGER NOT NULL DEFAULT 0,
  logo   TEXT NOT NULL DEFAULT '',             -- 'none', the key of the channel whose logo it has, or 'own:' and the id of a picture
  shift  INTEGER NOT NULL DEFAULT 0,           -- seconds its listings are moved by, beside what was found out
  locked INTEGER NOT NULL DEFAULT 0,
  snap   TEXT NOT NULL,
  at     INTEGER NOT NULL
) STRICT;
-- Whose number it is, asked for each of thousands when many get one at once.
CREATE INDEX channel_edits_number ON channel_edits (number) WHERE number > 0;

-- A list of the lists' own by its scope: 'group:USA | NEWS', 'news', 'country:us', 'house:4'. The provider may
-- call a group something else tomorrow, and drop a channel for a day: the channels that were in it when it was last
-- read say which one it is now, and what of it stays locked.
CREATE TABLE group_edits (
  key     TEXT PRIMARY KEY,
  name    TEXT NOT NULL DEFAULT '',
  locked  INTEGER NOT NULL DEFAULT 0,
  members TEXT NOT NULL DEFAULT '[]',          -- JSON: the key and the rows of each
  at      INTEGER NOT NULL
) STRICT;

-- Groups the house made itself, for everybody.
CREATE TABLE house_groups (
  id      INTEGER PRIMARY KEY AUTOINCREMENT,
  name    TEXT NOT NULL,
  created INTEGER NOT NULL
) STRICT;
CREATE TABLE house_group_items (
  grp  INTEGER NOT NULL REFERENCES house_groups (id) ON DELETE CASCADE,
  key  TEXT NOT NULL,
  pos  INTEGER NOT NULL,
  snap TEXT NOT NULL,
  PRIMARY KEY (grp, key)
) STRICT;

-- Pictures somebody gave a channel, fetched once and made small.
CREATE TABLE pictures (
  id   TEXT PRIMARY KEY,
  body BLOB NOT NULL,
  at   INTEGER NOT NULL
) STRICT;

-- For one person: how a list is sorted, and the order they made by hand.
CREATE TABLE scope_sorts (
  profile TEXT NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
  scope   TEXT NOT NULL,
  sort    TEXT NOT NULL,
  PRIMARY KEY (profile, scope)
) STRICT;
CREATE TABLE scope_items (
  profile TEXT NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
  scope   TEXT NOT NULL,
  key     TEXT NOT NULL,
  pos     INTEGER NOT NULL,
  PRIMARY KEY (profile, scope, key)
) STRICT;

-- How a screen asks for a grown-up's PIN. Not tied to its sign-in, as screen_config is not.
CREATE TABLE screen_locks (
  screen   TEXT PRIMARY KEY,
  minutes  INTEGER NOT NULL DEFAULT 0,         -- how long a right one opens what is locked; 0: that once, -1: until the app starts again
  at_start INTEGER NOT NULL DEFAULT 0,         -- the app itself waits for one
  settings INTEGER NOT NULL DEFAULT 0          -- and so do the settings
) STRICT;

-- What a right PIN has opened on a screen. It goes with the sign-in and is in no export.
ALTER TABLE devices ADD COLUMN open_until INTEGER NOT NULL DEFAULT 0;      -- what is locked; -1: until the app starts again
ALTER TABLE devices ADD COLUMN open_key TEXT NOT NULL DEFAULT '';          -- or this one channel
ALTER TABLE devices ADD COLUMN open_key_until INTEGER NOT NULL DEFAULT 0;
ALTER TABLE devices ADD COLUMN door_until INTEGER NOT NULL DEFAULT 0;      -- the settings
ALTER TABLE devices ADD COLUMN closed INTEGER NOT NULL DEFAULT 0;          -- the app has started and waits

-- A game is in no list the day after, and its name is still in the house log: the channel it was on tells whether
-- that is locked. after is the channel, or what else, that came on when an entry ended, which its reason names.
ALTER TABLE line_log ADD COLUMN channel TEXT NOT NULL DEFAULT '';
ALTER TABLE line_log ADD COLUMN after TEXT NOT NULL DEFAULT '';
