CREATE TABLE playit_named_tunnels (
    id        INTEGER PRIMARY KEY AUTOINCREMENT,
    agent_id  TEXT NOT NULL,
    name      TEXT NOT NULL,
    tunnel_id TEXT NOT NULL DEFAULT ''
);

CREATE UNIQUE INDEX playit_pending_tunnel_name
    ON playit_named_tunnels(agent_id, name COLLATE NOCASE) WHERE tunnel_id = '';
