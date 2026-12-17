package database

import (
	"bytes"
	"testing"
	"time"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestUpgradeSharing(t *testing.T) {
	dir := t.TempDir()
	db, err := database(dir)
	check(t, err)
	_, err = db.Exec(schema)
	check(t, err)
	_, err = db.Exec("INSERT INTO owner VALUES(1,'old@example.test',x'1234'); INSERT INTO images VALUES('old','image/png',1,1,1,'digest','then'); CREATE TABLE shares(dummy TEXT)")
	check(t, err)
	// A failure in the second CREATE must leave v1 intact and retryable.
	if migrate(db, 24*time.Hour) == nil {
		t.Fatal("expected conflicting table")
	}
	var version, count int
	check(t, db.QueryRow("PRAGMA user_version").Scan(&version))
	check(t, db.QueryRow("SELECT count(*) FROM sqlite_master WHERE name='devices'").Scan(&count))
	if version != 1 || count != 0 {
		t.Fatal("partial migration")
	}
	_, err = db.Exec("DROP TABLE shares")
	check(t, err)
	check(t, db.Close())
	for range 2 {
		store, err := Open(dir, 24*time.Hour)
		check(t, err)
		check(t, store.QueryRow("PRAGMA user_version").Scan(&version))
		check(t, store.QueryRow("SELECT count(*) FROM images WHERE id='old' AND sha256='digest'").Scan(&count))
		var email string
		var hash []byte
		check(t, store.QueryRow("SELECT email,hash FROM users WHERE is_owner=1").Scan(&email, &hash))
		if email != "old@example.test" || !bytes.Equal(hash, []byte{0x12, 0x34}) || version != 6 || count != 1 {
			t.Fatal("migration lost data")
		}
		check(t, store.Close())
	}
}

func TestUpgradeExistingShares(t *testing.T) {
	dir := t.TempDir()
	db, err := database(dir)
	check(t, err)
	defer db.Close()
	_, err = db.Exec(schema + sharingSchema + `
		INSERT INTO owner VALUES(1,'owner@example.test',x'1234');
		INSERT INTO images VALUES('pic','image/png',1,1,1,'digest','then');
		INSERT INTO devices VALUES('dev','Desktop',x'CAFE','then');
		INSERT INTO shares VALUES('url','pic',x'BEEF','then');
		CREATE TABLE invites(dummy TEXT);`)
	check(t, err)
	// Force failure after the owner table has been copied and dropped.
	if migrate(db, 24*time.Hour) == nil {
		t.Fatal("expected conflicting invites table")
	}
	var oldOwner string
	check(t, db.QueryRow("SELECT email FROM owner WHERE id=1").Scan(&oldOwner))
	_, err = db.Exec("DROP TABLE invites")
	check(t, err)
	check(t, migrate(db, 24*time.Hour))
	var count int
	check(t, db.QueryRow(`SELECT COUNT(*) FROM users u
		JOIN images i ON i.user_id=u.id
		JOIN devices d ON d.user_id=u.id
		JOIN shares s ON s.user_id=u.id AND s.image_id=i.id
		WHERE u.is_owner=1 AND u.email=? AND d.digest=x'CAFE' AND s.digest=x'BEEF'`, oldOwner).Scan(&count))
	if count != 1 {
		t.Fatal("upgrade lost the owner, image, device or link")
	}
}

func TestUpgradeInvitations(t *testing.T) {
	dir := t.TempDir()
	db, err := database(dir)
	check(t, err)
	_, err = db.Exec(schema + sharingSchema + "INSERT INTO owner VALUES(1,'owner@example.test',x'1234');" + accountsSchema +
		"INSERT INTO users VALUES(2,'member@example.test',x'3456'); INSERT INTO invites VALUES(x'AB','2026-01-01T12:00:00.123456789Z'),(x'CD','invalid');")
	check(t, err)
	if migrate(db, 48*time.Hour) == nil {
		t.Fatal("invalid timestamp migrated")
	}
	var version, count int
	check(t, db.QueryRow("PRAGMA user_version").Scan(&version))
	check(t, db.QueryRow("SELECT count(created_at) FROM invites").Scan(&count))
	if version != 3 || count != 2 {
		t.Fatal("partial upgrade")
	}
	_, err = db.Exec("UPDATE invites SET created_at='2025-01-01T12:00:00Z' WHERE digest=x'CD'")
	check(t, err)
	check(t, db.Close())
	for _, ttl := range []time.Duration{0, -1, time.Millisecond, 366 * 24 * time.Hour} {
		if bad, err := Open(dir, ttl); err == nil {
			bad.Close()
			t.Fatal("accepted invalid TTL")
		}
	}
	var previous string
	for _, ttl := range []time.Duration{48 * time.Hour, 72 * time.Hour} {
		db, err = Open(dir, ttl)
		check(t, err)
		var id string
		var created, expires int64
		check(t, db.QueryRow("PRAGMA user_version").Scan(&version))
		check(t, db.QueryRow("SELECT id,created_ns,expires_ns FROM invites WHERE digest=x'AB'").Scan(&id, &created, &expires))
		check(t, db.QueryRow("SELECT count(DISTINCT id) FROM invites").Scan(&count))
		wantCreated := time.Date(2026, 1, 1, 12, 0, 0, 123456789, time.UTC).UnixNano()
		if id == "" || (previous != "" && previous != id) || version != 6 || count != 2 ||
			created != wantCreated || expires-created != int64(48*time.Hour) {
			t.Fatal("unstable migrated invitation")
		}
		previous = id
		check(t, db.QueryRow("SELECT count(*) FROM users WHERE (is_owner=1 AND hash=x'1234') OR (is_owner=0 AND hash=x'3456')").Scan(&count))
		if count != 2 {
			t.Fatal("accounts changed")
		}
		check(t, db.Close())
	}
}
