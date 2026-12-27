-- Monitor groups (PP-40). The same file runs on SQLite and PostgreSQL.
--
-- A group belongs to a workspace and goes with it. parent_id is the group it sits in, NULL at the
-- top level. position is the place among the groups of the same parent: 0 is a group nobody placed,
-- and a move numbers them from 1.
CREATE TABLE monitor_groups (
    id UUID PRIMARY KEY,
    workspace_id UUID NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    parent_id UUID REFERENCES monitor_groups (id) ON DELETE SET NULL,
    name VARCHAR(150) NOT NULL,
    position INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_monitor_groups_workspace_id ON monitor_groups (workspace_id);
CREATE INDEX idx_monitor_groups_parent_id ON monitor_groups (parent_id);

-- monitors.group_id is the group the monitor is in, NULL for none, and position its place among
-- the monitors of that group (or among the ungrouped ones). Every monitor of an install that
-- upgrades is in no group and unplaced, so the list stays newest first.
ALTER TABLE monitors ADD COLUMN group_id UUID REFERENCES monitor_groups (id) ON DELETE SET NULL;
ALTER TABLE monitors ADD COLUMN position INTEGER NOT NULL DEFAULT 0;
CREATE INDEX idx_monitors_group_id ON monitors (group_id);
