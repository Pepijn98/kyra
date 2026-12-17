package main

import (
	"database/sql"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schema string

//go:embed sharing.sql
var sharingSchema string

type server struct {
	db         *sql.DB
	dir, email string
	hash       []byte
	mu         sync.Mutex
	sessions   map[string]time.Time
	uploads    chan struct{}
	logins     chan struct{}
}

func main() {
	dir := flag.String("data", "kyra-data", "private storage directory")
	initOwner := flag.String("init", "", "initialize a new directory with this owner email and exit")
	port := flag.Int("port", 8080, "loopback port")
	flag.Parse()
	if *initOwner != "" {
		if err := initialize(*dir, *initOwner, os.Getenv("KYRA_OWNER_PASSWORD")); err != nil {
			log.Fatal(err)
		}
		log.Print("Owner created")
		return
	}
	s, err := openServer(*dir)
	if err != nil {
		log.Fatal(err)
	}
	defer s.db.Close()
	srv := http.Server{Addr: fmt.Sprintf("127.0.0.1:%d", *port), Handler: s.routes(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 60 * time.Second, WriteTimeout: 90 * time.Second, IdleTimeout: 60 * time.Second}
	log.Printf("Listening on http://%s", srv.Addr)
	if err := srv.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}

func database(dir string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", filepath.Join(dir, "kyra.sqlite"))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

// Never initialize over an existing directory, even if its database is missing.
func initialize(dir, email, password string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if !strings.Contains(email, "@") || len(password) < 12 || len(password) > 72 {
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
	return tx.Commit()
}

func openServer(dir string) (*server, error) {
	if _, err := os.Stat(filepath.Join(dir, "kyra.sqlite")); err != nil {
		return nil, fmt.Errorf("open storage (use -init for a new directory): %w", err)
	}
	db, err := database(dir)
	if err != nil {
		return nil, err
	}
	s := &server{db: db, dir: dir, sessions: make(map[string]time.Time), uploads: make(chan struct{}, 1), logins: make(chan struct{}, 1)}
	var version int
	if err = db.QueryRow("PRAGMA user_version").Scan(&version); err != nil || (version != 1 && version != 2) {
		db.Close()
		return nil, fmt.Errorf("cannot load schema version %d (expected 1 or 2): %v", version, err)
	}
	if err = db.QueryRow("SELECT email,hash FROM owner WHERE id=1").Scan(&s.email, &s.hash); err != nil {
		db.Close()
		return nil, err
	}
	if version == 1 {
		if err = upgradeSharing(db); err != nil {
			db.Close()
			return nil, fmt.Errorf("upgrade to schema 2: %w", err)
		}
	}
	return s, nil
}

func upgradeSharing(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(sharingSchema); err != nil {
		return err
	}
	return tx.Commit()
}
