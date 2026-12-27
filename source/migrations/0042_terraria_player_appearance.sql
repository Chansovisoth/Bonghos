-- Last-seen Terraria appearance reported by the optional Bonghos TShock
-- plugin (bonghos-avatars.json in the server directory). Kept apart from
-- players because the plugin can report someone Bonghos never saw join,
-- and because appearance must survive player-history pruning.
CREATE TABLE terraria_appearances (
    instance_id     INTEGER NOT NULL REFERENCES instances(id) ON DELETE CASCADE,
    username        TEXT NOT NULL COLLATE NOCASE,
    appearance_json TEXT NOT NULL,
    updated_at      TEXT NOT NULL,
    PRIMARY KEY (instance_id, username)
);
