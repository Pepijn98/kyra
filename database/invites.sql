ALTER TABLE invites RENAME TO old_invites;
CREATE TABLE invites (
    id TEXT PRIMARY KEY NOT NULL,
    digest BLOB NOT NULL UNIQUE,
    created_ns INTEGER NOT NULL,
    expires_ns INTEGER NOT NULL CHECK(expires_ns > created_ns)
);
PRAGMA user_version = 4;
