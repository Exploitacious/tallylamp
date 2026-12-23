-- Which showings of a show a series records, and how long it keeps them.
ALTER TABLE series_rules ADD COLUMN nights INTEGER NOT NULL DEFAULT 0;       -- a bit for each day, Sunday first; 0 for all
ALTER TABLE series_rules ADD COLUMN hour INTEGER NOT NULL DEFAULT -1;        -- minutes after midnight; -1 for any
ALTER TABLE series_rules ADD COLUMN names TEXT NOT NULL DEFAULT '[]';
ALTER TABLE series_rules ADD COLUMN either INTEGER NOT NULL DEFAULT 0;       -- the night or a name, instead of both
ALTER TABLE series_rules ADD COLUMN keep_days INTEGER NOT NULL DEFAULT -1;   -- after it was watched; -1 for no matter
ALTER TABLE series_rules ADD COLUMN length INTEGER NOT NULL DEFAULT 0;       -- seconds, the last time it was on
ALTER TABLE series_rules ADD COLUMN showings TEXT NOT NULL DEFAULT '[]';     -- what the guide said about the last ones

-- What the guide knew about a recorded program. It forgets, and repeats are known by it.
ALTER TABLE recordings ADD COLUMN code TEXT NOT NULL DEFAULT '';
ALTER TABLE recordings ADD COLUMN aired TEXT NOT NULL DEFAULT '';
ALTER TABLE recordings ADD COLUMN about TEXT NOT NULL DEFAULT '';
ALTER TABLE recordings ADD COLUMN asked INTEGER NOT NULL DEFAULT 0;          -- somebody wanted this very showing
ALTER TABLE recordings ADD COLUMN held INTEGER NOT NULL DEFAULT 0;           -- stays, whatever its series says
