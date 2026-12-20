-- Only confirmed world joins establish a session. Keep these across panel
-- reconnects because the supervisor's console replay buffer is bounded.
CREATE TABLE hytale_player_sessions (
    instance_id INTEGER NOT NULL REFERENCES instances(id) ON DELETE CASCADE,
    player_uuid TEXT NOT NULL,
    run_id TEXT NOT NULL,
    username TEXT NOT NULL,
    PRIMARY KEY (instance_id, player_uuid)
);
