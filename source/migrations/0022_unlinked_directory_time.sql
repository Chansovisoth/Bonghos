ALTER TABLE server_directories ADD COLUMN unlinked_at TEXT;
UPDATE server_directories SET unlinked_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE linked=0;
