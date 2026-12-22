// Package database opens the Bonghos SQLite database and applies versioned
// migrations. The database stores Bonghos metadata only — Minecraft server
// files remain normal files on disk.
package database

import (
	"database/sql"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	_ "github.com/mattn/go-sqlite3"

	"github.com/Chansovisoth/Bonghos/migrations"
)

// Open opens (creating if needed) the SQLite database at path with WAL mode,
// foreign keys and busy timeout, then applies pending migrations.
func Open(path string) (*sql.DB, error) {
	dsn, err := sqliteURI(path, "_journal_mode=WAL&_foreign_keys=on&_busy_timeout=5000&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // sqlite single-writer; serialize through one conn
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	if err := Migrate(db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func sqliteURI(path, query string) (string, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	path = filepath.ToSlash(path)
	if len(path) > 2 && path[1] == ':' {
		path = "/" + path
	}
	return (&url.URL{Scheme: "file", Path: path, RawQuery: query}).String(), nil
}

// Snapshot copies a consistent database, including committed WAL frames,
// without migrating or otherwise changing the installed source database.
func Snapshot(source, dest string) error {
	dsn, err := sqliteURI(source, "mode=ro&_busy_timeout=5000")
	if err != nil {
		return err
	}
	destURI, err := sqliteURI(dest, "")
	if err != nil {
		return err
	}
	f, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	complete := false
	defer func() {
		if !complete {
			_ = os.Remove(dest)
		}
	}()
	if err := f.Close(); err != nil {
		return err
	}
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	if _, err := db.Exec("VACUUM INTO ?", destURI); err != nil {
		return err
	}
	copyDB, err := sql.Open("sqlite3", destURI+"?mode=ro")
	if err != nil {
		return err
	}
	defer copyDB.Close()
	if err := IntegrityCheck(copyDB); err != nil {
		return err
	}
	snapshot, err := os.OpenFile(dest, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer snapshot.Close()
	if err := snapshot.Sync(); err != nil {
		return err
	}
	complete = true
	return nil
}

// IntegrityCheck runs PRAGMA integrity_check and returns an error on failure.
func IntegrityCheck(db *sql.DB) error {
	var result string
	if err := db.QueryRow("PRAGMA integrity_check").Scan(&result); err != nil {
		return err
	}
	if result != "ok" {
		return fmt.Errorf("sqlite integrity check failed: %s", result)
	}
	return nil
}

// Checkpoint forces a WAL checkpoint (used before backups/exports/updates).
func Checkpoint(db *sql.DB) error {
	_, err := db.Exec("PRAGMA wal_checkpoint(TRUNCATE)")
	return err
}

// Version returns the current schema version.
func Version(db *sql.DB) (int, error) {
	var v int
	err := db.QueryRow("PRAGMA user_version").Scan(&v)
	return v, err
}

// Migrate applies all pending migrations transactionally in version order.
// Migration files are named NNNN_description.sql.
func Migrate(db *sql.DB) error {
	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		return err
	}
	type mig struct {
		version int
		name    string
	}
	var migs []mig
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".sql") {
			continue
		}
		numStr, _, ok := strings.Cut(name, "_")
		if !ok {
			continue
		}
		v, err := strconv.Atoi(numStr)
		if err != nil {
			continue
		}
		migs = append(migs, mig{v, name})
	}
	sort.Slice(migs, func(i, j int) bool { return migs[i].version < migs[j].version })

	current, err := Version(db)
	if err != nil {
		return err
	}
	for _, m := range migs {
		if m.version <= current {
			continue
		}
		body, err := migrations.FS.ReadFile(m.name)
		if err != nil {
			return err
		}
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		// Another process may have migrated since the initial version read.
		if err := tx.QueryRow("PRAGMA user_version").Scan(&current); err != nil {
			_ = tx.Rollback()
			return err
		}
		if m.version <= current {
			_ = tx.Rollback()
			continue
		}
		if err := applyMigration(tx, current, m.version, body); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %s: %w", m.name, err)
		}
		if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", m.version)); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %s (set version): %w", m.name, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("migration %s (commit): %w", m.name, err)
		}
	}
	return nil
}

// The concurrent-runtime preview and the release branch both shipped version
// 3 with different schemas. Recognize the preview by its durable ID sequence.
// Its runtime data stays in place while the canonical telemetry and release
// migrations catch up.
func applyMigration(tx *sql.Tx, current, next int, body []byte) error {
	if (current == 3 && next == 4) || next == 25 {
		var hasRuntime bool
		if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM sqlite_master WHERE type='table' AND name='instance_id_sequence')`).Scan(&hasRuntime); err != nil {
			return err
		}
		if next == 25 && hasRuntime {
			return nil
		}
		if current == 3 && next == 4 && hasRuntime {
			telemetry, err := migrations.FS.ReadFile("0003_performance_telemetry.sql")
			if err != nil {
				return err
			}
			if _, err := tx.Exec(string(telemetry)); err != nil {
				return fmt.Errorf("migrate preview telemetry: %w", err)
			}
		}
	}
	_, err := tx.Exec(string(body))
	return err
}
