-- Terraria and Java both use TCP. Preserve existing accounts, assignments,
-- reserved IDs, forwarding state and the per-protocol port constraint.
DROP INDEX idx_playit_tunnel_port;
ALTER TABLE server_playit_tunnels RENAME COLUMN tunnel_type TO prior_type;
ALTER TABLE server_playit_tunnels ADD COLUMN tunnel_type TEXT NOT NULL DEFAULT 'minecraft-java'
    CHECK(tunnel_type IN ('minecraft-java','hytale','terraria'));
UPDATE server_playit_tunnels SET tunnel_type=prior_type;
ALTER TABLE server_playit_tunnels DROP COLUMN prior_type;

ALTER TABLE playit_saved_guest_tunnels RENAME COLUMN tunnel_type TO prior_type;
ALTER TABLE playit_saved_guest_tunnels ADD COLUMN tunnel_type TEXT NOT NULL DEFAULT 'minecraft-java'
    CHECK(tunnel_type IN ('minecraft-java','hytale','terraria'));
UPDATE playit_saved_guest_tunnels SET tunnel_type=prior_type;
ALTER TABLE playit_saved_guest_tunnels DROP COLUMN prior_type;

ALTER TABLE playit_named_tunnels RENAME COLUMN tunnel_type TO prior_type;
ALTER TABLE playit_named_tunnels ADD COLUMN tunnel_type TEXT NOT NULL DEFAULT 'minecraft-java'
    CHECK(tunnel_type IN ('minecraft-java','hytale','terraria'));
UPDATE playit_named_tunnels SET tunnel_type=prior_type;
ALTER TABLE playit_named_tunnels DROP COLUMN prior_type;


CREATE UNIQUE INDEX idx_playit_tunnel_port ON server_playit_tunnels((tunnel_type='hytale'),local_port)
    WHERE tunnel_id <> '';

CREATE TABLE playit_port_targets (
    agent_id TEXT NOT NULL,
    tunnel_id TEXT NOT NULL,
    name TEXT NOT NULL DEFAULT '',
    public_address TEXT NOT NULL DEFAULT '',
    local_port INTEGER NOT NULL CHECK(local_port BETWEEN 1 AND 65535),
    tunnel_type TEXT NOT NULL DEFAULT 'minecraft-java' CHECK(tunnel_type IN ('minecraft-java','hytale','terraria')),
    PRIMARY KEY (agent_id, tunnel_id)
);
INSERT INTO playit_port_targets(agent_id,tunnel_id,name,public_address,local_port,tunnel_type)
    SELECT agent_id,tunnel_id,name,public_address,local_port,tunnel_type FROM playit_port_tunnels;
DROP TABLE playit_port_tunnels;
ALTER TABLE playit_port_targets RENAME TO playit_port_tunnels;
CREATE UNIQUE INDEX idx_playit_agent_port ON playit_port_tunnels(agent_id,(tunnel_type='hytale'),local_port);
