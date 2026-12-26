-- A screen that always comes first on the line (docs/LINE.md). It belongs to the sign-in of that
-- screen, like its name and its trust, so it is in no export: a screen that signs in anew is asked
-- about when it is let in. A kid's screen never has it, whoever writes here.
ALTER TABLE devices ADD COLUMN comes_first INTEGER NOT NULL DEFAULT 0 CHECK (comes_first = 0 OR trust <> 'kid');
