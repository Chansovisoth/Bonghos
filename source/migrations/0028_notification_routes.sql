CREATE TABLE notification_destinations_next (
    bot_id INTEGER NOT NULL REFERENCES notification_bots(id) ON DELETE CASCADE,
    destination_id TEXT NOT NULL,
    thread_id INTEGER NOT NULL DEFAULT 0,
    display_name TEXT NOT NULL DEFAULT '',
    destination_type TEXT NOT NULL DEFAULT '',
    photo_file_id TEXT NOT NULL DEFAULT '',
    thread_name TEXT NOT NULL DEFAULT '',
    position INTEGER NOT NULL DEFAULT 0,
    guild_id TEXT NOT NULL DEFAULT '',
    guild_name TEXT NOT NULL DEFAULT '',
    guild_icon TEXT NOT NULL DEFAULT '',
    added_at TEXT NOT NULL DEFAULT '',
    notify_server_started INTEGER,
    notify_server_stopped INTEGER,
    notify_player_joined INTEGER,
    notify_player_left INTEGER,
    connected INTEGER NOT NULL DEFAULT 1,
    connection_version INTEGER NOT NULL DEFAULT 1,
    PRIMARY KEY (bot_id, destination_id, thread_id)
);

INSERT INTO notification_destinations_next
    (bot_id, destination_id, thread_id, display_name, destination_type, photo_file_id, thread_name, position,
     guild_id, guild_name, guild_icon, added_at, notify_server_started, notify_server_stopped, notify_player_joined, notify_player_left)
SELECT bot_id, destination_id, thread_id, display_name, destination_type, photo_file_id, thread_name, position,
       guild_id, guild_name, guild_icon, added_at, notify_server_started, notify_server_stopped, notify_player_joined, notify_player_left
FROM notification_bot_destinations;

DROP TABLE notification_bot_destinations;
ALTER TABLE notification_destinations_next RENAME TO notification_bot_destinations;
CREATE INDEX idx_notification_bot_destinations_bot ON notification_bot_destinations(bot_id, position);

CREATE TABLE notification_bot_routes (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    bot_id INTEGER NOT NULL,
    destination_id TEXT NOT NULL,
    thread_id INTEGER NOT NULL DEFAULT 0,
    server_id INTEGER REFERENCES instances(id) ON DELETE SET NULL,
    enabled INTEGER NOT NULL DEFAULT 1,
    notify_server_started INTEGER NOT NULL,
    notify_server_stopped INTEGER NOT NULL,
    notify_player_joined INTEGER NOT NULL,
    notify_player_left INTEGER NOT NULL,
    legacy INTEGER NOT NULL DEFAULT 0,
    FOREIGN KEY (bot_id, destination_id, thread_id)
        REFERENCES notification_bot_destinations(bot_id, destination_id, thread_id) ON DELETE CASCADE,
    UNIQUE (bot_id, destination_id, thread_id, server_id)
);

CREATE INDEX idx_notification_bot_routes_source ON notification_bot_routes(server_id, enabled);
INSERT INTO notification_bot_routes
    (bot_id, destination_id, thread_id, server_id, notify_server_started, notify_server_stopped, notify_player_joined, notify_player_left, legacy)
SELECT b.id, d.destination_id, d.thread_id, b.server_id,
       COALESCE(d.notify_server_started, b.notify_server_started),
       COALESCE(d.notify_server_stopped, b.notify_server_stopped),
       COALESCE(d.notify_player_joined, b.notify_player_joined),
       COALESCE(d.notify_player_left, b.notify_player_left), 1
FROM notification_bot_destinations d JOIN notification_bots b ON b.id=d.bot_id;

ALTER TABLE notification_bot_discoveries ADD COLUMN connected INTEGER NOT NULL DEFAULT 1;
