CREATE TABLE IF NOT EXISTS server_update_rollback (
    instance_id INTEGER PRIMARY KEY REFERENCES instances(id) ON DELETE CASCADE,
    backup_id TEXT NOT NULL UNIQUE REFERENCES backups(backup_id) ON DELETE CASCADE,
    metadata_json TEXT NOT NULL,
    installed_version TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL
);
