-- Whether a monitor turns its results around: a check that fails is Up, and one that passes is Down.
-- The same file runs on SQLite and PostgreSQL.
ALTER TABLE monitors ADD COLUMN upside_down BOOLEAN NOT NULL DEFAULT FALSE;
