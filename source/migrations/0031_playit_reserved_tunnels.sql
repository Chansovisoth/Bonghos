ALTER TABLE playit_named_tunnels ADD COLUMN reserved_tunnel_id TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX playit_reserved_tunnel_id ON playit_named_tunnels(reserved_tunnel_id)
    WHERE reserved_tunnel_id <> '';
