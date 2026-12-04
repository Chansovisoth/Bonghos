ALTER TABLE notification_bot_destinations ADD COLUMN added_at TEXT NOT NULL DEFAULT '';
ALTER TABLE notification_bot_destinations ADD COLUMN notify_server_started INTEGER;
ALTER TABLE notification_bot_destinations ADD COLUMN notify_server_stopped INTEGER;
ALTER TABLE notification_bot_destinations ADD COLUMN notify_player_joined INTEGER;
ALTER TABLE notification_bot_destinations ADD COLUMN notify_player_left INTEGER;
ALTER TABLE notification_bot_discoveries ADD COLUMN joined_at TEXT NOT NULL DEFAULT '';
