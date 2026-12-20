CREATE TABLE server_playit_tunnels (
    instance_id      INTEGER PRIMARY KEY REFERENCES instances(id) ON DELETE CASCADE,
    tunnel_id        TEXT NOT NULL DEFAULT '',
    public_address   TEXT NOT NULL DEFAULT '',
    local_port       INTEGER NOT NULL DEFAULT 25565 CHECK (local_port BETWEEN 1 AND 65535),
    external_address TEXT NOT NULL DEFAULT '',
    external_port    INTEGER NOT NULL DEFAULT 25565 CHECK (external_port BETWEEN 1 AND 65535)
);

CREATE UNIQUE INDEX idx_playit_tunnel_owner ON server_playit_tunnels(tunnel_id) WHERE tunnel_id <> '';

INSERT INTO server_playit_tunnels(instance_id, tunnel_id, public_address, local_port, external_address, external_port)
SELECT a.instance_id, p.tunnel_id,
       CASE WHEN p.management_mode <> 'external' THEN p.public_address ELSE '' END, p.local_port,
       CASE WHEN p.management_mode = 'external' THEN p.public_address ELSE '' END, p.local_port
FROM playit_settings p JOIN active_instance a ON a.id=1
WHERE a.instance_id IS NOT NULL AND (p.tunnel_id <> '' OR p.public_address <> '');

UPDATE playit_settings SET tunnel_id='', public_address=''
WHERE EXISTS (SELECT 1 FROM server_playit_tunnels);

CREATE UNIQUE INDEX idx_playit_tunnel_port ON server_playit_tunnels(local_port) WHERE tunnel_id <> '';

CREATE TABLE deleted_playit_tunnels (
    tunnel_id TEXT PRIMARY KEY,
    removed_at TEXT NOT NULL
);

ALTER TABLE playit_settings ADD COLUMN claim_instance_id INTEGER REFERENCES instances(id) ON DELETE SET NULL;

UPDATE playit_settings SET claim_instance_id=(SELECT instance_id FROM active_instance WHERE id=1)
WHERE claim_code<>'';
