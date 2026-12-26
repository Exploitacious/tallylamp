-- What the app on a screen keeps for that screen: a JSON object only the app reads. It is not
-- tied to the screen's sign-in: it stays when the screen is signed out or removed, so that
-- another one, or the same box paired again, can be made like it.
CREATE TABLE screen_config (
  screen  TEXT PRIMARY KEY,
  name    TEXT NOT NULL,    -- of the screen, as it was last known
  kind    TEXT NOT NULL,
  rev     INTEGER NOT NULL, -- unix milliseconds or later: never used twice
  body    TEXT NOT NULL,
  updated INTEGER NOT NULL
) STRICT;
