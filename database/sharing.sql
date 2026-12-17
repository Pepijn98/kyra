CREATE TABLE devices (
    id TEXT PRIMARY KEY NOT NULL,
    name TEXT NOT NULL,
    digest BLOB NOT NULL UNIQUE,
    created_at TEXT NOT NULL
);
CREATE TABLE shares (
    id TEXT PRIMARY KEY NOT NULL,
    image_id TEXT NOT NULL REFERENCES images(id),
    digest BLOB NOT NULL UNIQUE,
    created_at TEXT NOT NULL
);
PRAGMA user_version = 2;
