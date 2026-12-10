ALTER TABLE server_playit_tunnels ADD COLUMN forwarding_paused INTEGER NOT NULL DEFAULT 0
    CHECK (forwarding_paused IN (0,1));
ALTER TABLE playit_saved_guest_tunnels ADD COLUMN forwarding_paused INTEGER NOT NULL DEFAULT 0
    CHECK (forwarding_paused IN (0,1));

CREATE TABLE playit_port_tunnels (
    agent_id       TEXT NOT NULL,
    tunnel_id      TEXT NOT NULL,
    name           TEXT NOT NULL DEFAULT '',
    public_address TEXT NOT NULL DEFAULT '',
    local_port     INTEGER NOT NULL CHECK (local_port BETWEEN 1 AND 65535),
    PRIMARY KEY (agent_id, tunnel_id),
    UNIQUE (agent_id, local_port)
);
