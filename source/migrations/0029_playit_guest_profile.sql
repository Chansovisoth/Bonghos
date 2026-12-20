ALTER TABLE playit_settings ADD COLUMN claim_account_mode TEXT NOT NULL DEFAULT ''
    CHECK (claim_account_mode IN ('','account','guest'));

UPDATE playit_settings SET claim_account_mode=account_mode WHERE claim_code<>'';
UPDATE playit_settings SET account_mode='guest'
    WHERE COALESCE(length(agent_secret_enc),0)=0 AND claim_code='';

ALTER TABLE server_playit_tunnels ADD COLUMN external_selected INTEGER NOT NULL DEFAULT 0
    CHECK (external_selected IN (0,1));
UPDATE server_playit_tunnels SET external_selected=1 WHERE external_address<>''
    AND (SELECT management_mode FROM playit_settings WHERE id=1)='external';

CREATE TABLE playit_saved_guest (
    id               INTEGER PRIMARY KEY CHECK (id=1),
    agent_secret_enc BLOB NOT NULL,
    agent_id         TEXT NOT NULL,
    agent_name       TEXT NOT NULL,
    tunnel_id        TEXT NOT NULL,
    public_address   TEXT NOT NULL,
    local_port       INTEGER NOT NULL
);

CREATE TABLE playit_saved_guest_tunnels (
    instance_id    INTEGER PRIMARY KEY REFERENCES instances(id) ON DELETE CASCADE,
    tunnel_id      TEXT NOT NULL,
    public_address TEXT NOT NULL,
    local_port     INTEGER NOT NULL
);
