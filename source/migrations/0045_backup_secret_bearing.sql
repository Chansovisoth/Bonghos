-- Per-entry secret classification for backup archives. NULL means the
-- archive predates per-entry flagging (only its top-level included
-- paths were recorded); such rows are scanned once on read and the
-- verdict persisted here. 1 = contains secret-bearing entries,
-- 0 = proven none.
ALTER TABLE backups ADD COLUMN secret_bearing INTEGER;
