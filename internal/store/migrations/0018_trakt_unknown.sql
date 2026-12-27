-- Trakt answers "done" and names what it does not know. That stays queued, out of the way of the rest, and is
-- tried again later: how often Trakt has said so, and not before when.
ALTER TABLE trakt_queue ADD COLUMN refused INTEGER NOT NULL DEFAULT 0;
ALTER TABLE trakt_queue ADD COLUMN again INTEGER NOT NULL DEFAULT 0;
