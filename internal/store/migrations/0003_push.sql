-- Screens that asked to be told things while Tallylamp is closed on them: the address the
-- browser gave, and the keys that make a message readable there and nowhere else.
CREATE TABLE push (
  screen   TEXT PRIMARY KEY REFERENCES devices (id) ON DELETE CASCADE,
  profile  TEXT NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
  endpoint TEXT NOT NULL,
  key      TEXT NOT NULL,
  auth     TEXT NOT NULL,
  at       INTEGER NOT NULL
) STRICT;

-- Keys for other programs of the house (docs/INTEGRATIONS.md). The token itself is not kept.
CREATE TABLE tokens (
  id        TEXT PRIMARY KEY,
  name      TEXT NOT NULL,
  hash      BLOB NOT NULL UNIQUE,
  scope     TEXT NOT NULL CHECK (scope IN ('read', 'control')),
  profile   TEXT NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
  created   INTEGER NOT NULL,
  last_used INTEGER NOT NULL DEFAULT 0
) STRICT;
