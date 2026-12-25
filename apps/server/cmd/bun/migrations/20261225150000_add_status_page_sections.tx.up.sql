-- Status page sections (PP-40). The same file runs on SQLite and PostgreSQL.
--
-- A section belongs to a status page and goes with it. position is the place among the page's
-- sections.
CREATE TABLE status_page_sections (
    id UUID PRIMARY KEY,
    status_page_id UUID NOT NULL REFERENCES status_pages (id) ON DELETE CASCADE,
    name VARCHAR(150) NOT NULL,
    position INTEGER NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_status_page_sections_status_page_id ON status_page_sections (status_page_id);

-- monitor_status_pages.section_id is the section of the page the monitor is in, NULL for none, and
-- position its place on the page. Every link of an install that upgrades is in no section at
-- position 0, so the page lists them newest first, as before.
ALTER TABLE monitor_status_pages ADD COLUMN section_id UUID REFERENCES status_page_sections (id) ON DELETE SET NULL;
ALTER TABLE monitor_status_pages ADD COLUMN position INTEGER NOT NULL DEFAULT 0;
