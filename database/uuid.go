package database

import (
	"database/sql"
	_ "embed"
	"errors"

	"github.com/google/uuid"
)

//go:embed uuid.sql
var uuidSchema string

//go:embed uuid_migration.sql
var copyUUIDData string

func upgradeUserIDs(tx *sql.Tx) error {
	// The UUID text already names a directory. Never silently normalize or
	// regenerate a damaged path, which could detach a user's uploads.
	rows, err := tx.Query("SELECT uuid FROM users")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return err
		}
		id, err := uuid.Parse(raw)
		if err != nil || id == uuid.Nil || id.String() != raw {
			return errors.New("invalid storage UUID in v5 account")
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}

	// Rename parents first so SQLite retargets the old foreign keys. All DDL
	// and data copies run in the caller's transaction with enforcement enabled.
	_, err = tx.Exec(`
 ALTER TABLE users RENAME TO old_users;
 ALTER TABLE images RENAME TO old_images;
 ALTER TABLE files RENAME TO old_files;
 ALTER TABLE devices RENAME TO old_devices;
 ALTER TABLE shares RENAME TO old_shares;
 DROP INDEX images_by_user;
 DROP INDEX files_by_user;
 DROP INDEX devices_by_user;
 DROP INDEX shares_by_user;
 ` + uuidSchema + copyUUIDData)
	return err
}
