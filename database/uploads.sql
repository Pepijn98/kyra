-- Existing images have no public name and stay in private storage.
ALTER TABLE users ADD COLUMN uuid TEXT;
ALTER TABLE users ADD COLUMN token_hash BLOB;
CREATE UNIQUE INDEX users_uuid ON users(uuid);
CREATE UNIQUE INDEX users_token ON users(token_hash);
ALTER TABLE images ADD COLUMN public_name TEXT;
CREATE TABLE files (
    id TEXT PRIMARY KEY NOT NULL,
    user_id INTEGER NOT NULL REFERENCES users(id),
    name TEXT NOT NULL,
    size INTEGER NOT NULL,
    created_at TEXT NOT NULL
);
CREATE INDEX files_by_user ON files(user_id);
PRAGMA user_version = 5;
