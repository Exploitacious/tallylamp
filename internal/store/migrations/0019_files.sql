-- The provider's number of the file that a film's or an episode's row means, for an engine that holds several
-- under one number (Dispatcharr). It counts while the row is listed under this name.
CREATE TABLE files (
  source TEXT PRIMARY KEY,
  name   TEXT NOT NULL,
  stream INTEGER NOT NULL
) STRICT;

-- Behind such an engine the length kept for a film could be that of another file, and a length decides what
-- plays by itself. All are forgotten once, and come again from the provider or the file's header.
UPDATE facts SET body = json_remove(body, '$.seconds') WHERE source LIKE 'movie:%';
