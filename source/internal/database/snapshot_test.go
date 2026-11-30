package database

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func TestSnapshotIncludesCommittedWALAndKeepsPrivateMode(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "install #1.db")
	db, err := Open(src)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("CREATE TABLE upgrade_fixture (value TEXT); INSERT INTO upgrade_fixture VALUES ('kept')"); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "copy ? #.db")
	if err := Snapshot(src, dest); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("snapshot permissions are %v", fi.Mode().Perm())
	}
	dsn, err := sqliteURI(dest, "mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	copyDB, err := sql.Open("sqlite3", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer copyDB.Close()
	var value string
	if err := copyDB.QueryRow("SELECT value FROM upgrade_fixture").Scan(&value); err != nil || value != "kept" {
		t.Fatalf("snapshot row %q: %v", value, err)
	}
	if err := Snapshot(src, dest); !os.IsExist(err) {
		t.Fatalf("snapshot could overwrite an existing file: %v", err)
	}
}
