package database

import (
	"crypto/rand"
	"database/sql"
	_ "embed"
	"errors"
	"time"
)

//go:embed invites.sql
var invitesSchema string

// Preserve the original issue time and digest. A restart must never extend a code.
func upgradeInvites(tx *sql.Tx, ttl time.Duration) error {
	if _, err := tx.Exec(invitesSchema); err != nil {
		return err
	}
	rows, err := tx.Query("SELECT digest,created_at FROM old_invites")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var key []byte
		var stamp string
		if err := rows.Scan(&key, &stamp); err != nil {
			return err
		}
		created, err := time.Parse(time.RFC3339Nano, stamp)
		if err != nil {
			return errors.New("invalid invitation timestamp")
		}
		expires := created.Add(ttl)
		if !time.Unix(0, created.UnixNano()).Equal(created) || !time.Unix(0, expires.UnixNano()).Equal(expires) {
			return errors.New("invitation timestamp outside supported range")
		}
		if _, err := tx.Exec("INSERT INTO invites(id,digest,created_ns,expires_ns) VALUES(?,?,?,?)", rand.Text(), key, created.UnixNano(), expires.UnixNano()); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	_, err = tx.Exec("DROP TABLE old_invites")
	return err
}
