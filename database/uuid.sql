-- Shared by fresh installations and the v5 rebuild.
CREATE TABLE users (
    id TEXT PRIMARY KEY NOT NULL CHECK(length(id) = 36),
    email TEXT NOT NULL UNIQUE,
    hash BLOB NOT NULL,
    token_hash BLOB UNIQUE,
    is_owner INTEGER NOT NULL DEFAULT 0 CHECK(is_owner IN (0,1))
) WITHOUT ROWID;
CREATE UNIQUE INDEX one_owner ON users(is_owner) WHERE is_owner = 1;

-- Upgraded stores already have this table from v4. Keep their codes intact.
CREATE TABLE IF NOT EXISTS invites (
    id TEXT PRIMARY KEY NOT NULL,
    digest BLOB NOT NULL UNIQUE,
    created_ns INTEGER NOT NULL,
    expires_ns INTEGER NOT NULL CHECK(expires_ns > created_ns)
);

CREATE TABLE images (
    id TEXT PRIMARY KEY NOT NULL,
    mime TEXT NOT NULL,
    width INTEGER NOT NULL,
    height INTEGER NOT NULL,
    size INTEGER NOT NULL,
    sha256 TEXT NOT NULL,
    created_at TEXT NOT NULL,
    public_name TEXT,
    user_id TEXT NOT NULL REFERENCES users(id)
);
CREATE TABLE files (
    id TEXT PRIMARY KEY NOT NULL,
    user_id TEXT NOT NULL REFERENCES users(id),
    name TEXT NOT NULL,
    size INTEGER NOT NULL,
    created_at TEXT NOT NULL
);

-- Retain historical records without exposing the retired endpoints.
CREATE TABLE devices (
    id TEXT PRIMARY KEY NOT NULL,
    name TEXT NOT NULL,
    digest BLOB NOT NULL UNIQUE,
    created_at TEXT NOT NULL,
    user_id TEXT NOT NULL REFERENCES users(id)
);
CREATE TABLE shares (
    id TEXT PRIMARY KEY NOT NULL,
    image_id TEXT NOT NULL REFERENCES images(id),
    digest BLOB NOT NULL UNIQUE,
    created_at TEXT NOT NULL,
    user_id TEXT NOT NULL REFERENCES users(id)
);
CREATE INDEX images_by_user ON images(user_id);
CREATE INDEX files_by_user ON files(user_id);
CREATE INDEX devices_by_user ON devices(user_id);
CREATE INDEX shares_by_user ON shares(user_id);
PRAGMA user_version = 6;
