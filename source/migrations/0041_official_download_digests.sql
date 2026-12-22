CREATE TABLE official_download_digests (
    url TEXT PRIMARY KEY,
    sha256 TEXT NOT NULL,
    pending_sha256 TEXT NOT NULL DEFAULT ''
);
