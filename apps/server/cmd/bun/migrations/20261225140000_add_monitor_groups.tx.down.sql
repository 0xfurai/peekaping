DROP INDEX idx_monitors_group_id;
ALTER TABLE monitors DROP COLUMN position;
ALTER TABLE monitors DROP COLUMN group_id;
DROP TABLE monitor_groups;
