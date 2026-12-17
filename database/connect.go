package database

import (
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Pepijn98/kyra/models"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schema string

//go:embed sharing.sql
var sharingSchema string

//go:embed accounts.sql
var accountsSchema string

//go:embed uploads.sql
var uploadSchema string

func upgradeUploads(tx *sql.Tx) error {
	if _, err := tx.Exec(uploadSchema); err != nil {
		return err
	}
	// Assign one stable storage directory to each existing account.
	rows, err := tx.Query("SELECT email FROM users")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var email string
		if err := rows.Scan(&email); err != nil {
			return err
		}
		storageID, err := uuid.NewV7()
		if err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE users SET uuid=? WHERE email=?", storageID, email); err != nil {
			return err
		}
	}
	return rows.Err()
}

func database(dir string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", filepath.Join(dir, "kyra.sqlite")+"?_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

// Never initialize over an existing directory, even if its database is missing.
func Initialize(dir, email, password string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if !models.ValidEmail(email) || len(password) < 12 || len(password) > 72 {
		return errors.New("provide an owner email and a 12-72 byte KYRA_OWNER_PASSWORD")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	if err = os.Mkdir(dir, 0700); err != nil {
		return err
	}
	db, err := database(dir)
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(uuidSchema); err != nil {
		return err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	if _, err = tx.Exec("INSERT INTO users(id,email,hash,is_owner) VALUES(?,?,?,1)", id, email, hash); err != nil {
		return err
	}
	return tx.Commit()
}

func Open(dir string, ttl time.Duration) (*sql.DB, error) {
	if ttl < time.Second || ttl > 365*24*time.Hour {
		return nil, errors.New("-invite-ttl must be between 1s and 8760h")
	}
	if _, err := os.Stat(filepath.Join(dir, "kyra.sqlite")); err != nil {
		return nil, fmt.Errorf("open storage (use -init for a new directory): %w", err)
	}
	db, err := database(dir)
	if err != nil {
		return nil, err
	}
	if err = migrate(db, ttl); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func migrate(db *sql.DB, ttl time.Duration) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err = tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version < 1 || version > 6 {
		return fmt.Errorf("unsupported schema version %d", version)
	}
	if version == 1 {
		if _, err = tx.Exec(sharingSchema); err != nil {
			return err
		}
	}
	if version < 3 {
		if _, err = tx.Exec(accountsSchema); err != nil {
			return err
		}
	}
	if version < 4 {
		if err = upgradeInvites(tx, ttl); err != nil {
			return fmt.Errorf("upgrade invitations: %w", err)
		}
	}
	if version < 5 {
		if err = upgradeUploads(tx); err != nil {
			return fmt.Errorf("upgrade uploads: %w", err)
		}
	}
	if version < 6 {
		if err = upgradeUserIDs(tx); err != nil {
			return fmt.Errorf("upgrade user IDs: %w", err)
		}
	}
	var owner uuid.UUID
	if err = tx.QueryRow("SELECT id FROM users WHERE is_owner=1").Scan(&owner); err != nil {
		return fmt.Errorf("load owner: %w", err)
	}
	return tx.Commit()
}
