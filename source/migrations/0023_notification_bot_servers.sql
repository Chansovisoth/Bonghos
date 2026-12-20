ALTER TABLE notification_bots ADD COLUMN server_id INTEGER REFERENCES instances(id) ON DELETE SET NULL
    CHECK (server_id IS NULL OR server_id > 0);

-- Freeze the current source for legacy bots. A setup without an active
-- server leaves its bots unassigned until an operator picks a server.
UPDATE notification_bots SET server_id=(SELECT instance_id FROM active_instance WHERE id=1);
CREATE INDEX idx_notification_bots_server ON notification_bots(server_id, enabled);

DROP TRIGGER IF EXISTS notification_bots_limit_insert;
CREATE TRIGGER notification_bots_limit_insert
BEFORE INSERT ON notification_bots
WHEN (SELECT COUNT(*) FROM notification_bots) >= 12
  OR (SELECT COUNT(*) FROM notification_bots WHERE provider=NEW.provider) >= 6
BEGIN
    SELECT RAISE(ABORT, 'notification bot limit reached');
END;
