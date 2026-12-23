-- The house password makes as many new screens as somebody likes, and each came with fresh
-- tries at a PIN. Screens where a PIN was never right share one count for it, which
-- outlives them. known: it was right here, so only what is typed here counts here.
ALTER TABLE pin_tries ADD COLUMN known INTEGER NOT NULL DEFAULT 0;
CREATE TABLE pin_strangers (
  profile TEXT PRIMARY KEY REFERENCES profiles (id) ON DELETE CASCADE,
  fails   INTEGER NOT NULL,            -- wrong ones since the last lock
  locks   INTEGER NOT NULL,
  until   INTEGER NOT NULL             -- locked until then; when it is over, the last wrong one
) STRICT;
