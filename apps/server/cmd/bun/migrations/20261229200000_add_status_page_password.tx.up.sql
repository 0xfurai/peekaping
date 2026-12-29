-- Password of a status page (PP-41): its bcrypt hash, empty for a page anyone can read. The same
-- file runs on SQLite and PostgreSQL.
ALTER TABLE status_pages ADD COLUMN password_hash TEXT NOT NULL DEFAULT '';
