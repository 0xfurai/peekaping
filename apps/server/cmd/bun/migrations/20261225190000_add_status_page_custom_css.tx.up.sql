-- Custom CSS of a status page (PP-419). The same file runs on SQLite and PostgreSQL.
ALTER TABLE status_pages ADD COLUMN custom_css TEXT NOT NULL DEFAULT '';
