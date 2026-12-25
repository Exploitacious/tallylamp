-- What somebody said about a film or a show: more like it, or not for them.
CREATE TABLE taste (
  profile TEXT NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
  key     TEXT NOT NULL,
  verdict TEXT NOT NULL CHECK (verdict IN ('more', 'less')),
  snap    TEXT NOT NULL,
  added   INTEGER NOT NULL,
  PRIMARY KEY (profile, key)
) STRICT;
