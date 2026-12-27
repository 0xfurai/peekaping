CREATE INDEX IF NOT EXISTS idx_heartbeats_time ON heartbeats(time);
CREATE INDEX IF NOT EXISTS idx_heartbeats_monitor_important ON heartbeats(monitor_id, important);
DROP INDEX IF EXISTS idx_heartbeats_monitor_important_time;
