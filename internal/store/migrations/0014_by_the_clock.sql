-- A rule by the clock records an hour of the chosen nights, whatever the guide has there. 0 for the others, which go by a show.
ALTER TABLE series_rules ADD COLUMN span INTEGER NOT NULL DEFAULT 0; -- seconds
