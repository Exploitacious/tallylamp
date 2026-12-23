-- Guides beside the provider's own: public files, or an address somebody typed.
CREATE TABLE guides (
  id       TEXT PRIMARY KEY,
  preset   TEXT NOT NULL DEFAULT '',           -- one the server knows the address of
  name     TEXT NOT NULL,
  url      TEXT NOT NULL DEFAULT '',           -- of the others; it may hold a password
  home     INTEGER NOT NULL DEFAULT 0,         -- the address typed is inside the house
  country  TEXT NOT NULL DEFAULT '',           -- whose channels it lists, when known
  enabled  INTEGER NOT NULL DEFAULT 1,
  added    INTEGER NOT NULL,
  etag     TEXT NOT NULL DEFAULT '',
  modified TEXT NOT NULL DEFAULT '',
  fetched  INTEGER NOT NULL DEFAULT 0,         -- when its server last said what it has
  due      INTEGER NOT NULL DEFAULT 0,         -- when to ask again
  fails    INTEGER NOT NULL DEFAULT 0,
  problem  TEXT NOT NULL DEFAULT ''
) STRICT;

-- The guide's channel somebody chose for a channel; an empty guide is "none of them".
CREATE TABLE guide_choices (
  key     TEXT PRIMARY KEY,
  guide   TEXT NOT NULL DEFAULT '',
  channel TEXT NOT NULL DEFAULT '',
  snap    TEXT NOT NULL,
  at      INTEGER NOT NULL
) STRICT;
