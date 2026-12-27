-- Subtitles somebody gave a film or an episode, and what the house keeps for Trakt.

-- Kept beside the title, by its key, as the cues that were read from the file: a player gets them as
-- WebVTT, moved by shift. They go into export and import.
CREATE TABLE subtitles (
  id      INTEGER PRIMARY KEY AUTOINCREMENT,
  key     TEXT NOT NULL,                      -- a film or an episode
  lang    TEXT NOT NULL DEFAULT '',           -- two letters; '': nobody said
  name    TEXT NOT NULL,
  body    BLOB NOT NULL,                      -- the cues as JSON, gzipped
  cues    INTEGER NOT NULL,
  shift   INTEGER NOT NULL DEFAULT 0,         -- milliseconds later
  hearing INTEGER NOT NULL DEFAULT 0,         -- for people who don't hear it
  machine INTEGER NOT NULL DEFAULT 0,         -- translated by a machine
  origin  TEXT NOT NULL DEFAULT '',           -- '': a file somebody gave; 'opensubtitles'
  ref     TEXT NOT NULL DEFAULT '',           -- its number there: nothing is fetched twice
  snap    TEXT NOT NULL,
  added   INTEGER NOT NULL
) STRICT;
CREATE INDEX subtitles_key ON subtitles (key);
CREATE UNIQUE INDEX subtitles_ref ON subtitles (key, origin, ref) WHERE ref <> '';

-- One person's Trakt account. The tokens are secrets: no export has them. Not tied to the profile by the
-- database, so that an import, which makes every profile anew, leaves the accounts of those who are still there;
-- the one of a person who is gone is given back to Trakt and forgotten.
CREATE TABLE trakt_accounts (
  profile   TEXT PRIMARY KEY,
  access    TEXT NOT NULL,
  refresh   TEXT NOT NULL,
  expires   INTEGER NOT NULL,
  name      TEXT NOT NULL DEFAULT '',          -- who they are there
  playing   INTEGER NOT NULL DEFAULT 0,        -- tell what plays now
  watchlist INTEGER NOT NULL DEFAULT 0,        -- bring their watchlist in
  synced    INTEGER NOT NULL DEFAULT 0,        -- when Trakt was last read
  marks     TEXT NOT NULL DEFAULT '',          -- what Trakt said then had last changed
  problem   TEXT NOT NULL DEFAULT ''           -- a sentence, while something is wrong
) STRICT;

-- What was watched here and Trakt has not been told yet. It survives a restart and Trakt being away.
CREATE TABLE trakt_queue (
  id      INTEGER PRIMARY KEY AUTOINCREMENT,
  profile TEXT NOT NULL,
  key     TEXT NOT NULL,
  at      INTEGER NOT NULL
) STRICT;
CREATE INDEX trakt_queue_due ON trakt_queue (profile, at);

-- What was already brought in from Trakt, so that each thing is applied once: a tick that was taken off here
-- stays off, and a title taken off the watchlist does not come back.
CREATE TABLE trakt_taken (
  profile TEXT NOT NULL,
  item    TEXT NOT NULL,
  at      INTEGER NOT NULL,
  PRIMARY KEY (profile, item)
) STRICT;
