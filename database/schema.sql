CREATE TABLE owner (
    id INTEGER PRIMARY KEY CHECK(id = 1),
    email TEXT NOT NULL,
    hash BLOB NOT NULL
);
CREATE TABLE images (
    id TEXT PRIMARY KEY NOT NULL,
    mime TEXT NOT NULL,
    width INTEGER NOT NULL,
    height INTEGER NOT NULL,
    size INTEGER NOT NULL,
    sha256 TEXT NOT NULL,
    created_at TEXT NOT NULL
);
PRAGMA user_version = 1;
