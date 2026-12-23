-- When somebody last did something about a place on purpose, on the screen named
-- beside it. A screen whose last act is older cannot move the place
-- (ARCHITECTURE.md, "Whose place it is"). Milliseconds, like updated.
ALTER TABLE progress ADD COLUMN acted INTEGER NOT NULL DEFAULT 0;

-- Where somebody was before their place was moved a long way: a few for each title.
CREATE TABLE places (
  profile TEXT NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
  key     TEXT NOT NULL,
  pos     REAL NOT NULL,
  dur     REAL NOT NULL,
  place   TEXT NOT NULL,    -- the screen's name, as in progress
  at      INTEGER NOT NULL, -- when they were last there, in milliseconds
  moved   INTEGER NOT NULL, -- when they were taken away from it
  PRIMARY KEY (profile, key, at)
) STRICT;
