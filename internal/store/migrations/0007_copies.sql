-- What a copy of a film really holds: the provider's own look at the file, corrected by the
-- file's header once somebody opened it here. A show's row has what most of its episodes have.
CREATE TABLE facts (
  source TEXT PRIMARY KEY,
  body   TEXT NOT NULL,
  at     INTEGER NOT NULL
) STRICT;

-- The copy somebody picked for a film or a show, instead of ours.
CREATE TABLE picked (
  profile TEXT NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
  key     TEXT NOT NULL,
  source  TEXT NOT NULL,
  at      INTEGER NOT NULL,
  PRIMARY KEY (profile, key)
) STRICT;
