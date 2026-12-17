package database

import (
	"database/sql"
	"testing"
	"time"

	"github.com/google/uuid"
)

func checkUUIDSchema(t *testing.T, db *sql.DB) {
	t.Helper()
	var version, enabled, keys, legacy, broken int
	check(t, db.QueryRow("PRAGMA user_version").Scan(&version))
	check(t, db.QueryRow("PRAGMA foreign_keys").Scan(&enabled))
	check(t, db.QueryRow("SELECT count(*) FROM pragma_foreign_key_check").Scan(&broken))
	check(t, db.QueryRow("SELECT count(*) FROM pragma_table_info('users') WHERE name='uuid'").Scan(&legacy))
	check(t, db.QueryRow("SELECT count(*) FROM pragma_table_info('users') WHERE name='id' AND type='TEXT' AND pk=1").Scan(&keys))
	if version != 6 || enabled != 1 || broken != 0 || legacy != 0 || keys != 1 {
		t.Fatal("invalid UUID schema or disabled foreign keys")
	}
	for _, table := range []string{"images", "files", "devices", "shares"} {
		check(t, db.QueryRow(`SELECT count(*) FROM pragma_foreign_key_list(?) fk
  JOIN pragma_table_info(?) col ON col.name=fk."from"
  WHERE fk."table"='users' AND fk."to"='id' AND col.name='user_id' AND col.type='TEXT'`, table, table).Scan(&keys))
		if keys != 1 {
			t.Fatalf("missing UUID foreign key on %s", table)
		}
	}
	if _, err := db.Exec("INSERT INTO files VALUES('bad',?,'bad',0,'now')", uuid.New()); err == nil {
		t.Fatal("accepted orphan")
	}
}

func TestFreshUUIDSchema(t *testing.T) {
	dir := t.TempDir() + "/store"
	check(t, Initialize(dir, "owner@example.test", "test only password"))
	db, err := Open(dir, time.Hour)
	check(t, err)
	defer db.Close()
	checkUUIDSchema(t, db)
	var id uuid.UUID
	check(t, db.QueryRow("SELECT id FROM users WHERE is_owner=1").Scan(&id))
	if id.Version() != 7 {
		t.Fatal("expected UUIDv7")
	}
	if _, err := db.Exec("INSERT INTO users(id,email,hash,is_owner) VALUES(?,'other@example.test',x'AB',1)", uuid.New()); err == nil {
		t.Fatal("accepted second owner")
	}
}

func TestUUIDMigration(t *testing.T) {
	dir := t.TempDir()
	db, err := database(dir)
	check(t, err)
	owner, member := uuid.New(), uuid.New()
	_, err = db.Exec(schema + sharingSchema + "INSERT INTO owner VALUES(1,'owner@example.test',x'1234');" + accountsSchema + invitesSchema + "DROP TABLE old_invites;" + uploadSchema)
	check(t, err)
	_, err = db.Exec("UPDATE users SET uuid=?,token_hash=x'01' WHERE id=1", owner)
	check(t, err)
	_, err = db.Exec("INSERT INTO users(id,email,hash,uuid,token_hash) VALUES(42,'member@example.test',x'5678',?,x'02')", member)
	check(t, err)
	_, err = db.Exec(`
 INSERT INTO images VALUES('old','image/png',1,1,1,'digest','then',1,NULL);
 INSERT INTO images VALUES('pic','image/png',1,1,1,'digest','then',42,'pic.png');
 INSERT INTO devices VALUES('dev','test',x'CAFE','then',42);
 INSERT INTO shares VALUES('share','pic',x'BEEF','then',42);
 INSERT INTO files VALUES('doc',42,'doc.txt',9,'then');
 INSERT INTO invites VALUES('pending',x'AB',1,2);
 UPDATE images SET rowid=99 WHERE id='pic';
 UPDATE files SET rowid=88 WHERE id='doc';
 UPDATE devices SET user_id=999;`)
	check(t, err)
	// A v5 device could reference a missing account. The rebuild must roll back
	// even after copying images and files, without dropping the broken record.
	if migrate(db, time.Hour) == nil {
		t.Fatal("orphaned device silently lost")
	}
	var version, count int
	check(t, db.QueryRow("PRAGMA user_version").Scan(&version))
	check(t, db.QueryRow("SELECT count(*) FROM devices WHERE user_id=999").Scan(&count))
	if version != 5 || count != 1 {
		t.Fatal("partial migration")
	}
	_, err = db.Exec("UPDATE devices SET user_id=42;UPDATE users SET uuid=NULL WHERE id=42")
	check(t, err)
	if migrate(db, time.Hour) == nil {
		t.Fatal("missing UUID replaced")
	}
	_, err = db.Exec("UPDATE users SET uuid=? WHERE id=42", member)
	check(t, err)
	check(t, db.Close())
	for range 2 {
		db, err = Open(dir, time.Hour)
		check(t, err)
		checkUUIDSchema(t, db)
		check(t, db.QueryRow(`SELECT count(*) FROM users u
   JOIN images i ON i.user_id=u.id JOIN files f ON f.user_id=u.id
   JOIN devices d ON d.user_id=u.id JOIN shares s ON s.user_id=u.id AND s.image_id=i.id
   WHERE u.id=? AND u.email='member@example.test' AND u.hash=x'5678' AND u.token_hash=x'02' AND u.is_owner=0
   AND i.id='pic' AND i.rowid=99 AND i.public_name='pic.png' AND f.id='doc' AND f.name='doc.txt' AND f.rowid=88
   AND d.id='dev' AND d.digest=x'CAFE' AND s.id='share' AND s.digest=x'BEEF'`, member).Scan(&count))
		if count != 1 {
			t.Fatal("lost member relationships or credentials")
		}
		check(t, db.QueryRow(`SELECT count(*) FROM users u JOIN images i ON i.user_id=u.id
   WHERE u.id=? AND u.is_owner=1 AND u.hash=x'1234' AND u.token_hash=x'01' AND i.id='old' AND i.public_name IS NULL
   AND EXISTS(SELECT 1 FROM invites WHERE id='pending' AND digest=x'AB')`, owner).Scan(&count))
		if count != 1 {
			t.Fatal("lost owner, private image or invitation")
		}
		check(t, db.Close())
	}
}
