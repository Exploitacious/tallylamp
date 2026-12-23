-- The sound and the subtitles somebody picked last for a show, a film or a channel:
-- languages, "off" for no subtitles, empty for no choice.
CREATE TABLE tracks (
  profile TEXT NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
  key     TEXT NOT NULL,
  audio   TEXT NOT NULL,
  text    TEXT NOT NULL,
  at      INTEGER NOT NULL,
  PRIMARY KEY (profile, key)
) STRICT;

-- A series can be a must-have one, like a single recording.
ALTER TABLE series_rules ADD COLUMN must INTEGER NOT NULL DEFAULT 0;
