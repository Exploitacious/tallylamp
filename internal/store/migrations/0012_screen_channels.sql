-- The channels each screen watched for more than a moment. The newest is the screen's last
-- channel, which "open on the last channel" opens. They go with the screen's sign-in.
CREATE TABLE screen_channels (
  screen TEXT NOT NULL REFERENCES devices (id) ON DELETE CASCADE,
  key    TEXT NOT NULL,
  at     INTEGER NOT NULL, -- unix milliseconds
  PRIMARY KEY (screen, key)
) STRICT;
