CREATE TABLE users (
    id INTEGER PRIMARY KEY,
    email TEXT NOT NULL UNIQUE,
    hash BLOB NOT NULL
);
INSERT INTO users SELECT id,email,hash FROM owner;
DROP TABLE owner;

CREATE TABLE invites (
    digest BLOB PRIMARY KEY NOT NULL,
    created_at TEXT NOT NULL
);

-- The original owner owns every pre-upgrade record.
ALTER TABLE images ADD COLUMN user_id INTEGER NOT NULL DEFAULT 1;
ALTER TABLE devices ADD COLUMN user_id INTEGER NOT NULL DEFAULT 1;
ALTER TABLE shares ADD COLUMN user_id INTEGER NOT NULL DEFAULT 1;
CREATE INDEX images_by_user ON images(user_id);
CREATE INDEX devices_by_user ON devices(user_id);
CREATE INDEX shares_by_user ON shares(user_id);
PRAGMA user_version = 3;
