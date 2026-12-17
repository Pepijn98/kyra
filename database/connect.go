package database

import (
	"database/sql"
	"fmt"
	"os"

	"github.com/Pepijn98/kyra/utils"

	_ "github.com/tursodatabase/libsql-client-go/libsql"
)

var DB *sql.DB

func Connect() error {
	var err error

	db := os.Getenv("TURSO_DATABASE")
	if utils.IsEmptyString(db) {
		return fmt.Errorf("TURSO_DATABASE is not set in .env file")
	}

	token := os.Getenv("TURSO_TOKEN")
	if utils.IsEmptyString(token) {
		return fmt.Errorf("TURSO_TOKEN is not set in .env file")
	}

	url := fmt.Sprintf("https://%s.turso.io?authToken=%s", db, token)

	DB, err = sql.Open("libsql", url)
	if err != nil {
		return err
	}

	return nil
}
