-- All tunnels managed before this migration were Minecraft Java (TCP).
ALTER TABLE playit_named_tunnels ADD COLUMN tunnel_type TEXT NOT NULL DEFAULT 'minecraft-java'
    CHECK(tunnel_type IN ('minecraft-java','hytale'));
ALTER TABLE server_playit_tunnels ADD COLUMN tunnel_type TEXT NOT NULL DEFAULT 'minecraft-java'
    CHECK(tunnel_type IN ('minecraft-java','hytale'));
ALTER TABLE playit_saved_guest_tunnels ADD COLUMN tunnel_type TEXT NOT NULL DEFAULT 'minecraft-java'
    CHECK(tunnel_type IN ('minecraft-java','hytale'));
DROP INDEX idx_playit_tunnel_port;
CREATE UNIQUE INDEX idx_playit_tunnel_port ON server_playit_tunnels(tunnel_type,local_port) WHERE tunnel_id <> '';

-- SQLite cannot change the existing (agent_id, local_port) unique constraint in place.
CREATE TABLE playit_port_targets (
    agent_id TEXT NOT NULL,
    tunnel_id TEXT NOT NULL,
    name TEXT NOT NULL DEFAULT '',
    public_address TEXT NOT NULL DEFAULT '',
    local_port INTEGER NOT NULL CHECK(local_port BETWEEN 1 AND 65535),
    tunnel_type TEXT NOT NULL DEFAULT 'minecraft-java' CHECK(tunnel_type IN ('minecraft-java','hytale')),
    PRIMARY KEY (agent_id, tunnel_id),
    UNIQUE (agent_id, tunnel_type, local_port)
);
INSERT INTO playit_port_targets(agent_id,tunnel_id,name,public_address,local_port)
    SELECT agent_id,tunnel_id,name,public_address,local_port FROM playit_port_tunnels;
DROP TABLE playit_port_tunnels;
ALTER TABLE playit_port_targets RENAME TO playit_port_tunnels;
