package database

import (
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Pepijn98/kyra/models"
	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schema string

//go:embed sharing.sql
var sharingSchema string

//go:embed accounts.sql
var accountsSchema string

func database(dir string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", filepath.Join(dir, "kyra.sqlite"))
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
	if _, err = tx.Exec(schema); err != nil {
		return err
	}
	if _, err = tx.Exec(sharingSchema); err != nil {
		return err
	}
	if _, err = tx.Exec("INSERT INTO owner(id,email,hash) VALUES(1,?,?)", email, hash); err != nil {
		return err
	}
	if _, err = tx.Exec(accountsSchema); err != nil {
		return err
	}
	return tx.Commit()
}

func Open(dir string) (*sql.DB, error) {
	if _, err := os.Stat(filepath.Join(dir, "kyra.sqlite")); err != nil {
		return nil, fmt.Errorf("open storage (use -init for a new directory): %w", err)
	}
	db, err := database(dir)
	if err != nil {
		return nil, err
	}
	if err = migrate(db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func migrate(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err = tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version < 1 || version > 3 {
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
	var owner int
	if err = tx.QueryRow("SELECT id FROM users WHERE id=1").Scan(&owner); err != nil {
		return fmt.Errorf("load owner: %w", err)
	}
	return tx.Commit()
}
