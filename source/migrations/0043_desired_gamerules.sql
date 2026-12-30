-- Desired gamerule values chosen in Bonghos. Kept apart from the world:
-- saving a desired value never overwrites an imported world's actual
-- rules; only an explicit apply to the running server changes them.
CREATE TABLE desired_gamerules (
    instance_id INTEGER NOT NULL REFERENCES instances(id) ON DELETE CASCADE,
    rule        TEXT NOT NULL,
    value       TEXT NOT NULL,
    updated_at  TEXT NOT NULL,
    PRIMARY KEY (instance_id, rule)
);
