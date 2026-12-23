-- Wrong PINs count on the screen where they were typed. A child who guesses at a grown-up's
-- PIN on the tablet must not lock that grown-up out of the living room.
CREATE TABLE pin_tries (
  screen  TEXT NOT NULL REFERENCES devices (id) ON DELETE CASCADE,
  profile TEXT NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
  fails   INTEGER NOT NULL,            -- wrong ones since the last right one or lock
  locks   INTEGER NOT NULL,            -- locks since the last right one
  until   INTEGER NOT NULL,            -- locked until then
  PRIMARY KEY (screen, profile)
) STRICT;
ALTER TABLE profiles DROP COLUMN pin_fails;
ALTER TABLE profiles DROP COLUMN pin_locks;
ALTER TABLE profiles DROP COLUMN locked_until;

-- The grown-ups were asked what this device is and did not want to say.
ALTER TABLE device_names ADD COLUMN asked INTEGER NOT NULL DEFAULT 0;
