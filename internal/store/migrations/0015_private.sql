-- A screen on which nothing that is watched is written down, until somebody turns that off again
-- (docs/LINE.md, "Watching privately"). It belongs to the sign-in of the screen, like its name and
-- whether it comes first, so it is in no export. A kid's screen never has it, whoever writes here.
ALTER TABLE devices ADD COLUMN private INTEGER NOT NULL DEFAULT 0 CHECK (private = 0 OR trust <> 'kid');
