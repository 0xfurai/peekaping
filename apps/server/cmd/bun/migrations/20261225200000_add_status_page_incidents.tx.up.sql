-- Incidents of a status page (PP-420). The same file runs on SQLite and PostgreSQL.
--
-- An incident belongs to a status page and goes with it. resolved_at is NULL while it is open, and
-- only then does the public page show it.
CREATE TABLE status_page_incidents (
    id UUID PRIMARY KEY,
    status_page_id UUID NOT NULL REFERENCES status_pages (id) ON DELETE CASCADE,
    title VARCHAR(150) NOT NULL,
    message TEXT NOT NULL,
    severity VARCHAR(20) NOT NULL,
    resolved_at TIMESTAMP,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_status_page_incidents_status_page_id ON status_page_incidents (status_page_id);
