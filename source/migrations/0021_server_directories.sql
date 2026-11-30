CREATE TABLE server_directories (
    id     INTEGER PRIMARY KEY,
    path   TEXT NOT NULL UNIQUE,
    linked INTEGER NOT NULL DEFAULT 1 CHECK (linked IN (0, 1))
);

ALTER TABLE instances ADD COLUMN server_directory_id INTEGER REFERENCES server_directories(id);
CREATE INDEX instances_server_directory_id ON instances(server_directory_id);
