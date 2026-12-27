-- Every heartbeat writes to each index of heartbeats, so keep only what a query in
-- heartbeat.sql.repository.go needs (PP-349). Checked with EXPLAIN on SQLite and PostgreSQL:
-- - a monitor's important heartbeats, newest first: idx_heartbeats_monitor_important_time below
-- - a monitor's heartbeats, newest first, its uptime over a period, its export and the hourly
--   cleanup: idx_heartbeats_monitor_time_important
-- - a monitor's heartbeats on one probe, newest first: idx_heartbeats_monitor_probe_time
-- - one heartbeat by its id: the primary key
--
-- idx_heartbeats_monitor_important found a monitor's important heartbeats without their order, and
-- held every heartbeat to do it. Few heartbeats are important, so its replacement holds those
-- alone, in order. idx_heartbeats_time served a cleanup that went through every monitor's
-- heartbeats at once, which no longer exists.
--
-- On PostgreSQL the build blocks heartbeat writes, and the drops then block reads for a moment.
CREATE INDEX IF NOT EXISTS idx_heartbeats_monitor_important_time ON heartbeats(monitor_id, time) WHERE important = TRUE;
DROP INDEX IF EXISTS idx_heartbeats_monitor_important;
DROP INDEX IF EXISTS idx_heartbeats_time;
