-- Lax per-server CPU/RAM limits and idle auto-stop (Phase 4). Defaults are
-- unrestricted/off: existing servers are untouched until an operator opts in.
CREATE TABLE server_limits (
    instance_id    INTEGER PRIMARY KEY REFERENCES instances(id) ON DELETE CASCADE,
    cpu_mode       TEXT NOT NULL DEFAULT 'unrestricted',
    cpu_priority   INTEGER NOT NULL DEFAULT 5,
    cpu_hard_cores REAL NOT NULL DEFAULT 2,
    ram_mode       TEXT NOT NULL DEFAULT 'unrestricted',
    ram_mb         INTEGER NOT NULL DEFAULT 4096,
    swap_mode      TEXT NOT NULL DEFAULT 'inherit',
    swap_mb        INTEGER NOT NULL DEFAULT 0,
    idle_enabled   INTEGER NOT NULL DEFAULT 0,
    idle_minutes   INTEGER NOT NULL DEFAULT 30,
    updated_at     TEXT NOT NULL DEFAULT ''
);
