-- Domain expiry alerts (PP-416). The same file runs on SQLite and PostgreSQL.
--
-- domain_expiry_notification is whether the monitor's channels are told before the registration of
-- its target's domain runs out. Every existing monitor starts with it off.
ALTER TABLE monitors ADD COLUMN domain_expiry_notification BOOLEAN NOT NULL DEFAULT FALSE;

-- What is known of a monitor's domain. domain is empty for a target that has none, such as an IP
-- address. reason is why the last lookup gave no expiry date, empty when it gave one: expires_at
-- and checked_at then still hold the last date read and when. notified_days is the nearest number
-- of days before the expiry that was notified, 0 for the expiry itself, NULL for none yet.
CREATE TABLE monitor_domain_expiry (
    monitor_id UUID PRIMARY KEY,
    domain TEXT NOT NULL,
    expires_at TIMESTAMP WITH TIME ZONE,
    checked_at TIMESTAMP WITH TIME ZONE,
    next_lookup_at TIMESTAMP WITH TIME ZONE NOT NULL,
    reason TEXT NOT NULL DEFAULT '',
    notified_days INTEGER,
    FOREIGN KEY (monitor_id) REFERENCES monitors(id) ON DELETE CASCADE
);
