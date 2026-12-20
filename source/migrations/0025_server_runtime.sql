ALTER TABLE audit_log ADD COLUMN instance_id INTEGER;
CREATE INDEX idx_audit_instance ON audit_log(instance_id, id DESC);
CREATE INDEX idx_metrics_instance ON metrics(instance_id, collected_at);
ALTER TABLE schedule_runs ADD COLUMN retry_at TEXT;
CREATE TABLE instance_id_sequence (
    singleton INTEGER PRIMARY KEY CHECK (singleton = 1),
    last_id INTEGER NOT NULL
);
INSERT INTO instance_id_sequence (singleton, last_id)
SELECT 1, COALESCE(MAX(id), 0) FROM instances;
CREATE TABLE server_connections (
    instance_id INTEGER PRIMARY KEY REFERENCES instances(id) ON DELETE CASCADE,
    public_address TEXT NOT NULL DEFAULT ''
);
