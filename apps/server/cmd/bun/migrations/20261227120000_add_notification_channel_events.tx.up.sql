-- A JSON list of events. Existing channels receive every event.
ALTER TABLE notification_channels ADD COLUMN events TEXT;
